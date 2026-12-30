package main

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/color"
	"image/png"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	core "github.com/ayuilos/myaoi/internal/core"
	"github.com/ayuilos/myaoi/locales"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

func TestHitTestCaptureRect(t *testing.T) {
	r := captureRect{X: 100, Y: 100, W: 200, H: 150}
	cases := []struct {
		name   string
		px, py float32
		want   captureDragMode
	}{
		{"nw corner", 100, 100, dragNW},
		{"ne corner", 300, 100, dragNE},
		{"sw corner", 100, 250, dragSW},
		{"se corner", 300, 250, dragSE},
		{"north edge", 200, 102, dragN},
		{"south edge", 200, 248, dragS},
		{"west edge", 98, 175, dragW},
		{"east edge", 302, 175, dragE},
		{"interior move", 200, 175, dragMove},
		{"outside draw", 40, 40, dragDraw},
	}
	for _, tc := range cases {
		if got := hitTestCaptureRect(r, tc.px, tc.py); got != tc.want {
			t.Errorf("%s (%v,%v): got %v, want %v", tc.name, tc.px, tc.py, got, tc.want)
		}
	}
}

func TestApplyCaptureDragResizeAndMove(t *testing.T) {
	orig := captureRect{X: 100, Y: 100, W: 200, H: 100}

	// Reverse draw (bottom-right to top-left) normalizes cleanly.
	drawn := applyCaptureDrag(dragDraw, captureRect{}, 300, 250, 100, 50, 1000, 800)
	if drawn != (captureRect{X: 100, Y: 50, W: 200, H: 200}) {
		t.Fatalf("reverse draw = %+v", drawn)
	}

	// Move clamps to display bounds without shrinking width/height.
	moved := applyCaptureDrag(dragMove, orig, 150, 150, 990, 790, 1000, 800)
	if moved != (captureRect{X: 800, Y: 700, W: 200, H: 100}) {
		t.Fatalf("clamped move = %+v", moved)
	}

	// Resize SE corner expands smoothly.
	resized := applyCaptureDrag(dragSE, orig, 300, 200, 450, 320, 1000, 800)
	if resized != (captureRect{X: 100, Y: 100, W: 350, H: 220}) {
		t.Fatalf("resize SE = %+v", resized)
	}

	// Resize NW corner dragged past SE flips cleanly.
	flipped := applyCaptureDrag(dragNW, orig, 100, 100, 400, 300, 1000, 800)
	if flipped != (captureRect{X: 300, Y: 200, W: 100, H: 100}) {
		t.Fatalf("flipped NW = %+v", flipped)
	}

	// Nudge clamps cleanly.
	nudged := nudgeCaptureRect(orig, -500, 10, 1000, 800)
	if nudged != (captureRect{X: 0, Y: 110, W: 200, H: 100}) {
		t.Fatalf("nudged = %+v", nudged)
	}
}

