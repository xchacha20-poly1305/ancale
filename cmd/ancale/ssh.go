package main

import (
	"context"
	"errors"
	"fmt"
	"net/netip"
	"os"
	"os/user"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/xchacha20-poly1305/ancale/internal/localapi"
	"github.com/xchacha20-poly1305/ancale/internal/sftpmount"
	"github.com/xchacha20-poly1305/ancale/internal/tailssh"
	"github.com/xchacha20-poly1305/ancale/internal/terminal"
)

type terminalScheme struct {
	id          string
	label       string
	ghosttyName string
}

var terminalSchemes = []terminalScheme{
	{id: "system", label: "System"},
	{id: "adwaita-dark", label: "Adwaita Dark", ghosttyName: "Adwaita Dark"},
	{id: "adwaita-light", label: "Adwaita Light", ghosttyName: "Adwaita"},
	{id: "solarized-dark", label: "Solarized Dark", ghosttyName: "Solarized Dark Higher Contrast"},
	{id: "nord", label: "Nord", ghosttyName: "Nord"},
}

type sshPromptState struct {
	peer     sshPeerInfo
	mode     string // "ssh" or "sftp"
	username *ui.Signal[string]
	termName *ui.Signal[string]
}

type checkModePrompt struct {
	peerLabel string
	authURL   string
	answer    func(open bool)
}

func defaultSSHUsername() string {
	if u, err := user.Current(); err == nil && u.Username != "" {
		return u.Username
	}
	if env := os.Getenv("USER"); env != "" {
		return env
	}
	return "root"
}

func peerToSSHInfo(p *localapi.Peer) (sshPeerInfo, error) {
	if p == nil {
		return sshPeerInfo{}, errors.New("peer is unavailable")
	}
	var addr netip.Addr
	for _, raw := range p.TailscaleIPs {
		parsed, err := netip.ParseAddr(raw)
		if err != nil || !parsed.IsValid() {
			continue
		}
		if parsed.Is4() {
			addr = parsed
			break
		}
		if !addr.IsValid() {
			addr = parsed
		}
	}
	if !addr.IsValid() {
		return sshPeerInfo{}, errors.New("peer has no valid Tailscale IP address")
	}
	return sshPeerInfo{
		id:       p.ID,
		name:     p.Name(),
		hostname: p.HostName,
		addr:     addr,
		hostKeys: append([]string(nil), p.SSHHostKeys...),
	}, nil
}

func (a *app) terminalFont() terminal.Font {
	size := a.config.TerminalFontSize
	if size <= 0 {
		size = 13
	}
	return terminal.Font{
		Family: strings.TrimSpace(a.config.TerminalFontFamily),
		Size:   size,
	}
}

func (a *app) terminalSchemeID() string {
	if a.config.TerminalTheme == "" {
		return "system"
	}
	return a.config.TerminalTheme
}

func resolveTerminalThemes(schemeID string) (light, dark *terminal.Theme) {
	if schemeID == "" || schemeID == "system" {
		return nil, nil
	}
	name := schemeID
	for _, s := range terminalSchemes {
		if s.id == schemeID {
			if s.ghosttyName == "" {
				return nil, nil
			}
			name = s.ghosttyName
			break
		}
	}
	if th, err := terminal.GhosttyTheme(name); err == nil {
		return th, th
	}
	return nil, nil
}

func (a *app) terminalThemes() (light, dark *terminal.Theme) {
	return resolveTerminalThemes(a.terminalSchemeID())
}

func (a *app) terminalTerm() string {
	if t := strings.TrimSpace(a.config.TerminalTerm); t != "" {
		return t
	}
	return defaultTerminalTerm
}

func (a *app) sshPeerUser(peerID string) string {
	if a.config.SSHUsers != nil {
		if u := strings.TrimSpace(a.config.SSHUsers[peerID]); u != "" {
			return u
		}
	}
	return defaultSSHUsername()
}

func (a *app) saveSSHPeerUser(peerID, username string) {
	if peerID == "" || username == "" {
		return
	}
	if a.config.SSHUsers == nil {
		a.config.SSHUsers = make(map[string]string)
	}
	if a.config.SSHUsers[peerID] != username {
		a.config.SSHUsers[peerID] = username
		a.persist()
	}
}

func (a *app) applyTerminalPreferences() {
	if a.termWin == nil {
		return
	}
	a.termWin.updateFont(a.terminalFont())
	light, dark := a.terminalThemes()
	a.termWin.updateTheme(light, dark)
}

