package main

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/xchacha20-poly1305/ancale/internal/localapi"
	"github.com/xchacha20-poly1305/ancale/internal/sftpmount"
)

func (a *app) changed() {
	a.revision.Set(a.revision.Peek() + 1)
	a.persist()
	a.menu()
	a.failed = make(map[string]time.Time)
	a.wake()
}

func (a *app) folder() bool {
	paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
		Parent:    a.window,
		Directory: true,
	})
	if err != nil {
		a.message.Set(err.Error())
	}
	if len(paths) == 0 {
		return false
	}
	a.config.Folder = paths[0]
	return true
}

func (a *app) themeOptionButton(mode, label string, icon *ui.SVG, active bool) {
	attr := style.Of(
		style.Direction(style.Horizontal),
		style.Align(style.Center),
		style.Justify(style.Center),
		style.Gap(6),
		style.Padding(6, 11),
		style.Radius(7),
		style.FontSize(13),
		style.Cursor(style.CursorPointer),
	)
	if active {
		attr = style.Of(
			attr,
			style.Background(colorNavActiveBg),
			style.TextColor(colorNavActiveFg),
			style.FontWeight(style.Semibold),
		)
	} else {
		attr = style.Of(
			attr,
			style.Background(style.Transparent),
			style.TextColor(style.Palette.TextMuted),
			style.FontWeight(style.Medium),
			style.Hover(style.Background(style.Palette.SurfaceHover), style.TextColor(style.Palette.Text)),
		)
	}
	ui.ButtonBase().Label(label).Style(attr).OnClick(func() {
		a.setThemeMode(mode)
	}).Children(func() {
		uiIcon(icon, 14)
		ui.Text(label).Style(style.NoWrap(true))
	})
}

