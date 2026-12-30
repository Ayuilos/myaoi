package main

import (
	"context"
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"errors"
	"fmt"
	"math"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	core "github.com/ayuilos/myaoi/internal/core"
	"github.com/ayuilos/myaoi/locales"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/permissionflow"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const (
	panelWidth             = 680
	panelHeight            = 500
	panelHeightCompact     = 148
	panelResultMinContentH = 28 // balanced minimum inner height for "…" / 1-line results
	panelResultBoxPadY     = 18 // resultBox Padding(6, 16, 12, 16)
	panelSplitRowPadY      = 18 // splitRow Padding(6, 14, 12, 14)
	panelBranchCardChromeY = 30 // branchCard Padding(10)*2 + Border(2)*2 + Gap(6)
	panelIdlePadY          = 0  // sourceBox already includes Padding(12, 16)
	panelHeightSlack       = 4  // absorbs subpixel rounding so non-overflowing text shows no 1px scrollbar
	ephemeralSlotID        = "__ephemeral_shortcut__"
)

//go:embed resources/mascot.png
var mascotPNG []byte

var mascot = sync.OnceValue(func() *ui.Bitmap {
	b, err := ui.DecodeBitmap(mascotPNG)
	if err != nil {
		panic(err)
	}
	return b
})

var (
	page              = s.Of(s.Width(s.Fill), s.Height(s.Fill))
	header            = s.Of(s.Direction(s.Horizontal), s.Width(s.Fill), s.Padding(10, 14, 4, 14), s.Gap(6), s.Align(s.Center), s.NoShrink(true), s.MinHeight(42))
	capsule           = s.Of(s.Padding(5, 12), s.Gap(4), s.Radius(999), s.FontSize(13), s.MinHeight(28), s.NoShrink(true), s.Background(s.Transparent), s.BorderColor(s.Transparent), s.TextColor(s.Palette.TextMuted), s.Hover(s.Background(s.Palette.SurfaceHover)))
	capsuleOn         = s.Of(capsule, s.Background(s.Palette.Accent), s.TextColor(s.Palette.AccentText), pillShadow, s.Hover(s.Background(s.Palette.AccentHover)))
	capsuleCompact    = s.Of(capsule, s.Padding(5, 8))
	capsuleOnCompact  = s.Of(capsuleOn, s.Padding(5, 8))
	ephemeralPill     = s.Of(s.Direction(s.Horizontal), s.Padding(3, 8, 3, 10), s.Gap(5), s.Radius(999), s.NoShrink(true), s.Align(s.Center), s.Background(s.Palette.Accent.Alpha(0.14)), s.BorderWidth(1.5), s.BorderColor(s.Palette.Accent.Alpha(0.75)))
	ephemeralKeyPill  = s.Of(s.Padding(1, 5), s.Radius(4), s.FontSize(10), s.FontWeight(s.Bold), s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(s.Palette.Accent.Alpha(0.35)), s.TextColor(s.Palette.Accent), s.NoWrap(true), s.NoShrink(true))
	ephemeralClose    = s.Of(s.Padding(2), s.Radius(999), s.MinHeight(0), s.Background(s.Transparent), s.BorderColor(s.Transparent), s.TextColor(s.Palette.Accent), s.Hover(s.Background(s.Palette.Accent.Alpha(0.18))))
	ephemeralStrip    = s.Of(s.Direction(s.Horizontal), s.Width(s.Fill), s.Padding(4, 14, 6, 14), s.Gap(8), s.Align(s.Center), s.Background(s.Palette.Accent.Alpha(0.06)), s.BorderWidth(0, 0, 1, 0), s.BorderColor(s.Palette.Accent.Alpha(0.18)))
	chipRow           = s.Of(s.Direction(s.Horizontal), s.Padding(0, 14, 8, 14), s.Gap(6), s.Align(s.Center), s.Wrap(true))
	ocrBar            = s.Of(s.Direction(s.Horizontal), s.Width(s.Fill), s.Padding(0, 14, 8, 14), s.Gap(8), s.Align(s.Center))
	chip              = s.Of(s.Padding(3, 10), s.Radius(999), s.FontSize(12))
	chipOn            = s.Of(chip, s.Background(s.Palette.Accent), s.TextColor(s.Palette.AccentText), s.BorderColor(s.Palette.Accent), s.Hover(s.Background(s.Palette.AccentHover)), s.Pressed(s.Background(s.Palette.AccentPressed)))
	sourceBox         = s.Of(s.Width(s.Fill), s.FontSize(16), s.Background(s.Transparent), s.BorderColor(s.Transparent), s.Focused(s.BorderColor(s.Transparent)), s.Padding(12, 16))
	sourceCard        = s.Of(s.Margin(0, 14, 6, 14), s.Padding(8, 12), s.Radius(10), s.Background(s.Palette.Surface), s.BorderColor(s.Palette.Border), s.BorderWidth(1), cardShadow, s.Gap(4))
	sourceCardGlass   = s.Of(sourceCard, s.Background(s.Palette.Surface.Alpha(panelGlassSurfaceAlphaForOS(runtime.GOOS))), s.BorderColor(s.Palette.Border.Alpha(panelGlassBorderAlphaForOS(runtime.GOOS))))
	cardHead          = s.Of(s.Direction(s.Horizontal), s.Gap(8), s.Align(s.Center), s.MinHeight(20))
	cardTitle         = s.Of(s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.Grow(1))
	preview           = s.Of(s.FontSize(13), s.SingleLine(true), s.TextColor(s.Palette.TextMuted))
	linkButton        = s.Of(s.Padding(0, 4), s.FontSize(12), s.Background(s.Transparent), s.BorderColor(s.Transparent), s.TextColor(s.Palette.Accent), s.MinHeight(0))
	resultHead        = s.Of(s.Direction(s.Horizontal), s.Padding(8, 16, 0, 16), s.Gap(8), s.Align(s.Center))
	resultLabel       = s.Of(s.FontSize(12), s.FontWeight(s.Bold), s.TextColor(s.Palette.Accent))
	resultBox         = s.Of(s.Grow(1), s.Height(0), s.MinHeight(64), s.Padding(6, 16, 12, 16))
	ocrReadyStrip     = s.Of(s.Direction(s.Horizontal), s.Width(s.Fill), s.Padding(0, 16, 8, 16), s.Gap(10), s.Align(s.Center))
	settingsGhostBtn  = s.Of(s.FontSize(12), s.NoShrink(true), s.Gap(5), s.Padding(4, 8), s.Radius(8), s.Background(s.Transparent), s.BorderColor(s.Transparent), s.TextColor(s.Palette.TextMuted), s.Hover(s.Background(s.Palette.SurfaceHover), s.TextColor(s.Palette.Text)))
	langTrigger       = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(3), s.Padding(4, 7), s.Radius(8), s.FontSize(12), s.NoShrink(true), s.Background(s.Palette.Surface.Alpha(0.70)), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.TextColor(s.Palette.Text), s.Hover(s.Background(s.Palette.SurfaceHover), s.BorderColor(s.Palette.BorderStrong)), s.Pressed(s.Background(s.Palette.SurfacePressed)))
	langTriggerGlass  = s.Of(langTrigger, s.Background(s.Palette.Surface.Alpha(panelGlassSurfaceAlphaForOS(runtime.GOOS))), s.BorderColor(s.Palette.Border.Alpha(panelGlassBorderAlphaForOS(runtime.GOOS))))
	langMenu          = s.Of(s.Padding(4), s.Radius(8), s.MinWidth(148), s.Overflow(s.Scroll), s.Background(s.Palette.Background), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Shadow(s.BoxShadow{Y: 6, Blur: 20, Color: s.RGBA(0, 0, 0, 0.16)}))
	langOption        = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8), s.Padding(4, 8), s.MinHeight(24), s.Radius(5), s.FontSize(12), s.TextColor(s.Palette.Text), s.Hover(s.Background(s.Palette.SurfaceHover)), s.Focused(s.Background(s.Palette.Accent), s.TextColor(s.Palette.AccentText)))
	footer            = s.Of(s.Direction(s.Horizontal), s.Padding(8, 14), s.Gap(10), s.Align(s.Center), s.NoShrink(true), s.MinHeight(42))
	hint              = s.Of(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
	copiedStyle       = s.Of(s.FontSize(12), s.Background(s.RGB(34, 150, 84)), s.BorderColor(s.Transparent), s.TextColor(s.RGB(255, 255, 255)), s.Radius(7), s.Hover(s.Background(s.RGB(28, 130, 72))), s.Pressed(s.Background(s.RGB(22, 112, 62))))
	errorText         = s.Of(s.FontSize(12), s.TextColor(s.Palette.Danger), s.Grow(1), s.SingleLine(true))
	searchBox         = s.Of(s.Grow(1), s.FontSize(16), s.Background(s.Transparent), s.BorderColor(s.Transparent), s.Focused(s.BorderColor(s.Transparent)))
	listStyle         = s.Of(s.Grow(1), s.Height(0), s.Padding(4, 8), s.Background(s.Transparent))
	tplRow            = s.Of(s.Direction(s.Horizontal), s.Padding(8, 10), s.Gap(10), s.Align(s.Center), s.Radius(8), s.Width(s.Fill))
	tplRowOn          = s.Of(tplRow, s.Background(s.Palette.Accent.Alpha(0.14)))
	tplName           = s.Of(s.FontSize(14), s.FontWeight(s.Bold))
	tplDesc           = s.Of(s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
	badge             = s.Of(s.FontSize(11), s.Padding(1, 6), s.Radius(4), s.Background(s.Palette.Surface.Alpha(0.56)), s.TextColor(s.Palette.TextMuted))
	badgeAccent       = s.Of(badge, s.Background(s.Palette.Accent.Alpha(0.14)), s.TextColor(s.Palette.Accent))
	stepStrip         = s.Of(s.Direction(s.Horizontal), s.Padding(2, 14, 4, 14), s.Gap(4), s.Align(s.Center), s.Wrap(true))
	stepPill          = s.Of(s.Padding(2, 8), s.Radius(999), s.FontSize(11), s.Background(s.Palette.Surface.Alpha(0.56)), s.BorderColor(s.Transparent), s.TextColor(s.Palette.TextMuted), s.MinHeight(0))
	stepPillOn        = s.Of(stepPill, s.Background(s.Palette.Accent.Alpha(0.16)), s.TextColor(s.Palette.Accent))
	stepPillErr       = s.Of(stepPill, s.Background(s.Palette.Danger.Alpha(0.14)), s.TextColor(s.Palette.Danger))
	inspectCard       = s.Of(s.Margin(0, 14, 4, 14), s.Padding(8, 12), s.Radius(10), s.Background(s.Palette.Surface), s.BorderColor(s.Palette.Border), s.BorderWidth(1), cardShadow, s.Gap(4))
	inspectCardGlass  = s.Of(inspectCard, s.Background(s.Palette.Surface.Alpha(panelGlassSurfaceAlphaForOS(runtime.GOOS))), s.BorderColor(s.Palette.Border.Alpha(panelGlassBorderAlphaForOS(runtime.GOOS))))
	branchBar         = s.Of(s.Direction(s.Horizontal), s.Padding(4, 14, 2, 14), s.Gap(6), s.Align(s.Center), s.Wrap(false), s.NoShrink(true), s.MinHeight(34))
	splitRow          = s.Of(s.Direction(s.Horizontal), s.Grow(1), s.Height(0), s.MinHeight(64), s.Gap(10), s.Padding(6, 14, 12, 14))
	branchCard        = s.Of(s.Grow(1), s.Width(0), s.Height(s.Fill), s.Padding(10, 12), s.Radius(10), s.Background(s.Palette.Surface), s.BorderColor(s.Palette.Border), s.BorderWidth(1), cardShadow, s.Gap(6))
	branchCardGlass   = s.Of(branchCard, s.Background(s.Palette.Surface.Alpha(panelGlassSurfaceAlphaForOS(runtime.GOOS))), s.BorderColor(s.Palette.Border.Alpha(panelGlassBorderAlphaForOS(runtime.GOOS))))
	branchCardOn      = s.Of(branchCard, s.BorderColor(s.Palette.Accent), s.BorderWidth(2))
	branchCardOnGlass = s.Of(branchCardGlass, s.BorderColor(s.Palette.Accent), s.BorderWidth(2))
	branchHead        = s.Of(s.Direction(s.Horizontal), s.Gap(6), s.Align(s.Center), s.NoShrink(true))
	branchTitleBtn    = s.Of(s.Padding(0, 2), s.FontSize(12), s.FontWeight(s.Bold), s.Background(s.Transparent), s.BorderColor(s.Transparent), s.TextColor(s.Palette.Text), s.MinHeight(0))
	branchTitleOn     = s.Of(branchTitleBtn, s.TextColor(s.Palette.Accent))
	branchErrNotice   = s.Of(s.FontSize(13), s.TextColor(s.Palette.Danger))
	axBanner          = s.Of(s.Direction(s.Horizontal), s.Gap(10), s.Align(s.Center), s.Margin(0, 14, 6, 14), s.Padding(8, 12), s.Radius(10), s.Background(s.Palette.Warning.Alpha(0.10)), s.BorderColor(s.Palette.Warning.Alpha(0.36)), s.BorderWidth(1))
)

// panelGlassRootStyle returns the root background/rim attribute for the panel
// window based on native vibrancy, accessibility Reduce Transparency,
// macOS 26 Liquid Glass availability, and card frosting density.
func panelGlassRootStyle(vibrant, reduceTransparency, nativeGlass bool) s.Attr {
	return panelGlassRootStyleWithFrost(runtime.GOOS, vibrant, reduceTransparency, nativeGlass, core.GlassFrostBalanced)
}

func panelGlassAlphasForOS(goos, frost string) (surface, border float32) {
	return panelGlassAlphasForMaterial(goos, core.GlassMaterialFrosted, frost)
}

func panelGlassAlphasForMaterial(goos, material, frost string) (surface, border float32) {
	if goos != "windows" && core.NormalizeGlassMaterial(material) == core.GlassMaterialClear {
		switch core.NormalizeGlassFrost(frost) {
		case core.GlassFrostClear:
			return 0.54, 0.66
		case core.GlassFrostDense:
			return 0.78, 0.86
		default:
			return 0.66, 0.76
		}
	}
	switch core.NormalizeGlassFrost(frost) {
	case core.GlassFrostClear:
		if goos == "windows" {
			return 0.24, 0.46
		}
		return 0.30, 0.52
	case core.GlassFrostDense:
		if goos == "windows" {
			return 0.62, 0.78
		}
		return 0.72, 0.84
	default:
		if goos == "windows" {
			return 0.38, 0.58
		}
		return 0.48, 0.68
	}
}

func clearGlassRootVeilAlphas(frost string) (light, dark float32) {
	switch core.NormalizeGlassFrost(frost) {
	case core.GlassFrostClear:
		return 0.50, 0.56
	case core.GlassFrostDense:
		return 0.72, 0.76
	default:
		return 0.60, 0.66
	}
}

func panelCardRadius(r int) float32 {
	switch core.NormalizeCornerRadius(r) {
	case 4:
		return 6
	case 12:
		return 14
	default:
		return 10
	}
}

func panelGlassSurfaceAlphaForOS(goos string) float32 {
	surf, _ := panelGlassAlphasForOS(goos, core.GlassFrostBalanced)
	return surf
}

func panelGlassBorderAlphaForOS(goos string) float32 {
	_, brd := panelGlassAlphasForOS(goos, core.GlassFrostBalanced)
	return brd
}

func panelGlassRootStyleForOS(goos string, vibrant, reduceTransparency, nativeGlass bool) s.Attr {
	return panelGlassRootStyleWithFrost(goos, vibrant, reduceTransparency, nativeGlass, core.GlassFrostBalanced)
}

func panelGlassRootStyleWithFrost(goos string, vibrant, reduceTransparency, nativeGlass bool, frost string) s.Attr {
	return panelGlassRootStyleForMaterial(goos, vibrant, reduceTransparency, nativeGlass, core.GlassMaterialFrosted, frost)
}

func panelGlassRootStyleForMaterial(goos string, vibrant, reduceTransparency, nativeGlass bool, material, frost string) s.Attr {
	if !vibrant || reduceTransparency {
		return s.Attr{}
	}
	isClear := core.NormalizeGlassMaterial(material) == core.GlassMaterialClear
	if nativeGlass {
		if isClear {
			// macOS 26 NSGlassEffectViewStyleClear omits Apple's internal frosted
			// scattering layer, so over extreme black/white pages bare dark/light
			// ink would lose legibility. Add a calibrated Porter-Duff contrast
			// veil (no opaque border) so text stays WCAG AA/AAA legible while
			// preserving Liquid Glass refraction and the native specular rim.
			la, da := clearGlassRootVeilAlphas(frost)
			return s.Of(
				s.Background(s.LightDark(s.Palette.Background.Alpha(la), s.Palette.Background.Alpha(da))),
				s.Radius(16),
			)
		}
		// macOS 26 NSGlassEffectViewStyleRegular draws frosted Liquid Glass with
		// panelVibrancyTintFor and a native specular rim; leave the root clear so
		// no flat wash dulls the refraction or highlights.
		return s.Background(s.Transparent)
	}
	frostScale := float32(1.0)
	switch core.NormalizeGlassFrost(frost) {
	case core.GlassFrostClear:
		frostScale = 0.65
	case core.GlassFrostDense:
		frostScale = 1.45
	}
	if goos == "windows" {
		return s.Of(
			s.Background(s.LightDark(s.Palette.Background.Alpha(min(0.14*frostScale, 0.65)), s.Palette.Background.Alpha(min(0.26*frostScale, 0.72)))),
			s.Radius(8),
		)
	}
	if isClear {
		// Pre-macOS 26 maps VibrancyGlassClear to dark NSVisualEffectMaterialHUDWindow;
		// apply a stronger light-mode wash so dark ink remains crisp.
		la := min(max(0.68*frostScale, 0.54), 0.84)
		da := min(max(0.52*frostScale, 0.42), 0.78)
		return s.Of(
			s.Background(s.LightDark(s.Palette.Background.Alpha(la), s.Palette.Background.Alpha(da))),
			s.Radius(16),
			s.BorderWidth(1),
			s.BorderColor(s.LightDark(s.RGBA(255, 255, 255, 0.55), s.RGBA(255, 240, 228, 0.14))),
		)
	}
	// Pre-macOS 26 NSVisualEffectView: apply a light wash + hairline
	// glass rim so the blurred backdrop reads clearly.
	return s.Of(
		s.Background(s.LightDark(s.Palette.Background.Alpha(min(0.24*frostScale, 0.70)), s.Palette.Background.Alpha(min(0.32*frostScale, 0.76)))),
		s.Radius(16),
		s.BorderWidth(1),
		s.BorderColor(s.LightDark(s.RGBA(255, 255, 255, 0.55), s.RGBA(255, 240, 228, 0.14))),
	)
}

// panelHeightMeasure tracks layout-measured natural heights of the panel's
// sections on the UI thread (plain Go fields, never writing signals in effects).
type panelHeightMeasure struct {
	headerH      float32
	topBarsH     float32
	workTopH     float32
	ocrEmptyH    float32
	resultTopH   float32
	branchBarH   float32
	singleBodyH  float32
	tabsBodyH    float32
	splitHeadH   map[string]float32
	splitBranchH map[string]float32
	qrStripH     float32
	dividerH     float32
	footerH      float32
}

type panelHeightState struct {
	historyOpen    bool
	listShown      bool
	working        bool
	pureQR         bool
	branchIDs      []string
	parallelLayout int
}

// computeDesiredPanelHeight computes the target panel window height from real
// laid-out section heights. ok is false when a newly mounted view has not yet
// reported its layout size (so callers skip transient bogus resizes).
func computeDesiredPanelHeight(st panelHeightState, m *panelHeightMeasure) (int, bool) {
	if st.historyOpen || st.listShown {
		return panelHeight, true
	}
	if m == nil || m.headerH <= 0 || m.footerH <= 0 {
		return 0, false
	}
	chrome := m.headerH + m.topBarsH + m.workTopH + m.dividerH + m.footerH
	if !st.working {
		if m.workTopH <= 0 {
			return 0, false
		}
		h := int(math.Ceil(float64(chrome + m.ocrEmptyH + panelIdlePadY)))
		return min(max(h, panelHeightCompact), panelHeight), true
	}
	if m.resultTopH <= 0 {
		return 0, false
	}
	var bodyH float32
	switch {
	case len(st.branchIDs) == 2 && st.parallelLayout == 0:
		if m.branchBarH <= 0 {
			return 0, false
		}
		var maxBranchH, maxHeadH float32
		for _, id := range st.branchIDs {
			bh := m.splitBranchH[id]
			hh := m.splitHeadH[id]
			if bh <= 0 || hh <= 0 {
				return 0, false
			}
			if bh > maxBranchH {
				maxBranchH = bh
			}
			if hh > maxHeadH {
				maxHeadH = hh
			}
		}
		bodyH = m.branchBarH + panelSplitRowPadY + panelBranchCardChromeY + maxHeadH + max(maxBranchH, panelResultMinContentH) + panelHeightSlack
	case len(st.branchIDs) > 1:
		if m.branchBarH <= 0 || m.tabsBodyH <= 0 {
			return 0, false
		}
		bodyH = m.branchBarH + panelResultBoxPadY + max(m.tabsBodyH, panelResultMinContentH) + panelHeightSlack
	default:
		if m.singleBodyH <= 0 {
			return 0, false
		}
		boxPadY := float32(panelResultBoxPadY)
		if st.pureQR {
			boxPadY = 0
		}
		bodyH = boxPadY + max(m.singleBodyH, panelResultMinContentH) + panelHeightSlack
	}
	h := int(math.Ceil(float64(chrome + m.resultTopH + bodyH + m.qrStripH)))
	return min(max(h, panelHeightCompact), panelHeight), true
}

var circledDigits = []string{"①", "②", "③", "④", "⑤", "⑥", "⑦", "⑧", "⑨"}

func stepNumberBadge(i int) string {
	if i >= 0 && i < len(circledDigits) {
		return circledDigits[i]
	}
	return fmt.Sprintf("%d.", i+1)
}

// stepView is one step's live display state inside a panel output.
type stepView struct {
	stageIndex int
	id         string
	name       string
	block      string
	status     string // "pending" | "running" | "done" | "skipped" | "error"
	text       string
	errText    string
	elapsed    time.Duration
}

// output is one generated answer, kept by the key of the function,
// its parameters and the input that made it.
type output struct {
	label            string
	text             string
	flowID           string
	stopped          bool
	maskedCount      int
	maskedItems      []core.PrivacyMaskItem
	maskedInput      string
	sentImageToAI    bool
	codes            []core.Barcode
	qrShortCircuited bool
	elapsedMs        int64
	steps            []stepView
	branches         []stepView // steps of the latest active stage; len > 1 => parallel
}

func cloneOutput(o output) output {
	if len(o.steps) > 0 {
		o.steps = append([]stepView(nil), o.steps...)
	}
	if len(o.branches) > 0 {
		o.branches = append([]stepView(nil), o.branches...)
	}
	if len(o.maskedItems) > 0 {
		o.maskedItems = append([]core.PrivacyMaskItem(nil), o.maskedItems...)
	}
	if len(o.codes) > 0 {
		o.codes = append([]core.Barcode(nil), o.codes...)
	}
	return o
}

func privacyItemsEqual(a, b []core.PrivacyMaskItem) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// slotSession holds one top-bar functional slot's isolated runtime state so
// switching between slots preserves inputs, screenshots, OCR text and outputs
// without leaking across tabs.
type slotSession struct {
	input           string
	fromSelection   bool
	sourceOpen      bool
	source          core.SourceContext
	lastImage       []byte
	lastOCRText     string
	style           int
	custom          string
	template        string
	ocrFlowID       string
	activeBranch    int
	inspectStep     string
	lastOutputText  string
	lastSyncedInput string
}

// panel is the state of the central panel.
type panel struct {
	slots           *ui.Signal[[]core.PanelSlot]
	activeSlotID    *ui.Signal[string]
	ephemeralFlowID *ui.Signal[string]
	ephemeralKeys   *ui.Signal[string]
	input           *ui.Signal[string]
	// outputs is every answer the panel generated, keyed as key() is:
	// looking at another slot's output and coming back shows it again,
	// never generating anew. result and resultLabel derive from it.
	outputs           *ui.Signal[map[string]output]
	result            *ui.Memo[string]
	resultLabel       *ui.Memo[string]
	maskedCount       *ui.Memo[int]
	maskedItems       *ui.Memo[[]core.PrivacyMaskItem]
	maskedInput       *ui.Memo[string]
	sentImageToAI     *ui.Memo[bool]
	privacyDrawerOpen *ui.Signal[bool]
	privacyShowMasked *ui.Signal[bool]
	privacyAllowToast *ui.Signal[string]
	codes             *ui.Memo[[]core.Barcode]
	qrShortCircuited  *ui.Memo[bool]
	activeQRIndex     *ui.Signal[int]
	qrRevealSecret    *ui.Signal[bool]
	qrConfirmScheme   *ui.Signal[string]
	qrInspectOverlay  *ui.Signal[bool]
	openURL           func(string)
	stepIDs           *ui.Memo[[]string]
	branchIDs         *ui.Memo[[]string]
	err, status       *ui.Signal[string]
	copied            *ui.Signal[bool]
	// mode mirrors the active slot's 0-based index in slots.
	mode        *ui.Signal[int]
	target      *ui.Signal[string]
	targetLangs *ui.Signal[[]string]
	// style is the rewrite chosen, an index of rewriteStyles, or
	// len(rewriteStyles) for the user's own instruction in custom.
	style    *ui.Signal[int]
	custom   *ui.Signal[string]
	busy     *ui.Signal[bool]
	runKey   *ui.Signal[string]
	hereBusy *ui.Memo[bool]
	hereStopped *ui.Memo[bool]
	// fromSelection says the input is the selection of another app, which
	// the result can replace.
	fromSelection *ui.Signal[bool]
	sourceOpen    *ui.Signal[bool]
	axMissing     *ui.Signal[bool]
	// template is the ID of the flow/template run in a library slot; "" shows
	// the list, filtered by query, with chosen highlighted.
	template, query, chosen *ui.Signal[string]
	templates               *ui.Signal[[]template]
	flows                   *ui.Signal[[]core.Flow]
	suggestedFlows          *ui.Signal[[]core.Flow]
	sourceAppName           *ui.Signal[string]
	ocrFlowID               *ui.Signal[string]
	ocrFlowName             *ui.Signal[string]
	activeBranch            *ui.Signal[int]
	// parallelLayout: 0 = default split (12b) when 2 branches, 1 = tabs (12a).
	parallelLayout    *ui.Signal[int]
	inspectStep       *ui.Signal[string]
	providerLabel     *ui.Signal[string]
	fontSize          *ui.Signal[int]
	glassMaterial     *ui.Signal[string]
	glassFrost        *ui.Signal[string]
	cornerRadius      *ui.Signal[int]
	motionStyle       *ui.Signal[string]
	ocrKeys           *ui.Signal[string]
	ocrShortcutFlowID   *ui.Signal[string]
	freeNoticeDismissed *ui.Signal[bool]
	pinned              *ui.Signal[bool]
	speakingTarget      *ui.Signal[string]
	speakingPhase       *ui.Signal[string]

	// Inline Quick History mode (⌘H, Stitch Round 11 23c).
	historyOpen       *ui.Signal[bool]
	historyQuery      *ui.Signal[string]
	historyFilter     *ui.Signal[string] // "all" | "starred" | "app"
	historyItems      *ui.Signal[[]core.HistoryEntry]
	historySelectedID *ui.Signal[string]
	historySearch     *ui.TextInputElement

	// motionEpoch is captured once in panelView so all silk-light rails and
	// living indicators stay in exact phase lock across dynamic mounts.
	motionEpoch time.Time

	// sharedInput is the common text buffer shared across all InputShared slots.
	sharedInput         string
	sharedFromSelection bool
	sharedSource        core.SourceContext
	sessions            map[string]*slotSession

	gen         int
	cancel      context.CancelFunc
	uiCtx       *ui.Context
	field       *ui.TextAreaElement
	search      *ui.TextInputElement
	customInput *ui.TextInputElement
	list        *ui.ListElement[core.Flow, string]
	shown       *ui.Memo[[]core.Flow]
	slotScroll  *ui.ScrollState

	// Touch-pan classification element refs and scroll trackers (main thread).
	headerEl           ui.Element
	slotStripEl        ui.Element
	workTopEl          ui.Element
	workTopScroll      *ui.ScrollState
	resultTopEl        ui.Element
	resultTopScroll    *ui.ScrollState
	privacyScrollEl    ui.Element
	privacyScroll      *ui.ScrollState
	inspectScrollEl    ui.Element
	inspectScroll      *ui.ScrollState
	singleResultEl     ui.Element
	singleResultScroll *ui.ScrollState
	branchChipEl       ui.Element
	branchChipScroll   *ui.ScrollState
	tabsResultEl       ui.Element
	tabsResultScroll   *ui.ScrollState
	splitResultScrolls map[string]panelScrollRegion
	listScroll         *ui.ScrollState
	qhistListEl        ui.Element
	qhistListScroll    *ui.ScrollState
	qhistBodyEl        ui.Element
	qhistBodyScroll    *ui.ScrollState

	post        func(func())
	clip        ui.Clipboard
	readClip    func() string
	measure     *panelHeightMeasure
	syncHeight  func()
	glassActive func() bool
	source      core.SourceContext
	lastImage   []byte
	lastOCRText string
}

type panelScrollRegion struct {
	el     ui.Element
	scroll *ui.ScrollState
}

func newPanel(cfg config) *panel {
	fs := localizeFlows(core.AllFlows(cfg.Flows, cfg.Templates))
	slots := cfg.PanelSlots
	if len(slots) == 0 {
		slots = core.DefaultPanelSlots()
	} else {
		slots = append([]core.PanelSlot(nil), slots...)
	}
	ocrID := cfg.OCRFlowID
	if ocrID == "" {
		ocrID = core.DefaultConfig().OCRFlowID
	}
	for _, sl := range slots {
		if sl.Kind == core.SlotKindFlow && sl.InputSource.Kind == core.InputScreenshot && sl.AllowOCRSwap && sl.FlowID != "" {
			ocrID = sl.FlowID
			break
		}
	}
	p := &panel{
		slots:           ui.NewSignalFunc(slots, slices.Equal),
		activeSlotID:    ui.NewSignal(slots[0].ID),
		ephemeralFlowID: ui.NewSignal(""),
		ephemeralKeys:   ui.NewSignal(""),
		input:           ui.NewSignal(""), outputs: ui.NewSignalFunc(map[string]output{}, nil),
		copied: ui.NewSignal(false), err: ui.NewSignal(""), status: ui.NewSignal(""),
		mode: ui.NewSignal(0), target: ui.NewSignal(cfg.TargetLang),
		targetLangs: ui.NewSignalFunc(cfg.AllTargetLanguages(), slices.Equal),
		style:       ui.NewSignal(0), custom: ui.NewSignal(""), busy: ui.NewSignal(false), runKey: ui.NewSignal(""),
		fromSelection: ui.NewSignal(false), sourceOpen: ui.NewSignal(false), axMissing: ui.NewSignal(false),
		template: ui.NewSignal(""), query: ui.NewSignal(""), chosen: ui.NewSignal(""),
		templates:         ui.NewSignalFunc(allTemplates(cfg.Templates), nil),
		flows:             ui.NewSignalFunc(fs, nil),
		suggestedFlows:    ui.NewSignalFunc[[]core.Flow](nil, flowsEqual),
		sourceAppName:     ui.NewSignal(""),
		ocrFlowID:         ui.NewSignal(ocrID),
		ocrFlowName:       ui.NewSignal(flowNameByID(fs, ocrID)),
		activeBranch:      ui.NewSignal(0),
		parallelLayout:    ui.NewSignal(0),
		inspectStep:       ui.NewSignal(""),
		providerLabel:     ui.NewSignal(""),
		fontSize:          ui.NewSignal(cfg.FontSize),
		glassMaterial:     ui.NewSignal(core.NormalizeGlassMaterial(cfg.GlassMaterial)),
		glassFrost:        ui.NewSignal(core.NormalizeGlassFrost(cfg.GlassFrost)),
		cornerRadius:      ui.NewSignal(core.NormalizeCornerRadius(cfg.CornerRadius)),
		motionStyle:       ui.NewSignal(core.NormalizeMotionStyle(cfg.MotionStyle)),
		ocrKeys:           ui.NewSignal(keysText(cfg.OCRShortcut)),
		ocrShortcutFlowID:   ui.NewSignal(cfg.OCRShortcutFlowID),
		pinned:              ui.NewSignal(false),
		speakingTarget:      ui.NewSignal(""),
		speakingPhase:       ui.NewSignal(""),
		freeNoticeDismissed: ui.NewSignal(cfg.FreeNoticeDismissed),
		historyOpen:       ui.NewSignal(false),
		historyQuery:      ui.NewSignal(""),
		historyFilter:     ui.NewSignal("all"),
		historyItems:      ui.NewSignalFunc[[]core.HistoryEntry](nil, nil),
		historySelectedID: ui.NewSignal(""),
		privacyDrawerOpen: ui.NewSignal(false),
		privacyShowMasked: ui.NewSignal(false),
		privacyAllowToast: ui.NewSignal(""),
		activeQRIndex:     ui.NewSignal(0),
		qrRevealSecret:    ui.NewSignal(false),
		qrConfirmScheme:   ui.NewSignal(""),
		qrInspectOverlay:  ui.NewSignal(false),
		sessions:          map[string]*slotSession{},
		slotScroll:         ui.NewScrollState(),
		workTopScroll:      ui.NewScrollState(),
		resultTopScroll:    ui.NewScrollState(),
		privacyScroll:      ui.NewScrollState(),
		inspectScroll:      ui.NewScrollState(),
		singleResultScroll: ui.NewScrollState(),
		branchChipScroll:   ui.NewScrollState(),
		tabsResultScroll:   ui.NewScrollState(),
		splitResultScrolls: map[string]panelScrollRegion{},
		listScroll:         ui.NewScrollState(),
		qhistListScroll:    ui.NewScrollState(),
		qhistBodyScroll:    ui.NewScrollState(),
	}
	p.post = func(fn func()) { fn() }
	return p
}

// sync brings the panel in line with a core snapshot.
func (p *panel) sync(a *app, snap core.Snapshot) {
	cfg := snap.Config
	p.templates.Set(core.AllTemplates(cfg.Templates))
	flows := localizeFlows(snap.Flows)
	p.flows.Set(flows)
	slots := cfg.PanelSlots
	if len(slots) == 0 {
		slots = core.DefaultPanelSlots()
	}
	p.slots.Set(append([]core.PanelSlot(nil), slots...))
	if pr, ok := cfg.SceneProvider("text"); ok {
		p.providerLabel.Set(pr.Label())
	} else {
		p.providerLabel.Set(locales.PanelNoProvider())
	}
	p.targetLangs.Set(cfg.AllTargetLanguages())
	p.target.Set(cfg.TargetLang)
	p.fontSize.Set(cfg.FontSize)
	p.glassMaterial.Set(core.NormalizeGlassMaterial(cfg.GlassMaterial))
	p.glassFrost.Set(core.NormalizeGlassFrost(cfg.GlassFrost))
	p.cornerRadius.Set(core.NormalizeCornerRadius(cfg.CornerRadius))
	motion := core.NormalizeMotionStyle(cfg.MotionStyle)
	p.motionStyle.Set(motion)
	setGlobalMotionStyle(motion)
	p.ocrKeys.Set(keysText(cfg.OCRShortcut))
	p.ocrShortcutFlowID.Set(cfg.OCRShortcutFlowID)
	p.freeNoticeDismissed.Set(cfg.FreeNoticeDismissed)
	ocrID := cfg.OCRFlowID
	if ocrID == "" {
		ocrID = core.DefaultConfig().OCRFlowID
	}
	// Keep active slot valid if its slot was removed or reordered.
	activeID := p.activeSlotID.Peek()
	idx := slices.IndexFunc(slots, func(sl core.PanelSlot) bool { return sl.ID == activeID })
	if idx < 0 {
		p.saveActiveSession()
		idx = 0
		activeID = slots[0].ID
		p.activeSlotID.Set(activeID)
		p.mode.Set(0)
		p.loadSessionIntoActive(slots[0], false)
	} else {
		p.mode.Set(idx)
		sl := slots[idx]
		if sl.Kind == core.SlotKindFlow && sl.InputSource.Kind == core.InputScreenshot && sl.AllowOCRSwap && sl.FlowID != "" {
			ocrID = sl.FlowID
		}
	}
	p.ocrFlowID.Set(ocrID)
	if name := flowNameByID(flows, ocrID); name != "" {
		p.ocrFlowName.Set(name)
	}
	if t := p.template.Peek(); t != "" && !slices.ContainsFunc(flows, func(x core.Flow) bool { return x.ID == t }) {
		p.template.Set("")
	}
	if fid := p.ephemeralFlowID.Peek(); fid != "" && !slices.ContainsFunc(flows, func(x core.Flow) bool { return x.ID == fid }) {
		p.clearEphemeral()
	}
	if p.source.AppID != "" || p.source.AppName != "" {
		p.suggestedFlows.Set(core.MatchFlowsForSource(flows, p.source, core.MediaText))
	}
}

func isUnsupported(err error) bool { return errors.Is(err, errors.ErrUnsupported) }

func ephemeralSlot(flowID string, fs []core.Flow) (core.PanelSlot, bool) {
	if flowID == "" {
		return core.PanelSlot{}, false
	}
	inKind := core.InputSelection
	if flowIsImage(fs, flowID) {
		inKind = core.InputScreenshot
	}
	return core.PanelSlot{
		ID:          ephemeralSlotID,
		Kind:        core.SlotKindFlow,
		FlowID:      flowID,
		InputSource: core.SlotInputSource{Kind: inKind},
	}, true
}

func (p *panel) slotByIDPeek(id string) (core.PanelSlot, int, bool) {
	if id == ephemeralSlotID {
		if sl, ok := ephemeralSlot(p.ephemeralFlowID.Peek(), p.flows.Peek()); ok {
			return sl, -1, true
		}
		return core.PanelSlot{}, -1, false
	}
	sls := p.slots.Peek()
	for i, sl := range sls {
		if sl.ID == id {
			return sl, i, true
		}
	}
	return core.PanelSlot{}, -1, false
}

func (p *panel) activeSlot() (core.PanelSlot, bool) {
	if fid := p.ephemeralFlowID.Get(); fid != "" {
		if sl, ok := ephemeralSlot(fid, p.flows.Get()); ok {
			return sl, true
		}
	}
	sls := p.slots.Get()
	id := p.activeSlotID.Get()
	for _, sl := range sls {
		if sl.ID == id {
			return sl, true
		}
	}
	if len(sls) > 0 {
		return sls[0], true
	}
	return core.PanelSlot{}, false
}

func (p *panel) activeSlotPeek() (core.PanelSlot, bool) {
	if fid := p.ephemeralFlowID.Peek(); fid != "" {
		if sl, ok := ephemeralSlot(fid, p.flows.Peek()); ok {
			return sl, true
		}
	}
	sls := p.slots.Peek()
	id := p.activeSlotID.Peek()
	for _, sl := range sls {
		if sl.ID == id {
			return sl, true
		}
	}
	if len(sls) > 0 {
		return sls[0], true
	}
	return core.PanelSlot{}, false
}

func (p *panel) findPinnedSlotForFlow(flowID string) (core.PanelSlot, bool) {
	sls := p.slots.Peek()
	fs := p.flows.Peek()
	for _, sl := range sls {
		if sl.Kind == core.SlotKindFlow && sl.FlowID == flowID {
			return sl, true
		}
	}
	if flowIsImage(fs, flowID) {
		for _, sl := range sls {
			if sl.InputSource.Kind == core.InputScreenshot && sl.AllowOCRSwap {
				return sl, true
			}
		}
	}
	return core.PanelSlot{}, false
}

func (p *panel) enterEphemeral(flowID, keys string) {
	p.enterEphemeralWithFocus(flowID, keys, true)
}

func (p *panel) enterEphemeralQuiet(flowID, keys string) {
	p.enterEphemeralWithFocus(flowID, keys, false)
}

func (p *panel) enterEphemeralWithFocus(flowID, keys string, focus bool) {
	if flowID == "" {
		return
	}
	if p.ephemeralFlowID.Peek() != flowID {
		p.saveActiveSession()
		p.sessions[ephemeralSlotID] = &slotSession{}
	}
	p.ephemeralFlowID.Set(flowID)
	p.ephemeralKeys.Set(keys)
	if sl, ok := ephemeralSlot(flowID, p.flows.Peek()); ok {
		p.loadSessionIntoActive(sl, false)
	}
	p.copied.Set(false)
	p.err.Set("")
	p.status.Set("")
	if focus {
		p.focus()
	}
}

func (p *panel) clearEphemeral() {
	if p.ephemeralFlowID.Peek() == "" {
		return
	}
	p.saveActiveSession()
	p.ephemeralFlowID.Set("")
	p.ephemeralKeys.Set("")
	if sl, ok := p.activeSlotPeek(); ok {
		p.loadSessionIntoActive(sl, false)
	}
	p.copied.Set(false)
	p.err.Set("")
	p.status.Set("")
}

func (p *panel) slotAllowsOCRSwap(sl core.PanelSlot, reactive bool) bool {
	if !sl.AllowOCRSwap {
		return false
	}
	var fs []core.Flow
	if reactive {
		fs = p.flows.Get()
	} else {
		fs = p.flows.Peek()
	}
	return core.SlotSupportsOCRSwap(sl, fs)
}

func (p *panel) effectiveFlowID(sl core.PanelSlot, reactive bool) string {
	if sl.Kind == core.SlotKindLibrary {
		if reactive {
			return p.template.Get()
		}
		return p.template.Peek()
	}
	if p.slotAllowsOCRSwap(sl, reactive) {
		var oid string
		if reactive {
			oid = p.ocrFlowID.Get()
		} else {
			oid = p.ocrFlowID.Peek()
		}
		if oid != "" {
			return oid
		}
	}
	return sl.FlowID
}

func (p *panel) activeFlow() (core.Flow, bool) {
	sl, ok := p.activeSlot()
	if !ok {
		return core.Flow{}, false
	}
	fid := p.effectiveFlowID(sl, true)
	if fid == "" {
		return core.Flow{}, false
	}
	return flowByID(p.flows.Get(), fid)
}

func (p *panel) activeFlowPeek() (core.Flow, bool) {
	sl, ok := p.activeSlotPeek()
	if !ok {
		return core.Flow{}, false
	}
	fid := p.effectiveFlowID(sl, false)
	if fid == "" {
		return core.Flow{}, false
	}
	return flowByID(p.flows.Peek(), fid)
}

func (p *panel) sessionFor(sl core.PanelSlot) *slotSession {
	if p.sessions == nil {
		p.sessions = map[string]*slotSession{}
	}
	if s, ok := p.sessions[sl.ID]; ok {
		return s
	}
	s := &slotSession{ocrFlowID: sl.FlowID}
	p.sessions[sl.ID] = s
	return s
}

func (p *panel) saveActiveSession() {
	sl, ok := p.activeSlotPeek()
	if !ok {
		return
	}
	sess := p.sessionFor(sl)
	sess.input = p.input.Peek()
	sess.fromSelection = p.fromSelection.Peek()
	sess.sourceOpen = p.sourceOpen.Peek()
	sess.source = p.source
	sess.lastImage = p.lastImage
	sess.lastOCRText = p.lastOCRText
	sess.style = p.style.Peek()
	sess.custom = p.custom.Peek()
	sess.template = p.template.Peek()
	if p.slotAllowsOCRSwap(sl, false) {
		sess.ocrFlowID = p.ocrFlowID.Peek()
	}
	sess.activeBranch = p.activeBranch.Peek()
	sess.inspectStep = p.inspectStep.Peek()
	if sl.InputSource.Kind == core.InputShared {
		p.sharedInput = sess.input
		p.sharedFromSelection = sess.fromSelection
		p.sharedSource = sess.source
	}
}

func (p *panel) currentInputOfSlot(slotID string) string {
	if slotID == p.activeSlotID.Peek() {
		return p.input.Peek()
	}
	if sl, _, ok := p.slotByIDPeek(slotID); ok && sl.InputSource.Kind == core.InputShared {
		return p.sharedInput
	}
	if sess := p.sessions[slotID]; sess != nil {
		return sess.input
	}
	return ""
}

func (p *panel) latestOutputOfSlot(slotID string) string {
	if sess := p.sessions[slotID]; sess != nil && sess.lastOutputText != "" {
		return sess.lastOutputText
	}
	return ""
}

// loadSessionIntoActive projects sl's saved session and configured input source
// onto the panel's active UI signals. forceRefresh re-reads clipboard/upstream
// sources even if the same value was synced before.
func (p *panel) loadSessionIntoActive(sl core.PanelSlot, forceRefresh bool) {
	sess := p.sessionFor(sl)
	p.resetQRTransientState()
	p.style.Set(sess.style)
	p.custom.Set(sess.custom)
	p.template.Set(sess.template)
	p.activeBranch.Set(sess.activeBranch)
	p.inspectStep.Set(sess.inspectStep)
	if p.slotAllowsOCRSwap(sl, false) {
		oid := sess.ocrFlowID
		if oid == "" {
			oid = sl.FlowID
		}
		p.ocrFlowID.Set(oid)
		if name := flowNameByID(p.flows.Peek(), oid); name != "" {
			p.ocrFlowName.Set(name)
		}
	}
	switch sl.InputSource.Kind {
	case core.InputShared:
		p.input.Set(p.sharedInput)
		p.fromSelection.Set(p.sharedFromSelection)
		p.source = p.sharedSource
		p.lastImage = sess.lastImage
		p.lastOCRText = sess.lastOCRText
		p.sourceOpen.Set(sess.sourceOpen)
	case core.InputClipboard:
		if p.readClip != nil {
			clipText := strings.TrimSpace(normalizeLineBreaks(p.readClip()))
			if clipText != "" && (forceRefresh || clipText != sess.lastSyncedInput) {
				sess.lastSyncedInput = clipText
				sess.input = clipText
				sess.fromSelection = false
				sess.source = core.SourceContext{Origin: core.OriginManual}
				sess.sourceOpen = false
			}
		}
		p.input.Set(sess.input)
		p.fromSelection.Set(false)
		p.source = sess.source
		p.lastImage = nil
		p.lastOCRText = ""
		p.sourceOpen.Set(sess.sourceOpen)
	case core.InputSlotOutput:
		up := strings.TrimSpace(p.latestOutputOfSlot(sl.InputSource.FromSlotID))
		if up != "" && (forceRefresh || up != sess.lastSyncedInput) {
			sess.lastSyncedInput = up
			sess.input = up
			sess.fromSelection = false
			sess.source = core.SourceContext{Origin: core.OriginManual}
			sess.sourceOpen = false
		}
		p.input.Set(sess.input)
		p.fromSelection.Set(false)
		p.source = sess.source
		p.lastImage = nil
		p.lastOCRText = ""
		p.sourceOpen.Set(sess.sourceOpen)
	case core.InputSlotInput:
		up := strings.TrimSpace(p.currentInputOfSlot(sl.InputSource.FromSlotID))
		if up != "" && (forceRefresh || up != sess.lastSyncedInput) {
			sess.lastSyncedInput = up
			sess.input = up
			sess.fromSelection = false
			sess.source = core.SourceContext{Origin: core.OriginManual}
			sess.sourceOpen = false
		}
		p.input.Set(sess.input)
		p.fromSelection.Set(false)
		p.source = sess.source
		p.lastImage = nil
		p.lastOCRText = ""
		p.sourceOpen.Set(sess.sourceOpen)
	case core.InputScreenshot:
		p.input.Set(sess.input)
		p.fromSelection.Set(false)
		p.source = sess.source
		p.lastImage = sess.lastImage
		p.lastOCRText = sess.lastOCRText
		p.sourceOpen.Set(sess.sourceOpen)
	default: // InputIsolated, InputSelection
		p.input.Set(sess.input)
		p.fromSelection.Set(sess.fromSelection)
		p.source = sess.source
		p.lastImage = sess.lastImage
		p.lastOCRText = sess.lastOCRText
		p.sourceOpen.Set(sess.sourceOpen)
	}
}

// listShown reports whether the panel shows the flow/template list.
func (p *panel) listShown() bool {
	sl, ok := p.activeSlot()
	return ok && sl.Kind == core.SlotKindLibrary && p.template.Get() == ""
}

func (p *panel) listShownPeek() bool {
	sl, ok := p.activeSlotPeek()
	return ok && sl.Kind == core.SlotKindLibrary && p.template.Peek() == ""
}

func (p *panel) keyFor(slotID, flowID, target string, style int, custom, input string, usesRewrite bool) string {
	in := strings.TrimSpace(input)
	if len(in) > 256 {
		sum := sha256.Sum256([]byte(in))
		in = "sha256:" + hex.EncodeToString(sum[:])
	}
	if !usesRewrite {
		style = 0
		custom = ""
	}
	return slotID + "\x00" + flowID + "\x00" + target + "\x00" + strconv.Itoa(style) + "\x00" + custom + "\x00" + in
}

// key identifies the answer of the panel's current function: its slot, flow,
// parameters and input. Every combination keeps its own output, so switching
// tabs never regenerates.
func (p *panel) key() string {
	sl, ok := p.activeSlot()
	if !ok {
		return ""
	}
	fid := p.effectiveFlowID(sl, true)
	f, _ := flowByID(p.flows.Get(), fid)
	return p.keyFor(sl.ID, fid, p.target.Get(), p.style.Get(), p.custom.Get(), p.input.Get(), core.FlowUsesRuntimeRewriteStyle(f))
}

func (p *panel) keyPeek() string {
	sl, ok := p.activeSlotPeek()
	if !ok {
		return ""
	}
	fid := p.effectiveFlowID(sl, false)
	f, _ := flowByID(p.flows.Peek(), fid)
	return p.keyFor(sl.ID, fid, p.target.Peek(), p.style.Peek(), p.custom.Peek(), p.input.Peek(), core.FlowUsesRuntimeRewriteStyle(f))
}

// updateOutput rewrites the answer of key, copying the map and inner slices
// as signals of slices and maps ask.
func (p *panel) updateOutput(key string, f func(output) output) {
	p.outputs.Update(func(m map[string]output) map[string]output {
		n := make(map[string]output, len(m)+1)
		for k, v := range m {
			n[k] = v
		}
		n[key] = cloneOutput(f(cloneOutput(m[key])))
		return n
	})
}

func (p *panel) moveOutputKey(oldKey, newKey string) {
	if oldKey == newKey {
		return
	}
	if p.runKey.Peek() == oldKey {
		p.runKey.Set(newKey)
	}
	p.outputs.Update(func(m map[string]output) map[string]output {
		n := make(map[string]output, len(m)+1)
		for k, v := range m {
			n[k] = v
		}
		if o, ok := m[oldKey]; ok {
			n[newKey] = cloneOutput(o)
		}
		return n
	})
}

// outputHere is the answer of the current key, if one was generated.
func (p *panel) outputHere() (output, bool) {
	o, ok := p.outputs.Peek()[p.keyPeek()]
	return o, ok
}

func (p *panel) focus() {
	if p.listShownPeek() {
		if p.search != nil {
			p.search.Focus()
		}
	} else if p.field != nil {
		p.field.Focus()
	}
}

func (p *panel) slotAcceptsTextSelection(sl core.PanelSlot) bool {
	if sl.InputSource.Kind != core.InputShared && sl.InputSource.Kind != core.InputSelection {
		return false
	}
	if sl.Kind == core.SlotKindFlow && flowIsImage(p.flows.Peek(), sl.FlowID) {
		return false
	}
	return true
}

func (p *panel) findSlotForSelection() (core.PanelSlot, int, bool) {
	sls := p.slots.Peek()
	for i, sl := range sls {
		if sl.Kind == core.SlotKindFlow && p.slotAcceptsTextSelection(sl) {
			return sl, i, true
		}
	}
	for i, sl := range sls {
		if p.slotAcceptsTextSelection(sl) {
			return sl, i, true
		}
	}
	for i, sl := range sls {
		if sl.InputSource.Kind == core.InputShared || sl.InputSource.Kind == core.InputSelection {
			return sl, i, true
		}
	}
	return core.PanelSlot{}, -1, false
}

func (p *panel) findScreenshotSlot() (core.PanelSlot, int, bool) {
	sls := p.slots.Peek()
	fs := p.flows.Peek()
	if cur, ok := p.activeSlotPeek(); ok {
		if cur.InputSource.Kind == core.InputScreenshot || (cur.Kind == core.SlotKindFlow && flowIsImage(fs, cur.FlowID)) {
			_, idx, _ := p.slotByIDPeek(cur.ID)
			return cur, idx, true
		}
	}
	for i, sl := range sls {
		if sl.InputSource.Kind == core.InputScreenshot {
			return sl, i, true
		}
	}
	for i, sl := range sls {
		if sl.Kind == core.SlotKindFlow && flowIsImage(fs, sl.FlowID) {
			return sl, i, true
		}
	}
	return core.PanelSlot{}, -1, false
}

func flowIsImage(fs []core.Flow, id string) bool {
	f, ok := flowByID(fs, id)
	return ok && core.FlowIsImageInput(f)
}

func (p *panel) isSlotEmptyScreenshot(sl core.PanelSlot) bool {
	if sl.InputSource.Kind != core.InputScreenshot {
		return false
	}
	if sl.ID == p.activeSlotID.Peek() {
		return len(p.lastImage) == 0 && strings.TrimSpace(p.input.Peek()) == ""
	}
	sess := p.sessions[sl.ID]
	if sess == nil {
		return true
	}
	return len(sess.lastImage) == 0 && strings.TrimSpace(sess.input) == ""
}

// activateSlotState switches the panel's active slot to slotID, saving the
// outgoing slot's session and projecting the incoming slot's session & input.
func (p *panel) activateSlotState(slotID string, forceRefresh bool) (core.PanelSlot, bool) {
	if slotID != ephemeralSlotID && p.ephemeralFlowID.Peek() != "" {
		p.saveActiveSession()
		p.ephemeralFlowID.Set("")
		p.ephemeralKeys.Set("")
		if sl, idx, ok := p.slotByIDPeek(slotID); ok {
			p.activeSlotID.Set(sl.ID)
			p.mode.Set(idx)
			p.loadSessionIntoActive(sl, forceRefresh)
			p.copied.Set(false)
			p.err.Set("")
			p.status.Set("")
			p.focus()
			return sl, true
		}
	}
	sl, idx, ok := p.slotByIDPeek(slotID)
	if !ok {
		return core.PanelSlot{}, false
	}
	curID := p.activeSlotID.Peek()
	if curID == sl.ID {
		p.resetQRTransientState()
		if sl.Kind == core.SlotKindLibrary && p.template.Peek() != "" {
			p.template.Set("")
			p.query.Set("")
			if fs := p.flows.Peek(); len(fs) > 0 {
				p.chosen.Set(fs[0].ID)
			}
			p.saveActiveSession()
		} else if forceRefresh {
			p.loadSessionIntoActive(sl, true)
		}
		p.copied.Set(false)
		p.err.Set("")
		p.status.Set("")
		p.focus()
		return sl, true
	}
	p.saveActiveSession()
	p.activeSlotID.Set(sl.ID)
	p.mode.Set(idx)
	p.loadSessionIntoActive(sl, forceRefresh)
	if sl.Kind == core.SlotKindLibrary && p.template.Peek() == "" {
		p.query.Set("")
		if fs := p.flows.Peek(); len(fs) > 0 && p.chosen.Peek() == "" {
			p.chosen.Set(fs[0].ID)
		}
	}
	p.copied.Set(false)
	p.err.Set("")
	p.status.Set("")
	p.focus()
	return sl, true
}

// setMode switches to slot index m without triggering auto-capture or LLM runs.
func (p *panel) setMode(m int) {
	sls := p.slots.Peek()
	if m < 0 || m >= len(sls) {
		return
	}
	p.activateSlotState(sls[m].ID, false)
}

// loadSelection puts text in the appropriate selection-accepting slot(s)
// without disturbing isolated or screenshot slots.
func (p *panel) loadSelection(text string, fromSelection bool) {
	if fromSelection {
		p.axMissing.Set(false)
		p.sharedInput = text
		p.sharedFromSelection = true
		p.sharedSource = p.source
		for _, sl := range p.slots.Peek() {
			if sl.InputSource.Kind == core.InputSelection {
				sess := p.sessionFor(sl)
				sess.input = text
				sess.fromSelection = true
				sess.source = p.source
				sess.sourceOpen = false
			}
		}
		cur, ok := p.activeSlotPeek()
		needsSwitch := !ok ||
			!p.slotAcceptsTextSelection(cur) ||
			(cur.Kind == core.SlotKindLibrary && p.template.Peek() == "")
		if needsSwitch {
			if target, _, found := p.findSlotForSelection(); found && target.ID != cur.ID {
				p.activateSlotState(target.ID, false)
			}
		}
	}
	p.input.Set(text)
	p.fromSelection.Set(fromSelection)
	p.err.Set("")
	p.sourceOpen.Set(false)
	p.saveActiveSession()
}

// startOCR shows the panel recognizing a screenshot inside slotID.
func (p *panel) startOCRForSlot(slotID string) {
	if slotID != "" {
		p.activateSlotState(slotID, false)
	}
	p.input.Set("")
	p.fromSelection.Set(false)
	p.runKey.Set(p.keyPeek())
	p.busy.Set(true)
	p.status.Set(locales.PanelStatusRecognizing())
	p.saveActiveSession()
}

// selectSlot switches to slotID when clicking its top-bar capsule. Clicking an
// already-active screenshot tab keeps the current capture instead of freezing
// the screen unexpectedly.
func (a *app) selectSlot(slotID string) {
	a.activateSlot(slotID, true, false)
}

// selectSlotByShortcut switches to slotID via Cmd+<digit>. Repeating Cmd+<digit>
// on an already-active screenshot slot immediately triggers a fresh capture.
func (a *app) selectSlotByShortcut(slotID string) {
	a.activateSlot(slotID, true, true)
}

func (a *app) dismissEphemeral() {
	a.panel.clearEphemeral()
	a.panel.focus()
}

func (a *app) pinEphemeralFlow() {
	p := a.panel
	fid := p.ephemeralFlowID.Peek()
	if fid == "" {
		return
	}
	if pinned, ok := p.findPinnedSlotForFlow(fid); ok {
		a.activateSlot(pinned.ID, false, false)
		return
	}
	cfg := a.config()
	if len(cfg.PanelSlots) >= core.MaxPanelSlotsCap {
		p.err.Set(locales.PanelPinTopBarFull())
		return
	}
	isImg := flowIsImage(p.flows.Peek(), fid)
	inKind := core.InputShared
	if isImg {
		inKind = core.InputScreenshot
	}
	newID := "slot.pin." + fid
	for slices.ContainsFunc(cfg.PanelSlots, func(existing core.PanelSlot) bool { return existing.ID == newID }) {
		newID += ".1"
	}
	newSlot := core.PanelSlot{
		ID:           newID,
		Kind:         core.SlotKindFlow,
		FlowID:       fid,
		InputSource:  core.SlotInputSource{Kind: inKind},
		AllowOCRSwap: isImg,
	}
	p.saveActiveSession()
	oldKey := p.keyPeek()
	if epSess := p.sessions[ephemeralSlotID]; epSess != nil {
		cp := *epSess
		cp.lastImage = append([]byte(nil), epSess.lastImage...)
		p.sessions[newID] = &cp
	}
	nextSlots, insertedIdx := core.InsertPinnedPanelSlot(cfg.PanelSlots, newSlot)
	if err := a.kernel.SetPanelSlots(nextSlots); err != nil {
		p.err.Set(err.Error())
		return
	}
	p.slots.Set(nextSlots)
	f, _ := flowByID(p.flows.Peek(), fid)
	newKey := p.keyFor(newID, fid, p.target.Peek(), p.style.Peek(), p.custom.Peek(), p.input.Peek(), core.FlowUsesRuntimeRewriteStyle(f))
	p.moveOutputKey(oldKey, newKey)
	p.ephemeralFlowID.Set("")
	p.ephemeralKeys.Set("")
	p.activeSlotID.Set(newID)
	if idx := slices.IndexFunc(p.slots.Peek(), func(sl core.PanelSlot) bool { return sl.ID == newID }); idx >= 0 {
		p.mode.Set(idx)
	} else {
		p.mode.Set(insertedIdx)
	}
	p.loadSessionIntoActive(newSlot, false)
	p.err.Set("")
	p.focus()
}

func (a *app) activateSlot(slotID string, triggerCaptureIfEmpty, recaptureIfActive bool) {
	p := a.panel
	sl, _, ok := p.slotByIDPeek(slotID)
	if !ok {
		return
	}
	wasHistory := p.historyOpen.Peek()
	if wasHistory {
		p.historyOpen.Set(false)
	}
	isShot := sl.InputSource.Kind == core.InputScreenshot || (sl.Kind == core.SlotKindFlow && flowIsImage(p.flows.Peek(), sl.FlowID))
	if sl.ID == p.activeSlotID.Peek() && p.ephemeralFlowID.Peek() == "" {
		if sl.Kind == core.SlotKindLibrary && p.template.Peek() != "" {
			p.activateSlotState(sl.ID, false)
			return
		}
		if isShot && recaptureIfActive && !wasHistory {
			a.startCaptureForSlot(sl.ID, "")
		}
		return
	}
	if isShot && p.isSlotEmptyScreenshot(sl) && triggerCaptureIfEmpty {
		a.startCaptureForSlot(sl.ID, "")
		return
	}
	sl, ok = p.activateSlotState(sl.ID, false)
	if !ok {
		return
	}
	if sl.Kind == core.SlotKindFlow && !isShot {
		a.runIfInput()
	}
}

func (a *app) refreshActiveSlotSource() {
	p := a.panel
	sl, ok := p.activeSlotPeek()
	if !ok {
		return
	}
	p.loadSessionIntoActive(sl, true)
	p.err.Set("")
	if sl.Kind == core.SlotKindFlow {
		a.runIfInput()
	}
}

// selectMode switches to slot index m as its capsule does.
func (a *app) selectMode(m int) {
	sls := a.panel.slots.Peek()
	if m < 0 || m >= len(sls) {
		return
	}
	a.selectSlot(sls[m].ID)
}

// runIfInput generates on looking at a function whose answer for the
// input was never made: the input flows into it once. Answers it made
// before are simply shown — regenerating is the user's call (⌘R or ↵),
// as every run spends the model.
func (a *app) runIfInput() {
	p := a.panel
	if strings.TrimSpace(p.input.Peek()) == "" {
		return
	}
	if _, ok := p.outputHere(); ok {
		return
	}
	a.run()
}

func (a *app) cycleMode(by int) {
	p := a.panel
	sls := p.slots.Peek()
	n := len(sls)
	if n <= 1 {
		return
	}
	cur := p.mode.Peek()
	for step := 1; step <= n; step++ {
		next := (cur + by*step%n + n) % n
		sl := sls[next]
		// Tab never surprises the user by launching screencapture on an empty
		// screenshot slot, but smoothly lands on one that already has results.
		if p.isSlotEmptyScreenshot(sl) {
			continue
		}
		a.activateSlot(sl.ID, false, false)
		return
	}
}

func (a *app) chooseStyle(i int) {
	a.panel.style.Set(i)
	// Styles are dials one flips through: unlike mode tabs, picking one
	// never generates by itself — ⌘R or ↵ does. An answer made for it
	// before simply shows.
}

// useTemplate shows flow/template id's answer for the input, generating it
// when the input never flowed through it. Image-input flows capture when the
// target screenshot slot holds no screenshot yet.
func (a *app) useTemplate(id string) {
	p := a.panel
	fs := p.flows.Peek()
	if f, ok := flowByID(fs, id); ok && f.Input == core.MediaImage {
		targetID := ""
		if sl, _, found := p.findScreenshotSlot(); found {
			targetID = sl.ID
		} else if cur, ok := p.activeSlotPeek(); ok {
			targetID = cur.ID
		}
		var heldImg []byte
		if targetID == p.activeSlotID.Peek() {
			heldImg = p.lastImage
		} else if sess := p.sessions[targetID]; sess != nil {
			heldImg = sess.lastImage
		}
		if len(heldImg) == 0 {
			a.startCaptureForSlot(targetID, id)
			return
		}
		p.activateSlotState(targetID, false)
		p.ocrFlowID.Set(id)
		if f.Name != "" {
			p.ocrFlowName.Set(f.Name)
		}
		p.saveActiveSession()
		a.runCaptureFlowForSlot(targetID, id, heldImg)
		return
	}
	// Prefer a library slot when one exists; otherwise open the flow in the active slot.
	if cur, ok := p.activeSlotPeek(); !ok || cur.Kind != core.SlotKindLibrary {
		for _, sl := range p.slots.Peek() {
			if sl.Kind == core.SlotKindLibrary {
				p.activateSlotState(sl.ID, false)
				break
			}
		}
	}
	p.template.Set(id)
	p.activeBranch.Set(0)
	p.inspectStep.Set("")
	p.privacyDrawerOpen.Set(false)
	p.privacyShowMasked.Set(false)
	p.privacyAllowToast.Set("")
	p.resetQRTransientState()
	p.err.Set("")
	p.saveActiveSession()
	p.focus()
	a.runIfInput()
}

func (a *app) stepBranch(delta int) {
	p := a.panel
	o := p.outputs.Peek()[p.keyPeek()]
	if len(o.branches) <= 1 {
		return
	}
	n := len(o.branches)
	cur := min(max(p.activeBranch.Peek(), 0), n-1)
	p.activeBranch.Set((cur + delta + n) % n)
}

func (a *app) stepBranchIfNoEditor(delta int) {
	p := a.panel
	if p.listShownPeek() {
		return
	}
	if p.sourceOpen.Peek() {
		return
	}
	if f, ok := p.activeFlowPeek(); ok && core.FlowUsesRuntimeRewriteStyle(f) && p.style.Peek() == len(rewriteStyles) {
		return
	}
	a.stepBranch(delta)
}

func (a *app) panelView() {
	p := a.panel
	c := ui.Current()
	p.uiCtx = c
	ui.OnCleanup(func() {
		if p.uiCtx == c {
			p.uiCtx = nil
		}
	})
	p.motionEpoch = c.Now()
	p.post, p.clip, p.openURL = c.Post, c.Clipboard(), c.OpenURL
	p.readClip = func() string {
		if t := p.clip.Text(); t != "" {
			return t
		}
		if a.clip != nil {
			return a.clip.ReadText()
		}
		return ""
	}
	applyConfigTheme(a.config())
	vibrant := c.Vibrancy()
	p.glassActive = func() bool {
		return vibrant.Get() && !c.Preferences().ReduceTransparency
	}
	c.Root().Style(s.Dynamic(func() s.Attr {
		return panelGlassRootStyleForMaterial(runtime.GOOS, vibrant.Get(), c.Preferences().ReduceTransparency, c.NativeGlassSupported(), p.glassMaterial.Get(), p.glassFrost.Get())
	}))
	p.result = ui.NewMemo(func() string {
		o := p.outputs.Get()[p.key()]
		if len(o.branches) > 1 {
			idx := min(max(p.activeBranch.Get(), 0), len(o.branches)-1)
			if o.branches[idx].text != "" {
				return o.branches[idx].text
			}
		}
		return o.text
	})
	p.hereBusy = ui.NewMemo(func() bool {
		return p.busy.Get() && p.runKey.Get() == p.key()
	})
	p.hereStopped = ui.NewMemo(func() bool {
		return !p.hereBusy.Get() && p.outputs.Get()[p.key()].stopped
	})
	p.resultLabel = ui.NewMemo(func() string { return p.outputs.Get()[p.key()].label })
	p.maskedCount = ui.NewMemo(func() int { return p.outputs.Get()[p.key()].maskedCount })
	p.maskedItems = ui.NewMemoFunc(func() []core.PrivacyMaskItem { return p.outputs.Get()[p.key()].maskedItems }, privacyItemsEqual)
	p.maskedInput = ui.NewMemo(func() string { return p.outputs.Get()[p.key()].maskedInput })
	p.sentImageToAI = ui.NewMemo(func() bool { return p.outputs.Get()[p.key()].sentImageToAI })
	p.codes = ui.NewMemoFunc(func() []core.Barcode { return p.outputs.Get()[p.key()].codes }, barcodesEqual)
	p.qrShortCircuited = ui.NewMemo(func() bool { return p.outputs.Get()[p.key()].qrShortCircuited })
	p.stepIDs = ui.NewMemoFunc(func() []string {
		o := p.outputs.Get()[p.key()]
		if len(o.steps) <= 1 {
			return nil
		}
		// Only show the step progress strip when the flow has multiple stages;
		// a single-stage parallel flow already has its dedicated branch bar.
		multiStage := false
		for _, st := range o.steps[1:] {
			if st.stageIndex != o.steps[0].stageIndex {
				multiStage = true
				break
			}
		}
		if !multiStage {
			return nil
		}
		ids := make([]string, len(o.steps))
		for i, st := range o.steps {
			ids[i] = st.id
		}
		return ids
	}, slices.Equal)
	p.branchIDs = ui.NewMemoFunc(func() []string {
		o := p.outputs.Get()[p.key()]
		if len(o.branches) <= 1 {
			return nil
		}
		ids := make([]string, len(o.branches))
		for i, b := range o.branches {
			ids[i] = b.id
		}
		return ids
	}, slices.Equal)
	p.shown = ui.NewMemoFunc(func() []core.Flow { return filterFlows(p.flows.Get(), p.query.Get()) }, flowsEqual)
	ui.WatchFunc(p.shown.Get, func(fs, _ []core.Flow) {
		if !slices.ContainsFunc(fs, func(f core.Flow) bool { return f.ID == p.chosen.Peek() }) {
			if len(fs) > 0 {
				p.chosen.Set(fs[0].ID)
			} else {
				p.chosen.Set("")
			}
		}
	}, flowsEqual)

	ui.Watch(p.result.Get, func(r, prev string) {
		a.syncCopyMenuItem()
	})
	ui.WatchFunc(p.codes.Get, func(_, _ []core.Barcode) {
		a.syncCopyMenuItem()
	}, barcodesEqual)
	ui.Watch(p.key, func(_, _ string) {
		p.resetQRTransientState()
	})
	m := &panelHeightMeasure{
		splitHeadH:   map[string]float32{},
		splitBranchH: map[string]float32{},
	}
	p.measure = m
	workingPeek := func() bool {
		if p.result.Peek() != "" || p.hereBusy.Peek() || len(p.codes.Peek()) > 0 {
			return true
		}
		o := p.outputs.Peek()[p.keyPeek()]
		return len(o.steps) > 0 || len(o.branches) > 0
	}
	p.syncHeight = func() {
		st := panelHeightState{
			historyOpen:    p.historyOpen.Peek(),
			listShown:      p.listShownPeek(),
			working:        workingPeek(),
			pureQR:         (p.qrShortCircuited.Peek() || p.qrInspectOverlay.Peek()) && len(p.codes.Peek()) > 0,
			branchIDs:      p.branchIDs.Peek(),
			parallelLayout: p.parallelLayout.Peek(),
		}
		if h, ok := computeDesiredPanelHeight(st, m); ok {
			a.applyPanelHeight(h)
		}
	}
	a.applyPanelHeight(panelHeightCompact)
	ui.Effect(func() {
		_ = p.historyOpen.Get()
		_ = p.listShown()
		_ = p.result.Get()
		_ = p.hereBusy.Get()
		_ = p.outputs.Get()[p.key()]
		_ = p.branchIDs.Get()
		_ = p.parallelLayout.Get()
		_ = p.codes.Get()
		_ = p.qrShortCircuited.Get()
		_ = p.qrInspectOverlay.Get()
		p.syncHeight()
	})
	ui.Shortcut(0, ui.KeyEscape, a.escape)
	ui.Shortcut(0, ui.KeyEnter, func() {
		if c.FocusInOverlay() || c.PopoverMenuOpen() {
			return
		}
		if p.historyOpen.Peek() || p.listShownPeek() || p.busy.Peek() {
			return
		}
		if !p.sourceOpen.Peek() && (p.qrShortCircuited.Peek() || p.qrInspectOverlay.Peek()) && len(p.codes.Peek()) > 0 {
			a.handleQRPrimaryAction()
			return
		}
		if strings.TrimSpace(p.input.Peek()) == "" && len(p.lastImage) == 0 {
			return
		}
		a.regenerate()
	})
	ui.Shortcut(ui.Cmd, ui.KeyComma, func() { a.openSettings(tabGeneral, "") })
	ui.Shortcut(ui.Cmd, ui.KeyP, a.togglePanelPin)
	ui.Shortcut(ui.Cmd, ui.KeyS, a.toggleSpeakResult)
	ui.Shortcut(ui.Cmd|ui.Shift, ui.KeyS, a.toggleSpeakSource)
	ui.Shortcut(ui.Cmd, ui.KeyY, a.toggleQuickHistory)
	ui.Shortcut(ui.Cmd|ui.Shift, ui.KeyY, func() {
		if a.openHistory != nil {
			a.openHistory()
		}
	})
	ui.Shortcut(ui.Cmd, ui.KeyR, a.regenerate)
	ui.Shortcut(ui.Cmd, ui.KeyC, func() {
		a.smartCopy()
	})
	ui.Shortcut(ui.Cmd, ui.KeyEnter, a.replaceSource)
	ui.Shortcut(ui.Cmd|ui.Shift, ui.KeyC, a.copySource)
	ui.Shortcut(ui.Cmd, ui.KeyQ, mygo.App.Quit)
	ui.Shortcut(ui.Alt, ui.KeyLeft, func() { a.stepBranch(-1) })
	ui.Shortcut(ui.Alt, ui.KeyRight, func() { a.stepBranch(1) })
	ui.Shortcut(0, ui.KeyLeft, func() { a.stepBranchIfNoEditor(-1) })
	ui.Shortcut(0, ui.KeyRight, func() { a.stepBranchIfNoEditor(1) })
	for i, k := range []ui.Key{ui.Key1, ui.Key2, ui.Key3, ui.Key4, ui.Key5, ui.Key6, ui.Key7, ui.Key8, ui.Key9} {
		i := i
		ui.Shortcut(ui.Cmd, k, func() {
			if sls := p.slots.Peek(); i < len(sls) {
				a.selectSlotByShortcut(sls[i].ID)
			}
		})
	}
	for i, k := range []ui.Key{ui.Key1, ui.Key2, ui.Key3, ui.Key4, ui.Key5, ui.Key6, ui.Key7, ui.Key8, ui.Key9} {
		i := i
		ui.Shortcut(ui.Alt, k, func() {
			if fs := p.flows.Peek(); i < len(fs) {
				a.useTemplate(fs[i].ID)
			}
		})
	}

	ui.Watch(p.historyQuery.Get, func(_, _ string) {
		if p.historyOpen.Peek() {
			a.refreshQuickHistory()
		}
	})
	ui.Watch(p.historyFilter.Get, func(_, _ string) {
		if p.historyOpen.Peek() {
			a.refreshQuickHistory()
		}
	})
	unsubHist := a.kernel.SubscribeHistory(func() {
		a.onPanel(func() {
			if p.historyOpen.Peek() {
				a.refreshQuickHistory()
			}
		})
	})
	ui.OnCleanup(unsubHist)

	var rootEl ui.Element
	ui.Column().Ref(&rootEl).Style(page).DragWindow().OnWindowDoubleClick(func() {}).OnKey(func(k ui.KeyEvent) bool {
		// In MyGo v1.0.0-beta.11+, window-level Alt+digit shortcuts yield to focused text
		// fields on macOS (Option+digit types symbols). Intercept Alt+1..9 on the panel
		// root so quick flow execution works from the always-focused panel input/search.
		if k.Mods == ui.Alt && k.Key >= ui.Key1 && k.Key <= ui.Key9 {
			if fs := p.flows.Peek(); int(k.Key-ui.Key1) < len(fs) {
				a.useTemplate(fs[int(k.Key-ui.Key1)].ID)
				return true
			}
		}
		return false
	}).Children(func() {
		a.headerView()
		ui.Show(p.historyOpen, a.quickHistoryView, func() {
			var topBarsEl, dividerEl ui.Element
			ui.Column().Ref(&topBarsEl).Style(s.Width(s.Fill), s.NoShrink(true)).Children(func() {
				a.ephemeralContextStrip()
				ui.Show(func() bool {
					if p.listShown() {
						return false
					}
					f, ok := p.activeFlow()
					return ok && core.FlowUsesRuntimeRewriteStyle(f)
				}, a.stylesView)
				ui.Show(func() bool {
					if p.listShown() || p.ephemeralFlowID.Get() != "" {
						return false
					}
					sl, ok := p.activeSlot()
					if !ok {
						return false
					}
					if sl.InputSource.Kind == core.InputScreenshot {
						return true
					}
					f, ok := p.activeFlow()
					return ok && core.FlowIsImageInput(f)
				}, a.ocrControlsView)
			})
			topBarsSize := topBarsEl.Size()
			ui.Effect(func() {
				m.topBarsH = topBarsSize.Get().Height
				p.syncHeight()
			})
			ui.OnCleanup(func() { m.topBarsH = 0 })

			ui.Show(p.listShown, a.templateListView, a.workView)
			ui.Divider().Ref(&dividerEl).Style(s.NoShrink(true))
			attachSilkRailOver(dividerEl, func() bool {
				return computePanelRailPlacement(p.busy.Get(), p.hereBusy.Get(), p.listShown(), len(p.branchIDs.Get()), p.parallelLayout.Get()).Footer
			}, func(r ui.Rect) ui.Rect {
				return ui.Rect{X: r.X + 14, Y: r.Y, W: max(r.W-28, 0), H: max(r.H, 1.5)}
			}, 0.32, true, p.motionEpoch, p.motionStyle.Get)
			dividerSize := dividerEl.Size()
			ui.Effect(func() {
				m.dividerH = dividerSize.Get().Height
				p.syncHeight()
			})
			ui.OnCleanup(func() { m.dividerH = 0 })
			a.footerView()
		})
	})
	attachSilkRailOver(rootEl, func() bool {
		return computePanelRailPlacement(p.busy.Get(), p.hereBusy.Get(), p.listShown(), len(p.branchIDs.Get()), p.parallelLayout.Get()).Top
	}, func(r ui.Rect) ui.Rect {
		return ui.Rect{X: r.X + 16, Y: r.Y, W: max(r.W-32, 0), H: 2}
	}, 0.34, false, p.motionEpoch, p.motionStyle.Get)
}

func scrollOverflowStrength(x, maxX float32) (left, right float32) {
	const (
		eps  = 1.0
		ramp = 15.0
	)
	if maxX <= eps {
		return 0, 0
	}
	edgeStrength := func(dist float32) float32 {
		if dist <= eps {
			return 0
		}
		return 0.45 + 0.55*min((dist-eps)/ramp, 1)
	}
	return edgeStrength(x), edgeStrength(maxX - x)
}

func compactTargetLangLabel(lang string) string {
	switch lang {
	case "简体中文":
		return "简中"
	case "繁體中文":
		return "繁中"
	case "English":
		return "EN"
	case "日本語":
		return "JA"
	case "한국어":
		return "KO"
	case "Français":
		return "FR"
	case "Deutsch":
		return "DE"
	case "Español":
		return "ES"
	default:
		return lang
	}
}

func targetLangPicker(p *panel) {
	sel := ui.SelectBase(p.target)
	sel.Trigger.Label(locales.PanelTargetLang).Value(p.target).Tooltip(p.target).Style(s.Dynamic(func() s.Attr {
		r := float32(core.NormalizeCornerRadius(p.cornerRadius.Get()))
		if p.glassActive != nil && p.glassActive() {
			sa, ba := panelGlassAlphasForMaterial(runtime.GOOS, p.glassMaterial.Get(), p.glassFrost.Get())
			return s.Of(langTrigger, s.Radius(r), s.Background(s.Palette.Surface.Alpha(sa)), s.BorderColor(s.Palette.Border.Alpha(ba)))
		}
		return s.Of(langTrigger, s.Radius(r))
	})).Children(func() {
		ui.Text(func() string {
			return compactTargetLangLabel(p.target.Get())
		}).Style(s.SingleLine(true), s.MaxWidth(64))
		ui.Icon(iconChevronDown).Style(s.Width(11), s.Height(11), s.TextColor(s.Palette.TextMuted), s.NoShrink(true))
	})
	sel.Popup(func(popup ui.Element) {
		popup.Style(langMenu)
		for _, opt := range p.targetLangs.Peek() {
			o := opt
			sel.Item(o).Label(o).Style(langOption).Children(func() {
				ui.Text(func() string {
					if p.target.Get() == o {
						return "✓"
					}
					return ""
				}).Style(s.Width(12), s.NoShrink(true))
				ui.Text(o).Style(s.NoWrap(true))
			})
		}
	})
}

func paintHorizontalScrollShadow(pt *ui.Painter, r ui.Rect, leftAlpha, rightAlpha float32) {
	shadowW := min(float32(16), r.W/5)
	shadowY := r.Y + 2
	shadowH := max(r.H-4, 0)
	if r.W <= 2 || shadowH <= 0 {
		return
	}
	paintEdge := func(xEdge, xShadow, angle, alpha float32) {
		pt.FillGradient(
			ui.Rect{X: xShadow, Y: shadowY, W: shadowW, H: shadowH},
			ui.LinearGradient{
				Angle: angle,
				Stops: []ui.GradientStop{
					{Color: scrollEdgeShadowStrong.Alpha(alpha), At: 0},
					{Color: scrollEdgeShadowMid.Alpha(alpha), At: 0.35},
					{Color: scrollEdgeShadowMid.Alpha(0), At: 1},
				},
			},
			0,
		)
		pt.FillGradient(
			ui.Rect{X: xEdge, Y: shadowY, W: 1, H: shadowH},
			ui.LinearGradient{
				Angle: 180,
				Stops: []ui.GradientStop{
					{Color: scrollEdgeSeam.Alpha(0), At: 0},
					{Color: scrollEdgeSeam.Alpha(alpha), At: 0.2},
					{Color: scrollEdgeSeam.Alpha(alpha), At: 0.8},
					{Color: scrollEdgeSeam.Alpha(0), At: 1},
				},
			},
			0,
		)
	}
	if leftAlpha > 0 {
		paintEdge(r.X, r.X, 90, leftAlpha)
	}
	if rightAlpha > 0 {
		paintEdge(r.X+r.W-1, r.X+r.W-shadowW, 270, rightAlpha)
	}
}

func applyScrollEdgeMask(el ui.Element, width, leftAlpha, rightAlpha float32) {
	if leftAlpha <= 0 && rightAlpha <= 0 {
		el.Mask()
		return
	}
	w := width
	if w < 40 {
		w = 240
	}
	leftFrac := min(float32(18)/w, 0.14) * leftAlpha
	rightFrac := min(float32(18)/w, 0.14) * rightAlpha
	solid := s.RGB(0, 0, 0)
	stops := make([]ui.GradientStop, 0, 4)
	stops = append(stops, ui.GradientStop{Color: solid.Alpha(1 - 0.78*leftAlpha), At: 0})
	if leftFrac > 0 {
		stops = append(stops, ui.GradientStop{Color: solid, At: leftFrac})
	}
	if rightFrac > 0 {
		stops = append(stops, ui.GradientStop{Color: solid, At: 1 - rightFrac})
	}
	stops = append(stops, ui.GradientStop{Color: solid.Alpha(1 - 0.78*rightAlpha), At: 1})
	el.Mask(ui.Mask{Image: ui.LinearGradient{Angle: 90, Stops: stops}})
}

func (a *app) headerView() {
	p := a.panel
	c := ui.Current()
	slotByKey := func(id string) (core.PanelSlot, int, bool) {
		for i, sl := range p.slots.Get() {
			if sl.ID == id {
				return sl, i, true
			}
		}
		return core.PanelSlot{}, -1, false
	}
	var headerEl, slotWrapEl, slotStripEl ui.Element
	var curX, curMaxX, leftFade, rightFade float32
	ui.Row().Ref(&headerEl).Style(header).DragWindow().OnWindowDoubleClick(a.resetPanelPosition).Children(func() {
		ui.Icon(iconBrandMark).Style(s.Width(20), s.Height(20), s.TextColor(s.Palette.Accent), s.NoShrink(true), s.Margin(0, 4, 0, 0))
		// Horizontally scrollable functional slot strip so 1..9 slots never
		// push right-hand controls (target language & Settings) off-screen.
		ui.Row().Ref(&slotWrapEl).Style(s.Grow(1), s.Width(0), s.Align(s.Center)).DrawOver(func(pt *ui.Painter, r ui.Rect) {
			paintHorizontalScrollShadow(pt, r, leftFade, rightFade)
		}).Children(func() {
			ui.Row().Ref(&slotStripEl).TrackScroll(p.slotScroll).Style(
				s.Direction(s.Horizontal), s.Width(s.Fill), s.Gap(6), s.Align(s.Center), s.Overflow(s.ScrollX),
			).Scrollbars(false).OnScroll(func(ev ui.ScrollEvent) bool {
				absDY, absDX := ev.DY, ev.DX
				if absDY < 0 {
					absDY = -absDY
				}
				if absDX < 0 {
					absDX = -absDX
				}
				if absDY > absDX && curMaxX > 0.5 {
					next := max(0, min(curX+ev.DY, curMaxX))
					if next != curX {
						curX = next
						p.slotScroll.ScrollTo(next, 0)
						return true
					}
				}
				return false
			}).Children(func() {
				// Ephemeral shortcut tab (Option 1A) appears FIRST so it is always
				// visible even when the user has 7–9 pinned tabs.
				ui.Show(func() bool { return p.ephemeralFlowID.Get() != "" }, func() {
					ui.Row().Style(ephemeralPill).Children(func() {
						ui.Icon(iconZap).Style(s.Width(13), s.Height(13), s.TextColor(s.Palette.Accent), s.NoShrink(true))
						ui.Text(func() string {
							return flowNameByID(p.flows.Get(), p.ephemeralFlowID.Get())
						}).Style(s.FontSize(13), s.FontWeight(s.Bold), s.TextColor(s.Palette.Accent), s.SingleLine(true), s.MaxWidth(140), s.NoShrink(true))
						ui.Show(func() bool { return p.ephemeralKeys.Get() != "" }, func() {
							ui.Text(p.ephemeralKeys).Style(ephemeralKeyPill)
						})
						ui.Button("").Label(locales.PanelEphemeralDismiss).Style(ephemeralClose).Children(func() {
							ui.Icon(iconClose).Style(s.Width(12), s.Height(12))
						}).OnClick(a.dismissEphemeral)
					})
					ui.Box().Style(s.Width(1), s.Height(16), s.Background(s.Palette.Border), s.NoShrink(true))
				})
				ui.For(p.slots, func(sl core.PanelSlot) string { return sl.ID }, func(sl core.PanelSlot) {
					slotID := sl.ID
					labelFn := func() string {
						cur, _, ok := slotByKey(slotID)
						if !ok {
							return slotDisplayName(sl, p.flows.Get())
						}
						return slotDisplayName(cur, p.flows.Get())
					}
					ui.Button("").Label(labelFn).Style(s.Dynamic(func() s.Attr {
						held := cmdHeld(c)
						active := p.ephemeralFlowID.Get() == "" && p.activeSlotID.Get() == slotID
						if active {
							if held {
								return capsuleOnCompact
							}
							return capsuleOn
						}
						if held {
							return capsuleCompact
						}
						return capsule
					})).Children(func() {
						ui.Text(labelFn).Style(s.NoWrap(true), s.MaxLines(1))
						ui.Show(func() bool {
							if !cmdHeld(c) {
								return false
							}
							_, idx, ok := slotByKey(slotID)
							return ok && idx >= 0 && idx < 9
						}, func() {
							ui.Text(func() string {
								_, idx, ok := slotByKey(slotID)
								if !ok || idx < 0 || idx >= 9 {
									return ""
								}
								return ui.ShortcutText(ui.Cmd, ui.Key1+ui.Key(idx))
							}).Style(s.Dynamic(func() s.Attr {
								if p.ephemeralFlowID.Get() == "" && p.activeSlotID.Get() == slotID {
									return kbdBadgeOnAccent
								}
								return kbdBadge
							}))
						})
					}).OnClick(func() { a.selectSlot(slotID) })
				})
			})
		})
		ui.Show(func() bool {
			sl, ok := p.activeSlot()
			if !ok {
				return false
			}
			if sl.Kind == core.SlotKindLibrary {
				return true
			}
			f, ok := p.activeFlow()
			return ok && core.FlowUsesRuntimeTargetLang(f)
		}, func() {
			targetLangPicker(p)
		})
		ui.Button("").Label(locales.PanelHistoryBtn).Tooltip(locales.PanelHistoryBtn).Style(s.Dynamic(func() s.Attr {
			if p.historyOpen.Get() {
				return s.Of(settingsGhostBtn, s.Background(s.Palette.Accent.Alpha(0.14)), s.BorderColor(s.Palette.Accent.Alpha(0.45)), s.BorderWidth(1), s.TextColor(s.Palette.Accent))
			}
			return settingsGhostBtn
		})).Children(func() {
			btnIcon(iconHistory)
			ui.Show(func() bool { return p.historyOpen.Get() || cmdHeld(c) }, func() {
				ui.Text(ui.ShortcutText(ui.Cmd, ui.KeyY)).Style(kbdBadge)
			})
		}).OnClick(a.toggleQuickHistory)
		ui.Button("").Label(func() string {
			if p.pinned.Get() {
				return locales.PanelUnpin(ui.ShortcutText(ui.Cmd, ui.KeyP))
			}
			return locales.PanelPin(ui.ShortcutText(ui.Cmd, ui.KeyP))
		}).Tooltip(func() string {
			if p.pinned.Get() {
				return locales.PanelUnpin(ui.ShortcutText(ui.Cmd, ui.KeyP))
			}
			return locales.PanelPin(ui.ShortcutText(ui.Cmd, ui.KeyP))
		}).Style(s.Dynamic(func() s.Attr {
			if p.pinned.Get() {
				return s.Of(settingsGhostBtn, s.Background(s.Palette.Accent.Alpha(0.14)), s.BorderColor(s.Palette.Accent.Alpha(0.45)), s.BorderWidth(1), s.TextColor(s.Palette.Accent))
			}
			return settingsGhostBtn
		})).Children(func() {
			btnIcon(iconPin)
			ui.Show(func() bool { return cmdHeld(c) }, func() {
				ui.Text(ui.ShortcutText(ui.Cmd, ui.KeyP)).Style(kbdBadge)
			})
		}).OnClick(a.togglePanelPin)
		ui.Button("").Label(locales.PanelSettings).Tooltip(locales.PanelSettings).Style(settingsGhostBtn).Children(func() {
			btnIcon(iconSettings)
			ui.Show(func() bool { return cmdHeld(c) }, func() {
				ui.Text(ui.ShortcutText(ui.Cmd, ui.KeyComma)).Style(kbdBadge)
			})
		}).OnClick(func() { a.openSettings(tabGeneral, "") })
	})
	p.headerEl = headerEl
	p.slotStripEl = slotStripEl
	if p.measure != nil {
		headerSize := headerEl.Size()
		ui.Effect(func() {
			p.measure.headerH = headerSize.Get().Height
			p.syncHeight()
		})
		ui.OnCleanup(func() { p.measure.headerH = 0 })
	}
	stripSize := slotStripEl.Size()
	var maskWidth float32
	ui.Effect(func() {
		x, maxX := p.slotScroll.X(), p.slotScroll.MaxX()
		w := stripSize.Get().Width
		curX, curMaxX = x, maxX
		l, r := scrollOverflowStrength(x, maxX)
		if l != leftFade || r != rightFade || (w != maskWidth && (l > 0 || r > 0)) {
			leftFade, rightFade, maskWidth = l, r, w
			applyScrollEdgeMask(slotStripEl, w, l, r)
			slotWrapEl.Repaint()
		}
	})
	ui.Watch(p.target.Get, func(t, prev string) {
		if t != a.config().TargetLang {
			_ = a.workspace().SetTargetLang(t)
		}
		// Languages are dials like the rewrite styles: switching shows
		// the answer made for it, generating nothing — ⌘R or ↵ does.
	})
	ui.Watch(p.ocrFlowName.Get, func(name, prev string) {
		if name == "" {
			return
		}
		for _, f := range imageFlows(p.flows.Peek()) {
			if f.Name == name {
				if f.ID == p.ocrFlowID.Peek() {
					return
				}
				p.ocrFlowID.Set(f.ID)
				if sl, ok := p.activeSlotPeek(); ok && p.slotAllowsOCRSwap(sl, false) {
					p.sessionFor(sl).ocrFlowID = f.ID
				}
				_ = a.kernel.SetOCRFlow(f.ID)
				return
			}
		}
	})
}

func (a *app) ephemeralContextStrip() {
	p := a.panel
	ui.Show(func() bool { return p.ephemeralFlowID.Get() != "" }, func() {
		ui.Row().Style(ephemeralStrip).Children(func() {
			ui.Icon(iconZap).Style(s.Width(12), s.Height(12), s.TextColor(s.Palette.Accent), s.NoShrink(true))
			ui.Text(func() string {
				if k := p.ephemeralKeys.Get(); k != "" {
					return locales.PanelEphemeralStripWithKey(k)
				}
				return locales.PanelEphemeralStrip()
			}).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.Grow(1), s.SingleLine(true))
			ui.Button("").Label(locales.PanelPinToTopBar).Style(linkButton, s.Gap(4), s.NoShrink(true)).Children(func() {
				ui.Icon(iconPin).Style(s.Width(12), s.Height(12))
				ui.Text(locales.PanelPinToTopBar).Style(s.NoWrap(true), s.MaxLines(1))
			}).OnClick(a.pinEphemeralFlow)
			ui.Show(func() bool {
				f, ok := p.activeFlow()
				return ok && core.FlowIsImageInput(f)
			}, func() {
				ui.Button("").Label(locales.PanelRecapture).Style(linkButton, s.Gap(4), s.NoShrink(true)).Children(func() {
					btnIcon(iconCrop)
					ui.Text(locales.PanelRecapture).Style(s.NoWrap(true), s.MaxLines(1))
				}).OnClick(func() {
					if fid := p.ephemeralFlowID.Peek(); fid != "" {
						a.startCaptureForEphemeral(fid, p.ephemeralKeys.Peek())
					}
				})
			})
		})
	})
}

