package main

import (
	"bytes"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"math"
	"testing"

	core "github.com/ayuilos/myaoi/internal/core"
	"github.com/makiuchi-d/gozxing"
	"github.com/makiuchi-d/gozxing/qrcode"
)

func renderTestQRImage(t *testing.T, payload string, size int, inverted bool) *image.RGBA {
	t.Helper()
	bm, err := qrcode.NewQRCodeWriter().Encode(payload, gozxing.BarcodeFormat_QR_CODE, size, size, nil)
	if err != nil {
		t.Fatalf("encode QR %q: %v", payload, err)
	}
	fg := color.RGBA{R: 0, G: 0, B: 0, A: 255}
	bg := color.RGBA{R: 255, G: 255, B: 255, A: 255}
	if inverted {
		fg, bg = bg, fg
	}
	w, h := bm.GetWidth(), bm.GetHeight()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			if bm.Get(x, y) {
				img.SetRGBA(x, y, fg)
			} else {
				img.SetRGBA(x, y, bg)
			}
		}
	}
	return img
}

func encodeTestPNG(t *testing.T, img image.Image) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("png.Encode: %v", err)
	}
	return buf.Bytes()
}

func TestDecodeBarcodesPureGoSingleInvertedAndMultiQR(t *testing.T) {
	// 1. Standard single URL QR code with white quiet zone
	urlPayload := "https://github.com/ayuilos/myaoi/releases/tag/v0.3.7"
	singlePNG := encodeTestPNG(t, renderTestQRImage(t, urlPayload, 280, false))
	codes, err := decodeBarcodesPureGo(singlePNG)
	if err != nil {
		t.Fatal(err)
	}
	if len(codes) != 1 || codes[0].Payload != urlPayload || codes[0].Kind != core.BarcodeKindURL || codes[0].Host != "github.com" {
		t.Fatalf("single QR decode mismatch: %+v", codes)
	}
	if codes[0].Bounds.Width < 0.5 || codes[0].Bounds.Height < 0.5 {
		t.Fatalf("expected accurate outer bounding box covering QR, got %+v", codes[0].Bounds)
	}

	// 2. Inverted dark-mode white-on-black Wi-Fi QR code
	wifiPayload := "WIFI:T:WPA;S:Myaoi-Studio-5G;P:Secr3tPass!;;"
	invPNG := encodeTestPNG(t, renderTestQRImage(t, wifiPayload, 280, true))
	invCodes, err := decodeBarcodesPureGo(invPNG)
	if err != nil {
		t.Fatal(err)
	}
	if len(invCodes) != 1 || invCodes[0].Kind != core.BarcodeKindWiFi || invCodes[0].WiFiSSID != "Myaoi-Studio-5G" || invCodes[0].WiFiPassword != "Secr3tPass!" {
		t.Fatalf("inverted Wi-Fi QR decode mismatch: %+v", invCodes)
	}

	// 3. Side-by-side multi-QR canvas (two distinct QR codes)
	canvas := image.NewRGBA(image.Rect(0, 0, 760, 360))
	draw.Draw(canvas, canvas.Bounds(), &image.Uniform{C: color.White}, image.Point{}, draw.Src)
	qr1 := renderTestQRImage(t, "https://lu.ma/myaoi-tokyo-2027", 260, false)
	qr2 := renderTestQRImage(t, "https://maps.apple.com/?q=Shibuya", 260, false)
	draw.Draw(canvas, image.Rect(40, 50, 300, 310), qr1, image.Point{}, draw.Src)
	draw.Draw(canvas, image.Rect(440, 50, 700, 310), qr2, image.Point{}, draw.Src)

	multiCodes, err := decodeBarcodesPureGo(encodeTestPNG(t, canvas))
	if err != nil {
		t.Fatal(err)
	}
	if len(multiCodes) != 2 {
		t.Fatalf("expected 2 QR codes on multi-QR canvas, got %d: %+v", len(multiCodes), multiCodes)
	}
	if multiCodes[0].Host != "lu.ma" || multiCodes[1].Host != "maps.apple.com" {
		t.Fatalf("unexpected multi-QR order/hosts: %+v", multiCodes)
	}
	if !(multiCodes[0].Bounds.X < 0.45 && multiCodes[1].Bounds.X > 0.50) {
		t.Fatalf("unexpected multi-QR bounds: left=%+v right=%+v", multiCodes[0].Bounds, multiCodes[1].Bounds)
	}
}

func TestFilterOCRLinesOutsideBarcodes(t *testing.T) {
	// Barcode at top-left normalized (0.70, 0.60, 0.25, 0.30)
	// => Vision bottom-left Y range is [0.10, 0.40].
	codes := []core.Barcode{{
		Symbology: core.SymbologyQR,
		Payload:   "https://lu.ma/myaoi-tokyo-2027",
		Bounds:    core.BarcodeRect{X: 0.70, Y: 0.60, Width: 0.25, Height: 0.30},
	}}
	lines := []ocrLine{
		{Text: "Tokyo Desktop AI Meetup 2027", X: 0.05, Y: 0.75, Width: 0.60, Height: 0.06}, // body text outside
		{Text: "口回", X: 0.76, Y: 0.22, Width: 0.08, Height: 0.06},                         // stray noise inside QR
		{Text: "Scan QR below for tickets", X: 0.05, Y: 0.02, Width: 0.50, Height: 0.05},  // caption outside
	}
	got := filterOCRLinesOutsideBarcodes(lines, codes)
	if len(got) != 2 {
		t.Fatalf("expected 2 kept lines, got %d: %+v", len(got), got)
	}
	if got[0].Text != "Tokyo Desktop AI Meetup 2027" || got[1].Text != "Scan QR below for tickets" {
		t.Fatalf("unexpected filtered lines: %+v", got)
	}
}

func TestGozxingResultBoundsNilAndNaNSafety(t *testing.T) {
	// Malformed image bytes must never panic or error fatally.
	if codes, err := decodeBarcodesPureGo([]byte("not-a-valid-png-or-jpeg")); err != nil || len(codes) != 0 {
		t.Fatalf("expected nil,nil on malformed image, got codes=%+v err=%v", codes, err)
	}
	// ResultPoints containing nil and NaN must never panic or emit NaN bounds.
	res := gozxing.NewResult(
		"https://example.com",
		nil,
		[]gozxing.ResultPoint{
			nil,
			gozxing.NewResultPoint(math.NaN(), 10),
			gozxing.NewResultPoint(40, 50),
			gozxing.NewResultPoint(120, 140),
		},
		gozxing.BarcodeFormat_QR_CODE,
	)
	rect := gozxingResultBounds(res, 200, 200)
	if math.IsNaN(rect.X) || math.IsNaN(rect.Y) || math.IsNaN(rect.Width) || math.IsNaN(rect.Height) {
		t.Fatalf("gozxingResultBounds emitted NaN: %+v", rect)
	}
	if rect.Width <= 0 || rect.Height <= 0 {
		t.Fatalf("expected non-empty finite rect from valid remaining points, got %+v", rect)
	}
}
