//go:build linux

package main

import (
	"fmt"

	"github.com/xchacha20-poly1305/ancale/internal/terminal"
)

func loadTerminalLibrary() error {
	if err := terminal.Load(); err != nil {
		name, _ := terminal.LibraryPath()
		return fmt.Errorf("%s (%s): %w", translate("SSH terminal is unavailable because libghostty-vt.so could not be loaded"), name, err)
	}
	return nil
}
