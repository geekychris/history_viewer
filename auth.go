package main

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
)

// DefaultBindAddr is the interface the server listens on unless the user
// explicitly overrides it (--bind flag or "bind_address" in the config file).
const DefaultBindAddr = "127.0.0.1"

// TokenPath returns where the per-install API token is stored.
func TokenPath(homeDir string) string {
	return filepath.Join(homeDir, ".config", "history_viewer", "token")
}

// LoadOrCreateToken returns the per-install API token, generating it with
// mode 0600 on first use.
func LoadOrCreateToken(homeDir string) (string, error) {
	path := TokenPath(homeDir)
	if data, err := os.ReadFile(path); err == nil {
		if t := strings.TrimSpace(string(data)); t != "" {
			// Tighten a token file left with loose permissions; a failure here
			// is not fatal because the token itself is still valid.
			_ = os.Chmod(path, 0o600)
			return t, nil
		}
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return "", fmt.Errorf("create token dir: %w", err)
	}
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", fmt.Errorf("generate token: %w", err)
	}
	token := hex.EncodeToString(buf)
	// O_EXCL so two first starts cannot clobber each other's token; the loser
	// re-reads the winner's file.
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if errors.Is(err, os.ErrExist) {
		// Existing but empty/unreadable file: replace it.
		f, err = os.OpenFile(path, os.O_WRONLY|os.O_TRUNC, 0o600)
	}
	if err != nil {
		return "", fmt.Errorf("write token: %w", err)
	}
	if _, err := f.WriteString(token + "\n"); err != nil {
		f.Close()
		return "", fmt.Errorf("write token: %w", err)
	}
	if err := f.Close(); err != nil {
		return "", fmt.Errorf("write token: %w", err)
	}
	if err := os.Chmod(path, 0o600); err != nil {
		return "", fmt.Errorf("chmod token: %w", err)
	}
	return token, nil
}

// requireToken rejects every request except the static index page ("/") that
// does not carry the token, either as "Authorization: Bearer <token>" or
// "X-HV-Token: <token>". The index page contains no history data. Gating by
// exclusion means a future non-/api route is protected by default. No CORS
// headers are ever set, so other origins cannot read responses.
func requireToken(token string, next http.Handler) http.Handler {
	want := []byte(token)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			got := r.Header.Get("X-HV-Token")
			if got == "" {
				got = strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
			}
			if subtle.ConstantTimeCompare([]byte(got), want) != 1 {
				w.Header().Set("WWW-Authenticate", `Bearer realm="history_viewer"`)
				http.Error(w, "unauthorized: API token required", http.StatusUnauthorized)
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

// hostGuard is defence in depth against DNS rebinding: it only serves requests
// whose Host header names loopback or the configured bind address. When the
// user binds a wildcard address (0.0.0.0 / ::) any Host is accepted, because
// the set of valid names is unknowable.
func hostGuard(bindHost string, next http.Handler) http.Handler {
	ip := net.ParseIP(bindHost)
	if ip != nil && ip.IsUnspecified() {
		return next
	}
	allowed := map[string]bool{"127.0.0.1": true, "localhost": true, "::1": true}
	if bindHost != "" {
		allowed[strings.ToLower(bindHost)] = true
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host := r.Host
		if h, _, err := net.SplitHostPort(host); err == nil {
			host = h
		}
		host = strings.Trim(strings.ToLower(host), "[]")
		if !allowed[host] {
			http.Error(w, "forbidden: unexpected Host header", http.StatusForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// BindHost returns the effective listen host for a config.
func BindHost(c *Config) string {
	if c.BindAddr == "" {
		return DefaultBindAddr
	}
	return c.BindAddr
}

// DeepLinkURL builds a browser URL for the running server, carrying the API
// token in the fragment (never sent to the server or logged by it). dir may be
// empty. A wildcard bind address is shown as 127.0.0.1.
func DeepLinkURL(c *Config, token, dir string) string {
	host := BindHost(c)
	if ip := net.ParseIP(host); ip != nil && ip.IsUnspecified() {
		host = DefaultBindAddr
	}
	u := "http://" + net.JoinHostPort(host, fmt.Sprint(c.Port)) + "/"
	if dir != "" {
		u += "?dir=" + url.QueryEscape(dir)
	}
	return u + "#token=" + token
}
