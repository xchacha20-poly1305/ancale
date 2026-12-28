//go:build linux

package main

import (
	"strings"
	"testing"

	"github.com/xchacha20-poly1305/ancale/internal/terminal"
)

func TestTerminalLibraryPathLinux(t *testing.T) {
	t.Setenv("MYGO_GHOSTTY_VT", "")
	path, err := terminal.LibraryPath()
	if err != nil {
		t.Fatalf("terminal.LibraryPath: %v", err)
	}
	if path != "libghostty-vt.so" {
		t.Fatalf("terminal.LibraryPath = %q, want libghostty-vt.so", path)
	}

	custom := "/custom/libghostty-vt.so"
	t.Setenv("MYGO_GHOSTTY_VT", custom)
	path, err = terminal.LibraryPath()
	if err != nil {
		t.Fatalf("terminal.LibraryPath: %v", err)
	}
	if path != custom {
		t.Fatalf("terminal.LibraryPath = %q, want %q", path, custom)
	}
}

func TestLoadTerminalLibraryMissingLinux(t *testing.T) {
	missing := "/nonexistent/libghostty-vt.so"
	t.Setenv("MYGO_GHOSTTY_VT", missing)
	err := loadTerminalLibrary()
	if err == nil {
		t.Fatal("expected error when libghostty-vt.so is missing")
	}
	if !strings.Contains(err.Error(), missing) {
		t.Fatalf("error = %q, want mention of %q", err.Error(), missing)
	}
}
