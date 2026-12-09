package main

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/egoist/mygo/transfer"
)

func TestCopySelectionRestoresClipboard(t *testing.T) {
	clip := &fakeClipboard{text: "mine"}
	d := &fakeDesktop{clip: clip, copied: "selected"}
	got, err := copySelection(context.Background(), d, clip)
	if err != nil || got != "selected" || clip.ReadText() != "mine" {
		t.Errorf("got %q, %v, clipboard %q", got, err, clip.ReadText())
	}
	// Nothing copied: "" once it has waited, the clipboard kept.
	d.copied = ""
	if got, _ := copySelection(context.Background(), d, clip); got != "" || clip.ReadText() != "mine" {
		t.Errorf("got %q, clipboard %q", got, clip.ReadText())
	}
}

func TestReadSelectionPrefersSystem(t *testing.T) {
	clip := &fakeClipboard{}
	d := &fakeDesktop{clip: clip, selection: "from AX", copied: "from copy"}
	if got := readSelection(context.Background(), d, clip, true); got != "from AX" || len(d.presses) != 0 {
		t.Errorf("got %q, presses %q", got, d.presses)
	}
}

func TestPasteTextRestoresClipboard(t *testing.T) {
	clip := &fakeClipboard{text: "mine"}
	d := &fakeDesktop{clip: clip}
	if err := pasteText(d, clip, "result"); err != nil {
		t.Fatal(err)
	}
	if len(d.pasted) != 1 || d.pasted[0] != "result" || clip.ReadText() != "mine" {
		t.Errorf("pasted %q, clipboard %q", d.pasted, clip.ReadText())
	}
}

func TestOwnApp(t *testing.T) {
	if !ownApp(appInfo{ID: "me.ayuilos.myaoi.dev"}) || !ownApp(appInfo{Name: "Myaoi"}) || ownApp(appInfo{ID: "com.apple.Safari"}) {
		t.Error("ownApp")
	}
}

func TestCopySelectionWhenClipboardReadFails(t *testing.T) {
	// Unreadable non-text clipboard (e.g. concealed item or promise): copy still works,
	// and when nothing is selected the unreadable clipboard is left untouched (0 writes).
	clip := &fakeClipboard{readErr: transfer.ErrFormat, readTextErr: transfer.ErrFormat}
	d := &fakeDesktop{clip: clip, copied: "selected"}
	got, err := copySelection(context.Background(), d, clip)
	if err != nil || got != "selected" {
		t.Fatalf("got %q, err %v; want %q", got, err, "selected")
	}

	clipEmpty := &fakeClipboard{readErr: transfer.ErrFormat, readTextErr: transfer.ErrFormat}
	dEmpty := &fakeDesktop{clip: clipEmpty, copied: ""}
	if got, err := copySelection(context.Background(), dEmpty, clipEmpty); err != nil || got != "" {
		t.Fatalf("empty selection got %q, err %v", got, err)
	}
	if clipEmpty.writes != 0 {
		t.Errorf("expected 0 clipboard writes for unreadable clipboard with no selection, got %d", clipEmpty.writes)
	}

	// Full Read fails (e.g. >64 MiB item) while text fallback succeeds: selection copied and text restored.
	clipText := &fakeClipboard{text: "kept", readErr: errors.New("clipboard representation exceeds 64 MiB")}
	dText := &fakeDesktop{clip: clipText, copied: "selected"}
	got, err = copySelection(context.Background(), dText, clipText)
	if err != nil || got != "selected" || clipText.ReadText() != "kept" {
		t.Errorf("text fallback got %q, err %v, clipboard %q", got, err, clipText.ReadText())
	}
}

func TestPasteTextWhenClipboardReadFails(t *testing.T) {
	clip := &fakeClipboard{readErr: transfer.ErrFormat, readTextErr: transfer.ErrFormat}
	d := &fakeDesktop{clip: clip}
	if err := pasteText(d, clip, "result"); err != nil {
		t.Fatal(err)
	}
	if len(d.pasted) != 1 || d.pasted[0] != "result" {
		t.Errorf("pasted %q", d.pasted)
	}
}

