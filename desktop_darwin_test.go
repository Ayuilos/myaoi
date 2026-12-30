//go:build darwin && !ios

package main

import (
	"bytes"
	"context"
	"image/png"
	"strings"
	"testing"
	"time"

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

func TestResolveTouchPanMode(t *testing.T) {
	fakePanelWin := objc.ID(0x12345)
	touchWindowPolicies[fakePanelWin] = touchWindowPolicy{
		classify: func(x, y, dx, dy float64) touchPanMode {
			if y < 48 {
				return touchPanDragWindow
			}
			if x > 500 {
				return touchPanPassthrough
			}
			return touchPanScroll
		},
	}
	defer delete(touchWindowPolicies, fakePanelWin)

	cases := []struct {
		name    string
		win     objc.ID
		level   int64
		isPanel bool
		pt      cgPoint
		tr      cgPoint
		want    touchPanMode
	}{
		{"capture overlay", fakePanelWin, 1000, true, cgPoint{300, 300}, cgPoint{10, 10}, touchPanPassthrough},
		{"dynamic island", fakePanelWin, 26, true, cgPoint{120, 24}, cgPoint{0, 10}, touchPanPassthrough},
		{"registered panel drag header", fakePanelWin, 25, true, cgPoint{200, 24}, cgPoint{0, 15}, touchPanDragWindow},
		{"registered panel scroll body", fakePanelWin, 25, true, cgPoint{200, 180}, cgPoint{0, -20}, touchPanScroll},
		{"registered panel passthrough", fakePanelWin, 25, true, cgPoint{550, 180}, cgPoint{20, 0}, touchPanPassthrough},
		{"unregistered floating HUD panel", 0x99999, 25, true, cgPoint{18, 18}, cgPoint{5, 5}, touchPanPassthrough},
		{"standard settings window scroll", 0x88888, 0, false, cgPoint{200, 14}, cgPoint{0, -15}, touchPanScroll},
	}
	for _, tc := range cases {
		got, _ := resolveTouchPanMode(tc.win, tc.level, tc.isPanel, tc.pt, tc.tr)
		if got != tc.want {
			t.Errorf("%s: resolveTouchPanMode = %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestComputeTouchDragWindowOrigin(t *testing.T) {
	padScreen := touchScreenBounds{
		Frame:   cgRect{Origin: cgPoint{0, 0}, Size: cgSize{1696, 1200}},
		Visible: cgRect{Origin: cgPoint{0, 90}, Size: cgSize{1696, 1080}}, // 30pt menu bar top (1170), 90pt Dock bottom
	}
	secondScreen := touchScreenBounds{
		Frame:   cgRect{Origin: cgPoint{1696, 0}, Size: cgSize{1920, 1080}},
		Visible: cgRect{Origin: cgPoint{1696, 0}, Size: cgSize{1920, 1055}},
	}
	screens := []touchScreenBounds{padScreen, secondScreen}

	// 1. Exact 1:1 finger tracking across multiple frames with zero drift.
	frame := cgRect{Origin: cgPoint{500, 400}, Size: cgSize{680, 200}}
	grabX, grabTop := 100.0, 20.0 // finger grabbed 100pt from left, 20pt below top (locInWin.Y = 180)
	// Finger moves +35 right, -40 down in AppKit screen coords -> locInWin = (135, 140).
	got := computeTouchDragWindowOrigin(frame, cgPoint{135, 140}, grabX, grabTop, screens)
	if got.X != 535 || got.Y != 360 {
		t.Fatalf("1:1 tracking = %+v, want (535, 360)", got)
	}

	// 2. Mid-drag downward panel height expansion (200 -> 340, top stays at 600 -> origin.Y = 260)
	// must keep the top edge glued under the finger with zero vertical jump.
	grownFrame := cgRect{Origin: cgPoint{535, 220}, Size: cgSize{680, 340}} // top is still 560
	// Finger moves 10pt lower in screen coords (from 540 to 530 -> locInWin.Y = 530-220 = 310).
	got = computeTouchDragWindowOrigin(grownFrame, cgPoint{100, 310}, grabX, grabTop, screens)
	if got.X != 535 || got.Y != 210 {
		t.Fatalf("mid-drag height expansion = %+v, want (535, 210) (top=550)", got)
	}

	// 3. Menu-bar ceiling clamp: dragging upward past visible top (1170) clamps top edge at 1170.
	got = computeTouchDragWindowOrigin(frame, cgPoint{100, 820}, grabX, grabTop, screens) // fingerScreen.Y = 1220
	if top := got.Y + frame.Size.Height; top != 1170 {
		t.Fatalf("menu-bar ceiling clamp: top = %v, want 1170 (origin=%+v)", top, got)
	}

	// 4. Dock/bottom floor clamp: dragging downward keeps top 48pt header above Dock (90 + 48 = 138).
	got = computeTouchDragWindowOrigin(frame, cgPoint{100, -350}, grabX, grabTop, screens) // fingerScreen.Y = 50
	if top := got.Y + frame.Size.Height; top != 138 {
		t.Fatalf("bottom/Dock floor clamp: top = %v, want 138 (origin=%+v)", top, got)
	}

	// 5. Horizontal visibility clamp: at least 64pt stays on screen at left and right edges.
	gotLeft := computeTouchDragWindowOrigin(frame, cgPoint{-490, 180}, 650, grabTop, screens) // fingerScreen.X = 10, rawOrigin.X = -640
	if rightEdge := gotLeft.X + frame.Size.Width; rightEdge != 64 {
		t.Fatalf("left edge horizontal clamp: rightEdge = %v, want 64 (origin=%+v)", rightEdge, gotLeft)
	}
	gotRight := computeTouchDragWindowOrigin(frame, cgPoint{1180, 180}, 10, grabTop, screens) // fingerScreen.X = 1680, rawOrigin.X = 1670
	if gotRight.X != 1696-64 {
		t.Fatalf("right edge horizontal clamp: X = %v, want %v", gotRight.X, 1696-64)
	}

	// 6. Seamless multi-monitor crossing onto second screen.
	gotSecond := computeTouchDragWindowOrigin(frame, cgPoint{1500, 180}, grabX, grabTop, screens) // fingerScreen.X = 2000 on secondScreen
	if gotSecond.X != 1900 || gotSecond.Y != 400 {
		t.Fatalf("multi-monitor crossing = %+v, want (1900, 400)", gotSecond)
	}
}

func TestMsgSetPointObjCABI(t *testing.T) {
	if err := loadMac(); err != nil {
		t.Fatalf("loadMac: %v", err)
	}
	if msgSetPoint == nil {
		t.Fatal("msgSetPoint not bound")
	}
	var got objcPoint
	withPool(func() {
		cls := objc.GetClass("MyaoiPointProbe")
		if cls == 0 {
			var err error
			cls, err = objc.RegisterClass(
				"MyaoiPointProbe",
				objc.GetClass("NSObject"),
				nil,
				nil,
				[]objc.MethodDef{
					{Cmd: sel("setFrameOrigin:"), Fn: func(_ objc.ID, _ objc.SEL, pt objcPoint) { got = pt }},
				},
			)
			if err != nil {
				t.Fatalf("RegisterClass MyaoiPointProbe: %v", err)
			}
		}
		probe := objc.ID(cls).Send(sel("alloc")).Send(sel("init"))
		defer probe.Send(sel("release"))
		msgSetPoint(probe, sel("setFrameOrigin:"), cgPoint{X: 312.5, Y: 488.25})
	})
	if got.X != 312.5 || got.Y != 488.25 {
		t.Fatalf("msgSetPoint received (%v, %v), want (312.5, 488.25)", got.X, got.Y)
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
	if msgSetPoint == nil {
		t.Fatal("msgSetPoint not bound")
	}
	if kAXMainWindow == 0 || kAXWindows == 0 {
		t.Fatal("kAXMainWindow/kAXWindows not retained")
	}
	if axSetAttributeValue == nil {
		t.Fatal("axSetAttributeValue not bound")
	}
	if axPerformAction == nil {
		t.Fatal("axPerformAction not bound")
	}
	if axValueCreate == nil {
		t.Fatal("axValueCreate not bound")
	}
	if axTextMarkerRangeCopyStartMarker == nil || axTextMarkerRangeCopyEndMarker == nil || axTextMarkerRangeCreate == nil {
		t.Fatal("AXTextMarkerRange helpers not bound")
	}
	if axTextMarkerGetBytePtr == nil || axTextMarkerGetLength == nil {
		t.Fatal("AXTextMarker byte helpers not bound")
	}
	if kAXNextTextMarkerForTextMarker == 0 || kAXPreviousTextMarkerForTextMarker == 0 {
		t.Fatal("AXNext/PreviousTextMarkerForTextMarker constants not retained")
	}
	if cgEventSourceFlagsState == nil {
		t.Fatal("cgEventSourceFlagsState not bound")
	}
	if cfBooleanGetTypeID == nil || cfBooleanGetValue == nil || cfNumberGetTypeID == nil || cfNumberGetValue == nil {
		t.Fatal("CoreFoundation boolean/number helpers not bound")
	}
	if kAXMenuBar == 0 || kAXEnabled == 0 || kAXPressAction == 0 ||
		kAXMenuItemCmdChar == 0 || kAXMenuItemCmdModifiers == 0 || kAXMenuItemCmdVirtualKey == 0 {
		t.Fatal("AXMenuBar / AXMenuItem constants not retained")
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

func TestAXMenuItemMatchesPlainCmd(t *testing.T) {
	cases := []struct {
		name     string
		cmdChar  string
		mods     int64
		hasMods  bool
		vk       int64
		hasVK    bool
		enabled  bool
		wantChar string
		want     bool
	}{
		{"plain Cmd+C uppercase", "C", 0, true, 0, false, true, "C", true},
		{"plain Cmd+C lowercase", "c", 0, true, 0, false, true, "C", true},
		{"plain Cmd+C zero vk", "C", 0, true, 0, true, true, "C", true},
		{"Shift+Cmd+C rejected", "C", 1, true, 0, false, true, "C", false},
		{"Option+Cmd+C rejected", "C", 2, true, 0, false, true, "C", false},
		{"Ctrl+Cmd+C rejected", "C", 4, true, 0, false, true, "C", false},
		{"NoCommand rejected", "C", 8, true, 0, false, true, "C", false},
		{"missing modifiers rejected", "C", 0, false, 0, false, true, "C", false},
		{"virtual key shortcut rejected", "C", 0, true, 51, true, true, "C", false},
		{"disabled menu item rejected", "C", 0, true, 0, false, false, "C", false},
		{"wrong char rejected", "V", 0, true, 0, false, true, "C", false},
	}
	for _, tc := range cases {
		if got := axMenuItemMatchesPlainCmd(tc.cmdChar, tc.mods, tc.hasMods, tc.vk, tc.hasVK, tc.enabled, tc.wantChar); got != tc.want {
			t.Errorf("%s: got %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestPressCommandKeyLeavesGlobalCommandFlagsClean(t *testing.T) {
	if err := loadMac(); err != nil {
		t.Fatalf("loadMac: %v", err)
	}
	preHID, preComb := macGlobalCommandFlagStates()
	if preHID || preComb {
		t.Skip("physical Command key is currently held")
	}

	// Exercise the exact (macDesktop).press synthesis path without touching any
	// physical keyboard or relying on mygo.App.Run() (using harmless kVK_F20 so
	// running go test never mutates the developer's active window or clipboard).
	d := macDesktop{}
	for _, tc := range []struct {
		name string
		code uint16
	}{
		{"pressCopy-path (kVK_F20 #1)", 90},
		{"pressPaste-path (kVK_F20 #2)", 90},
	} {
		if err := d.press(tc.code); err != nil {
			t.Fatalf("%s: press(%d): %v", tc.name, tc.code, err)
		}
		if hidCmd, combCmd := macGlobalCommandFlagStates(); hidCmd || combCmd {
			t.Fatalf("%s: immediately after press, global Command flag stuck (hid=%v combined=%v)", tc.name, hidCmd, combCmd)
		}
		time.Sleep(200 * time.Millisecond)
		if hidCmd, combCmd := macGlobalCommandFlagStates(); hidCmd || combCmd {
			t.Fatalf("%s: 200ms after press, global Command flag stuck (hid=%v combined=%v)", tc.name, hidCmd, combCmd)
		}
	}
}

func TestComputeSelectionAnchor(t *testing.T) {
	t.Run("multiline forward drag anchors at line-3 endRect without clamp", func(t *testing.T) {
		init := axSelectionSnapshot{
			text:      "First",
			startRect: cgRect{Origin: cgPoint{X: 300, Y: 200}, Size: cgSize{Width: 12, Height: 24}},
			endRect:   cgRect{Origin: cgPoint{X: 340, Y: 200}, Size: cgSize{Width: 12, Height: 24}},
			hasStart:  true,
			hasEnd:    true,
		}
		cur := axSelectionSnapshot{
			text:      "First line wraps across column and ends early",
			startRect: cgRect{Origin: cgPoint{X: 300, Y: 200}, Size: cgSize{Width: 12, Height: 24}},
			endRect:   cgRect{Origin: cgPoint{X: 248, Y: 252}, Size: cgSize{Width: 12, Height: 24}},
			fullRect:  cgRect{Origin: cgPoint{X: 100, Y: 200}, Size: cgSize{Width: 800, Height: 76}},
			hasStart:  true,
			hasEnd:    true,
			hasFull:   true,
		}
		pt, ok := computeSelectionAnchor(cur, &init)
		if !ok {
			t.Fatal("expected valid anchor")
		}
		want := mygo.Point{X: 260, Y: 276}
		if pt != want {
			t.Fatalf("got %+v, want %+v", pt, want)
		}
	})

	t.Run("multiline backward drag anchors above start of line 1", func(t *testing.T) {
		init := axSelectionSnapshot{
			text:      "end",
			startRect: cgRect{Origin: cgPoint{X: 500, Y: 350}, Size: cgSize{Width: 14, Height: 22}},
			endRect:   cgRect{Origin: cgPoint{X: 500, Y: 350}, Size: cgSize{Width: 14, Height: 22}},
			hasStart:  true,
			hasEnd:    true,
		}
		cur := axSelectionSnapshot{
			text:      "dragged backward from end",
			startRect: cgRect{Origin: cgPoint{X: 200, Y: 300}, Size: cgSize{Width: 14, Height: 22}},
			endRect:   cgRect{Origin: cgPoint{X: 500, Y: 350}, Size: cgSize{Width: 14, Height: 22}},
			hasStart:  true,
			hasEnd:    true,
		}
		pt, ok := computeSelectionAnchor(cur, &init)
		if !ok {
			t.Fatal("expected valid anchor")
		}
		want := mygo.Point{X: 200 - triggerSize - 6, Y: 300 - triggerSize - 18}
		if pt != want {
			t.Fatalf("got %+v, want %+v", pt, want)
		}
	})

	t.Run("jumping to new word elsewhere does not trigger backward mode", func(t *testing.T) {
		init := axSelectionSnapshot{
			text:      "old",
			startRect: cgRect{Origin: cgPoint{X: 100, Y: 100}, Size: cgSize{Width: 40, Height: 22}},
			endRect:   cgRect{Origin: cgPoint{X: 100, Y: 100}, Size: cgSize{Width: 40, Height: 22}},
			hasStart:  true,
			hasEnd:    true,
		}
		cur := axSelectionSnapshot{
			text:      "new",
			startRect: cgRect{Origin: cgPoint{X: 300, Y: 600}, Size: cgSize{Width: 40, Height: 22}},
			endRect:   cgRect{Origin: cgPoint{X: 300, Y: 600}, Size: cgSize{Width: 40, Height: 22}},
			hasStart:  true,
			hasEnd:    true,
		}
		pt, ok := computeSelectionAnchor(cur, &init)
		if !ok {
			t.Fatal("expected valid anchor")
		}
		want := mygo.Point{X: 340, Y: 622}
		if pt != want {
			t.Fatalf("got %+v, want %+v", pt, want)
		}
	})

	t.Run("fullRect fallback does not clamp to 240x80", func(t *testing.T) {
		cur := axSelectionSnapshot{
			text:     "wide paragraph",
			fullRect: cgRect{Origin: cgPoint{X: 120, Y: 240}, Size: cgSize{Width: 640, Height: 180}},
			hasFull:  true,
		}
		pt, ok := computeSelectionAnchor(cur, nil)
		if !ok {
			t.Fatal("expected valid anchor")
		}
		want := mygo.Point{X: 760, Y: 420}
		if pt != want {
			t.Fatalf("got %+v, want %+v", pt, want)
		}
	})

	t.Run("backward drag on secondary monitor stays within source window bounds", func(t *testing.T) {
		init := axSelectionSnapshot{
			text:      "end",
			startRect: cgRect{Origin: cgPoint{X: 2200, Y: 120}, Size: cgSize{Width: 14, Height: 22}},
			endRect:   cgRect{Origin: cgPoint{X: 2200, Y: 120}, Size: cgSize{Width: 14, Height: 22}},
			hasStart:  true,
			hasEnd:    true,
		}
		cur := axSelectionSnapshot{
			text:       "near left edge of secondary monitor",
			startRect:  cgRect{Origin: cgPoint{X: 1930, Y: 20}, Size: cgSize{Width: 14, Height: 22}},
			endRect:    cgRect{Origin: cgPoint{X: 2200, Y: 120}, Size: cgSize{Width: 14, Height: 22}},
			windowRect: cgRect{Origin: cgPoint{X: 1920, Y: 0}, Size: cgSize{Width: 1440, Height: 900}},
			hasStart:   true,
			hasEnd:     true,
			hasWindow:  true,
		}
		pt, ok := computeSelectionAnchor(cur, &init)
		if !ok {
			t.Fatal("expected valid anchor")
		}
		if pt.X < 1920 || pt.Y < 0 {
			t.Fatalf("anchor crossed out of secondary display window: %+v", pt)
		}
	})
}

func TestTouchSelectionTrackerLifecycle(t *testing.T) {
	mkSnap := func(text string, sx, sy, ex, ey float64) axSelectionSnapshot {
		return axSelectionSnapshot{
			text:      text,
			startRect: cgRect{Origin: cgPoint{X: sx, Y: sy}, Size: cgSize{Width: 12, Height: 22}},
			endRect:   cgRect{Origin: cgPoint{X: ex, Y: ey}, Size: cgSize{Width: 12, Height: 22}},
			hasStart:  true,
			hasEnd:    true,
		}
	}

	t.Run("mid-drag pause then slow 5s drag hides early icon and re-shows at final endpoint", func(t *testing.T) {
		tr := newTouchSelectionTracker(axSelectionSnapshot{}, axSelectionSnapshot{}, false, false)
		word1 := mkSnap("Word1", 120, 200, 160, 200)

		// Settle on Word1 (3 ticks).
		for i := range 2 {
			if act, _, _ := tr.step(word1, nil, false); act != touchTickNone {
				t.Fatalf("tick %d: got %v, want touchTickNone", i, act)
			}
		}
		act, pt, ok := tr.step(word1, nil, false)
		if act != touchTickShow || !ok || pt != (mygo.Point{X: 172, Y: 222}) {
			t.Fatalf("initial settle: got (%v, %+v, %v), want (Show, {172 222}, true)", act, pt, ok)
		}

		// User resumes dragging for ~5s (45 ticks) across words 2..20.
		sawHide := false
		for i := 2; i <= 46; i++ {
			cur := mkSnap("Word1 ... "+strings.Repeat("x", i), 120, 200, float64(160+i*10), 260)
			a, _, _ := tr.step(cur, nil, false)
			if i == 2 {
				if a != touchTickHide {
					t.Fatalf("resumed drag tick: got %v, want touchTickHide", a)
				}
				sawHide = true
			} else if a != touchTickNone {
				t.Fatalf("active drag tick %d: got %v, want touchTickNone", i, a)
			}
		}
		if !sawHide {
			t.Fatal("expected touchTickHide when drag resumed")
		}

		// User lifts finger at final endpoint (620, 260) and settles for 3 ticks.
		finalSnap := mkSnap("Word1 ... final selection", 120, 200, 620, 260)
		for i := range 2 {
			if a, _, _ := tr.step(finalSnap, nil, false); a != touchTickNone {
				t.Fatalf("final settle tick %d: got %v, want touchTickNone", i, a)
			}
		}
		act, pt, ok = tr.step(finalSnap, nil, false)
		if act != touchTickShow || !ok || pt != (mygo.Point{X: 632, Y: 282}) {
			t.Fatalf("final settle: got (%v, %+v, %v), want (Show, {632 282}, true)", act, pt, ok)
		}
	})

	t.Run("fingerHeld suppresses show until finger lifted", func(t *testing.T) {
		tr := newTouchSelectionTracker(axSelectionSnapshot{}, axSelectionSnapshot{}, false, false)
		sel := mkSnap("Held text", 100, 300, 220, 300)
		for range 10 {
			if act, _, _ := tr.step(sel, nil, true); act != touchTickNone {
				t.Fatalf("expected touchTickNone while fingerHeld, got %v", act)
			}
		}
		for range 2 {
			if act, _, _ := tr.step(sel, nil, false); act != touchTickNone {
				t.Fatalf("expected settle wait after release, got %v", act)
			}
		}
		act, pt, ok := tr.step(sel, nil, false)
		if act != touchTickShow || !ok || pt != (mygo.Point{X: 232, Y: 322}) {
			t.Fatalf("after release: got (%v, %+v, %v), want (Show, {232 322}, true)", act, pt, ok)
		}
	})

	t.Run("same text at different coordinates triggers show", func(t *testing.T) {
		base := mkSnap("Hello", 100, 120, 140, 120)
		tr := newTouchSelectionTracker(base, base, true, false)
		next := mkSnap("Hello", 100, 420, 140, 420)
		var act touchTickAction
		var pt mygo.Point
		var ok bool
		for range 3 {
			act, pt, ok = tr.step(next, nil, false)
		}
		if act != touchTickShow || !ok || pt != (mygo.Point{X: 152, Y: 442}) {
			t.Fatalf("same text at new position: got (%v, %+v, %v), want (Show, {152 442}, true)", act, pt, ok)
		}
	})

	t.Run("dismissed selection clears stale rapid prevBaseline", func(t *testing.T) {
		stale := mkSnap("Hello", 100, 120, 140, 120)
		tr := newTouchSelectionTracker(axSelectionSnapshot{}, stale, true, true)
		var act touchTickAction
		var pt mygo.Point
		var ok bool
		for range 3 {
			act, pt, ok = tr.step(stale, nil, false)
		}
		if act != touchTickShow || !ok || pt != (mygo.Point{X: 152, Y: 142}) {
			t.Fatalf("rapid re-select after clear: got (%v, %+v, %v), want (Show, {152 142}, true)", act, pt, ok)
		}
	})

	t.Run("scrolling an unchanged document range does not re-trigger badge", func(t *testing.T) {
		base := mkSnap("Scrolled selection", 100, 300, 260, 300)
		base.rangeKey = "r:42:18"
		tr := newTouchSelectionTracker(base, base, true, false)

		scrolled := mkSnap("Scrolled selection", 100, 120, 260, 120)
		scrolled.rangeKey = "r:42:18"
		for i := range 6 {
			if act, _, _ := tr.step(scrolled, nil, false); act != touchTickNone {
				t.Fatalf("tick %d: scrolling unchanged rangeKey triggered %v, want touchTickNone", i, act)
			}
		}

		// Selecting the same text at a DIFFERENT document range still triggers.
		other := mkSnap("Scrolled selection", 100, 520, 260, 520)
		other.rangeKey = "r:240:18"
		var act touchTickAction
		var pt mygo.Point
		var ok bool
		for range 3 {
			act, pt, ok = tr.step(other, nil, false)
		}
		if act != touchTickShow || !ok || pt != (mygo.Point{X: 272, Y: 542}) {
			t.Fatalf("different rangeKey same text: got (%v, %+v, %v), want (Show, {272 542}, true)", act, pt, ok)
		}
	})
}

func TestMacVisionDetectBarcodesAndMixedRecognizeRich(t *testing.T) {
	d := macDesktop{}

	// 1. Pure URL QR code decoded by Apple Vision VNDetectBarcodesRequest.
	urlPayload := "https://github.com/ayuilos/myaoi/releases/tag/v0.3.7"
	qrPNG := encodeTestPNG(t, renderTestQRImage(t, urlPayload, 260, false))
	codes, err := d.detectBarcodes(context.Background(), qrPNG)
	if err != nil {
		t.Fatalf("detectBarcodes: %v", err)
	}
	if len(codes) != 1 || codes[0].Payload != urlPayload || codes[0].Host != "github.com" {
		t.Fatalf("macOS Vision detectBarcodes = %+v, want %q", codes, urlPayload)
	}

	// 2. Mixed poster (rendered text + QR code) via single-pass recognizeRich.
	qrBmp, err := ui.DecodeBitmap(qrPNG)
	if err != nil {
		t.Fatal(err)
	}
	tt := ui.NewTester(func() {
		ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(s.Hex("#ffffff")), s.Padding(28), s.Gap(24), s.Align(s.Center)).Children(func() {
			ui.Column().Style(s.Grow(1), s.Gap(10)).Children(func() {
				ui.Text("Tokyo Desktop AI Meetup").Style(s.FontSize(26), s.TextColor(s.Hex("#000000")))
				ui.Text("Native macOS OCR & QR").Style(s.FontSize(22), s.TextColor(s.Hex("#000000")))
			})
			ui.Image(qrBmp).Style(s.Width(200), s.Height(200), s.NoShrink(true))
		})
	}, 720, 280)
	defer tt.Close()
	mixedPNG := encodeTestPNG(t, tt.Image())

	text, richCodes, err := d.recognizeRich(context.Background(), mixedPNG)
	if err != nil {
		t.Fatalf("recognizeRich: %v", err)
	}
	if !strings.Contains(text, "Tokyo Desktop") || !strings.Contains(text, "Native macOS OCR") {
		t.Fatalf("expected body text from mixed poster, got %q", text)
	}
	if len(richCodes) != 1 || richCodes[0].Payload != urlPayload {
		t.Fatalf("expected QR code from mixed poster, got %+v", richCodes)
	}
}
