package main

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// metricItem represents one cell in a metricGrid.
type metricItem struct {
	Label string
	Value string
	Mono  bool
}

var (
	dsSectionLabelStyle = style.Of(
		style.FontSize(11),
		style.FontWeight(style.Semibold),
		style.LetterSpacing(0.8),
		style.TextColor(style.Palette.TextMuted),
	)
	dsCardStyle = style.Of(
		style.Width(style.Fill),
		style.Background(colorCardBg),
		style.BorderWidth(1),
		style.BorderColor(colorCardBorder),
		style.Radius(12),
		style.Padding(14, 16),
		style.Gap(10),
	)
	dsDividerStyle = style.Of(
		style.Width(style.Fill),
		style.Height(1),
		style.Background(colorSubtleDivider),
	)
	dsMonoChipStyle = style.Of(
		style.Background(colorMonoChipBg),
		style.BorderWidth(1),
		style.BorderColor(colorMonoChipBorder),
		style.Radius(7),
		style.Padding(5, 10),
		style.Font(monoFontFamily()),
		style.FontSize(13),
	)
	dsAccentBtnStyle = style.Of(
		style.Direction(style.Horizontal),
		style.Align(style.Center),
		style.Justify(style.Center),
		style.Gap(6),
		style.NoShrink(true),
		style.Padding(8, 14),
		style.Radius(8),
		style.Background(style.Palette.Accent),
		style.TextColor(style.Palette.AccentText),
		style.FontWeight(style.Semibold),
		style.FontSize(13),
		style.Cursor(style.CursorPointer),
		style.Hover(style.Background(style.Palette.AccentHover)),
		style.Pressed(style.Background(style.Palette.AccentPressed)),
	)
	dsSubtleBtnStyle = style.Of(
		style.Direction(style.Horizontal),
		style.Align(style.Center),
		style.Justify(style.Center),
		style.Gap(6),
		style.NoShrink(true),
		style.Padding(7, 12),
		style.Radius(8),
		style.Background(style.Palette.Surface),
		style.BorderWidth(1),
		style.BorderColor(style.Palette.Border),
		style.TextColor(style.Palette.Text),
		style.FontWeight(style.Medium),
		style.FontSize(13),
		style.Cursor(style.CursorPointer),
		style.Hover(style.Background(style.Palette.SurfaceHover)),
		style.Pressed(style.Background(style.Palette.SurfacePressed)),
	)
	dsGhostBtnStyle = style.Of(
		style.Direction(style.Horizontal),
		style.Align(style.Center),
		style.Justify(style.Center),
		style.Gap(6),
		style.NoShrink(true),
		style.Padding(6, 10),
		style.Radius(8),
		style.Background(style.Transparent),
		style.TextColor(style.Palette.TextMuted),
		style.FontWeight(style.Medium),
		style.FontSize(13),
		style.Cursor(style.CursorPointer),
		style.Hover(style.Background(style.Palette.SurfaceHover), style.TextColor(style.Palette.Text)),
		style.Pressed(style.Background(style.Palette.SurfacePressed), style.TextColor(style.Palette.Text)),
	)
	dsDangerBtnStyle = style.Of(
		style.Direction(style.Horizontal),
		style.Align(style.Center),
		style.Justify(style.Center),
		style.Gap(6),
		style.NoShrink(true),
		style.Padding(7, 12),
		style.Radius(8),
		style.Background(colorDangerSubtleBg),
		style.BorderWidth(1),
		style.BorderColor(colorDangerSubtleBorder),
		style.TextColor(style.Palette.Danger),
		style.FontWeight(style.Medium),
		style.FontSize(13),
		style.Cursor(style.CursorPointer),
		style.Hover(style.Background(colorDangerSubtleHoverBg)),
		style.Pressed(style.Background(colorDangerSubtleHoverBg)),
	)
)

// sectionLabel renders a subtle uppercase small-bold label above a grouped card.
func sectionLabel(icon *ui.SVG, text string) {
	if text == "" {
		return
	}
	ui.Row().Style(style.Align(style.Center), style.Gap(6), style.Padding(0, 2)).Children(func() {
		if icon != nil {
			uiIcon(icon, 13, style.TextColor(style.Palette.TextMuted))
		}
		ui.Text(strings.ToUpper(text)).Style(dsSectionLabelStyle)
	})
}

