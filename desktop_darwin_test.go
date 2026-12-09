//go:build darwin && !ios

package main

import (
	"bytes"
	"context"
	"image/png"
	"strings"
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Vision reads text MyGo draws.
func TestRecognizeText(t *testing.T) {
	tt := ui.NewTester(func() {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(s.Hex("#ffffff")), s.Padding(24), s.Gap(12)).Children(func() {
			ui.Text("Local-first tools keep you fast").Style(s.FontSize(28), s.TextColor(s.Hex("#000000")))
			ui.Text("本地优先的工具").Style(s.FontSize(28), s.TextColor(s.Hex("#000000")))
		})
	}, 600, 160)
	var buf bytes.Buffer
	if err := png.Encode(&buf, tt.Image()); err != nil {
		t.Fatal(err)
	}
	text, err := newDesktop().recognizeText(context.Background(), buf.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(text, "Local-first tools") || !strings.Contains(text, "本地优先") {
		t.Errorf("recognized %q", text)
	}
}

// Vision OCR preserves paragraph breaks (\n\n) between visually separated paragraphs.
func TestRecognizeTextPreservesParagraphBreaks(t *testing.T) {
	tt := ui.NewTester(func() {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(s.Hex("#ffffff")), s.Padding(28), s.Gap(36)).Children(func() {
			ui.Column().Style(s.Gap(6)).Children(func() {
				ui.Text("First paragraph explains the local-first design").Style(s.FontSize(22), s.TextColor(s.Hex("#000000")))
				ui.Text("and continues smoothly onto a second line.").Style(s.FontSize(22), s.TextColor(s.Hex("#000000")))
			})
			ui.Column().Style(s.Gap(6)).Children(func() {
				ui.Text("Second paragraph starts after a clear gap").Style(s.FontSize(22), s.TextColor(s.Hex("#000000")))
				ui.Text("so paragraph breaks stay readable.").Style(s.FontSize(22), s.TextColor(s.Hex("#000000")))
			})
		})
	}, 720, 320)
	var buf bytes.Buffer
	if err := png.Encode(&buf, tt.Image()); err != nil {
		t.Fatal(err)
	}
	text, err := newDesktop().recognizeText(context.Background(), buf.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(text, "First paragraph") || !strings.Contains(text, "Second paragraph") {
		t.Fatalf("missing paragraphs in OCR output: %q", text)
	}
	if !strings.Contains(text, "\n\n") {
		t.Fatalf("expected paragraph break (\\n\\n) in OCR output, got: %q", text)
	}
}

func TestFrontmostApp(t *testing.T) {
	if a := newDesktop().frontmostApp(); a.ID == "" && a.Name == "" {
		t.Error("no frontmost app")
	}
}

func TestMacDesktopListAppsAndIcon(t *testing.T) {
	d := newDesktop()
	apps := listDesktopApps(d)
	if len(apps) == 0 {
		t.Fatal("listDesktopApps returned no apps on macOS")
	}
	termPath := "/System/Applications/Utilities/Terminal.app"
	info, ok := inspectDesktopApp(d, termPath)
	if !ok || info.ID != "com.apple.Terminal" || info.Name == "" {
		t.Fatalf("inspectDesktopApp(Terminal) = (%+v, %v), want com.apple.Terminal", info, ok)
	}
	iconBytes := desktopAppIconPNG(d, termPath)
	if len(iconBytes) == 0 {
		t.Fatal("desktopAppIconPNG(Terminal) returned empty bytes")
	}
	img, err := png.Decode(bytes.NewReader(iconBytes))
	if err != nil {
		t.Fatalf("png.Decode(Terminal icon): %v", err)
	}
	if img.Bounds().Dx() < 16 || img.Bounds().Dy() < 16 {
		t.Fatalf("unexpected Terminal icon size: %v", img.Bounds())
	}
}
