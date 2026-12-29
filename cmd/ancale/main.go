package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"log"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/xchacha20-poly1305/ancale/internal/icon"
	"github.com/xchacha20-poly1305/ancale/internal/localapi"
	"github.com/xchacha20-poly1305/ancale/internal/sftpmount"
	"github.com/xchacha20-poly1305/ancale/internal/taildrop"
	"github.com/xchacha20-poly1305/ancale/internal/tailssh"
)

var version = "dev"

type settings struct {
	Tray, Offline, AutoSave, Recommended bool
	Folder                               string
	Previous                             map[string]string
	Theme                                string            `json:",omitempty"`
	TerminalFontFamily                   string            `json:",omitempty"`
	TerminalFontSize                     float32           `json:",omitempty"`
	TerminalTheme                        string            `json:",omitempty"`
	TerminalTerm                         string            `json:",omitempty"`
	SFTPMountDir                         string            `json:",omitempty"`
	SSHUsers                             map[string]string `json:",omitempty"`
}

type app struct {
	window                                        *mygo.Window
	termWin                                       *terminalWindow
	tray                                          *mygo.Tray
	dir                                           string
	config                                        settings
	ctx                                           context.Context
	apiClient                                     *localapi.Client
	refresh                                       chan struct{}
	state                                         *ui.Signal[*localapi.Snapshot]
	traffic                                       *ui.Signal[*localapi.Snapshot]
	profile                                       string
	page, search, prefix, server, message, report *ui.Signal[string]
	themeMode                                     *ui.Signal[string]
	copied                                        *ui.Signal[string]
	copiedTimer                                   *time.Timer
	accountMenu                                   *ui.Signal[bool]
	revision                                      *ui.Signal[int]
	busy                                          *ui.Signal[bool]
	sshPrompt                                     *ui.Signal[*sshPromptState]
	checkPrompt                                   *ui.Signal[*checkModePrompt]
	termFontInput                                 *ui.Signal[string]
	termSizeInput                                 *ui.Signal[string]
	termScheme                                    *ui.Signal[string]
	input                                         ui.Element
	opening                                       []string
	auth                                          string
	login                                         bool
	failed                                        map[string]time.Time
	cancel                                        context.CancelFunc

	sftpMu      sync.Mutex
	sftpMgr     *sftpmount.Manager
	sftpBusy    map[string]bool
	sftpClients map[string]*tailssh.Client
}

