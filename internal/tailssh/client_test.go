package tailssh

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"errors"
	"io"
	"net"
	"net/netip"
	"slices"
	"strings"
	"sync"
	"testing"

	"golang.org/x/crypto/ssh"
)

func generateTestKey(t *testing.T) (ssh.Signer, string) {
	t.Helper()
	_, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("generate ed25519 key: %v", err)
	}
	signer, err := ssh.NewSignerFromKey(priv)
	if err != nil {
		t.Fatalf("new signer: %v", err)
	}
	authorized := strings.TrimSpace(string(ssh.MarshalAuthorizedKey(signer.PublicKey())))
	return signer, authorized
}

func TestHostKeyCallback(t *testing.T) {
	signer1, auth1 := generateTestKey(t)
	signer2, auth2 := generateTestKey(t)
	signer3, _ := generateTestKey(t)

	t.Run("empty keys rejected", func(t *testing.T) {
		if cb, err := HostKeyCallback(nil); err == nil || cb != nil {
			t.Fatalf("expected error for nil host keys, got cb=%v err=%v", cb, err)
		}
		if cb, err := HostKeyCallback([]string{"", "   "}); err == nil || cb != nil {
			t.Fatalf("expected error for blank host keys, got cb=%v err=%v", cb, err)
		}
	})

	t.Run("malformed keys rejected", func(t *testing.T) {
		if cb, err := HostKeyCallback([]string{"not-a-valid-key"}); err == nil || cb != nil {
			t.Fatalf("expected error for malformed host keys, got cb=%v err=%v", cb, err)
		}
	})

	t.Run("valid key accepted", func(t *testing.T) {
		cb, err := HostKeyCallback([]string{"invalid-ignored", auth1 + " comment\n", auth2})
		if err != nil || cb == nil {
			t.Fatalf("HostKeyCallback failed: cb=%v err=%v", cb, err)
		}
		addr := &net.TCPAddr{IP: net.ParseIP("100.64.0.1"), Port: 22}
		if err := cb("peer:22", addr, signer1.PublicKey()); err != nil {
			t.Fatalf("expected signer1 accepted: %v", err)
		}
		if err := cb("peer:22", addr, signer2.PublicKey()); err != nil {
			t.Fatalf("expected signer2 accepted: %v", err)
		}
	})

	t.Run("mismatched or nil key rejected", func(t *testing.T) {
		cb, err := HostKeyCallback([]string{auth1})
		if err != nil {
			t.Fatalf("HostKeyCallback failed: %v", err)
		}
		addr := &net.TCPAddr{IP: net.ParseIP("100.64.0.1"), Port: 22}
		if err := cb("peer:22", addr, signer3.PublicKey()); err == nil || !strings.Contains(err.Error(), "mismatch") {
			t.Fatalf("expected mismatch error, got %v", err)
		}
		if err := cb("peer:22", addr, nil); err == nil {
			t.Fatalf("expected error for nil key")
		}
	})
}

func TestExtractCheckURL(t *testing.T) {
	tests := []struct {
		name  string
		texts []string
		want  string
		ok    bool
	}{
		{
			name:  "tailscale check mode instruction",
			texts: []string{"# To authenticate, visit:\n#\thttps://login.tailscale.com/a/abc123def\n"},
			want:  "https://login.tailscale.com/a/abc123def",
			ok:    true,
		},
		{
			name:  "url in question with trailing punctuation",
			texts: []string{"", "Please open (https://login.tailscale.com/a/xyz789?foo=1&bar=2)."},
			want:  "https://login.tailscale.com/a/xyz789?foo=1&bar=2",
			ok:    true,
		},
		{
			name:  "http ignored",
			texts: []string{"http://login.tailscale.com/a/123"},
			want:  "",
			ok:    false,
		},
		{
			name:  "malformed https followed by valid https",
			texts: []string{"prefix https:// then https://auth.example.com/check"},
			want:  "https://auth.example.com/check",
			ok:    true,
		},
		{
			name:  "no url",
			texts: []string{"Password:", "Verification code:"},
			want:  "",
			ok:    false,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := ExtractCheckURL(tc.texts...)
			if ok != tc.ok || got != tc.want {
				t.Fatalf("ExtractCheckURL(%q) = (%q, %v), want (%q, %v)", tc.texts, got, ok, tc.want, tc.ok)
			}
		})
	}
}