func (a *app) promptSSH(p *localapi.Peer, mode string) {
	if mode == "ssh" {
		if err := loadTerminalLibrary(); err != nil {
			a.message.Set(err.Error())
			return
		}
	}
	info, err := peerToSSHInfo(p)
	if err != nil {
		a.message.Set(err.Error())
		return
	}
	a.sshPrompt.Set(&sshPromptState{
		peer:     info,
		mode:     mode,
		username: ui.NewSignal(a.sshPeerUser(info.id)),
		termName: ui.NewSignal(a.terminalTerm()),
	})
}

var (
	sshDialogShadow = style.Shadow(
		style.BoxShadow{Y: 2, Blur: 6, Color: style.RGBA(0, 0, 0, 0.10)},
		style.BoxShadow{Y: 16, Blur: 36, Color: style.RGBA(0, 0, 0, 0.18)},
	)
	sshDialogPanelStyle = style.Of(
		style.Width(400),
		style.Background(colorCardBg),
		style.BorderWidth(1),
		style.BorderColor(colorCardBorder),
		style.Radius(14),
		style.Padding(20, 22),
		style.Gap(16),
		sshDialogShadow,
	)
	sshDialogIconBadgeStyle = style.Of(
		style.Width(36),
		style.Height(36),
		style.Radius(9),
		style.Background(colorExitBadgeBg),
		style.Align(style.Center),
		style.Justify(style.Center),
		style.NoShrink(true),
	)
	sshFieldLabelStyle = style.Of(
		style.FontSize(12),
		style.FontWeight(style.Semibold),
		style.TextColor(style.Palette.TextMuted),
	)
)

func renderDialogHeader(ic *ui.SVG, title, subtitle string, monoSubtitle bool) {
	ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(12)).Children(func() {
		ui.Box().Style(sshDialogIconBadgeStyle).Children(func() {
			uiIcon(ic, 18, style.TextColor(style.Palette.Accent))
		})
		ui.Column().Style(style.Grow(1), style.Width(0), style.Gap(2)).Children(func() {
			ui.Text(title).Style(style.FontSize(17), style.FontWeight(style.Bold), style.MaxLines(1))
			if subtitle != "" {
				subStyle := style.Of(style.TextColor(style.Palette.TextMuted), style.FontSize(12), style.MaxLines(1))
				if monoSubtitle {
					subStyle = style.Of(subStyle, style.Font(monoFontFamily()))
				}
				ui.Text(subtitle).Style(subStyle)
			}
		})
	})
}

func (a *app) sshDialogs() {
	ui.DialogFor(a.sshPrompt, func(p *sshPromptState, panel ui.Element) {
		panel.Style(sshDialogPanelStyle)

		title := fmt.Sprintf("%s %s", translate("SSH to"), p.peer.name)
		actionLabel := translate("Connect")
		headerIcon := iconTerminal
		if p.mode == "sftp" {
			title = fmt.Sprintf("%s %s", translate("Mount SFTP on"), p.peer.name)
			actionLabel = translate("Mount")
			headerIcon = iconHardDrive
		}

		subtitle := ""
		if p.peer.addr.IsValid() {
			subtitle = p.peer.addr.String()
		}
		renderDialogHeader(headerIcon, title, subtitle, true)

		submit := func() {
			username := strings.TrimSpace(p.username.Peek())
			if username == "" {
				a.message.Set(translate("Username cannot be empty"))
				return
			}
			a.saveSSHPeerUser(p.peer.id, username)
			if p.mode == "ssh" {
				termName := strings.TrimSpace(p.termName.Peek())
				if termName == "" {
					termName = defaultTerminalTerm
				}
				if a.config.TerminalTerm != termName {
					a.config.TerminalTerm = termName
					a.persist()
				}
				a.sshPrompt.Set(nil)
				a.openSSHTab(p.peer, username, termName)
				return
			}
			a.sshPrompt.Set(nil)
			a.mountSFTP(p.peer, username)
		}

		ui.Column().Style(style.Width(style.Fill), style.Gap(12)).Children(func() {
			ui.Column().Style(style.Width(style.Fill), style.Gap(5)).Children(func() {
				ui.Text(translate("Username")).Style(sshFieldLabelStyle)
				ui.TextInput(p.username).
					Placeholder(translate("Username")).
					OnSubmit(submit).
					Style(style.Width(style.Fill)).
					Focus()
			})

			if p.mode == "ssh" {
				ui.Column().Style(style.Width(style.Fill), style.Gap(5)).Children(func() {
					ui.Text("TERM").Style(sshFieldLabelStyle)
					ui.TextInput(p.termName).
						Placeholder(defaultTerminalTerm).
						OnSubmit(submit).
						Style(style.Width(style.Fill), style.Font(monoFontFamily()))
				})
			}
		})

		cardDivider()

		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(8)).Children(func() {
			ui.Spacer()
			subtleButton(translate("Cancel"), nil, func() {
				a.sshPrompt.Set(nil)
			})
			accentButton(actionLabel, headerIcon, submit)
		})
	})

	a.renderCheckModeDialog(a.checkPrompt)
}

