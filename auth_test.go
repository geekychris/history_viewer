package main

import (
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"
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
	cases := []struct {
		name string
		path string
		hdr  map[string]string
		want int
	}{
		{"api no token", "/api/stats", nil, 401},
		{"api wrong token", "/api/stats", map[string]string{"X-HV-Token": "wrong"}, 401},
		{"api header token", "/api/stats", map[string]string{"X-HV-Token": "secret"}, 200},
		{"api bearer token", "/api/stats", map[string]string{"Authorization": "Bearer secret"}, 200},
		{"api wrong bearer", "/api/stats", map[string]string{"Authorization": "Bearer nope"}, 401},
		{"non-api route is gated too", "/debug/anything", nil, 401},
		{"index is open", "/", nil, 200},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			req := httptest.NewRequest("GET", c.path, nil)
			for k, v := range c.hdr {
				req.Header.Set(k, v)
			}
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			if rec.Code != c.want {
				t.Errorf("%s = %d, want %d", c.path, rec.Code, c.want)
			}
			if rec.Header().Get("Access-Control-Allow-Origin") != "" {
				t.Error("unexpected ACAO header")
			}
		})
	}
}

func TestTokenLooseModeIsTightened(t *testing.T) {
	home := t.TempDir()
	a, err := LoadOrCreateToken(home)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(TokenPath(home), 0o644); err != nil {
		t.Fatal(err)
	}
	b, err := LoadOrCreateToken(home)
	if err != nil || a != b {
		t.Fatalf("token changed or errored: %v", err)
	}
	st, _ := os.Stat(TokenPath(home))
	if st.Mode().Perm() != 0o600 {
		t.Errorf("mode = %o, want 600", st.Mode().Perm())
	}
}

func TestHostGuard(t *testing.T) {
	ok := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(200) })
	cases := []struct {
		bind, host string
		want       int
	}{
		{"127.0.0.1", "127.0.0.1:8080", 200},
		{"127.0.0.1", "localhost:8080", 200},
		{"127.0.0.1", "[::1]:8080", 200},
		{"127.0.0.1", "evil.example:8080", 403},
		{"192.168.1.5", "192.168.1.5:8080", 200},
		{"192.168.1.5", "evil.example", 403},
		{"0.0.0.0", "anything.example", 200},
	}
	for _, c := range cases {
		req := httptest.NewRequest("GET", "/", nil)
		req.Host = c.host
		rec := httptest.NewRecorder()
		hostGuard(c.bind, ok).ServeHTTP(rec, req)
		if rec.Code != c.want {
			t.Errorf("bind %s host %s = %d, want %d", c.bind, c.host, rec.Code, c.want)
		}
	}
}

func TestBindAddressConfigOverride(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	if err := os.WriteFile(filepath.Join(home, ".history_viewer.json"), []byte(`{"bind_address":"0.0.0.0"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := LoadConfig()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.BindAddr != "0.0.0.0" || BindHost(cfg) != "0.0.0.0" {
		t.Errorf("BindAddr = %q", cfg.BindAddr)
	}
	if got := BindHost(&Config{}); got != "127.0.0.1" {
		t.Errorf("default BindHost = %q", got)
	}
}

func TestDeepLinkURL(t *testing.T) {
	cfg := &Config{Port: 9910}
	if got, want := DeepLinkURL(cfg, "abc", "/a b"), "http://127.0.0.1:9910/?dir=%2Fa+b#token=abc"; got != want {
		t.Errorf("got %q want %q", got, want)
	}
	cfg.BindAddr = "0.0.0.0"
	if got := DeepLinkURL(cfg, "abc", ""); got != "http://127.0.0.1:9910/#token=abc" {
		t.Errorf("wildcard: %q", got)
	}
	cfg.BindAddr = "192.168.1.5"
	if got := DeepLinkURL(cfg, "abc", ""); got != "http://192.168.1.5:9910/#token=abc" {
		t.Errorf("bound: %q", got)
	}
}

func TestServerAcceptsValidTokenEndToEnd(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	hist := filepath.Join(home, ".zsh_history")
	if err := os.WriteFile(hist, []byte(": 1700000000:0;ls\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := l.Addr().(*net.TCPAddr).Port
	l.Close()
	cfg := &Config{HistoryFile: hist, HomeDir: home, Port: port, SessionTimeout: 30 * time.Minute}
	go func() { _ = NewServer(cfg).Start() }()

	token, err := LoadOrCreateToken(home)
	if err != nil {
		t.Fatal(err)
	}
	base := fmt.Sprintf("http://127.0.0.1:%d", port)
	get := func(path, tok string) (int, string) {
		req, _ := http.NewRequest("GET", base+path, nil)
		if tok != "" {
			req.Header.Set("X-HV-Token", tok)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			return 0, ""
		}
		defer resp.Body.Close()
		return resp.StatusCode, resp.Header.Get("Access-Control-Allow-Origin")
	}
	deadline := time.Now().Add(5 * time.Second)
	for {
		if code, _ := get("/api/stats", token); code != 0 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("server did not start")
		}
		time.Sleep(50 * time.Millisecond)
	}
	for _, path := range []string{"/api/stats", "/api/export?format=json"} {
		if code, acao := get(path, token); code != 200 || acao != "" {
			t.Errorf("%s with token = %d acao %q", path, code, acao)
		}
		if code, _ := get(path, ""); code != 401 {
			t.Errorf("%s without token = %d", path, code)
		}
	}
}
