//go:build ignore

// Download, verify, cross-compile (via Zig), cache, and copy libghostty-vt
// from the official release.files.ghostty.org tarball into the package.
package main

import (
	"archive/tar"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

const (
	ghosttyVTVersion = "1.1.0"
	ghosttyVTBaseURL = "https://release.files.ghostty.org/libghostty-vt/" + ghosttyVTVersion + "/"

	srcTarName   = "libghostty-vt-" + ghosttyVTVersion + ".tar.gz"
	srcTarSHA256 = "e6bc7f1299b57c74c61fbf8d8a05cc102974d0a848731dae568bb7a362eee570"

	depsTarName   = "libghostty-vt-" + ghosttyVTVersion + "-deps.tar.gz"
	depsTarSHA256 = "a4165a3ad16193a0740eb77d1b1379d43cfd90f42d42a89bf74ce21794eb5ac8"
)

var zigTargets = map[string]string{
	"linux-amd64":  "x86_64-linux-gnu.2.35",
	"linux-arm64":  "aarch64-linux-gnu.2.35",
	"darwin-arm64": "aarch64-macos",
	"darwin-amd64": "x86_64-macos",
}

func main() {
	if len(os.Args) != 3 {
		fmt.Fprintf(os.Stderr, "usage: %s <os-arch> <dest>\n", os.Args[0])
		os.Exit(2)
	}
	target, dest := os.Args[1], os.Args[2]
	zigTarget, ok := zigTargets[target]
	if !ok {
		fatal(fmt.Errorf("unsupported target %q", target))
	}

	name := "libghostty-vt.dylib"
	if strings.HasPrefix(target, "linux-") {
		name = "libghostty-vt.so"
	}
	builtCache := filepath.Join("artifacts", "cache", "libghostty-vt-"+ghosttyVTVersion, target, name)
	if _, err := os.Stat(builtCache); err != nil {
		if err := buildLibrary(zigTarget, builtCache); err != nil {
			fatal(err)
		}
	}
	if err := copyFile(builtCache, dest); err != nil {
		fatal(err)
	}
}

func buildLibrary(zigTarget, dst string) error {
	srcTar := filepath.Join("artifacts", "cache", srcTarSHA256, srcTarName)
	if err := ensureDownload(ghosttyVTBaseURL+srcTarName, srcTarSHA256, srcTar); err != nil {
		return err
	}
	depsTar := filepath.Join("artifacts", "cache", depsTarSHA256, depsTarName)
	if err := ensureDownload(ghosttyVTBaseURL+depsTarName, depsTarSHA256, depsTar); err != nil {
		return err
	}

	workDir, err := os.MkdirTemp("", "ancale-libghostty-vt-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(workDir)

	srcExtract := filepath.Join(workDir, "src")
	if err := extractTarGz(srcTar, srcExtract); err != nil {
		return fmt.Errorf("extract %s: %w", srcTarName, err)
	}
	srcDir := singleSubdirOrSelf(srcExtract)

	depsExtract := filepath.Join(workDir, "deps")
	if err := extractTarGz(depsTar, depsExtract); err != nil {
		return fmt.Errorf("extract %s: %w", depsTarName, err)
	}
	depsDir := findZigSystemDir(depsExtract)

	zigCache := filepath.Join(workDir, "zig-cache")
	if err := os.MkdirAll(zigCache, 0o755); err != nil {
		return err
	}
	if err := os.Symlink(depsDir, filepath.Join(zigCache, "p")); err != nil {
		return err
	}

	prefix := filepath.Join(workDir, "out")
	args := []string{
		"build",
		"-Demit-lib-vt",
		"-Dtarget=" + zigTarget,
		"-Doptimize=ReleaseFast",
		"-Dstrip=true",
		"--prefix", prefix,
	}
	cmd := exec.Command("zig", args...)
	cmd.Dir = srcDir
	cmd.Env = append(os.Environ(), "ZIG_GLOBAL_CACHE_DIR="+zigCache)
	cmd.Stdout = os.Stderr
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("zig %s: %w", strings.Join(args, " "), err)
	}

	built := filepath.Join(prefix, "lib", filepath.Base(dst))
	if _, err := os.Stat(built); err != nil {
		return fmt.Errorf("expected built library at %s: %w", built, err)
	}
	return copyFile(built, dst)
}

func ensureDownload(dlURL, wantHash, cachePath string) error {
	if validFile(cachePath, wantHash) {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(cachePath), 0o755); err != nil {
		return err
	}
	return downloadVerified(dlURL, wantHash, cachePath)
}

func singleSubdirOrSelf(dir string) string {
	entries, err := os.ReadDir(dir)
	if err == nil && len(entries) == 1 && entries[0].IsDir() {
		return filepath.Join(dir, entries[0].Name())
	}
	return dir
}

func findZigSystemDir(dir string) string {
	if _, err := os.Stat(filepath.Join(dir, "p")); err == nil {
		return filepath.Join(dir, "p")
	}
	sub := singleSubdirOrSelf(dir)
	if _, err := os.Stat(filepath.Join(sub, "p")); err == nil {
		return filepath.Join(sub, "p")
	}
	return sub
}

func extractTarGz(archivePath, destDir string) error {
	f, err := os.Open(archivePath)
	if err != nil {
		return err
	}
	defer f.Close()

	gz, err := gzip.NewReader(f)
	if err != nil {
		return err
	}
	defer gz.Close()

	tr := tar.NewReader(gz)
	cleanDest := filepath.Clean(destDir)
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		target := filepath.Join(cleanDest, filepath.FromSlash(hdr.Name))
		if target != cleanDest && !strings.HasPrefix(target, cleanDest+string(os.PathSeparator)) {
			return fmt.Errorf("invalid tar path %q", hdr.Name)
		}
		switch hdr.Typeflag {
		case tar.TypeDir:
			if err := os.MkdirAll(target, 0o755); err != nil {
				return err
			}
		case tar.TypeReg:
			if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
				return err
			}
			out, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, os.FileMode(hdr.Mode)&0o777|0o600)
			if err != nil {
				return err
			}
			_, copyErr := io.Copy(out, tr)
			closeErr := out.Close()
			if copyErr != nil {
				return copyErr
			}
			if closeErr != nil {
				return closeErr
			}
		case tar.TypeSymlink:
			if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
				return err
			}
			if err := os.Symlink(hdr.Linkname, target); err != nil {
				return err
			}
		}
	}
}

