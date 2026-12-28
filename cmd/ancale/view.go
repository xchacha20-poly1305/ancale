package main

import (
	"cmp"
	"context"
	"fmt"
	"net/netip"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/xchacha20-poly1305/ancale/internal/localapi"
)

var (
	fill    = style.Width(style.Fill)
	grow    = style.Grow(1)
	muted   = style.Of(style.TextColor(style.Palette.TextMuted), style.FontSize(13))
	heading = style.Of(style.FontSize(23), style.FontWeight(style.Bold))
	line    = style.Of(fill, style.Align(style.Center), style.Gap(9))
	card    = style.Of(fill, style.Background(colorCardBg), style.BorderWidth(1), style.BorderColor(colorCardBorder), style.Padding(15), style.Radius(12), style.Gap(11))
)

func row(fn func()) {
	ui.Row().Style(line).Children(fn)
}

func field(k, v string) {
	row(func() {
		ui.Text(translate(k)).Style(muted)
		ui.Spacer()
		ui.Text(v).Style(style.FontSize(13), style.FontWeight(style.Medium))
	})
}

func (a *app) view() {
	applyWindowTheme(ui.Current(), a.themeMode.Peek())
	ui.Watch(a.themeMode.Get, func(mode, _ string) {
		applyWindowTheme(ui.Current(), mode)
	})
	ui.Themed(func() *ui.Theme {
		return activeTheme(a.themeMode.Get())
	}).Style(fill, style.Height(style.Fill)).Children(func() {
		ui.Shortcut(ui.Cmd, ui.KeyQ, mygo.App.Quit)
		ui.Shortcut(ui.Cmd, ui.KeyF, func() { a.input.Focus() })
		a.sshDialogs()
		ui.Row().Style(fill, style.Height(style.Fill)).Children(func() {
			a.sidebar()
			a.detailPane()
		})
	})
}

