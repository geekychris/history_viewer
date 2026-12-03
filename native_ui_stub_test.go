//go:build !native

package main

import (
	"strings"
	"testing"
)

func TestNativeUIStubStartErrors(t *testing.T) {
	cases := []struct {
		name string
		cfg  *Config
	}{
		{"empty config", &Config{}},
		{"nil config", nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := NewNativeUI(tc.cfg).Start()
			if err == nil {
				t.Fatal("expected error from stub Start")
			}
			if !strings.Contains(err.Error(), "-tags native") {
				t.Fatalf("error should mention -tags native, got %q", err)
			}
		})
	}
}
