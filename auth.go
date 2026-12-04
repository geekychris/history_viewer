package main

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"fmt"
	"net/http"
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
	if err := os.WriteFile(path, []byte(token+"\n"), 0o600); err != nil {
		return "", fmt.Errorf("write token: %w", err)
	}
	if err := os.Chmod(path, 0o600); err != nil {
		return "", fmt.Errorf("chmod token: %w", err)
	}
	return token, nil
}

// requireToken rejects /api/ requests that do not carry the token, either as
// "Authorization: Bearer <token>" or "X-HV-Token: <token>". The static index
// page is served without it; it contains no history data. No CORS headers are
// ever set, so other origins cannot read responses.
func requireToken(token string, next http.Handler) http.Handler {
	want := []byte(token)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/") {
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