func TestReadSelectionSkipsCopyWhenAXConfirmedEmpty(t *testing.T) {
	clip := &fakeClipboard{text: "mine"}
	d := &fakeDesktop{clip: clip, axEmpty: true, copied: "should not copy"}
	start := time.Now()
	got := readSelection(context.Background(), d, clip, true)
	elapsed := time.Since(start)
	if got != "" || len(d.presses) != 0 || clip.writes != 0 {
		t.Fatalf("got %q, presses %v, writes %d", got, d.presses, clip.writes)
	}
	if elapsed > 100*time.Millisecond {
		t.Errorf("confirmed-empty AX took %v, want fast return", elapsed)
	}
}

func TestCopySelectionZeroWritesWhenUnchanged(t *testing.T) {
	clip := &fakeClipboard{text: "mine"}
	d := &fakeDesktop{clip: clip, copied: ""}
	start := time.Now()
	got, err := copySelection(context.Background(), d, clip)
	elapsed := time.Since(start)
	if err != nil || got != "" || clip.ReadText() != "mine" || clip.writes != 0 {
		t.Fatalf("got %q, err %v, clipboard %q, writes %d", got, err, clip.ReadText(), clip.writes)
	}
	if elapsed > 650*time.Millisecond {
		t.Errorf("unchanged copySelection took %v, want < 650ms", elapsed)
	}
}

func TestCopySelectionDetectsIdenticalText(t *testing.T) {
	clip := &fakeClipboard{text: "mine"}
	d := &fakeDesktop{clip: clip, copied: "mine"}
	got, err := copySelection(context.Background(), d, clip)
	if err != nil || got != "mine" || clip.ReadText() != "mine" {
		t.Fatalf("got %q, err %v, clipboard %q", got, err, clip.ReadText())
	}
}

func TestNormalizeLineBreaks(t *testing.T) {
	in := "p1\r\np2\rp3\u2028p4\u2029p5"
	want := "p1\np2\np3\np4\np5"
	if got := normalizeLineBreaks(in); got != want {
		t.Fatalf("normalizeLineBreaks(%q) = %q, want %q", in, got, want)
	}
}

func TestReadSelectionUpgradesRichAXViaClipboard(t *testing.T) {
	clip := &fakeClipboard{text: "mine"}
	d := &fakeDesktop{
		clip:            clip,
		selection:       "Para1Para2",
		preferClipboard: true,
		copied:          "Para1\r\n\r\nPara2",
	}
	got := readSelection(context.Background(), d, clip, true)
	if got != "Para1\n\nPara2" {
		t.Fatalf("got %q, want %q", got, "Para1\n\nPara2")
	}
	if clip.ReadText() != "mine" {
		t.Fatalf("clipboard not restored: %q", clip.ReadText())
	}
	if len(d.presses) != 1 || d.presses[0] != "copy" {
		t.Fatalf("presses = %v, want [copy]", d.presses)
	}
}

func TestReadSelectionRichAXFallbackWhenCopyEmptyOrDisabled(t *testing.T) {
	// Clipboard copy returns empty (e.g. copy blocked by page): falls back to normalized AX text.
	clip := &fakeClipboard{text: "mine"}
	d := &fakeDesktop{
		clip:            clip,
		selection:       "Line1\rLine2",
		preferClipboard: true,
		copied:          "",
	}
	if got := readSelection(context.Background(), d, clip, true); got != "Line1\nLine2" {
		t.Fatalf("fallback on empty copy = %q, want %q", got, "Line1\nLine2")
	}

	// ClipboardFallback disabled: skips Cmd+C and returns normalized AX text.
	d2 := &fakeDesktop{
		clip:            clip,
		selection:       "Line1\u2028Line2",
		preferClipboard: true,
		copied:          "Line1\n\nLine2",
	}
	if got := readSelection(context.Background(), d2, clip, false); got != "Line1\nLine2" || len(d2.presses) != 0 {
		t.Fatalf("useClipboard=false got %q, presses %v", got, d2.presses)
	}
}

func TestReadSelectionRichAXConfirmedEmptySkipsCopy(t *testing.T) {
	clip := &fakeClipboard{text: "mine"}
	d := &fakeDesktop{
		clip:            clip,
		axEmpty:         true,
		preferClipboard: true,
		copied:          "should not copy",
	}
	start := time.Now()
	got := readSelection(context.Background(), d, clip, true)
	elapsed := time.Since(start)
	if got != "" || len(d.presses) != 0 || clip.writes != 0 {
		t.Fatalf("got %q, presses %v, writes %d", got, d.presses, clip.writes)
	}
	if elapsed > 100*time.Millisecond {
		t.Errorf("confirmed-empty rich AX took %v, want fast return", elapsed)
	}
}
