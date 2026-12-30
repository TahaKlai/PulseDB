package main

import (
	"container/list"
	"math"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

type value struct {
	Key, Data string
	Until     int64
}

func (v value) size() int { return len(v.Key) + len(v.Data) + 64 }

type change struct {
	Drop []string
	Put  *value
}
type stats struct {
	Calls, Hits, Misses, Expired, Evicted uint64
	Used, Limit, Keys                     int
	Policy, Persistence                   string
	Failed                                bool
}
type store struct {
	sync.Mutex
	stats
	data             map[string]*list.Element
	order            list.List
	now              func() int64
	record           func(change) error
	latency          [1024]int64
	lastVictim       string
	follower, synced bool
	counts           map[string]uint64
}

func newStore(limit int, policy string) *store {
	return &store{stats: stats{Limit: limit, Policy: policy, Persistence: "off"}, data: make(map[string]*list.Element), now: func() int64 { return time.Now().UnixMilli() }}
}
func (s *store) remove(k string) {
	if p := s.data[k]; p != nil {
		s.Used -= s.order.Remove(p).(value).size()
		delete(s.data, k)
		delete(s.counts, k)
		s.Keys--
	}
}
func (s *store) apply(c change) {
	for _, k := range c.Drop {
		s.remove(k)
	}
	if c.Put != nil {
		v := *c.Put
		hits := s.counts[v.Key]
		s.remove(v.Key)
		if s.Policy == "lfu" {
			if s.counts == nil {
				s.counts = make(map[string]uint64)
			}
			s.counts[v.Key] = hits
		}
		s.data[v.Key] = s.order.PushFront(v)
		s.Used += v.size()
		s.Keys++
	}
}
func (s *store) find(k string, now int64) (value, bool) {
	if p := s.data[k]; p != nil {
		v := p.Value.(value)
		if v.Until == 0 || v.Until > now {
			return v, true
		}
		s.remove(k)
		s.Expired++
	}
	return value{Key: k}, false
}
func (s *store) sweep(n int, now int64) {
	for k := range s.data {
		s.find(k, now)
		n--
		if n == 0 {
			break
		}
	}
}
func (s *store) active() { s.Lock(); defer s.Unlock(); s.sweep(128, s.now()) }
func (s *store) commit(c change, reply string, now int64) string {
	if s.Failed {
		return "-ERR log unavailable\r\n"
	}
	if v := c.Put; v != nil {
		if v.size() > s.Limit {
			return oom
		}
		old, _ := s.find(v.Key, now)
		need := s.Used + v.size() - s.Limit
		if s.data[v.Key] != nil {
			need -= old.size()
		}
		if need > 0 {
			before := s.Used
			s.sweep(-1, now)
			need -= before - s.Used
		}
		if need > 0 && s.Policy == "lfu" {
			var candidates []value
			for p := s.order.Back(); p != nil; p = p.Prev() {
				x := p.Value.(value)
				if x.Key != v.Key {
					candidates = append(candidates, x)
				}
			}
			sort.SliceStable(candidates, func(i, j int) bool { return s.counts[candidates[i].Key] < s.counts[candidates[j].Key] })
			for _, x := range candidates {
				c.Drop = append(c.Drop, x.Key)
				need -= x.size()
				if need <= 0 {
					break
				}
			}
		}
		if need > 0 && s.Policy != "lru" {
			return oom
		}
		for p := s.order.Back(); need > 0; p = p.Prev() {
			x := p.Value.(value)
			if x.Key != v.Key {
				need -= x.size()
				c.Drop = append(c.Drop, x.Key)
			}
		}
	}
	if s.record != nil && s.record(c) != nil {
		s.Failed = true
		return "-ERR log write failed\r\n"
	}
	if c.Put != nil && len(c.Drop) > 0 {
		s.Evicted += uint64(len(c.Drop))
		s.lastVictim = c.Drop[len(c.Drop)-1]
	}
	s.apply(c)
	return reply
}

const oom = "-OOM logical budget exceeded\r\n"
const ok = "+OK\r\n"

func deadline(a string, unit, now int64) (int64, bool) {
	n, e := strconv.ParseInt(a, 10, 64)
	if e != nil || n > (math.MaxInt64-now)/unit {
		return 0, false
	}
	if n <= 0 {
		return -1, true
	}
	return now + n*unit, true
}
func (s *store) exec(a ...string) string {
	start := time.Now()
	s.Lock()
	defer func() { s.latency[s.Calls%1024] = time.Since(start).Microseconds(); s.Calls++; s.Unlock() }()
	if len(a) == 0 {
		return invalid
	}
	cmd := strings.ToUpper(a[0])
	if s.follower {
		switch cmd {
		case "PING", "ECHO":
		case "GET", "MGET", "EXISTS", "TTL":
			if !s.synced {
				return stale
			}
		default:
			return readOnly
		}
	}
	n := len(a)
	now := s.now()
	if cmd == "PING" && n == 1 {
		return "+PONG\r\n"
	}
	if n < 2 {
		return invalid
	}
	k := a[1]
	switch cmd {
	case "PING", "ECHO":
		if n == 2 {
			return blob(k)
		}
	case "GET", "MGET":
		if cmd == "GET" && n != 2 {
			return invalid
		}
		total := 0
		b := make([]string, 0, n-1)
		for _, key := range a[1:] {
			v, found := s.find(key, now)
			r := missing
			if found {
				s.Hits++
				if s.Policy == "lfu" && s.counts[key] < math.MaxUint64 {
					s.counts[key]++
				}
				s.order.MoveToFront(s.data[key])
				total += len(v.Data)
				if total > frame {
					return "-ERR reply too large\r\n"
				}
				r = blob(v.Data)
			} else {
				s.Misses++
			}
			b = append(b, r)
		}
		if cmd == "GET" {
			return b[0]
		}
		return array(b...)
	case "EXISTS", "DEL":
		var cnt int64
		seen := map[string]bool{}
		var c change
		for _, key := range a[1:] {
			if _, found := s.find(key, now); found {
				if cmd == "DEL" {
					if seen[key] {
						continue
					}
					seen[key] = true
					c.Drop = append(c.Drop, key)
				}
				cnt++
			}
		}
		if len(c.Drop) > 0 {
			return s.commit(c, number(cnt), now)
		}
		return number(cnt)
	case "SET":
		if n < 3 {
			return invalid
		}
		v := value{Key: k, Data: a[2]}
		cond := ""
		for i := 3; i < n; i++ {
			o := strings.ToUpper(a[i])
			switch o {
			case "NX", "XX":
				if cond != "" {
					return invalid
				}
				cond = o
			case "PX", "EX":
				i++
				if i >= n || v.Until != 0 {
					return invalid
				}
				unit := int64(1)
				if o == "EX" {
					unit = 1000
				}
				v.Until, _ = deadline(a[i], unit, now)
				if v.Until <= 0 {
					return invalid
				}
			default:
				return invalid
			}
		}
		_, found := s.find(k, now)
		if cond == "NX" && found || cond == "XX" && !found {
			return missing
		}
		return s.commit(change{Put: &v}, ok, now)
	case "TTL", "EXPIRE", "PERSIST", "INCR":
		if cmd == "EXPIRE" && n != 3 || cmd != "EXPIRE" && n != 2 {
			return invalid
		}
		v, found := s.find(k, now)
		switch cmd {
		case "INCR":
			var x int64
			if found {
				var e error
				x, e = strconv.ParseInt(v.Data, 10, 64)
				if e != nil || strconv.FormatInt(x, 10) != v.Data || x == math.MaxInt64 {
					return "-ERR integer or overflow\r\n"
				}
			}
			x++
			v.Data = strconv.FormatInt(x, 10)
			return s.commit(change{Put: &v}, number(x), now)
		case "TTL":
			if !found {
				return number(-2)
			}
			if v.Until == 0 {
				return number(-1)
			}
			return number((v.Until - now) / 1000)
		case "EXPIRE":
			d, valid := deadline(a[2], 1000, now)
			if !valid {
				return invalid
			}
			if !found {
				return number(0)
			}
			if d < 0 {
				return s.commit(change{Drop: []string{k}}, number(1), now)
			}
			v.Until = d
		case "PERSIST":
			if !found || v.Until == 0 {
				return number(0)
			}
			v.Until = 0
		}
		return s.commit(change{Put: &v}, number(1), now)
	}
	return invalid
}