func (a *app) sidebar() {
	ui.Column().
		Style(
			style.Width(268),
			style.Height(style.Fill),
			style.Padding(14, 12, 12, 12),
			style.Gap(10),
			style.Background(colorSidebarBg),
			style.BorderWidth(0, 1, 0, 0),
			style.BorderColor(colorSidebarBorder),
		).
		Children(func() {
			// Brand header
			ui.Row().
				Style(fill, style.Align(style.Center), style.Gap(9), style.Padding(2, 4)).
				Children(func() {
					ui.Box().Style(
						style.Width(28),
						style.Height(28),
						style.Radius(8),
						style.Background(colorNavActiveBg),
						style.Align(style.Center),
						style.Justify(style.Center),
						style.NoShrink(true),
					).Children(func() {
						uiIcon(iconLogo, 16, style.TextColor(style.Palette.Accent))
					})
					ui.Text("Ancale").Style(style.FontSize(17), style.FontWeight(style.Bold))
					ui.Spacer()
					ui.Dynamic(func() {
						if a.busy.Get() {
							ui.Spinner().Label(translate("Working…"))
						}
					})
				})

			// Dedicated connection control bar
			ui.Dynamic(func() {
				state := a.state.Get()
				busy := a.busy.Get()
				dotColor := colorOfflineDot
				if state != nil && state.Running() {
					dotColor = colorOnlineDot
				} else if state != nil && needsLogin(state) {
					dotColor = style.Palette.Warning
				}
				ui.Row().Style(
					fill,
					style.Align(style.Center),
					style.Gap(8),
					style.Background(colorCardBg),
					style.BorderWidth(1),
					style.BorderColor(colorCardBorder),
					style.Radius(10),
					style.Padding(8, 10),
				).Children(func() {
					ui.Box().Style(
						style.Width(8),
						style.Height(8),
						style.Radius(999),
						style.Background(dotColor),
						style.NoShrink(true),
					)
					ui.Text(status(state)).Style(grow, style.Width(0), style.FontSize(13), style.FontWeight(style.Medium), style.MaxLines(1))
					if state != nil {
						if needsLogin(state) {
							accentButton(translate("Open Browser"), iconExternalLink, a.connect).
								Disabled(busy).
								Style(style.Padding(5, 9), style.FontSize(12))
						} else {
							online := connected(state)
							sig := ui.NewSignal(online)
							initialized := false
							last := online
							ui.Watch(sig.Get, func(next, _ bool) {
								if !initialized {
									initialized = true
									return
								}
								if next != last {
									last = next
									a.connect()
								}
							})
							sw := ui.Switch(sig, "").
								Label(action(state)).
								Style(style.Cursor(style.CursorPointer))
							if busy {
								sw.Disabled(true)
							}
						}
					}
				})
			})

			// Overview navigation
			ui.Dynamic(func() {
				state := a.state.Get()
				page := a.page.Get()
				selfSub := ""
				if state != nil && state.Self != nil && len(state.Self.TailscaleIPs) > 0 {
					selfSub = state.Self.TailscaleIPs[0]
				}
				ui.Column().Style(fill, style.Gap(2)).Children(func() {
					sidebarNavItem(page == "self", iconLaptop, translate("This machine"), selfSub, "", "", func() {
						a.page.Set("self")
						a.message.Set("")
					})
					if state != nil && state.Running() {
						badge := ""
						if n := len(state.Files); n > 0 {
							badge = strconv.Itoa(n)
						}
						sidebarNavItem(page == "files", iconFolder, translate("Files"), "", badge, "", func() {
							a.page.Set("files")
							a.message.Set("")
						})
					}
				})
			})

			// Search box
			ui.Row().Style(
				fill,
				style.Align(style.Center),
				style.Gap(6),
				style.Background(colorCardBg),
				style.BorderWidth(1),
				style.BorderColor(colorCardBorder),
				style.Radius(9),
				style.Padding(0, 9),
			).Children(func() {
				uiIcon(iconSearch, 14, style.TextColor(style.Palette.TextMuted))
				a.input = ui.TextInput(a.search).
					Placeholder(translate("Search peers")).
					Style(grow, style.Width(0), style.Background(style.Transparent), style.BorderWidth(0), style.Padding(7, 2), style.FontSize(13))
			})

			// Peers list
			ui.ScrollView().Style(fill, grow, style.Height(0), style.Gap(2)).Children(func() {
				ui.Dynamic(func() {
					a.revision.Get()
					state := a.state.Get()
					page := a.page.Get()
					if state == nil || !state.Running() || state.Self == nil {
						return
					}
					ui.Box().Style(style.Padding(4, 4, 4, 4)).Children(func() {
						sectionLabel(nil, translate("Peers"))
					})
					peers := a.peers(state, false)
					if len(peers) == 0 {
						ui.Text(translate("No matching peers")).Style(muted, style.Padding(6, 10))
					}
					for _, peer := range peers {
						dot := "offline"
						if peer.ExitNode {
							dot = "exit"
						} else if peer.Online {
							dot = "online"
						}
						sub := ""
						if len(peer.TailscaleIPs) > 0 {
							sub = peer.TailscaleIPs[0]
						}
						badge := ""
						if peer.ExitNode {
							badge = translate("Exit")
						}
						p := peer
						sidebarNavItem(page == p.ID, nil, p.Name(), sub, badge, dot, func() {
							a.page.Set(p.ID)
							a.message.Set("")
						})
					}
					if slices.Contains(state.Self.Capabilities, "mullvad") || hasMullvad(state) {
						ui.Box().Style(style.Height(4))
						sidebarNavItem(page == "mullvad", iconGlobe, translate("Mullvad Exit Nodes"), "", "", "", func() {
							a.page.Set("mullvad")
							a.message.Set("")
						})
					}
				})
			})

			// Pinned footer: Account Switcher + Preferences
			cardDivider()
			ui.Dynamic(func() {
				state := a.state.Get()
				page := a.page.Get()
				ui.Column().Style(fill, style.Gap(4)).Children(func() {
					if state != nil && state.Current.ID != "" {
						a.accountSwitcher(state)
					}
					sidebarNavItem(page == "prefs", iconSettings, translate("Preferences"), "", "", "", func() {
						a.page.Set("prefs")
						a.message.Set("")
					})
				})
			})
		})
}