func (a *app) stylesView() {
	p := a.panel
	ui.Row().Style(chipRow).Children(func() {
		for i := range rewriteStyles {
			i := i
			ui.Button(func() string { return localizedRewriteStyleName(i) }).Style(s.Dynamic(func() s.Attr {
				if p.style.Get() == i {
					return chipOn
				}
				return chip
			})).OnClick(func() { a.chooseStyle(i) })
		}
		custom := len(rewriteStyles)
		ui.Show(func() bool { return p.style.Get() == custom }, func() {
			p.customInput = ui.TextInput(p.custom).Placeholder(locales.PanelCustomInstructionPlaceholder).OnSubmit(a.run)
			p.customInput.Label(locales.PanelCustomInstructionLabel).Style(s.Grow(1), s.FontSize(12), s.MinWidth(180))
		}, func() {
			ui.Button(locales.PanelCustomInstruction).Style(chip).OnClick(func() { a.chooseStyle(custom) })
		})
	})
}

func (a *app) ocrControlsView() {
	p := a.panel
	ocrFlowNames := func() []string {
		var ns []string
		for _, f := range imageFlows(p.flows.Get()) {
			ns = append(ns, f.Name)
		}
		return ns
	}
	ui.Row().Style(ocrBar).Children(func() {
		ui.Show(func() bool {
			sl, ok := p.activeSlot()
			return ok && p.slotAllowsOCRSwap(sl, true)
		}, func() {
			ui.Text(locales.PanelOCRFlowLabel).Style(hint, s.NoShrink(true))
			ui.Select(p.ocrFlowName, ocrFlowNames).Label(locales.PanelOCRFlowAccessible).Style(s.MinWidth(140), s.MaxWidth(320), s.FontSize(12))
		}, func() {
			ui.Text(func() string {
				if f, ok := p.activeFlow(); ok {
					return locales.PanelFlowLabel(localizeFlow(f).Name)
				}
				return ""
			}).Style(hint, s.NoShrink(true))
		})
		ui.Spacer()
		ui.Button("").Label(locales.PanelRecapture).Style(s.FontSize(12), s.NoShrink(true), s.Gap(5)).Children(func() {
			btnIcon(iconCrop)
			ui.Text(locales.PanelRecapture).Style(s.NoWrap(true), s.MaxLines(1))
		}).OnClick(func() {
			if sl, ok := p.activeSlotPeek(); ok {
				a.startCaptureForSlot(sl.ID, "")
			} else {
				a.startCapture()
			}
		})
	})
}