func TestCropFrozenPNGRetinaAccuracy(t *testing.T) {
	// Synthetic 2x Retina display: logical 200x100, physical PNG 400x200.
	// Paint logical region (50, 25, 100, 50) => physical (100..300, 50..150) solid red.
	img := image.NewNRGBA(image.Rect(0, 0, 400, 200))
	bg := color.NRGBA{R: 20, G: 30, B: 40, A: 255}
	fg := color.NRGBA{R: 210, G: 80, B: 50, A: 255}
	for y := 0; y < 200; y++ {
		for x := 0; x < 400; x++ {
			if x >= 100 && x < 300 && y >= 50 && y < 150 {
				img.SetNRGBA(x, y, fg)
			} else {
				img.SetNRGBA(x, y, bg)
			}
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}

	croppedBytes, err := cropFrozenPNG(buf.Bytes(), 200, 100, captureRect{X: 50, Y: 25, W: 100, H: 50})
	if err != nil {
		t.Fatalf("cropFrozenPNG: %v", err)
	}
	decoded, err := png.Decode(bytes.NewReader(croppedBytes))
	if err != nil {
		t.Fatalf("png.Decode cropped: %v", err)
	}
	if decoded.Bounds().Dx() != 200 || decoded.Bounds().Dy() != 100 {
		t.Fatalf("cropped size = %dx%d, want 200x100", decoded.Bounds().Dx(), decoded.Bounds().Dy())
	}
	r, g, b, _ := decoded.At(decoded.Bounds().Min.X+10, decoded.Bounds().Min.Y+10).RGBA()
	if uint8(r>>8) != fg.R || uint8(g>>8) != fg.G || uint8(b>>8) != fg.B {
		t.Fatalf("cropped pixel = (%d,%d,%d), want (%d,%d,%d)", r>>8, g>>8, b>>8, fg.R, fg.G, fg.B)
	}
}

func TestCaptureOverlayViewTwoStepConfirmAndAdjust(t *testing.T) {
	// Build a minimal valid frozen PNG.
	img := image.NewNRGBA(image.Rect(0, 0, 800, 500))
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	bmp, err := ui.DecodeBitmap(buf.Bytes())
	if err != nil {
		t.Fatal(err)
	}

	d := mygo.Display{Bounds: mygo.Rectangle{X: 0, Y: 0, Width: 800, Height: 500}, ScaleFactor: 1}
	flows := []core.Flow{
		{ID: "builtin.ocr_translate", Name: "截图识别并翻译"},
		{ID: "builtin.ocr_academic", Name: "论文截图精读"},
	}
	pane := newCaptureDisplayPane(d, buf.Bytes(), bmp, 800, 500, "builtin.ocr_translate", flows)
	confirmed := 0
	canceled := 0
	pane.onConfirm = func(*captureDisplayPane) { confirmed++ }
	pane.onCancel = func() { canceled++ }

	tt := ui.NewTester(pane.view, 800, 500)
	defer tt.Close()
	tt.Frame()

	// Initial state: no selection, confirm toolbar NOT shown yet.
	if strings.Contains(strings.Join(tt.Texts(), "\n"), locales.CaptureOverlayConfirm()) {
		t.Fatal("confirm button should not appear before selecting a region")
	}

	// Simulate dragging a selection rectangle -> enters adjust/confirm mode without auto-confirming!
	tt.Drag(ui.Point{X: 120, Y: 120}, ui.Point{X: 420, Y: 320})
	tt.Frame()

	if confirmed != 0 {
		t.Fatalf("mouse-up must NOT auto-confirm; confirmed=%d", confirmed)
	}
	if !pane.hasSel.Peek() {
		t.Fatal("expected hasSel to be true after drag")
	}
	r := pane.sel.Peek()
	if r.W != 300 || r.H != 200 {
		t.Fatalf("selection = %+v, want 300x200", r)
	}
	if !strings.Contains(strings.Join(tt.Texts(), "\n"), locales.CaptureOverlayConfirm()) {
		t.Fatalf("expected confirm button in adjust mode, texts: %v", tt.Texts())
	}

	// Pressing Enter confirms the adjusted region.
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if confirmed != 1 || canceled != 0 {
		t.Fatalf("after Enter: confirmed=%d canceled=%d, want 1/0", confirmed, canceled)
	}
}

func TestCaptureOverlayMinSelectionRejectsZeroSizeConfirm(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 800, 500))
	var buf bytes.Buffer
	_ = png.Encode(&buf, img)
	bmp, err := ui.DecodeBitmap(buf.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	d := mygo.Display{Bounds: mygo.Rectangle{X: 0, Y: 0, Width: 800, Height: 500}, ScaleFactor: 1}
	pane := newCaptureDisplayPane(d, buf.Bytes(), bmp, 800, 500, "builtin.ocr_translate", nil)
	confirmed := 0
	pane.onConfirm = func(*captureDisplayPane) { confirmed++ }

	tt := ui.NewTester(pane.view, 800, 500)
	defer tt.Close()
	tt.Frame()

	// Set a degenerate 0x0 selection directly and press Enter -> must NOT confirm.
	pane.sel.Set(captureRect{X: 100, Y: 100, W: 0, H: 0})
	pane.hasSel.Set(true)
	tt.Frame()
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if confirmed != 0 {
		t.Fatalf("zero-sized selection must not confirm, confirmed=%d", confirmed)
	}

	// Draw a valid 200x150 rect, then drag its SE handle onto NW (shrinking to 0x0) -> restores prior valid rect.
	tt.Drag(ui.Point{X: 100, Y: 100}, ui.Point{X: 300, Y: 250})
	tt.Frame()
	tt.Drag(ui.Point{X: 300, Y: 250}, ui.Point{X: 100, Y: 100})
	tt.Frame()
	r := pane.sel.Peek()
	if r.W < minCaptureSelSize || r.H < minCaptureSelSize {
		t.Fatalf("shrinking via handle left degenerate selection: %+v", r)
	}
}

