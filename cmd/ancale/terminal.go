package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/netip"
	"runtime"
	"slices"
	"strings"
	"sync"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/xchacha20-poly1305/ancale/internal/icon"
	"github.com/xchacha20-poly1305/ancale/internal/tailssh"
	"github.com/xchacha20-poly1305/ancale/internal/terminal"
)

const (
	defaultTerminalCols = 80
	defaultTerminalRows = 24
	defaultTerminalTerm = "xterm-256color"
)

type sshPeerInfo struct {
	id       string
	name     string
	hostname string
	addr     netip.Addr
	hostKeys []string
}

type sshBridge struct {
	outR *io.PipeReader
	outW *io.PipeWriter

	outMu sync.Mutex

	mu        sync.Mutex
	closed    bool
	cols      int
	rows      int
	sess      *tailssh.Session
	writeCh   chan []byte
	writeDone chan struct{}
}

func newSSHBridge() *sshBridge {
	r, w := io.Pipe()
	return &sshBridge{
		outR: r,
		outW: w,
	}
}

func (b *sshBridge) Read(p []byte) (int, error) {
	return b.outR.Read(p)
}

func (b *sshBridge) Write(p []byte) (int, error) {
	b.mu.Lock()
	if b.closed {
		b.mu.Unlock()
		return 0, io.ErrClosedPipe
	}
	ch := b.writeCh
	done := b.writeDone
	b.mu.Unlock()

	if ch == nil {
		// Disconnected: accept and discard so terminal.Terminal keeps its input loop alive for Reconnect.
		return len(p), nil
	}
	cp := append([]byte(nil), p...)
	select {
	case ch <- cp:
		return len(p), nil
	case <-done:
		return len(p), nil
	}
}

func (b *sshBridge) Resize(cols, rows int) error {
	if cols <= 0 || rows <= 0 {
		return nil
	}
	b.mu.Lock()
	b.cols, b.rows = cols, rows
	sess := b.sess
	b.mu.Unlock()
	if sess != nil {
		return sess.Resize(cols, rows)
	}
	return nil
}

func (b *sshBridge) size() (int, int) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.cols, b.rows
}

func (b *sshBridge) attach(sess *tailssh.Session, stdin io.WriteCloser) {
	writeCh := make(chan []byte, 256)
	writeDone := make(chan struct{})

	b.mu.Lock()
	if b.closed {
		b.mu.Unlock()
		_ = stdin.Close()
		return
	}
	if b.writeDone != nil {
		close(b.writeDone)
	}
	b.sess = sess
	b.writeCh = writeCh
	b.writeDone = writeDone
	b.mu.Unlock()

	go func() {
		defer func() { _ = stdin.Close() }()
		for {
			select {
			case <-writeDone:
				return
			case data := <-writeCh:
				if _, err := stdin.Write(data); err != nil {
					return
				}
			}
		}
	}()
}

func (b *sshBridge) detach(sess *tailssh.Session) {
	b.mu.Lock()
	if sess == nil || b.sess == sess {
		if b.writeDone != nil {
			close(b.writeDone)
			b.writeDone = nil
		}
		b.writeCh = nil
		b.sess = nil
	}
	b.mu.Unlock()
}

func (b *sshBridge) feed(data []byte) {
	if len(data) == 0 {
		return
	}
	b.outMu.Lock()
	defer b.outMu.Unlock()
	_, _ = b.outW.Write(data)
}

func (b *sshBridge) feedText(msg string) {
	if msg == "" {
		return
	}
	b.feed([]byte(normalizeTerminalText(msg)))
}

func (b *sshBridge) Close() error {
	b.mu.Lock()
	already := b.closed
	b.closed = true
	if b.writeDone != nil {
		close(b.writeDone)
		b.writeDone = nil
	}
	b.writeCh = nil
	b.sess = nil
	b.mu.Unlock()
	if already {
		return nil
	}
	_ = b.outR.Close()
	_ = b.outW.Close()
	return nil
}

type terminalTabStatus uint8

const (
	tabStatusConnecting terminalTabStatus = iota
	tabStatusConnected
	tabStatusDisconnected
	tabStatusError
)