func (a *app) accountSwitcher(st *localapi.Snapshot) {
	multi := len(st.Profiles) > 1
	sub := translate("Account")
	if multi {
		sub = translate("Switch account")
	}
	anchor := ui.ButtonBase().Label(st.Current.Label()).Style(
		fill,
		style.MinHeight(42),
		style.Padding(7, 10),
		style.Radius(9),
		style.Gap(9),
		style.Align(style.Center),
		style.Background(colorCardBg),
		style.BorderWidth(1),
		style.BorderColor(colorCardBorder),
		style.Cursor(style.CursorPointer),
		style.Hover(style.Background(style.Palette.SurfaceHover)),
		style.Pressed(style.Background(style.Palette.SurfacePressed)),
	).OnClick(func() {
		if multi {
			a.accountMenu.Set(!a.accountMenu.Peek())
		}
	})
	anchor.Children(func() {
		ui.Box().Style(
			style.Width(26),
			style.Height(26),
			style.Radius(999),
			style.Background(colorNavActiveBg),
			style.Align(style.Center),
			style.Justify(style.Center),
			style.NoShrink(true),
		).Children(func() {
			uiIcon(iconUser, 14, style.TextColor(colorNavActiveFg))
		})
		ui.Column().Style(grow, style.Width(0), style.Gap(1)).Children(func() {
			ui.Text(st.Current.Label()).Style(style.FontSize(13), style.FontWeight(style.Medium), style.MaxLines(1))
			ui.Text(sub).Style(style.TextColor(style.Palette.TextMuted), style.FontSize(11), style.MaxLines(1))
		})
		if multi {
			uiIcon(iconChevronDown, 14, style.TextColor(style.Palette.TextMuted))
		}
	})
	if multi {
		ui.Popover(anchor, a.accountMenu, func(panel ui.Element) {
			panel.Style(
				style.Background(colorCardBg),
				style.BorderWidth(1),
				style.BorderColor(colorCardBorder),
				style.Radius(10),
				style.Padding(6),
				style.Gap(2),
			)
			for _, profile := range st.Profiles {
				p := profile
				isCurrent := p.ID == st.Current.ID
				item := ui.ButtonBase().Label(p.Label()).Style(
					fill,
					style.MinHeight(36),
					style.Padding(7, 10),
					style.Radius(7),
					style.Gap(8),
					style.Align(style.Center),
					style.Cursor(style.CursorPointer),
					style.Hover(style.Background(style.Palette.SurfaceHover)),
				).Disabled(a.busy.Get).OnClick(func() {
					a.accountMenu.Set(false)
					if !isCurrent {
						a.switchTo(p.ID)
					}
				})
				item.Children(func() {
					uiIcon(iconUser, 14, style.TextColor(style.Palette.TextMuted))
					weight := style.Regular
					if isCurrent {
						weight = style.Semibold
					}
					ui.Text(p.Label()).Style(grow, style.Width(0), style.FontSize(13), style.FontWeight(weight), style.MaxLines(1))
					if isCurrent {
						uiIcon(iconCheck, 14, style.TextColor(style.Palette.Accent))
					}
				})
			}
		}, ui.Placement{Side: ui.SideTop, MatchWidth: true, Offset: 6})
	}
}

