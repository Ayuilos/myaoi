package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/draw"
	"image/png"
	"math"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"unicode/utf8"

	core "github.com/ayuilos/myaoi/internal/core"
	"github.com/ayuilos/myaoi/locales"
	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const minCaptureSelSize float32 = 8

var errFreezeCaptureUnavailable = errors.New("freeze capture unavailable")

// captureRect is a selection rectangle in logical display points.
type captureRect struct {
	X, Y, W, H float32
}

type captureDragMode int

const (
	dragNone captureDragMode = iota
	dragDraw
	dragMove
	dragNW
	dragN
	dragNE
	dragE
	dragSE
	dragS
	dragSW
	dragW
)

const captureHandleHitRadius float32 = 10

func clampFloat32(v, lo, hi float32) float32 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func absFloat32(v float32) float32 {
	if v < 0 {
		return -v
	}
	return v
}

// hitTestCaptureRect determines which interactive region of r contains (px, py).
// Corners take priority over edges, which take priority over interior move.
func hitTestCaptureRect(r captureRect, px, py float32) captureDragMode {
	if r.W <= 0 || r.H <= 0 {
		return dragDraw
	}
	left, top := r.X, r.Y
	right, bottom := r.X+r.W, r.Y+r.H
	tol := captureHandleHitRadius

	nearL := absFloat32(px-left) <= tol
	nearR := absFloat32(px-right) <= tol
	nearT := absFloat32(py-top) <= tol
	nearB := absFloat32(py-bottom) <= tol

	switch {
	case nearL && nearT:
		return dragNW
	case nearR && nearT:
		return dragNE
	case nearL && nearB:
		return dragSW
	case nearR && nearB:
		return dragSE
	case nearT && px >= left-tol && px <= right+tol:
		return dragN
	case nearB && px >= left-tol && px <= right+tol:
		return dragS
	case nearL && py >= top-tol && py <= bottom+tol:
		return dragW
	case nearR && py >= top-tol && py <= bottom+tol:
		return dragE
	case px >= left && px <= right && py >= top && py <= bottom:
		return dragMove
	default:
		return dragDraw
	}
}

func cursorForCaptureHit(mode captureDragMode) s.CursorShape {
	switch mode {
	case dragNW, dragSE:
		return s.CursorResizeNWSE
	case dragNE, dragSW:
		return s.CursorResizeNESW
	case dragN, dragS:
		return s.CursorResizeNS
	case dragE, dragW:
		return s.CursorResizeEW
	case dragMove:
		return s.CursorMove
	default:
		return s.CursorCrosshair
	}
}

func normalizeRectCoords(x1, y1, x2, y2, maxW, maxH float32) captureRect {
	x1 = clampFloat32(x1, 0, maxW)
	x2 = clampFloat32(x2, 0, maxW)
	y1 = clampFloat32(y1, 0, maxH)
	y2 = clampFloat32(y2, 0, maxH)
	if x2 < x1 {
		x1, x2 = x2, x1
	}
	if y2 < y1 {
		y1, y2 = y2, y1
	}
	return captureRect{X: x1, Y: y1, W: x2 - x1, H: y2 - y1}
}

// applyCaptureDrag updates a selection rectangle during a draw, move, or
// 8-handle resize operation, clamped strictly to [0, maxW] x [0, maxH].
func applyCaptureDrag(mode captureDragMode, orig captureRect, startX, startY, curX, curY, maxW, maxH float32) captureRect {
	switch mode {
	case dragDraw:
		return normalizeRectCoords(startX, startY, curX, curY, maxW, maxH)
	case dragMove:
		dx, dy := curX-startX, curY-startY
		nx := clampFloat32(orig.X+dx, 0, max(0, maxW-orig.W))
		ny := clampFloat32(orig.Y+dy, 0, max(0, maxH-orig.H))
		return captureRect{X: nx, Y: ny, W: orig.W, H: orig.H}
	case dragNW:
		return normalizeRectCoords(curX, curY, orig.X+orig.W, orig.Y+orig.H, maxW, maxH)
	case dragNE:
		return normalizeRectCoords(orig.X, curY, curX, orig.Y+orig.H, maxW, maxH)
	case dragSW:
		return normalizeRectCoords(curX, orig.Y, orig.X+orig.W, curY, maxW, maxH)
	case dragSE:
		return normalizeRectCoords(orig.X, orig.Y, curX, curY, maxW, maxH)
	case dragN:
		return normalizeRectCoords(orig.X, curY, orig.X+orig.W, orig.Y+orig.H, maxW, maxH)
	case dragS:
		return normalizeRectCoords(orig.X, orig.Y, orig.X+orig.W, curY, maxW, maxH)
	case dragW:
		return normalizeRectCoords(curX, orig.Y, orig.X+orig.W, orig.Y+orig.H, maxW, maxH)
	case dragE:
		return normalizeRectCoords(orig.X, orig.Y, curX, orig.Y+orig.H, maxW, maxH)
	default:
		return orig
	}
}

func nudgeCaptureRect(r captureRect, dx, dy, maxW, maxH float32) captureRect {
	nx := clampFloat32(r.X+dx, 0, max(0, maxW-r.W))
	ny := clampFloat32(r.Y+dy, 0, max(0, maxH-r.H))
	return captureRect{X: nx, Y: ny, W: r.W, H: r.H}
}

func approxTextWidth(str string, fontSize float32) float32 {
	var w float32
	for _, r := range str {
		if r > 0x2e7f {
			w += fontSize
		} else {
			w += fontSize * 0.62
		}
	}
	return w
}

// captureOverlayHUDWidth computes a comfortable top HUD width for the active
// locale and OCR flow names while staying strictly inside the display bounds.
func captureOverlayHUDWidth(maxW float32, flows []core.Flow) float32 {
	titleW := approxTextWidth(locales.CaptureHUDTitle(appName()), 12)
	hintW := max(
		approxTextWidth(locales.CaptureOverlayHintDraw(), 11),
		max(
			approxTextWidth(locales.CaptureOverlayHintAdjust(), 11),
			approxTextWidth(locales.CaptureOverlayHintDrawOrQR(), 11),
		),
	)
	var flowsW float32
	for i, f := range flows {
		if i > 0 {
			flowsW += 4
		}
		flowsW += min(float32(210), approxTextWidth(f.Name, 11)+24)
	}
	// padding(28) + mascot(18) + divider(1) + gaps(40) + small breathing room(16)
	want := 103 + titleW + hintW + flowsW
	capW := min(float32(980), max(float32(420), maxW-32))
	minW := min(float32(560), capW)
	return clampFloat32(want, minW, capW)
}