var (
	termTabActiveShadow = style.Shadow(style.BoxShadow{
		Y:     1,
		Blur:  2,
		Color: style.RGBA(0, 0, 0, 0.08),
	})
	termTabBarStyle = style.Of(
		style.Width(style.Fill),
		style.Align(style.Center),
		style.Gap(6),
		style.Padding(6, 10),
		style.Background(colorSidebarBg),
		style.BorderWidth(0, 0, 1, 0),
		style.BorderColor(colorSidebarBorder),
	)
	termTabCloseBtnStyle = style.Of(
		style.Padding(3),
		style.Radius(5),
		style.Background(style.Transparent),
		style.TextColor(style.Palette.TextMuted),
		style.Cursor(style.CursorPointer),
		style.NoShrink(true),
		style.Hover(style.Background(style.Palette.SurfaceHover), style.TextColor(style.Palette.Text)),
		style.Pressed(style.Background(style.Palette.SurfacePressed), style.TextColor(style.Palette.Text)),
	)
	termNewTabBtnStyle = style.Of(
		style.Padding(6),
		style.Radius(7),
		style.Background(style.Transparent),
		style.TextColor(style.Palette.TextMuted),
		style.Cursor(style.CursorPointer),
		style.NoShrink(true),
		style.Hover(style.Background(colorNavHoverBg), style.TextColor(style.Palette.Text)),
		style.Pressed(style.Background(style.Palette.SurfacePressed), style.TextColor(style.Palette.Text)),
	)
)

type terminalTab struct {
	id       int
	app      *app
	win      *terminalWindow
	peer     sshPeerInfo
	username string
	termName string

	bridge *sshBridge
	term   *terminal.Terminal

	title           *ui.Signal[string]
	status          *ui.Signal[terminalTabStatus]
	bannerMsg       *ui.Signal[string]
	bannerReconnect *ui.Signal[bool]

	mu         sync.Mutex
	disposed   bool
	connectGen uint64
	cancel     context.CancelFunc
	client     *tailssh.Client
	sess       *tailssh.Session
}

type terminalWindow struct {
	app      *app
	window   *mygo.Window
	tabs     *ui.Signal[[]*terminalTab]
	activeID *ui.Signal[int]
	nextID   int

	checkPrompt *ui.Signal[*checkModePrompt]
}

func newTerminalWindow(a *app) *terminalWindow {
	tw := &terminalWindow{
		app:         a,
		tabs:        ui.NewSignalFunc[[]*terminalTab](nil, nil),
		activeID:    ui.NewSignal(0),
		checkPrompt: ui.NewSignal[*checkModePrompt](nil),
	}
	tw.window = mygo.NewWindow(mygo.WindowOptions{
		Title:     translate("SSH Terminal"),
		Width:     900,
		Height:    600,
		MinWidth:  420,
		MinHeight: 320,
		Content:   ui.View(tw.view),
	})
	_ = tw.window.SetIcon(icon.PNG(true, 128))
	tw.window.OnClosed(func() {
		tw.disposeAll()
		if a.termWin == tw {
			a.termWin = nil
		}
	})
	return tw
}

func (tw *terminalWindow) themeMode() string {
	if tw.app != nil && tw.app.themeMode != nil {
		return tw.app.themeMode.Get()
	}
	return themeModeSystem
}

