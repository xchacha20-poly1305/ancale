// Package taildrop handles file transfer and durable acknowledgement of downloads.
package taildrop

import (
	"archive/tar"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/klauspost/compress/zstd"
	"github.com/xchacha20-poly1305/ancale/internal/localapi"
)

func Send(ctx context.Context, apiClient *localapi.Client, profile, id, path string) error {
	if err := apiClient.Check(ctx, profile); err != nil {
		return err
	}
	info, err := os.Stat(path)
	if err != nil {
		return err
	}
	if info.IsDir() {
		reader, writer := io.Pipe()
		defer reader.Close()
		go func() {
			writer.CloseWithError(archive(ctx, writer, path))
		}()
		return apiClient.Push(ctx, id, info.Name()+".tar.zst", reader, -1)
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("not a regular file: %s", path)
	}
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer file.Close()
	return apiClient.Push(ctx, id, info.Name(), file, info.Size())
}

func archive(ctx context.Context, w io.Writer, root string) error {
	zWriter, err := zstd.NewWriter(w)
	if err != nil {
		return err
	}
	tWriter := tar.NewWriter(zWriter)
	err = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		if !info.IsDir() && !info.Mode().IsRegular() {
			return nil
		}
		header, err := tar.FileInfoHeader(info, "")
		if err != nil {
			return err
		}
		header.Name, err = filepath.Rel(filepath.Dir(root), path)
		if err != nil {
			return err
		}
		if err := tWriter.WriteHeader(header); err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		file, err := os.Open(path)
		if err != nil {
			return err
		}
		defer file.Close()
		_, err = io.Copy(tWriter, file)
		return err
	})
	return errors.Join(err, tWriter.Close(), zWriter.Close())
}

type Inbox struct {
	Client         *localapi.Client
	Profile, State string
}

func (i Inbox) receipt(name string) string {
	return filepath.Join(i.State, fmt.Sprintf("saved-%x", sha256.Sum256([]byte(i.Profile+"\x00"+name))))
}

func (i Inbox) Pending(name string) bool {
	_, err := os.Stat(i.receipt(name))
	return err == nil
}

func (i Inbox) read(ctx context.Context, f localapi.File, w io.Writer) (string, error) {
	if filepath.Base(f.Name) != f.Name || !filepath.IsLocal(f.Name) || f.Name == "." {
		return "", errors.New("invalid file name")
	}
	if err := i.Client.Check(ctx, i.Profile); err != nil {
		return "", err
	}
	readCloser, err := i.Client.Open(ctx, f.Name)
	if err != nil {
		return "", err
	}
	defer readCloser.Close()
	hash := sha256.New()
	n, err := io.Copy(io.MultiWriter(w, hash), readCloser)
	if err != nil {
		return "", err
	}
	if n != f.Size {
		return "", io.ErrUnexpectedEOF
	}
	return fmt.Sprintf("%x", hash.Sum(nil)), i.Client.Check(ctx, i.Profile)
}

func (i Inbox) Delete(ctx context.Context, name string) error {
	if err := i.Client.Check(ctx, i.Profile); err != nil {
		return err
	}
	if err := i.Client.Delete(ctx, name); err != nil {
		return err
	}
	_ = os.Remove(i.receipt(name))
	return nil
}

// Retry never deletes a same-named replacement with different contents.
func (i Inbox) Retry(ctx context.Context, f localapi.File) error {
	saved, err := os.ReadFile(i.receipt(f.Name))
	if err != nil {
		return err
	}
	digest, err := i.read(ctx, f, io.Discard)
	if err != nil {
		return err
	}
	if string(saved) != digest {
		return os.Remove(i.receipt(f.Name))
	}
	return i.Delete(ctx, f.Name)
}

func (i Inbox) Save(ctx context.Context, f localapi.File, path string, auto bool) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), ".ancale-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	digest, err := i.read(ctx, f, tmp)
	if err = errors.Join(err, tmp.Sync(), tmp.Close()); err != nil {
		return err
	}
	if auto {
		// Hard-linking publishes the completed file without replacing any existing entry.
		ext := filepath.Ext(path)
		for n := 1; ; n++ {
			err = os.Link(tmp.Name(), path)
			if !errors.Is(err, fs.ErrExist) {
				break
			}
			path = filepath.Join(filepath.Dir(path), fmt.Sprintf("%s (%d)%s", strings.TrimSuffix(filepath.Base(f.Name), ext), n, ext))
		}
	} else {
		err = os.Rename(tmp.Name(), path)
	}
	if err != nil {
		return err
	}
	if err = os.WriteFile(i.receipt(f.Name), []byte(digest), 0600); err != nil {
		return err
	}
	return i.Retry(ctx, f)
}
