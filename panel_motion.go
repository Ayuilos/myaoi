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

// panelRailPlacement describes where the global top silk-light rail and the
// localized opposing silk-light rail(s) should render for the current panel state.
type panelRailPlacement struct {
	Top        bool
	Footer     bool
	SplitCards bool
	TabChips   bool
}

// computePanelRailPlacement enforces the global-top + localized-bottom rule:
//   - Top rail stays visible whenever any generation is active (busy).
//   - Opposing rail appears ONLY at the active generation location(s):
//   - Single-stream -> panel footer divider
//   - Parallel 2-branch split -> running branch card(s) bottom edge (no footer rail)
//   - Parallel tabs (3+ branches or 2-branch tabs) -> underneath each running chip (no footer rail)
func computePanelRailPlacement(busy, listShown bool, branchCount, parallelLayout int) panelRailPlacement {
	if !busy {
		return panelRailPlacement{}
	}
	if listShown {
		return panelRailPlacement{Top: true}
	}
	if branchCount <= 1 {
		return panelRailPlacement{Top: true, Footer: true}
	}
	if branchCount == 2 && parallelLayout == 0 {
		return panelRailPlacement{Top: true, SplitCards: true}
	}
	return panelRailPlacement{Top: true, TabChips: true}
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

func scaleColorAlpha(c s.Color, scale float32) s.Color {
	a := (float32(c.A) / 255) * scale
	if a < 0 {
		a = 0
	}
	if a > 1 {
		a = 1
	}
	return c.Alpha(a)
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
	trackCol, _, _ := silkRailColors(dark)

	// Faint tapered base track.
	pt.FillGradient(trackRect, ui.LinearGradient{
		Angle: 90,
		Stops: []ui.GradientStop{
			{Color: trackCol.Alpha(0), At: 0},
			{Color: trackCol, At: 0.20},
			{Color: trackCol, At: 0.80},
			{Color: trackCol.Alpha(0), At: 1},
		},
	}, radius)

	barW := min(max(trackRect.W*barWidthFrac, 18), trackRect.W)
	pt.Clip(trackRect, radius, func() {
		if pt.ReduceMotion() {
			barX := trackRect.X + (trackRect.W-barW)/2
			pt.FillGradient(
				ui.Rect{X: barX, Y: trackRect.Y, W: barW, H: trackRect.H},
				ui.LinearGradient{Angle: 90, Stops: silkRailStops(dark, 0.72)},
				radius,
			)
			return
		}
		u := silkRailPhase(pt.Now().Sub(epoch), silkRailPeriod, reverse)
		barX := trackRect.X - 0.06*trackRect.W + u*(trackRect.W-barW+0.12*trackRect.W)
		pt.FillGradient(
			ui.Rect{X: barX, Y: trackRect.Y, W: barW, H: trackRect.H},
			ui.LinearGradient{Angle: 90, Stops: silkRailStops(dark, 1)},
			radius,
		)
		pt.AnimationFrame()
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
		pt.AnimationFrame()
	})
}

// shimmerStatusView renders the status text node (preserving accessibility and
// exact layout metrics) and paints a smooth per-rune highlight sweep over it
// while busy and motion is allowed.
func shimmerStatusView(textFn func() string, busyFn func() bool, epoch time.Time) {
	c := ui.Current()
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
	statusEl.DrawOver(func(pt *ui.Painter, r ui.Rect) {
		if !active || label == "" || pt.ReduceMotion() || r.W <= 0 {
			return
		}
		if label != cachedLabel || r.W != cachedW {
			lay = pt.ShapeText(label, statusShimmerAttr, r.W)
			cachedLabel = label
			cachedW = r.W
		}
		n := len(lay.Runes)
		if n == 0 {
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
				u := (float32(idx) + 0.5) / float32(n)
				d := float32(math.Abs(float64(u-pos))) / 0.38
				if d >= 1 {
					return base, false
				}
				w := 1 - d
				w = w * w * (3 - 2*w)
				return base.Mix(hi, w), true
			})
		})
		pt.AnimationFrame()
	})
}

// ttftSkeletonView paints a compact 2-line shimmer placeholder while waiting
// for the first streamed token (TTFT).
func ttftSkeletonView(epoch time.Time) {
	ui.Column().Style(s.Width(s.Fill), s.Padding(4, 0), s.Gap(9)).Children(func() {
		for _, frac := range []float32{0.74, 0.46} {
			widthFrac := frac
			ui.Box().Style(s.Width(s.Fill), s.Height(12)).Draw(func(pt *ui.Painter, r ui.Rect) {
				if r.W <= 0 || r.H <= 0 {
					return
				}
				barW := min(max(r.W*widthFrac, 24), r.W)
				bar := ui.Rect{X: r.X, Y: r.Y, W: barW, H: r.H}
				const radius float32 = 6
				base := s.RGBA(110, 86, 78, 0.08)
				peak := s.RGBA(188, 86, 56, 0.18)
				if pt.Theme().Dark {
					base = s.RGBA(246, 237, 226, 0.07)
					peak = s.RGBA(241, 143, 80, 0.20)
				}
				pt.Fill(bar, base, radius)
				if pt.ReduceMotion() {
					return
				}
				rem := math.Mod(float64(pt.Now().Sub(epoch)), float64(ttftSkeletonPeriod))
				if rem < 0 {
					rem += float64(ttftSkeletonPeriod)
				}
				t := float32(rem / float64(ttftSkeletonPeriod))
				sweepW := max(bar.W*0.55, 36)
				sweepX := bar.X - sweepW + t*(bar.W+sweepW)
				pt.Clip(bar, radius, func() {
					pt.FillGradient(
						ui.Rect{X: sweepX, Y: bar.Y, W: sweepW, H: bar.H},
						ui.LinearGradient{
							Angle: 90,
							Stops: []ui.GradientStop{
								{Color: peak.Alpha(0), At: 0},
								{Color: peak, At: 0.50},
								{Color: peak.Alpha(0), At: 1},
							},
						},
						0,
					)
				})
				pt.AnimationFrame()
			})
		}
	})
}

// streamingResultText renders selectable result text and overlays a thin 2px
// breathing accent cursor right after the last glyph while actively streaming.
func streamingResultText(content string, fs float32, streaming bool, epoch time.Time) {
	textStyle := s.Of(s.FontSize(fs), s.LineHeight(1.5))
	el := ui.Text(content).Selectable().Style(textStyle)
	if !streaming {
		return
	}
	var shapedW, cx, cy, ch float32
	shaped := false
	el.DrawOver(func(pt *ui.Painter, r ui.Rect) {
		if r.W <= 0 {
			return
		}
		if !shaped || r.W != shapedW {
			lay := pt.ShapeText(content, textStyle, r.W)
			cx, cy, ch = lay.Caret(len(lay.Runes))
			shapedW = r.W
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
			pt.AnimationFrame()
		}
		barH := max(ch-4, 10)
		barY := r.Y + cy + (ch-barH)/2
		barX := min(r.X+cx+3, r.X+max(r.W-2, 0))
		pt.Fill(ui.Rect{X: barX, Y: barY, W: 2, H: barH}, pt.Theme().Accent.Alpha(alpha), 1)
	})
}