func (tw *terminalWindow) view() {
	if runtime.GOOS == "darwin" {
		ui.Shortcut(ui.Cmd, ui.KeyT, tw.duplicateActiveTab)
		ui.Shortcut(ui.Cmd, ui.KeyW, tw.closeActiveTab)
	}
	ui.Watch(tw.themeMode, func(m, _ string) {
		applyWindowTheme(ui.Current(), m)
	})

	ui.Themed(func() *ui.Theme {
		return activeTheme(tw.themeMode())
	}).Style(style.Width(style.Fill), style.Height(style.Fill)).
		Children(func() {
			tw.app.renderCheckModeDialog(tw.checkPrompt)

			ui.Column().
				Style(style.Width(style.Fill), style.Height(style.Fill)).
				Children(func() {
					ui.Row().Style(termTabBarStyle).Children(func() {
						ui.Row().
							Style(style.Grow(1), style.Width(0), style.Gap(4), style.Align(style.Center)).
							Children(func() {
								ui.Dynamic(func() {
									tabs := tw.tabs.Get()
									active := tw.activeID.Get()
									for _, tab := range tabs {
										selected := tab.id == active
										tw.renderTab(tab, selected)
									}
								})
							})
						ui.ButtonBase().
							Label(translate("New tab")).
							Style(termNewTabBtnStyle).
							OnClick(tw.duplicateActiveTab).
							Children(func() {
								uiIcon(iconPlus, 15)
							})
					})
					ui.Dynamic(func() {
						tab := tw.activeTab()
						if tab == nil {
							return
						}
						ui.Column().
							Style(style.Width(style.Fill), style.Grow(1), style.Height(0)).
							Children(func() {
								ui.Dynamic(func() {
									msg := tab.bannerMsg.Get()
									if msg == "" {
										return
									}
									tw.renderTabBanner(tab, msg, tab.status.Get(), tab.bannerReconnect.Get())
								})
								terminal.View(tab.term).
									Style(style.Width(style.Fill), style.Grow(1), style.Height(0)).
									Focus()
							})
					})
				})
		})
}

func (tw *terminalWindow) renderTab(tab *terminalTab, selected bool) {
	st := tab.status.Get()
	dotColor := colorOfflineDot
	switch st {
	case tabStatusConnected:
		dotColor = colorOnlineDot
	case tabStatusConnecting:
		dotColor = style.Palette.Warning
	case tabStatusError:
		dotColor = style.Palette.Danger
	}

	label := tab.title.Get()
	if label == "" {
		label = tab.defaultTitle()
	}

	tabStyle := style.Of(
		style.Radius(8),
		style.Padding(5, 8, 5, 10),
		style.Gap(2),
	)
	if selected {
		tabStyle = style.Of(
			tabStyle,
			style.Padding(5, 8, 3, 10),
			style.Background(colorCardBg),
			style.BorderWidth(1),
			style.BorderColor(colorCardBorder),
			termTabActiveShadow,
		)
	} else {
		tabStyle = style.Of(
			tabStyle,
			style.Background(style.Transparent),
			style.Hover(style.Background(colorNavHoverBg)),
		)
	}

	ui.Column().Style(tabStyle).Children(func() {
		ui.Row().Style(style.Align(style.Center), style.Gap(7)).Children(func() {
			lblStyle := style.Of(
				style.Font(monoFontFamily()),
				style.FontSize(12),
				style.MaxLines(1),
				style.NoWrap(true),
			)
			if selected {
				lblStyle = style.Of(lblStyle, style.FontWeight(style.Semibold), style.TextColor(style.Palette.Text))
			} else {
				lblStyle = style.Of(lblStyle, style.FontWeight(style.Medium), style.TextColor(style.Palette.TextMuted))
			}
			ui.Row().
				Style(style.Align(style.Center), style.Gap(7), style.Cursor(style.CursorPointer)).
				OnClick(func() {
					tw.selectTab(tab.id)
				}).
				Children(func() {
					ui.Box().Style(
						style.Width(7),
						style.Height(7),
						style.Radius(999),
						style.Background(dotColor),
						style.NoShrink(true),
					)
					ui.Text(label).Style(lblStyle)
				})
			ui.ButtonBase().
				Label(translate("Close")).
				Style(termTabCloseBtnStyle).
				OnClick(func() {
					tw.closeTab(tab.id)
				}).
				Children(func() {
					uiIcon(iconClose, 12)
				})
		})
		if selected {
			ui.Box().Style(
				style.Width(style.Fill),
				style.Height(2),
				style.Radius(999),
				style.Background(style.Palette.Accent),
			)
		}
	})
}