func (a *app) workView() {
	p := a.panel
	c := ui.Current()
	working := func() bool {
		if p.result.Get() != "" || p.hereBusy.Get() || len(p.codes.Get()) > 0 {
			return true
		}
		o := p.outputs.Get()[p.key()]
		return len(o.steps) > 0 || len(o.branches) > 0
	}
	isScreenshotActive := func() bool {
		sl, ok := p.activeSlot()
		if !ok {
			return false
		}
		if sl.InputSource.Kind == core.InputScreenshot {
			return true
		}
		f, ok := p.activeFlow()
		return ok && core.FlowIsImageInput(f)
	}
	ui.Column().Style(s.Grow(1), s.Height(0), s.Overflow(s.Clip)).Children(func() {
		var workTopEl ui.Element
		ui.Column().Ref(&workTopEl).TrackScroll(p.workTopScroll).Style(s.Dynamic(func() s.Attr {
			if working() {
				return s.Of(s.Width(s.Fill), s.NoShrink(true), s.MaxHeight(156), s.Overflow(s.Scroll))
			}
			return s.Of(s.Width(s.Fill), s.NoShrink(true))
		})).Children(func() {
			ui.Show(p.axMissing, func() {
				ui.Row().Style(axBanner).Children(func() {
					ui.Column().Style(s.Grow(1), s.Gap(2)).Children(func() {
						ui.Text(locales.PanelAxMissingTitle).Style(s.FontSize(12), s.FontWeight(s.Bold))
						ui.Text(locales.PanelAxMissingHint).Style(hint)
					})
					ui.Button(locales.PanelAxRecheck).Style(s.FontSize(12)).OnClick(func() {
						p.axMissing.Set(!a.desk.trusted())
					})
					ui.PrimaryButton(locales.PanelAuthorize).Style(s.FontSize(12)).OnClick(func() {
						a.guidePermission(permissionflow.Accessibility)
					})
				})
			})
			ui.Show(func() bool {
				sl, ok := p.activeSlot()
				return len(p.suggestedFlows.Get()) > 0 && (!ok || sl.Kind != core.SlotKindLibrary)
			}, func() {
				ui.Row().Style(chipRow).Children(func() {
					ui.Text(func() string {
						if appName := p.sourceAppName.Get(); appName != "" {
							return locales.PanelMatchedApp(appName)
						}
						return locales.PanelSuggestedFlows()
					}).Style(hint)
					ui.For(p.suggestedFlows, func(f core.Flow) string { return f.ID }, func(f core.Flow) {
						ui.Button(func() string { return "✦ " + localizeFlow(f).Name }).Style(chip).OnClick(func() { a.useTemplate(f.ID) })
					})
				})
			})
			ui.Show(func() bool {
				sl, ok := p.activeSlot()
				return ok && sl.Kind == core.SlotKindLibrary && p.template.Get() != ""
			}, func() {
				ui.Row().Style(s.Direction(s.Horizontal), s.Padding(0, 14, 4, 14), s.Gap(8), s.Align(s.Center)).Children(func() {
					ui.Button(locales.PanelBackToFlowList).Style(linkButton).OnClick(func() {
						if sl, ok := p.activeSlotPeek(); ok {
							a.selectSlot(sl.ID)
						}
					})
					ui.Text(func() string { return locales.PanelFlowLabel(a.templateName(p.template.Get())) }).Style(hint)
				})
			})
			ui.Show(func() bool {
				sl, ok := p.activeSlot()
				if !ok {
					return false
				}
				return inputSourceShortBadge(sl, p.slots.Get(), p.flows.Get()) != ""
			}, func() {
				ui.Row().Style(s.Direction(s.Horizontal), s.Padding(0, 14, 4, 14), s.Gap(8), s.Align(s.Center)).Children(func() {
					ui.Text(func() string {
						sl, ok := p.activeSlot()
						if !ok {
							return ""
						}
						return inputSourceShortBadge(sl, p.slots.Get(), p.flows.Get())
					}).Style(badgeAccent)
					ui.Show(func() bool {
						sl, ok := p.activeSlot()
						if !ok {
							return false
						}
						k := sl.InputSource.Kind
						return k == core.InputClipboard || k == core.InputSlotOutput || k == core.InputSlotInput
					}, func() {
						ui.Button("").Label(locales.PanelRefreshSource).Style(linkButton, s.Gap(4)).Children(func() {
							btnIcon(iconRefresh)
							ui.Text(locales.PanelRefreshSource).Style(s.NoWrap(true), s.MaxLines(1))
						}).OnClick(a.refreshActiveSlotSource)
					})
				})
			})
			// The input, a card above the result once there is one.
			// In Pure-QR local short-circuit mode, hide the redundant source box
			// unless the user explicitly expands it.
			ui.Show(func() bool {
				return !(p.qrShortCircuited.Get() && len(p.codes.Get()) > 0 && !p.sourceOpen.Get())
			}, func() {
				ui.Show(func() bool { return working() && !p.sourceOpen.Get() }, func() {
					ui.Column().Style(s.Dynamic(func() s.Attr {
						r := panelCardRadius(p.cornerRadius.Get())
						if p.glassActive != nil && p.glassActive() {
							sa, ba := panelGlassAlphasForMaterial(runtime.GOOS, p.glassMaterial.Get(), p.glassFrost.Get())
							return s.Of(sourceCard, s.Radius(r), s.Background(s.Palette.Surface.Alpha(sa)), s.BorderColor(s.Palette.Border.Alpha(ba)))
						}
						return s.Of(sourceCard, s.Radius(r))
					})).Children(func() {
						ui.Row().Style(cardHead).Children(func() {
							ui.Text(a.sourceTitle).Style(cardTitle)
							ui.Show(func() bool { return cmdHeld(c) && strings.TrimSpace(p.input.Get()) != "" }, func() {
								ui.Text(func() string {
									return locales.PanelKeyCopySource(ui.ShortcutText(ui.Cmd|ui.Shift, ui.KeyC))
								}).Style(kbdBadge)
							})
							a.speakButtonView("source", p.input.Get, ui.ShortcutText(ui.Cmd|ui.Shift, ui.KeyS), true)
							ui.Button(locales.PanelEdit).Style(linkButton).OnClick(func() {
								p.sourceOpen.Set(true)
								p.focus()
							})
						})
						ui.Text(func() string { return firstLine(p.input.Get()) }).Style(preview)
					})
				}, func() {
					ui.Show(working, func() {
						ui.Row().Style(s.Direction(s.Horizontal), s.Padding(0, 16), s.Align(s.Center), s.Gap(6)).Children(func() {
							ui.Text(a.sourceTitle).Style(cardTitle)
							a.speakButtonView("source", p.input.Get, ui.ShortcutText(ui.Cmd|ui.Shift, ui.KeyS), true)
							ui.Button(locales.PanelCollapse).Style(linkButton).OnClick(func() { p.sourceOpen.Set(false) })
						})
					})
					p.field = ui.TextArea(p.input).Lines(1, 6).
						Placeholder(func() string {
							if isScreenshotActive() {
								return locales.PanelPlaceholderOCR()
							}
							return locales.PanelPlaceholderText()
						}).
						OnTextKey(func(k ui.TextKey) bool { return a.inputKey(k) }).
						OnSubmit(a.replaceSource)
					p.field.Label(locales.PanelSourceLabel).Style(sourceBox).AutoFocus()
				})
			})
		})
		p.workTopEl = workTopEl
		if p.measure != nil {
			workTopSize := workTopEl.Size()
			ui.Effect(func() {
				p.measure.workTopH = workTopSize.Get().Height
				p.syncHeight()
			})
			ui.OnCleanup(func() { p.measure.workTopH = 0 })
		}
		ui.Show(working, a.resultView, func() {
			var ocrEmptyEl ui.Element
			ui.Column().Ref(&ocrEmptyEl).Style(s.Width(s.Fill), s.NoShrink(true)).Children(func() {
				ui.Show(func() bool { return isScreenshotActive() && strings.TrimSpace(p.input.Get()) == "" }, func() {
					ui.Row().Style(ocrReadyStrip).Children(func() {
						ui.Text(locales.PanelScreenshotEmptyHint).Style(hint, s.Grow(1), s.SingleLine(true))
						ui.PrimaryButton("").Label(locales.PanelStartCapture).Style(smallButton, s.Gap(5), s.NoShrink(true)).Children(func() {
							btnIcon(iconCrop)
							ui.Text(locales.PanelStartCapture).Style(s.NoWrap(true), s.MaxLines(1))
						}).OnClick(func() {
							if sl, ok := p.activeSlotPeek(); ok {
								a.startCaptureForSlot(sl.ID, "")
							} else {
								a.startCapture()
							}
						})
					})
				})
			})
			if p.measure != nil {
				ocrEmptySize := ocrEmptyEl.Size()
				ui.Effect(func() {
					p.measure.ocrEmptyH = ocrEmptySize.Get().Height
					p.syncHeight()
				})
				ui.OnCleanup(func() { p.measure.ocrEmptyH = 0 })
			}
			ui.Spacer()
		})
	})
}

