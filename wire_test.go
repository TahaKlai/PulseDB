package main

import (
	"bufio"
	"reflect"
	"strings"
	"testing"
	"testing/iotest"
)

func TestPipeline(t *testing.T) {
	a := []string{"SET", "\x00", "a\r\nb"}
	r := bufio.NewReader(iotest.OneByteReader(strings.NewReader(request(a...) + request(a...))))
	for range 2 {
		v, e := readRequest(r)
		if e != nil || !reflect.DeepEqual(v, a) {
			t.Fatal(v, e)
		}
	}
}
func FuzzRequest(f *testing.F) {
	for _, s := range []string{request("GET", "x"), "*1\r\n$999999\r\n", "*0\r\n", "*1\r\n*1\r\n"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		a, e := readRequest(bufio.NewReader(strings.NewReader(s)))
		if e == nil && !strings.HasPrefix(s, request(a...)) {
			b, e := readRequest(bufio.NewReader(strings.NewReader(request(a...))))
			if e != nil || !reflect.DeepEqual(a, b) {
				t.Fatal(a)
			}
		}
	})
}