func (tw *terminalWindow) renderTabBanner(tab *terminalTab, msg string, tabStatus terminalTabStatus, showReconnect bool) {
	bg, border, fg, ic := colorBannerInfoBg, colorBannerInfoBorder, colorBannerInfoFg, iconInfo
	switch tabStatus {
	case tabStatusError:
		bg, border, fg, ic = colorBannerDangerBg, colorBannerDangerBorder, colorBannerDangerFg, iconAlert
	case tabStatusDisconnected:
		bg, border, fg, ic = colorBannerWarnBg, colorBannerWarnBorder, colorBannerWarnFg, iconAlert
	}

	ui.Box().Style(
		style.Width(style.Fill),
		style.Padding(8, 10),
		style.Background(style.Palette.Background),
		style.BorderWidth(0, 0, 1, 0),
		style.BorderColor(colorSubtleDivider),
	).Children(func() {
		ui.Row().Style(
			style.Width(style.Fill),
			style.Align(style.Center),
			style.Gap(10),
			style.Background(bg),
			style.BorderWidth(1, 1, 1, 3),
			style.BorderColor(border),
			style.Radius(9),
			style.Padding(8, 12),
		).Children(func() {
			uiIcon(ic, 16, style.TextColor(fg))
			ui.Text(msg).Style(style.Grow(1), style.Width(0), style.TextColor(fg), style.FontSize(13), style.MaxLines(2))
			if showReconnect {
				accentButton(translate("Reconnect"), iconRefresh, func() {
					tab.connect()
				})
			}
		})
	})
}

func (tw *terminalWindow) activeTab() *terminalTab {
	active := tw.activeID.Get()
	for _, tab := range tw.tabs.Get() {
		if tab.id == active {
			return tab
		}
	}
	return nil
}

func (tw *terminalWindow) activeTabPeek() *terminalTab {
	active := tw.activeID.Peek()
	for _, tab := range tw.tabs.Peek() {
		if tab.id == active {
			return tab
		}
	}
	return nil
}

func (tw *terminalWindow) selectTab(id int) {
	tw.activeID.Set(id)
	tw.syncTitle()
}

func (tw *terminalWindow) syncTitle() {
	tab := tw.activeTabPeek()
	if tab == nil {
		tw.window.SetTitle(translate("SSH Terminal"))
		return
	}
	title := tab.title.Peek()
	if title == "" {
		title = tab.defaultTitle()
	}
	tw.window.SetTitle(title)
}

func (tw *terminalWindow) duplicateActiveTab() {
	tab := tw.activeTabPeek()
	if tab == nil {
		return
	}
	if _, err := tw.openTab(tab.peer, tab.username, tab.termName); err != nil {
		tw.app.message.Set(fmt.Sprintf("%s: %v", translate("Failed to open SSH terminal"), err))
	}
}

func (tw *terminalWindow) closeActiveTab() {
	if tab := tw.activeTabPeek(); tab != nil {
		tw.closeTab(tab.id)
	}
}

func (tw *terminalWindow) openTab(peer sshPeerInfo, username, termName string) (*terminalTab, error) {
	if err := loadTerminalLibrary(); err != nil {
		return nil, err
	}
	if termName == "" {
		termName = tw.app.terminalTerm()
	}
	tw.nextID++
	id := tw.nextID

	bridge := newSSHBridge()
	light, dark := tw.app.terminalThemes()

	tab := &terminalTab{
		id:              id,
		app:             tw.app,
		win:             tw,
		peer:            peer,
		username:        username,
		termName:        termName,
		bridge:          bridge,
		title:           ui.NewSignal(""),
		status:          ui.NewSignal(tabStatusConnecting),
		bannerMsg:       ui.NewSignal(""),
		bannerReconnect: ui.NewSignal(false),
	}

	term, err := terminal.New(terminal.Options{
		Conn:          bridge,
		NoExitMessage: true,
		Font:          tw.app.terminalFont(),
		Theme:         light,
		DarkTheme:     dark,
		OnTitle: func(title string) {
			tw.window.Update(func() {
				if tab.isDisposed() {
					return
				}
				tab.title.Set(title)
				if tw.activeID.Peek() == tab.id {
					tw.syncTitle()
				}
			})
		},
		OnKey: func(mods ui.Modifiers, key ui.Key) bool {
			if runtime.GOOS != "darwin" && mods == ui.Ctrl|ui.Shift {
				switch key {
				case ui.KeyT:
					tw.duplicateActiveTab()
					return true
				case ui.KeyW:
					tw.closeActiveTab()
					return true
				}
			}
			return false
		},
	})
	if err != nil {
		_ = bridge.Close()
		return nil, err
	}
	tab.term = term

	tabs := append(slices.Clone(tw.tabs.Peek()), tab)
	tw.tabs.Set(tabs)
	tw.activeID.Set(tab.id)
	tw.syncTitle()

	tab.connect()
	return tab, nil
}