func (a *app) sourceTitle() string {
	p := a.panel
	sl, ok := p.activeSlot()
	switch {
	case ok && (sl.InputSource.Kind == core.InputScreenshot || func() bool { f, ok := p.activeFlow(); return ok && core.FlowIsImageInput(f) }()):
		return locales.PanelSourceOCR()
	case p.fromSelection.Get():
		return locales.PanelSourceSelection()
	}
	return locales.PanelSourceLabel()
}

func (a *app) templateName(id string) string {
	if name := flowNameByID(a.panel.flows.Peek(), id); name != "" {
		return name
	}
	if i := slices.IndexFunc(a.panel.templates.Peek(), func(t template) bool { return t.ID == id }); i >= 0 {
		return a.panel.templates.Peek()[i].Name
	}
	return ""
}

func (p *panel) stepAt(stepID string) (stepView, int, bool) {
	o := p.outputs.Get()[p.key()]
	for i, st := range o.steps {
		if st.id == stepID {
			return st, i, true
		}
	}
	return stepView{}, -1, false
}

func (p *panel) branchAt(stepID string) (stepView, int, bool) {
	o := p.outputs.Get()[p.key()]
	for i, b := range o.branches {
		if b.id == stepID {
			return b, i, true
		}
	}
	return stepView{}, -1, false
}