// insetCard renders a pure card surface with a 1px hairline border and 12px radius.
func insetCard(fn func()) {
	ui.Column().Style(dsCardStyle).Children(fn)
}

// groupedCard renders an optional sectionLabel above an insetCard.
func groupedCard(headerIcon *ui.SVG, headerTitle string, fn func()) {
	ui.Column().Style(style.Width(style.Fill), style.Gap(6)).Children(func() {
		if headerTitle != "" {
			sectionLabel(headerIcon, headerTitle)
		}
		insetCard(fn)
	})
}

// cardDivider renders a subtle 1px hairline horizontal divider inside a card.
func cardDivider() {
	ui.Box().Style(dsDividerStyle)
}

// settingSwitchRow renders a native settings row with a real ui.Switch control.
// It bridges snapshot bool state to ui.Switch's signal without firing on initial mount
// or creating feedback loops.
func settingSwitchRow(label, subtitle string, on bool, onToggle func()) {
	settingSwitchRowDisabled(label, subtitle, on, false, onToggle)
}

// settingSwitchRowDisabled renders a settings switch row that can be disabled.
func settingSwitchRowDisabled(label, subtitle string, on, disabled bool, onToggle func()) {
	sig := ui.NewSignal(on)
	initialized := false
	last := on
	ui.Watch(sig.Get, func(next, _ bool) {
		if !initialized {
			initialized = true
			return
		}
		if next != last {
			last = next
			if onToggle != nil {
				onToggle()
			}
		}
	})
	ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(12), style.MinHeight(28)).Children(func() {
		ui.Column().Style(style.Grow(1), style.Width(0), style.Gap(2)).Children(func() {
			ui.Text(label).Style(style.FontSize(14), style.FontWeight(style.Medium))
			if subtitle != "" {
				ui.Text(subtitle).Style(style.TextColor(style.Palette.TextMuted), style.FontSize(12), style.MaxLines(2))
			}
		})
		sw := ui.Switch(sig, "").Label(label).Style(style.Cursor(style.CursorPointer))
		if disabled {
			sw.Disabled(true)
		}
	})
}

// statusPill renders a soft rounded online/offline status badge with a dot indicator.
func statusPill(online bool, text string) {
	if text == "" {
		return
	}
	bg, fg, dot := colorOfflinePillBg, colorOfflinePillFg, colorOfflineDot
	if online {
		bg, fg, dot = colorOnlinePillBg, colorOnlinePillFg, colorOnlineDot
	}
	ui.Row().Style(
		style.Align(style.Center),
		style.Gap(6),
		style.Background(bg),
		style.Radius(999),
		style.Padding(4, 10),
		style.NoShrink(true),
	).Children(func() {
		ui.Box().Style(style.Width(7), style.Height(7), style.Radius(999), style.Background(dot), style.NoShrink(true))
		ui.Text(text).Style(style.TextColor(fg), style.FontSize(12), style.FontWeight(style.Medium), style.NoWrap(true))
	})
}

// exitBadge renders a Solar Amber tinted badge for active exit node status.
func exitBadge(text string) {
	if text == "" {
		return
	}
	ui.Row().Style(
		style.Align(style.Center),
		style.Gap(5),
		style.Background(colorExitBadgeBg),
		style.Radius(999),
		style.Padding(3, 9),
		style.NoShrink(true),
	).Children(func() {
		uiIcon(iconGlobe, 12, style.TextColor(colorExitBadgeFg))
		ui.Text(text).Style(style.TextColor(colorExitBadgeFg), style.FontSize(12), style.FontWeight(style.Semibold), style.NoWrap(true))
	})
}

// heroHeader renders a page hero with bold title, optional subtitle, status pill, and right-aligned actions.
func heroHeader(title, subtitle string, online bool, statusText string, actions func()) {
	ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(12), style.Padding(0, 0, 4, 0)).Children(func() {
		ui.Column().Style(style.Grow(1), style.Width(0), style.Gap(4)).Children(func() {
			ui.Row().Style(style.Align(style.Center), style.Gap(10)).Children(func() {
				ui.Text(title).Style(style.FontSize(24), style.FontWeight(style.Bold), style.MaxLines(1))
				if statusText != "" {
					statusPill(online, statusText)
				}
			})
			if subtitle != "" {
				ui.Text(subtitle).Style(style.TextColor(style.Palette.TextMuted), style.FontSize(13), style.MaxLines(2))
			}
		})
		if actions != nil {
			ui.Row().Style(style.Align(style.Center), style.Gap(8), style.NoShrink(true)).Children(actions)
		}
	})
}

