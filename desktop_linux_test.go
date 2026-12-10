//go:build linux && !android

package main

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/png"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"golang.org/x/image/font"
	"golang.org/x/image/font/basicfont"
	"golang.org/x/image/math/fixed"
)

func renderLinuxTestTextPNG(t *testing.T, lines []string) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 720, 320))
	for y := range 320 {
		for x := range 720 {
			img.Set(x, y, color.White)
		}
	}
	d := &font.Drawer{
		Dst:  img,
		Src:  image.NewUniform(color.Black),
		Face: basicfont.Face7x13,
	}
	y := 48
	for _, line := range lines {
		if line == "" {
			y += 38
			continue
		}
		d.Dot = fixed.P(36, y)
		d.DrawString(line)
		y += 22
	}
	// Scale 2x for crisp Tesseract OCR on basicfont glyphs.
	scaled := image.NewRGBA(image.Rect(0, 0, 1440, 640))
	for sy := range 640 {
		for sx := range 1440 {
			scaled.Set(sx, sy, img.At(sx/2, sy/2))
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, scaled); err != nil {
		t.Fatalf("png.Encode: %v", err)
	}
	return buf.Bytes()
}

func TestLinuxDesktopCaptureDisplay(t *testing.T) {
	if os.Getenv("WAYLAND_DISPLAY") == "" && os.Getenv("DISPLAY") == "" {
		t.Skip("no graphical display session in environment")
	}
	d := newDesktop()
	dic, ok := d.(displayInfoCapturer)
	if !ok {
		t.Fatal("linuxDesktop does not implement displayInfoCapturer")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	raw, err := dic.captureDisplayInfo(ctx, mygo.Display{
		Bounds: mygo.Rectangle{X: 0, Y: 0, Width: 320, Height: 180},
	})
	if err != nil {
		t.Fatalf("captureDisplayInfo failed: %v", err)
	}
	cfg, err := png.DecodeConfig(bytes.NewReader(raw))
	if err != nil {
		t.Fatalf("png.DecodeConfig: %v", err)
	}
	if cfg.Width < 320 || cfg.Height < 180 {
		t.Fatalf("unexpected captured PNG dimensions: %dx%d", cfg.Width, cfg.Height)
	}
}

func TestLinuxDesktopTesseractOCR(t *testing.T) {
	d := newDesktop()
	if !desktopSupportsSystemOCR(d) {
		t.Skip("tesseract not installed")
	}
	raw := renderLinuxTestTextPNG(t, []string{
		"First paragraph line one.",
		"First paragraph line two.",
		"",
		"Second paragraph starts here.",
	})
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	got, err := d.recognizeText(ctx, raw)
	if err != nil {
		t.Fatalf("recognizeText: %v", err)
	}
	if !strings.Contains(got, "First paragraph") || !strings.Contains(got, "Second paragraph") {
		t.Fatalf("unexpected OCR output: %q", got)
	}
	if !strings.Contains(got, "\n\n") {
		t.Fatalf("expected paragraph break in Tesseract OCR output, got: %q", got)
	}
}

func TestLinuxDesktopListAppsAndIcons(t *testing.T) {
	d := newDesktop()
	apps := listDesktopApps(d)
	if len(apps) == 0 {
		t.Skip("no XDG .desktop applications found on this machine")
	}
	foundIcon := false
	for _, a := range apps {
		if a.ID == "" || a.Name == "" || a.Path == "" {
			t.Fatalf("invalid app entry: %+v", a)
		}
		if b := desktopAppIconPNG(d, a.Path); len(b) > 0 {
			if _, err := png.DecodeConfig(bytes.NewReader(b)); err != nil {
				t.Fatalf("appIconPNG(%s) returned invalid PNG: %v", a.Path, err)
			}
			foundIcon = true
			break
		}
	}
	if !foundIcon {
		t.Log("no PNG app icon resolved from standard icon themes (SVG-only theme)")
	}
}

func TestLinuxDesktopFrontmostApp(t *testing.T) {
	if os.Getenv("WAYLAND_DISPLAY") == "" && os.Getenv("DISPLAY") == "" {
		t.Skip("no graphical display session in environment")
	}
	start := time.Now()
	app := newDesktop().frontmostApp()
	elapsed := time.Since(start)
	t.Logf("frontmostApp() => ID=%q Name=%q (elapsed=%v)", app.ID, app.Name, elapsed)
	if elapsed > 500*time.Millisecond {
		t.Fatalf("frontmostApp took too long: %v", elapsed)
	}
}
