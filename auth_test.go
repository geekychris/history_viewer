package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
)

func TestDefaultBindAddrIsLoopback(t *testing.T) {
	if DefaultBindAddr != "127.0.0.1" {
		t.Fatalf("DefaultBindAddr = %q", DefaultBindAddr)
	}
	t.Setenv("HOME", t.TempDir())
	cfg, err := LoadConfig()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.BindAddr != "" {
		t.Errorf("default BindAddr = %q, want empty (=> loopback)", cfg.BindAddr)
	}
}

func TestTokenFileMode600AndStable(t *testing.T) {
	home := t.TempDir()
	a, err := LoadOrCreateToken(home)
	if err != nil || len(a) < 32 {
		t.Fatalf("token %q err %v", a, err)
	}
	st, err := os.Stat(TokenPath(home))
	if err != nil {
		t.Fatal(err)
	}
	if st.Mode().Perm() != 0o600 {
		t.Errorf("mode = %o, want 600", st.Mode().Perm())
	}
	b, _ := LoadOrCreateToken(home)
	if a != b {
		t.Error("token changed between loads")
	}
}

func TestRequireToken(t *testing.T) {
	h := requireToken("secret", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(200) }))
	do := func(path string, hdr map[string]string) int {
		req := httptest.NewRequest("GET", path, nil)
		for k, v := range hdr {
			req.Header.Set(k, v)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec.Code
	}
	if c := do("/api/stats", nil); c != 401 {
		t.Errorf("no token = %d", c)
	}
	if c := do("/api/stats", map[string]string{"X-HV-Token": "wrong"}); c != 401 {
		t.Errorf("wrong token = %d", c)
	}
	if c := do("/api/stats", map[string]string{"X-HV-Token": "secret"}); c != 200 {
		t.Errorf("header token = %d", c)
	}
	if c := do("/api/stats", map[string]string{"Authorization": "Bearer secret"}); c != 200 {
		t.Errorf("bearer token = %d", c)
	}
	if c := do("/", nil); c != 200 {
		t.Errorf("index = %d", c)
	}
}
