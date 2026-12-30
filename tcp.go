package main

import (
	"bufio"
	"context"
	"net"
	"strings"
	"sync"
	"time"
)

type hub struct {
	sync.Mutex
	subs map[*client]string
}
type client struct {
	net.Conn
	out chan string
}

func (c *client) enqueue(r string) bool {
	select {
	case c.out <- r:
		return true
	default:
		c.Close()
		return false
	}
}
func (h *hub) route(c *client, a []string) (string, bool) {
	cmd := strings.ToUpper(a[0])
	h.Lock()
	defer h.Unlock()
	ch, on := h.subs[c]
	switch cmd {
	case "SUBSCRIBE":
		if len(a) != 2 || len(a[1]) > 256 || on && ch != a[1] {
			return invalid, true
		}
		h.subs[c] = a[1]
		c.enqueue(array(blob("subscribe"), blob(a[1]), number(1)))
		return "", true
	case "UNSUBSCRIBE":
		if len(a) > 2 || !on || len(a) == 2 && a[1] != ch {
			return invalid, true
		}
		delete(h.subs, c)
		c.enqueue(array(blob("unsubscribe"), blob(ch), number(0)))
		return "", true
	case "PUBLISH":
		if len(a) != 3 || len(a[1]) > 256 || on {
			return invalid, true
		}
		var n int64
		msg := array(blob("message"), blob(a[1]), blob(a[2]))
		for peer, topic := range h.subs {
			if topic == a[1] && peer.enqueue(msg) {
				n++
			}
		}
		return number(n), true
	}
	return invalid, on
}
func (h *hub) serve(ctx context.Context, conn net.Conn, s *store) {
	c := &client{conn, make(chan string, 8)}
	stop := context.AfterFunc(ctx, func() { conn.Close() })
	defer stop()
	done := make(chan struct{})
	go func() {
		defer close(done)
		defer conn.Close()
		for reply := range c.out {
			conn.SetWriteDeadline(time.Now().Add(3 * time.Second))
			if send(conn, reply) != nil {
				return
			}
		}
	}()
	defer func() { h.Lock(); delete(h.subs, c); close(c.out); h.Unlock(); <-done }()
	r := bufio.NewReader(conn)
	for {
		conn.SetReadDeadline(time.Now().Add(60 * time.Second))
		a, e := readRequest(r)
		if e != nil {
			return
		}
		reply, handled := h.route(c, a)
		if !handled {
			reply = s.exec(a...)
		}
		if reply != "" {
			select {
			case c.out <- reply:
			case <-done:
				return
			case <-ctx.Done():
				return
			}
		}
	}
}
func tcp(ctx context.Context, l net.Listener, s *store) error {
	h := hub{subs: map[*client]string{}}
	slots := make(chan struct{}, 64)
	var wg sync.WaitGroup
	ctx, cancel := context.WithCancel(ctx)
	defer wg.Wait()
	defer cancel()
	stop := context.AfterFunc(ctx, func() { l.Close() })
	defer stop()
	for {
		c, e := l.Accept()
		if e != nil {
			if ctx.Err() != nil {
				return nil
			}
			return e
		}
		select {
		case slots <- struct{}{}:
			wg.Go(func() { defer func() { <-slots }(); h.serve(ctx, c, s) })
		default:
			c.Close()
		}
	}
}
