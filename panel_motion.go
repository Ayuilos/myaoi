package main

import (
	"math"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const (
	silkRailPeriod      = 2600 * time.Millisecond
	statusShimmerPeriod = 2100 * time.Millisecond
	liveDotPeriod       = 1900 * time.Millisecond
	ttftSkeletonPeriod  = 1850 * time.Millisecond
	tailCursorPeriod    = 1150 * time.Millisecond
)

// Hoisted constant gradients avoid per-frame []ui.GradientStop allocations.
var (
	silkTrackGradLight      = buildSilkTrackGradient(false)
	silkTrackGradDark       = buildSilkTrackGradient(true)
	silkBarGradLight        = ui.LinearGradient{Angle: 90, Stops: silkRailStops(false, 1)}
	silkBarGradDark         = ui.LinearGradient{Angle: 90, Stops: silkRailStops(true, 1)}
	silkBarGradLightStill   = ui.LinearGradient{Angle: 90, Stops: silkRailStops(false, 0.72)}
	silkBarGradDarkStill    = ui.LinearGradient{Angle: 90, Stops: silkRailStops(true, 0.72)}
	ttftSweepGradLight      = buildTTFTSweepGradient(kakiPersimmon.Alpha(0.18))
	ttftSweepGradDark       = buildTTFTSweepGradient(kakiApricot.Alpha(0.20))
	ttftSweepGradLightGlass = buildTTFTSweepGradient(kakiPersimmon.Alpha(0.26))
	ttftSweepGradDarkGlass  = buildTTFTSweepGradient(kakiApricot.Alpha(0.26))
)

func buildSilkTrackGradient(dark bool) ui.LinearGradient {
	trackCol, _, _ := silkRailColors(dark)
	return ui.LinearGradient{
		Angle: 90,
		Stops: []ui.GradientStop{
			{Color: trackCol.Alpha(0), At: 0},
			{Color: trackCol, At: 0.20},
			{Color: trackCol, At: 0.80},
			{Color: trackCol.Alpha(0), At: 1},
		},
	}
}

func buildTTFTSweepGradient(peak s.Color) ui.LinearGradient {
	return ui.LinearGradient{
		Angle: 90,
		Stops: []ui.GradientStop{
			{Color: peak.Alpha(0), At: 0},
			{Color: peak, At: 0.50},
			{Color: peak.Alpha(0), At: 1},
		},
	}
}

// panelRailPlacement describes where the global top silk-light rail and the
// localized opposing silk-light rail(s) should render for the current panel state.
type panelRailPlacement struct {
	Top        bool
	Footer     bool
	SplitCards bool
	TabChips   bool
}

// computePanelRailPlacement enforces the global-top + localized-bottom rule:
//   - Top rail stays visible whenever any generation is active in the panel (globalBusy).
//   - Opposing rail appears ONLY at the active generation location(s) when the
//     currently visible key is itself generating (localBusy && !listShown):
//   - Single-stream -> panel footer divider
//   - Parallel 2-branch split -> running branch card(s) bottom edge (no footer rail)
//   - Parallel tabs (3+ branches or 2-branch tabs) -> underneath each running chip (no footer rail)
func computePanelRailPlacement(globalBusy, localBusy, listShown bool, branchCount, parallelLayout int) panelRailPlacement {
	pl := panelRailPlacement{Top: globalBusy}
	if !localBusy || listShown {
		return pl
	}
	if branchCount <= 1 {
		pl.Footer = true
		return pl
	}
	if branchCount == 2 && parallelLayout == 0 {
		pl.SplitCards = true
		return pl
	}
	pl.TabChips = true
	return pl
}

// silkRailPhase returns the smooth ping-pong progress in [0, 1] for a silk-light
// shuttle of half-period `period`. Opposite directions sum to 1.0 at every instant.
func silkRailPhase(elapsed, period time.Duration, reverse bool) float32 {
	if period <= 0 {
		return 0.5
	}
	full := float64(period) * 2
	rem := math.Mod(float64(elapsed), full)
	if rem < 0 {
		rem += full
	}
	p := float32(rem / float64(period))
	if p > 1 {
		p = 2 - p
	}
	if reverse {
		p = 1 - p
	}
	return 0.5 * (1 - float32(math.Cos(math.Pi*float64(p))))
}

// scaleColorAlpha scales c's existing alpha multiplicatively by scale in [0, 1].
// MyGo's style.Color.Alpha is already multiplicative, so passing scale directly
// preserves the color's base alpha without squaring it.
func scaleColorAlpha(c s.Color, scale float32) s.Color {
	return c.Alpha(min(max(scale, 0), 1))
}

func silkRailColors(dark bool) (track, edge, peak s.Color) {
	if dark {
		return kakiApricot.Alpha(0.16), kakiApricot.Alpha(0.22), s.Hex("#F8B882").Alpha(0.96)
	}
	return kakiPersimmon.Alpha(0.14), kakiPersimmon.Alpha(0.18), kakiPersimmon.Alpha(0.92)
}

// silkRailStops builds a strictly monotonic single-peak 5-stop bell gradient
// peaking at 0.50 so the light bar never optically splits into two peaks.
func silkRailStops(dark bool, alphaScale float32) []ui.GradientStop {
	_, edge, peak := silkRailColors(dark)
	return []ui.GradientStop{
		{Color: edge.Alpha(0), At: 0},
		{Color: scaleColorAlpha(edge, alphaScale), At: 0.22},
		{Color: scaleColorAlpha(peak, alphaScale), At: 0.50},
		{Color: scaleColorAlpha(edge, alphaScale), At: 0.78},
		{Color: edge.Alpha(0), At: 1},
	}
}

func paintSilkRail(pt *ui.Painter, trackRect ui.Rect, barWidthFrac float32, reverse bool, epoch time.Time) {
	if trackRect.W <= 4 || trackRect.H <= 0 {
		return
	}
	dark := pt.Theme().Dark
	radius := trackRect.H / 2

	trackGrad := silkTrackGradLight
	if dark {
		trackGrad = silkTrackGradDark
	}
	pt.FillGradient(trackRect, trackGrad, radius)

	barW := min(max(trackRect.W*barWidthFrac, 18), trackRect.W)
	pt.Clip(trackRect, radius, func() {
		if pt.ReduceMotion() {
			barGrad := silkBarGradLightStill
			if dark {
				barGrad = silkBarGradDarkStill
			}
			barX := trackRect.X + (trackRect.W-barW)/2
			pt.FillGradient(ui.Rect{X: barX, Y: trackRect.Y, W: barW, H: trackRect.H}, barGrad, radius)
			return
		}
		barGrad := silkBarGradLight
		if dark {
			barGrad = silkBarGradDark
		}
		u := silkRailPhase(pt.Now().Sub(epoch), silkRailPeriod, reverse)
		barX := trackRect.X - 0.06*trackRect.W + u*(trackRect.W-barW+0.12*trackRect.W)
		pt.FillGradient(ui.Rect{X: barX, Y: trackRect.Y, W: barW, H: trackRect.H}, barGrad, radius)
		pt.AnimationFrameRate(60)
	})
}

func attachSilkRailOver(el ui.Element, activeFn func() bool, rectFn func(ui.Rect) ui.Rect, barWidthFrac float32, reverse bool, epoch time.Time) {
	active := false
	ui.Effect(func() {
		active = activeFn()
		el.Repaint()
	})
	el.DrawOver(func(pt *ui.Painter, r ui.Rect) {
		if !active {
			return
		}
		paintSilkRail(pt, rectFn(r), barWidthFrac, reverse, epoch)
	})
}

// chipSilkRailBox reserves a constant 2px underline slot directly beneath a
// branch chip so running -> done transitions cause zero layout shift.
func chipSilkRailBox(activeFn func() bool, epoch time.Time) {
	var boxEl ui.Element
	ui.Box().Ref(&boxEl).Style(s.Height(2), s.Margin(0, 8, 0, 8), s.NoShrink(true))
	active := false
	ui.Effect(func() {
		active = activeFn()
		boxEl.Repaint()
	})
	boxEl.Draw(func(pt *ui.Painter, r ui.Rect) {
		if !active {
			return
		}
		paintSilkRail(pt, r, 0.46, true, epoch)
	})
}

// liveDotView paints a 6px accent core with a calm expanding 1.9s ripple ring
// while mounted (and freezes to a soft static halo under ReduceMotion).
func liveDotView(epoch time.Time) {
	ui.Box().Style(s.Width(12), s.Height(12), s.NoShrink(true)).Draw(func(pt *ui.Painter, r ui.Rect) {
		cx := r.X + r.W/2
		cy := r.Y + r.H/2
		accent := pt.Theme().Accent
		if pt.ReduceMotion() {
			const haloD float32 = 9
			pt.Fill(ui.Rect{X: cx - haloD/2, Y: cy - haloD/2, W: haloD, H: haloD}, accent.Alpha(0.24), haloD/2)
			const coreD float32 = 6
			pt.Fill(ui.Rect{X: cx - coreD/2, Y: cy - coreD/2, W: coreD, H: coreD}, accent, coreD/2)
			return
		}
		rem := math.Mod(float64(pt.Now().Sub(epoch)), float64(liveDotPeriod))
		if rem < 0 {
			rem += float64(liveDotPeriod)
		}
		t := float32(rem / float64(liveDotPeriod))
		if t < 0.70 {
			u := t / 0.70
			e := 1 - (1-u)*(1-u)
			haloD := 5.5 + 6.5*e
			alpha := 0.42 * (1 - e)
			pt.Fill(ui.Rect{X: cx - haloD/2, Y: cy - haloD/2, W: haloD, H: haloD}, accent.Alpha(alpha), haloD/2)
		}
		const coreD float32 = 6
		pt.Fill(ui.Rect{X: cx - coreD/2, Y: cy - coreD/2, W: coreD, H: coreD}, accent, coreD/2)
		pt.AnimationFrameRate(60)
	})
}

// shimmerStatusView renders the status text node (preserving accessibility and
// exact layout metrics) and paints a smooth per-rune highlight sweep over it
// while busy and motion is allowed.
func shimmerStatusView(textFn func() string, busyFn func() bool, epoch time.Time) {
	c := ui.Current()
	ts := c.TextSystem()
	statusShimmerAttr := s.Of(s.FontSize(11), s.FontWeight(s.Medium), s.SingleLine(true))
	var statusEl ui.Element
	ui.Text(textFn).Ref(&statusEl).Style(s.Dynamic(func() s.Attr {
		busy := busyFn()
		rm := c.Preferences().ReduceMotion
		if busy && !rm {
			return s.Of(hint, s.FontWeight(s.Medium), s.TextColor(s.Transparent), s.Grow(1), s.SingleLine(true))
		}
		if busy {
			return s.Of(hint, s.FontWeight(s.Medium), s.TextColor(s.Palette.Accent), s.Grow(1), s.SingleLine(true))
		}
		return s.Of(hint, s.Grow(1), s.SingleLine(true))
	}))

	active := false
	label := ""
	ui.Effect(func() {
		active = busyFn()
		label = textFn()
		statusEl.Repaint()
	})

	lay := c.ShapeText("", statusShimmerAttr, 0)
	cachedLabel := ""
	cachedW := float32(-1)
	cachedFont := ""
	var cachedGen uint64
	statusEl.DrawOver(func(pt *ui.Painter, r ui.Rect) {
		if !active || label == "" || pt.ReduceMotion() || r.W <= 0 {
			return
		}
		font := pt.Theme().Font
		gen := ts.Generation()
		if label != cachedLabel || r.W != cachedW || font != cachedFont || gen != cachedGen {
			lay = pt.ShapeText(label, statusShimmerAttr, r.W)
			cachedLabel = label
			cachedW = r.W
			cachedFont = font
			cachedGen = gen
		}
		visCount := len(lay.Runes)
		if len(lay.Lines) > 0 && len(lay.Lines[0].Glyphs) > 0 {
			maxCluster := 0
			for _, g := range lay.Lines[0].Glyphs {
				if g.Cluster > maxCluster {
					maxCluster = g.Cluster
				}
			}
			if maxCluster+1 < visCount {
				visCount = maxCluster + 1
			}
		}
		if visCount <= 0 {
			return
		}
		rem := math.Mod(float64(pt.Now().Sub(epoch)), float64(statusShimmerPeriod))
		if rem < 0 {
			rem += float64(statusShimmerPeriod)
		}
		t := float32(rem / float64(statusShimmerPeriod))
		pos := -0.35 + 1.70*t

		base := s.Hex("#7E665E")
		hi := s.Hex("#C85C3C")
		if pt.Theme().Dark {
			base = s.Hex("#9E887D")
			hi = s.Hex("#FFD4B0")
		}
		pt.Clip(r, 0, func() {
			pt.TextColored(lay, r.X, r.Y, base, func(idx int) (s.Color, bool) {
				u := (float32(idx) + 0.5) / float32(visCount)
				d := float32(math.Abs(float64(u-pos))) / 0.38
				if d >= 1 {
					return base, false
				}
				w := 1 - d
				w = w * w * (3 - 2*w)
				return base.Mix(hi, w), true
			})
		})
		pt.AnimationFrameRate(60)
	})
}

// ttftSkeletonView paints a compact 2-line (28 DIP tall, matching
// panelResultMinContentH) shimmer placeholder while waiting for TTFT.
func ttftSkeletonView(epoch time.Time, glassFn func() bool) {
	ui.Column().Style(s.Width(s.Fill), s.Padding(1, 0), s.Gap(6)).Children(func() {
		for _, frac := range []float32{0.74, 0.46} {
			widthFrac := frac
			var boxEl ui.Element
			ui.Box().Ref(&boxEl).Style(s.Width(s.Fill), s.Height(10))
			glass := false
			if glassFn != nil {
				ui.Effect(func() {
					glass = glassFn()
					boxEl.Repaint()
				})
			}
			boxEl.Draw(func(pt *ui.Painter, r ui.Rect) {
				if r.W <= 0 || r.H <= 0 {
					return
				}
				barW := min(max(r.W*widthFrac, 24), r.W)
				bar := ui.Rect{X: r.X, Y: r.Y, W: barW, H: r.H}
				const radius float32 = 5
				th := pt.Theme()
				dark := th.Dark
				baseAlpha := float32(0.11)
				if dark {
					baseAlpha = 0.12
				}
				if glass {
					baseAlpha = 0.16
				}
				pt.Fill(bar, th.TextMuted.Alpha(baseAlpha), radius)
				if pt.ReduceMotion() {
					return
				}
				var sweepGrad ui.LinearGradient
				switch {
				case dark && glass:
					sweepGrad = ttftSweepGradDarkGlass
				case dark:
					sweepGrad = ttftSweepGradDark
				case glass:
					sweepGrad = ttftSweepGradLightGlass
				default:
					sweepGrad = ttftSweepGradLight
				}
				rem := math.Mod(float64(pt.Now().Sub(epoch)), float64(ttftSkeletonPeriod))
				if rem < 0 {
					rem += float64(ttftSkeletonPeriod)
				}
				t := float32(rem / float64(ttftSkeletonPeriod))
				sweepW := max(bar.W*0.55, 36)
				sweepX := bar.X - sweepW + t*(bar.W+sweepW)
				pt.Clip(bar, radius, func() {
					pt.FillGradient(ui.Rect{X: sweepX, Y: bar.Y, W: sweepW, H: bar.H}, sweepGrad, 0)
				})
				pt.AnimationFrameRate(60)
			})
		}
	})
}

// streamingResultText renders a persistent selectable ui.Text node bound to
// textFn (preserving live selection and MyGo's LayoutInto fast-path across
// deltas) and overlays a thin 2px breathing accent cursor after the last glyph
// while actively streaming.
func streamingResultText(textFn func() string, fs float32, streaming bool, epoch time.Time) {
	textStyle := s.Of(s.FontSize(fs), s.LineHeight(1.5))
	el := ui.Text(textFn).Selectable().Style(textStyle)
	if !streaming {
		return
	}
	c := ui.Current()
	ts := c.TextSystem()
	latestText := ""
	ui.Effect(func() {
		latestText = textFn()
		el.Repaint()
	})
	var (
		cachedText string
		cachedW    float32
		cachedFont string
		cachedGen  uint64
		cx, cy, ch float32
		rtl        bool
		shaped     bool
	)
	el.DrawOver(func(pt *ui.Painter, r ui.Rect) {
		if latestText == "" || r.W <= 0 {
			return
		}
		font := pt.Theme().Font
		gen := ts.Generation()
		if !shaped || latestText != cachedText || r.W != cachedW || font != cachedFont || gen != cachedGen {
			lay := pt.ShapeText(latestText, textStyle, r.W)
			cx, cy, ch = lay.Caret(len(lay.Runes))
			li := lay.LineAt(len(lay.Runes))
			rtl = li >= 0 && li < len(lay.Lines) && lay.Lines[li].RTL
			cachedText = latestText
			cachedW = r.W
			cachedFont = font
			cachedGen = gen
			shaped = true
		}
		if ch <= 0 {
			return
		}
		alpha := float32(0.65)
		if !pt.ReduceMotion() {
			rem := math.Mod(float64(pt.Now().Sub(epoch)), float64(tailCursorPeriod))
			if rem < 0 {
				rem += float64(tailCursorPeriod)
			}
			phase := rem / float64(tailCursorPeriod)
			alpha = 0.22 + 0.70*(0.5+0.5*float32(math.Sin(2*math.Pi*phase)))
			pt.AnimationFrameRate(60)
		}
		barH := max(ch-4, 10)
		barY := r.Y + cy + (ch-barH)/2
		var barX float32
		if rtl {
			barX = max(r.X+cx-5, r.X)
		} else {
			barX = min(r.X+cx+3, r.X+max(r.W-2, 0))
		}
		pt.Fill(ui.Rect{X: barX, Y: barY, W: 2, H: barH}, pt.Theme().Accent.Alpha(alpha), 1)
	})
}
