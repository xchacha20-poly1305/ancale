package main

import (
	"runtime"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const (
	themeModeSystem = "system"
	themeModeLight  = "light"
	themeModeDark   = "dark"
)

// Semantic Light/Dark adaptive colors for the Solar Amber + Warm Stone design system.
// Declared once as package variables so style.LightDark registers a fixed set of pairs.
var (
	colorSidebarBg     = style.LightDark(style.Hex("#EFECE5"), style.Hex("#191714"))
	colorSidebarBorder = style.LightDark(style.Hex("#E5E0D7"), style.Hex("#2A2620"))
	colorCardBg        = style.LightDark(style.Hex("#FFFFFF"), style.Hex("#201E1A"))
	colorCardBorder    = style.LightDark(style.Hex("#E5E0D7"), style.Hex("#2F2B25"))
	colorSubtleDivider = style.LightDark(style.Hex("#ECE8DF"), style.Hex("#2B2722"))

	colorOnlinePillBg  = style.LightDark(style.RGBA(5, 150, 105, 0.12), style.RGBA(52, 211, 153, 0.14))
	colorOnlinePillFg  = style.LightDark(style.Hex("#047857"), style.Hex("#34D399"))
	colorOnlineDot     = style.LightDark(style.Hex("#059669"), style.Hex("#34D399"))
	colorOfflinePillBg = style.LightDark(style.Hex("#EAE6DD"), style.Hex("#2A2722"))
	colorOfflinePillFg = style.LightDark(style.Hex("#57534E"), style.Hex("#A8A29E"))
	colorOfflineDot    = style.LightDark(style.Hex("#A8A29E"), style.Hex("#78716C"))

	colorExitBadgeBg = style.LightDark(style.RGBA(217, 119, 6, 0.13), style.RGBA(245, 166, 35, 0.16))
	colorExitBadgeFg = style.LightDark(style.Hex("#B45309"), style.Hex("#FBBF24"))

	colorBannerInfoBg        = style.LightDark(style.Hex("#F5F0E6"), style.Hex("#25211B"))
	colorBannerInfoBorder    = style.LightDark(style.Hex("#D97706"), style.Hex("#F5A623"))
	colorBannerInfoFg        = style.LightDark(style.Hex("#78350F"), style.Hex("#FDE68A"))
	colorBannerWarnBg        = style.LightDark(style.Hex("#FEF3C7"), style.Hex("#2C2314"))
	colorBannerWarnBorder    = style.LightDark(style.Hex("#D97706"), style.Hex("#FBBF24"))
	colorBannerWarnFg        = style.LightDark(style.Hex("#92400E"), style.Hex("#FCD34D"))
	colorBannerDangerBg      = style.LightDark(style.Hex("#FEE2E2"), style.Hex("#2E1B1B"))
	colorBannerDangerBorder  = style.LightDark(style.Hex("#DC2626"), style.Hex("#F87171"))
	colorBannerDangerFg      = style.LightDark(style.Hex("#991B1B"), style.Hex("#FCA5A5"))
	colorBannerSuccessBg     = style.LightDark(style.Hex("#D1FAE5"), style.Hex("#142921"))
	colorBannerSuccessBorder = style.LightDark(style.Hex("#059669"), style.Hex("#34D399"))
	colorBannerSuccessFg     = style.LightDark(style.Hex("#065F46"), style.Hex("#6EE7B7"))

	colorMonoChipBg     = style.LightDark(style.Hex("#F4F1EA"), style.Hex("#27241F"))
	colorMonoChipBorder = style.LightDark(style.Hex("#E5E0D7"), style.Hex("#353029"))

	colorNavActiveBg = style.LightDark(style.RGBA(217, 119, 6, 0.14), style.RGBA(245, 166, 35, 0.16))
	colorNavActiveFg = style.LightDark(style.Hex("#92400E"), style.Hex("#FBBF24"))
	colorNavHoverBg  = style.LightDark(style.Hex("#E7E2D8"), style.Hex("#24211D"))

	colorDangerSubtleBg      = style.LightDark(style.RGBA(220, 38, 38, 0.10), style.RGBA(248, 113, 113, 0.14))
	colorDangerSubtleHoverBg = style.LightDark(style.RGBA(220, 38, 38, 0.18), style.RGBA(248, 113, 113, 0.22))
	colorDangerSubtleBorder  = style.LightDark(style.RGBA(220, 38, 38, 0.28), style.RGBA(248, 113, 113, 0.32))
)

var (
	solarLightTheme = buildSolarAmberLightTheme()
	solarDarkTheme  = buildSolarAmberDarkTheme()
)

func buildSolarAmberLightTheme() *ui.Theme {
	t := ui.LightTheme()
	t.Dark = false
	t.Background = style.Hex("#F7F5F0")
	t.Surface = style.Hex("#FFFFFF")
	t.SurfaceHover = style.Hex("#F4F1EA")
	t.SurfacePressed = style.Hex("#EAE5DC")
	t.Border = style.Hex("#E5E0D7")
	t.BorderStrong = style.Hex("#CFC8BC")
	t.Text = style.Hex("#1C1917")
	t.TextMuted = style.Hex("#78716C")
	t.Accent = style.Hex("#D97706")
	t.AccentHover = style.Hex("#B45309")
	t.AccentPressed = style.Hex("#92400E")
	t.AccentText = style.Hex("#FFFFFF")
	t.InactiveAccent = style.Hex("#A8A29E")
	t.Success = style.Hex("#059669")
	t.Warning = style.Hex("#D97706")
	t.Danger = style.Hex("#DC2626")
	t.Selection = style.RGBA(217, 119, 6, 0.22)
	t.Focus = style.RGBA(217, 119, 6, 0.50)
	t.FocusRingWidth = 2
	t.FocusRingOffset = 1
	t.Scrollbar = style.RGBA(28, 25, 23, 0.24)
	t.Inverse = style.Hex("#1C1917")
	t.InverseText = style.Hex("#F7F5F0")
	t.MenuHighlight = style.Hex("#F4F1EA")
	t.MenuHighlightText = style.Hex("#1C1917")
	t.Radius = 8
	t.Spacing = 4
	return t
}

func buildSolarAmberDarkTheme() *ui.Theme {
	t := ui.DarkTheme()
	t.Dark = true
	t.Background = style.Hex("#141311")
	t.Surface = style.Hex("#201E1A")
	t.SurfaceHover = style.Hex("#292621")
	t.SurfacePressed = style.Hex("#322E28")
	t.Border = style.Hex("#2F2B25")
	t.BorderStrong = style.Hex("#443F37")
	t.Text = style.Hex("#F5F3EF")
	t.TextMuted = style.Hex("#A8A29E")
	t.Accent = style.Hex("#F5A623")
	t.AccentHover = style.Hex("#FBBF24")
	t.AccentPressed = style.Hex("#D97706")
	t.AccentText = style.Hex("#141311")
	t.InactiveAccent = style.Hex("#78716C")
	t.Success = style.Hex("#34D399")
	t.Warning = style.Hex("#FBBF24")
	t.Danger = style.Hex("#F87171")
	t.Selection = style.RGBA(245, 166, 35, 0.28)
	t.Focus = style.RGBA(245, 166, 35, 0.55)
	t.FocusRingWidth = 2
	t.FocusRingOffset = 1
	t.Scrollbar = style.RGBA(245, 243, 239, 0.26)
	t.Inverse = style.Hex("#F5F3EF")
	t.InverseText = style.Hex("#141311")
	t.MenuHighlight = style.Hex("#292621")
	t.MenuHighlightText = style.Hex("#F5F3EF")
	t.Radius = 8
	t.Spacing = 4
	return t
}

// solarAmberLightTheme returns the Solar Amber + Warm Stone light theme.
func solarAmberLightTheme() *ui.Theme {
	return solarLightTheme
}

// solarAmberDarkTheme returns the Solar Amber + Warm Stone dark theme.
func solarAmberDarkTheme() *ui.Theme {
	return solarDarkTheme
}

// normalizeThemeMode canonicalizes a persisted theme mode to system, light, or dark.
func normalizeThemeMode(mode string) string {
	switch mode {
	case themeModeLight, themeModeDark:
		return mode
	default:
		return themeModeSystem
	}
}

// resolveTheme returns the active Solar Amber *ui.Theme for mode and systemDark.
func resolveTheme(mode string, systemDark bool) *ui.Theme {
	switch normalizeThemeMode(mode) {
	case themeModeLight:
		return solarLightTheme
	case themeModeDark:
		return solarDarkTheme
	default:
		if systemDark {
			return solarDarkTheme
		}
		return solarLightTheme
	}
}

// activeTheme returns the active Solar Amber *ui.Theme using mygo.Theme.IsDark()
// when mode is "system".
func activeTheme(mode string) *ui.Theme {
	return resolveTheme(mode, mygo.Theme.IsDark())
}

// applyWindowTheme installs the Solar Amber theme onto a ui.Context.
// In "system" mode it uses SetThemes so the window follows OS light/dark changes automatically.
func applyWindowTheme(ctx *ui.Context, mode string) {
	if ctx == nil {
		return
	}
	switch normalizeThemeMode(mode) {
	case themeModeLight:
		ctx.SetTheme(solarLightTheme)
	case themeModeDark:
		ctx.SetTheme(solarDarkTheme)
	default:
		ctx.SetThemes(solarLightTheme, solarDarkTheme)
	}
}

// applyMygoThemeSource updates mygo.Theme.SetSource so native chrome and dialogs match mode.
func applyMygoThemeSource(mode string) {
	switch normalizeThemeMode(mode) {
	case themeModeLight:
		mygo.Theme.SetSource(mygo.ThemeLight)
	case themeModeDark:
		mygo.Theme.SetSource(mygo.ThemeDark)
	default:
		mygo.Theme.SetSource(mygo.ThemeSystem)
	}
}

// monoFontFamily returns the platform-appropriate monospace font family name.
func monoFontFamily() string {
	if runtime.GOOS == "darwin" {
		return "SF Mono"
	}
	return "monospace"
}
