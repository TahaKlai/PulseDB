package main

import (
	"bufio"
	"context"
	"flag"
	"fmt"
	"math/rand/v2"
	"net"
	"sort"
	"strconv"
	"strings"
	"time"
)

func percentile(sorted []int64, p int) int64 {
	if len(sorted) == 0 {
		return 0
	}
	return sorted[(len(sorted)*p+99)/100-1]
}
func bench(args []string) error {
	fs := flag.NewFlagSet("bench", flag.ContinueOnError)
	reps := fs.Int("reps", 3, "repetitions")
	if e := fs.Parse(args); e != nil {
		return e
	}
	fmt.Println("workload,clients,depth,rep,requests,ops_s,p50_us,p95_us,p99_us,errors,aof")
	for _, reads := range []int{95, 50} {
		for _, clients := range []int{1, 8, 32} {
			for _, depth := range []int{1, 16} {
				for rep := 1; rep <= *reps; rep++ {
					if e := measure(reads, clients, depth, rep); e != nil {
						return e
					}
				}
			}
		}
	}
	return nil
}
func measure(reads, clients, depth, rep int) error {
	const count = 16384
	l, e := net.Listen("tcp4", address(0))
	if e != nil {
		return e
	}
	ctx, cancel := context.WithCancel(context.Background())
	finished := make(chan error, 1)
	s := newStore(8<<20, "noeviction")
	go func() { finished <- tcp(ctx, l, s) }()
	defer func() { cancel(); <-finished }()
	ready := make(chan struct{}, clients)
	start := make(chan struct{})
	done := make(chan int, clients)
	samples := make([]int64, count)
	for id := range clients {
		c, e := net.Dial("tcp4", l.Addr().String())
		if e != nil {
			cancel()
			close(start)
			return e
		}
		go func() {
			defer c.Close()
			c.SetDeadline(time.Now().Add(time.Minute))
			reader := bufio.NewReader(c)
			rng := rand.New(rand.NewPCG(42, uint64(id)))
			keys := [64]string{}
			vals := [64]string{}
			errors := 0
			for i := range keys {
				keys[i] = fmt.Sprintf("client:%02d:%02d", id, i)
				vals[i] = strings.Repeat("0", 32)
				send(c, request("SET", keys[i], vals[i]))
				if v, e := reply(reader, 0); v != "OK" || e != nil {
					errors++
				}
			}
			runBatch := func() int64 {
				var q strings.Builder
				var want [16]string
				for j := range depth {
					k := rng.IntN(64)
					if rng.IntN(100) < reads {
						q.WriteString(request("GET", keys[k]))
						want[j] = vals[k]
					} else {
						vals[k] = strings.Repeat(strconv.Itoa(rng.IntN(10)), 32)
						q.WriteString(request("SET", keys[k], vals[k]))
						want[j] = "OK"
					}
				}
				t := time.Now()
				if send(c, q.String()) != nil {
					errors++
				}
				for j := range depth {
					if v, e := reply(reader, 0); e != nil || v != want[j] {
						errors++
					}
				}
				return time.Since(t).Microseconds()
			}
			for range 128 / depth {
				runBatch()
			}
			ready <- struct{}{}
			<-start
			for i := id * count / clients; i < (id+1)*count/clients; i += depth {
				d := runBatch()
				for j := range depth {
					samples[i+j] = d
				}
			}
			done <- errors
		}()
	}
	for range clients {
		<-ready
	}
	t := time.Now()
	close(start)
	errs := 0
	for range clients {
		errs += <-done
	}
	rate := float64(count) / time.Since(t).Seconds()
	sort.Slice(samples, func(i, j int) bool { return samples[i] < samples[j] })
	fmt.Printf("read%d,%d,%d,%d,%d,%.0f,%d,%d,%d,%d,off\n", reads, clients, depth, rep, count, rate, percentile(samples, 50), percentile(samples, 95), percentile(samples, 99), errs)
	if errs > 0 {
		return fmt.Errorf("validation failed")
	}
	return nil
}
