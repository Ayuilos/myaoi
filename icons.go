package main

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func svgIcon(body string) *ui.SVG {
	return ui.MustParseSVG([]byte(
		`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round">` +
			body + `</svg>`))
}

// Settings sidebar icons (aligned with tabLabels order).
var (
	iconSliders = svgIcon(
		`<line x1="4" y1="7" x2="20" y2="7"/><circle cx="9" cy="7" r="2" fill="currentColor" stroke="none"/>` +
			`<line x1="4" y1="12" x2="20" y2="12"/><circle cx="15" cy="12" r="2" fill="currentColor" stroke="none"/>` +
			`<line x1="4" y1="17" x2="20" y2="17"/><circle cx="10" cy="17" r="2" fill="currentColor" stroke="none"/>`,
	)
	iconLayoutGrid = svgIcon(
		`<rect x="3" y="4" width="18" height="16" rx="2.5"/>` +
			`<line x1="3" y1="9.5" x2="21" y2="9.5"/>` +
			`<line x1="9" y1="4" x2="9" y2="9.5"/>` +
			`<line x1="15" y1="4" x2="15" y2="9.5"/>`,
	)
	iconServer = svgIcon(
		`<rect x="3" y="4" width="18" height="6.5" rx="2"/>` +
			`<rect x="3" y="13.5" width="18" height="6.5" rx="2"/>` +
			`<circle cx="7" cy="7.25" r="1" fill="currentColor" stroke="none"/>` +
			`<circle cx="7" cy="16.75" r="1" fill="currentColor" stroke="none"/>` +
			`<line x1="11" y1="7.25" x2="17" y2="7.25"/>` +
			`<line x1="11" y1="16.75" x2="17" y2="16.75"/>`,
	)
	iconWorkflow = svgIcon(
		`<rect x="3" y="3.5" width="7" height="6" rx="1.5"/>` +
			`<rect x="14" y="3.5" width="7" height="6" rx="1.5"/>` +
			`<rect x="14" y="14.5" width="7" height="6" rx="1.5"/>` +
			`<path d="M10 6.5h4"/>` +
			`<path d="M6.5 9.5v4a4 4 0 0 0 4 4H14"/>`,
	)
	iconPalette = svgIcon(
		`<path d="M12 3a9 9 0 1 0 0 18h1.5a2.5 2.5 0 0 0 0-5H12a2 2 0 0 1-2-2 2 2 0 0 1 2-2h4a5 5 0 0 0 5-5 4 4 0 0 0-9-4Z"/>` +
			`<circle cx="7.5" cy="10.5" r="1" fill="currentColor" stroke="none"/>` +
			`<circle cx="10.5" cy="7.5" r="1" fill="currentColor" stroke="none"/>` +
			`<circle cx="15" cy="7.5" r="1" fill="currentColor" stroke="none"/>`,
	)
	iconKeyboard = svgIcon(
		`<rect x="2.5" y="5.5" width="19" height="13" rx="2.5"/>` +
			`<line x1="6.5" y1="9.5" x2="8.5" y2="9.5"/>` +
			`<line x1="11" y1="9.5" x2="13" y2="9.5"/>` +
			`<line x1="15.5" y1="9.5" x2="17.5" y2="9.5"/>` +
			`<line x1="7.5" y1="14.5" x2="16.5" y2="14.5"/>`,
	)
	iconShield = svgIcon(
		`<path d="M12 3l7 3v5.5c0 4.5-3 7.8-7 9.5-4-1.7-7-5-7-9.5V6l7-3Z"/>` +
			`<path d="M9.5 12.2l1.8 1.8 3.5-3.8"/>`,
	)
	iconInfo = svgIcon(
		`<circle cx="12" cy="12" r="9"/>` +
			`<line x1="12" y1="11" x2="12" y2="16"/>` +
			`<circle cx="12" cy="8" r="1" fill="currentColor" stroke="none"/>`,
	)

	// Action & control icons.
	iconSettings = svgIcon(
		`<circle cx="12" cy="12" r="3"/>` +
			`<path d="M19.4 15a1.65 1.65 0 0 0 .33 1.82l.06.06a2 2 0 1 1-2.83 2.83l-.06-.06a1.65 1.65 0 0 0-1.82-.33 1.65 1.65 0 0 0-1 1.51V21a2 2 0 1 1-4 0v-.09a1.65 1.65 0 0 0-1-1.51 1.65 1.65 0 0 0-1.82.33l-.06.06a2 2 0 1 1-2.83-2.83l.06-.06a1.65 1.65 0 0 0 .33-1.82 1.65 1.65 0 0 0-1.51-1H3a2 2 0 1 1 0-4h.09a1.65 1.65 0 0 0 1.51-1 1.65 1.65 0 0 0-.33-1.82l-.06-.06a2 2 0 1 1 2.83-2.83l.06.06a1.65 1.65 0 0 0 1.82.33h.08a1.65 1.65 0 0 0 1-1.51V3a2 2 0 1 1 4 0v.09a1.65 1.65 0 0 0 1 1.51 1.65 1.65 0 0 0 1.82-.33l.06-.06a2 2 0 1 1 2.83 2.83l-.06.06a1.65 1.65 0 0 0-.33 1.82v.08a1.65 1.65 0 0 0 1.51 1H21a2 2 0 1 1 0 4h-.09a1.65 1.65 0 0 0-1.51 1Z"/>`,
	)
	iconChevronDown = svgIcon(`<polyline points="6 9 12 15 18 9"/>`)
	iconCopy = svgIcon(
		`<rect x="9" y="9" width="11" height="11" rx="2"/>` +
			`<path d="M5 15H4a2 2 0 0 1-2-2V4a2 2 0 0 1 2-2h9a2 2 0 0 1 2 2v1"/>`,
	)
	iconCheck = svgIcon(
		`<polyline points="4.5 12.5 9.5 17.5 19.5 6.5"/>`,
	)
	iconReplace = svgIcon(
		`<polyline points="9 10 4 15 9 20"/>` +
			`<path d="M20 4v7a4 4 0 0 1-4 4H4"/>`,
	)
	iconRefresh = svgIcon(
		`<path d="M20 11a8 8 0 1 0-2.1 5.4"/>` +
			`<polyline points="20 4 20 11 13 11"/>`,
	)
	iconRotateCcw = svgIcon(
		`<path d="M4 11a8 8 0 1 1 2.1 5.4"/>` +
			`<polyline points="4 4 4 11 11 11"/>`,
	)
	iconCrop = svgIcon(
		`<path d="M6 2v14a2 2 0 0 0 2 2h14"/>` +
			`<path d="M18 22V8a2 2 0 0 0-2-2H2"/>`,
	)
	iconSparkles = svgIcon(
		`<path d="M12 3l1.6 4.8L18.4 9.5l-4.8 1.7L12 16l-1.6-4.8-4.8-1.7 4.8-1.7L12 3Z"/>` +
			`<path d="M19 15l.7 2.1 2.1.7-2.1.7-.7 2.1-.7-2.1-2.1-.7 2.1-.7.7-2.1Z"/>`,
	)
	iconPlus = svgIcon(
		`<line x1="12" y1="5" x2="12" y2="19"/>` +
			`<line x1="5" y1="12" x2="19" y2="12"/>`,
	)
	iconArrowLeft = svgIcon(
		`<line x1="19" y1="12" x2="5" y2="12"/>` +
			`<polyline points="11 6 5 12 11 18"/>`,
	)
	iconArrowRight = svgIcon(
		`<line x1="5" y1="12" x2="19" y2="12"/>` +
			`<polyline points="13 6 19 12 13 18"/>`,
	)
	iconArrowUp = svgIcon(
		`<line x1="12" y1="19" x2="12" y2="5"/>` +
			`<polyline points="6 11 12 5 18 11"/>`,
	)
	iconArrowDown = svgIcon(
		`<line x1="12" y1="5" x2="12" y2="19"/>` +
			`<polyline points="6 13 12 19 18 13"/>`,
	)
	iconTrash = svgIcon(
		`<polyline points="4 6 20 6"/>` +
			`<path d="M18 6l-1 13a2 2 0 0 1-2 2H9a2 2 0 0 1-2-2L6 6"/>` +
			`<path d="M9 6V4a1 1 0 0 1 1-1h4a1 1 0 0 1 1 1v2"/>`,
	)
	iconPin = svgIcon(
		`<path d="M12 17v5"/>` +
			`<path d="M7 4h10l-1.5 5.5 2.5 2.5v2H6v-2l2.5-2.5L7 4Z"/>`,
	)
	iconZap = svgIcon(
		`<polygon points="13 2 3 14 12 14 11 22 21 10 12 10 13 2"/>`,
	)
	iconClose = svgIcon(
		`<line x1="18" y1="6" x2="6" y2="18"/>` +
			`<line x1="6" y1="6" x2="18" y2="18"/>`,
	)
	iconGrip = svgIcon(
		`<circle cx="9" cy="6" r="1.4" fill="currentColor" stroke="none"/>` +
			`<circle cx="15" cy="6" r="1.4" fill="currentColor" stroke="none"/>` +
			`<circle cx="9" cy="12" r="1.4" fill="currentColor" stroke="none"/>` +
			`<circle cx="15" cy="12" r="1.4" fill="currentColor" stroke="none"/>` +
			`<circle cx="9" cy="18" r="1.4" fill="currentColor" stroke="none"/>` +
			`<circle cx="15" cy="18" r="1.4" fill="currentColor" stroke="none"/>`,
	)
	iconColumns = svgIcon(
		`<rect x="3" y="4" width="18" height="16" rx="2"/>` +
			`<line x1="12" y1="4" x2="12" y2="20"/>`,
	)
	iconTabs = svgIcon(
		`<rect x="3" y="4" width="18" height="16" rx="2"/>` +
			`<line x1="3" y1="9" x2="21" y2="9"/>` +
			`<line x1="10" y1="4" x2="10" y2="9"/>`,
	)
	iconAppWindow = svgIcon(
		`<rect x="3" y="4" width="18" height="16" rx="3"/>` +
			`<line x1="3" y1="9" x2="21" y2="9"/>` +
			`<circle cx="6.5" cy="6.5" r="0.8" fill="currentColor" stroke="none"/>` +
			`<circle cx="9.5" cy="6.5" r="0.8" fill="currentColor" stroke="none"/>`,
	)
	iconHistory = svgIcon(
		`<path d="M3 12a9 9 0 1 0 3-6.7L3 8"/>` +
			`<polyline points="3 3 3 8 8 8"/>` +
			`<polyline points="12 7 12 12 15.5 14"/>`,
	)
	iconStar = svgIcon(
		`<polygon points="12 3 14.9 8.9 21.4 9.8 16.7 14.4 17.8 20.8 12 17.8 6.2 20.8 7.3 14.4 2.6 9.8 9.1 8.9 12 3"/>`,
	)
	iconStarFilled = svgIcon(
		`<polygon points="12 3 14.9 8.9 21.4 9.8 16.7 14.4 17.8 20.8 12 17.8 6.2 20.8 7.3 14.4 2.6 9.8 9.1 8.9 12 3" fill="currentColor"/>`,
	)
	iconDownload = svgIcon(
		`<path d="M21 15v4a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-4"/>` +
			`<polyline points="7 10 12 15 17 10"/>` +
			`<line x1="12" y1="15" x2="12" y2="3"/>`,
	)
	iconEyeOff = svgIcon(
		`<path d="M17.94 17.94A10.9 10.9 0 0 1 12 20c-7 0-11-8-11-8a18.5 18.5 0 0 1 5.06-5.94"/>` +
			`<path d="M9.9 4.24A9.1 9.1 0 0 1 12 4c7 0 11 8 11 8a18.5 18.5 0 0 1-2.16 3.19"/>` +
			`<line x1="2" y1="2" x2="22" y2="22"/>`,
	)
	iconChart = svgIcon(
		`<line x1="6" y1="20" x2="6" y2="14"/>` +
			`<line x1="12" y1="20" x2="12" y2="6"/>` +
			`<line x1="18" y1="20" x2="18" y2="10"/>`,
	)
	iconImage = svgIcon(
		`<rect x="3" y="4" width="18" height="16" rx="2"/>` +
			`<circle cx="8.5" cy="9.5" r="1.5"/>` +
			`<polyline points="21 15 16 10 5 20"/>`,
	)
	iconVolume = svgIcon(
		`<polygon points="11 5 6 9 2 9 2 15 6 15 11 19 11 5"/>` +
			`<path d="M15.54 8.46a5 5 0 0 1 0 7.07"/>` +
			`<path d="M19.07 4.93a10 10 0 0 1 0 14.14"/>`,
	)
	iconStopSquare = svgIcon(
		`<rect x="6" y="6" width="12" height="12" rx="2.5" fill="currentColor" stroke="none"/>`,
	)
	iconQRCode = svgIcon(
		`<rect x="3" y="3" width="7" height="7" rx="1.2"/>` +
			`<rect x="14" y="3" width="7" height="7" rx="1.2"/>` +
			`<rect x="3" y="14" width="7" height="7" rx="1.2"/>` +
			`<rect x="14" y="14" width="3" height="3" rx="0.5"/>` +
			`<path d="M21 14v7h-7"/>`,
	)
	iconLink = svgIcon(
		`<path d="M10 13a5 5 0 0 0 7.54.54l3-3a5 5 0 0 0-7.07-7.07l-1.72 1.71"/>` +
			`<path d="M14 11a5 5 0 0 0-7.54-.54l-3 3a5 5 0 0 0 7.07 7.07l1.71-1.71"/>`,
	)
	iconWifi = svgIcon(
		`<path d="M5 12.55a11 11 0 0 1 14.08 0"/>` +
			`<path d="M1.42 9a16 16 0 0 1 21.16 0"/>` +
			`<path d="M8.53 16.11a6 6 0 0 1 6.95 0"/>` +
			`<line x1="12" y1="20" x2="12.01" y2="20"/>`,
	)
	iconLock = svgIcon(
		`<rect x="3" y="11" width="18" height="11" rx="2"/>` +
			`<path d="M7 11V7a5 5 0 0 1 10 0v4"/>`,
	)
	iconAlertTriangle = svgIcon(
		`<path d="M10.29 3.86L1.82 18a2 2 0 0 0 1.71 3h16.94a2 2 0 0 0 1.71-3L13.71 3.86a2 2 0 0 0-3.42 0Z"/>` +
			`<line x1="12" y1="9" x2="12" y2="13"/>` +
			`<line x1="12" y1="17" x2="12.01" y2="17"/>`,
	)
	iconUser = svgIcon(
		`<path d="M20 21v-2a4 4 0 0 0-4-4H8a4 4 0 0 0-4 4v2"/>` +
			`<circle cx="12" cy="7" r="4"/>`,
	)
	iconBrandMark = ui.MustParseSVG([]byte(
		`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 1024 1024">` +
			`<path fill="none" stroke="currentColor" stroke-width="86" stroke-linecap="round" stroke-linejoin="round" d="M 228 228 C 336 272 428 348 512 444 C 596 348 688 272 796 228 C 858 386 864 562 828 718 C 728 672 606 688 512 796 C 418 688 296 672 196 718 C 160 562 166 386 228 228 Z"/>` +
			`</svg>`,
	))
)

