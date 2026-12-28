package terminal

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"

	"github.com/egoist/mygo"
	"github.com/xchacha20-poly1305/ancale/internal/terminal/internal/vt"
)

var load struct {
	once sync.Once
	path string
	err  error
}

// Load loads libghostty-vt once from LibraryPath. New calls it; call it
// earlier to report a missing library before showing a terminal.
func Load() error {
	load.once.Do(func() {
		if !vt.Supported {
			load.err = fmt.Errorf("terminal: not supported on %s/%s", runtime.GOOS, runtime.GOARCH)
			return
		}
		load.path, load.err = LibraryPath()
		if load.err == nil {
			load.err = vt.Load(load.path)
		}
	})
	return load.err
}

// LibraryPath returns the libghostty-vt library path without ever downloading
// anything at runtime:
//
//   - $MYGO_GHOSTTY_VT when set;
//   - on Linux, a private copy beside the executable, then the system "libghostty-vt.so" resolved via dlopen;
//   - on macOS and other desktop platforms, the bundled library in
//     mygo.PathResources (e.g. Contents/Resources/libghostty-vt.dylib) or next
//     to the executable.
func LibraryPath() (string, error) {
	if p := os.Getenv("MYGO_GHOSTTY_VT"); p != "" {
		return p, nil
	}
	name := platformLibraryName()
	if runtime.GOOS == "linux" {
		if exe, err := os.Executable(); err == nil {
			private := filepath.Join(filepath.Dir(exe), name)
			if info, err := os.Stat(private); err == nil && info.Mode().IsRegular() {
				return private, nil
			}
		}
		return name, nil
	}
	if runtime.GOOS == "android" {
		return name, nil
	}
	var dirs []string
	if dir, err := mygo.App.Path(mygo.PathResources); err == nil {
		dirs = append(dirs, dir)
	}
	if exe, err := os.Executable(); err == nil {
		exeDir := filepath.Dir(exe)
		if runtime.GOOS == "ios" {
			stem := strings.TrimSuffix(name, ".dylib")
			fwBin := filepath.Join(exeDir, "Frameworks", stem+".framework", stem)
			if _, err := os.Stat(fwBin); err == nil {
				return fwBin, nil
			}
		}
		dirs = append(dirs, exeDir)
	}
	for _, dir := range dirs {
		p := filepath.Join(dir, name)
		if _, err := os.Stat(p); err == nil {
			return p, nil
		}
	}
	return "", fmt.Errorf("terminal: %s not found in app resources or executable directory", name)
}

func platformLibraryName() string {
	switch runtime.GOOS {
	case "darwin", "ios":
		return "libghostty-vt.dylib"
	case "windows":
		return "ghostty-vt.dll"
	default:
		return "libghostty-vt.so"
	}
}
