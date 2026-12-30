package main

import (
	"bytes"
	"encoding/binary"
	"encoding/gob"
	"fmt"
	"hash/crc32"
	"io"
	"log"
	"os"
	"path/filepath"
)

var be = binary.BigEndian

func appendRecord(f *os.File, c change, sync bool) error {
	var b bytes.Buffer
	b.Write(make([]byte, 16))
	if e := gob.NewEncoder(&b).Encode(c); e != nil {
		return e
	}
	p := b.Bytes()
	copy(p, "PDB1")
	be.PutUint32(p[4:], uint32(len(p)-16))
	be.PutUint32(p[8:], crc32.ChecksumIEEE(p[:8]))
	be.PutUint32(p[12:], crc32.ChecksumIEEE(p[16:]))
	if _, e := f.Write(p); e != nil {
		return e
	}
	if sync {
		return f.Sync()
	}
	return nil
}
func replay(f *os.File, s *store) error {
	var pos int64
	var h [16]byte
	tail := func() error {
		log.Printf("discarding incomplete tail at %d", pos)
		if e := f.Truncate(pos); e != nil {
			return e
		}
		_, e := f.Seek(pos, 0)
		return e
	}
	for {
		_, e := io.ReadFull(f, h[:])
		if e == io.EOF {
			break
		}
		if e == io.ErrUnexpectedEOF {
			return tail()
		}
		if e != nil {
			return e
		}
		n := be.Uint32(h[4:])
		if string(h[:4]) != "PDB1" || n > 8*frame || be.Uint32(h[8:]) != crc32.ChecksumIEEE(h[:8]) {
			return fmt.Errorf("bad log header at %d", pos)
		}
		p := make([]byte, n)
		_, e = io.ReadFull(f, p)
		if e == io.EOF || e == io.ErrUnexpectedEOF {
			return tail()
		}
		if e != nil {
			return e
		}
		var c change
		if crc32.ChecksumIEEE(p) != be.Uint32(h[12:]) || gob.NewDecoder(bytes.NewReader(p)).Decode(&c) != nil {
			return fmt.Errorf("corrupt record at %d", pos)
		}
		s.apply(c)
		pos += int64(n) + 16
	}
	return nil
}
func openLog(s *store, path, policy string, compact bool) (*os.File, error) {
	f, e := os.OpenFile(path, os.O_RDWR|os.O_CREATE, 0600)
	if e != nil {
		return nil, e
	}
	fail := func(e error) (*os.File, error) { f.Close(); return nil, e }
	if e = replay(f, s); e != nil {
		return fail(e)
	}
	s.sweep(-1, s.now())
	if s.Used > s.Limit {
		return fail(fmt.Errorf("recovered data exceeds budget"))
	}
	if compact {
		tmp, e := os.CreateTemp(filepath.Dir(path), ".pulsedb-*")
		if e != nil {
			return fail(e)
		}
		defer os.Remove(tmp.Name())
		for p := s.order.Back(); p != nil && e == nil; p = p.Prev() {
			v := p.Value.(value)
			e = appendRecord(tmp, change{Put: &v}, false)
		}
		if e == nil {
			e = tmp.Sync()
		}
		if err := tmp.Close(); e == nil {
			e = err
		}
		if e != nil {
			return fail(e)
		}
		if e = f.Close(); e != nil {
			return nil, e
		}
		if e = os.Rename(tmp.Name(), path); e != nil {
			return nil, e
		}
		f, e = os.OpenFile(path, os.O_WRONLY|os.O_APPEND, 0600)
		if e != nil {
			return nil, e
		}
	}
	s.Persistence = policy
	s.record = func(c change) error { return appendRecord(f, c, policy == "always") }
	return f, nil
}