type fakeDisplayCapturer struct {
	fn func(ctx context.Context, bounds mygo.Rectangle) ([]byte, error)
}

func (f fakeDisplayCapturer) captureDisplay(ctx context.Context, bounds mygo.Rectangle) ([]byte, error) {
	return f.fn(ctx, bounds)
}

func makeTestPNG(w, h int) []byte {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			img.SetNRGBA(x, y, color.NRGBA{R: 180, G: 90, B: 60, A: 255})
		}
	}
	var buf bytes.Buffer
	_ = png.Encode(&buf, img)
	return buf.Bytes()
}

func TestCaptureOverlayLifecycleCancelAndDoubleRun(t *testing.T) {
	pngBytes := makeTestPNG(400, 200)
	disp := mygo.Display{ID: 1, Bounds: mygo.Rectangle{X: 0, Y: 0, Width: 200, Height: 100}, ScaleFactor: 2}

	// 1. Cancel before window creation -> zero windows opened, clean errCaptureCanceled.
	t.Run("cancel before window creation", func(t *testing.T) {
		var opened atomic.Int32
		co := newCaptureOverlay(nil)
		co.displaysFn = func() []mygo.Display { return []mygo.Display{disp} }
		co.cursorDisplayFn = func() mygo.Display { return disp }
		co.openWindowsFn = func(_ context.Context, sess *captureOverlaySession, _ []*captureDisplayPane, _ mygo.Display) {
			if !sess.canceled.Load() {
				opened.Add(1)
			}
		}
		ctx, cancel := context.WithCancel(context.Background())
		dc := fakeDisplayCapturer{fn: func(_ context.Context, _ mygo.Rectangle) ([]byte, error) {
			cancel()
			return pngBytes, nil
		}}
		_, _, err := co.run(ctx, dc, "builtin.ocr_translate", nil)
		if !errors.Is(err, errCaptureCanceled) {
			t.Fatalf("got err=%v, want errCaptureCanceled", err)
		}
		if opened.Load() != 0 {
			t.Fatalf("expected 0 windows opened after pre-cancel, got %d", opened.Load())
		}
	})

	// 2. Rapid double run(): first run cancels cleanly with zero orphan windows; second confirms with background Retina crop.
	t.Run("double run and background confirm crop", func(t *testing.T) {
		var opened atomic.Int32
		var closed atomic.Int32
		firstReady := make(chan struct{})
		secondReady := make(chan *captureDisplayPane, 1)

		co := newCaptureOverlay(nil)
		co.displaysFn = func() []mygo.Display { return []mygo.Display{disp} }
		co.cursorDisplayFn = func() mygo.Display { return disp }
		co.closeWindowsFn = func(panes []*captureDisplayPane) {
			closed.Add(int32(len(panes)))
		}
		co.openWindowsFn = func(_ context.Context, sess *captureOverlaySession, panes []*captureDisplayPane, _ mygo.Display) {
			if sess.canceled.Load() {
				return
			}
			sess.mu.Lock()
			if sess.canceled.Load() {
				sess.mu.Unlock()
				return
			}
			sess.panes = panes
			sess.mu.Unlock()
			n := opened.Add(1)
			if n == 1 {
				close(firstReady)
			} else {
				secondReady <- panes[0]
			}
		}

		dc := fakeDisplayCapturer{fn: func(_ context.Context, _ mygo.Rectangle) ([]byte, error) {
			return pngBytes, nil
		}}

		err1Ch := make(chan error, 1)
		go func() {
			_, _, err := co.run(context.Background(), dc, "builtin.ocr_translate", nil)
			err1Ch <- err
		}()
		<-firstReady

		res2Ch := make(chan captureOverlayResult, 1)
		go func() {
			gotPNG, fid, err := co.run(context.Background(), dc, "builtin.ocr_academic", nil)
			res2Ch <- captureOverlayResult{png: gotPNG, flowID: fid, err: err}
		}()

		select {
		case err1 := <-err1Ch:
			if !errors.Is(err1, errCaptureCanceled) {
				t.Fatalf("first run err=%v, want errCaptureCanceled", err1)
			}
		case <-time.After(3 * time.Second):
			t.Fatal("first run hung after second run started")
		}

		p2 := <-secondReady
		p2.sel.Set(captureRect{X: 20, Y: 10, W: 80, H: 40})
		p2.hasSel.Set(true)
		p2.onConfirm(p2)

		select {
		case res2 := <-res2Ch:
			if res2.err != nil {
				t.Fatalf("second run confirm err=%v", res2.err)
			}
			if res2.flowID != "builtin.ocr_academic" {
				t.Fatalf("flowID = %q, want builtin.ocr_academic", res2.flowID)
			}
			cfgImg, err := png.DecodeConfig(bytes.NewReader(res2.png))
			if err != nil || cfgImg.Width != 160 || cfgImg.Height != 80 {
				t.Fatalf("cropped Retina size = %dx%d (err=%v), want 160x80", cfgImg.Width, cfgImg.Height, err)
			}
		case <-time.After(3 * time.Second):
			t.Fatal("second run confirm hung")
		}

		// Wait briefly for async close callbacks to complete.
		deadline := time.Now().Add(2 * time.Second)
		for closed.Load() < opened.Load() && time.Now().Before(deadline) {
			time.Sleep(5 * time.Millisecond)
		}
		if closed.Load() != opened.Load() {
			t.Fatalf("orphan windows detected: opened=%d closed=%d", opened.Load(), closed.Load())
		}
	})

	// 3. Simultaneous onCancel + ctx.Done() + cancelActive() (OnWillQuit) -> zero deadlock.
	t.Run("simultaneous cancel and ctx done", func(t *testing.T) {
		var closeWg sync.WaitGroup
		closeWg.Add(1)
		ready := make(chan *captureDisplayPane, 1)

		co := newCaptureOverlay(nil)
		co.displaysFn = func() []mygo.Display { return []mygo.Display{disp} }
		co.cursorDisplayFn = func() mygo.Display { return disp }
		co.closeWindowsFn = func(_ []*captureDisplayPane) { closeWg.Done() }
		co.openWindowsFn = func(_ context.Context, sess *captureOverlaySession, panes []*captureDisplayPane, _ mygo.Display) {
			sess.mu.Lock()
			sess.panes = panes
			sess.mu.Unlock()
			ready <- panes[0]
		}
		dc := fakeDisplayCapturer{fn: func(_ context.Context, _ mygo.Rectangle) ([]byte, error) {
			return pngBytes, nil
		}}

		ctx, cancel := context.WithCancel(context.Background())
		done := make(chan error, 1)
		go func() {
			_, _, err := co.run(ctx, dc, "builtin.ocr_translate", nil)
			done <- err
		}()
		p := <-ready

		var raceWg sync.WaitGroup
		raceWg.Add(3)
		go func() { defer raceWg.Done(); p.onCancel() }()
		go func() { defer raceWg.Done(); cancel() }()
		go func() { defer raceWg.Done(); co.cancelActive() }()
		raceWg.Wait()

		select {
		case err := <-done:
			if !errors.Is(err, errCaptureCanceled) {
				t.Fatalf("err=%v, want errCaptureCanceled", err)
			}
		case <-time.After(3 * time.Second):
			t.Fatal("deadlock on simultaneous cancel")
		}
		closeWg.Wait()
	})
}