func (p *panel) branchAtPeek(stepID string) (stepView, int, bool) {
	o := p.outputs.Peek()[p.keyPeek()]
	for i, b := range o.branches {
		if b.id == stepID {
			return b, i, true
		}
	}
	return stepView{}, -1, false
}

func stepStatusMark(status string) string {
	switch status {
	case "done":
		return " ✓"
	case "running":
		return " …"
	case "skipped":
		return locales.PanelStepMarkSkipped()
	case "error":
		return " ✕"
	default:
		return ""
	}
}

func isFlowSpeakTarget(t string) bool {
	return t == "flow" || strings.HasPrefix(t, "flow:")
}

func flowHasSpeakBlock(f core.Flow) bool {
	for _, st := range f.Stages {
		for _, step := range st.Steps {
			if step.Block == "speak" {
				return true
			}
		}
	}
	return false
}

func anySpeakStepRunning(steps []stepView) bool {
	for _, st := range steps {
		if st.status == "running" && st.block == "speak" {
			return true
		}
	}
	return false
}

// onlySpeakStepsRunning reports whether at least one speak step is actively
// running and every unfinished step in the pipeline is a running speak step
// (meaning all upstream text/OCR work is done and no future stages remain).
func onlySpeakStepsRunning(steps []stepView) bool {
	hasSpeak := false
	for _, st := range steps {
		if st.status == "done" || st.status == "skipped" {
			continue
		}
		if st.status == "running" && st.block == "speak" {
			hasSpeak = true
			continue
		}
		return false
	}
	return hasSpeak
}

func (a *app) isRunningFinalSpeakOnly() bool {
	if a == nil || a.panel == nil || !a.panel.busy.Peek() || !a.isSpeaking() {
		return false
	}
	o := a.panel.outputs.Peek()[a.panel.runKey.Peek()]
	return onlySpeakStepsRunning(o.steps)
}

func (a *app) speakButtonView(targetID string, textFn func() string, shortcutHint string, isSource bool) {
	a.speakButtonViewDynamic(func() string { return targetID }, textFn, shortcutHint, isSource)
}

func (a *app) speakButtonViewDynamic(targetIDFn func() string, textFn func() string, shortcutHint string, isSource bool) {
	p := a.panel
	c := ui.Current()
	isSpeaking := func() bool {
		id := targetIDFn()
		if id == "" {
			return false
		}
		cur := p.speakingTarget.Get()
		if cur == id {
			return true
		}
		if strings.HasPrefix(id, "branch:") && p.hereBusy.Get() && cur == "flow:"+strings.TrimPrefix(id, "branch:") {
			return true
		}
		return id == "result" && p.hereBusy.Get() && isFlowSpeakTarget(cur)
	}
	visible := func() bool {
		return isSpeaking() || strings.TrimSpace(textFn()) != ""
	}
	ui.Show(visible, func() {
		ui.Button("").Label(func() string {
			if isSpeaking() {
				return locales.PanelStopSpeak()
			}
			if isSource {
				if shortcutHint != "" {
					return locales.PanelSpeakSourceKey(shortcutHint)
				}
				return locales.PanelSpeakSource()
			}
			if shortcutHint != "" {
				return locales.PanelSpeakResultKey(shortcutHint)
			}
			return locales.PanelSpeakResult()
		}).Style(s.Dynamic(func() s.Attr {
			if isSpeaking() {
				return s.Of(
					linkButton,
					s.Gap(5),
					s.NoShrink(true),
					s.Padding(3, 9),
					s.Radius(999),
					s.Background(s.Palette.Accent.Alpha(0.14)),
					s.BorderWidth(1),
					s.BorderColor(s.Palette.Accent.Alpha(0.35)),
					s.TextColor(s.Palette.Accent),
					s.Hover(s.Background(s.Palette.Accent.Alpha(0.22))),
				)
			}
			return s.Of(linkButton, s.Gap(4), s.NoShrink(true))
		})).Children(func() {
			ui.Show(isSpeaking, func() {
				ui.Show(func() bool { return p.speakingPhase.Get() == ttsPhaseSynthesizing }, func() {
					liveDotView(p.motionEpoch, p.motionStyle.Get)
				}, func() {
					panelSoundWaveView(p.motionEpoch, p.motionStyle.Get)
				})
				ui.Text(func() string {
					if p.speakingPhase.Get() == ttsPhaseSynthesizing {
						return locales.PanelSynthesizingSpeech()
					}
					return locales.PanelSpeaking()
				}).Style(s.FontWeight(s.Semibold), s.NoWrap(true), s.MaxLines(1))
				ui.Icon(iconStopSquare).Style(s.Width(10), s.Height(10), s.NoShrink(true))
			}, func() {
				ui.Icon(iconVolume).Style(s.Width(13), s.Height(13), s.NoShrink(true))
				ui.Text(func() string {
					_ = c.Locale()
					if isSource {
						return locales.PanelSpeakSource()
					}
					return locales.PanelSpeakResult()
				}).Style(s.NoWrap(true), s.MaxLines(1))
			})
		}).OnClick(func() {
			id := targetIDFn()
			cur := p.speakingTarget.Peek()
			isBranchFlowSpeak := strings.HasPrefix(id, "branch:") && p.hereBusy.Peek() && cur == "flow:"+strings.TrimPrefix(id, "branch:")
			if id != "" && (cur == id || isBranchFlowSpeak || (id == "result" && p.hereBusy.Peek() && isFlowSpeakTarget(cur))) {
				a.stopTTS()
				return
			}
			a.toggleSpeakTarget(id, textFn())
		})
		ui.Show(func() bool { return cmdHeld(c) && shortcutHint != "" && !isSpeaking() }, func() {
			ui.Text(shortcutHint).Style(kbdBadge)
		})
	})
}

func (a *app) resultView() {
	p := a.panel
	var resultTopEl ui.Element
	isPureQRView := func() bool {
		return (p.qrShortCircuited.Get() || p.qrInspectOverlay.Get()) && len(p.codes.Get()) > 0
	}
	ui.Column().Ref(&resultTopEl).TrackScroll(p.resultTopScroll).Style(s.Width(s.Fill), s.NoShrink(true), s.MaxHeight(156), s.Overflow(s.Scroll)).Children(func() {
		ui.Show(isPureQRView, func() {
			ui.Row().Style(resultHead).Children(func() {
				ui.Text(locales.PanelQRHeading).Style(resultLabel)
				ui.Row().Style(
					s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(4), s.NoShrink(true),
					s.Padding(2, 8), s.Radius(999),
					s.Background(privacyChipBg), s.BorderWidth(1), s.BorderColor(privacyChipBorder),
					s.TextColor(privacyTeal),
				).Children(func() {
					ui.Icon(iconShield).Style(s.Width(11), s.Height(11), s.NoShrink(true))
					ui.Text(func() string {
						if core.BarcodeContainsSensitiveSecret(p.codes.Get()) {
							return locales.PanelQRBadgeRedacted()
						}
						return locales.PanelQRBadgeLocal()
					}).Style(s.FontSize(11), s.FontWeight(s.Medium), s.NoWrap(true))
				})
				ui.Spacer()
				ui.Show(func() bool { return len(p.codes.Get()) > 1 }, func() {
					ui.Button(func() string {
						cs := p.codes.Get()
						if len(cs) <= 1 {
							return ""
						}
						idx := min(max(p.activeQRIndex.Get(), 0), len(cs)-1)
						return fmt.Sprintf("%d / %d ▾", idx+1, len(cs))
					}).Style(
						s.Height(22), s.Padding(0, 8), s.Radius(999), s.MinHeight(0),
						s.FontSize(11), s.FontWeight(s.Semibold), s.NoShrink(true),
						s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(s.Palette.Border),
						s.TextColor(s.Palette.TextMuted),
					).OnClick(func() {
						cs := p.codes.Peek()
						if len(cs) > 1 {
							p.qrRevealSecret.Set(false)
							p.qrConfirmScheme.Set("")
							p.activeQRIndex.Set((p.activeQRIndex.Peek() + 1) % len(cs))
						}
					})
				})
				ui.Show(p.qrInspectOverlay, func() {
					ui.Button(locales.PanelQRBackToTranslationBtn).Style(linkButton, s.NoShrink(true)).OnClick(func() {
						p.qrInspectOverlay.Set(false)
					})
				})
			})
		}, func() {
			ui.Row().Style(resultHead).Children(func() {
				ui.Show(p.hereBusy, func() { liveDotView(p.motionEpoch, p.motionStyle.Get) })
				ui.Text(p.resultLabel).Style(resultLabel)
				shimmerStatusView(func() string {
					if p.busy.Get() && !p.hereBusy.Get() {
						return ""
					}
					if p.hereBusy.Get() && (isFlowSpeakTarget(p.speakingTarget.Get()) || anySpeakStepRunning(p.outputs.Get()[p.key()].steps)) {
						if p.speakingPhase.Get() == ttsPhaseSynthesizing {
							return locales.PanelStatusSynthesizingSpeech()
						}
						return locales.PanelStatusSpeaking()
					}
					return p.status.Get()
				}, p.hereBusy.Get, p.motionEpoch, p.motionStyle.Get)
				ui.Show(func() bool {
					return !p.hereBusy.Get() && (p.maskedCount.Get() > 0 || p.sentImageToAI.Get())
				}, func() {
					privacyChipText := func() string {
						if p.sentImageToAI.Get() {
							if cnt := p.maskedCount.Get(); cnt > 0 {
								return locales.PanelPrivacyImageWarn(strconv.Itoa(cnt))
							}
							return locales.PanelPrivacyImageOnlyWarn()
						}
						return locales.PanelPrivacyChipCollapsed(strconv.Itoa(p.maskedCount.Get()))
					}
					ui.Button("").Label(privacyChipText).Style(s.Dynamic(func() s.Attr {
						base := s.Of(
							s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(4), s.NoShrink(true),
							s.Padding(2, 8), s.Radius(999), s.MinHeight(0),
							s.BorderWidth(1), s.Cursor(s.CursorPointer),
						)
						if p.sentImageToAI.Get() {
							return s.Of(base,
								s.Background(s.Palette.Warning.Alpha(0.14)),
								s.BorderColor(s.Palette.Warning.Alpha(0.36)),
								s.TextColor(s.Palette.Warning),
								s.Hover(s.Background(s.Palette.Warning.Alpha(0.22))),
							)
						}
						bg := privacyChipBg
						if p.privacyDrawerOpen.Get() {
							bg = privacyChipBgOpen
						}
						return s.Of(base,
							s.Background(bg),
							s.BorderColor(privacyChipBorder),
							s.TextColor(privacyTeal),
							s.Hover(s.Background(privacyChipBgHover)),
						)
					})).Children(func() {
						ui.Icon(iconShield).Style(s.Width(11), s.Height(11), s.NoShrink(true))
						ui.Text(privacyChipText).Style(s.FontSize(11), s.FontWeight(s.Medium), s.NoWrap(true))
						ui.Show(func() bool { return len(p.maskedItems.Get()) > 0 }, func() {
							ui.Text(func() string {
								if p.privacyDrawerOpen.Get() {
									return "▾"
								}
								return "▸"
							}).Style(s.FontSize(10), s.NoShrink(true))
						})
					}).OnClick(func() {
						if len(p.maskedItems.Peek()) == 0 {
							return
						}
						next := !p.privacyDrawerOpen.Peek()
						p.privacyDrawerOpen.Set(next)
						if !next {
							p.privacyShowMasked.Set(false)
						}
					})
				})
				ui.Show(func() bool {
					return len(p.branchIDs.Get()) <= 1 && ((strings.TrimSpace(p.result.Get()) != "" && !p.hereBusy.Get()) || p.speakingTarget.Get() == "result" || (p.hereBusy.Get() && isFlowSpeakTarget(p.speakingTarget.Get())))
				}, func() {
					a.speakButtonView("result", p.result.Get, ui.ShortcutText(ui.Cmd, ui.KeyS), false)
				})
				ui.Show(func() bool {
					return p.hereBusy.Get() && !(isFlowSpeakTarget(p.speakingTarget.Get()) && onlySpeakStepsRunning(p.outputs.Get()[p.key()].steps))
				}, func() {
					ui.Button(locales.PanelStop).Style(linkButton).OnClick(a.stop)
				})
				ui.Show(p.hereStopped, func() {
					ui.Button(func() string {
						return locales.PanelStoppedActionHint(ui.ShortcutText(ui.Cmd, ui.KeyR))
					}).Style(linkButton, s.NoShrink(true)).OnClick(a.regenerate)
				})
			})
			ui.Show(func() bool {
				return p.privacyDrawerOpen.Get() && len(p.maskedItems.Get()) > 0
			}, a.privacyDrawerView)
			ui.Show(func() bool { return len(p.stepIDs.Get()) > 1 }, a.stepProgressView)
		})
	})
	p.resultTopEl = resultTopEl
	if p.measure != nil {
		resTopSize := resultTopEl.Size()
		ui.Effect(func() {
			p.measure.resultTopH = resTopSize.Get().Height
			p.syncHeight()
		})
		ui.OnCleanup(func() { p.measure.resultTopH = 0 })
	}
	ui.Show(isPureQRView, a.pureQRCardView, func() {
		ui.Show(func() bool { return len(p.branchIDs.Get()) > 1 }, a.parallelResultView, a.singleResultView)
	})
	a.qrCompanionStripView()
}

func (a *app) privacyDrawerView() {
	p := a.panel
	ui.Dynamic(func() {
		items := p.maskedItems.Get()
		if len(items) == 0 {
			return
		}
		hasMaskedInput := strings.TrimSpace(p.maskedInput.Get()) != ""
		showMasked := p.privacyShowMasked.Get()
		toast := p.privacyAllowToast.Get()

		ui.Column().Style(
			s.Margin(2, 14, 6, 14), s.Padding(8, 12), s.Radius(10),
			s.Background(privacyDrawerBg),
			s.BorderWidth(1), s.BorderColor(privacyDrawerBorder),
			s.Gap(6), s.NoShrink(true),
		).Children(func() {
			ui.Row().Style(
				s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6), s.Width(s.Fill),
				s.Padding(0, 0, 5, 0), s.BorderWidth(0, 0, 1, 0), s.BorderColor(privacyDrawerBorder),
			).Children(func() {
				ui.Icon(iconShield).Style(s.Width(13), s.Height(13), s.TextColor(privacyTeal), s.NoShrink(true))
				ui.Text(locales.PanelPrivacyDrawerTitle(strconv.Itoa(len(items)))).Style(
					s.FontSize(11), s.FontWeight(s.Semibold), s.TextColor(privacyTealInk), s.Grow(1), s.SingleLine(true),
				)
				if toast != "" {
					ui.Text(toast).Style(s.FontSize(10), s.FontWeight(s.Semibold), s.TextColor(s.Palette.Accent), s.NoShrink(true))
				}
				if hasMaskedInput {
					ui.Button(func() string {
						if showMasked {
							return locales.PanelPrivacyViewRestored()
						}
						return locales.PanelPrivacyViewMasked()
					}).Style(linkButton, s.FontSize(11), s.TextColor(privacyTeal), s.NoShrink(true)).OnClick(func() {
						p.privacyShowMasked.Set(!p.privacyShowMasked.Peek())
					})
				}
			})

			renderRows := func() {
				for _, item := range items {
					it := item
					ui.Row().Style(
						s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6), s.Width(s.Fill),
						s.Padding(2, 4), s.Radius(6),
					).Children(func() {
						ui.Text(privacyKindLabel(it.Kind)).Style(
							s.FontSize(10), s.FontWeight(s.Semibold), s.TextColor(privacyTeal),
							s.Padding(1, 6), s.Radius(4), s.Background(s.Palette.Surface),
							s.BorderWidth(1), s.BorderColor(privacyChipBorder), s.NoShrink(true),
						)
						ui.Text(it.Preview).Style(s.FontSize(11), s.TextColor(s.Palette.Text), s.SingleLine(true), s.Grow(1), s.MinWidth(0))
						ui.Text("→").Style(caption, s.NoShrink(true))
						ui.Text(it.Placeholder).Style(
							s.FontSize(10), s.FontWeight(s.Medium), s.TextColor(s.Palette.TextMuted),
							s.Padding(1, 5), s.Radius(4), s.Background(s.Palette.Surface),
							s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.NoWrap(true), s.NoShrink(true),
						)
						if it.CanAllow && it.Original != "" {
							ui.Button(locales.PanelPrivacyAllowBtn).Style(linkButton, s.FontSize(11), s.NoShrink(true)).OnClick(func() {
								pm := a.config().PrivacyMaskSettings()
								exists := false
								for _, existing := range pm.Allow {
									if strings.EqualFold(existing, it.Original) {
										exists = true
										break
									}
								}
								if !exists {
									pm.Allow = append(pm.Allow, it.Original)
									_ = a.kernel.SetPrivacyMaskSettings(pm)
								}
								p.privacyAllowToast.Set(locales.PanelPrivacyAllowDone())
							})
						}
					})
				}
			}
			if len(items) > 4 {
				ui.ScrollView().Ref(&p.privacyScrollEl).TrackScroll(p.privacyScroll).Style(s.Width(s.Fill), s.MaxHeight(92)).Children(func() {
					ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(renderRows)
				})
			} else {
				ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(renderRows)
			}
			ui.Text(locales.PanelPrivacyDrawerFooter()).Style(caption)
		})
	})
}

func (a *app) stepProgressView() {
	p := a.panel
	ui.Row().Style(stepStrip).Children(func() {
		ui.For(p.stepIDs, func(id string) string { return id }, func(stepID string) {
			ui.Row().Style(s.Direction(s.Horizontal), s.Gap(4), s.Align(s.Center)).Children(func() {
				ui.Show(func() bool {
					_, i, ok := p.stepAt(stepID)
					return ok && i > 0
				}, func() {
					ui.Text(func() string {
						o := p.outputs.Get()[p.key()]
						for i, st := range o.steps {
							if st.id == stepID && i > 0 {
								if o.steps[i-1].stageIndex == st.stageIndex {
									return "∥"
								}
								return "→"
							}
						}
						return ""
					}).Style(hint)
				})
				pillLabel := func() string {
					st, i, ok := p.stepAt(stepID)
					if !ok {
						return stepID
					}
					if st.block == "speak" && st.status == "running" {
						if p.speakingPhase.Get() == ttsPhaseSynthesizing {
							return stepNumberBadge(i) + " " + st.name + locales.PanelStepSynthesizingSuffix()
						}
						return stepNumberBadge(i) + " " + st.name + locales.PanelStepSpeakingSuffix()
					}
					return stepNumberBadge(i) + " " + st.name + stepStatusMark(st.status)
				}
				ui.Button("").Label(pillLabel).Style(s.Dynamic(func() s.Attr {
					st, _, ok := p.stepAt(stepID)
					if !ok {
						return stepPill
					}
					if st.status == "error" {
						return stepPillErr
					}
					if p.inspectStep.Get() == stepID || st.status == "running" {
						return s.Of(stepPillOn, s.Gap(4))
					}
					return s.Of(stepPill, s.Gap(4))
				})).Children(func() {
					ui.Show(func() bool {
						st, _, ok := p.stepAt(stepID)
						return ok && st.block == "speak" && st.status == "running"
					}, func() {
						ui.Show(func() bool { return p.speakingPhase.Get() == ttsPhaseSynthesizing }, func() {
							liveDotView(p.motionEpoch, p.motionStyle.Get)
						}, func() {
							panelSoundWaveView(p.motionEpoch, p.motionStyle.Get)
						})
					})
					ui.Text(pillLabel).Style(s.NoWrap(true), s.MaxLines(1))
				}).OnClick(func() {
					if p.inspectStep.Peek() == stepID {
						p.inspectStep.Set("")
					} else {
						p.inspectStep.Set(stepID)
					}
				})
			})
		})
	})
	ui.Show(func() bool {
		id := p.inspectStep.Get()
		if id == "" {
			return false
		}
		_, _, ok := p.stepAt(id)
		return ok
	}, func() {
		ui.Column().Style(s.Dynamic(func() s.Attr {
			r := panelCardRadius(p.cornerRadius.Get())
			if p.glassActive != nil && p.glassActive() {
				sa, ba := panelGlassAlphasForMaterial(runtime.GOOS, p.glassMaterial.Get(), p.glassFrost.Get())
				return s.Of(inspectCard, s.Radius(r), s.Background(s.Palette.Surface.Alpha(sa)), s.BorderColor(s.Palette.Border.Alpha(ba)))
			}
			return s.Of(inspectCard, s.Radius(r))
		})).Children(func() {
			ui.Row().Style(cardHead).Children(func() {
				ui.Text(func() string {
					st, _, ok := p.stepAt(p.inspectStep.Get())
					if !ok {
						return ""
					}
					if st.elapsed > 0 {
						return locales.PanelStepOutputTimed(st.name, int(st.elapsed.Milliseconds()))
					}
					return locales.PanelStepOutput(st.name)
				}).Style(cardTitle)
				ui.Button(locales.PanelCopyStep).Style(linkButton).OnClick(func() {
					o := p.outputs.Peek()[p.keyPeek()]
					id := p.inspectStep.Peek()
					for _, st := range o.steps {
						if st.id == id && st.text != "" {
							p.clip.SetText(st.text)
							a.flashCopied()
							return
						}
					}
				})
				ui.Button(locales.PanelCollapse).Style(linkButton).OnClick(func() { p.inspectStep.Set("") })
			})
			ui.ScrollView().Ref(&p.inspectScrollEl).TrackScroll(p.inspectScroll).Style(s.Width(s.Fill), s.MaxHeight(96)).Children(func() {
				ui.Text(func() string {
					st, _, ok := p.stepAt(p.inspectStep.Get())
					if !ok {
						return ""
					}
					if st.errText != "" {
						return locales.PanelErrorPrefix(st.errText)
					}
					if st.text != "" {
						return st.text
					}
					if st.status == "skipped" {
						return locales.PanelStepSkippedDetail()
					}
					return "…"
				}).Selectable().Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
			})
		})
	})
}

type resultBodyKind uint8

const (
	resultBodyEllipsis resultBodyKind = iota
	resultBodyTTFT
	resultBodyStopped
	resultBodyText
	resultBodyMaskedInput
	resultBodyPrivacyRestored
	resultBodyError
	resultBodySkipped
)

type resultBodyKey struct {
	kind      resultBodyKind
	fontSize  int
	streaming bool
}

func (a *app) singleResultView() {
	p := a.panel
	var innerEl ui.Element
	ui.ScrollView().Ref(&p.singleResultEl).TrackScroll(p.singleResultScroll).Style(resultBox).Children(func() {
		ui.Column().Ref(&innerEl).Style(s.Width(s.Fill)).Children(func() {
			ui.DynamicOn(func() resultBodyKey {
				fsIdx := min(max(p.fontSize.Get(), 0), 2)
				busy := p.hereBusy.Get()
				if p.privacyShowMasked.Get() && strings.TrimSpace(p.maskedInput.Get()) != "" {
					return resultBodyKey{kind: resultBodyMaskedInput, fontSize: fsIdx}
				}
				hasText := p.result.Get() != ""
				if !hasText {
					if busy {
						return resultBodyKey{kind: resultBodyTTFT, fontSize: fsIdx}
					}
					if p.hereStopped.Get() {
						return resultBodyKey{kind: resultBodyStopped, fontSize: fsIdx}
					}
					return resultBodyKey{kind: resultBodyEllipsis, fontSize: fsIdx}
				}
				speakingOnly := busy && onlySpeakStepsRunning(p.outputs.Get()[p.key()].steps)
				if (!busy || speakingOnly) && len(p.maskedItems.Get()) > 0 {
					return resultBodyKey{kind: resultBodyPrivacyRestored, fontSize: fsIdx}
				}
				return resultBodyKey{kind: resultBodyText, fontSize: fsIdx, streaming: busy && !speakingOnly}
			}, func(k resultBodyKey) {
				fs := resultFontSizes[k.fontSize]
				switch k.kind {
				case resultBodyMaskedInput:
					ui.Dynamic(func() {
						renderRedactedRichText(strings.TrimSpace(p.maskedInput.Get()), fs)
					})
				case resultBodyTTFT:
					ttftSkeletonView(p.motionEpoch, p.glassActive, p.motionStyle.Get)
				case resultBodyStopped:
					ui.Text(func() string {
						return locales.PanelStoppedEmptyBody(ui.ShortcutText(ui.Cmd, ui.KeyR))
					}).Style(s.FontSize(fs), s.LineHeight(1.5), s.TextColor(s.Palette.TextMuted))
				case resultBodyPrivacyRestored:
					ui.Dynamic(func() {
						renderRestoredPrivacyText(p.result.Get(), p.maskedItems.Get(), fs)
					})
				case resultBodyText:
					streamingResultText(p.result.Get, fs, k.streaming, p.motionEpoch)
				default:
					ui.Text("…").Selectable().Style(s.FontSize(fs), s.LineHeight(1.5))
				}
			})
		})
	})
	if p.measure != nil {
		innerSize := innerEl.Size()
		ui.Effect(func() {
			p.measure.singleBodyH = innerSize.Get().Height
			p.syncHeight()
		})
		ui.OnCleanup(func() { p.measure.singleBodyH = 0 })
	}
}