func (a *app) renderCheckModeDialog(sig *ui.Signal[*checkModePrompt]) {
	ui.DialogFor(sig, func(p *checkModePrompt, panel ui.Element) {
		panel.Style(sshDialogPanelStyle)

		renderDialogHeader(iconShield, translate("Tailscale SSH Check Required"), p.peerLabel, false)

		ui.Text(translate("Additional verification is required. Open the verification URL in your browser to continue.")).
			Style(style.Width(style.Fill), style.TextColor(style.Palette.TextMuted), style.FontSize(13))

		ui.Box().Style(dsMonoChipStyle, style.Width(style.Fill)).Children(func() {
			ui.Text(p.authURL).Style(style.Width(style.Fill), style.Font(monoFontFamily()), style.FontSize(12), style.MaxLines(3))
		})

		cardDivider()

		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(8)).Children(func() {
			ui.Spacer()
			subtleButton(translate("Cancel"), nil, func() {
				sig.Set(nil)
				p.answer(false)
			})
			accentButton(translate("Open Browser"), iconExternalLink, func() {
				sig.Set(nil)
				a.openURL(p.authURL)
				p.answer(true)
			})
		})
	})
}

func (a *app) checkModeHandler(win *mygo.Window, sig *ui.Signal[*checkModePrompt], peerLabel string) tailssh.CheckModeHandler {
	return func(ctx context.Context, authURL string) error {
		done := make(chan bool, 1)
		var once sync.Once
		finish := func(ok bool) {
			once.Do(func() {
				done <- ok
			})
		}

		prompt := &checkModePrompt{
			peerLabel: peerLabel,
			authURL:   authURL,
			answer:    finish,
		}

		win.Update(func() {
			if ctx.Err() != nil {
				finish(false)
				return
			}
			sig.Set(prompt)
		})

		select {
		case ok := <-done:
			if !ok {
				return context.Canceled
			}
			return nil
		case <-ctx.Done():
			win.Update(func() {
				if sig.Peek() == prompt {
					sig.Set(nil)
				}
			})
			return ctx.Err()
		}
	}
}

func (a *app) openSSHTab(peer sshPeerInfo, username, termName string) {
	if err := loadTerminalLibrary(); err != nil {
		a.message.Set(err.Error())
		return
	}
	if a.termWin == nil {
		a.termWin = newTerminalWindow(a)
	}
	if _, err := a.termWin.openTab(peer, username, termName); err != nil {
		a.message.Set(fmt.Sprintf("%s: %v", translate("Failed to open SSH terminal"), err))
		if len(a.termWin.tabs.Peek()) == 0 {
			a.termWin.window.Close()
		}
		return
	}
	a.termWin.window.Show()
	a.termWin.window.Focus()
}

func (a *app) ensureSFTPManager() *sftpmount.Manager {
	a.sftpMu.Lock()
	if a.sftpMgr == nil {
		mgr := sftpmount.NewManager()
		mgr.OnChange(func() {
			if a.window != nil {
				a.window.Update(a.refreshSFTPState)
			}
		})
		a.sftpMgr = mgr
	}
	if a.sftpBusy == nil {
		a.sftpBusy = make(map[string]bool)
	}
	if a.sftpClients == nil {
		a.sftpClients = make(map[string]*tailssh.Client)
	}
	mgr := a.sftpMgr
	a.sftpMu.Unlock()
	return mgr
}

func (a *app) sftpMountInfo(peerID string) (*sftpmount.MountInfo, bool) {
	if peerID == "" {
		return nil, false
	}
	a.sftpMu.Lock()
	mgr := a.sftpMgr
	a.sftpMu.Unlock()
	if mgr == nil {
		return nil, false
	}
	return mgr.Get(peerID)
}

func (a *app) isSFTPBusy(peerID string) bool {
	if peerID == "" {
		return false
	}
	a.sftpMu.Lock()
	defer a.sftpMu.Unlock()
	return a.sftpBusy[peerID]
}

func (a *app) setSFTPBusy(peerID string, busy bool) {
	a.sftpMu.Lock()
	if a.sftpBusy == nil {
		a.sftpBusy = make(map[string]bool)
	}
	if busy {
		a.sftpBusy[peerID] = true
	} else {
		delete(a.sftpBusy, peerID)
	}
	a.sftpMu.Unlock()
}

