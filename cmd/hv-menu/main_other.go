//go:build !darwin

package main

import (
	"fmt"
	"os"
)

func main() {
	fmt.Fprintln(os.Stderr, "hv-menu is a macOS-only menu-bar helper")
	os.Exit(1)
}