func (a *app) detailPane() {
	ui.Column().Style(grow, style.Width(0), style.Height(style.Fill), style.Padding(22, 28, 22, 28), style.Gap(12)).Children(func() {
		ui.Dynamic(func() {
			if msg := a.message.Get(); msg != "" {
				kind := "danger"
				switch {
				case msg == translate("Switching accounts"):
					kind = "info"
				case strings.HasPrefix(msg, translate("Mounted SFTP at")):
					kind = "success"
				case msg == translate("User is not Tailscale Operator"):
					kind = "warning"
				}
				inlineBanner(kind, msg, func() {
					a.message.Set("")
				})
			}
		})
		detailScroll := ui.ScrollView().Style(fill, grow, style.Height(0), style.Gap(16))
		ui.Watch(a.page.Get, func(_, _ string) {
			detailScroll.ScrollTo(0, 0)
		})
		detailScroll.Children(func() {
			ui.Dynamic(func() {
				a.revision.Get()
				state := a.state.Get()
				page := a.page.Get()
				if page == "prefs" {
					a.preferences(state)
					return
				}
				if state == nil {
					heroHeader(translate("Not connected"), translate("Waiting for Tailscale daemon…"), false, translate("Offline"), nil)
					return
				}
				if state.ReadOnly || missingOperator(state.Prefs.OperatorUser) {
					inlineBanner("warning", translate("User is not Tailscale Operator"), nil)
					if missingOperator(state.Prefs.OperatorUser) {
						cmd := "sudo tailscale set --operator=$USER"
						insetCard(func() {
							a.copyRow(cmd, translate("Copy"))
						})
					}
				}
				if !state.Running() || state.Self == nil {
					heroHeader(status(state), "", false, status(state), func() {
						accentButton(action(state), iconPower, a.connect).Disabled(a.busy.Get)
					})
					return
				}
				switch page {
				case "files":
					a.files(state)
				case "send":
					a.targets(state)
				case "mullvad":
					a.mullvad(state)
				default:
					if p := state.Find(page); p != nil {
						a.peer(state, p, false)
					} else {
						a.peer(state, state.Self, true)
						a.self(state)
					}
				}
			})
		})
	})
}

func hasMullvad(st *localapi.Snapshot) bool {
	for _, peer := range st.Peer {
		if peer.Mullvad() {
			return true
		}
	}
	return false
}

func location(p *localapi.Peer) string {
	if p.Location == nil {
		return ""
	}
	return strings.Trim(strings.Join([]string{p.Location.Country, p.Location.City}, " · "), " ·")
}

func score(p *localapi.Peer, words []string) int {
	fields := append([]string{p.Name(), p.HostName, p.DNSName, location(p)}, p.TailscaleIPs...)
	if loc := p.Location; loc != nil {
		_, code, _ := strings.Cut(loc.City, ", ")
		fields = append(fields, loc.CityCode, loc.CountryCode, usStateNames[code])
	}
	total := 0
	for _, word := range words {
		best := 0
		for i, f := range fields {
			f = strings.ToLower(f)
			weight := max(1, 4-i)
			rank := 0
			switch {
			case f == word:
				rank = 100
			case strings.HasPrefix(f, word):
				rank = 80
			case strings.Contains(f, word):
				rank = 60
			default:
				rest := f
				rank = 30
				for _, r := range word {
					_, tail, found := strings.Cut(rest, string(r))
					if !found {
						rank = 0
						break
					}
					rest = tail
				}
			}
			best = max(best, rank*weight)
		}
		if best == 0 {
			return -1
		}
		total += best
	}
	return total
}

func (a *app) peers(st *localapi.Snapshot, mullvad bool) []*localapi.Peer {
	words := strings.Fields(strings.ToLower(a.search.Get()))
	var list []*localapi.Peer
	scores := make(map[*localapi.Peer]int)
	for _, peer := range st.Peer {
		if peer.Mullvad() != mullvad || (!mullvad && !peer.Online && !a.config.Offline) {
			continue
		}
		if n := score(peer, words); n >= 0 {
			list = append(list, peer)
			scores[peer] = n
		}
	}
	slices.SortFunc(list, func(x, y *localapi.Peer) int {
		if mullvad && country(x) != country(y) {
			return cmp.Compare(country(x), country(y))
		}
		if mullvad && location(x) != location(y) {
			return cmp.Compare(location(x), location(y))
		}
		return cmp.Or(cmp.Compare(scores[y], scores[x]), strings.Compare(x.Name(), y.Name()), strings.Compare(x.ID, y.ID))
	})
	return list
}

