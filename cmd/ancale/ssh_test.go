package main

import (
	"bytes"
	"io"
	"strings"
	"testing"

	"github.com/xchacha20-poly1305/ancale/internal/localapi"
)

func TestPeerToSSHInfo(t *testing.T) {
	p := &localapi.Peer{
		ID:           "node-1",
		HostName:     "devbox",
		DNSName:      "devbox.tailnet.ts.net.",
		TailscaleIPs: []string{"fd7a:115c:a1e0::1", "100.64.0.10"},
		SSHHostKeys:  []string{"ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIExample"},
	}

	info, err := peerToSSHInfo(p)
	if err != nil {
		t.Fatalf("peerToSSHInfo: %v", err)
	}
	if info.addr.String() != "100.64.0.10" {
		t.Fatalf("addr = %s, want IPv4 100.64.0.10", info.addr)
	}
	if info.name != "devbox" || info.id != "node-1" || len(info.hostKeys) != 1 {
		t.Fatalf("unexpected sshPeerInfo: %+v", info)
	}

	// IPv6 fallback when no IPv4 is present.
	p6 := &localapi.Peer{ID: "node-2", HostName: "v6", TailscaleIPs: []string{"fd7a:115c:a1e0::2"}}
	info6, err := peerToSSHInfo(p6)
	if err != nil || info6.addr.String() != "fd7a:115c:a1e0::2" {
		t.Fatalf("IPv6 fallback = (%+v, %v)", info6, err)
	}

	// Missing IPs fails.
	if _, err := peerToSSHInfo(&localapi.Peer{ID: "node-3"}); err == nil {
		t.Fatal("expected error when peer has no IPs")
	}
}

func TestResolveTerminalThemes(t *testing.T) {
	if l, d := resolveTerminalThemes("system"); l != nil || d != nil {
		t.Fatalf("system scheme should return nil themes, got %v %v", l, d)
	}
	for _, id := range []string{"adwaita-dark", "adwaita-light", "solarized-dark", "nord"} {
		l, d := resolveTerminalThemes(id)
		if l == nil || d == nil {
			t.Fatalf("resolveTerminalThemes(%q) returned nil", id)
		}
	}
}

func TestSSHBridgeLifecycle(t *testing.T) {
	b := newSSHBridge()

	// Writes while disconnected succeed silently so terminal input loop stays alive.
	if n, err := b.Write([]byte("ignored")); err != nil || n != 7 {
		t.Fatalf("disconnected Write = (%d, %v)", n, err)
	}

	// Resize before attach stores dimensions.
	if err := b.Resize(132, 43); err != nil {
		t.Fatalf("Resize: %v", err)
	}
	if cols, rows := b.size(); cols != 132 || rows != 43 {
		t.Fatalf("size() = (%d, %d), want (132, 43)", cols, rows)
	}

	// Feed text delivers CRLF-normalized bytes to Read.
	go b.feedText("line1\nline2")
	buf := make([]byte, 64)
	n, err := b.Read(buf)
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	if string(buf[:n]) != "line1\r\nline2\r\n" {
		t.Fatalf("Read = %q", string(buf[:n]))
	}

	// Attached stdin receives writes; Close unblocks and rejects subsequent writes.
	inR, inW := io.Pipe()
	b.attach(nil, inW)
	gotCh := make(chan []byte, 1)
	eofCh := make(chan struct{})
	go func() {
		defer close(eofCh)
		chunk := make([]byte, 16)
		n, err := inR.Read(chunk)
		if n > 0 {
			gotCh <- append([]byte(nil), chunk[:n]...)
		}
		if err == nil {
			_, _ = io.Copy(io.Discard, inR)
		}
	}()
	if _, err := b.Write([]byte("ls\r")); err != nil {
		t.Fatalf("attached Write: %v", err)
	}
	got := <-gotCh
	if !bytes.Equal(got, []byte("ls\r")) {
		t.Fatalf("stdin received %q, want ls\\r", string(got))
	}
	b.detach(nil)
	<-eofCh

	if err := b.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if _, err := b.Write([]byte("after-close")); err == nil {
		t.Fatal("expected error writing to closed bridge")
	}
	if _, err := b.Read(buf); err == nil {
		t.Fatal("expected error reading from closed bridge")
	}
}

func TestSingleLineSummary(t *testing.T) {
	got := singleLineSummary("  hello\n\tworld  ")
	if got != "hello world" {
		t.Fatalf("singleLineSummary = %q", got)
	}
	long := strings.Repeat("a", 150)
	gotLong := singleLineSummary(long)
	if len([]rune(gotLong)) != 120 || !strings.HasSuffix(gotLong, "...") {
		t.Fatalf("truncated length = %d, value = %q", len([]rune(gotLong)), gotLong)
	}
}