func TestDialValidation(t *testing.T) {
	_, authKey := generateTestKey(t)

	if _, err := Dial(t.Context(), Target{User: "alice", HostKeys: []string{authKey}}, nil); err == nil {
		t.Fatal("expected error for invalid addr")
	}
	if _, err := Dial(t.Context(), Target{Addr: netip.MustParseAddr("100.64.0.1"), HostKeys: []string{authKey}}, nil); err == nil {
		t.Fatal("expected error for empty user")
	}
	if _, err := Dial(t.Context(), Target{Addr: netip.MustParseAddr("100.64.0.1"), User: "alice"}, nil); err == nil {
		t.Fatal("expected error for missing host keys")
	}
}

func TestDialConnCheckModeAndHostKey(t *testing.T) {
	hostSigner, hostAuthKey := generateTestKey(t)
	otherSigner, _ := generateTestKey(t)

	startTestServer := func(t *testing.T, srvCfg *ssh.ServerConfig) (net.Conn, string) {
		t.Helper()
		ln, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatalf("listen: %v", err)
		}
		t.Cleanup(func() { _ = ln.Close() })

		go func() {
			sConn, err := ln.Accept()
			if err != nil {
				return
			}
			defer func() { _ = sConn.Close() }()
			sshConn, chans, reqs, err := ssh.NewServerConn(sConn, srvCfg)
			if err != nil {
				return
			}
			defer func() { _ = sshConn.Close() }()
			go ssh.DiscardRequests(reqs)
			for newCh := range chans {
				if newCh.ChannelType() != "session" {
					_ = newCh.Reject(ssh.Prohibited, "unsupported channel")
					continue
				}
				ch, chReqs, err := newCh.Accept()
				if err != nil {
					continue
				}
				go func() {
					defer func() { _ = ch.Close() }()
					for req := range chReqs {
						switch req.Type {
						case "pty-req", "window-change":
							if req.WantReply {
								_ = req.Reply(true, nil)
							}
						case "shell":
							if req.WantReply {
								_ = req.Reply(true, nil)
							}
							_, _ = ch.Write([]byte("hello-shell\r\n"))
							go func() {
								_, _ = io.Copy(io.Discard, ch)
								_, _ = ch.SendRequest("exit-status", false, ssh.Marshal(struct{ Status uint32 }{0}))
								_ = ch.Close()
							}()
						default:
							if req.WantReply {
								_ = req.Reply(false, nil)
							}
						}
					}
				}()
			}
		}()

		cConn, err := net.Dial("tcp", ln.Addr().String())
		if err != nil {
			t.Fatalf("dial test server: %v", err)
		}
		return cConn, ln.Addr().String()
	}

	t.Run("keyboard-interactive check mode", func(t *testing.T) {
		srvCfg := &ssh.ServerConfig{
			KeyboardInteractiveCallback: func(_ ssh.ConnMetadata, client ssh.KeyboardInteractiveChallenge) (*ssh.Permissions, error) {
				_, err := client(
					"Tailscale SSH",
					"To authenticate, visit:\n\thttps://login.tailscale.com/a/check123\n",
					nil,
					nil,
				)
				if err != nil {
					return nil, err
				}
				return &ssh.Permissions{}, nil
			},
		}
		srvCfg.AddHostKey(hostSigner)

		conn, addr := startTestServer(t, srvCfg)
		target := Target{
			PeerID:   "node-1",
			Hostname: "test-peer",
			Addr:     netip.MustParseAddr("100.64.0.2"),
			HostKeys: []string{hostAuthKey},
			User:     "alice",
		}
		hkcb, err := HostKeyCallback(target.HostKeys)
		if err != nil {
			t.Fatalf("HostKeyCallback: %v", err)
		}

		var gotURL string
		client, err := dialConn(t.Context(), conn, addr, target, hkcb, func(_ context.Context, authURL string) error {
			gotURL = authURL
			return nil
		})
		if err != nil {
			t.Fatalf("dialConn: %v", err)
		}
		defer func() { _ = client.Close() }()

		if gotURL != "https://login.tailscale.com/a/check123" {
			t.Fatalf("gotURL = %q, want check123 URL", gotURL)
		}
		if client.SSHClient() == nil {
			t.Fatal("SSHClient is nil")
		}
		if client.Target().PeerID != target.PeerID || client.Target().User != target.User {
			t.Fatalf("unexpected target: %+v", client.Target())
		}

		sess, err := client.NewSession()
		if err != nil {
			t.Fatalf("NewSession: %v", err)
		}
		defer func() { _ = sess.Close() }()

		stdin, stdout, err := sess.StartShell(80, 24, "xterm-ghostty")
		if err != nil {
			t.Fatalf("StartShell: %v", err)
		}
		if err := sess.Resize(120, 40); err != nil {
			t.Fatalf("Resize: %v", err)
		}

		buf := make([]byte, 64)
		n, err := stdout.Read(buf)
		if err != nil {
			t.Fatalf("stdout.Read: %v", err)
		}
		if !strings.Contains(string(buf[:n]), "hello-shell") {
			t.Fatalf("stdout = %q, want hello-shell", string(buf[:n]))
		}
		if err := stdin.Close(); err != nil {
			t.Fatalf("stdin.Close: %v", err)
		}
		if err := sess.Wait(); err != nil {
			t.Fatalf("sess.Wait: %v", err)
		}
	})

	t.Run("passwordless banner check mode", func(t *testing.T) {
		srvCfg := &ssh.ServerConfig{
			NoClientAuth: true,
			NoClientAuthCallback: func(_ ssh.ConnMetadata) (*ssh.Permissions, error) {
				return &ssh.Permissions{}, nil
			},
			BannerCallback: func(_ ssh.ConnMetadata) string {
				return "# To authenticate, visit:\n#\thttps://login.tailscale.com/a/banner999\n"
			},
		}
		srvCfg.AddHostKey(hostSigner)

		conn, addr := startTestServer(t, srvCfg)
		target := Target{
			Addr:     netip.MustParseAddr("100.64.0.2"),
			HostKeys: []string{hostAuthKey},
			User:     "alice",
		}
		hkcb, err := HostKeyCallback(target.HostKeys)
		if err != nil {
			t.Fatalf("HostKeyCallback: %v", err)
		}

		var gotURL string
		client, err := dialConn(t.Context(), conn, addr, target, hkcb, func(_ context.Context, authURL string) error {
			gotURL = authURL
			return nil
		})
		if err != nil {
			t.Fatalf("dialConn: %v", err)
		}
		defer func() { _ = client.Close() }()
		if gotURL != "https://login.tailscale.com/a/banner999" {
			t.Fatalf("gotURL = %q", gotURL)
		}
	})

	t.Run("mismatched host key fails handshake", func(t *testing.T) {
		srvCfg := &ssh.ServerConfig{NoClientAuth: true}
		srvCfg.AddHostKey(otherSigner)

		conn, addr := startTestServer(t, srvCfg)
		target := Target{
			Addr:     netip.MustParseAddr("100.64.0.2"),
			HostKeys: []string{hostAuthKey},
			User:     "alice",
		}
		hkcb, err := HostKeyCallback(target.HostKeys)
		if err != nil {
			t.Fatalf("HostKeyCallback: %v", err)
		}

		if _, err := dialConn(t.Context(), conn, addr, target, hkcb, nil); err == nil {
			t.Fatal("expected handshake failure for mismatched host key")
		}
	})

	t.Run("check mode handler error aborts handshake", func(t *testing.T) {
		srvCfg := &ssh.ServerConfig{
			KeyboardInteractiveCallback: func(_ ssh.ConnMetadata, client ssh.KeyboardInteractiveChallenge) (*ssh.Permissions, error) {
				_, err := client("", "https://login.tailscale.com/a/abort", nil, nil)
				return nil, err
			},
		}
		srvCfg.AddHostKey(hostSigner)

		conn, addr := startTestServer(t, srvCfg)
		target := Target{
			Addr:     netip.MustParseAddr("100.64.0.2"),
			HostKeys: []string{hostAuthKey},
			User:     "alice",
		}
		hkcb, err := HostKeyCallback(target.HostKeys)
		if err != nil {
			t.Fatalf("HostKeyCallback: %v", err)
		}

		if _, err := dialConn(t.Context(), conn, addr, target, hkcb, func(_ context.Context, _ string) error {
			return errors.New("user canceled")
		}); err == nil {
			t.Fatal("expected error when check mode handler fails")
		}
	})

	t.Run("server banner and keyboard-interactive messages preserved on rejection", func(t *testing.T) {
		srvCfg := &ssh.ServerConfig{
			BannerCallback: func(_ ssh.ConnMetadata) string {
				return "Access denied by policy\r\n"
			},
			KeyboardInteractiveCallback: func(_ ssh.ConnMetadata, client ssh.KeyboardInteractiveChallenge) (*ssh.Permissions, error) {
				_, _ = client(
					"Tailscale SSH",
					"Access denied by policy\n",
					[]string{"Contact your admin", "Contact your admin"},
					[]bool{false, false},
				)
				return nil, errors.New("rejected")
			},
		}
		srvCfg.AddHostKey(hostSigner)

		conn, addr := startTestServer(t, srvCfg)
		var msgMu sync.Mutex
		var gotMsgs []string
		target := Target{
			Addr:     netip.MustParseAddr("100.64.0.2"),
			HostKeys: []string{hostAuthKey},
			User:     "alice",
			OnServerMessage: func(msg string) {
				msgMu.Lock()
				gotMsgs = append(gotMsgs, msg)
				msgMu.Unlock()
			},
		}
		hkcb, err := HostKeyCallback(target.HostKeys)
		if err != nil {
			t.Fatalf("HostKeyCallback: %v", err)
		}

		_, err = dialConn(t.Context(), conn, addr, target, hkcb, nil)
		if err == nil {
			t.Fatal("expected handshake failure")
		}

		msgMu.Lock()
		msgs := slices.Clone(gotMsgs)
		msgMu.Unlock()
		wantMsgs := []string{"Access denied by policy", "Contact your admin"}
		if !slices.Equal(msgs, wantMsgs) {
			t.Fatalf("gotMsgs = %q, want %q", msgs, wantMsgs)
		}

		wantServerMsg := "Access denied by policy\nContact your admin"
		if got := ServerMessage(err); got != wantServerMsg {
			t.Fatalf("ServerMessage = %q, want %q", got, wantServerMsg)
		}
		dialErr, ok := errors.AsType[*DialError](err)
		if !ok {
			t.Fatalf("expected *DialError, got %T", err)
		}
		if !strings.Contains(dialErr.Error(), wantServerMsg) || dialErr.Unwrap() == nil {
			t.Fatalf("unexpected DialError: %v", dialErr)
		}
	})

	t.Run("StartShell delivers remote stderr output", func(t *testing.T) {
		ln, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatalf("listen: %v", err)
		}
		t.Cleanup(func() { _ = ln.Close() })

		srvCfg := &ssh.ServerConfig{
			NoClientAuth: true,
			NoClientAuthCallback: func(_ ssh.ConnMetadata) (*ssh.Permissions, error) {
				return &ssh.Permissions{}, nil
			},
		}
		srvCfg.AddHostKey(hostSigner)

		go func() {
			sConn, err := ln.Accept()
			if err != nil {
				return
			}
			defer func() { _ = sConn.Close() }()
			sshConn, chans, reqs, err := ssh.NewServerConn(sConn, srvCfg)
			if err != nil {
				return
			}
			defer func() { _ = sshConn.Close() }()
			go ssh.DiscardRequests(reqs)
			for newCh := range chans {
				if newCh.ChannelType() != "session" {
					_ = newCh.Reject(ssh.Prohibited, "unsupported channel")
					continue
				}
				ch, chReqs, err := newCh.Accept()
				if err != nil {
					continue
				}
				go func() {
					defer func() { _ = ch.Close() }()
					for req := range chReqs {
						switch req.Type {
						case "pty-req":
							if req.WantReply {
								_ = req.Reply(true, nil)
							}
						case "shell":
							if req.WantReply {
								_ = req.Reply(true, nil)
							}
							_, _ = ch.Write([]byte("stdout-line\r\n"))
							_, _ = ch.Stderr().Write([]byte("stderr-policy-error\r\n"))
							_, _ = ch.SendRequest("exit-status", false, ssh.Marshal(struct{ Status uint32 }{1}))
							_ = ch.Close()
							return
						default:
							if req.WantReply {
								_ = req.Reply(false, nil)
							}
						}
					}
				}()
			}
		}()

		conn, err := net.Dial("tcp", ln.Addr().String())
		if err != nil {
			t.Fatalf("dial: %v", err)
		}
		target := Target{
			Addr:     netip.MustParseAddr("100.64.0.2"),
			HostKeys: []string{hostAuthKey},
			User:     "alice",
		}
		hkcb, err := HostKeyCallback(target.HostKeys)
		if err != nil {
			t.Fatalf("HostKeyCallback: %v", err)
		}

		client, err := dialConn(t.Context(), conn, ln.Addr().String(), target, hkcb, nil)
		if err != nil {
			t.Fatalf("dialConn: %v", err)
		}
		defer func() { _ = client.Close() }()

		sess, err := client.NewSession()
		if err != nil {
			t.Fatalf("NewSession: %v", err)
		}
		defer func() { _ = sess.Close() }()

		_, out, err := sess.StartShell(80, 24, "xterm-256color")
		if err != nil {
			t.Fatalf("StartShell: %v", err)
		}

		allOut, err := io.ReadAll(out)
		if err != nil {
			t.Fatalf("ReadAll: %v", err)
		}
		if !strings.Contains(string(allOut), "stdout-line") || !strings.Contains(string(allOut), "stderr-policy-error") {
			t.Fatalf("unexpected combined output: %q", string(allOut))
		}
		if err := sess.Wait(); err == nil {
			t.Fatal("expected non-zero exit error")
		}
	})
}