func (a *app) copy(v string) {
	mygo.Clipboard.WriteText(v)
	a.copied.Set(v)
	if a.copiedTimer != nil {
		a.copiedTimer.Stop()
	}
	a.copiedTimer = time.AfterFunc(1800*time.Millisecond, func() {
		if a.window != nil {
			a.window.Update(func() {
				if a.copied.Peek() == v {
					a.copied.Set("")
				}
			})
		}
	})
}

func (a *app) copyRow(value, defaultLabel string) {
	ui.Dynamic(func() {
		isCopied := a.copied.Get() == value
		label := defaultLabel
		if isCopied {
			label = translate("Copied")
		}
		monoCopyRow(value, label, isCopied, func() {
			a.copy(value)
		})
	})
}

func (a *app) pickAndSend(st *localapi.Snapshot, peerID string, dir bool) {
	paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
		Parent:    a.window,
		Multiple:  true,
		Directory: dir,
	})
	if err != nil {
		a.message.Set(err.Error())
		return
	}
	if current := a.state.Peek(); current != nil && current.Current.ID == st.Current.ID && current.Targets[peerID] {
		a.send(peerID, paths)
	}
}

func (a *app) peer(st *localapi.Snapshot, p *localapi.Peer, self bool) {
	online := self || p.Online
	statusText := translate("Offline")
	if online {
		statusText = translate("Online")
	}
	fqdn := strings.TrimSuffix(p.DNSName, ".")

	var heroActions func()
	if !self && (p.ExitNode || p.SSHEnabled() || st.Targets[p.ID]) {
		heroActions = func() {
			if p.ExitNode {
				exitBadge(translate("Exit node"))
			}
			if p.SSHEnabled() {
				accentButton(translate("SSH"), iconTerminal, func() {
					a.promptSSH(p, "ssh")
				}).Disabled(!p.Online)
			}
			if st.Targets[p.ID] {
				subtleButton(translate("Send file"), iconSend, func() {
					a.pickAndSend(st, p.ID, false)
				})
			}
		}
	}
	heroHeader(p.Name(), fqdn, online, statusText, heroActions)

	groupedCard(iconGlobe, translate("Tailscale IPs"), func() {
		if len(p.TailscaleIPs) == 0 {
			ui.Text(translate("No addresses.")).Style(muted)
		}
		for i, ip := range p.TailscaleIPs {
			if i > 0 {
				cardDivider()
			}
			a.copyRow(ip, translate("Copy"))
		}
		if fqdn != "" {
			if len(p.TailscaleIPs) > 0 {
				cardDivider()
			}
			a.copyRow(fqdn, translate("Copy FQDN"))
		}
	})
	if self {
		return
	}
	if p.ExitNodeOption {
		groupedCard(iconGlobe, translate("Exit node"), func() {
			a.exitSwitch(translate("Use as exit node"), p)
		})
	}
	if p.SSHEnabled() {
		groupedCard(iconTerminal, translate("Tailscale SSH"), func() {
			row(func() {
				ui.Text(translate("Open SSH Terminal")).Style(grow, style.FontSize(14), style.FontWeight(style.Medium))
				subtleButton(translate("Open"), iconTerminal, func() {
					a.promptSSH(p, "ssh")
				}).Disabled(!p.Online)
			})
			cardDivider()
			info, mounted := a.sftpMountInfo(p.ID)
			busy := a.isSFTPBusy(p.ID)
			row(func() {
				ui.Column().Style(grow, style.Width(0), style.Gap(2)).Children(func() {
					ui.Text(translate("Mount Filesystem (SFTP)")).Style(style.FontSize(14), style.FontWeight(style.Medium))
					if busy {
						if mounted {
							ui.Text(translate("Unmounting…")).Style(muted)
						} else {
							ui.Text(translate("Mounting…")).Style(muted)
						}
					} else if mounted {
						ui.Text(fmt.Sprintf("%s %s", translate("Mounted at"), info.MountPoint)).Style(muted, style.MaxLines(2))
					}
				})
				if mounted && !busy {
					subtleButton(translate("Open Folder"), iconFolder, func() {
						a.openSFTPMount(p)
					})
				}
				label := translate("Mount")
				if busy {
					label = translate("Working…")
				} else if mounted {
					label = translate("Unmount")
				}
				subtleButton(label, iconHardDrive, func() {
					a.toggleSFTPMount(p)
				}).Disabled(busy || (!p.Online && !mounted))
			})
		})
	}
	if st.Targets[p.ID] {
		groupedCard(iconSend, translate("Taildrop"), func() {
			row(func() {
				subtleButton(translate("Send file…"), iconSend, func() {
					a.pickAndSend(st, p.ID, false)
				})
				subtleButton(translate("Send directory…"), iconFolder, func() {
					a.pickAndSend(st, p.ID, true)
				})
			})
		})
	}
	groupedCard(iconInfo, translate("Activity"), func() {
		ui.Dynamic(func() {
			current := a.traffic.Get().Find(p.ID)
			if current == nil {
				return
			}
			metricGrid([]metricItem{
				{Label: translate("Bytes received"), Value: formatBytes(current.RxBytes), Mono: true},
				{Label: translate("Bytes sent"), Value: formatBytes(current.TxBytes), Mono: true},
				{Label: translate("Last handshake"), Value: stamp(current.LastHandshake)},
			})
		})
		cardDivider()
		field("Created at", stamp(p.Created))
		if !p.Online {
			cardDivider()
			field("Last seen", stamp(p.LastSeen))
		}
	})
}