func (tw *terminalWindow) closeTab(id int) {
	tabs := slices.Clone(tw.tabs.Peek())
	idx := slices.IndexFunc(tabs, func(t *terminalTab) bool { return t.id == id })
	if idx < 0 {
		return
	}
	tab := tabs[idx]
	tabs = slices.Delete(tabs, idx, idx+1)
	tab.dispose()

	tw.tabs.Set(tabs)
	if len(tabs) == 0 {
		tw.activeID.Set(0)
		tw.window.Close()
		return
	}
	if tw.activeID.Peek() == id {
		nextIdx := min(idx, len(tabs)-1)
		tw.activeID.Set(tabs[nextIdx].id)
	}
	tw.syncTitle()
}

func (tw *terminalWindow) updateFont(font terminal.Font) {
	for _, tab := range tw.tabs.Peek() {
		if tab.term != nil {
			tab.term.SetFont(font)
		}
	}
}

func (tw *terminalWindow) updateTheme(light, dark *terminal.Theme) {
	for _, tab := range tw.tabs.Peek() {
		if tab.term != nil {
			tab.term.SetTheme(light, dark)
		}
	}
}

func (tw *terminalWindow) disposeAll() {
	tabs := tw.tabs.Peek()
	tw.tabs.Set(nil)
	tw.activeID.Set(0)
	for _, tab := range tabs {
		tab.dispose()
	}
}

func (tab *terminalTab) defaultTitle() string {
	if tab.username == "" {
		return tab.peer.name
	}
	return tab.username + "@" + tab.peer.name
}

func (tab *terminalTab) isDisposed() bool {
	tab.mu.Lock()
	defer tab.mu.Unlock()
	return tab.disposed
}

func (tab *terminalTab) isStale(gen uint64) bool {
	tab.mu.Lock()
	defer tab.mu.Unlock()
	return tab.disposed || tab.connectGen != gen
}

func (tab *terminalTab) setStatus(st terminalTabStatus, msg string, showReconnect bool) {
	tab.win.window.Update(func() {
		if tab.isDisposed() {
			return
		}
		tab.status.Set(st)
		tab.bannerMsg.Set(msg)
		tab.bannerReconnect.Set(showReconnect)
	})
}