func TestCaptureOverlayHUDNoOverflowInEnglish(t *testing.T) {
	disp := mygo.Display{
		ID:       1,
		Bounds:   mygo.Rectangle{X: 0, Y: 0, Width: 1280, Height: 800},
		WorkArea: mygo.Rectangle{X: 0, Y: 0, Width: 1280, Height: 800},
	}
	flows := []core.Flow{
		{ID: "builtin.ocr_translate", Name: "Screenshot OCR & Translate"},
		{ID: "builtin.ocr_academic", Name: "Academic Paper Reader"},
	}
	pane := newCaptureDisplayPane(disp, nil, nil, 1280, 800, "builtin.ocr_translate", flows)
	tt := ui.NewTester(pane.view, 1280, 800)
	t.Cleanup(func() { tt.SetLocale("") })
	tt.SetLocale("")
	tt.SetLocale("en")
	tt.Frame()

	r1, ok1 := tt.Find("Screenshot OCR & Translate")
	r2, ok2 := tt.Find("Academic Paper Reader")
	if !ok1 || !ok2 {
		t.Fatalf("expected both English OCR flow pills in HUD, got ok1=%v ok2=%v texts=%q", ok1, ok2, tt.Texts())
	}
	if r1.W < 150 || r2.W < 130 {
		t.Fatalf("English OCR flow pills unexpectedly truncated: r1=%+v r2=%+v", r1, r2)
	}
	if r1.X+r1.W > r2.X+0.5 {
		t.Fatalf("English OCR flow pills overlap: r1=%+v r2=%+v", r1, r2)
	}
	if r2.X+r2.W > 1280-16 {
		t.Fatalf("English OCR flow pill overflows display right edge: r2=%+v", r2)
	}
	if u := tt.Untracked(); len(u) > 0 {
		t.Fatalf("untracked reads in English HUD: %v", u)
	}
	if se := tt.StaticEffects(); len(se) > 0 {
		t.Fatalf("static effects in English HUD: %v", se)
	}
}

