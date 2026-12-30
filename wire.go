package main

import (
	"bufio"
	"errors"
	"io"
	"strconv"
	"strings"
)

const frame = 1 << 20
const bulk = 256 << 10

var malformed = errors.New("invalid or oversized RESP request")

func header(r *bufio.Reader, prefix byte) (int, error) {
	b, e := r.ReadSlice('\n')
	if e != nil {
		return 0, e
	}
	if len(b) < 4 || len(b) > 12 || b[0] != prefix || b[len(b)-2] != '\r' {
		return 0, malformed
	}
	n := 0
	for _, c := range b[1 : len(b)-2] {
		if c < '0' || c > '9' {
			return 0, malformed
		}
		n = n*10 + int(c-'0')
	}
	return n, nil
}
func readRequest(r *bufio.Reader) ([]string, error) {
	n, e := header(r, '*')
	if e != nil {
		return nil, e
	}
	if n < 1 || n > 128 {
		return nil, malformed
	}
	left := frame - 12
	a := make([]string, n)
	for i := range a {
		m, e := header(r, '$')
		if e != nil {
			return nil, e
		}
		left -= m + 14
		if m > bulk || left < 0 {
			return nil, malformed
		}
		b := make([]byte, m+2)
		if _, e = io.ReadFull(r, b); e != nil {
			return nil, e
		}
		if string(b[m:]) != "\r\n" {
			return nil, malformed
		}
		a[i] = string(b[:m])
	}
	return a, nil
}
func number(i int64) string    { return ":" + strconv.FormatInt(i, 10) + "\r\n" }
func blob(s string) string     { return "$" + strconv.Itoa(len(s)) + "\r\n" + s + "\r\n" }
func array(a ...string) string { return "*" + strconv.Itoa(len(a)) + "\r\n" + strings.Join(a, "") }
func request(a ...string) string {
	b := make([]string, len(a))
	for i, s := range a {
		b[i] = blob(s)
	}
	return array(b...)
}

const missing = "$-1\r\n"
const invalid = "-ERR invalid command or arguments\r\n"

func send(w io.Writer, s string) error {
	for len(s) > 0 {
		n, e := io.WriteString(w, s)
		if e != nil {
			return e
		}
		if n == 0 {
			return io.ErrShortWrite
		}
		s = s[n:]
	}
	return nil
}
