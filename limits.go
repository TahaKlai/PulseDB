package main

import (
	"net"
	"sync"
)

// The HTTP server owns each accepted connection until Close.
type limited struct {
	net.Listener
	slots chan struct{}
}
type tracked struct {
	net.Conn
	once    sync.Once
	release func()
}

func (c *tracked) Close() error { err := c.Conn.Close(); c.once.Do(c.release); return err }
func (l limited) Accept() (net.Conn, error) {
	for {
		c, e := l.Listener.Accept()
		if e != nil {
			return nil, e
		}
		select {
		case l.slots <- struct{}{}:
			return &tracked{Conn: c, release: func() { <-l.slots }}, nil
		default:
			c.Close()
		}
	}
}