func main() {
	showVersion := flag.Bool("version", false, "Print the Ancale version and exit")
	hideWindow := flag.Bool("hide-window", false, "Start with the window hidden in the system tray")
	flag.Parse()
	if *showVersion {
		fmt.Println(version)
		return
	}

	mygo.App.SetName("Ancale")
	mygo.App.SetLanguages("en", "zh-Hans", "ja", "es", "pt")
	if !mygo.App.RequestSingleInstanceLock() {
		return
	}
	dir, err := os.UserConfigDir()
	if err != nil {
		log.Fatal(err)
	}
	ctx, stop := context.WithCancel(context.Background())
	defer stop()
	a := &app{
		dir:           filepath.Join(dir, "ancale"),
		ctx:           ctx,
		refresh:       make(chan struct{}, 1),
		config:        settings{Tray: true, Offline: true},
		failed:        make(map[string]time.Time),
		revision:      ui.NewSignal(0),
		state:         ui.NewSignal[*localapi.Snapshot](nil),
		traffic:       ui.NewSignal[*localapi.Snapshot](nil),
		page:          ui.NewSignal("self"),
		search:        ui.NewSignal(""),
		prefix:        ui.NewSignal(""),
		server:        ui.NewSignal(""),
		message:       ui.NewSignal(""),
		report:        ui.NewSignal(""),
		themeMode:     ui.NewSignal(themeModeSystem),
		copied:        ui.NewSignal(""),
		accountMenu:   ui.NewSignal(false),
		busy:          ui.NewSignal(false),
		sshPrompt:     ui.NewSignal[*sshPromptState](nil),
		checkPrompt:   ui.NewSignal[*checkModePrompt](nil),
		termFontInput: ui.NewSignal(""),
		termSizeInput: ui.NewSignal("13"),
		termScheme:    ui.NewSignal("system"),
	}
	if err := os.MkdirAll(a.dir, 0700); err != nil {
		log.Fatal(err)
	}
	if content, err := os.ReadFile(a.path()); err == nil {
		if err = json.Unmarshal(content, &a.config); err != nil {
			log.Fatal(err)
		}
	}
	if a.config.Previous == nil {
		a.config.Previous = make(map[string]string)
	}
	if a.config.SSHUsers == nil {
		a.config.SSHUsers = make(map[string]string)
	}
	a.config.Theme = normalizeThemeMode(a.config.Theme)
	a.themeMode.Set(a.config.Theme)
	applyMygoThemeSource(a.config.Theme)
	a.termFontInput.Set(a.config.TerminalFontFamily)
	if a.config.TerminalFontSize > 0 {
		a.termSizeInput.Set(strconv.FormatFloat(float64(a.config.TerminalFontSize), 'f', -1, 32))
	}
	a.termScheme.Set(a.terminalSchemeID())
	// MyGo forwards only registered extensions from argv. Taildrop also
	// accepts directories and files with no extension.
	a.queue(filesFromArgs(flag.Args(), ""))
	mygo.App.OnOpenFiles(a.queue)
	mygo.App.OnSecondInstance(func(args []string, wd string) {
		a.queue(filesFromArgs(args, wd))
		a.show()
	})
	mygo.App.OnActivate(func(bool) { a.show() })
	mygo.App.OnWillQuit(func(*mygo.QuitEvent) {
		if a.termWin != nil {
			tw := a.termWin
			a.termWin = nil
			tw.disposeAll()
			tw.window.Close()
		}
		a.unmountAllSFTP()
	})
	mygo.App.WhenReady(func() {
		hidden := a.config.Tray && *hideWindow && len(a.opening) == 0
		a.window = mygo.NewWindow(mygo.WindowOptions{
			Title:     "Ancale",
			Width:     940,
			Height:    720,
			MinWidth:  780,
			MinHeight: 540,
			Hidden:    hidden,
			Content:   ui.View(a.view),
		})
		_ = a.window.SetIcon(icon.PNG(true, 128))
		a.window.OnClose(func(e *mygo.CloseEvent) {
			if !e.Quitting && a.tray != nil {
				e.PreventDefault()
				a.window.Hide()
			}
		})
		a.window.OnFileDrop(func(e *mygo.FileDropEvent) {
			if snapshot := a.state.Peek(); snapshot != nil && snapshot.Targets[a.page.Peek()] {
				a.send(a.page.Peek(), e.Paths)
				return
			}
			a.queue(e.Paths)
		})
		a.menu()
		if hidden && a.tray == nil {
			a.show()
		}
		go a.monitor()
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}

func (a *app) show() {
	if a.window != nil {
		a.window.Show()
		a.window.Focus()
	}
}

func (a *app) path() string {
	return filepath.Join(a.dir, "preferences.json")
}

func (a *app) setThemeMode(mode string) {
	mode = normalizeThemeMode(mode)
	if a.config.Theme == mode && a.themeMode.Peek() == mode {
		return
	}
	a.config.Theme = mode
	a.themeMode.Set(mode)
	applyMygoThemeSource(mode)
	a.persist()
}

func (a *app) persist() {
	content, err := json.Marshal(a.config)
	if err == nil {
		err = os.WriteFile(a.path()+".tmp", content, 0600)
	}
	if err == nil {
		err = os.Rename(a.path()+".tmp", a.path())
	}
	if err != nil {
		a.message.Set(err.Error())
	}
}

func (a *app) wake() {
	select {
	case a.refresh <- struct{}{}:
	default:
	}
}

// One reader sequences snapshots. Keep the watch on a separate connection so
// a stalled notification stream cannot block a user-initiated refresh.
func (a *app) monitor() {
	for a.ctx.Err() == nil {
		c := localapi.New(a.ctx)
		a.observe(c)
		c.Close()
		select {
		case <-a.ctx.Done():
			return
		case <-time.After(2 * time.Second):
		}
	}
}

func (a *app) observe(c *localapi.Client) {
	ctx, stop := context.WithCancel(a.ctx)
	defer stop()
	tick := time.NewTicker(4 * time.Second)
	defer tick.Stop()
	go func() {
		for ctx.Err() == nil {
			_ = c.Watch(ctx, func(auth string) {
				if auth != "" {
					a.window.Update(func() {
						if a.apiClient == c {
							a.browse(auth)
						}
					})
				}
				a.wake()
			})
			a.wake()
			select {
			case <-ctx.Done():
				return
			case <-time.After(3 * time.Second):
			}
		}
	}()
	for {
		read, cancel := context.WithTimeout(ctx, 9*time.Second)
		s, err := c.Read(read)
		cancel()
		a.window.Update(func() {
			a.apply(c, s, err)
		})
		if err != nil {
			return
		}
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		case <-a.refresh:
			time.Sleep(120 * time.Millisecond)
		}
	}
}

func (a *app) apply(c *localapi.Client, s *localapi.Snapshot, err error) {
	old := a.state.Peek()
	a.apiClient = c
	if err != nil {
		if a.cancel != nil {
			a.cancel()
		}
		a.auth = ""
		a.login = false
		a.message.Set(err.Error())
		a.state.Set(nil)
		a.menu()
		return
	}
	if old == nil {
		a.message.Set("")
	}
	if a.profile != "" && a.profile != s.Current.ID {
		if a.cancel != nil {
			a.cancel()
		}
		go a.unmountAllSFTP()
		a.page.Set("self")
		a.opening = nil
		a.report.Set("")
		a.auth = ""
		a.search.Set("")
		a.prefix.Set("")
		a.server.Set("")
		a.copied.Set("")
		a.accountMenu.Set(false)
		a.failed = map[string]time.Time{}
	}
	a.profile = s.Current.ID
	if old != nil && old.Running() != s.Running() {
		notify(translate("Tailscale Status"), status(s))
	}
	if s.Running() {
		a.login = false
		a.auth = ""
	}
	if s.AuthURL != "" {
		a.browse(s.AuthURL)
	}
	if id := s.Prefs.ExitNodeID; id != "" && id != "auto:any" && s.Current.ID != "" && a.config.Previous[s.Current.ID] != id {
		a.config.Previous[s.Current.ID] = id
		a.persist()
	}
	// Engine counters change frequently. Keep inputs, focus and scroll positions
	// intact while updating just the selected peer’s live statistics.
	a.traffic.Set(s)
	if !sameView(old, s) {
		a.state.Set(s)
		a.menu()
		if s.FileErr == nil {
			for _, f := range s.Files {
				if old == nil || old.Current.ID != s.Current.ID || !slices.Contains(old.Files, f) {
					notify(translate("New Incoming File"), f.Name)
				}
			}
		}
	}
	a.auto(s)
}

func (a *app) browse(raw string) {
	a.auth = raw
	if !a.login {
		return
	}
	a.login = false
	a.openURL(raw)
}

func (a *app) openURL(raw string) {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || (u.Scheme != "https" && u.Scheme != "http") {
		a.message.Set(translate("Invalid URL"))
		return
	}
	if err = mygo.Shell.OpenExternal(raw); err != nil {
		a.message.Set(err.Error())
	}
}

type operation func(context.Context, *localapi.Client) error

func (a *app) run(op operation) {
	a.task(30*time.Second, op)
}

func (a *app) task(timeout time.Duration, op operation) {
	if a.busy.Peek() || a.state.Peek() == nil {
		return
	}
	a.busy.Set(true)
	a.message.Set("")
	c := a.apiClient
	var (
		ctx    context.Context
		cancel context.CancelFunc
	)
	if timeout == 0 {
		ctx, cancel = context.WithCancel(a.ctx)
	} else {
		ctx, cancel = context.WithTimeout(a.ctx, timeout)
	}
	a.cancel = cancel
	id := a.state.Peek().Current.ID
	go func() {
		defer cancel()
		var err error
		if id != "" {
			err = c.Check(ctx, id)
		}
		if err == nil {
			err = op(ctx, c)
		}
		a.window.Update(func() {
			a.cancel = nil
			a.busy.Set(false)
			if err == nil && a.message.Peek() == translate("Switching accounts") {
				a.message.Set("")
			}
			if err != nil {
				a.login = false
			}
			if errors.Is(err, localapi.ErrPermission) {
				a.message.Set(translate("User is not Tailscale Operator"))
			} else if err != nil {
				a.message.Set(err.Error())
			}
			a.menu()
			a.wake()
		})
	}()
}

func (a *app) edit(key string, value any) {
	a.run(func(ctx context.Context, c *localapi.Client) error {
		return c.Edit(ctx, map[string]any{key: value})
	})
}

func (a *app) connect() {
	s := a.state.Peek()
	if s == nil {
		return
	}
	if needsLogin(s) {
		if !a.confirm(translate("Open a browser to authenticate with Tailscale?"), translate("Open Browser")) {
			return
		}
		a.login = true
		if a.auth != "" {
			a.browse(a.auth)
			return
		}
		a.run(func(ctx context.Context, c *localapi.Client) error {
			return c.Login(ctx)
		})
	} else {
		a.edit("WantRunning", !connected(s))
	}
}

func (a *app) switchTo(id string) {
	if a.busy.Peek() {
		return
	}
	a.run(func(ctx context.Context, c *localapi.Client) error {
		return c.Switch(ctx, id)
	})
	a.message.Set(translate("Switching accounts"))
}

func (a *app) toggleExit() {
	s := a.state.Peek()
	if s == nil {
		return
	}
	auto, prev := a.config.Recommended, a.config.Previous[s.Current.ID]
	a.run(func(ctx context.Context, c *localapi.Client) error {
		return c.ToggleExit(ctx, !usingExit(s), auto, prev)
	})
}

func (a *app) inbox() taildrop.Inbox {
	return taildrop.Inbox{Client: a.apiClient, Profile: a.state.Peek().Current.ID, State: a.dir}
}

func (a *app) auto(s *localapi.Snapshot) {
	if a.busy.Peek() || s.FileErr != nil || s.ReadOnly || !s.Running() {
		return
	}
	box := a.inbox()
	for name := range a.failed {
		if !slices.ContainsFunc(s.Files, func(f localapi.File) bool {
			return f.Name == name
		}) {
			delete(a.failed, name)
		}
	}
	for _, file := range s.Files {
		pending := box.Pending(file.Name)
		if !pending && (!a.config.AutoSave || a.config.Folder == "") {
			continue
		}
		if time.Since(a.failed[file.Name]) < 20*time.Second {
			continue
		}
		a.failed[file.Name] = time.Now()
		dest := filepath.Join(a.config.Folder, filepath.Base(file.Name))
		a.task(0, func(ctx context.Context, _ *localapi.Client) error {
			if pending {
				return box.Retry(ctx, file)
			}
			return box.Save(ctx, file, dest, true)
		})
		return
	}
}

func (a *app) send(id string, paths []string) {
	if len(paths) == 0 || a.busy.Peek() {
		return
	}
	profile := a.state.Peek().Current.ID
	a.page.Set(id)
	a.opening = nil
	a.task(0, func(ctx context.Context, c *localapi.Client) error {
		var errs []error
		for _, path := range paths {
			if err := taildrop.Send(ctx, c, profile, id, path); err != nil {
				errs = append(errs, err)
			}
		}
		return errors.Join(errs...)
	})
}

func filesFromArgs(args []string, dir string) []string {
	var paths []string
	for _, arg := range args {
		if strings.HasPrefix(arg, "-") {
			continue
		}
		if u, err := url.Parse(arg); err == nil && u.Scheme == "file" {
			arg = u.Path
		}
		if !filepath.IsAbs(arg) {
			arg = filepath.Join(dir, arg)
		}
		if st, err := os.Stat(arg); err == nil && (st.IsDir() || st.Mode().IsRegular()) {
			paths = append(paths, arg)
		}
	}
	return paths
}

func (a *app) queue(paths []string) {
	if len(paths) == 0 {
		return
	}
	for _, p := range paths {
		if !slices.Contains(a.opening, p) {
			a.opening = append(a.opening, p)
		}
	}
	a.page.Set("send")
	a.show()
}

func sameView(old, next *localapi.Snapshot) bool {
	if old == nil || len(old.Peer) != len(next.Peer) {
		return false
	}
	for key, peer := range next.Peer {
		prev := old.Peer[key]
		if prev == nil {
			return false
		}
		a, b := *prev, *peer
		a.TxBytes, a.RxBytes, a.LastHandshake = b.TxBytes, b.RxBytes, b.LastHandshake
		if !reflect.DeepEqual(a, b) {
			return false
		}
	}
	a, b := *old, *next
	a.Peer, b.Peer = nil, nil
	return reflect.DeepEqual(a, b)
}