func TestCaptureOverlayQRHighlightClickOpenAndQuickCopy(t *testing.T) {
	disp := mygo.Display{
		ID:       1,
		Bounds:   mygo.Rectangle{X: 0, Y: 0, Width: 960, Height: 600},
		WorkArea: mygo.Rectangle{X: 0, Y: 0, Width: 960, Height: 600},
	}
	rawPNG := makeTestPNG(960, 600)
	bmp, err := ui.DecodeBitmap(rawPNG)
	if err != nil {
		t.Fatal(err)
	}
	pane := newCaptureDisplayPane(disp, rawPNG, bmp, 960, 600, "builtin.ocr_translate", nil)
	var gotCode core.Barcode
	var gotCopyOnly bool
	selectCalls := 0
	pane.onSelectQR = func(_ *captureDisplayPane, item detectedCaptureQR, copyOnly bool) {
		selectCalls++
		gotCode = item.code
		gotCopyOnly = copyOnly
	}

	urlCode := core.ClassifyBarcode(core.SymbologyQR, "https://github.com/ayuilos/myaoi", core.BarcodeRect{X: 0.62, Y: 0.30, Width: 0.18, Height: 0.28})
	lr, ok := captureQRLogicalRect(urlCode, 960, 600)
	if !ok {
		t.Fatal("captureQRLogicalRect rejected valid QR")
	}
	pane.detectedQRs.Set([]detectedCaptureQR{{
		code:    urlCode,
		rect:    lr,
		cropPNG: rawPNG,
	}})

	tt := ui.NewTester(pane.view, 960, 600)
	defer tt.Close()
	tt.Frame()

	joined := strings.Join(tt.Texts(), "\n")
	if !strings.Contains(joined, "github.com") || !strings.Contains(joined, locales.CaptureQRCopyBtn()) {
		t.Fatalf("expected QR highlight pill in frozen overlay, got texts: %v", tt.Texts())
	}

	// Clicking "复制" fires 1-tap quick copy without starting a region drag.
	if err := tt.Click(locales.CaptureQRCopyBtn()); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if selectCalls != 1 || !gotCopyOnly || gotCode.Payload != urlCode.Payload {
		t.Fatalf("Copy click: calls=%d copyOnly=%v code=%+v", selectCalls, gotCopyOnly, gotCode)
	}
	if pane.hasSel.Peek() {
		t.Fatalf("clicking QR Copy button must not start a canvas drag")
	}

	// Clicking the QR domain summary fires direct Panel open (copyOnly=false).
	if err := tt.Click("github.com"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if selectCalls != 2 || gotCopyOnly {
		t.Fatalf("QR open click: calls=%d copyOnly=%v", selectCalls, gotCopyOnly)
	}

	// Dragging outside creates a normal selection and hides the QR floating pill.
	tt.Drag(ui.Point{X: 60, Y: 120}, ui.Point{X: 300, Y: 300})
	tt.Frame()
	if !pane.hasSel.Peek() {
		t.Fatal("expected manual drag selection to remain active")
	}
	if strings.Contains(strings.Join(tt.Texts(), "\n"), "github.com") {
		t.Fatalf("QR floating pill should hide once manual selection is active, got texts: %v", tt.Texts())
	}
}
