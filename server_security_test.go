package main

import (
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// TestStartIsLocalOnlyAndAuthenticated boots the real server with a default
// config (no extra flags) and checks the HISTVW-2 requirements: it must not
// be reachable on non-loopback addresses, must not send a wildcard CORS
// header, and must refuse API calls that carry no token.
func TestStartIsLocalOnlyAndAuthenticated(t *testing.T) {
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
	go NewServer(cfg).Start()

	base := fmt.Sprintf("http://127.0.0.1:%d", port)
	up := false
	for i := 0; i < 100; i++ {
		if c, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", port), 100*time.Millisecond); err == nil {
			c.Close()
			up = true
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if !up {
		t.Fatal("server did not start")
	}

	t.Run("not reachable on non-loopback address", func(t *testing.T) {
		addrs, _ := net.InterfaceAddrs()
		tried := false
		for _, a := range addrs {
			ipn, ok := a.(*net.IPNet)
			if !ok || ipn.IP.IsLoopback() || ipn.IP.To4() == nil {
				continue
			}
			tried = true
			c, err := net.DialTimeout("tcp", fmt.Sprintf("%s:%d", ipn.IP, port), time.Second)
			if err == nil {
				c.Close()
				t.Errorf("server reachable on %s:%d; must bind 127.0.0.1 only", ipn.IP, port)
			}
		}
		if !tried {
			t.Skip("no non-loopback IPv4 interface to probe")
		}
	})

	t.Run("no wildcard CORS header", func(t *testing.T) {
		req, _ := http.NewRequest(http.MethodGet, base+"/api/stats", nil)
		req.Header.Set("Origin", "http://evil.example")
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		if v := resp.Header.Get("Access-Control-Allow-Origin"); v != "" {
			t.Errorf("Access-Control-Allow-Origin = %q, want none", v)
		}
	})

	t.Run("API without token is 401", func(t *testing.T) {
		for _, p := range []string{"/api/sessions", "/api/stats", "/api/config"} {
			resp, err := http.Get(base + p)
			if err != nil {
				t.Fatal(err)
			}
			resp.Body.Close()
			if resp.StatusCode != http.StatusUnauthorized {
				t.Errorf("GET %s without token = %d, want 401", p, resp.StatusCode)
			}
		}
	})
}
