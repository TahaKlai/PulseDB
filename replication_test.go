package main

import (
	"bytes"
	"context"
	"net"
	"testing"
	"time"
)

func TestSnapshotChecks(t *testing.T) {
	var b bytes.Buffer
	v := value{Key: "a\x00", Data: "\xff\r\n", Until: 1100}
	if err := writeSnapshot(&b, []value{v}); err != nil {
		t.Fatal(err)
	}
	data := b.Bytes()
	rows, err := readSnapshot(bytes.NewReader(data), v.size())
	if err != nil || len(rows) != 1 || rows[0] != v {
		t.Fatal(rows, err)
	}
	for n := range len(data) {
		if _, err := readSnapshot(bytes.NewReader(data[:n]), v.size()); err == nil {
			t.Fatal("accepted truncation", n)
		}
	}
	if _, err := readSnapshot(bytes.NewReader(data), v.size()-1); err == nil {
		t.Fatal("over budget")
	}
	data[len(data)-1] ^= 1
	if _, err := readSnapshot(bytes.NewReader(data), v.size()); err == nil {
		t.Fatal("bad checksum")
	}
}
func TestReplication(t *testing.T) {
	leader := newStore(132, "lfu")
	follower := newStore(132, "noeviction")
	follower.follower = true
	check(t, follower, "GET a", stale)
	check(t, follower, "SET a z", readOnly)
	l, e := net.Listen("tcp4", address(0))
	if e != nil {
		t.Fatal(e)
	}
	addr := l.Addr().String()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan struct{})
	go func() { defer close(done); lead(ctx, l, leader) }()
	leader.now = func() int64 { return 100 }
	follower.now = leader.now
	check(t, leader, "SET a 1 PX 100", ok)
	check(t, leader, "GET a", blob("1"))
	check(t, leader, "SET b 2", ok)
	check(t, leader, "SET c 3", ok)
	if e := pull(ctx, addr, follower); e != nil {
		t.Fatal(e)
	}
	check(t, follower, "MGET a b c", array(blob("1"), missing, blob("3")))
	follower.now = func() int64 { return 200 }
	check(t, follower, "GET a", missing)
	check(t, leader, "DEL c", number(1))
	if e := pull(ctx, addr, follower); e != nil {
		t.Fatal(e)
	}
	check(t, follower, "EXISTS a c", number(0))
	cancel()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("leader leaked")
	}
}
