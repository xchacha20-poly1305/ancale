//go:build !linux

package main

import (
	"fmt"

	"github.com/xchacha20-poly1305/ancale/internal/terminal"
)

func loadTerminalLibrary() error {
	if err := terminal.Load(); err != nil {
		return fmt.Errorf("%s: %w", translate("SSH terminal is unavailable"), err)
	}
	return nil
}
