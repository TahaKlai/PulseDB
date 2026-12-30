package main

import (
	"net/http/httptest"
	"strings"
	"testing"
)

func TestIsolation(t *testing.T) {
	s := newStore(1024, "lru")
	s.exec("SET", "secret", "sensitive")
	d := newStore(240, "lru")
	h := console("127.0.0.1:50922", s, d).Handler
	for _, o := range []string{"", "http://evil.test", "http://127.0.0.1:50922"} {
		r := httptest.NewRequest("POST", "http://127.0.0.1:50922/api", strings.NewReader(`{"Args":["SET","x","private"]}`))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Origin", o)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if (w.Code == 200) != (o == "http://127.0.0.1:50922") || strings.Contains(w.Body.String(), "private") || strings.Contains(w.Body.String(), "secret") {
			t.Fatal(w.Code, w.Body.String())
		}
	}
	check(t, s, "GET x", missing)
	check(t, d, "GET x", blob("private"))
}
