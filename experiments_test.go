package main

import (
	"context"
	"fmt"
	"sync"
	"testing"
	"time"
)

// Compare demand-filled caches on a scan following repeated access.
// Counting starts at insertion and a tie goes to the least recent key.
func TestPolicyTrace(t *testing.T) {
	for _, policy := range []string{"lru", "lfu"} {
		s := newStore(198, "lru")
		counts := map[string]int{}
		hits := 0
		for _, key := range []string{"a", "a", "a", "b", "c", "d", "a"} {
			if s.exec("GET", key) != missing {
				hits++
				counts[key]++
				continue
			}
			if policy == "lfu" && s.Keys == 3 {
				victim := s.order.Back().Value.(value).Key
				for p := s.order.Back(); p != nil; p = p.Prev() {
					k := p.Value.(value).Key
					if counts[k] < counts[victim] {
						victim = k
					}
				}
				check(t, s, "DEL "+victim, number(1))
				delete(counts, victim)
			}
			check(t, s, "SET "+key+" 1", ok)
			counts[key] = 1
		}
		t.Logf("%s: %d hits / 7", policy, hits)
		if (policy == "lru" && hits != 2) || (policy == "lfu" && hits != 3) {
			t.Fatal(policy, hits)
		}
	}
}

// A single sender and FIFO deliver immutable effects to a separate store.
// Queue overflow fences the link. No suffix is applied after a dropped effect.
type mirror struct {
	mu       sync.Mutex
	q        chan change
	broken   bool
	follower *store
}

func (m *mirror) offer(c change) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.broken {
		select {
		case m.q <- c:
		default:
			m.broken = true
		}
	}
	return nil // leader availability wins, even when the follower falls behind
}

func (m *mirror) consume(ctx context.Context, done chan<- struct{}) {
	defer close(done)
	for {
		select {
		case <-ctx.Done():
			return
		case c := <-m.q:
			m.follower.Lock()
			m.follower.apply(c)
			m.follower.Unlock()
		}
	}
}

func (m *mirror) read(key string) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.broken {
		return "", fmt.Errorf("requires full reseed")
	}
	return m.follower.exec("GET", key), nil
}

func TestAsyncMirror(t *testing.T) {
	leader := newStore(132, "lru")
	m := mirror{q: make(chan change, 8), follower: newStore(132, "lru")}
	leader.record = m.offer
	check(t, leader, "SET a 1", ok)
	if got, _ := m.read("a"); got != missing {
		t.Fatal("expected stale read")
	}
	check(t, leader, "SET b 2", ok)
	check(t, leader, "GET a", blob("1"))
	check(t, leader, "SET c 3", ok)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go m.consume(ctx, done)
	defer func() { cancel(); <-done }()
	until := time.Now().Add(2 * time.Second)
	for {
		if got, _ := m.read("c"); got == blob("3") {
			break
		}
		if time.Now().After(until) {
			t.Fatal("failed to converge")
		}
		time.Sleep(time.Millisecond)
	}
	check(t, m.follower, "MGET a b c", array(blob("1"), missing, blob("3")))
}

func TestMirrorOverflow(t *testing.T) {
	leader := newStore(1024, "lru")
	m := mirror{q: make(chan change, 1), follower: newStore(1024, "lru")}
	leader.record = m.offer
	check(t, leader, "SET a 1", ok)
	check(t, leader, "INCR a", number(2))
	check(t, leader, "INCR a", number(3))
	if _, e := m.read("a"); e == nil {
		t.Fatal("unmarked divergence")
	}
	check(t, leader, "GET a", blob("3"))
}