func (a *app) preferences(st *localapi.Snapshot) {
	heroHeader(translate("Preferences"), "", false, "", nil)

	groupedCard(iconSun, translate("Appearance"), func() {
		row(func() {
			ui.Text(translate("Theme")).Style(grow, style.FontSize(14), style.FontWeight(style.Medium))
			ui.Dynamic(func() {
				cur := a.themeMode.Get()
				ui.Row().Style(
					style.Align(style.Center),
					style.Gap(2),
					style.Background(colorMonoChipBg),
					style.BorderWidth(1),
					style.BorderColor(colorMonoChipBorder),
					style.Radius(9),
					style.Padding(3),
				).Children(func() {
					a.themeOptionButton(themeModeSystem, translate("System"), iconMonitor, cur == themeModeSystem)
					a.themeOptionButton(themeModeLight, translate("Light"), iconSun, cur == themeModeLight)
					a.themeOptionButton(themeModeDark, translate("Dark"), iconMoon, cur == themeModeDark)
				})
			})
		})
	})

	groupedCard(iconSettings, translate("General"), func() {
		settingSwitchRow(translate("Use Tray Icon"), "", a.config.Tray, func() {
			a.config.Tray = !a.config.Tray
			a.changed()
		})
		cardDivider()
		settingSwitchRow(translate("Show Offline Peers"), "", a.config.Offline, func() {
			a.config.Offline = !a.config.Offline
			a.changed()
		})
		cardDivider()
		settingSwitchRow(translate("Use recommended exit node"), "", a.config.Recommended, func() {
			a.config.Recommended = !a.config.Recommended
			a.changed()
		})
	})

	groupedCard(iconFolder, translate("Taildrop"), func() {
		settingSwitchRow(translate("Auto-save Received Files"), "", a.config.AutoSave, func() {
			if !a.config.AutoSave && a.config.Folder == "" && !a.folder() {
				return
			}
			a.config.AutoSave = !a.config.AutoSave
			a.changed()
		})
		cardDivider()
		row(func() {
			folderText := a.config.Folder
			if folderText == "" {
				folderText = translate("Default")
			}
			ui.Text(folderText).Style(grow, style.Width(0), muted, style.MaxLines(1))
			subtleButton(translate("Choose folder"), iconFolder, func() {
				if a.folder() {
					a.changed()
				}
			})
		})
	})

	if st != nil {
		groupedCard(iconGlobe, translate("Change Control Server"), func() {
			ui.TextInput(a.server).Placeholder(st.Prefs.ControlURL).Style(fill)
			set := func(server string) {
				a.run(func(ctx context.Context, c *localapi.Client) error {
					return c.Control(ctx, server)
				})
			}
			row(func() {
				subtleButton(translate("Use Default"), nil, func() {
					a.server.Set("")
					set("https://controlplane.tailscale.com")
				})
				accentButton(translate("Set URL"), nil, func() {
					set(a.server.Peek())
				})
			})
		})
	}

	groupedCard(iconTerminal, translate("Terminal & SFTP"), func() {
		applyFont := func() {
			family := strings.TrimSpace(a.termFontInput.Peek())
			sizeStr := strings.TrimSpace(a.termSizeInput.Peek())
			var size float32
			if sizeStr != "" {
				sz, err := strconv.ParseFloat(sizeStr, 32)
				if err != nil || sz < 6 || sz > 72 {
					a.message.Set(translate("Invalid font size"))
					return
				}
				size = float32(sz)
			}
			a.config.TerminalFontFamily = family
			a.config.TerminalFontSize = size
			a.message.Set("")
			a.applyTerminalPreferences()
			a.changed()
		}
		row(func() {
			ui.Text(translate("Terminal Font")).Style(style.FontSize(14), style.FontWeight(style.Medium))
			ui.TextInput(a.termFontInput).
				Placeholder("Monospace").
				OnSubmit(applyFont).
				Style(grow, style.Width(0))
			ui.TextInput(a.termSizeInput).
				Placeholder("13").
				OnSubmit(applyFont).
				Style(style.Width(64))
			subtleButton(translate("Apply"), nil, applyFont)
		})
		cardDivider()
		schemeIDs := make([]string, len(terminalSchemes))
		for i, scheme := range terminalSchemes {
			schemeIDs[i] = scheme.id
		}
		schemeLabel := func(id string) string {
			for _, scheme := range terminalSchemes {
				if scheme.id == id {
					return translate(scheme.label)
				}
			}
			return id
		}
		ui.Watch(a.termScheme.Get, func(next, _ string) {
			if next != a.terminalSchemeID() {
				a.config.TerminalTheme = next
				a.applyTerminalPreferences()
				a.persist()
			}
		})
		row(func() {
			ui.Text(translate("Color Scheme")).Style(grow, style.FontSize(14), style.FontWeight(style.Medium))
			ui.SelectNamed(a.termScheme, schemeIDs, schemeLabel).Label(translate("Color Scheme"))
		})
		cardDivider()
		row(func() {
			dirText := a.config.SFTPMountDir
			if dirText == "" {
				dirText = fmt.Sprintf("%s (%s)", translate("Default"), sftpmount.DefaultBaseDir())
			}
			ui.Column().Style(grow, style.Width(0), style.Gap(2)).Children(func() {
				ui.Text(translate("SFTP Mount Directory")).Style(style.FontSize(14), style.FontWeight(style.Medium))
				ui.Text(dirText).Style(muted, style.MaxLines(2))
			})
			if a.config.SFTPMountDir != "" {
				subtleButton(translate("Reset"), nil, func() {
					a.config.SFTPMountDir = ""
					a.changed()
				})
			}
			subtleButton(translate("Choose folder"), iconFolder, func() {
				paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
					Parent:    a.window,
					Directory: true,
				})
				if err != nil {
					a.message.Set(err.Error())
					return
				}
				if len(paths) > 0 {
					a.config.SFTPMountDir = paths[0]
					a.changed()
				}
			})
		})
	})

	row(func() {
		subtleButton(translate("Admin Dashboard"), iconExternalLink, func() {
			a.openURL("https://tailscale.com/admin")
		})
		subtleButton(translate("About"), iconInfo, func() {
			_, _ = mygo.Dialog.Message(mygo.MessageOptions{
				Parent:  a.window,
				Title:   "Ancale",
				Message: "Ancale",
				Detail:  "github.com/xchacha20-poly1305/ancale",
			})
		})
		ui.Spacer()
		dangerButton(translate("Quit"), iconPower, mygo.App.Quit)
	})
}
