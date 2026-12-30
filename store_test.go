package main

import (
	"strings"
	"sync"
	"testing"
)

func check(t *testing.T, s *store, cmd, want string) {
	t.Helper()
	if got := s.exec(strings.Fields(cmd)...); got != want {
		t.Fatalf("%s: %q want %q", cmd, got, want)
	}
}
func TestCommands(t *testing.T) {
	s := newStore(1024, "lru")
	now := int64(500)
	s.now = func() int64 { return now }
	c := func(q, r string) { check(t, s, q, r) }
	c("PING", "+PONG\r\n")
	c("ECHO abc", blob("abc"))
	c("SET a 1 PX 50 NX", ok)
	c("SET a 2 NX", missing)
	c("INCR a", number(2))
	now += 49
	c("TTL a", number(0))
	now++
	c("GET a", missing)
	c("SET a 3 XX", missing)
	c("SET a 4 EX 1", ok)
	c("SET a 5 XX", ok)
	now += 1000
	s.active()
	c("TTL a", number(-1))
	c("EXPIRE a 2", number(1))
	c("PERSIST a", number(1))
	c("EXISTS a a", number(2))
	c("MGET a z", array(blob("5"), missing))
	c("DEL a a", number(1))
	c("TTL a", number(-2))
	c("SET a 9223372036854775807", ok)
	c("INCR a", "-ERR integer or overflow\r\n")
	c("SET a b PX 0", invalid)
	c("SET a b NX XX", invalid)
	c("EXPIRE a 0", number(1))
}
func TestBudget(t *testing.T) {
	for _, policy := range []string{"lru", "noeviction"} {
		s := newStore(132, policy)
		check(t, s, "SET a 1", ok)
		check(t, s, "SET b 2", ok)
		check(t, s, "GET a", blob("1"))
		if policy == "lru" {
			check(t, s, "SET c 3", ok)
			check(t, s, "GET b", missing)
			if s.Evicted != 1 {
				t.Fatal(s.stats)
			}
		} else {
			check(t, s, "SET b 22", oom)
			check(t, s, "GET b", blob("2"))
		}
		if s.Used != 132 {
			t.Fatal(s.Used)
		}
	}
}
func TestConcurrent(t *testing.T) {
	s := newStore(1024, "lru")
	var wg sync.WaitGroup
	for range 32 {
		wg.Go(func() {
			for range 1000 {
				s.exec("INCR", "a")
			}
		})
	}
	wg.Wait()
	check(t, s, "GET a", blob("32000"))
}
