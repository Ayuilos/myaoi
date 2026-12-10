//go:build windows

package main

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/color"
	"image/png"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"golang.org/x/image/font"
	"golang.org/x/image/font/basicfont"
	"golang.org/x/image/math/fixed"
)

func renderWinTestTextPNG(t *testing.T, lines []string) []byte {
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

func TestWinDesktopUIAInitAndQuery(t *testing.T) {
	d := newDesktop()
	if w, ok := d.(warmer); ok {
		w.warmUp()
	}
	start := time.Now()
	text, err := d.selectedText()
	elapsed := time.Since(start)
	t.Logf("selectedText() => text=%q err=%v (elapsed=%v)", text, err, elapsed)
	if err != nil && !errors.Is(err, errSelectionUnavailable) {
		t.Fatalf("unexpected selectedText error: %v", err)
	}
	if elapsed > 500*time.Millisecond {
		t.Fatalf("selectedText took too long: %v", elapsed)
	}
	app := d.frontmostApp()
	t.Logf("frontmostApp() => ID=%q Name=%q", app.ID, app.Name)
}

func TestWinDesktopCaptureDisplay(t *testing.T) {
	d := newDesktop()
	dic, ok := d.(displayInfoCapturer)
	if !ok {
		t.Fatal("winDesktop does not implement displayInfoCapturer")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	raw, err := dic.captureDisplayInfo(ctx, mygo.Display{
		Bounds:      mygo.Rectangle{X: 0, Y: 0, Width: 320, Height: 180},
		ScaleFactor: 1,
	})
	if err != nil {
		t.Fatalf("captureDisplayInfo failed: %v", err)
	}
	cfg, err := png.DecodeConfig(bytes.NewReader(raw))
	if err != nil {
		t.Fatalf("png.DecodeConfig: %v", err)
	}
	if cfg.Width != 320 || cfg.Height != 180 {
		t.Fatalf("unexpected captured PNG dimensions: %dx%d", cfg.Width, cfg.Height)
	}
}

func TestWinDesktopWindowsOCR(t *testing.T) {
	d := newDesktop()
	if !desktopSupportsSystemOCR(d) {
		t.Skip("PowerShell / Windows.Media.Ocr unavailable")
	}
	raw := renderWinTestTextPNG(t, []string{
		"First paragraph line one.",
		"First paragraph line two.",
		"",
		"Second paragraph starts here.",
	})
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	got, err := d.recognizeText(ctx, raw)
	if err != nil {
		t.Fatalf("recognizeText: %v", err)
	}
	t.Logf("Windows OCR output:\n%s", got)
	if !strings.Contains(got, "First") || !strings.Contains(got, "Second") {
		t.Fatalf("unexpected Windows OCR output: %q", got)
	}
	if !strings.Contains(got, "\n\n") {
		t.Fatalf("expected paragraph break in Windows OCR output, got: %q", got)
	}
}

func TestWinDesktopListAppsAndIcons(t *testing.T) {
	d := newDesktop()
	apps := listDesktopApps(d)
	t.Logf("listApps() found %d apps", len(apps))
	if len(apps) == 0 {
		t.Fatal("expected at least one Windows app from EnumWindows or App Paths")
	}
	foundIcon := false
	for _, a := range apps {
		if a.ID == "" || a.Name == "" {
			t.Fatalf("invalid app entry: %+v", a)
		}
		if a.Path != "" {
			if b := desktopAppIconPNG(d, a.Path); len(b) > 0 {
				if _, err := png.DecodeConfig(bytes.NewReader(b)); err != nil {
					t.Fatalf("appIconPNG(%s) returned invalid PNG: %v", a.Path, err)
				}
				foundIcon = true
				break
			}
		}
	}
	if !foundIcon {
		t.Log("no PNG app icon extracted from SHGetFileInfoW")
	}
}

func TestWinDesktopMouseWatch(t *testing.T) {
	d := newDesktop()
	if !desktopSupportsMouseWatch(d) {
		t.Fatal("expected supportsMouseWatch() == true on Windows")
	}
	stop, err := d.watchMouse(func(string) {})
	if err != nil {
		t.Fatalf("watchMouse: %v", err)
	}
	time.Sleep(100 * time.Millisecond)
	done := make(chan struct{})
	go func() {
		stop()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("watchMouse stop() hung")
	}
}