func (a *app) parallelResultView() {
	p := a.panel
	c := ui.Current()
	var branchBarEl ui.Element
	ui.Row().Ref(&branchBarEl).Style(branchBar).Children(func() {
		ui.Row().Ref(&p.branchChipEl).TrackScroll(p.branchChipScroll).Style(s.Direction(s.Horizontal), s.Grow(1), s.Width(0), s.Gap(6), s.Align(s.Center), s.Overflow(s.ScrollX)).Scrollbars(false).Children(func() {
			ui.For(p.branchIDs, func(id string) string { return id }, func(stepID string) {
				ui.Column().Style(s.NoShrink(true), s.Align(s.Stretch), s.Gap(2)).Children(func() {
					ui.Button(func() string {
						b, i, ok := p.branchAt(stepID)
						if !ok {
							return stepID
						}
						return stepNumberBadge(i) + " " + b.name + stepStatusMark(b.status)
					}).Style(s.Dynamic(func() s.Attr {
						b, i, ok := p.branchAt(stepID)
						if !ok {
							return s.Of(chip, s.NoShrink(true))
						}
						if i == min(max(p.activeBranch.Get(), 0), max(len(p.branchIDs.Get())-1, 0)) {
							return s.Of(chipOn, s.NoShrink(true))
						}
						if b.status == "error" {
							return s.Of(stepPillErr, s.NoShrink(true))
						}
						return s.Of(chip, s.NoShrink(true))
					})).OnClick(func() {
						if _, i, ok := p.branchAtPeek(stepID); ok {
							p.activeBranch.Set(i)
						}
					})
					chipSilkRailBox(func() bool {
						pl := computePanelRailPlacement(p.busy.Get(), p.hereBusy.Get(), p.listShown(), len(p.branchIDs.Get()), p.parallelLayout.Get())
						b, _, ok := p.branchAt(stepID)
						return pl.TabChips && ok && b.status == "running"
					}, p.motionEpoch, p.motionStyle.Get)
				})
			})
		})
		ui.Show(func() bool { return altHeld(c) }, func() {
			ui.Text(ui.ShortcutText(ui.Alt, ui.KeyLeft) + " / " + ui.ShortcutText(ui.Alt, ui.KeyRight)).Style(kbdBadge)
		}, func() {
			ui.Text(func() string { return locales.PanelBranchesCount(len(p.branchIDs.Get())) }).Style(badge, s.NoShrink(true))
		})
		ui.Show(func() bool { return !(len(p.branchIDs.Get()) == 2 && p.parallelLayout.Get() == 0) }, func() {
			a.speakButtonViewDynamic(func() string {
				o := p.outputs.Get()[p.key()]
				if len(o.branches) == 0 {
					return "result"
				}
				idx := min(max(p.activeBranch.Get(), 0), len(o.branches)-1)
				return "branch:" + o.branches[idx].id
			}, func() string {
				o := p.outputs.Get()[p.key()]
				if len(o.branches) == 0 {
					return ""
				}
				idx := min(max(p.activeBranch.Get(), 0), len(o.branches)-1)
				return o.branches[idx].text
			}, ui.ShortcutText(ui.Cmd, ui.KeyS), false)
		})
		ui.Show(func() bool { return len(p.branchIDs.Get()) == 2 }, func() {
			ui.Button("").Label(func() string {
				if p.parallelLayout.Get() == 0 {
					return locales.PanelTabsView()
				}
				return locales.PanelSplitView()
			}).Style(linkButton, s.Gap(4)).Children(func() {
				ui.Icon(func() *ui.SVG {
					if p.parallelLayout.Get() == 0 {
						return iconTabs
					}
					return iconColumns
				}).Style(s.Width(13), s.Height(13), s.NoShrink(true))
				ui.Text(func() string {
					if p.parallelLayout.Get() == 0 {
						return locales.PanelTabsView()
					}
					return locales.PanelSplitView()
				}).Style(s.NoWrap(true), s.MaxLines(1))
			}).OnClick(func() {
				p.parallelLayout.Set(1 - p.parallelLayout.Peek())
			})
		})
	})
	if p.measure != nil {
		barSize := branchBarEl.Size()
		ui.Effect(func() {
			p.measure.branchBarH = barSize.Get().Height
			p.syncHeight()
		})
		ui.OnCleanup(func() { p.measure.branchBarH = 0 })
	}
	ui.Show(func() bool { return len(p.branchIDs.Get()) == 2 && p.parallelLayout.Get() == 0 }, a.parallelSplitView, a.parallelTabsView)
}

func (a *app) parallelSplitView() {
	p := a.panel
	ui.Row().Style(splitRow).Children(func() {
		ui.For(p.branchIDs, func(id string) string { return id }, func(stepID string) {
			initialName := stepID
			if b, _, ok := p.branchAtPeek(stepID); ok && b.name != "" {
				initialName = b.name
			}
			var cardEl, headEl, innerEl, splitScrollEl ui.Element
			splitScroll := ui.NewScrollState()
			ui.Column().Ref(&cardEl).Style(s.Dynamic(func() s.Attr {
				_, i, ok := p.branchAt(stepID)
				active := ok && i == min(max(p.activeBranch.Get(), 0), max(len(p.branchIDs.Get())-1, 0))
				glass := p.glassActive != nil && p.glassActive()
				r := panelCardRadius(p.cornerRadius.Get())
				base := s.Of(branchCard, s.Radius(r))
				if glass {
					sa, ba := panelGlassAlphasForMaterial(runtime.GOOS, p.glassMaterial.Get(), p.glassFrost.Get())
					base = s.Of(base, s.Background(s.Palette.Surface.Alpha(sa)), s.BorderColor(s.Palette.Border.Alpha(ba)))
				}
				if active {
					return s.Of(base, s.BorderColor(s.Palette.Accent), s.BorderWidth(2))
				}
				return base
			})).Children(func() {
				ui.Row().Ref(&headEl).Style(branchHead).Children(func() {
					ui.Show(func() bool {
						busy := p.hereBusy.Get()
						b, _, ok := p.branchAt(stepID)
						return busy && ok && b.status == "running"
					}, func() { liveDotView(p.motionEpoch, p.motionStyle.Get) })
					ui.Button(func() string {
						b, i, ok := p.branchAt(stepID)
						if !ok {
							return stepID
						}
						return stepNumberBadge(i) + " " + b.name + stepStatusMark(b.status)
					}).Style(s.Dynamic(func() s.Attr {
						_, i, ok := p.branchAt(stepID)
						if ok && i == min(max(p.activeBranch.Get(), 0), max(len(p.branchIDs.Get())-1, 0)) {
							return branchTitleOn
						}
						return branchTitleBtn
					})).OnClick(func() {
						if _, i, ok := p.branchAtPeek(stepID); ok {
							p.activeBranch.Set(i)
						}
					})
					ui.Spacer()
					a.speakButtonView("branch:"+stepID, func() string {
						if b, _, ok := p.branchAt(stepID); ok {
							return b.text
						}
						return ""
					}, "", false)
					ui.Button("").Label(func() string {
						if b, _, ok := p.branchAt(stepID); ok && b.name != "" {
							return locales.PanelCopyBranchAccessible(b.name)
						}
						return locales.PanelCopyBranchAccessible(initialName)
					}).Style(linkButton, s.Gap(4)).Children(func() {
						btnIcon(iconCopy)
						ui.Text(locales.PanelCopyBranch).Style(s.NoWrap(true), s.MaxLines(1))
					}).OnClick(func() {
						if b, i, ok := p.branchAtPeek(stepID); ok {
							p.activeBranch.Set(i)
							if b.text != "" {
								p.clip.SetText(b.text)
								a.flashCopied()
							}
						}
					})
				})
				branchText := ui.NewMemo(func() string {
					b, _, ok := p.branchAt(stepID)
					if !ok {
						return ""
					}
					return b.text
				})
				branchErr := ui.NewMemo(func() string {
					b, _, ok := p.branchAt(stepID)
					if !ok {
						return ""
					}
					return b.errText
				})
				ui.ScrollView().Ref(&splitScrollEl).TrackScroll(splitScroll).Style(s.Grow(1), s.Height(0)).Children(func() {
					ui.Column().Ref(&innerEl).Style(s.Width(s.Fill)).Children(func() {
						ui.DynamicOn(func() resultBodyKey {
							fsIdx := min(max(p.fontSize.Get(), 0), 2)
							b, _, ok := p.branchAt(stepID)
							if !ok {
								return resultBodyKey{kind: resultBodyEllipsis, fontSize: fsIdx}
							}
							if b.errText != "" {
								return resultBodyKey{kind: resultBodyError, fontSize: fsIdx}
							}
							busy := p.hereBusy.Get()
							branchRunning := busy && b.status == "running"
							if b.text != "" {
								if !busy && len(p.maskedItems.Get()) > 0 {
									return resultBodyKey{kind: resultBodyPrivacyRestored, fontSize: fsIdx}
								}
								return resultBodyKey{kind: resultBodyText, fontSize: fsIdx, streaming: branchRunning}
							}
							if b.status == "skipped" {
								return resultBodyKey{kind: resultBodySkipped, fontSize: fsIdx}
							}
							if branchRunning {
								return resultBodyKey{kind: resultBodyTTFT, fontSize: fsIdx}
							}
							if p.hereStopped.Get() {
								return resultBodyKey{kind: resultBodyStopped, fontSize: fsIdx}
							}
							return resultBodyKey{kind: resultBodyEllipsis, fontSize: fsIdx}
						}, func(k resultBodyKey) {
							fs := resultFontSizes[k.fontSize]
							switch k.kind {
							case resultBodyError:
								ui.Text(func() string { return locales.PanelErrorPrefix(branchErr.Get()) }).Selectable().Style(branchErrNotice, s.LineHeight(1.5))
							case resultBodyPrivacyRestored:
								ui.Dynamic(func() {
									renderRestoredPrivacyText(branchText.Get(), p.maskedItems.Get(), fs)
								})
							case resultBodyText:
								streamingResultText(branchText.Get, fs, k.streaming, p.motionEpoch)
							case resultBodySkipped:
								ui.Text(locales.PanelStepSkippedShort()).Selectable().Style(s.FontSize(fs), s.LineHeight(1.5))
							case resultBodyTTFT:
								ttftSkeletonView(p.motionEpoch, p.glassActive, p.motionStyle.Get)
							case resultBodyStopped:
								ui.Text(func() string {
									return locales.PanelStoppedEmptyBody(ui.ShortcutText(ui.Cmd, ui.KeyR))
								}).Style(s.FontSize(fs), s.LineHeight(1.5), s.TextColor(s.Palette.TextMuted))
							default:
								ui.Text("…").Selectable().Style(s.FontSize(fs), s.LineHeight(1.5))
							}
						})
					})
				})
			})
			if p.splitResultScrolls == nil {
				p.splitResultScrolls = map[string]panelScrollRegion{}
			}
			p.splitResultScrolls[stepID] = panelScrollRegion{el: splitScrollEl, scroll: splitScroll}
			ui.OnCleanup(func() {
				delete(p.splitResultScrolls, stepID)
			})
			attachSilkRailOver(cardEl, func() bool {
				pl := computePanelRailPlacement(p.busy.Get(), p.hereBusy.Get(), p.listShown(), len(p.branchIDs.Get()), p.parallelLayout.Get())
				b, _, ok := p.branchAt(stepID)
				return pl.SplitCards && ok && b.status == "running"
			}, func(r ui.Rect) ui.Rect {
				return ui.Rect{X: r.X + 12, Y: r.Y + r.H - 4, W: max(r.W-24, 0), H: 2}
			}, 0.42, true, p.motionEpoch, p.motionStyle.Get)
			if p.measure != nil {
				headSize := headEl.Size()
				innerSize := innerEl.Size()
				ui.Effect(func() {
					p.measure.splitHeadH[stepID] = headSize.Get().Height
					p.measure.splitBranchH[stepID] = innerSize.Get().Height
					p.syncHeight()
				})
				ui.OnCleanup(func() {
					delete(p.measure.splitHeadH, stepID)
					delete(p.measure.splitBranchH, stepID)
				})
			}
		})
	})
}

func (a *app) parallelTabsView() {
	p := a.panel
	var innerEl ui.Element
	activeBranchText := ui.NewMemo(func() string {
		o := p.outputs.Get()[p.key()]
		if len(o.branches) == 0 {
			return ""
		}
		idx := min(max(p.activeBranch.Get(), 0), len(o.branches)-1)
		return o.branches[idx].text
	})
	activeBranchErr := ui.NewMemo(func() string {
		o := p.outputs.Get()[p.key()]
		if len(o.branches) == 0 {
			return ""
		}
		idx := min(max(p.activeBranch.Get(), 0), len(o.branches)-1)
		return o.branches[idx].errText
	})
	ui.ScrollView().Ref(&p.tabsResultEl).TrackScroll(p.tabsResultScroll).Style(resultBox).Children(func() {
		ui.Column().Ref(&innerEl).Style(s.Width(s.Fill)).Children(func() {
			ui.DynamicOn(func() resultBodyKey {
				o := p.outputs.Get()[p.key()]
				fsIdx := min(max(p.fontSize.Get(), 0), 2)
				if len(o.branches) == 0 {
					return resultBodyKey{kind: resultBodyEllipsis, fontSize: fsIdx}
				}
				idx := min(max(p.activeBranch.Get(), 0), len(o.branches)-1)
				b := o.branches[idx]
				if b.errText != "" {
					return resultBodyKey{kind: resultBodyError, fontSize: fsIdx}
				}
				busy := p.hereBusy.Get()
				branchRunning := busy && b.status == "running"
				if b.text != "" {
					if !busy && len(p.maskedItems.Get()) > 0 {
						return resultBodyKey{kind: resultBodyPrivacyRestored, fontSize: fsIdx}
					}
					return resultBodyKey{kind: resultBodyText, fontSize: fsIdx, streaming: branchRunning}
				}
				if b.status == "skipped" {
					return resultBodyKey{kind: resultBodySkipped, fontSize: fsIdx}
				}
				if branchRunning {
					return resultBodyKey{kind: resultBodyTTFT, fontSize: fsIdx}
				}
				if p.hereStopped.Get() {
					return resultBodyKey{kind: resultBodyStopped, fontSize: fsIdx}
				}
				return resultBodyKey{kind: resultBodyEllipsis, fontSize: fsIdx}
			}, func(k resultBodyKey) {
				fs := resultFontSizes[k.fontSize]
				switch k.kind {
				case resultBodyError:
					ui.Text(func() string { return locales.PanelErrorPrefix(activeBranchErr.Get()) }).Selectable().Style(branchErrNotice, s.LineHeight(1.5))
				case resultBodyPrivacyRestored:
					ui.Dynamic(func() {
						renderRestoredPrivacyText(activeBranchText.Get(), p.maskedItems.Get(), fs)
					})
				case resultBodyText:
					streamingResultText(activeBranchText.Get, fs, k.streaming, p.motionEpoch)
				case resultBodySkipped:
					ui.Text(locales.PanelStepSkippedShort()).Selectable().Style(s.FontSize(fs), s.LineHeight(1.5))
				case resultBodyTTFT:
					ttftSkeletonView(p.motionEpoch, p.glassActive, p.motionStyle.Get)
				case resultBodyStopped:
					ui.Text(func() string {
						return locales.PanelStoppedEmptyBody(ui.ShortcutText(ui.Cmd, ui.KeyR))
					}).Style(s.FontSize(fs), s.LineHeight(1.5), s.TextColor(s.Palette.TextMuted))
				default:
					ui.Text("…").Selectable().Style(s.FontSize(fs), s.LineHeight(1.5))
				}
			})
		})
	})
	if p.measure != nil {
		innerSize := innerEl.Size()
		ui.Effect(func() {
			p.measure.tabsBodyH = innerSize.Get().Height
			p.syncHeight()
		})
		ui.OnCleanup(func() { p.measure.tabsBodyH = 0 })
	}
}

func (a *app) templateListView() {
	p := a.panel
	c := ui.Current()
	ui.Column().Style(s.Grow(1), s.Height(0)).Children(func() {
		ui.Row().Style(s.Direction(s.Horizontal), s.Padding(0, 16, 6, 16), s.Gap(8), s.Align(s.Center)).Children(func() {
			p.search = ui.TextInput(p.query).Placeholder(locales.PanelSearchFlows).Search().
				OnTextKey(func(k ui.TextKey) bool { return a.listKey(k) })
			p.search.Label(locales.PanelSearchFlows).Style(searchBox).AutoFocus()
			ui.Button("").Label(locales.PanelNewWithAI).Style(s.FontSize(12), s.Gap(5)).Children(func() {
				btnIcon(iconSparkles)
				ui.Text(func() string { return strings.TrimPrefix(locales.PanelNewWithAI(), "+ ") }).Style(s.NoWrap(true), s.MaxLines(1))
				ui.Show(func() bool { return cmdHeld(c) }, func() {
					ui.Text(ui.ShortcutText(ui.Cmd, ui.KeyN)).Style(kbdBadge)
				})
			}).OnClick(a.newTemplate)
		})
		ui.Divider()
		p.list = ui.List(p.shown, func(f core.Flow) string { return f.ID }, a.flowRow).
			Select(p.chosen).RowLabel(func(f core.Flow) string { return localizeFlow(f).Name }).
			RowStyle(s.Of(s.Padding(0), s.Background(s.Transparent))).
			OnActivate(func(f core.Flow) { a.useTemplate(f.ID) }).
			Style(listStyle)
		p.list.TrackScroll(p.listScroll)
		ui.Show(func() bool { return len(p.shown.Get()) == 0 }, func() {
			ui.Text(locales.PanelNoFlowsFound).Style(hint, s.Padding(16))
		})
	})
}

func (a *app) flowRow(f core.Flow, r ui.ListRow) {
	p := a.panel
	c := ui.Current()
	isMultiStep := len(f.Stages) > 1 || (len(f.Stages) == 1 && len(f.Stages[0].Steps) > 1)
	ui.Row().Style(s.Dynamic(func() s.Attr {
		if r.Selected() {
			return tplRowOn
		}
		return tplRow
	})).Children(func() {
		ui.Column().Style(s.Grow(1), s.Gap(2)).Children(func() {
			ui.Text(func() string { return localizeFlow(f).Name }).Style(tplName)
			ui.Text(func() string {
				lf := localizeFlow(f)
				if isMultiStep {
					if summary := flowStepsSummary(lf); summary != "" {
						return summary
					}
				}
				return lf.Description
			}).Style(tplDesc)
		})
		if slices.ContainsFunc(p.suggestedFlows.Peek(), func(x core.Flow) bool { return x.ID == f.ID }) {
			ui.Text(locales.PanelBadgeCurrentApp).Style(badgeAccent)
		}
		if f.Input == core.MediaImage {
			ui.Text(locales.PanelBadgeImage).Style(badge)
		} else {
			ui.Text(locales.PanelBadgeText).Style(badge)
		}
		if f.Builtin {
			ui.Text(locales.PanelBadgeBuiltin).Style(badge)
		} else {
			ui.Text(locales.PanelBadgeCustom).Style(badge)
		}
		ui.Show(func() bool { return r.Selected() && cmdHeld(c) }, func() {
			ui.Text(func() string {
				return locales.PanelKeyEdit(ui.ShortcutText(ui.Cmd, ui.KeyE))
			}).Style(kbdBadge)
		})
		ui.Show(func() bool {
			idx := slices.IndexFunc(p.flows.Get(), func(x core.Flow) bool { return x.ID == f.ID })
			return idx >= 0 && idx < 9
		}, func() {
			ui.Text(func() string {
				idx := slices.IndexFunc(p.flows.Get(), func(x core.Flow) bool { return x.ID == f.ID })
				if idx < 0 || idx >= 9 {
					return ""
				}
				return ui.ShortcutText(ui.Alt, ui.Key1+ui.Key(idx))
			}).Style(s.Dynamic(func() s.Attr {
				if altHeld(c) {
					return kbdBadge
				}
				return s.Of(hint, s.MinWidth(28), s.TextAlign(s.End))
			}))
		})
	})
}

func (a *app) footerView() {
	p := a.panel
	c := ui.Current()
	isIdleEmpty := func() bool {
		if p.listShown() || p.result.Get() != "" || p.hereBusy.Get() || strings.TrimSpace(p.input.Get()) != "" {
			return false
		}
		o := p.outputs.Get()[p.key()]
		return len(o.steps) == 0 && len(o.branches) == 0
	}
	keycapPair := func(key any, label func() string) {
		ui.Row().Style(s.Direction(s.Horizontal), s.Gap(4), s.Align(s.Center), s.NoShrink(true)).Children(func() {
			switch kv := key.(type) {
			case string:
				ui.Text(kv).Style(kbdKeycap)
			case func() string:
				ui.Text(kv).Style(kbdKeycap)
			}
			ui.Text(label).Style(hint, s.NoWrap(true))
		})
	}
	var footerEl ui.Element
	ui.Column().Ref(&footerEl).Style(s.Width(s.Fill), s.NoShrink(true)).Children(func() {
		ui.Show(func() bool { return !p.freeNoticeDismissed.Get() && !p.listShown() }, func() {
			ui.Row().Style(
				s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(8),
				s.Padding(6, 14), s.Background(s.Palette.Accent.Alpha(0.08)),
				s.BorderWidth(1, 0, 0, 0), s.BorderColor(s.Palette.Accent.Alpha(0.20)),
			).Children(func() {
				ui.Icon(iconShield).Style(s.Width(12), s.Height(12), s.TextColor(s.Palette.Accent), s.NoShrink(true))
				ui.Text(locales.PanelFreeNoticeOnce).Style(s.FontSize(11), s.TextColor(s.Palette.Text), s.Grow(1))
				ui.Button(locales.PanelFreeNoticeDismiss).Style(
					s.FontSize(11), s.FontWeight(s.Semibold), s.Padding(2, 9), s.Radius(999), s.MinHeight(22),
					s.NoShrink(true),
					s.Background(s.Palette.Accent), s.BorderColor(s.Palette.Accent), s.TextColor(s.Palette.AccentText),
					s.Hover(s.Background(s.Palette.AccentHover), s.BorderColor(s.Palette.AccentHover), s.TextColor(s.Palette.AccentText)),
					s.Pressed(s.Background(s.Palette.AccentPressed), s.BorderColor(s.Palette.AccentPressed), s.TextColor(s.Palette.AccentText)),
				).OnClick(func() {
					p.freeNoticeDismissed.Set(true)
					_ = a.workspace().DismissFreeNotice()
				})
			})
		})
		ui.Row().Style(footer).Children(func() {
		ui.Show(func() bool { return p.err.Get() != "" }, func() {
			ui.Text(p.err).Style(errorText)
		}, func() {
			ui.Text(func() string {
				if cmdHeld(c) {
					modesText := cmdModeRangeText(len(p.slots.Get()))
					if p.listShown() {
						return locales.PanelCmdHintList(
							modesText,
							ui.ShortcutText(ui.Cmd, ui.KeyE),
							ui.ShortcutText(ui.Cmd, ui.KeyN),
							ui.ShortcutText(ui.Cmd, ui.KeyComma),
							ui.ShortcutText(ui.Cmd, ui.KeyQ),
						)
					}
					return locales.PanelCmdHintWork(
						modesText,
						ui.ShortcutText(ui.Cmd|ui.Shift, ui.KeyC),
						ui.ShortcutText(ui.Cmd, ui.KeyComma),
						ui.ShortcutText(ui.Cmd, ui.KeyQ),
					)
				}
				if altHeld(c) {
					var parts []string
					if len(p.branchIDs.Get()) > 1 {
						parts = append(parts, locales.PanelAltHintBranches(
							ui.ShortcutText(ui.Alt, ui.KeyLeft),
							ui.ShortcutText(ui.Alt, ui.KeyRight),
						))
					}
					fs := p.flows.Get()
					limit := min(len(fs), 3)
					for i := range limit {
						parts = append(parts, ui.ShortcutText(ui.Alt, ui.Key1+ui.Key(i))+" "+localizeFlow(fs[i]).Name)
					}
					if len(parts) > 0 {
						out := strings.Join(parts, " · ")
						if len(fs) > limit {
							out += " …"
						}
						return out
					}
				}
				switch {
				case p.qrShortCircuited.Get() && len(p.codes.Get()) > 0:
					if b, _, _, ok := p.activeBarcodeGet(); ok {
						switch b.Kind {
						case core.BarcodeKindURL:
							return locales.PanelQRFooterURL(ui.ShortcutText(ui.Cmd, ui.KeyC))
						case core.BarcodeKindWiFi:
							return locales.PanelQRFooterWiFi(ui.ShortcutText(ui.Cmd, ui.KeyC))
						}
					}
					return locales.PanelQRFooterGeneric()
				case p.listShown():
					return locales.PanelFooterList(
						ui.ShortcutText(ui.Cmd, ui.KeyE),
						ui.ShortcutText(ui.Cmd, ui.KeyN),
					)
				case p.busy.Get():
					return locales.PanelFooterBusy(p.providerLabel.Get())
				case p.hereStopped.Get():
					return locales.PanelFooterStopped(p.providerLabel.Get(), ui.ShortcutText(ui.Cmd, ui.KeyR))
				case len(p.branchIDs.Get()) > 1:
					return locales.PanelFooterBranches(p.providerLabel.Get())
				case p.result.Get() != "":
					return p.providerLabel.Get()
				case isIdleEmpty():
					prov := p.providerLabel.Get()
					if prov != "" {
						return locales.PanelReadyTitle(appName()) + " · " + prov
					}
					return locales.PanelReadyTitle(appName())
				}
				return locales.PanelFooterIdle(p.providerLabel.Get())
			}).Style(s.Dynamic(func() s.Attr {
				if cmdHeld(c) || altHeld(c) {
					return kbdFooterHint
				}
				return s.Of(hint, s.Grow(1), s.SingleLine(true))
			}))
		})
		ui.Show(func() bool { return isIdleEmpty() && p.err.Get() == "" && !cmdHeld(c) && !altHeld(c) }, func() {
			ui.Row().Style(s.Direction(s.Horizontal), s.Gap(10), s.Align(s.Center), s.NoShrink(true)).Children(func() {
				keycapPair("Tab", locales.PanelKeySwitch)
				keycapPair("↵", locales.ShortcutRun)
				ui.Show(func() bool { return p.ocrKeys.Get() != "" }, func() {
					keycapPair(p.ocrKeys.Get, func() string {
						if fid := p.ocrShortcutFlowID.Get(); fid != "" {
							if name := flowNameByID(p.flows.Get(), fid); name != "" {
								return name
							}
						}
						return locales.PanelKeyCapture()
					})
				})
				keycapPair("Esc", locales.ShortcutClose)
			})
		})
		ui.Show(func() bool { return p.qrShortCircuited.Get() && len(p.codes.Get()) > 0 && !p.listShown() }, func() {
			ui.Text(func() string {
				o := p.outputs.Get()[p.key()]
				return qrElapsedStatsText(o.elapsedMs)
			}).Style(hint, s.NoShrink(true))
		})
		ui.Show(func() bool { return p.result.Get() != "" && !p.listShown() && !(p.qrShortCircuited.Get() && len(p.codes.Get()) > 0) }, func() {
			copyLabel := func() string {
				if p.copied.Get() {
					return locales.PanelCopied()
				}
				return locales.PanelCopyShortcut(ui.ShortcutText(ui.Cmd, ui.KeyC))
			}
			replaceLabel := func() string {
				return locales.PanelReplaceShortcut(ui.ShortcutText(ui.Cmd, ui.KeyEnter))
			}
			ui.Button("").Label(copyLabel).Style(s.Dynamic(func() s.Attr {
				if p.copied.Get() {
					return s.Of(copiedStyle, s.Gap(5))
				}
				if cmdHeld(c) {
					return s.Of(kbdBtnLit, s.Gap(5))
				}
				return s.Of(s.FontSize(12), s.Gap(5))
			})).Children(func() {
				ui.Icon(func() *ui.SVG {
					if p.copied.Get() {
						return iconCheck
					}
					return iconCopy
				}).Style(s.Width(13), s.Height(13), s.NoShrink(true))
				ui.Text(copyLabel).Style(s.NoWrap(true), s.MaxLines(1))
			}).OnClick(a.copyResult)
			ui.Show(p.fromSelection, func() {
				ui.Button("").Label(replaceLabel).Style(s.Dynamic(func() s.Attr {
					if cmdHeld(c) {
						return s.Of(kbdBtnLit, s.Gap(5))
					}
					return s.Of(s.FontSize(12), s.Gap(5))
				})).Children(func() {
					btnIcon(iconReplace)
					ui.Text(replaceLabel).Style(s.NoWrap(true), s.MaxLines(1))
				}).OnClick(a.replaceSource)
			})
		})
		ui.Show(func() bool {
			return !p.listShown() && !p.hereBusy.Get() && !(p.qrShortCircuited.Get() && len(p.codes.Get()) > 0) && (p.result.Get() != "" || p.hereStopped.Get() || p.err.Get() != "")
		}, func() {
			regenLabel := func() string {
				if (p.hereStopped.Get() || (p.err.Get() != "" && p.result.Get() == "")) && !cmdHeld(c) {
					return locales.PanelRerunEnterShortcut()
				}
				return locales.PanelRegenerateShortcut(ui.ShortcutText(ui.Cmd, ui.KeyR))
			}
			ui.Button("").Label(regenLabel).Style(s.Dynamic(func() s.Attr {
				if cmdHeld(c) {
					return s.Of(kbdBtnLit, s.Gap(5))
				}
				if (p.hereStopped.Get() || p.err.Get() != "") && p.result.Get() == "" {
					return s.Of(s.FontSize(12), s.Gap(5), s.BorderColor(s.Palette.Accent.Alpha(0.65)), s.TextColor(s.Palette.Accent))
				}
				return s.Of(s.FontSize(12), s.Gap(5))
			})).Children(func() {
				btnIcon(iconRefresh)
				ui.Text(regenLabel).Style(s.NoWrap(true), s.MaxLines(1))
			}).OnClick(a.regenerate)
		})
		})
	})
	if p.measure != nil {
		footerSize := footerEl.Size()
		ui.Effect(func() {
			p.measure.footerH = footerSize.Get().Height
			p.syncHeight()
		})
		ui.OnCleanup(func() { p.measure.footerH = 0 })
	}
}

