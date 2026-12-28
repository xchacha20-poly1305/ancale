package sftpmount

import (
	"io"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/hanwen/go-fuse/v3/fs"
	"github.com/hanwen/go-fuse/v3/fuse"
	"github.com/pkg/sftp"
)

func TestSanitizeName(t *testing.T) {
	tests := []struct {
		in   string
		want string
	}{
		{in: "my-laptop", want: "my-laptop"},
		{in: "Alice's MacBook Pro", want: "Alice-s-MacBook-Pro"},
		{in: "foo/../../bar", want: "foo-..-..-bar"},
		{in: "../..", want: "peer"},
		{in: "...", want: "peer"},
		{in: "   ", want: "peer"},
		{in: "", want: "peer"},
		{in: "node_01.tailnet.ts.net.", want: "node_01.tailnet.ts.net"},
	}

	for _, tt := range tests {
		t.Run(tt.in, func(t *testing.T) {
			if got := SanitizeName(tt.in); got != tt.want {
				t.Fatalf("SanitizeName(%q) = %q, want %q", tt.in, got, tt.want)
			}
		})
	}
}

func TestResolveOpenPath(t *testing.T) {
	mnt := filepath.Join("/run/user/1000/ancale/sftp", "my-peer")

	tests := []struct {
		name       string
		remoteHome string
		want       string
	}{
		{
			name:       "standard home",
			remoteHome: "/home/alice",
			want:       filepath.Join(mnt, "home", "alice"),
		},
		{
			name:       "root home",
			remoteHome: "/",
			want:       mnt,
		},
		{
			name:       "empty falls back to mountpoint",
			remoteHome: "",
			want:       mnt,
		},
		{
			name:       "relative falls back to mountpoint",
			remoteHome: "home/alice",
			want:       mnt,
		},
		{
			name:       "cleans dot segments",
			remoteHome: "/home/alice/../bob/",
			want:       filepath.Join(mnt, "home", "bob"),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := ResolveOpenPath(mnt, tt.remoteHome); got != tt.want {
				t.Fatalf("ResolveOpenPath = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestDefaultBaseDir(t *testing.T) {
	if runtime.GOOS == "linux" {
		t.Setenv("XDG_RUNTIME_DIR", "/run/user/1234")
		want := filepath.Join("/run/user/1234", "ancale", "sftp")
		if got := DefaultBaseDir(); got != want {
			t.Fatalf("DefaultBaseDir() = %q, want %q", got, want)
		}
		t.Setenv("XDG_RUNTIME_DIR", "")
	}
	got := DefaultBaseDir()
	if got == "" {
		t.Fatal("DefaultBaseDir() returned empty string")
	}
	tail := filepath.Join(filepath.Base(filepath.Dir(got)), filepath.Base(got))
	if tail != filepath.Join("ancale", "sftp") {
		t.Fatalf("DefaultBaseDir() tail = %q, want ancale/sftp", tail)
	}
}

func TestManagerStateAndCallbacks(t *testing.T) {
	manager := NewManager()

	if info, ok := manager.Get("node-1"); ok || info != nil {
		t.Fatalf("expected unmounted peer, got %v %v", info, ok)
	}
	if err := manager.Unmount("node-1"); err != nil {
		t.Fatalf("Unmount unknown peer: %v", err)
	}

	var calls atomic.Int32
	manager.OnChange(func() {
		calls.Add(1)
	})
	manager.OnChange(nil)

	entry := &activeMount{
		info: MountInfo{
			PeerID:     "node-1",
			PeerName:   "devbox",
			User:       "alice",
			MountPoint: "/tmp/mnt/devbox",
			RemoteHome: "/home/alice",
			OpenPath:   "/tmp/mnt/devbox/home/alice",
		},
		done: make(chan struct{}),
	}
	manager.mu.Lock()
	manager.mounts = map[string]*activeMount{"node-1": entry}
	manager.mu.Unlock()
	manager.notify()

	if calls.Load() != 1 {
		t.Fatalf("listener calls = %d, want 1", calls.Load())
	}

	got, ok := manager.Get("node-1")
	if !ok || *got != entry.info {
		t.Fatalf("Get = (%+v, %v), want %+v", got, ok, entry.info)
	}

	// Mutating returned MountInfo must not affect internal manager state.
	got.User = "mutated"
	got2, ok := manager.Get("node-1")
	if !ok || got2.User != "alice" {
		t.Fatalf("expected isolated copy, got %+v", got2)
	}
}

func TestManagerMountValidation(t *testing.T) {
	mgr := NewManager()
	if _, err := mgr.Mount(t.Context(), nil, "node-1", "devbox", t.TempDir()); err == nil {
		t.Fatal("expected error for nil SSH client")
	}
}

type pipeRWC struct {
	io.Reader
	io.WriteCloser
}

func (p pipeRWC) Close() error {
	return p.WriteCloser.Close()
}

func newTestSFTPClient(t *testing.T) *sftp.Client {
	t.Helper()

	c2sR, c2sW := io.Pipe()
	s2cR, s2cW := io.Pipe()

	srv, err := sftp.NewServer(pipeRWC{Reader: c2sR, WriteCloser: s2cW})
	if err != nil {
		t.Fatalf("sftp.NewServer: %v", err)
	}
	go func() {
		_ = srv.Serve()
		_ = s2cW.Close()
	}()

	client, err := sftp.NewClientPipe(s2cR, c2sW)
	if err != nil {
		t.Fatalf("sftp.NewClientPipe: %v", err)
	}
	t.Cleanup(func() {
		_ = c2sW.Close()
		_ = s2cW.Close()
		_ = c2sR.Close()
		_ = s2cR.Close()
		_ = client.Close()
		_ = srv.Close()
	})
	return client
}

func newTestSFTPRoot(t *testing.T) *sftpNode {
	t.Helper()
	root := newSFTPRoot(newTestSFTPClient(t))
	_ = fs.NewNodeFS(root, nil)
	return root
}

func walkSFTPNode(t *testing.T, root *sftpNode, targetDir string) *sftpNode {
	t.Helper()
	cur := root
	for part := range strings.SplitSeq(strings.TrimPrefix(filepath.ToSlash(targetDir), "/"), "/") {
		if part == "" {
			continue
		}
		var out fuse.EntryOut
		childInode, errno := cur.Lookup(t.Context(), part, &out)
		if errno != fs.OK {
			t.Fatalf("Lookup(%q): %v", part, errno)
		}
		cur.AddChild(part, childInode, false)
		cur = childInode.Operations().(*sftpNode)
	}
	return cur
}

func TestSFTPNodeOperations(t *testing.T) {
	root := newTestSFTPRoot(t)
	tmpDir := t.TempDir()
	cur := walkSFTPNode(t, root, tmpDir)

	// Mkdir
	var dirOut fuse.EntryOut
	subInode, errno := cur.Mkdir(t.Context(), "sub", 0o755, &dirOut)
	if errno != fs.OK {
		t.Fatalf("Mkdir: %v", errno)
	}
	cur.AddChild("sub", subInode, false)
	subNode := subInode.Operations().(*sftpNode)

	// Create + Write + Flush + Release
	var fileOut fuse.EntryOut
	fileInode, fh, _, errno := subNode.Create(t.Context(), "hello.txt", syscall.O_RDWR|syscall.O_CREAT, 0o644, &fileOut)
	if errno != fs.OK {
		t.Fatalf("Create: %v", errno)
	}
	subNode.AddChild("hello.txt", fileInode, false)
	fileNode := fileInode.Operations().(*sftpNode)

	written, errno := fh.(fs.FileWriter).Write(t.Context(), []byte("hello world"), 0)
	if errno != fs.OK || written != 11 {
		t.Fatalf("Write = (%d, %v)", written, errno)
	}
	if errno := fh.(fs.FileFlusher).Flush(t.Context()); errno != fs.OK {
		t.Fatalf("Flush: %v", errno)
	}
	if errno := fh.(fs.FileReleaser).Release(t.Context()); errno != fs.OK {
		t.Fatalf("Release: %v", errno)
	}

	// Open + Read
	openFH, _, errno := fileNode.Open(t.Context(), syscall.O_RDONLY)
	if errno != fs.OK {
		t.Fatalf("Open: %v", errno)
	}
	buf := make([]byte, 32)
	res, errno := openFH.(fs.FileReader).Read(t.Context(), buf, 0)
	if errno != fs.OK {
		t.Fatalf("Read: %v", errno)
	}
	data, status := res.Bytes(buf)
	if status != fuse.OK || string(data) != "hello world" {
		t.Fatalf("Read bytes = (%q, %v)", string(data), status)
	}
	if errno := openFH.(fs.FileReleaser).Release(t.Context()); errno != fs.OK {
		t.Fatalf("Release: %v", errno)
	}

	// Setattr truncate + chmod
	var attrOut fuse.AttrOut
	setIn := &fuse.SetAttrIn{}
	setIn.Valid = fuse.FATTR_SIZE | fuse.FATTR_MODE
	setIn.Size = 5
	setIn.Mode = 0o600
	if errno := fileNode.Setattr(t.Context(), nil, setIn, &attrOut); errno != fs.OK || attrOut.Size != 5 {
		t.Fatalf("Setattr = (size=%d, %v)", attrOut.Size, errno)
	}

	// Symlink + Readlink
	var linkOut fuse.EntryOut
	linkInode, errno := subNode.Symlink(t.Context(), "hello.txt", "link.txt", &linkOut)
	if errno != fs.OK {
		t.Fatalf("Symlink: %v", errno)
	}
	subNode.AddChild("link.txt", linkInode, false)
	linkTarget, errno := linkInode.Operations().(*sftpNode).Readlink(t.Context())
	if errno != fs.OK || string(linkTarget) != "hello.txt" {
		t.Fatalf("Readlink = (%q, %v)", string(linkTarget), errno)
	}

	// Readdir
	ds, errno := subNode.Readdir(t.Context())
	if errno != fs.OK {
		t.Fatalf("Readdir: %v", errno)
	}
	var names []string
	for ds.HasNext() {
		de, errno := ds.Next()
		if errno != fs.OK {
			t.Fatalf("Next: %v", errno)
		}
		names = append(names, de.Name)
	}
	ds.Close()
	if !slices.Equal(names, []string{"hello.txt", "link.txt"}) {
		t.Fatalf("Readdir names = %v", names)
	}

	// Rename
	if errno := subNode.Rename(t.Context(), "hello.txt", subNode, "renamed.txt", 0); errno != fs.OK {
		t.Fatalf("Rename: %v", errno)
	}
	if _, err := os.Stat(filepath.Join(tmpDir, "sub", "renamed.txt")); err != nil {
		t.Fatalf("Stat renamed file: %v", err)
	}

	// Unlink + Rmdir
	if errno := subNode.Unlink(t.Context(), "link.txt"); errno != fs.OK {
		t.Fatalf("Unlink link.txt: %v", errno)
	}
	if errno := subNode.Unlink(t.Context(), "renamed.txt"); errno != fs.OK {
		t.Fatalf("Unlink renamed.txt: %v", errno)
	}
	if errno := cur.Rmdir(t.Context(), "sub"); errno != fs.OK {
		t.Fatalf("Rmdir sub: %v", errno)
	}
}

func TestSFTPCacheAndInvalidation(t *testing.T) {
	root := newTestSFTPRoot(t)
	tmpDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(tmpDir, "alpha.txt"), []byte("hello"), 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}

	dirNode := walkSFTPNode(t, root, tmpDir)
	dirPath := dirNode.remotePath()
	alphaPath := path.Join(dirPath, "alpha.txt")

	ds, errno := dirNode.Readdir(t.Context())
	if errno != fs.OK {
		t.Fatalf("Readdir: %v", errno)
	}
	ds.Close()

	if _, ok := root.fsData.getCachedDir(dirPath); !ok {
		t.Fatal("expected dirCache populated")
	}
	ca, ok := root.fsData.getCachedAttr(alphaPath)
	if !ok || ca.missing || ca.fileInfo.Size() != 5 {
		t.Fatalf("unexpected cachedAttr: %+v %v", ca, ok)
	}

	// Mutate backing storage behind SFTP's back to prove cache hits.
	_ = os.WriteFile(filepath.Join(tmpDir, ".hidden"), []byte("secret"), 0o644)
	_ = os.WriteFile(filepath.Join(tmpDir, "alpha.txt"), []byte("hello-longer"), 0o644)

	var hiddenOut fuse.EntryOut
	if _, errno := dirNode.Lookup(t.Context(), ".hidden", &hiddenOut); errno != syscall.ENOENT {
		t.Fatalf("expected ENOENT from dirCache, got %v", errno)
	}

	var alphaOut fuse.EntryOut
	alphaInode, errno := dirNode.Lookup(t.Context(), "alpha.txt", &alphaOut)
	if errno != fs.OK || alphaOut.Size != 5 {
		t.Fatalf("expected cached alpha size 5, got size=%d errno=%v", alphaOut.Size, errno)
	}
	dirNode.AddChild("alpha.txt", alphaInode, false)
	alphaNode := alphaInode.Operations().(*sftpNode)

	var attrOut fuse.AttrOut
	if errno := alphaNode.Getattr(t.Context(), nil, &attrOut); errno != fs.OK || attrOut.Size != 5 {
		t.Fatalf("expected cached Getattr size 5, got size=%d errno=%v", attrOut.Size, errno)
	}

	roFH, openFlags, errno := alphaNode.Open(t.Context(), syscall.O_RDONLY)
	if errno != fs.OK || openFlags != fuse.FOPEN_KEEP_CACHE {
		t.Fatalf("Open RO flags=%d errno=%v", openFlags, errno)
	}
	var fhAttrOut fuse.AttrOut
	if errno := alphaNode.Getattr(t.Context(), roFH, &fhAttrOut); errno != fs.OK || fhAttrOut.Size != 5 {
		t.Fatalf("expected clean handle Getattr size 5, got size=%d errno=%v", fhAttrOut.Size, errno)
	}
	_ = roFH.(fs.FileReleaser).Release(t.Context())

	var createdOut fuse.EntryOut
	createdInode, createFH, _, errno := dirNode.Create(t.Context(), "beta.txt", syscall.O_RDWR|syscall.O_CREAT, 0o644, &createdOut)
	if errno != fs.OK {
		t.Fatalf("Create beta.txt: %v", errno)
	}
	dirNode.AddChild("beta.txt", createdInode, false)
	createdNode := createdInode.Operations().(*sftpNode)

	if _, ok := root.fsData.getCachedDir(dirPath); ok {
		t.Fatal("expected dirCache invalidated after Create")
	}
	betaPath := path.Join(dirPath, "beta.txt")
	if _, ok := root.fsData.getCachedAttr(betaPath); !ok {
		t.Fatal("expected beta.txt cached after Create")
	}

	if _, errno := createFH.(fs.FileWriter).Write(t.Context(), []byte("updated-data"), 0); errno != fs.OK {
		t.Fatalf("Write: %v", errno)
	}
	if _, ok := root.fsData.getCachedAttr(betaPath); ok {
		t.Fatal("expected beta.txt attrCache invalidated on Write")
	}

	if errno := createdNode.Getattr(t.Context(), createFH, &fhAttrOut); errno != fs.OK || fhAttrOut.Size != 12 {
		t.Fatalf("dirty handle Getattr size=%d errno=%v", fhAttrOut.Size, errno)
	}
	_ = createFH.(fs.FileReleaser).Release(t.Context())
	if _, ok := root.fsData.getCachedAttr(betaPath); ok {
		t.Fatal("expected beta.txt attrCache invalidated on dirty Release")
	}

	ds, _ = dirNode.Readdir(t.Context())
	ds.Close()
	setIn := &fuse.SetAttrIn{}
	setIn.Valid = fuse.FATTR_SIZE
	setIn.Size = 4
	if errno := createdNode.Setattr(t.Context(), nil, setIn, &attrOut); errno != fs.OK || attrOut.Size != 4 {
		t.Fatalf("Setattr size=%d errno=%v", attrOut.Size, errno)
	}
	if _, ok := root.fsData.getCachedDir(dirPath); ok {
		t.Fatal("expected dirCache invalidated on Setattr")
	}

	ds, _ = dirNode.Readdir(t.Context())
	ds.Close()
	if errno := dirNode.Rename(t.Context(), "beta.txt", dirNode, "gamma.txt", 0); errno != fs.OK {
		t.Fatalf("Rename: %v", errno)
	}
	if _, ok := root.fsData.getCachedDir(dirPath); ok {
		t.Fatal("expected dirCache invalidated on Rename")
	}
	if _, ok := root.fsData.getCachedAttr(betaPath); ok {
		t.Fatal("expected old attrCache invalidated on Rename")
	}

	ds, _ = dirNode.Readdir(t.Context())
	ds.Close()
	if errno := dirNode.Unlink(t.Context(), "gamma.txt"); errno != fs.OK {
		t.Fatalf("Unlink: %v", errno)
	}
	if _, ok := root.fsData.getCachedDir(dirPath); ok {
		t.Fatal("expected dirCache invalidated on Unlink")
	}
	if _, ok := root.fsData.getCachedAttr(path.Join(dirPath, "gamma.txt")); ok {
		t.Fatal("expected child attrCache invalidated on Unlink")
	}
}

func TestUnmountAllDoesNotBlockOnWedgedMount(t *testing.T) {
	mgr := NewManager()

	mgr.mu.Lock()
	mgr.mounts = map[string]*activeMount{
		"node-wedged-1": {
			info: MountInfo{
				PeerID:     "node-wedged-1",
				MountPoint: filepath.Join(t.TempDir(), "mnt1"),
			},
			done: make(chan struct{}),
		},
		"node-wedged-2": {
			info: MountInfo{
				PeerID:     "node-wedged-2",
				MountPoint: filepath.Join(t.TempDir(), "mnt2"),
			},
			done: make(chan struct{}),
		},
	}
	mgr.mu.Unlock()

	start := time.Now()
	mgr.UnmountAll()
	elapsed := time.Since(start)

	if elapsed >= 3*time.Second {
		t.Fatalf("UnmountAll blocked too long: %v", elapsed)
	}
	if _, ok := mgr.Get("node-wedged-1"); ok {
		t.Fatal("expected node-wedged-1 removed")
	}
	if _, ok := mgr.Get("node-wedged-2"); ok {
		t.Fatal("expected node-wedged-2 removed")
	}
}

func TestLiveFUSEMount(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("live FUSE test runs on Linux")
	}
	if _, err := os.Stat("/dev/fuse"); err != nil {
		t.Skipf("/dev/fuse unavailable: %v", err)
	}

	backingDir := t.TempDir()
	mountBase := t.TempDir()
	client := newTestSFTPClient(t)

	mgr := NewManager()
	info, err := mgr.mountSFTPClient(t.Context(), client, "node-live", "live-peer", "alice", mountBase)
	if err != nil {
		t.Skipf("FUSE mount unavailable in this environment: %v", err)
	}
	t.Cleanup(func() { _ = mgr.Unmount("node-live") })

	mountedTarget := filepath.Join(info.MountPoint, strings.TrimPrefix(filepath.ToSlash(backingDir), "/"))
	testFile := filepath.Join(mountedTarget, "roundtrip.txt")
	if err := os.WriteFile(testFile, []byte("ancale-sftp-ok"), 0o644); err != nil {
		t.Fatalf("write through FUSE mount: %v", err)
	}
	got, err := os.ReadFile(filepath.Join(backingDir, "roundtrip.txt"))
	if err != nil || string(got) != "ancale-sftp-ok" {
		t.Fatalf("backing file = (%q, %v), want ancale-sftp-ok", string(got), err)
	}

	renamed := filepath.Join(mountedTarget, "renamed.txt")
	if err := os.Rename(testFile, renamed); err != nil {
		t.Fatalf("rename through FUSE mount: %v", err)
	}
	if err := os.Remove(renamed); err != nil {
		t.Fatalf("remove through FUSE mount: %v", err)
	}

	if err := mgr.Unmount("node-live"); err != nil {
		t.Fatalf("Unmount: %v", err)
	}
	if _, ok := mgr.Get("node-live"); ok {
		t.Fatal("expected mount cleared after Unmount")
	}
}
