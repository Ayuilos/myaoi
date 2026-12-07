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

func TestFrontmostApp(t *testing.T) {
	if a := newDesktop().frontmostApp(); a.ID == "" && a.Name == "" {
		t.Error("no frontmost app")
	}
}