// inputKey handles the keys of the input before it does.
func (a *app) inputKey(k ui.TextKey) bool {
	switch {
	case k.Key == ui.KeyEnter && k.Mods == 0:
		a.run()
	case k.Key == ui.KeyTab && (k.Mods == 0 || k.Mods == ui.Shift):
		by := 1
		if k.Mods == ui.Shift {
			by = -1
		}
		a.cycleMode(by)
	case k.Key == ui.KeyC && k.Mods == ui.Cmd:
		// Cmd+C copies the result unless text of the input is selected.
		if start, end := a.panel.field.TextSelection(); start != end || a.panel.result.Peek() == "" {
			return false
		}
		a.copyResult()
	case k.Key == ui.KeyP && k.Mods == ui.Cmd:
		a.togglePanelPin()
	case k.Key == ui.KeyS && k.Mods == ui.Cmd:
		a.toggleSpeakResult()
	case k.Key == ui.KeyS && k.Mods == (ui.Cmd|ui.Shift):
		a.toggleSpeakSource()
	default:
		return false
	}
	return true
}

// listKey handles the keys of the flow/template search.
func (a *app) listKey(k ui.TextKey) bool {
	p := a.panel
	switch {
	case k.Key == ui.KeyDown || k.Key == ui.KeyUp:
		fs := p.shown.Peek()
		if len(fs) == 0 {
			return true
		}
		i := slices.IndexFunc(fs, func(f core.Flow) bool { return f.ID == p.chosen.Peek() })
		if k.Key == ui.KeyDown {
			i++
		} else {
			i--
		}
		i = max(0, min(i, len(fs)-1))
		p.chosen.Set(fs[i].ID)
		if p.list != nil {
			p.list.ScrollTo(i, 0)
		}
	case k.Key == ui.KeyEnter && k.Mods == 0:
		if id := p.chosen.Peek(); id != "" {
			a.useTemplate(id)
		}
	case k.Key == ui.KeyE && k.Mods == ui.Cmd:
		a.editTemplate(p.chosen.Peek())
	case k.Key == ui.KeyN && k.Mods == ui.Cmd:
		a.newTemplate()
	case k.Key == ui.KeyTab && (k.Mods == 0 || k.Mods == ui.Shift):
		by := 1
		if k.Mods == ui.Shift {
			by = -1
		}
		a.cycleMode(by)
	default:
		return false
	}
	return true
}

func (a *app) editTemplate(id string) {
	if id != "" {
		a.openSettings(tabTemplates, id)
	}
}

func (a *app) newTemplate() { a.editTemplate(newTemplateID) }

const maxPreviewRunes = 240

func firstLine(s string) string {
	s = strings.TrimSpace(s)
	truncated := false
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		s = s[:i]
		truncated = true
	}
	// Cap rune length so huge single-line inputs (minified JSON, logs) never
	// force the text shaper to lay out tens of thousands of glyphs.
	if len(s) > maxPreviewRunes {
		n := 0
		for i := range s {
			if n == maxPreviewRunes {
				s = s[:i]
				truncated = true
				break
			}
			n++
		}
	}
	if truncated {
		return s + " …"
	}
	return s
}

func initialFlowSteps(f core.Flow) ([]stepView, []stepView) {
	var steps []stepView
	var firstStage []stepView
	for si, st := range f.Stages {
		for _, step := range st.Steps {
			name := strings.TrimSpace(step.Name)
			if name == "" {
				name = blockShortTitle(step.Block)
			}
			sv := stepView{stageIndex: si, id: step.ID, name: name, block: step.Block, status: "pending"}
			steps = append(steps, sv)
			if si == 0 {
				firstStage = append(firstStage, sv)
			}
		}
	}
	return steps, firstStage
}

func stepsOfStage(steps []stepView, stageIndex int) []stepView {
	var out []stepView
	for _, st := range steps {
		if st.stageIndex == stageIndex {
			out = append(out, st)
		}
	}
	return out
}

func stepViewsFromResults(res []core.StepResult) []stepView {
	out := make([]stepView, len(res))
	for i, r := range res {
		status := "done"
		errText := ""
		switch {
		case r.Skipped:
			status = "skipped"
		case r.Err != nil:
			status = "error"
			errText = localizeCoreError(r.Err)
		}
		name := r.StepName
		if name == "" {
			name = blockShortTitle(r.Block)
		}
		out[i] = stepView{
			stageIndex: r.StageIndex, id: r.StepID, name: name, block: r.Block,
			status: status, text: r.Output, errText: errText, elapsed: r.Elapsed,
		}
	}
	return out
}

// runLabelForFlow returns the human result heading for f with current runtime dials.
func (a *app) runLabelForFlow(f core.Flow, input core.FlowInput) string {
	switch f.ID {
	case "builtin.translate":
		return locales.PanelResultTranslate(input.TargetLang)
	case "builtin.rewrite":
		if input.RewriteStyle != nil && *input.RewriteStyle >= 0 && *input.RewriteStyle < len(rewriteStyles) {
			return locales.PanelResultRewrite(localizedRewriteStyleName(*input.RewriteStyle))
		}
		return locales.PanelResultRewriteCustom()
	}
	if name := localizeFlow(f).Name; name != "" {
		return name
	}
	return locales.PanelResultTranslate(input.TargetLang)
}

// runCaptureFlowForSlot runs the slot's configured image OCR flow on img.
// resolveCaptureFlow picks the image-input OCR flow to run for a screenshot
// capture. When the panel has no dedicated screenshot slot and falls back to a
// text-only custom pipeline tab, it still resolves an OCR flow (never feeding a
// raw screenshot into a text-only pipeline).
func (a *app) resolveCaptureFlow(sl core.PanelSlot, requestedFlowID string) core.Flow {
	fs := a.panel.flows.Peek()
	if requestedFlowID != "" {
		if f, ok := flowByID(fs, requestedFlowID); ok {
			return f
		}
	}
	if sl.InputSource.Kind == core.InputScreenshot || (sl.Kind == core.SlotKindFlow && flowIsImage(fs, sl.FlowID)) {
		if f, ok := flowByID(fs, a.panel.effectiveFlowID(sl, false)); ok && core.FlowIsImageInput(f) {
			return f
		}
	}
	for _, id := range []string{a.panel.ocrFlowID.Peek(), a.config().OCRFlowID, core.DefaultConfig().OCRFlowID} {
		if id == "" {
			continue
		}
		if f, ok := flowByID(fs, id); ok && core.FlowIsImageInput(f) {
			return f
		}
	}
	if f, ok := flowByID(fs, core.DefaultConfig().OCRFlowID); ok {
		return f
	}
	for _, f := range fs {
		if core.FlowIsImageInput(f) {
			return f
		}
	}
	return core.Flow{}
}

// imageFlowsForHUD returns up to 3 image-input flows for the capture HUD pill,
// placing active first so the user always sees which OCR pipeline will run.
func (a *app) imageFlowsForHUD(active core.Flow) []core.Flow {
	fs := a.panel.flows.Peek()
	out := make([]core.Flow, 0, 3)
	if active.ID != "" {
		out = append(out, active)
	}
	for _, f := range fs {
		if len(out) >= 3 {
			break
		}
		if !core.FlowIsImageInput(f) || f.ID == active.ID {
			continue
		}
		out = append(out, f)
	}
	return out
}

func (a *app) runCaptureFlowForSlot(slotID, flowID string, img []byte) {
	p := a.panel
	sl, _, ok := p.slotByIDPeek(slotID)
	if !ok {
		sl, _ = p.activeSlotPeek()
		slotID = sl.ID
	}
	f := a.resolveCaptureFlow(sl, flowID)
	if f.ID != "" {
		p.ocrFlowID.Set(f.ID)
		p.ocrFlowName.Set(f.Name)
	}
	src := core.SourceContext{Origin: core.OriginCapture}
	p.source = src
	sess := p.sessionFor(sl)
	sess.source = src
	sess.lastImage = append([]byte(nil), img...)
	a.runFlowInPanel(slotID, f, core.FlowInput{
		Image:      append([]byte(nil), img...),
		TargetLang: p.target.Peek(),
		Source:     src,
	}, true)
}

// islandRunDescriptor builds the Dynamic Island's compact wing tag, floating
// title, and expanded header title for a running flow.
func islandRunDescriptor(f core.Flow, label string, isCapture bool, steps, branches []stepView) (islandRunKind, string, string, string) {
	title := strings.TrimSpace(label)
	if title == "" {
		title = strings.TrimSpace(f.Name)
	}
	if len(branches) > 1 {
		n := len(branches)
		return islandRunParallel, locales.IslandWingBranches(n), locales.IslandFloatingParallel(n), title
	}
	if len(steps) > 1 {
		activeIdx := 1
		for i, st := range steps {
			if st.status == "running" {
				activeIdx = i + 1
				break
			}
			if st.status == "done" || st.status == "skipped" || st.status == "error" {
				activeIdx = min(i+2, len(steps))
			}
		}
		wing := fmt.Sprintf("%d/%d", activeIdx, len(steps))
		return islandRunPipeline, wing, locales.IslandFloatingSteps(activeIdx, len(steps)), title
	}
	if isCapture || core.FlowIsImageInput(f) || (len(steps) == 1 && steps[0].block == "ocr") {
		return islandRunOCR, locales.IslandWingOCR(), locales.IslandFloatingOCR(), title
	}
	if f.ID == "builtin.rewrite" || core.FlowUsesRuntimeRewriteStyle(f) {
		return islandRunText, locales.IslandWingRewrite(), locales.IslandFloatingRewrite(), title
	}
	if f.ID == "builtin.translate" || (len(steps) == 1 && steps[0].block == "translate") {
		return islandRunText, locales.IslandWingTranslate(), locales.IslandFloatingTranslate(), title
	}
	return islandRunText, locales.IslandWingRunning(), locales.IslandFloatingRunning(), title
}

// runFlowInPanel executes f through Workspace.RunFlow, streaming step progress
// and parallel branch outputs cleanly into slotID's isolated session & outputs.
func (a *app) runFlowInPanel(slotID string, f core.Flow, input core.FlowInput, isCapture bool) {
	p := a.panel
	if p.cancel != nil {
		p.cancel()
	}
	sl, _, ok := p.slotByIDPeek(slotID)
	if !ok {
		sl, _ = p.activeSlotPeek()
		slotID = sl.ID
	}
	label := a.runLabelForFlow(f, input)
	usesRewrite := core.FlowUsesRuntimeRewriteStyle(f)
	styleVal := len(rewriteStyles)
	if input.RewriteStyle != nil {
		styleVal = *input.RewriteStyle
	}
	activeKey := p.keyFor(slotID, f.ID, input.TargetLang, styleVal, input.RewriteInstruction, input.Text, usesRewrite)
	p.gen++
	gen := p.gen
	ctx, cancel := context.WithCancel(context.Background())
	p.cancel = cancel
	initSteps, initBranches := initialFlowSteps(f)
	p.updateOutput(activeKey, func(output) output {
		return output{label: label, flowID: f.ID, steps: initSteps, branches: initBranches}
	})
	p.activeBranch.Set(0)
	p.inspectStep.Set("")
	p.privacyDrawerOpen.Set(false)
	p.privacyShowMasked.Set(false)
	p.privacyAllowToast.Set("")
	p.resetQRTransientState()
	p.err.Set("")
	if isCapture {
		p.status.Set(locales.PanelStatusRecognizing())
	} else {
		p.status.Set(locales.PanelStatusGenerating())
	}
	p.runKey.Set(activeKey)
	p.busy.Set(true)
	p.sourceOpen.Set(false)
	if a.island != nil {
		kind, wingTag, floatingTitle, runTitle := islandRunDescriptor(f, label, isCapture, initSteps, initBranches)
		a.island.onRunStart(islandRunInfo{
			Gen:           gen,
			Kind:          kind,
			WingTag:       wingTag,
			FloatingTitle: floatingTitle,
			Title:         runTitle,
			Steps:         initSteps,
			Branches:      initBranches,
		})
	}
	post := p.post
	start := time.Now()
	flowCopy := f
	isMulti := len(initSteps) > 1
	pushIslandProgress := func() {
		if a.island == nil {
			return
		}
		if cur, ok := p.outputs.Peek()[activeKey]; ok {
			kind, wingTag, floatingTitle, runTitle := islandRunDescriptor(flowCopy, label, isCapture, cur.steps, cur.branches)
			a.island.onRunProgress(islandRunInfo{
				Gen: gen, Kind: kind, WingTag: wingTag, FloatingTitle: floatingTitle, Title: runTitle,
				Snippet: cur.text, Steps: cur.steps, Branches: cur.branches,
			})
		}
	}
	go func() {
		defer cancel()
		runFn := a.workspace().RunFlow
		if flowHasElevated(flowCopy) {
			runFn = a.kernel.RunFlowAdmin
		}
		res, err := runFn(ctx, core.FlowRequest{Inline: &flowCopy, Input: input}, func(ev core.FlowEvent) {
			post(func() {
				if p.gen != gen {
					return
				}
				switch ev.Kind {
				case core.EventStageStart:
					p.updateOutput(activeKey, func(o output) output {
						if br := stepsOfStage(o.steps, ev.StageIndex); len(br) > 0 {
							o.branches = br
						}
						return o
					})
					pushIslandProgress()
				case core.EventStepStart:
					if isCapture && ev.Block == "ocr" {
						p.status.Set(locales.PanelStatusRecognizing())
					} else if ev.Block == "speak" {
						p.status.Set(locales.PanelStatusSpeaking())
					} else if ev.StepName != "" && isMulti {
						p.status.Set(ev.StepName + "…")
					}
					p.updateOutput(activeKey, func(o output) output {
						for i := range o.steps {
							if o.steps[i].id == ev.StepID {
								o.steps[i].status = "running"
							}
						}
						for i := range o.branches {
							if o.branches[i].id == ev.StepID {
								o.branches[i].status = "running"
							}
						}
						if ev.Block == "speak" && o.text == "" && strings.TrimSpace(input.Text) != "" {
							o.text = input.Text
						}
						return o
					})
					pushIslandProgress()
				case core.EventStepDelta:
					p.updateOutput(activeKey, func(o output) output {
						for i := range o.steps {
							if o.steps[i].id == ev.StepID {
								o.steps[i].text += ev.Delta
							}
						}
						for i := range o.branches {
							if o.branches[i].id == ev.StepID {
								o.branches[i].text += ev.Delta
							}
						}
						if len(o.branches) <= 1 {
							o.text += ev.Delta
						} else {
							for _, b := range o.branches {
								if b.text != "" {
									o.text = b.text
									break
								}
							}
						}
						return o
					})
					if a.island != nil {
						if cur, ok := p.outputs.Peek()[activeKey]; ok {
							a.island.onRunDelta(gen, cur.text, cur.branches)
						}
					}
				case core.EventStepDone:
					if isCapture && ev.Block == "ocr" {
						// Store OCR text ONLY in this screenshot slot's session; never overwrite sharedInput!
						sess := p.sessionFor(sl)
						sess.input = ev.Output
						sess.lastOCRText = ev.Output
						if p.activeSlotID.Peek() == slotID {
							p.input.Set(ev.Output)
							p.lastOCRText = ev.Output
						}
						newKey := p.keyFor(slotID, f.ID, input.TargetLang, styleVal, input.RewriteInstruction, ev.Output, usesRewrite)
						if newKey != activeKey {
							p.moveOutputKey(activeKey, newKey)
							activeKey = newKey
						}
					}
					p.updateOutput(activeKey, func(o output) output {
						for i := range o.steps {
							if o.steps[i].id == ev.StepID {
								o.steps[i].status = "done"
								o.steps[i].text = ev.Output
								o.steps[i].elapsed = ev.Elapsed
							}
						}
						for i := range o.branches {
							if o.branches[i].id == ev.StepID {
								o.branches[i].status = "done"
								o.branches[i].text = ev.Output
								o.branches[i].elapsed = ev.Elapsed
							}
						}
						if len(o.branches) <= 1 {
							o.text = ev.Output
						} else if o.branches[0].id == ev.StepID || o.text == "" {
							o.text = ev.Output
						}
						if len(ev.MaskedItems) > 0 {
							o.maskedItems = core.MergePrivacyMaskItems(o.maskedItems, ev.MaskedItems)
							o.maskedCount = len(o.maskedItems)
						} else if ev.MaskedCount > o.maskedCount {
							o.maskedCount = ev.MaskedCount
						}
						if ev.MaskedInput != "" && o.maskedInput == "" {
							o.maskedInput = ev.MaskedInput
						}
						if ev.SentImageToAI {
							o.sentImageToAI = true
						}
						if len(ev.Codes) > 0 {
							o.codes = append([]core.Barcode(nil), ev.Codes...)
						}
						if ev.QRShortCircuited {
							o.qrShortCircuited = true
							o.label = locales.PanelQRHeading()
						}
						return o
					})
					pushIslandProgress()
				case core.EventStepSkip:
					p.updateOutput(activeKey, func(o output) output {
						for i := range o.steps {
							if o.steps[i].id == ev.StepID {
								o.steps[i].status = "skipped"
							}
						}
						for i := range o.branches {
							if o.branches[i].id == ev.StepID {
								o.branches[i].status = "skipped"
							}
						}
						return o
					})
					pushIslandProgress()
				case core.EventStepError:
					errMsg := ""
					if ev.Err != nil {
						errMsg = localizeCoreError(ev.Err)
					}
					p.updateOutput(activeKey, func(o output) output {
						for i := range o.steps {
							if o.steps[i].id == ev.StepID {
								o.steps[i].status = "error"
								o.steps[i].errText = errMsg
								o.steps[i].elapsed = ev.Elapsed
							}
						}
						for i := range o.branches {
							if o.branches[i].id == ev.StepID {
								o.branches[i].status = "error"
								o.branches[i].errText = errMsg
								o.branches[i].elapsed = ev.Elapsed
							}
						}
						return o
					})
					pushIslandProgress()
				}
			})
		})
		elapsed := res.Elapsed
		if elapsed == 0 {
			elapsed = time.Since(start)
		}
		post(func() {
			if p.gen != gen {
				return
			}
			p.busy.Set(false)
			p.runKey.Set("")
			p.cancel = nil
			if len(res.MaskedItems) > 0 || res.MaskedCount > 0 || res.MaskedInput != "" || res.SentImageToAI {
				p.updateOutput(activeKey, func(o output) output {
					if len(res.MaskedItems) > 0 {
						o.maskedItems = core.MergePrivacyMaskItems(o.maskedItems, res.MaskedItems)
						o.maskedCount = len(o.maskedItems)
					} else if res.MaskedCount > o.maskedCount {
						o.maskedCount = res.MaskedCount
					}
					if res.MaskedInput != "" {
						o.maskedInput = res.MaskedInput
					}
					if res.SentImageToAI {
						o.sentImageToAI = true
					}
					return o
				})
			}
			clearRunningStatuses := func(nextStatus string) {
				p.updateOutput(activeKey, func(o output) output {
					for i := range o.steps {
						if o.steps[i].status == "running" {
							o.steps[i].status = nextStatus
						}
					}
					for i := range o.branches {
						if o.branches[i].status == "running" {
							o.branches[i].status = nextStatus
						}
					}
					return o
				})
			}
			switch {
			case errors.Is(err, context.Canceled):
				clearRunningStatuses("")
				p.updateOutput(activeKey, func(o output) output {
					o.stopped = true
					return o
				})
				p.status.Set(locales.PanelStatusStopped())
				if a.island != nil {
					a.island.onRunStopped(gen)
				}
			case err != nil:
				clearRunningStatuses("error")
				p.updateOutput(activeKey, func(o output) output {
					o.stopped = false
					return o
				})
				p.status.Set("")
				var uiErr string
				if errors.Is(err, core.ErrEmptyOCR) {
					uiErr = localizeCoreError(core.ErrEmptyOCR)
				} else if isCapture && strings.TrimSpace(p.input.Peek()) == "" {
					uiErr = locales.PanelErrOCRFailed(localizeCoreError(err))
				} else {
					uiErr = localizeCoreError(err)
				}
				p.err.Set(uiErr)
				if p.result.Peek() == "" {
					p.sourceOpen.Set(true)
				}
				if a.island != nil {
					a.island.onRunError(gen, uiErr, elapsed)
				}
			default:
				finalOut := res.FinalText
				if finalOut == "" {
					for _, b := range res.Branches {
						if b.Output != "" {
							finalOut = b.Output
							break
						}
					}
				}
				p.sessionFor(sl).lastOutputText = finalOut
				p.updateOutput(activeKey, func(o output) output {
					o.stopped = false
					o.text = res.FinalText
					o.elapsedMs = elapsed.Milliseconds()
					if len(res.Codes) > 0 {
						o.codes = append([]core.Barcode(nil), res.Codes...)
					}
					if res.QRShortCircuited {
						o.qrShortCircuited = true
						o.label = locales.PanelQRHeading()
					}
					if len(res.Steps) > 0 {
						o.steps = stepViewsFromResults(res.Steps)
					}
					if len(res.Branches) > 0 {
						o.branches = stepViewsFromResults(res.Branches)
					}
					return o
				})
				if isMulti {
					doneCount := 0
					for _, st := range res.Steps {
						if !st.Skipped && st.Err == nil {
							doneCount++
						}
					}
					p.status.Set(locales.PanelStatusStepsDone(doneCount, fmt.Sprintf("%.1f", elapsed.Seconds())))
				} else {
					p.status.Set(locales.PanelStatusDone(fmt.Sprintf("%.1f", elapsed.Seconds())))
				}
				if a.island != nil {
					if res.QRShortCircuited && len(res.Codes) > 0 {
						copyVal, _, summary := quickCopyForBarcode(res.Codes[0])
						a.island.onRunDoneSummary(gen, summary, copyVal, elapsed)
					} else if core.BarcodeContainsSensitiveSecret(res.Codes) {
						a.island.onRunDoneSummary(gen, core.RedactBarcodeSecrets(finalOut), finalOut, elapsed)
					} else {
						a.island.onRunDone(gen, finalOut, elapsed)
					}
				}
				if !res.QRShortCircuited && !core.BarcodeContainsSensitiveSecret(res.Codes) && !flowHasSpeakBlock(flowCopy) {
					if autoMode := a.config().EffectiveTTSSettings().AutoSpeak; autoMode != core.TTSAutoOff {
						srcText := strings.TrimSpace(input.Text)
						if srcText == "" {
							srcText = strings.TrimSpace(p.input.Peek())
						}
						if core.IsShortAutoSpeakText(srcText) {
							switch autoMode {
							case core.TTSAutoSource:
								a.speakText("source", srcText)
							case core.TTSAutoResult:
								if strings.TrimSpace(finalOut) != "" {
									a.speakText("result", finalOut)
								}
							}
						}
					}
				}
			}
		})
	}()
}