func stamp(t time.Time) string {
	if t.IsZero() {
		return translate("Never")
	}
	return t.Local().Format(time.DateTime)
}

func (a *app) exitSwitch(label string, p *localapi.Peer) {
	settingSwitchRow(label, "", p.ExitNode, func() {
		if p.ExitNode {
			a.toggleExit()
			return
		}
		a.run(func(ctx context.Context, c *localapi.Client) error {
			return c.Exit(ctx, p.ID)
		})
	})
}

func country(p *localapi.Peer) string {
	if p.Location == nil {
		return "—"
	}
	return cmp.Or(p.Location.Country, p.Location.CountryCode, "—")
}

func (a *app) mullvad(st *localapi.Snapshot) {
	heroHeader(translate("Mullvad Exit Nodes"), "", false, "", nil)
	peers := a.peers(st, true)
	if len(peers) == 0 {
		insetCard(func() {
			ui.Row().Style(fill, style.Align(style.Center), style.Gap(10), style.Padding(8, 0)).Children(func() {
				uiIcon(iconGlobe, 18, style.TextColor(style.Palette.TextMuted))
				ui.Text(translate("No matching exit nodes")).Style(muted)
			})
		})
		return
	}
	if strings.TrimSpace(a.search.Get()) != "" {
		insetCard(func() {
			for i, p := range peers {
				if i > 0 {
					cardDivider()
				}
				a.exitSwitch(location(p)+"  ·  "+p.Name(), p)
			}
		})
		return
	}
	for len(peers) > 0 {
		name := country(peers[0])
		n := 1
		for n < len(peers) && country(peers[n]) == name {
			n++
		}
		nodes := peers[:n]
		active := slices.ContainsFunc(nodes, func(p *localapi.Peer) bool {
			return p.ExitNode
		})
		if active {
			name = "↗  " + name
		}
		insetCard(func() {
			ui.Collapsible(name, ui.NewSignal(active), func() {
				for i, node := range nodes {
					if i > 0 {
						cardDivider()
					}
					label := node.Name()
					if node.Location != nil && node.Location.City != "" {
						label = node.Location.City + "  ·  " + label
					}
					a.exitSwitch(label, node)
				}
			})
		})
		peers = peers[n:]
	}
}

