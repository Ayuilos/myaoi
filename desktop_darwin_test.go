//go:build darwin && !ios

package main

import (
	"bytes"
	"context"
	"image/png"
	"strings"
	"testing"

	"github.com/ebitengine/purego/objc"
	"github.com/egoist/mygo"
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

func TestTouchScrollEventProxy(t *testing.T) {
	if err := loadMac(); err != nil {
		t.Fatalf("loadMac: %v", err)
	}
	registerTouchScrollEventClass()
	if touchScrollEventObj == 0 {
		t.Fatal("touchScrollEventObj not initialized")
	}
	curTouchScroll = touchScrollEventData{
		locInWin:      objcPoint{X: 140, Y: 260},
		dx:            -12.5,
		dy:            34.25,
		phase:         4,
		momentumPhase: 0,
		timestamp:     123.5,
	}
	withPool(func() {
		loc := msgPoint(touchScrollEventObj, sel("locationInWindow"))
		if loc.X != 140 || loc.Y != 260 {
			t.Errorf("locationInWindow = (%v, %v), want (140, 260)", loc.X, loc.Y)
		}
		if dx := objc.Send[float64](touchScrollEventObj, sel("scrollingDeltaX")); dx != -12.5 {
			t.Errorf("scrollingDeltaX = %v, want -12.5", dx)
		}
		if dy := objc.Send[float64](touchScrollEventObj, sel("scrollingDeltaY")); dy != 34.25 {
			t.Errorf("scrollingDeltaY = %v, want 34.25", dy)
		}
		if !objc.Send[bool](touchScrollEventObj, sel("hasPreciseScrollingDeltas")) {
			t.Error("hasPreciseScrollingDeltas = false, want true")
		}
		if phase := objc.Send[int](touchScrollEventObj, sel("phase")); phase != 4 {
			t.Errorf("phase = %d, want 4", phase)
		}
		if mPhase := objc.Send[int](touchScrollEventObj, sel("momentumPhase")); mPhase != 0 {
			t.Errorf("momentumPhase = %d, want 0", mPhase)
		}
	})
}

func TestShouldPassthroughTouchPan(t *testing.T) {
	cases := []struct {
		name    string
		level   int64
		isPanel bool
		pt      cgPoint
		want    bool
	}{
		{"capture overlay", 1000, true, cgPoint{300, 300}, true},
		{"dynamic island", 26, true, cgPoint{120, 24}, true},
		{"panel brand drag handle", 25, true, cgPoint{20, 24}, true},
		{"panel top edge drag", 25, true, cgPoint{200, 6}, true},
		{"panel slot strip scroll", 25, true, cgPoint{100, 24}, false},
		{"panel body scroll", 25, true, cgPoint{100, 120}, false},
		{"settings titlebar drag", 0, false, cgPoint{200, 14}, true},
		{"settings body scroll", 0, false, cgPoint{200, 120}, false},
	}
	for _, tc := range cases {
		if got := shouldPassthroughTouchPan(tc.level, tc.isPanel, tc.pt); got != tc.want {
			t.Errorf("%s: shouldPassthroughTouchPan(%d, %v, %+v) = %v, want %v", tc.name, tc.level, tc.isPanel, tc.pt, got, tc.want)
		}
	}
}

func TestMacManualAccessibilityBindings(t *testing.T) {
	if err := loadMac(); err != nil {
		t.Fatalf("loadMac: %v", err)
	}
	if axCreateApplication == nil {
		t.Fatal("axCreateApplication not bound")
	}
	if axGetPid == nil {
		t.Fatal("axGetPid not bound")
	}
	if pthreadMainNP == nil {
		t.Fatal("pthreadMainNP not bound")
	}
	if kAXMainWindow == 0 || kAXWindows == 0 {
		t.Fatal("kAXMainWindow/kAXWindows not retained")
	}
	if axSetAttributeValue == nil {
		t.Fatal("axSetAttributeValue not bound")
	}
	if cfBooleanTrue == 0 {
		t.Fatal("cfBooleanTrue not loaded")
	}
	if cfRetain == nil || cfEqual == nil || cfArrayGetTypeID == nil || cfArrayGetCount == nil || cfArrayGetValueAtIndex == nil {
		t.Fatal("CoreFoundation array/retain helpers not bound")
	}
	app, pid := (macDesktop{}).frontmostAppWithPID()
	if (app.ID == "" && app.Name == "") || pid <= 0 {
		t.Fatalf("frontmostAppWithPID() = (%+v, %d), want valid app and pid", app, pid)
	}
}

func TestIslandEventShapePath(t *testing.T) {
	if err := loadMac(); err != nil {
		t.Fatalf("loadMac: %v", err)
	}
	if objectGetClass == nil || objectSetClass == nil {
		t.Fatal("object_getClass/object_setClass not bound")
	}
	if cgPathCreateMutable == nil || cgPathMoveToPoint == nil || cgPathAddLineToPoint == nil || cgPathCloseSubpath == nil || cgPathIsEmpty == nil {
		t.Fatal("CoreGraphics CGPath helpers not bound")
	}

	empty := buildIslandCGPath(182, nil)
	if empty == 0 {
		t.Fatal("buildIslandCGPath(nil) returned 0")
	}
	if !cgPathIsEmpty(empty) {
		t.Error("buildIslandCGPath(nil) should be empty")
	}
	cfRelease(empty)

	pill := []mygo.Rectangle{{X: 112, Y: 10, Width: 224, Height: 36}}
	nonEmpty := buildIslandCGPath(182, pill)
	if nonEmpty == 0 {
		t.Fatal("buildIslandCGPath(pill) returned 0")
	}
	if cgPathIsEmpty(nonEmpty) {
		t.Error("buildIslandCGPath(pill) should not be empty")
	}
	cfRelease(nonEmpty)

	withPool(func() {
		if !objc.Send[bool](class("NSPanel"), sel("instancesRespondToSelector:"), sel("_createEventShapePath")) {
			t.Fatal("NSPanel does not respond to _createEventShapePath")
		}
		if !objc.Send[bool](class("NSPanel"), sel("instancesRespondToSelector:"), sel("_createTouchEventShapePath")) {
			t.Fatal("NSPanel does not respond to _createTouchEventShapePath")
		}
		fakeCls := objc.GetClass("MyaoiTestShapedPanel")
		if fakeCls == 0 {
			var err error
			fakeCls, err = objc.RegisterClass(
				"MyaoiTestShapedPanel",
				objc.GetClass("NSObject"),
				nil,
				nil,
				[]objc.MethodDef{
					{Cmd: sel("_createEventShapePath"), Fn: func(_ objc.ID, _ objc.SEL) uintptr { return 0 }},
				},
			)
			if err != nil {
				t.Fatalf("RegisterClass(MyaoiTestShapedPanel): %v", err)
			}
		}
		fakeWin := objc.ID(fakeCls).Send(sel("alloc")).Send(sel("init"))
		if fakeWin == 0 {
			t.Fatal("failed to allocate MyaoiTestShapedPanel")
		}
		defer func() {
			islandShapeMu.Lock()
			delete(islandEventShapes, fakeWin)
			islandShapeMu.Unlock()
			fakeWin.Send(sel("release"))
		}()
		if !ensureIslandShapedPanel(fakeWin) {
			t.Fatal("ensureIslandShapedPanel returned false")
		}
		islandShapeMu.Lock()
		islandEventShapes[fakeWin] = islandShapeEntry{rects: pill, winH: 182}
		islandShapeMu.Unlock()

		for _, name := range []string{"_createEventShapePath", "_createTouchEventShapePath"} {
			p := uintptr(fakeWin.Send(sel(name)))
			if p == 0 {
				t.Fatalf("%s returned 0 with active pill rect", name)
			}
			if cgPathIsEmpty(p) {
				t.Errorf("%s returned empty CGPath for active pill rect", name)
			}
			cfRelease(p)
		}

		islandShapeMu.Lock()
		delete(islandEventShapes, fakeWin)
		islandShapeMu.Unlock()
		if p := uintptr(fakeWin.Send(sel("_createEventShapePath"))); p != 0 {
			cfRelease(p)
			t.Errorf("_createEventShapePath returned %#x after clearing shape, want 0", p)
		}
	})
}