// run executes the active slot's flow on its current input, streaming the
// reply into the slot's output map.
func (a *app) run() {
	p := a.panel
	if p.listShownPeek() {
		return
	}
	sl, ok := p.activeSlotPeek()
	if !ok {
		return
	}
	p.saveActiveSession()
	text := strings.TrimSpace(p.input.Peek())
	source := p.source
	if source.Origin == "" {
		source.Origin = core.OriginManual
	}
	target := p.target.Peek()

	f, hasFlow := p.activeFlowPeek()
	if !hasFlow {
		if sl.Kind == core.SlotKindLibrary {
			p.err.Set(locales.PanelErrFlowNotFound())
			return
		}
		f, hasFlow = flowByID(p.flows.Peek(), "builtin.translate")
		if !hasFlow {
			p.err.Set(locales.PanelErrFlowNotFound())
			return
		}
	}

	if sl.InputSource.Kind == core.InputScreenshot || core.FlowIsImageInput(f) {
		if text != "" && (len(p.lastImage) == 0 || text != p.lastOCRText) {
			prevCodes := append([]core.Barcode(nil), p.codes.Peek()...)
			if cont, ok := flowAfterLeadingOCR(f); ok {
				a.runFlowInPanel(sl.ID, cont, core.FlowInput{
					Text:       text,
					Image:      p.lastImage,
					TargetLang: target,
					Source:     source,
				}, false)
				if rk := p.runKey.Peek(); rk != "" && len(prevCodes) > 0 {
					p.updateOutput(rk, func(o output) output {
						o.codes = prevCodes
						o.qrShortCircuited = false
						return o
					})
				}
				return
			}
			// OCR-only flow with edited text: fall back to builtin.translate while
			// preserving the slot's effective flow key so p.key() renders the reply.
			if tr, ok := inlineTranslateFlowForKey(p.effectiveFlowID(sl, false), p.flows.Peek()); ok {
				a.runFlowInPanel(sl.ID, tr, core.FlowInput{
					Text:       text,
					TargetLang: target,
					Source:     source,
				}, false)
				if rk := p.runKey.Peek(); rk != "" && len(prevCodes) > 0 {
					p.updateOutput(rk, func(o output) output {
						o.codes = prevCodes
						o.qrShortCircuited = false
						return o
					})
				}
			}
			return
		}
		if len(p.lastImage) > 0 {
			a.runCaptureFlowForSlot(sl.ID, f.ID, p.lastImage)
			return
		}
		return
	}

	if text == "" {
		return
	}
	in := core.FlowInput{
		Text:       text,
		Image:      p.lastImage,
		TargetLang: target,
		Source:     source,
	}
	if core.FlowUsesRuntimeRewriteStyle(f) {
		styleIdx := p.style.Peek()
		if styleIdx < len(rewriteStyles) {
			in.RewriteStyle = &styleIdx
		} else {
			in.RewriteInstruction = p.custom.Peek()
		}
	}
	a.runFlowInPanel(sl.ID, f, in, false)
}

func (a *app) regenerate() {
	if !a.panel.listShownPeek() {
		a.run()
	}
}

func (a *app) stop() {
	if a.isRunningFinalSpeakOnly() {
		a.stopTTS()
		return
	}
	if p := a.panel; p.cancel != nil {
		p.cancel()
	}
}

// escape stops the reply being streamed, leaves the flow list or active flow,
// or hides the panel.
func (a *app) escape() {
	p := a.panel
	if p.uiCtx != nil && (p.uiCtx.FocusInOverlay() || p.uiCtx.PopoverMenuOpen()) {
		return
	}
	sl, ok := p.activeSlotPeek()
	switch {
	case p.historyOpen.Peek():
		if a.isSpeaking() {
			a.stopTTS()
			return
		}
		p.historyOpen.Set(false)
		p.focus()
	case a.isRunningFinalSpeakOnly():
		a.stopTTS()
	case p.busy.Peek() && p.cancel != nil:
		p.cancel()
	case a.isSpeaking():
		a.stopTTS()
	case p.qrConfirmScheme.Peek() != "":
		p.qrConfirmScheme.Set("")
	case p.qrInspectOverlay.Peek():
		p.qrInspectOverlay.Set(false)
		p.qrRevealSecret.Set(false)
	case ok && sl.Kind == core.SlotKindLibrary && p.template.Peek() != "":
		a.selectSlot(sl.ID)
	case p.listShownPeek():
		for _, cand := range p.slots.Peek() {
			if cand.Kind != core.SlotKindLibrary {
				p.activateSlotState(cand.ID, false)
				return
			}
		}
		a.hide()
	default:
		if p.pinned.Peek() {
			a.setPanelPinned(false)
		}
		a.hide()
	}
}

func (a *app) copyResult() {
	if r := a.panel.result.Peek(); r != "" {
		a.panel.clip.SetText(r)
		a.flashCopied()
	}
}

// flashCopied shows 已复制 on the copy button briefly.
func (a *app) flashCopied() {
	p := a.panel
	p.copied.Set(true)
	post := p.post
	time.AfterFunc(1500*time.Millisecond, func() {
		post(func() { p.copied.Set(false) })
	})
}

func (a *app) copySource() {
	if t := a.panel.input.Peek(); t != "" {
		a.panel.clip.SetText(t)
		a.panel.status.Set(locales.PanelStatusSourceCopied())
	}
}

// replaceSource puts the result in place of the selection it came from.
func (a *app) replaceSource() {
	p := a.panel
	r := p.result.Peek()
	if r == "" || !p.fromSelection.Peek() || p.busy.Peek() {
		return
	}
	yieldPanelKeyFocus(a.panelWin)
	a.hide()
	go func() {
		// The app the text came from takes the keyboard back as the panel
		// hides.
		time.Sleep(120 * time.Millisecond)
		if err := pasteText(a.desk, a.clip, r); err != nil {
			a.onPanel(func() {
				p.err.Set(locales.PanelErrReplaceFailed(err.Error()))
				a.show()
			})
		}
	}()
}

// toggleQuickHistory switches the panel between its normal work view and the
// inline Quick History browser (⌘H, Stitch Round 11 23c).
func (a *app) toggleQuickHistory() {
	p := a.panel
	next := !p.historyOpen.Peek()
	p.historyOpen.Set(next)
	if next {
		a.refreshQuickHistory()
		if p.historySearch != nil {
			p.historySearch.Focus()
		}
	} else {
		p.focus()
	}
}

func (a *app) refreshQuickHistory() {
	p := a.panel
	q := core.HistoryQuery{
		Text:  p.historyQuery.Peek(),
		Limit: 40,
	}
	switch p.historyFilter.Peek() {
	case "starred":
		q.Filter = "starred"
	case "app":
		if p.source.AppID != "" {
			q.AppID = p.source.AppID
		} else if p.source.AppName != "" {
			q.AppName = p.source.AppName
		}
	default:
		q.Filter = "all"
	}
	items := a.kernel.ListHistory(q)
	p.historyItems.Set(items)
	sel := p.historySelectedID.Peek()
	if sel == "" || !slices.ContainsFunc(items, func(e core.HistoryEntry) bool { return e.ID == sel }) {
		if len(items) > 0 {
			p.historySelectedID.Set(items[0].ID)
		} else {
			p.historySelectedID.Set("")
		}
	}
}

func (a *app) selectedQuickHistoryPeek() (core.HistoryEntry, bool) {
	p := a.panel
	sel := p.historySelectedID.Peek()
	for _, e := range p.historyItems.Peek() {
		if e.ID == sel {
			return e, true
		}
	}
	return core.HistoryEntry{}, false
}

func (a *app) quickHistoryKey(k ui.TextKey) bool {
	p := a.panel
	items := p.historyItems.Peek()
	switch {
	case k.Key == ui.KeyDown || k.Key == ui.KeyUp:
		if len(items) == 0 {
			return true
		}
		idx := slices.IndexFunc(items, func(e core.HistoryEntry) bool { return e.ID == p.historySelectedID.Peek() })
		if idx < 0 {
			idx = 0
		} else if k.Key == ui.KeyDown {
			idx = min(idx+1, len(items)-1)
		} else {
			idx = max(idx-1, 0)
		}
		p.historySelectedID.Set(items[idx].ID)
		return true
	case k.Key == ui.KeyEnter && k.Mods == ui.Cmd:
		if e, ok := a.selectedQuickHistoryPeek(); ok {
			a.loadHistoryEntryIntoPanel(e)
		}
		return true
	case k.Key == ui.KeyEnter && k.Mods == 0:
		if e, ok := a.selectedQuickHistoryPeek(); ok && strings.TrimSpace(e.OutputText) != "" {
			p.clip.SetText(e.OutputText)
			a.flashCopied()
			if isEntryRedacted(e) {
				p.status.Set(locales.HistoryRedactedNotice())
			}
		}
		return true
	case k.Key == ui.KeyS && k.Mods == ui.Cmd:
		a.toggleSpeakResult()
		return true
	case k.Key == ui.KeyS && k.Mods == (ui.Cmd|ui.Shift):
		a.toggleSpeakSource()
		return true
	case k.Key == ui.KeyEscape:
		if a.isSpeaking() {
			a.stopTTS()
			return true
		}
		p.historyOpen.Set(false)
		p.focus()
		return true
	}
	return false
}

// loadHistoryEntryIntoPanel restores a history entry's source text (and saved
// screenshot PNG if present) into the central panel so the user can re-run it
// with another target language or pipeline.
func (a *app) loadHistoryEntryIntoPanel(entry core.HistoryEntry) {
	p := a.panel
	var img []byte
	if entry.ImageFile != "" {
		if raw, err := a.kernel.ReadHistoryImage(entry.ID); err == nil && len(raw) > 0 {
			img = raw
		}
	}
	a.onPanel(func() {
		p.historyOpen.Set(false)
		p.resetQRTransientState()
		if entry.Kind == core.HistoryKindOCR || len(img) > 0 {
			if sl, _, ok := p.findScreenshotSlot(); ok {
				p.activateSlotState(sl.ID, false)
			}
			p.lastImage = img
			p.lastOCRText = entry.InputText
		} else {
			if sl, _, ok := p.findSlotForSelection(); ok {
				p.activateSlotState(sl.ID, false)
			}
		}
		p.source = entry.Source
		p.sourceAppName.Set(entry.Source.AppName)
		p.input.Set(entry.InputText)
		p.fromSelection.Set(false)
		p.sourceOpen.Set(true)
		p.err.Set("")
		if isEntryRedacted(entry) {
			p.status.Set(locales.HistoryRedactedNotice())
		} else {
			p.status.Set("")
		}
		p.saveActiveSession()
		a.show()
	})
}

func (a *app) quickHistoryView() {
	p := a.panel
	ui.Column().Style(s.Grow(1), s.Height(0), s.Width(s.Fill)).Children(func() {
		ui.Divider()
		// Inline search bar + quick filter chips
		ui.Row().Style(s.Direction(s.Horizontal), s.Padding(8, 14), s.Gap(8), s.Align(s.Center), s.Width(s.Fill)).Children(func() {
			p.historySearch = ui.TextInput(p.historyQuery).Placeholder(locales.PanelHistorySearch).Search().
				OnTextKey(func(k ui.TextKey) bool { return a.quickHistoryKey(k) })
			p.historySearch.Label(locales.PanelHistorySearch).Style(s.Grow(1), s.FontSize(13), s.Background(s.Transparent), s.BorderColor(s.Transparent), s.Focused(s.BorderColor(s.Transparent))).AutoFocus()

			ui.Button(locales.PanelHistoryFilterAll).Style(s.Dynamic(func() s.Attr {
				if p.historyFilter.Get() == "all" {
					return chipOn
				}
				return chip
			})).OnClick(func() { p.historyFilter.Set("all") })

			ui.Button(locales.PanelHistoryFilterStarred).Style(s.Dynamic(func() s.Attr {
				if p.historyFilter.Get() == "starred" {
					return chipOn
				}
				return chip
			})).OnClick(func() { p.historyFilter.Set("starred") })

			ui.Show(func() bool { return p.sourceAppName.Get() != "" }, func() {
				ui.Button(func() string { return locales.PanelHistoryFilterApp(p.sourceAppName.Get()) }).Style(s.Dynamic(func() s.Attr {
					if p.historyFilter.Get() == "app" {
						return chipOn
					}
					return chip
				})).OnClick(func() { p.historyFilter.Set("app") })
			})
		})
		ui.Divider()

		// Two-column quick browse body (42% list / 58% preview)
		ui.Row().Style(s.Direction(s.Horizontal), s.Grow(1), s.Height(0), s.Width(s.Fill)).Children(func() {
			// Left list
			ui.ScrollView().Ref(&p.qhistListEl).TrackScroll(p.qhistListScroll).Style(s.Width(275), s.NoShrink(true), s.Height(s.Fill), s.Padding(8, 8), s.Gap(4), s.BorderWidth(0, 1, 0, 0), s.BorderColor(s.Palette.Border)).Children(func() {
				ui.Dynamic(func() {
					items := p.historyItems.Get()
					selID := p.historySelectedID.Get()
					if len(items) == 0 {
						ui.Text(locales.PanelHistoryEmpty()).Style(hint, s.Padding(16, 10))
						return
					}
					now := time.Now()
					ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
						for _, item := range items {
							e := item
							rowSt := s.Of(s.Width(s.Fill), s.Padding(8, 10), s.Radius(8), s.Gap(3), s.Align(s.Start), s.Background(s.Transparent), s.BorderWidth(1), s.BorderColor(s.Transparent), s.Hover(s.Background(s.Palette.SurfaceHover)))
							if e.ID == selID {
								rowSt = s.Of(rowSt, s.Background(s.Palette.Accent.Alpha(0.11)), s.BorderColor(s.Palette.Accent.Alpha(0.45)))
							}
							metaParts := []string{e.Title}
							if orig := historyOriginBadge(e); orig != "" {
								metaParts = append(metaParts, orig)
							}
							metaParts = append(metaParts, historyRelativeTime(e.CreatedAt, now))
							metaLine := strings.Join(metaParts, " · ")

							ui.Button("").Label(e.Title).Style(rowSt).Children(func() {
								ui.Column().Style(s.Width(s.Fill), s.Gap(2)).Children(func() {
									ui.Row().Style(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(4), s.Width(s.Fill)).Children(func() {
										ui.Text(metaLine).Style(caption, s.SingleLine(true), s.Grow(1), s.MinWidth(0))
										if e.MaskedCount > 0 {
											ui.Row().Style(privacyBadge).Children(func() {
												ui.Icon(iconShield).Style(s.Width(9), s.Height(9), s.TextColor(privacyTeal), s.NoShrink(true))
												ui.Text(strconv.Itoa(e.MaskedCount)).Style(s.FontSize(9), s.FontWeight(s.Semibold), s.TextColor(privacyTeal), s.NoWrap(true))
											})
										}
										if e.Starred {
											ui.Icon(iconStarFilled).Style(s.Width(11), s.Height(11), s.TextColor(s.Palette.Accent), s.NoShrink(true))
										}
									})
									if src := formatRedactedPreview(firstLine(e.InputText)); src != "" {
										ui.Text(src).Style(caption, s.SingleLine(true))
									}
									outPrev := formatRedactedPreview(firstLine(e.OutputText))
									if outPrev == "" && e.ErrText != "" {
										outPrev = e.ErrText
									}
									ui.Text(outPrev).Style(s.FontSize(12), s.FontWeight(s.Medium), s.SingleLine(true))
								})
							}).OnClick(func() {
								p.historySelectedID.Set(e.ID)
							})
						}
					})
				})
			})

			// Right preview
			ui.Column().Style(s.Grow(1), s.Width(0), s.Height(s.Fill), s.Padding(10, 14), s.Gap(8)).Children(func() {
				ui.Dynamic(func() {
					selID := p.historySelectedID.Get()
					var cur core.HistoryEntry
					found := false
					for _, e := range p.historyItems.Get() {
						if e.ID == selID {
							cur = e
							found = true
							break
						}
					}
					if !found {
						ui.Text(locales.PanelHistoryEmpty()).Style(hint, s.Padding(12, 0))
						return
					}
					var meta []string
					if orig := historyOriginBadge(cur); orig != "" {
						meta = append(meta, orig)
					}
					meta = append(meta, cur.Title)
					if cur.Model != "" {
						meta = append(meta, cur.Model)
					}
					meta = append(meta, formatElapsedShort(cur.ElapsedMs))

					ui.Row().Style(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6), s.Width(s.Fill)).Children(func() {
						ui.Text(strings.Join(meta, " · ")).Style(caption, s.SingleLine(true), s.Grow(1), s.MinWidth(0))
						if cur.MaskedCount > 0 {
							ui.Row().Style(privacyBadge).Children(func() {
								ui.Icon(iconShield).Style(s.Width(10), s.Height(10), s.TextColor(privacyTeal), s.NoShrink(true))
								ui.Text(locales.HistoryRowMaskedBadge(strconv.Itoa(cur.MaskedCount))).Style(s.FontSize(10), s.FontWeight(s.Semibold), s.TextColor(privacyTeal), s.NoWrap(true))
							})
						}
						outTarget := "qhist:out:" + cur.ID
						outText := speakableHistoryText(cur.OutputText)
						a.speakButtonView(outTarget, func() string { return outText }, ui.ShortcutText(ui.Cmd, ui.KeyS), false)
						ui.Button("").Label(locales.HistoryActionStar).Style(linkButton).Children(func() {
							if cur.Starred {
								btnIcon(iconStarFilled)
							} else {
								btnIcon(iconStar)
							}
						}).OnClick(func() {
							_ = a.kernel.SetHistoryStarred(cur.ID, !cur.Starred)
							a.refreshQuickHistory()
						})
					})
					if src := formatRedactedPreview(firstLine(cur.InputText)); src != "" {
						srcTarget := "qhist:src:" + cur.ID
						srcText := speakableHistoryText(cur.InputText)
						ui.Row().Style(s.Dynamic(func() s.Attr {
							bg := s.Palette.Surface
							if p.glassActive != nil && p.glassActive() {
								sa, _ := panelGlassAlphasForMaterial(runtime.GOOS, p.glassMaterial.Get(), p.glassFrost.Get())
								bg = s.Palette.Surface.Alpha(sa)
							}
							return s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6), s.Padding(4, 8), s.Radius(6), s.Background(bg), s.Width(s.Fill))
						})).Children(func() {
							ui.Text(locales.PanelHistorySourcePrefix(src)).Style(s.FontSize(12), s.SingleLine(true), s.TextColor(s.Palette.TextMuted), s.Grow(1), s.MinWidth(0))
							a.speakButtonView(srcTarget, func() string { return srcText }, ui.ShortcutText(ui.Cmd|ui.Shift, ui.KeyS), true)
						})
					}
					fs := resultFontSizes[min(max(p.fontSize.Get(), 0), 2)]
					ui.ScrollView().Ref(&p.qhistBodyEl).TrackScroll(p.qhistBodyScroll).Style(s.Grow(1), s.Height(0), s.Width(s.Fill)).Children(func() {
						body := cur.OutputText
						if strings.TrimSpace(body) == "" && cur.ErrText != "" {
							body = cur.ErrText
						}
						if core.ContainsRedactedPlaceholder(body) {
							renderRedactedRichText(body, fs)
						} else {
							ui.Text(body).Selectable().Style(s.FontSize(fs), s.LineHeight(1.55))
						}
					})
				})
			})
		})

		ui.Divider()
		// Quick History Footer
		ui.Row().Style(footer).Children(func() {
			ui.Text(func() string {
				if errMsg := strings.TrimSpace(p.err.Get()); errMsg != "" {
					return errMsg
				}
				if stMsg := strings.TrimSpace(p.status.Get()); stMsg != "" {
					return stMsg
				}
				return locales.PanelHistoryHint()
			}).Style(s.Dynamic(func() s.Attr {
				if strings.TrimSpace(p.err.Get()) != "" {
					return s.Of(hint, s.TextColor(s.Palette.Danger), s.Grow(1), s.SingleLine(true))
				}
				return s.Of(hint, s.Grow(1), s.SingleLine(true))
			}))
			ui.Button(func() string {
				return locales.PanelHistoryOpenFull(ui.ShortcutText(ui.Cmd|ui.Shift, ui.KeyY))
			}).Style(linkButton, s.NoShrink(true)).OnClick(func() {
				if a.openHistory != nil {
					a.openHistory()
				}
			})
			ui.Button(func() string {
				return locales.PanelHistoryLoad(ui.ShortcutText(ui.Cmd, ui.KeyEnter))
			}).Style(smallButton, s.NoShrink(true)).OnClick(func() {
				if e, ok := a.selectedQuickHistoryPeek(); ok {
					a.loadHistoryEntryIntoPanel(e)
				}
			})
			ui.PrimaryButton(func() string {
				if p.copied.Get() {
					return locales.PanelCopied()
				}
				return locales.PanelHistoryCopy()
			}).Style(smallButton, s.NoShrink(true)).OnClick(func() {
				if e, ok := a.selectedQuickHistoryPeek(); ok && strings.TrimSpace(e.OutputText) != "" {
					p.clip.SetText(e.OutputText)
					a.flashCopied()
					if isEntryRedacted(e) {
						p.status.Set(locales.HistoryRedactedNotice())
					}
				}
			})
		})
	})
}

func uiElementContains(el ui.Element, x, y float64) bool {
	if !el.Valid() {
		return false
	}
	r := el.Bounds()
	if r.W <= 0 || r.H <= 0 {
		return false
	}
	fx, fy := float32(x), float32(y)
	return fx >= r.X && fx <= r.X+r.W && fy >= r.Y && fy <= r.Y+r.H
}

func scrollRegionOverflowsX(el ui.Element, sc *ui.ScrollState, x, y float64) bool {
	return sc != nil && uiElementContains(el, x, y) && sc.MaxX() > 0.5
}

func scrollRegionOverflowsY(el ui.Element, sc *ui.ScrollState, x, y float64) bool {
	return sc != nil && uiElementContains(el, x, y) && sc.MaxY() > 0.5
}

func (p *panel) isWorkingPeek() bool {
	if p == nil {
		return false
	}
	if p.result != nil && p.result.Peek() != "" {
		return true
	}
	if p.hereBusy != nil && p.hereBusy.Peek() {
		return true
	}
	if p.codes != nil && len(p.codes.Peek()) > 0 {
		return true
	}
	if p.outputs != nil {
		o := p.outputs.Peek()[p.keyPeek()]
		return len(o.steps) > 0 || len(o.branches) > 0
	}
	return false
}

// classifyTouchPan decides whether a direct-touch 1-finger pan starting at
// (x, y) with initial translation (dx, dy) in panel view DIPs should scroll
// overflowing content, pass through to text selection, or drag the panel
// window. Must run on the main thread.
func (p *panel) classifyTouchPan(x, y, dx, dy float64) touchPanMode {
	if p == nil {
		return touchPanDragWindow
	}
	return ui.Untrack(func() touchPanMode {
		if p.uiCtx != nil && (p.uiCtx.FocusInOverlay() || p.uiCtx.PopoverMenuOpen()) {
			return touchPanScroll
		}
		if uiElementContains(p.headerEl, x, y) {
			if scrollRegionOverflowsX(p.slotStripEl, p.slotScroll, x, y) && math.Abs(dx) > math.Abs(dy) {
				return touchPanScroll
			}
			return touchPanDragWindow
		}
		if p.historyOpen.Peek() {
			if p.historySearch != nil && uiElementContains(p.historySearch.Element, x, y) &&
				strings.TrimSpace(p.historyQuery.Peek()) != "" && math.Abs(dx) > math.Abs(dy) {
				return touchPanPassthrough
			}
			if scrollRegionOverflowsY(p.qhistListEl, p.qhistListScroll, x, y) ||
				scrollRegionOverflowsY(p.qhistBodyEl, p.qhistBodyScroll, x, y) {
				return touchPanScroll
			}
			return touchPanDragWindow
		}
		if p.listShownPeek() {
			if p.search != nil && uiElementContains(p.search.Element, x, y) &&
				strings.TrimSpace(p.query.Peek()) != "" && math.Abs(dx) > math.Abs(dy) {
				return touchPanPassthrough
			}
			if p.list != nil && scrollRegionOverflowsY(p.list.Element, p.listScroll, x, y) {
				return touchPanScroll
			}
			return touchPanDragWindow
		}
		if p.customInput != nil && uiElementContains(p.customInput.Element, x, y) &&
			strings.TrimSpace(p.custom.Peek()) != "" && math.Abs(dx) > math.Abs(dy) {
			return touchPanPassthrough
		}
		if (!p.isWorkingPeek() || p.sourceOpen.Peek()) && p.field != nil &&
			uiElementContains(p.field.Element, x, y) && strings.TrimSpace(p.input.Peek()) != "" {
			if math.Abs(dx) > math.Abs(dy) {
				return touchPanPassthrough
			}
			if p.field.Bounds().H >= 150 {
				return touchPanScroll
			}
		}
		if scrollRegionOverflowsY(p.privacyScrollEl, p.privacyScroll, x, y) ||
			scrollRegionOverflowsY(p.inspectScrollEl, p.inspectScroll, x, y) ||
			scrollRegionOverflowsY(p.resultTopEl, p.resultTopScroll, x, y) ||
			scrollRegionOverflowsY(p.workTopEl, p.workTopScroll, x, y) {
			return touchPanScroll
		}
		if scrollRegionOverflowsX(p.branchChipEl, p.branchChipScroll, x, y) && math.Abs(dx) > math.Abs(dy) {
			return touchPanScroll
		}
		if scrollRegionOverflowsY(p.singleResultEl, p.singleResultScroll, x, y) ||
			scrollRegionOverflowsY(p.tabsResultEl, p.tabsResultScroll, x, y) {
			return touchPanScroll
		}
		for _, reg := range p.splitResultScrolls {
			if scrollRegionOverflowsY(reg.el, reg.scroll, x, y) {
				return touchPanScroll
			}
		}
		return touchPanDragWindow
	})
}