var allIcons = map[string]*ui.SVG{
	"sliders":     iconSliders,
	"layoutGrid":  iconLayoutGrid,
	"server":      iconServer,
	"workflow":    iconWorkflow,
	"palette":     iconPalette,
	"keyboard":    iconKeyboard,
	"shield":      iconShield,
	"info":        iconInfo,
	"settings":    iconSettings,
	"copy":        iconCopy,
	"check":       iconCheck,
	"replace":     iconReplace,
	"refresh":     iconRefresh,
	"rotateCcw":   iconRotateCcw,
	"crop":        iconCrop,
	"sparkles":    iconSparkles,
	"plus":        iconPlus,
	"arrowLeft":   iconArrowLeft,
	"arrowRight":  iconArrowRight,
	"arrowUp":     iconArrowUp,
	"arrowDown":   iconArrowDown,
	"trash":       iconTrash,
	"pin":         iconPin,
	"columns":     iconColumns,
	"tabs":        iconTabs,
	"appWindow":   iconAppWindow,
	"history":     iconHistory,
	"star":        iconStar,
	"starFilled":  iconStarFilled,
	"download":    iconDownload,
	"eyeOff":      iconEyeOff,
	"chart":       iconChart,
	"image":       iconImage,
	"volume":      iconVolume,
	"stopSquare":  iconStopSquare,
	"brandMark":   iconBrandMark,
}

func navIcon(svg *ui.SVG) {
	ui.Icon(svg).Style(s.Width(15), s.Height(15), s.NoShrink(true))
}

func btnIcon(svg *ui.SVG) {
	ui.Icon(svg).Style(s.Width(13), s.Height(13), s.NoShrink(true))
}