// cropFrozenPNG crops sel (in logical display points) out of a lossless
// full-display PNG snapshot, scaling automatically to physical Retina pixels.
func cropFrozenPNG(fullPNG []byte, displayW, displayH int, sel captureRect) ([]byte, error) {
	if len(fullPNG) == 0 || displayW <= 0 || displayH <= 0 {
		return nil, errors.New("invalid frozen screen capture")
	}
	img, err := png.Decode(bytes.NewReader(fullPNG))
	if err != nil {
		return nil, err
	}
	b := img.Bounds()
	if b.Dx() <= 0 || b.Dy() <= 0 {
		return nil, errors.New("empty frozen screen image")
	}
	scaleX := float64(b.Dx()) / float64(displayW)
	scaleY := float64(b.Dy()) / float64(displayH)

	x0 := b.Min.X + int(math.Round(float64(sel.X)*scaleX))
	y0 := b.Min.Y + int(math.Round(float64(sel.Y)*scaleY))
	x1 := b.Min.X + int(math.Round(float64(sel.X+sel.W)*scaleX))
	y1 := b.Min.Y + int(math.Round(float64(sel.Y+sel.H)*scaleY))
	cropRect := image.Rect(x0, y0, x1, y1).Intersect(b)
	if cropRect.Dx() < 2 || cropRect.Dy() < 2 {
		return nil, errors.New("selection region too small")
	}

	var cropped image.Image
	if sub, ok := img.(interface {
		SubImage(r image.Rectangle) image.Image
	}); ok {
		cropped = sub.SubImage(cropRect)
	} else {
		dst := image.NewNRGBA(image.Rect(0, 0, cropRect.Dx(), cropRect.Dy()))
		draw.Draw(dst, dst.Bounds(), img, cropRect.Min, draw.Src)
		cropped = dst
	}
	var out bytes.Buffer
	if err := png.Encode(&out, cropped); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

type captureDirectAction int

const (
	captureActionRegion captureDirectAction = iota
	captureActionOpenQR
	captureActionCopyQR
)

type captureOverlayResult struct {
	action     captureDirectAction
	directCode *core.Barcode
	png        []byte
	flowID     string
	err        error
}

type detectedCaptureQR struct {
	code    core.Barcode
	rect    captureRect // logical display points with quiet padding
	cropPNG []byte
	cropBmp *ui.Bitmap
}

type captureDisplayPane struct {
	display      mygo.Display
	themeCfg     core.Config
	topSafeInset int
	rawPNG       []byte
	bmp          *ui.Bitmap
	imgW, imgH   int
	win          *mygo.Window
	sel          *ui.Signal[captureRect]
	hasSel       *ui.Signal[bool]
	dragging     *ui.Signal[bool]
	cursorX      *ui.Signal[float32]
	cursorY      *ui.Signal[float32]
	hasCursor    *ui.Signal[bool]
	hoverMode    *ui.Signal[captureDragMode]
	activeFlowID *ui.Signal[string]
	detectedQRs  *ui.Signal[[]detectedCaptureQR]
	flows        []core.Flow

	dragMode   captureDragMode
	dragOrig   captureRect
	dragStartX float32
	dragStartY float32

	onClearOthers func(except *captureDisplayPane)
	onConfirm     func(p *captureDisplayPane)
	onSelectQR    func(p *captureDisplayPane, item detectedCaptureQR, copyOnly bool)
	onCancel      func()
}

func newCaptureDisplayPane(d mygo.Display, rawPNG []byte, bmp *ui.Bitmap, imgW, imgH int, activeFlowID string, flows []core.Flow) *captureDisplayPane {
	return &captureDisplayPane{
		display:      d,
		rawPNG:       rawPNG,
		bmp:          bmp,
		imgW:         imgW,
		imgH:         imgH,
		sel:          ui.NewSignal(captureRect{}),
		hasSel:       ui.NewSignal(false),
		dragging:     ui.NewSignal(false),
		cursorX:      ui.NewSignal[float32](0),
		cursorY:      ui.NewSignal[float32](0),
		hasCursor:    ui.NewSignal(false),
		hoverMode:    ui.NewSignal(dragDraw),
		activeFlowID: ui.NewSignal(activeFlowID),
		detectedQRs:  ui.NewSignalFunc[[]detectedCaptureQR](nil, nil),
		flows:        append([]core.Flow(nil), flows...),
	}
}

func captureQRPillSummary(b core.Barcode) (primary, secondary string, icon *ui.SVG) {
	trunc := func(s string, maxR int) string {
		if utf8.RuneCountInString(s) <= maxR {
			return s
		}
		n := 0
		for i := range s {
			if n == maxR {
				return s[:i] + "…"
			}
			n++
		}
		return s
	}
	switch b.Kind {
	case core.BarcodeKindURL:
		return trunc(b.Host, 24), trunc(b.PathSummary, 22), iconLink
	case core.BarcodeKindWiFi:
		ssid := b.WiFiSSID
		if ssid == "" {
			ssid = locales.PanelQRWiFiHiddenName()
		}
		return "Wi‑Fi", " · " + trunc(ssid, 22), iconWifi
	case core.BarcodeKindOTP:
		issuer := b.OTPIssuer
		if issuer == "" {
			issuer = "2FA"
		}
		return "2FA", " · " + trunc(issuer, 20), iconLock
	case core.BarcodeKindContact:
		name := b.ContactName
		if name == "" {
			name = b.ContactEmail
		}
		if name == "" {
			name = b.ContactPhone
		}
		return trunc(name, 26), "", iconUser
	case core.BarcodeKindCustomURI:
		if b.Scheme != "" {
			return b.Scheme + "://", trunc(strings.TrimPrefix(b.Payload, b.Scheme+"://"), 18), iconAlertTriangle
		}
		return trunc(b.Payload, 26), "", iconAlertTriangle
	default:
		line := strings.TrimSpace(b.Payload)
		if idx := strings.IndexAny(line, "\r\n"); idx >= 0 {
			line = line[:idx]
		}
		return trunc(line, 28), "", iconQRCode
	}
}

func captureQRLogicalRect(b core.Barcode, maxW, maxH float32) (captureRect, bool) {
	nr := core.NormalizeBarcodeRect(b.Bounds)
	w := float32(nr.Width) * maxW
	h := float32(nr.Height) * maxH
	if w < 20 || h < 20 {
		return captureRect{}, false
	}
	const pad float32 = 6
	x0 := clampFloat32(float32(nr.X)*maxW-pad, 0, maxW)
	y0 := clampFloat32(float32(nr.Y)*maxH-pad, 0, maxH)
	x1 := clampFloat32(float32(nr.X+nr.Width)*maxW+pad, 0, maxW)
	y1 := clampFloat32(float32(nr.Y+nr.Height)*maxH+pad, 0, maxH)
	if x1-x0 < 20 || y1-y0 < 20 {
		return captureRect{}, false
	}
	return captureRect{X: x0, Y: y0, W: x1 - x0, H: y1 - y0}, true
}

func (p *captureDisplayPane) clearSelection() {
	p.hasSel.Set(false)
	p.dragging.Set(false)
	p.sel.Set(captureRect{})
	p.dragMode = dragNone
	p.hoverMode.Set(dragDraw)
}

func (p *captureDisplayPane) view() {
	c := ui.Current()
	cfg := p.themeCfg
	cfg.Theme = 1
	applyConfigTheme(cfg)
	c.Root().Style(s.Background(s.RGB(0, 0, 0)))

	maxW := float32(p.display.Bounds.Width)
	maxH := float32(p.display.Bounds.Height)

	ui.Shortcut(0, ui.KeyEscape, func() {
		if p.onCancel != nil {
			p.onCancel()
		}
	})
	confirm := func() {
		r := p.sel.Peek()
		if p.hasSel.Peek() && r.W >= minCaptureSelSize && r.H >= minCaptureSelSize && p.onConfirm != nil {
			p.onConfirm(p)
		}
	}
	ui.Shortcut(0, ui.KeyEnter, confirm)
	ui.Shortcut(0, ui.KeySpace, confirm)
	ui.Shortcut(ui.Cmd, ui.KeyA, func() {
		if p.onClearOthers != nil {
			p.onClearOthers(p)
		}
		p.sel.Set(captureRect{X: 0, Y: 0, W: maxW, H: maxH})
		p.hasSel.Set(true)
		p.dragging.Set(false)
	})
	nudge := func(dx, dy float32) {
		if !p.hasSel.Peek() {
			return
		}
		p.sel.Set(nudgeCaptureRect(p.sel.Peek(), dx, dy, maxW, maxH))
	}
	ui.Shortcut(0, ui.KeyUp, func() { nudge(0, -1) })
	ui.Shortcut(0, ui.KeyDown, func() { nudge(0, 1) })
	ui.Shortcut(0, ui.KeyLeft, func() { nudge(-1, 0) })
	ui.Shortcut(0, ui.KeyRight, func() { nudge(1, 0) })
	ui.Shortcut(ui.Shift, ui.KeyUp, func() { nudge(0, -10) })
	ui.Shortcut(ui.Shift, ui.KeyDown, func() { nudge(0, 10) })
	ui.Shortcut(ui.Shift, ui.KeyLeft, func() { nudge(-10, 0) })
	ui.Shortcut(ui.Shift, ui.KeyRight, func() { nudge(10, 0) })

	// Plain container holding:
	// 1. Frozen screenshot + interactive pointer layer (sibling BEFORE HUD/toolbar
	//    so clicks on toolbar buttons never start a canvas drag!).
	// 2. Top branded HUD pill.
	// 3. Floating confirmation & pipeline toolbar anchored to the selection box.
	ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
		// Layer 1: Frozen screen bitmap
		if p.bmp != nil {
			ui.Image(p.bmp).Style(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Width(s.Fill), s.Height(s.Fill))
		}

		// Layer 2 & 3: Interactive dark scrim + selection chrome
		ui.Box().Style(
			s.Position(s.Absolute), s.Top(0), s.Left(0), s.Width(s.Fill), s.Height(s.Fill),
			s.Background(s.Transparent),
			s.Dynamic(func() s.Attr { return s.Cursor(cursorForCaptureHit(p.hoverMode.Get())) }),
		).OnPointerMove(func(x, y float32) {
			p.cursorX.Set(x)
			p.cursorY.Set(y)
			p.hasCursor.Set(true)
			if !p.dragging.Peek() {
				if p.hasSel.Peek() {
					p.hoverMode.Set(hitTestCaptureRect(p.sel.Peek(), x, y))
				} else {
					p.hoverMode.Set(dragDraw)
				}
			}
		}).OnPointer(func(ev ui.PointerEvent) {
			switch ev.Kind {
			case ui.PointerPress:
				if ev.Button == 1 {
					if p.onCancel != nil {
						p.onCancel()
					}
					return
				}
				if ev.Button != 0 {
					return
				}
				if p.hasSel.Peek() && ev.Clicks >= 2 && hitTestCaptureRect(p.sel.Peek(), ev.X, ev.Y) == dragMove {
					confirm()
					return
				}
				if p.onClearOthers != nil {
					p.onClearOthers(p)
				}
				mode := dragDraw
				if p.hasSel.Peek() {
					mode = hitTestCaptureRect(p.sel.Peek(), ev.X, ev.Y)
				}
				p.dragMode = mode
				p.dragOrig = p.sel.Peek()
				p.dragStartX = ev.X
				p.dragStartY = ev.Y
				p.dragging.Set(true)
				p.hoverMode.Set(mode)
				if mode == dragDraw {
					p.sel.Set(captureRect{X: ev.X, Y: ev.Y, W: 0, H: 0})
					p.hasSel.Set(true)
				}
			case ui.PointerMove:
				if !p.dragging.Peek() || p.dragMode == dragNone {
					return
				}
				next := applyCaptureDrag(p.dragMode, p.dragOrig, p.dragStartX, p.dragStartY, ev.X, ev.Y, maxW, maxH)
				p.sel.Set(next)
				p.hasSel.Set(true)
			case ui.PointerRelease, ui.PointerCancel:
				if !p.dragging.Peek() {
					return
				}
				mode := p.dragMode
				p.dragging.Set(false)
				p.dragMode = dragNone
				cur := p.sel.Peek()
				if cur.W < minCaptureSelSize || cur.H < minCaptureSelSize {
					if mode == dragDraw {
						p.clearSelection()
						return
					}
					// Restore the prior valid rectangle when a resize handle is dragged
					// below the minimum confirmable size.
					if p.dragOrig.W >= minCaptureSelSize && p.dragOrig.H >= minCaptureSelSize {
						p.sel.Set(p.dragOrig)
						cur = p.dragOrig
					} else {
						p.clearSelection()
						return
					}
				}
				p.hoverMode.Set(hitTestCaptureRect(cur, ev.X, ev.Y))
			}
		}).Children(func() {
			ui.Dynamic(func() {
				has := p.hasSel.Get()
				r := p.sel.Get()
				isDrag := p.dragging.Get()
				scrim := s.RGB(0, 0, 0).Alpha(0.48)

				if !has {
					// Full-screen dark scrim + live crosshair guide lines
					ui.Box().Style(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Width(s.Fill), s.Height(s.Fill), s.Background(s.RGB(0, 0, 0).Alpha(0.44)))
					if p.hasCursor.Get() {
						cx, cy := p.cursorX.Get(), p.cursorY.Get()
						guide := s.RGB(255, 255, 255).Alpha(0.28)
						ui.Box().Style(s.Position(s.Absolute), s.Top(cy), s.Left(0), s.Width(s.Fill), s.Height(1), s.Background(guide))
						ui.Box().Style(s.Position(s.Absolute), s.Top(0), s.Left(cx), s.Width(1), s.Height(s.Fill), s.Background(guide))
					}
					return
				}

				// 4 surrounding dark scrim rectangles leaving the cutout 100% crisp & un-dimmed
				if r.Y > 0 {
					ui.Box().Style(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Width(maxW), s.Height(r.Y), s.Background(scrim))
				}
				if botY := r.Y + r.H; botY < maxH {
					ui.Box().Style(s.Position(s.Absolute), s.Top(botY), s.Left(0), s.Width(maxW), s.Height(maxH-botY), s.Background(scrim))
				}
				if r.X > 0 && r.H > 0 {
					ui.Box().Style(s.Position(s.Absolute), s.Top(r.Y), s.Left(0), s.Width(r.X), s.Height(r.H), s.Background(scrim))
				}
				if rightX := r.X + r.W; rightX < maxW && r.H > 0 {
					ui.Box().Style(s.Position(s.Absolute), s.Top(r.Y), s.Left(rightX), s.Width(maxW-rightX), s.Height(r.H), s.Background(scrim))
				}

				// Apricot accent selection border
				if r.W > 0 && r.H > 0 {
					ui.Box().Style(
						s.Position(s.Absolute),
						s.Top(r.Y), s.Left(r.X), s.Width(r.W), s.Height(r.H),
						s.BorderWidth(2), s.BorderColor(s.Palette.Accent),
						s.Background(s.Transparent),
					)
				}

				// 8 tactile resize handles (visible when adjusting)
				if !isDrag && r.W >= 8 && r.H >= 8 {
					const hs float32 = 8
					half := hs / 2
					points := [][2]float32{
						{r.X, r.Y},
						{r.X + r.W/2, r.Y},
						{r.X + r.W, r.Y},
						{r.X + r.W, r.Y + r.H/2},
						{r.X + r.W, r.Y + r.H},
						{r.X + r.W/2, r.Y + r.H},
						{r.X, r.Y + r.H},
						{r.X, r.Y + r.H/2},
					}
					for _, pt := range points {
						ui.Box().Style(
							s.Position(s.Absolute),
							s.Left(pt[0]-half), s.Top(pt[1]-half),
							s.Width(hs), s.Height(hs),
							s.Radius(999),
							s.Background(s.RGB(255, 255, 255)),
							s.BorderWidth(1.5), s.BorderColor(s.Palette.Accent),
						)
					}
				}

				// Live physical pixel dimensions pill above top-left of selection
				if r.W >= 4 && r.H >= 4 {
					scaleX := float64(1)
					scaleY := float64(1)
					if p.display.Bounds.Width > 0 && p.imgW > 0 {
						scaleX = float64(p.imgW) / float64(p.display.Bounds.Width)
					}
					if p.display.Bounds.Height > 0 && p.imgH > 0 {
						scaleY = float64(p.imgH) / float64(p.display.Bounds.Height)
					}
					physW := int(math.Round(float64(r.W) * scaleX))
					physH := int(math.Round(float64(r.H) * scaleY))
					badgeY := r.Y - 28
					if badgeY < 8 {
						badgeY = r.Y + 8
					}
					badgeX := clampFloat32(r.X, 8, max(8, maxW-120))
					ui.Box().Style(
						s.Position(s.Absolute), s.Top(badgeY), s.Left(badgeX),
						s.Padding(3, 8), s.Radius(6),
						s.Background(s.RGB(20, 20, 20).Alpha(0.84)),
						s.BorderWidth(1), s.BorderColor(s.RGB(255, 255, 255).Alpha(0.14)),
					).Children(func() {
						ui.Text(fmt.Sprintf("%d × %d", physW, physH)).Style(
							s.FontSize(11), s.FontWeight(s.Semibold),
							s.TextColor(s.RGB(255, 255, 255)), s.NoWrap(true),
						)
					})
				}
			})
		})

		topSafe := max(p.display.WorkArea.Y-p.display.Bounds.Y, p.topSafeInset)
		hudTop := max(float32(16), float32(topSafe)+12)
		hudClearBottom := hudTop + 44 + 8

		// Layer 3.5: Auto-detected 2D code cutouts & floating 1-tap capsules
		// (sibling AFTER Layer 2 so clicks never start a canvas drag; hidden while
		// drawing or adjusting a manual region selection).
		ui.Dynamic(func() {
			if p.hasSel.Get() || p.dragging.Get() {
				return
			}
			qrs := p.detectedQRs.Get()
			if len(qrs) == 0 {
				return
			}
			for _, qrItem := range qrs {
				item := qrItem
				r := item.rect
				primary, secondary, ico := captureQRPillSummary(item.code)

				// Crisp un-dimmed QR cutout with luminous accent outline
				ui.Box().Style(
					s.Position(s.Absolute),
					s.Left(r.X), s.Top(r.Y), s.Width(r.W), s.Height(r.H),
					s.Radius(12), s.Overflow(s.Clip),
					s.Background(s.RGB(255, 255, 255)),
					s.BorderWidth(2), s.BorderColor(s.Palette.Accent),
					s.Shadow(
						s.BoxShadow{Blur: 18, Color: s.RGBA(0, 0, 0, 0.36)},
						s.BoxShadow{Spread: 3, Color: s.Palette.Accent.Alpha(0.24)},
					),
					s.Cursor(s.CursorPointer),
				).OnClick(func() {
					if p.onSelectQR != nil {
						p.onSelectQR(p, item, false)
					}
				}).Children(func() {
					if item.cropBmp != nil {
						ui.Image(item.cropBmp).Style(s.Width(s.Fill), s.Height(s.Fill))
					}
				})

				// Floating dark-glass action capsule anchored 10pt below (or above) cutout
				const pillH float32 = 34
				copyW := approxTextWidth(locales.CaptureQRCopyBtn(), 11.5) + 34
				textW := approxTextWidth(primary+secondary, 12)
				pillW := clampFloat32(textW+copyW+48, 168, min(float32(340), max(float32(168), maxW-24)))
				pillX := clampFloat32(r.X+(r.W-pillW)/2, 12, max(12, maxW-pillW-12))
				pillY := r.Y + r.H + 10
				if pillY+pillH > maxH-12 {
					pillY = r.Y - pillH - 10
				}
				if pillY < hudClearBottom {
					pillY = clampFloat32(r.Y+r.H-pillH-10, hudClearBottom, max(hudClearBottom, maxH-pillH-12))
				}

				ui.Row().Style(
					s.Position(s.Absolute),
					s.Left(pillX), s.Top(pillY), s.Width(pillW), s.Height(pillH),
					s.Padding(0, 5, 0, 10), s.Gap(7), s.Align(s.Center),
					s.Radius(999), s.Overflow(s.Clip), s.Cursor(s.CursorDefault),
					s.Background(s.Hex("#201816").Alpha(0.94)),
					s.BorderWidth(1), s.BorderColor(kakiCream.Alpha(0.22)),
					s.Shadow(s.BoxShadow{Y: 8, Blur: 22, Color: s.RGBA(0, 0, 0, 0.42)}),
				).Children(func() {
					ui.Button("").Label(primary+secondary).Style(
						s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6),
						s.Grow(1), s.Width(0), s.MinHeight(0), s.Padding(3, 2),
						s.Background(s.Transparent), s.BorderColor(s.Transparent),
						s.Cursor(s.CursorPointer),
					).OnClick(func() {
						if p.onSelectQR != nil {
							p.onSelectQR(p, item, false)
						}
					}).Children(func() {
						ui.Icon(ico).Style(s.Width(13), s.Height(13), s.TextColor(s.Palette.Accent), s.NoShrink(true))
						ui.Row().Style(s.Direction(s.Horizontal), s.Align(s.Center), s.Grow(1), s.Width(0), s.Overflow(s.Clip)).Children(func() {
							ui.Text(primary).Style(s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(s.RGB(255, 255, 255)), s.SingleLine(true), s.NoShrink(true))
							if secondary != "" {
								ui.Text(secondary).Style(s.FontSize(12), s.TextColor(s.RGBA(255, 255, 255, 0.64)), s.SingleLine(true), s.Ellipsis("…"), s.MinWidth(0))
							}
						})
					})
					ui.Box().Style(s.Width(1), s.Height(14), s.Background(s.RGBA(255, 255, 255, 0.16)), s.NoShrink(true))
					ui.Button("").Label(locales.CaptureQRCopyBtn).Style(
						s.Height(25), s.Padding(0, 10), s.Radius(999), s.MinHeight(0),
						s.Gap(4), s.Align(s.Center), s.NoShrink(true),
						s.Background(s.Palette.Accent.Alpha(0.22)), s.BorderColor(s.Transparent),
						s.TextColor(kakiCream), s.FontSize(11.5), s.FontWeight(s.Semibold),
						s.Cursor(s.CursorPointer),
						s.Hover(s.Background(s.Palette.Accent.Alpha(0.36)), s.TextColor(s.RGB(255, 255, 255))),
					).OnClick(func() {
						if p.onSelectQR != nil {
							p.onSelectQR(p, item, true)
						}
					}).Children(func() {
						ui.Icon(iconCopy).Style(s.Width(11), s.Height(11), s.NoShrink(true))
						ui.Text(locales.CaptureQRCopyBtn).Style(s.NoWrap(true), s.MaxLines(1))
					})
				})
			}
		})

		// Layer 4: Top branded HUD pill (hidden while actively dragging so top edge is unobstructed)
		ui.Show(func() bool { return !p.dragging.Get() }, func() {
			ui.Row().Style(
				s.Position(s.Absolute), s.Top(hudTop), s.Height(44),
				s.Dynamic(func() s.Attr {
					_ = c.Locale()
					hudW := captureOverlayHUDWidth(maxW, p.flows)
					hudX := (maxW - hudW) / 2
					return s.Of(s.Left(hudX), s.Width(hudW))
				}),
				s.Padding(0, 14), s.Gap(10), s.Align(s.Center),
				s.Radius(22), s.Overflow(s.Clip), s.Cursor(s.CursorDefault),
				s.Background(s.Hex("#201816").Alpha(0.90)),
				s.BorderWidth(1), s.BorderColor(kakiCream.Alpha(0.18)),
			).Children(func() {
				ui.Icon(iconBrandMark).Style(s.Width(18), s.Height(18), s.TextColor(s.RGB(255, 255, 255)), s.NoShrink(true))
				ui.Text(func() string { return locales.CaptureHUDTitle(appName()) }).Style(
					s.FontSize(12), s.FontWeight(s.Bold), s.TextColor(s.RGB(255, 255, 255)), s.NoWrap(true), s.NoShrink(true),
				)
				ui.Box().Style(s.Width(1), s.Height(14), s.Background(s.RGB(255, 255, 255).Alpha(0.20)), s.NoShrink(true))
				ui.Text(func() string {
					if p.hasSel.Get() {
						return locales.CaptureOverlayHintAdjust()
					}
					if len(p.detectedQRs.Get()) > 0 {
						return locales.CaptureOverlayHintDrawOrQR()
					}
					return locales.CaptureOverlayHintDraw()
				}).Style(s.FontSize(11), s.TextColor(s.RGB(225, 225, 228)), s.SingleLine(true), s.Grow(1), s.MinWidth(0))
				if len(p.flows) > 0 {
					ui.Row().Style(s.Direction(s.Horizontal), s.Gap(4), s.Align(s.Center), s.NoShrink(true)).Children(func() {
						for _, f := range p.flows {
							fid := f.ID
							fname := f.Name
							ui.Button("").Label(fname).Tooltip(fname).Style(s.Dynamic(func() s.Attr {
								if p.activeFlowID.Get() == fid {
									return s.Of(s.Padding(3, 10), s.Radius(999), s.FontSize(11), s.FontWeight(s.Bold),
										s.Background(s.Palette.Accent), s.BorderColor(s.Transparent), s.TextColor(s.Palette.AccentText),
										s.Hover(s.Background(s.Palette.AccentHover)), s.Pressed(s.Background(s.Palette.AccentPressed)),
										s.MaxWidth(210), s.Overflow(s.Clip), s.NoShrink(true), s.MinHeight(0))
								}
								return s.Of(s.Padding(3, 10), s.Radius(999), s.FontSize(11),
									s.Background(s.RGB(255, 255, 255).Alpha(0.10)), s.BorderColor(s.Transparent), s.TextColor(s.RGB(225, 225, 228)),
									s.Hover(s.Background(s.RGB(255, 255, 255).Alpha(0.18))),
									s.MaxWidth(210), s.Overflow(s.Clip), s.NoShrink(true), s.MinHeight(0))
							})).Children(func() {
								ui.Text(fname).Style(s.SingleLine(true), s.MinWidth(0))
							}).OnClick(func() {
								p.activeFlowID.Set(fid)
							})
						}
					})
				}
			})
		})

		// Layer 5: Floating Confirmation Toolbar anchored cleanly below/above the selection box
		ui.Dynamic(func() {
			if !p.hasSel.Get() || p.dragging.Get() {
				return
			}
			r := p.sel.Get()
			if r.W < minCaptureSelSize || r.H < minCaptureSelSize {
				return
			}
			const barW float32 = 276
			const barH float32 = 40
			barX := clampFloat32(r.X+r.W-barW, 12, max(12, maxW-barW-12))
			barY := r.Y + r.H + 10
			if barY+barH > maxH-12 {
				barY = r.Y - barH - 10
			}
			if barY < hudClearBottom {
				barY = clampFloat32(r.Y+r.H-barH-10, hudClearBottom, max(hudClearBottom, maxH-barH-12))
			}

			ui.Row().Style(
				s.Position(s.Absolute), s.Top(barY), s.Left(barX), s.Height(barH),
				s.Padding(0, 8), s.Gap(6), s.Align(s.Center),
				s.Radius(10),
				s.Background(s.Hex("#261D1B").Alpha(0.94)),
				s.BorderWidth(1), s.BorderColor(kakiCream.Alpha(0.18)),
				s.Cursor(s.CursorDefault),
			).Children(func() {
				ui.Button("").Label(locales.CaptureOverlayReset).Style(
					s.Padding(5, 9), s.Radius(7), s.FontSize(12), s.Gap(4), s.MinHeight(0),
					s.Background(s.Transparent), s.BorderColor(s.Transparent), s.TextColor(s.RGB(225, 225, 228)),
					s.Hover(s.Background(s.RGB(255, 255, 255).Alpha(0.12))),
				).Children(func() {
					btnIcon(iconRotateCcw)
					ui.Text(locales.CaptureOverlayReset).Style(s.NoWrap(true), s.MaxLines(1))
				}).OnClick(func() {
					p.clearSelection()
				})

				ui.Button("").Label(locales.CaptureOverlayCancel).Style(
					s.Padding(5, 9), s.Radius(7), s.FontSize(12), s.Gap(4), s.MinHeight(0),
					s.Background(s.Transparent), s.BorderColor(s.Transparent), s.TextColor(s.RGB(225, 225, 228)),
					s.Hover(s.Background(s.RGB(255, 255, 255).Alpha(0.12))),
				).Children(func() {
					btnIcon(iconClose)
					ui.Text(locales.CaptureOverlayCancel).Style(s.NoWrap(true), s.MaxLines(1))
				}).OnClick(func() {
					if p.onCancel != nil {
						p.onCancel()
					}
				})

				ui.Button("").Label(locales.CaptureOverlayConfirm).Style(
					s.Padding(5, 12), s.Radius(7), s.FontSize(12), s.FontWeight(s.Semibold), s.Gap(5), s.MinHeight(0),
					s.Background(s.Palette.Accent), s.BorderColor(s.Transparent), s.TextColor(s.Palette.AccentText),
					s.Hover(s.Background(s.Palette.AccentHover)), s.Pressed(s.Background(s.Palette.AccentPressed)),
				).Children(func() {
					btnIcon(iconCheck)
					ui.Text(locales.CaptureOverlayConfirm).Style(s.NoWrap(true), s.MaxLines(1))
				}).OnClick(func() {
					confirm()
				})
			})
		})
	})
}