func (a *app) self(snapshot *localapi.Snapshot) {
	prefs := snapshot.Prefs
	groupedCard(iconGlobe, translate("Exit node"), func() {
		settingSwitchRow(translate("Use Exit Node"), "", usingExit(snapshot), a.toggleExit)
		active := prefs.ExitNodeID
		if snapshot.ExitNodeStatus != nil {
			active = snapshot.ExitNodeStatus.ID
		}
		if peer := snapshot.Find(active); peer != nil {
			cardDivider()
			ui.ButtonBase().Label(peer.Name()).Style(
				fill,
				style.Padding(6, 8),
				style.Radius(8),
				style.Align(style.Center),
				style.Gap(8),
				style.Cursor(style.CursorPointer),
				style.Hover(style.Background(style.Palette.SurfaceHover)),
			).OnClick(func() {
				if peer.Mullvad() {
					a.search.Set(peer.Name())
					a.page.Set("mullvad")
				} else {
					a.page.Set(peer.ID)
				}
			}).Children(func() {
				exitBadge(translate("Active"))
				ui.Text(strings.TrimSpace(peer.Name()+"  "+location(peer))).Style(grow, style.Width(0), style.FontSize(13), style.FontWeight(style.Medium), style.MaxLines(1))
				uiIcon(iconChevronRight, 15, style.TextColor(style.Palette.TextMuted))
			})
		}
		if usingExit(snapshot) && snapshot.Find(active) == nil {
			cardDivider()
			ui.Text(cmp.Or(prefs.ExitNodeIP, prefs.ExitNodeID, "…")).Style(muted)
		}
		cardDivider()
		settingSwitchRow(translate("Allow LAN access"), "", prefs.ExitNodeAllowLANAccess, func() {
			a.edit("ExitNodeAllowLANAccess", !prefs.ExitNodeAllowLANAccess)
		})
		cardDivider()
		settingSwitchRow(translate("Advertise exit node"), "", slices.Contains(prefs.AdvertiseRoutes, "0.0.0.0/0"), func() {
			a.routes("", "")
		})
	})

	groupedCard(iconSettings, translate("Options"), func() {
		settingSwitchRow(translate("Accept DNS"), "", prefs.CorpDNS, func() {
			a.edit("CorpDNS", !prefs.CorpDNS)
		})
		cardDivider()
		settingSwitchRow(translate("Accept routes"), "", prefs.RouteAll, func() {
			a.edit("RouteAll", !prefs.RouteAll)
		})
	})

	groupedCard(iconShield, translate("Advertised Routes"), func() {
		count := 0
		for _, advertiseRoute := range prefs.AdvertiseRoutes {
			if def(advertiseRoute) {
				continue
			}
			if count > 0 {
				cardDivider()
			}
			count++
			r := advertiseRoute
			row(func() {
				ui.Box().Style(dsMonoChipStyle, grow, style.Width(0)).Children(func() {
					ui.Text(r).Style(style.Font(monoFontFamily()), style.FontSize(13), style.MaxLines(1))
				})
				dangerButton(translate("Remove"), iconTrash, func() {
					a.routes("", r)
				})
			})
		}
		if count == 0 {
			ui.Text(translate("No advertised routes.")).Style(muted)
		}
		cardDivider()
		add := func() {
			prefix, err := netip.ParsePrefix(strings.TrimSpace(a.prefix.Peek()))
			if err != nil || prefix.Bits() == 0 || prefix.Masked() != prefix {
				a.message.Set(translate("Invalid IP prefix"))
				return
			}
			a.routes(prefix.String(), "")
			a.prefix.Set("")
		}
		row(func() {
			ui.TextInput(a.prefix).
				Placeholder("192.168.1.0/24").
				OnSubmit(add).
				Style(grow, style.Width(0))
			accentButton(translate("Add IP Prefix"), iconPlus, add)
		})
	})

	groupedCard(iconShield, translate("Network Check"), func() {
		row(func() {
			subtleButton(translate("Network Check"), iconRefresh, a.check).Disabled(a.busy.Get)
		})
		ui.Dynamic(func() {
			rep := a.report.Get()
			if rep == "" {
				return
			}
			cardDivider()
			ui.Box().Style(
				fill,
				style.Background(colorMonoChipBg),
				style.BorderWidth(1),
				style.BorderColor(colorMonoChipBorder),
				style.Radius(8),
				style.Padding(10, 12),
			).Children(func() {
				ui.Text(rep).Style(fill, style.Font(monoFontFamily()), style.FontSize(12))
			})
		})
	})
}