func (a *app) closeSFTPClient(peerID string) {
	a.sftpMu.Lock()
	client := a.sftpClients[peerID]
	delete(a.sftpClients, peerID)
	a.sftpMu.Unlock()
	if client != nil {
		_ = client.Close()
	}
}

func (a *app) refreshSFTPState() {
	a.sftpMu.Lock()
	mgr := a.sftpMgr
	var stale []*tailssh.Client
	if mgr != nil {
		for id, c := range a.sftpClients {
			if a.sftpBusy[id] {
				continue
			}
			if _, ok := mgr.Get(id); !ok {
				stale = append(stale, c)
				delete(a.sftpClients, id)
			}
		}
	}
	a.sftpMu.Unlock()

	for _, c := range stale {
		go func(client *tailssh.Client) {
			_ = client.Close()
		}(c)
	}
	a.revision.Set(a.revision.Peek() + 1)
}

func (a *app) toggleSFTPMount(p *localapi.Peer) {
	if p == nil || p.ID == "" || a.isSFTPBusy(p.ID) {
		return
	}
	mgr := a.ensureSFTPManager()
	if _, mounted := mgr.Get(p.ID); mounted {
		a.setSFTPBusy(p.ID, true)
		a.revision.Set(a.revision.Peek() + 1)
		id := p.ID
		go func() {
			err := mgr.Unmount(id)
			if err == nil {
				a.closeSFTPClient(id)
			}
			a.window.Update(func() {
				a.setSFTPBusy(id, false)
				a.refreshSFTPState()
				if err != nil {
					a.message.Set(fmt.Sprintf("%s: %v", translate("Failed to unmount SFTP"), err))
				}
			})
		}()
		return
	}
	if !p.Online || !p.SSHEnabled() {
		return
	}
	a.promptSSH(p, "sftp")
}

func (a *app) mountSFTP(peer sshPeerInfo, username string) {
	mgr := a.ensureSFTPManager()
	baseDir := a.config.SFTPMountDir
	target := tailssh.Target{
		PeerID:   peer.id,
		Hostname: peer.hostname,
		Addr:     peer.addr,
		HostKeys: peer.hostKeys,
		User:     username,
	}

	a.setSFTPBusy(peer.id, true)
	a.revision.Set(a.revision.Peek() + 1)

	go func() {
		ctx, cancel := context.WithTimeout(a.ctx, 2*time.Minute)
		defer cancel()

		client, dialErr := tailssh.Dial(ctx, target, a.checkModeHandler(a.window, a.checkPrompt, peer.name))
		if dialErr != nil {
			a.window.Update(func() {
				a.setSFTPBusy(peer.id, false)
				a.refreshSFTPState()
				if !errors.Is(dialErr, context.Canceled) {
					a.showSFTPError(dialErr)
				}
			})
			return
		}

		info, mountErr := mgr.Mount(ctx, client, peer.id, peer.hostname, baseDir)
		if mountErr != nil {
			_ = client.Close()
			a.window.Update(func() {
				a.setSFTPBusy(peer.id, false)
				a.refreshSFTPState()
				a.showSFTPError(mountErr)
			})
			return
		}

		a.sftpMu.Lock()
		prev := a.sftpClients[peer.id]
		a.sftpClients[peer.id] = client
		a.sftpMu.Unlock()
		if prev != nil && prev != client {
			_ = prev.Close()
		}

		a.window.Update(func() {
			a.setSFTPBusy(peer.id, false)
			a.refreshSFTPState()
			a.message.Set(fmt.Sprintf("%s %s", translate("Mounted SFTP at"), info.MountPoint))
		})
	}()
}

func (a *app) showSFTPError(err error) {
	if serverMsg := tailssh.ServerMessage(err); serverMsg != "" {
		mygo.Dialog.Error(translate("Failed to Mount SFTP"), serverMsg)
		return
	}
	a.message.Set(fmt.Sprintf("%s: %v", translate("Failed to Mount SFTP"), err))
}

func (a *app) openSFTPMount(p *localapi.Peer) {
	if p == nil {
		return
	}
	info, ok := a.sftpMountInfo(p.ID)
	if !ok {
		return
	}
	if err := mygo.Shell.OpenPath(info.OpenPath); err != nil {
		a.message.Set(err.Error())
	}
}

func (a *app) unmountAllSFTP() {
	a.sftpMu.Lock()
	mgr := a.sftpMgr
	clients := make([]*tailssh.Client, 0, len(a.sftpClients))
	for id, c := range a.sftpClients {
		clients = append(clients, c)
		delete(a.sftpClients, id)
	}
	a.sftpMu.Unlock()

	if mgr != nil {
		mgr.UnmountAll()
	}
	for _, c := range clients {
		_ = c.Close()
	}
}