type captureOverlaySession struct {
	gen      uint64
	canceled atomic.Bool
	finished atomic.Bool
	mu       sync.Mutex
	panes    []*captureDisplayPane
	resCh    chan captureOverlayResult
	closeFn  func([]*captureDisplayPane)
}

func (s *captureOverlaySession) closeWindowsAsync() {
	s.mu.Lock()
	cur := s.panes
	s.panes = nil
	s.mu.Unlock()
	if len(cur) == 0 {
		return
	}
	if s.closeFn != nil {
		go s.closeFn(cur)
		return
	}
	hasWin := false
	for _, p := range cur {
		if p.win != nil && !p.win.IsDestroyed() {
			hasWin = true
			break
		}
	}
	if !hasWin {
		return
	}
	go func(list []*captureDisplayPane) {
		mygo.RunOnMain(func() {
			for _, p := range list {
				if p.win != nil && !p.win.IsDestroyed() {
					p.win.Hide()
					p.win.Close()
				}
			}
		})
	}(cur)
}

func (s *captureOverlaySession) deliver(res captureOverlayResult) {
	if s.finished.CompareAndSwap(false, true) {
		select {
		case s.resCh <- res:
		default:
		}
	}
}

func (s *captureOverlaySession) cancel() {
	s.canceled.Store(true)
	s.closeWindowsAsync()
	s.deliver(captureOverlayResult{err: errCaptureCanceled})
}