func (tab *terminalTab) connect() {
	tab.closeSession()

	tab.mu.Lock()
	if tab.disposed {
		tab.mu.Unlock()
		return
	}
	tab.connectGen++
	gen := tab.connectGen
	ctx, cancel := context.WithCancel(tab.app.ctx)
	tab.cancel = cancel
	tab.mu.Unlock()

	target := tailssh.Target{
		PeerID:   tab.peer.id,
		Hostname: tab.peer.hostname,
		Addr:     tab.peer.addr,
		HostKeys: tab.peer.hostKeys,
		User:     tab.username,
	}

	var msgMu sync.Mutex
	var echoedMsgs []string
	target.OnServerMessage = func(msg string) {
		if tab.isStale(gen) {
			return
		}
		trimmed := strings.TrimSpace(strings.ReplaceAll(msg, "\r\n", "\n"))
		if trimmed == "" {
			return
		}
		msgMu.Lock()
		echoedMsgs = append(echoedMsgs, trimmed)
		msgMu.Unlock()
		tab.bridge.feedText(trimmed)
	}

	tab.setStatus(tabStatusConnecting, fmt.Sprintf("%s %s…", translate("Connecting to"), tab.defaultTitle()), false)

	go func() {
		client, err := tailssh.Dial(ctx, target, tab.app.checkModeHandler(tab.win.window, tab.win.checkPrompt, tab.peer.name))
		if err != nil {
			if tab.isStale(gen) {
				return
			}
			serverMsg := tailssh.ServerMessage(err)
			msgMu.Lock()
			echoed := strings.Join(echoedMsgs, "\n")
			msgMu.Unlock()
			if serverMsg != "" && serverMsg != echoed {
				tab.bridge.feedText(serverMsg)
			} else if serverMsg == "" && !errors.Is(err, context.Canceled) {
				tab.bridge.feedText(err.Error())
			}
			tab.setStatus(tabStatusError, singleLineBannerError(err), true)
			return
		}

		if tab.isStale(gen) {
			_ = client.Close()
			return
		}

		sess, err := client.NewSession()
		if err != nil {
			_ = client.Close()
			if !tab.isStale(gen) {
				tab.bridge.feedText(err.Error())
				tab.setStatus(tabStatusError, singleLineBannerError(err), true)
			}
			return
		}

		cols, rows := tab.bridge.size()
		if (cols <= 0 || rows <= 0) && tab.term != nil {
			cols, rows = tab.term.Size()
		}
		if cols <= 0 {
			cols = defaultTerminalCols
		}
		if rows <= 0 {
			rows = defaultTerminalRows
		}

		stdin, stdout, err := sess.StartShell(cols, rows, tab.termName)
		if err != nil {
			_ = sess.Close()
			_ = client.Close()
			if !tab.isStale(gen) {
				tab.bridge.feedText(err.Error())
				tab.setStatus(tabStatusError, singleLineBannerError(err), true)
			}
			return
		}

		tab.mu.Lock()
		if tab.disposed || tab.connectGen != gen {
			tab.mu.Unlock()
			_ = stdin.Close()
			_ = sess.Close()
			_ = client.Close()
			return
		}
		tab.client = client
		tab.sess = sess
		tab.mu.Unlock()

		tab.bridge.attach(sess, stdin)
		// Synchronize if the terminal view resized while SSH was connecting.
		if curCols, curRows := tab.bridge.size(); curCols > 0 && curRows > 0 && (curCols != cols || curRows != rows) {
			_ = sess.Resize(curCols, curRows)
		}

		tab.setStatus(tabStatusConnected, "", false)

		defer func() {
			tab.bridge.detach(sess)
			tab.mu.Lock()
			if tab.sess == sess {
				tab.sess = nil
				tab.client = nil
			}
			tab.mu.Unlock()
			_ = sess.Close()
			_ = client.Close()
		}()

		buf := make([]byte, 32*1024)
		for {
			n, readErr := stdout.Read(buf)
			if n > 0 {
				tab.bridge.feed(buf[:n])
			}
			if readErr != nil {
				waitErr := sess.Wait()
				if tab.isStale(gen) {
					return
				}
				if waitErr != nil && !errors.Is(waitErr, io.EOF) {
					tab.setStatus(tabStatusError, fmt.Sprintf("%s: %v", translate("Session closed"), waitErr), true)
				} else {
					tab.setStatus(tabStatusDisconnected, translate("SSH session disconnected"), true)
				}
				return
			}
		}
	}()
}

func (tab *terminalTab) closeSession() {
	tab.mu.Lock()
	tab.connectGen++
	cancel := tab.cancel
	tab.cancel = nil
	sess := tab.sess
	tab.sess = nil
	client := tab.client
	tab.client = nil
	tab.mu.Unlock()

	tab.bridge.detach(sess)
	if cancel != nil {
		cancel()
	}
	if sess != nil {
		_ = sess.Close()
	}
	if client != nil {
		_ = client.Close()
	}
}

func (tab *terminalTab) dispose() {
	tab.mu.Lock()
	already := tab.disposed
	tab.disposed = true
	tab.mu.Unlock()
	if already {
		return
	}

	tab.closeSession()
	_ = tab.bridge.Close()
	if tab.term != nil {
		_ = tab.term.Close()
		tab.term = nil
	}
}

func normalizeTerminalText(s string) string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\n", "\r\n")
	if s != "" && !strings.HasSuffix(s, "\r\n") {
		s += "\r\n"
	}
	return s
}

func singleLineSummary(s string) string {
	collapsed := strings.Join(strings.Fields(s), " ")
	const maxRunes = 120
	runes := []rune(collapsed)
	if len(runes) > maxRunes {
		return string(runes[:maxRunes-3]) + "..."
	}
	return collapsed
}

func singleLineBannerError(err error) string {
	if msg := tailssh.ServerMessage(err); msg != "" {
		return singleLineSummary(msg)
	}
	return singleLineSummary(err.Error())
}
