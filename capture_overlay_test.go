package main

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"strings"
	"testing"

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
