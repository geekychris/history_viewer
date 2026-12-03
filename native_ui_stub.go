//go:build !native

package main

import "errors"

// errNativeUnavailable is returned by the headless stub NativeUI.
var errNativeUnavailable = errors.New("native UI not compiled in: rebuild with -tags native (requires cgo and a C toolchain)")

// NativeUI is a stub used when the binary is built without the native tag.
type NativeUI struct{}

// NewNativeUI returns a stub; Start always fails.
func NewNativeUI(config *Config) *NativeUI { return &NativeUI{} }

// Start reports that the native UI is not available in this build.
func (ui *NativeUI) Start() error { return errNativeUnavailable }