func validFile(path, wantHash string) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return false
	}
	return hex.EncodeToString(h.Sum(nil)) == wantHash
}

func downloadVerified(dlURL, wantHash, dst string) error {
	client := &http.Client{Timeout: 5 * time.Minute}
	resp, err := client.Get(dlURL)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("download %s: %s", dlURL, resp.Status)
	}

	tmp := dst + ".tmp"
	f, err := os.OpenFile(tmp, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return err
	}
	h := sha256.New()
	_, err = io.Copy(io.MultiWriter(f, h), resp.Body)
	closeErr := f.Close()
	if err != nil {
		_ = os.Remove(tmp)
		return err
	}
	if closeErr != nil {
		_ = os.Remove(tmp)
		return closeErr
	}
	gotHash := hex.EncodeToString(h.Sum(nil))
	if gotHash != wantHash {
		_ = os.Remove(tmp)
		return fmt.Errorf("sha256 mismatch for %s: got %s want %s", dlURL, gotHash, wantHash)
	}
	return os.Rename(tmp, dst)
}

func copyFile(src, dst string) error {
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	tmp := dst + ".tmp"
	out, err := os.OpenFile(tmp, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, in)
	closeErr := out.Close()
	if err != nil {
		_ = os.Remove(tmp)
		return err
	}
	if closeErr != nil {
		_ = os.Remove(tmp)
		return closeErr
	}
	return os.Rename(tmp, dst)
}

func fatal(err error) {
	fmt.Fprintln(os.Stderr, err)
	os.Exit(1)
}