func def(r string) bool {
	return r == "0.0.0.0/0" || r == "::/0"
}

func (a *app) routes(add, remove string) {
	a.run(func(ctx context.Context, c *localapi.Client) error {
		var prefs localapi.Prefs
		if err := c.Get(ctx, "prefs", &prefs); err != nil {
			return err
		}
		routes := prefs.AdvertiseRoutes
		switch {
		case add != "":
			if !slices.Contains(routes, add) {
				routes = append(routes, add)
			}
		case remove != "":
			routes = slices.DeleteFunc(routes, func(r string) bool { return r == remove })
		default:
			was := slices.Contains(routes, "0.0.0.0/0")
			routes = slices.DeleteFunc(routes, def)
			if !was {
				routes = append(routes, "0.0.0.0/0", "::/0")
			}
		}
		return c.Edit(ctx, map[string]any{"AdvertiseRoutes": routes})
	})
}

func (a *app) targets(st *localapi.Snapshot) {
	heroHeader(translate("Send file(s) to…"), "", false, "", func() {
		ghostButton(translate("Cancel"), iconClose, func() {
			a.opening = nil
			a.page.Set("self")
		})
	})
	groupedCard(iconSend, translate("Peers"), func() {
		count := 0
		for _, peer := range st.Peer {
			if st.Targets[peer.ID] && !peer.Mullvad() {
				if count > 0 {
					cardDivider()
				}
				count++
				p := peer
				sub := ""
				if len(p.TailscaleIPs) > 0 {
					sub = p.TailscaleIPs[0]
				}
				dot := "offline"
				if p.Online {
					dot = "online"
				}
				sidebarNavItem(false, nil, p.Name(), sub, "", dot, func() {
					a.send(p.ID, a.opening)
				})
			}
		}
		if count == 0 {
			ui.Text(translate("No matching peers")).Style(muted)
		}
	})
}

func (a *app) files(st *localapi.Snapshot) {
	heroHeader(translate("Files"), "", false, "", nil)
	if st.FileErr != nil {
		inlineBanner("danger", st.FileErr.Error(), nil)
		return
	}
	if len(st.Files) == 0 {
		insetCard(func() {
			ui.Row().Style(fill, style.Align(style.Center), style.Gap(10), style.Padding(12, 0)).Children(func() {
				uiIcon(iconFolder, 18, style.TextColor(style.Palette.TextMuted))
				ui.Text(translate("No incoming files.")).Style(muted)
			})
		})
		return
	}
	box := a.inbox()
	insetCard(func() {
		for i, file := range st.Files {
			if i > 0 {
				cardDivider()
			}
			f := file
			row(func() {
				uiIcon(iconFolder, 18, style.TextColor(style.Palette.Accent))
				ui.Column().Style(grow, style.Width(0), style.Gap(2)).Children(func() {
					ui.Text(f.Name).Style(style.FontSize(14), style.FontWeight(style.Medium), style.MaxLines(1))
					ui.Text(formatBytes(f.Size)).Style(muted)
				})
				subtleButton(translate("Save"), iconDownload, func() {
					path, err := mygo.Dialog.Save(mygo.SaveDialogOptions{
						Parent:      a.window,
						DefaultPath: filepath.Base(f.Name),
					})
					if err != nil {
						a.message.Set(err.Error())
						return
					}
					if path != "" {
						a.task(0, func(ctx context.Context, _ *localapi.Client) error {
							return box.Save(ctx, f, path, false)
						})
					}
				})
				dangerButton(translate("Delete"), iconTrash, func() {
					if a.confirm(translate("Delete file?")+" "+f.Name, translate("Delete")) {
						a.run(func(ctx context.Context, _ *localapi.Client) error {
							return box.Delete(ctx, f.Name)
						})
					}
				})
			})
		}
	})
}
