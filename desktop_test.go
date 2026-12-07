package main

import (
	"context"
	"testing"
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
