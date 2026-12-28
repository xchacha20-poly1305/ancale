package main

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func mustIcon(body string) *ui.SVG {
	return ui.MustParseSVG([]byte(
		`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round">` +
			body +
			`</svg>`,
	))
}

// Embedded 1.75px linear SVG icons (24x24 viewBox, currentColor stroke).
var (
	// App brand mark: sun-mesh emblem (solar core + mesh nodes).
	iconLogo = mustIcon(
		`<circle cx="12" cy="12" r="4"/>` +
			`<path d="M12 2v3M12 19v3M4.93 4.93l2.12 2.12M16.95 16.95l2.12 2.12M2 12h3M19 12h3M4.93 19.07l2.12-2.12M16.95 7.05l2.12-2.12"/>`,
	)

	// Navigation & devices.
	iconLaptop = mustIcon(
		`<rect x="3" y="4" width="18" height="12" rx="2"/>` +
			`<path d="M2 20h20"/>`,
	)
	iconFolder = mustIcon(
		`<path d="M3 6a2 2 0 0 1 2-2h4.5l2 2.5H19a2 2 0 0 1 2 2V18a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2z"/>`,
	)
	iconServer = mustIcon(
		`<rect x="3" y="4" width="18" height="6" rx="2"/>` +
			`<rect x="3" y="14" width="18" height="6" rx="2"/>` +
			`<path d="M7 7h.01M7 17h.01"/>`,
	)
	iconGlobe = mustIcon(
		`<circle cx="12" cy="12" r="9"/>` +
			`<path d="M3 12h18M12 3a14 14 0 0 1 0 18M12 3a14 14 0 0 0 0 18"/>`,
	)
	iconSettings = mustIcon(
		`<circle cx="12" cy="12" r="3"/>` +
			`<path d="M19.4 15a1.65 1.65 0 0 0 .33 1.82l.06.06a2 2 0 1 1-2.83 2.83l-.06-.06a1.65 1.65 0 0 0-1.82-.33 1.65 1.65 0 0 0-1 1.51V21a2 2 0 1 1-4 0v-.09A1.65 1.65 0 0 0 9 19.4a1.65 1.65 0 0 0-1.82.33l-.06.06a2 2 0 1 1-2.83-2.83l.06-.06a1.65 1.65 0 0 0 .33-1.82 1.65 1.65 0 0 0-1.51-1H3a2 2 0 1 1 0-4h.09A1.65 1.65 0 0 0 4.6 9a1.65 1.65 0 0 0-.33-1.82l-.06-.06a2 2 0 1 1 2.83-2.83l.06.06a1.65 1.65 0 0 0 1.82.33H9a1.65 1.65 0 0 0 1-1.51V3a2 2 0 1 1 4 0v.09a1.65 1.65 0 0 0 1 1.51 1.65 1.65 0 0 0 1.82-.33l.06-.06a2 2 0 1 1 2.83 2.83l-.06.06a1.65 1.65 0 0 0-.33 1.82V9c.26.6.85 1 1.51 1H21a2 2 0 1 1 0 4h-.09a1.65 1.65 0 0 0-1.51 1z"/>`,
	)

	// Actions & tools.
	iconSearch = mustIcon(
		`<circle cx="11" cy="11" r="7"/>` +
			`<path d="m20 20-3.5-3.5"/>`,
	)
	iconCopy = mustIcon(
		`<rect x="9" y="9" width="11" height="11" rx="2"/>` +
			`<path d="M5 15H4a2 2 0 0 1-2-2V4a2 2 0 0 1 2-2h9a2 2 0 0 1 2 2v1"/>`,
	)
	iconCheck = mustIcon(
		`<path d="M20 6 9 17l-5-5"/>`,
	)
	iconTerminal = mustIcon(
		`<rect x="3" y="4" width="18" height="16" rx="2"/>` +
			`<path d="m7 9 3 3-3 3M13 15h4"/>`,
	)
	iconHardDrive = mustIcon(
		`<path d="M22 12H2"/>` +
			`<path d="M5.45 5.11 2 12v6a2 2 0 0 0 2 2h16a2 2 0 0 0 2-2v-6l-3.45-6.89A2 2 0 0 0 16.76 4H7.24a2 2 0 0 0-1.79 1.11z"/>` +
			`<path d="M6 16h.01M10 16h.01"/>`,
	)
	iconSend = mustIcon(
		`<path d="M22 2 11 13"/>` +
			`<path d="M22 2 15 22l-4-9-9-4z"/>`,
	)
	iconUser = mustIcon(
		`<circle cx="12" cy="8" r="4"/>` +
			`<path d="M4 20a8 8 0 0 1 16 0"/>`,
	)
	iconChevronDown = mustIcon(
		`<path d="m6 9 6 6 6-6"/>`,
	)
	iconChevronRight = mustIcon(
		`<path d="m9 6 6 6-6 6"/>`,
	)
	iconPower = mustIcon(
		`<path d="M12 2v10"/>` +
			`<path d="M18.4 6.6a9 9 0 1 1-12.77.04"/>`,
	)
	iconRefresh = mustIcon(
		`<path d="M3 12a9 9 0 0 1 15.36-6.36L21 8"/>` +
			`<path d="M21 3v5h-5"/>` +
			`<path d="M21 12a9 9 0 0 1-15.36 6.36L3 16"/>` +
			`<path d="M8 16H3v5"/>`,
	)
	iconClose = mustIcon(
		`<path d="M18 6 6 18M6 6l12 12"/>`,
	)
	iconPlus = mustIcon(
		`<path d="M12 5v14M5 12h14"/>`,
	)
	iconInfo = mustIcon(
		`<circle cx="12" cy="12" r="9"/>` +
			`<path d="M12 16v-4M12 8h.01"/>`,
	)
	iconAlert = mustIcon(
		`<path d="m10.29 3.86-8.47 14.14A2 2 0 0 0 3.53 21h16.94a2 2 0 0 0 1.71-3L13.71 3.86a2 2 0 0 0-3.42 0z"/>` +
			`<path d="M12 9v4M12 17h.01"/>`,
	)
	iconExternalLink = mustIcon(
		`<path d="M15 3h6v6"/>` +
			`<path d="M10 14 21 3"/>` +
			`<path d="M18 13v6a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V8a2 2 0 0 1 2-2h6"/>`,
	)
	iconTrash = mustIcon(
		`<path d="M3 6h18"/>` +
			`<path d="M8 6V4a2 2 0 0 1 2-2h4a2 2 0 0 1 2 2v2"/>` +
			`<path d="M19 6l-1 14a2 2 0 0 1-2 2H8a2 2 0 0 1-2-2L5 6"/>` +
			`<path d="M10 11v6M14 11v6"/>`,
	)
	iconDownload = mustIcon(
		`<path d="M12 3v12"/>` +
			`<path d="m7 10 5 5 5-5"/>` +
			`<path d="M4 20h16"/>`,
	)
	iconShield = mustIcon(
		`<path d="M12 2 4 5v6c0 5.55 3.84 10.74 8 12 4.16-1.26 8-6.45 8-12V5z"/>`,
	)

	// Theme selector icons.
	iconSun = mustIcon(
		`<circle cx="12" cy="12" r="4"/>` +
			`<path d="M12 2v2M12 20v2M4.93 4.93l1.41 1.41M17.66 17.66l1.41 1.41M2 12h2M20 12h2M6.34 17.66l-1.41 1.41M19.07 4.93l-1.41 1.41"/>`,
	)
	iconMoon = mustIcon(
		`<path d="M21 12.79A9 9 0 1 1 11.21 3 7 7 0 0 0 21 12.79z"/>`,
	)
	iconMonitor = mustIcon(
		`<rect x="2" y="3" width="20" height="14" rx="2"/>` +
			`<path d="M8 21h8M12 17v4"/>`,
	)
)

// uiIcon renders an embedded SVG icon sized to size x size DIPs.
func uiIcon(svg *ui.SVG, size float32, attrs ...style.Attr) ui.Element {
	el := ui.Icon(svg).Style(style.Width(size), style.Height(size), style.NoShrink(true))
	if len(attrs) > 0 {
		el.Style(attrs...)
	}
	return el
}
