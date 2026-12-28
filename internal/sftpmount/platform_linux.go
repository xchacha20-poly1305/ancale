package sftpmount

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// DefaultBaseDir returns the default parent directory for SFTP mountpoints.
func DefaultBaseDir() string {
	if runtimeDir := os.Getenv("XDG_RUNTIME_DIR"); runtimeDir != "" {
		return filepath.Join(runtimeDir, "ancale", "sftp")
	}
	return filepath.Join(os.TempDir(), "ancale", "sftp")
}

func lazyUnmountWithTimeout(mountPoint string, timeout time.Duration) error {
	if mountPoint == "" || timeout <= 0 {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	cmds := [][]string{
		{"fusermount3", "-u", "-z", mountPoint},
		{"fusermount", "-u", "-z", mountPoint},
		{"umount", "-l", mountPoint},
	}
	var lastErr error
	for _, args := range cmds {
		cmd := exec.CommandContext(ctx, args[0], args[1:]...)
		if out, err := cmd.CombinedOutput(); err == nil {
			return nil
		} else {
			lastErr = fmt.Errorf("%s: %w (%s)", args[0], err, strings.TrimSpace(string(out)))
		}
	}
	return lastErr
}