// monoCopyRow renders a monospace value chip paired with a subtle copy button that shows check feedback when copied.
func monoCopyRow(value, buttonLabel string, copied bool, onCopy func()) {
	ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(10)).Children(func() {
		ui.Box().Style(dsMonoChipStyle, style.Grow(1), style.Width(0)).Children(func() {
			ui.Text(value).Style(style.Font(monoFontFamily()), style.FontSize(13), style.MaxLines(1))
		})
		ic := iconCopy
		if copied {
			ic = iconCheck
		}
		btn := subtleButton(buttonLabel, ic, onCopy)
		if copied {
			btn.Style(style.TextColor(style.Palette.Success))
		}
	})
}

// metricGrid renders a 2- or 3-column summary grid of labeled metrics.
func metricGrid(items []metricItem) {
	if len(items) == 0 {
		return
	}
	cols := 2
	if len(items) == 3 {
		cols = 3
	}
	ui.Box().Style(
		style.Width(style.Fill),
		style.Columns(style.Repeat(cols, style.Fr(1))),
		style.Gap(10),
	).Children(func() {
		for _, item := range items {
			ui.Column().Style(
				style.Background(colorMonoChipBg),
				style.BorderWidth(1),
				style.BorderColor(colorSubtleDivider),
				style.Radius(8),
				style.Padding(10, 12),
				style.Gap(4),
			).Children(func() {
				ui.Text(item.Label).Style(style.TextColor(style.Palette.TextMuted), style.FontSize(11), style.FontWeight(style.Medium), style.MaxLines(1))
				valStyle := style.Of(style.FontSize(14), style.FontWeight(style.Semibold), style.MaxLines(1))
				if item.Mono {
					valStyle = style.Of(valStyle, style.Font(monoFontFamily()), style.FontSize(13))
				}
				ui.Text(item.Value).Style(valStyle)
			})
		}
	})
}

// formatBytes formats a byte count into a human-readable B / KB / MB / GB / TB string.
func formatBytes(n int64) string {
	if n < 0 {
		return "-" + formatBytes(-n)
	}
	const unit = 1024
	if n < unit {
		return fmt.Sprintf("%d B", n)
	}
	units := []string{"KB", "MB", "GB", "TB", "PB"}
	val := float64(n) / unit
	idx := 0
	for val >= unit && idx < len(units)-1 {
		val /= unit
		idx++
	}
	if val >= 100 {
		return fmt.Sprintf("%.0f %s", val, units[idx])
	}
	if val >= 10 {
		return fmt.Sprintf("%.1f %s", val, units[idx])
	}
	return fmt.Sprintf("%.2f %s", val, units[idx])
}

// inlineBanner renders a soft tinted banner with a semantic left accent border and optional dismiss button.
// kind accepts "info", "warning", "danger", or "success".
func inlineBanner(kind, message string, onDismiss func()) {
	if message == "" {
		return
	}
	bg, border, fg, ic := colorBannerInfoBg, colorBannerInfoBorder, colorBannerInfoFg, iconInfo
	switch kind {
	case "warning":
		bg, border, fg, ic = colorBannerWarnBg, colorBannerWarnBorder, colorBannerWarnFg, iconAlert
	case "danger", "error":
		bg, border, fg, ic = colorBannerDangerBg, colorBannerDangerBorder, colorBannerDangerFg, iconAlert
	case "success":
		bg, border, fg, ic = colorBannerSuccessBg, colorBannerSuccessBorder, colorBannerSuccessFg, iconCheck
	}
	ui.Row().Style(
		style.Width(style.Fill),
		style.Align(style.Center),
		style.Gap(10),
		style.Background(bg),
		style.BorderWidth(1, 1, 1, 3),
		style.BorderColor(border),
		style.Radius(9),
		style.Padding(10, 12),
	).Children(func() {
		uiIcon(ic, 16, style.TextColor(fg))
		ui.Text(message).Style(style.Grow(1), style.Width(0), style.TextColor(fg), style.FontSize(13), style.MaxLines(4))
		if onDismiss != nil {
			ui.ButtonBase().Label("Dismiss").OnClick(onDismiss).Style(
				style.Padding(4),
				style.Radius(6),
				style.TextColor(fg),
				style.Cursor(style.CursorPointer),
				style.Hover(style.Background(style.Palette.SurfaceHover)),
			).Children(func() {
				uiIcon(iconClose, 14)
			})
		}
	})
}

