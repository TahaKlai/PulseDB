package main

import (
	"bufio"
	"embed"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io/fs"
	"net/http"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

//go:embed web/*
var assets embed.FS

type row struct {
	Name, Preview string
	Bytes, TTL    int64
}
type snapshot struct {
	stats
	P50, P95, P99 int64
	Rows          []row
	Victim        string
}

func preview(v string) string {
	if !utf8.ValidString(v) || strings.IndexFunc(v, func(r rune) bool { return !unicode.IsPrint(r) }) >= 0 {
		return "hex " + hex.EncodeToString([]byte(v)[:min(24, len(v))])
	}
	if len(v) > 80 {
		return strings.ToValidUTF8(v[:80], "") + "…"
	}
	return v
}
func (s *store) view(demo, reveal bool) snapshot {
	s.Lock()
	defer s.Unlock()
	now := s.now()
	if demo {
		s.sweep(-1, now)
	}
	a := s.latency
	v := a[:min(s.Calls, 1024)]
	slices.Sort(v)
	out := snapshot{stats: s.stats, P50: percentile(v, 50), P95: percentile(v, 95), P99: percentile(v, 99)}
	if demo {
		out.Victim = preview(s.lastVictim)
		for p := s.order.Front(); p != nil; p = p.Next() {
			x := p.Value.(value)
			ttl := int64(-1)
			if x.Until != 0 {
				ttl = x.Until - now
			}
			val := "••••"
			if reveal {
				val = preview(x.Data)
			}
			out.Rows = append(out.Rows, row{preview(x.Key), val, int64(x.size()), ttl})
		}
	}
	return out
}
func (s *store) reset() {
	s.Lock()
	defer s.Unlock()
	s.order.Init()
	clear(s.data)
	s.lastVictim = ""
	s.stats = stats{Policy: s.Policy, Limit: s.Limit, Persistence: "off"}
}
func console(host string, real, demo *store) *http.Server {
	root, _ := fs.Sub(assets, "web")
	files := http.FileServer(http.FS(root))
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Security-Policy", "default-src 'self'; frame-ancestors 'none'; object-src 'none'; base-uri 'none'")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Cache-Control", "no-store")
		origin := r.Header.Get("Origin")
		if r.Host != host || origin != "" && origin != "http://"+host {
			http.Error(w, "local only", 403)
			return
		}
		if r.URL.Path != "/api" {
			if r.Method != "GET" {
				http.Error(w, "GET only", 405)
				return
			}
			files.ServeHTTP(w, r)
			return
		}
		if r.Method != "POST" || origin != "http://"+host || r.Header.Get("Content-Type") != "application/json" {
			http.Error(w, "local POST only", 403)
			return
		}
		var q struct {
			Args          []string
			Reset, Reveal bool
		}
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&q) != nil || len(q.Args) > 128 {
			http.Error(w, "bad request", 400)
			return
		}
		result := ""
		if q.Reset {
			demo.reset()
			result = "Demo cleared"
		} else if len(q.Args) > 0 {
			raw := demo.exec(q.Args...)
			v, e := reply(bufio.NewReader(strings.NewReader(raw)), 0)
			if e != nil {
				result = e.Error()
			} else {
				result = fmt.Sprintf("%q", v)
				if raw[0] != '$' {
					result = v
				}
			}
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{"demo": demo.view(true, q.Reveal), "server": real.view(false, false), "result": result})
	})
	return &http.Server{Handler: h, ReadTimeout: 4 * time.Second, WriteTimeout: 4 * time.Second, IdleTimeout: 10 * time.Second, MaxHeaderBytes: 8192}
}
