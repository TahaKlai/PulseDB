package main

import (
	"bufio"
	"context"
	"errors"
	"hash/crc32"
	"io"
	"log"
	"net"
	"time"
)

const maxReplica = 64 << 20
const stale = "-ERR replica not synchronized\r\n"
const readOnly = "-READONLY follower rejects writes\r\n"

// Copy immutable references under lock and perform all network I/O outside it.
func (s *store) snapshot() []value {
	s.Lock()
	defer s.Unlock()
	s.sweep(-1, s.now())
	rows := make([]value, 0, s.Keys)
	for p := s.order.Back(); p != nil; p = p.Prev() {
		rows = append(rows, p.Value.(value))
	}
	return rows
}

func writeSnapshot(out io.Writer, rows []value) error {
	w := bufio.NewWriter(out)
	crc := crc32.NewIEEE()
	stream := io.MultiWriter(w, crc)
	var header [16]byte
	copy(header[:], "PDS1")
	be.PutUint32(header[4:], uint32(len(rows)))
	if _, e := stream.Write(header[:8]); e != nil {
		return e
	}
	for _, v := range rows {
		be.PutUint32(header[:], uint32(len(v.Key)))
		be.PutUint32(header[4:], uint32(len(v.Data)))
		be.PutUint64(header[8:], uint64(v.Until))
		if _, e := stream.Write(header[:]); e != nil {
			return e
		}
		if e := send(stream, v.Key); e != nil {
			return e
		}
		if e := send(stream, v.Data); e != nil {
			return e
		}
	}
	be.PutUint32(header[:], crc.Sum32())
	if _, e := w.Write(header[:4]); e != nil {
		return e
	}
	return w.Flush()
}

func readSnapshot(in io.Reader, limit int) ([]value, error) {
	r := bufio.NewReader(in)
	crc := crc32.NewIEEE()
	stream := io.TeeReader(r, crc)
	var h [16]byte
	if _, e := io.ReadFull(stream, h[:8]); e != nil {
		return nil, e
	}
	count := int(be.Uint32(h[4:]))
	if string(h[:4]) != "PDS1" || count > limit/64 {
		return nil, errors.New("invalid snapshot or insufficient budget")
	}
	rows := make([]value, 0, count)
	seen := make(map[string]bool)
	for range count {
		if _, e := io.ReadFull(stream, h[:]); e != nil {
			return nil, e
		}
		k, n, d := int(be.Uint32(h[:])), int(be.Uint32(h[4:])), int64(be.Uint64(h[8:]))
		limit -= k + n + 64
		if k > bulk || n > bulk || d < 0 || limit < 0 {
			return nil, errors.New("invalid entry or insufficient budget")
		}
		b := make([]byte, k+n)
		if _, e := io.ReadFull(stream, b); e != nil {
			return nil, e
		}
		key := string(b[:k])
		if seen[key] {
			return nil, errors.New("duplicate replica key")
		}
		seen[key] = true
		rows = append(rows, value{Key: key, Data: string(b[k:]), Until: d})
	}
	if _, e := io.ReadFull(r, h[:4]); e != nil {
		return nil, e
	}
	if be.Uint32(h[:]) != crc.Sum32() {
		return nil, errors.New("snapshot checksum mismatch")
	}
	return rows, nil
}

func lead(ctx context.Context, l net.Listener, s *store) {
	stop := context.AfterFunc(ctx, func() { l.Close() })
	defer stop()
	for {
		c, e := l.Accept()
		if e != nil {
			return
		}
		stopConn := context.AfterFunc(ctx, func() { c.Close() })
		c.SetDeadline(time.Now().Add(5 * time.Second))
		var req [6]byte
		if _, e = io.ReadFull(c, req[:]); e == nil && string(req[:]) == "PULL1\n" {
			_ = writeSnapshot(c, s.snapshot())
		}
		stopConn()
		c.Close()
	}
}

func pull(ctx context.Context, addr string, s *store) error {
	dial := net.Dialer{Timeout: time.Second}
	c, e := dial.DialContext(ctx, "tcp4", addr)
	if e != nil {
		return e
	}
	defer c.Close()
	stop := context.AfterFunc(ctx, func() { c.Close() })
	defer stop()
	c.SetDeadline(time.Now().Add(5 * time.Second))
	if e = send(c, "PULL1\n"); e != nil {
		return e
	}
	rows, e := readSnapshot(c, s.Limit)
	if e != nil {
		return e
	}
	s.Lock()
	defer s.Unlock()
	s.order.Init()
	clear(s.data)
	s.Used = 0
	s.Keys = 0
	now := s.now()
	for i := range rows {
		v := &rows[i]
		if v.Until == 0 || v.Until > now {
			s.apply(change{Put: v})
		}
	}
	s.synced = true
	return nil
}

func follow(ctx context.Context, addr string, s *store) {
	var failed bool
	for {
		e := pull(ctx, addr, s)
		if ctx.Err() != nil {
			return
		}
		if e != nil {
			s.Lock()
			s.synced = false
			s.Unlock()
			if !failed {
				log.Print("replica unavailable: ", e)
			}
		} else if failed {
			log.Print("replica resynchronized")
		}
		failed = e != nil
		select {
		case <-ctx.Done():
			return
		case <-time.After(time.Second):
		}
	}
}
