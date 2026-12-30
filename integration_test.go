package main

import (
	"bufio"
	"context"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func serveTest(t *testing.T) (string, func()) {
	l, e := net.Listen("tcp4", address(0))
	if e != nil {
		t.Fatal(e)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- tcp(ctx, l, newStore(frame, "lru")) }()
	return l.Addr().String(), func() {
		cancel()
		select {
		case e := <-done:
			if e != nil {
				t.Fatal(e)
			}
		case <-time.After(2 * time.Second):
			t.Fatal("leaked handlers")
		}
	}
}
func TestNetwork(t *testing.T) {
	before := runtime.NumGoroutine()
	addr, stop := serveTest(t)
	dial := func() net.Conn {
		c, e := net.Dial("tcp", addr)
		if e != nil {
			t.Fatal(e)
		}
		c.SetDeadline(time.Now().Add(3 * time.Second))
		return c
	}
	a, b := dial(), dial()
	defer a.Close()
	defer b.Close()
	expect := func(c net.Conn, s string) {
		buf := make([]byte, len(s))
		if _, e := io.ReadFull(c, buf); e != nil || string(buf) != s {
			t.Fatalf("%q %v", buf, e)
		}
	}
	send(a, request("SUBSCRIBE", "x"))
	expect(a, array(blob("subscribe"), blob("x"), number(1)))
	send(b, request("PUBLISH", "x", "hi")+request("PING"))
	expect(b, number(1)+"+PONG\r\n")
	expect(a, request("message", "x", "hi"))
	send(a, request("UNSUBSCRIBE"))
	expect(a, array(blob("unsubscribe"), blob("x"), number(0)))
	slow := dial()
	defer slow.Close()
	send(slow, request("SET", "k", strings.Repeat("v", bulk))+strings.Repeat(request("GET", "k"), 100))
	send(b, request("PING"))
	expect(b, "+PONG\r\n")
	stop()
	for range 50 {
		if runtime.NumGoroutine() <= before+1 {
			return
		}
		time.Sleep(time.Millisecond * 10)
	}
	t.Fatal("goroutine growth")
}
func TestLog(t *testing.T) {
	p := filepath.Join(t.TempDir(), "test")
	s := newStore(132, "lru")
	s.now = func() int64 { return 100 }
	f, e := openLog(s, p, "always", false)
	if e != nil {
		t.Fatal(e)
	}
	check(t, s, "SET a 1", ok)
	check(t, s, "SET b 2", ok)
	check(t, s, "GET a", blob("1"))
	check(t, s, "SET c 3 PX 1", ok)
	f.WriteString("PDB")
	f.Close()
	s = newStore(132, "lru")
	f, e = openLog(s, p, "os", true)
	if e != nil {
		t.Fatal(e)
	}
	check(t, s, "MGET a b c", array(blob("1"), missing, missing))
	f.Close()
	data, _ := os.ReadFile(p)
	data[len(data)-1] ^= 1
	os.WriteFile(p, data, 0600)
	if _, e = openLog(newStore(132, "lru"), p, "os", false); e == nil {
		t.Fatal("accepted corruption")
	}
}
func TestRestart(t *testing.T) {
	if os.Getenv("PULSE_CHILD") == "1" {
		os.Args = append([]string{"test", "server"}, strings.Split(os.Getenv("PULSE_ARGS"), "|")...)
		if e := run(); e != nil {
			t.Fatal(e)
		}
		return
	}
	path := filepath.Join(t.TempDir(), "db")
	for _, cmd := range [][]string{{"SET", "proof", "alive"}, {"GET", "proof"}} {
		l, e := net.Listen("tcp4", address(0))
		if e != nil {
			t.Fatal(e)
		}
		addr := l.Addr().String()
		_, port, _ := net.SplitHostPort(addr)
		l.Close()
		p := exec.Command(os.Args[0], "-test.run=^TestRestart$")
		p.Env = append(os.Environ(), "PULSE_CHILD=1", "PULSE_ARGS=-web|0|-port|"+port+"|-aof|"+path)
		if e = p.Start(); e != nil {
			t.Fatal(e)
		}
		func() {
			defer func() { p.Process.Kill(); p.Wait() }()
			var c net.Conn
			for range 100 {
				c, e = net.DialTimeout("tcp", addr, time.Millisecond*50)
				if e == nil {
					break
				}
				time.Sleep(time.Millisecond * 20)
			}
			if e != nil {
				t.Fatal(e)
			}
			defer c.Close()
			c.SetDeadline(time.Now().Add(2 * time.Second))
			send(c, request(cmd...))
			v, e := reply(bufio.NewReader(c), 0)
			if e != nil || cmd[0] == "GET" && v != "alive" {
				t.Fatal(v, e)
			}
		}()
	}
}