// captureOverlay orchestrates multi-monitor frozen-screen interactive capture.
type captureOverlay struct {
	a      *app
	mu     sync.Mutex
	gen    uint64
	active *captureOverlaySession

	// Optional hooks for deterministic headless lifecycle tests.
	displaysFn       func() []mygo.Display
	cursorDisplayFn  func() mygo.Display
	openWindowsFn    func(ctx context.Context, sess *captureOverlaySession, panes []*captureDisplayPane, cursorDisplay mygo.Display)
	closeWindowsFn   func([]*captureDisplayPane)
	detectBarcodesFn func(ctx context.Context, png []byte) ([]core.Barcode, error)
	deliverQRsFn     func(pane *captureDisplayPane, items []detectedCaptureQR)
}

func newCaptureOverlay(a *app) *captureOverlay {
	return &captureOverlay{a: a}
}

func (co *captureOverlay) clearIfActive(sess *captureOverlaySession) {
	co.mu.Lock()
	if co.active == sess {
		co.active = nil
	}
	co.mu.Unlock()
}

func (co *captureOverlay) cancelActive() {
	co.mu.Lock()
	sess := co.active
	co.active = nil
	co.mu.Unlock()
	if sess != nil {
		sess.cancel()
	}
}

func (co *captureOverlay) run(ctx context.Context, dc displayCapturer, activeFlowID string, flows []core.Flow) ([]byte, string, error) {
	res := co.runOutcome(ctx, dc, activeFlowID, flows)
	return res.png, res.flowID, res.err
}

