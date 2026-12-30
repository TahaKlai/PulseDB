package main

import (
	"bufio"
	"bytes"
	"errors"
	"path/filepath"
	"strings"
	"testing"
)

type tiny struct{ b bytes.Buffer }

func (w *tiny) Write(p []byte) (int, error) { return w.b.Write(p[:min(2, len(p))]) }
func TestLimits(t *testing.T) {
	p := filepath.Join(t.TempDir(), "db")
	f, e := lockLog(p)
	if e != nil {
		t.Fatal(e)
	}
	defer f.Close()
	if g, e := lockLog(p); e == nil {
		g.Close()
		t.Fatal("shared log")
	}
	w := new(tiny)
	if send(w, "abcdef") != nil || w.b.String() != "abcdef" {
		t.Fatal("partial write")
	}
	for _, bad := range []string{"*129\r\n", "*1\r\n$262145\r\n", "*1\r\n$1\r\na!!", "*1\r\n*1\r\n", request("SET", strings.Repeat("x", bulk), strings.Repeat("z", bulk), strings.Repeat("a", bulk), strings.Repeat("b", bulk))} {
		if _, e := readRequest(bufio.NewReader(strings.NewReader(bad))); e == nil {
			t.Fatal("accepted invalid request")
		}
	}
	s := newStore(100, "lru")
	check(t, s, "SET a b", ok)
	s.record = func(change) error { return errors.New("disk") }
	check(t, s, "SET c d", "-ERR log write failed\r\n")
	check(t, s, "GET a", blob("b"))
	if s.Evicted != 0 || !s.Failed {
		t.Fatal(s.stats)
	}
}