// sidebarNavItem renders a generous flat full-width clickable navigation row.
// statusDot accepts "online", "offline", "exit", or "" (none).
func sidebarNavItem(active bool, icon *ui.SVG, title, subtitle string, badge string, statusDot string, onClick func()) ui.Element {
	rowStyle := style.Of(
		style.Width(style.Fill),
		style.MinHeight(40),
		style.Padding(8, 10),
		style.Radius(8),
		style.Gap(10),
		style.Align(style.Center),
		style.Justify(style.Start),
		style.Cursor(style.CursorPointer),
	)
	if active {
		rowStyle = style.Of(
			rowStyle,
			style.Background(colorNavActiveBg),
			style.TextColor(colorNavActiveFg),
		)
	} else {
		rowStyle = style.Of(
			rowStyle,
			style.Background(style.Transparent),
			style.TextColor(style.Palette.Text),
			style.Hover(style.Background(colorNavHoverBg)),
			style.Pressed(style.Background(style.Palette.SurfacePressed)),
		)
	}

	el := ui.ButtonBase().Label(title).Style(rowStyle)
	if onClick != nil {
		el.OnClick(onClick)
	}
	el.Children(func() {
		if icon != nil {
			iconColor := style.Palette.TextMuted
			if active {
				iconColor = colorNavActiveFg
			}
			uiIcon(icon, 16, style.TextColor(iconColor))
		}
		if statusDot != "" {
			var dotColor style.Color
			switch statusDot {
			case "online":
				dotColor = colorOnlineDot
			case "exit":
				dotColor = style.Palette.Accent
			default:
				dotColor = colorOfflineDot
			}
			ui.Box().Style(style.Width(8), style.Height(8), style.Radius(999), style.Background(dotColor), style.NoShrink(true))
		}
		ui.Column().Style(style.Grow(1), style.Width(0), style.Gap(1)).Children(func() {
			titleWeight := style.Medium
			if active {
				titleWeight = style.Semibold
			}
			ui.Text(title).Style(style.FontSize(13), style.FontWeight(titleWeight), style.MaxLines(1))
			if subtitle != "" {
				ui.Text(subtitle).Style(style.TextColor(style.Palette.TextMuted), style.FontSize(11), style.MaxLines(1))
			}
		})
		if badge != "" {
			bg, fg := style.Palette.SurfaceHover, style.Palette.TextMuted
			if active {
				bg, fg = colorExitBadgeBg, colorNavActiveFg
			}
			ui.Box().Style(
				style.Background(bg),
				style.Radius(999),
				style.Padding(2, 7),
				style.NoShrink(true),
			).Children(func() {
				ui.Text(badge).Style(style.TextColor(fg), style.FontSize(11), style.FontWeight(style.Semibold), style.NoWrap(true))
			})
		}
	})
	return el
}

func styledButton(st style.Attr, label string, icon *ui.SVG, onClick func()) ui.Element {
	el := ui.ButtonBase().Label(label).Style(st)
	if onClick != nil {
		el.OnClick(onClick)
	}
	el.Children(func() {
		if icon != nil {
			uiIcon(icon, 15)
		}
		if label != "" {
			ui.Text(label).Style(style.NoWrap(true), style.MaxLines(1))
		}
	})
	return el
}

// accentButton renders a Solar Amber filled primary action button.
func accentButton(label string, icon *ui.SVG, onClick func()) ui.Element {
	return styledButton(dsAccentBtnStyle, label, icon, onClick)
}

// subtleButton renders a warm-stone bordered secondary button.
func subtleButton(label string, icon *ui.SVG, onClick func()) ui.Element {
	return styledButton(dsSubtleBtnStyle, label, icon, onClick)
}

// ghostButton renders a transparent low-emphasis button with hover fill.
func ghostButton(label string, icon *ui.SVG, onClick func()) ui.Element {
	return styledButton(dsGhostBtnStyle, label, icon, onClick)
}

// dangerButton renders a soft coral-tinted destructive action button.
func dangerButton(label string, icon *ui.SVG, onClick func()) ui.Element {
	return styledButton(dsDangerBtnStyle, label, icon, onClick)
}