func (co *captureOverlay) runOutcome(ctx context.Context, dc displayCapturer, activeFlowID string, flows []core.Flow) captureOverlayResult {
	co.mu.Lock()
	co.gen++
	prev := co.active
	sess := &captureOverlaySession{
		gen:     co.gen,
		resCh:   make(chan captureOverlayResult, 1),
		closeFn: co.closeWindowsFn,
	}
	co.active = sess
	co.mu.Unlock()

	if prev != nil {
		prev.cancel()
	}

	var displays []mygo.Display
	if co.displaysFn != nil {
		displays = co.displaysFn()
	} else {
		displays = mygo.Screen.Displays()
	}
	if len(displays) == 0 {
		co.clearIfActive(sess)
		return captureOverlayResult{flowID: activeFlowID, err: errors.New("no displays found")}
	}

	// Capture every display in parallel for instantaneous screen freeze ("时停").
	type shot struct {
		d   mygo.Display
		png []byte
		err error
	}
	shots := make([]shot, len(displays))
	var wg sync.WaitGroup
	for i, d := range displays {
		i, d := i, d
		wg.Add(1)
		go func() {
			defer wg.Done()
			var raw []byte
			var err error
			if dic, ok := dc.(displayInfoCapturer); ok {
				raw, err = dic.captureDisplayInfo(ctx, d)
			} else {
				raw, err = dc.captureDisplay(ctx, d.Bounds)
			}
			shots[i] = shot{d: d, png: raw, err: err}
		}()
	}
	wg.Wait()

	if ctx.Err() != nil || sess.canceled.Load() {
		co.clearIfActive(sess)
		sess.cancel()
		return captureOverlayResult{flowID: activeFlowID, err: errCaptureCanceled}
	}

	var panes []*captureDisplayPane
	var firstErr error
	for _, sh := range shots {
		if sh.err != nil {
			if firstErr == nil {
				firstErr = sh.err
			}
			continue
		}
		if len(sh.png) == 0 {
			continue
		}
		cfgImg, err := png.DecodeConfig(bytes.NewReader(sh.png))
		if err != nil {
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		var bmp *ui.Bitmap
		if co.openWindowsFn == nil {
			bmp, err = ui.DecodeBitmap(sh.png)
			if err != nil {
				if firstErr == nil {
					firstErr = err
				}
				continue
			}
		}
		pane := newCaptureDisplayPane(sh.d, sh.png, bmp, cfgImg.Width, cfgImg.Height, activeFlowID, flows)
		if co.a != nil {
			pane.themeCfg = co.a.config()
		} else {
			pane.themeCfg = core.DefaultConfig()
		}
		panes = append(panes, pane)
	}
	if len(panes) == 0 {
		co.clearIfActive(sess)
		if firstErr != nil {
			return captureOverlayResult{flowID: activeFlowID, err: fmt.Errorf("%w: %v", errFreezeCaptureUnavailable, firstErr)}
		}
		return captureOverlayResult{flowID: activeFlowID, err: errCaptureCanceled}
	}

	clearOthers := func(except *captureDisplayPane) {
		for _, other := range panes {
			if other == except || other.win == nil || other.win.IsDestroyed() {
				continue
			}
			o := other
			o.win.Update(func() {
				if o.win == nil || o.win.IsDestroyed() {
					return
				}
				o.clearSelection()
			})
		}
	}

	for _, p := range panes {
		p.onClearOthers = clearOthers
		p.onCancel = func() {
			co.clearIfActive(sess)
			sess.cancel()
		}
		p.onSelectQR = func(chosen *captureDisplayPane, item detectedCaptureQR, copyOnly bool) {
			if !sess.finished.CompareAndSwap(false, true) {
				sess.closeWindowsAsync()
				return
			}
			sess.canceled.Store(true)
			co.clearIfActive(sess)
			fid := chosen.activeFlowID.Peek()
			sess.closeWindowsAsync()
			act := captureActionOpenQR
			if copyOnly {
				act = captureActionCopyQR
			}
			bc := item.code
			select {
			case sess.resCh <- captureOverlayResult{
				action:     act,
				directCode: &bc,
				png:        append([]byte(nil), item.cropPNG...),
				flowID:     fid,
			}:
			default:
			}
		}
		p.onConfirm = func(chosen *captureDisplayPane) {
			sel := chosen.sel.Peek()
			if sel.W < minCaptureSelSize || sel.H < minCaptureSelSize {
				return
			}
			if !sess.finished.CompareAndSwap(false, true) {
				sess.closeWindowsAsync()
				return
			}
			sess.canceled.Store(true)
			co.clearIfActive(sess)
			fid := chosen.activeFlowID.Peek()
			raw := chosen.rawPNG
			dw, dh := chosen.display.Bounds.Width, chosen.display.Bounds.Height
			// Close the frozen overlay immediately so the UI unfreezes without waiting,
			// then crop the exact Retina pixels off the main thread.
			sess.closeWindowsAsync()
			go func() {
				cropped, err := cropFrozenPNG(raw, dw, dh, sel)
				select {
				case sess.resCh <- captureOverlayResult{png: cropped, flowID: fid, err: err}:
				default:
				}
			}()
		}
	}

	var cursorDisplay mygo.Display
	if co.cursorDisplayFn != nil {
		cursorDisplay = co.cursorDisplayFn()
	} else {
		cursorDisplay = mygo.Screen.DisplayNearestPoint(mygo.Screen.CursorScreenPoint())
	}

	if co.openWindowsFn != nil {
		co.openWindowsFn(ctx, sess, panes, cursorDisplay)
	} else {
		mygo.RunOnMain(func() {
			if sess.canceled.Load() || ctx.Err() != nil {
				return
			}
			var focusWin *mygo.Window
			created := make([]*mygo.Window, 0, len(panes))
			for _, p := range panes {
				pane := p
				pane.topSafeInset = displayTopSafeInset(pane.display.ID)
				w := mygo.NewWindow(mygo.WindowOptions{
					Title:         appName(),
					Panel:         true,
					Hidden:        true,
					Frameless:     true,
					DisableShadow: true,
					DisableResize: runtime.GOOS != "linux",
					AlwaysOnTop:   true,
					X:             pane.display.Bounds.X,
					Y:             pane.display.Bounds.Y,
					Width:         pane.display.Bounds.Width,
					Height:        pane.display.Bounds.Height,
					Content:       ui.View(pane.view),
				})
				pane.win = w
				created = append(created, w)
				elevateCaptureOverlayWindow(w, pane.display)
				if pane.display.ID == cursorDisplay.ID || focusWin == nil {
					focusWin = w
				}
			}
			sess.mu.Lock()
			if sess.canceled.Load() || ctx.Err() != nil {
				sess.mu.Unlock()
				for _, w := range created {
					if w != nil && !w.IsDestroyed() {
						w.Hide()
						w.Close()
					}
				}
				return
			}
			sess.panes = panes
			sess.mu.Unlock()

			for _, p := range panes {
				if p.win != nil && !p.win.IsDestroyed() {
					if p.win == focusWin {
						p.win.Show()
					} else {
						p.win.ShowInactive()
					}
					if !(runtime.GOOS == "linux" && p.win.IsFullScreen()) && p.win.Bounds() != p.display.Bounds {
						p.win.SetBounds(p.display.Bounds)
					}
				}
			}
			if focusWin != nil && !focusWin.IsDestroyed() {
				focusWin.Focus()
			}
		})
	}

	// Launch non-blocking background 2D barcode scans on each frozen pane so
	// QR highlights appear within milliseconds without delaying the screen freeze.
	detectFn := co.detectBarcodesFn
	if detectFn == nil && co.a != nil && co.a.desk != nil {
		desk := co.a.desk
		detectFn = func(dctx context.Context, raw []byte) ([]core.Barcode, error) {
			return detectDesktopBarcodes(dctx, desk, raw)
		}
	}
	if detectFn != nil {
		for _, p := range panes {
			pane := p
			raw := pane.rawPNG
			dw, dh := pane.display.Bounds.Width, pane.display.Bounds.Height
			headless := co.openWindowsFn != nil
			go func() {
				if sess.canceled.Load() || sess.finished.Load() || ctx.Err() != nil {
					return
				}
				codes, err := detectFn(ctx, raw)
				if err != nil || len(codes) == 0 || sess.canceled.Load() || sess.finished.Load() || ctx.Err() != nil {
					return
				}
				const maxHighlightQRs = 8
				items := make([]detectedCaptureQR, 0, min(len(codes), maxHighlightQRs))
				for _, c := range codes {
					if len(items) >= maxHighlightQRs {
						break
					}
					lr, ok := captureQRLogicalRect(c, float32(dw), float32(dh))
					if !ok {
						continue
					}
					cropped, cerr := cropFrozenPNG(raw, dw, dh, lr)
					if cerr != nil {
						continue
					}
					var bmp *ui.Bitmap
					if !headless {
						bmp, _ = ui.DecodeBitmap(cropped)
					}
					items = append(items, detectedCaptureQR{
						code:    c,
						rect:    lr,
						cropPNG: cropped,
						cropBmp: bmp,
					})
				}
				if len(items) == 0 || sess.canceled.Load() || sess.finished.Load() || ctx.Err() != nil {
					return
				}
				if !headless {
					mygo.RunOnMain(func() {
						if sess.canceled.Load() || sess.finished.Load() || pane.win == nil || pane.win.IsDestroyed() {
							return
						}
						pane.win.Update(func() {
							if sess.canceled.Load() || sess.finished.Load() || pane.win == nil || pane.win.IsDestroyed() {
								return
							}
							pane.detectedQRs.Set(items)
						})
					})
				} else if co.deliverQRsFn != nil {
					co.deliverQRsFn(pane, items)
				}
			}()
		}
	}

	select {
	case res := <-sess.resCh:
		co.clearIfActive(sess)
		return res
	case <-ctx.Done():
		co.clearIfActive(sess)
		sess.cancel()
		res := <-sess.resCh
		return res
	}
}
