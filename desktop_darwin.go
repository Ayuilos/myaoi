//go:build darwin && !ios

package main

import (
	"context"
	"errors"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"

	"github.com/egoist/mygo"
)

const (
	applicationServicesPath = "/System/Library/Frameworks/ApplicationServices.framework/ApplicationServices"
	coreFoundationPath      = "/System/Library/Frameworks/CoreFoundation.framework/CoreFoundation"
	coreGraphicsPath        = "/System/Library/Frameworks/CoreGraphics.framework/CoreGraphics"
	appKitPath              = "/System/Library/Frameworks/AppKit.framework/AppKit"
	visionPath              = "/System/Library/Frameworks/Vision.framework/Vision"
	libObjCPath             = "/usr/lib/libobjc.A.dylib"
)

type cgPoint struct{ X, Y float64 }
type cgSize struct{ Width, Height float64 }
type cgRect struct {
	Origin cgPoint
	Size   cgSize
}
type nsEdgeInsets struct {
	Top, Left, Bottom, Right float64
}

var (
	macOnce sync.Once
	macErr  error

	axCreateSystemWide    func() uintptr
	axCopyAttributeValue  func(element, attribute uintptr, value *uintptr) int32
	axSetMessagingTimeout func(element uintptr, seconds float32) int32
	axIsProcessTrusted    func() bool
	cfRelease             func(uintptr)
	cfGetTypeID           func(uintptr) uint
	cfStringGetTypeID     func() uint
	axUIElementGetTypeID  func() uint
	cgEventSourceCreate   func(state int32) uintptr
	cgEventCreateKeyboard func(source uintptr, key uint16, down bool) uintptr
	cgEventSetFlags              func(event uintptr, flags uint64)
	cgEventPost                  func(tap uint32, event uintptr)
	cgPreflightScreenCapture     func() bool
	cgWindowListCopyWindowInfo   func(option uint32, relativeTo uint32) uintptr
	cgRectMakeWithDict           func(dict uintptr, rect *cgRect) bool
	msgRect                      func(obj objc.ID, sel objc.SEL) cgRect
	msgEdgeInsets                func(obj objc.ID, sel objc.SEL) nsEdgeInsets
	poolPush, poolPop            uintptr
	visionLoaded          bool
	kAXFocusedUIElement   uintptr
	kAXSelectedText       uintptr
	kAXRole               uintptr
	kAXDOMClassList       uintptr
	kCGWindowOwnerPID     uintptr
	kCGWindowOwnerName    uintptr
	kCGWindowLayer        uintptr
	kCGWindowAlpha        uintptr
	kCGWindowBounds       uintptr
)

func loadMac() error {
	macOnce.Do(func() {
		libs := map[string]uintptr{}
		for _, path := range []string{applicationServicesPath, coreFoundationPath, coreGraphicsPath, appKitPath, libObjCPath} {
			h, err := purego.Dlopen(path, purego.RTLD_LAZY|purego.RTLD_GLOBAL)
			if err != nil {
				macErr = err
				return
			}
			libs[path] = h
		}
		for _, f := range []struct {
			fn        any
			lib, name string
		}{
			{&axCreateSystemWide, applicationServicesPath, "AXUIElementCreateSystemWide"},
			{&axCopyAttributeValue, applicationServicesPath, "AXUIElementCopyAttributeValue"},
			{&axSetMessagingTimeout, applicationServicesPath, "AXUIElementSetMessagingTimeout"},
			{&axIsProcessTrusted, applicationServicesPath, "AXIsProcessTrusted"},
			{&axUIElementGetTypeID, applicationServicesPath, "AXUIElementGetTypeID"},
			{&cfRelease, coreFoundationPath, "CFRelease"},
			{&cfGetTypeID, coreFoundationPath, "CFGetTypeID"},
			{&cfStringGetTypeID, coreFoundationPath, "CFStringGetTypeID"},
			{&cgEventSourceCreate, coreGraphicsPath, "CGEventSourceCreate"},
			{&cgEventCreateKeyboard, coreGraphicsPath, "CGEventCreateKeyboardEvent"},
			{&cgEventSetFlags, coreGraphicsPath, "CGEventSetFlags"},
			{&cgEventPost, coreGraphicsPath, "CGEventPost"},
		} {
			p, err := purego.Dlsym(libs[f.lib], f.name)
			if err != nil {
				macErr = fmt.Errorf("missing %s: %w", f.name, errors.ErrUnsupported)
				return
			}
			purego.RegisterFunc(f.fn, p)
		}
		if p, err := purego.Dlsym(libs[coreGraphicsPath], "CGPreflightScreenCaptureAccess"); err == nil {
			purego.RegisterFunc(&cgPreflightScreenCapture, p)
		}
		if p, err := purego.Dlsym(libs[coreGraphicsPath], "CGWindowListCopyWindowInfo"); err == nil {
			purego.RegisterFunc(&cgWindowListCopyWindowInfo, p)
		}
		if p, err := purego.Dlsym(libs[coreGraphicsPath], "CGRectMakeWithDictionaryRepresentation"); err == nil {
			purego.RegisterFunc(&cgRectMakeWithDict, p)
		}
		poolPush, _ = purego.Dlsym(libs[libObjCPath], "objc_autoreleasePoolPush")
		poolPop, _ = purego.Dlsym(libs[libObjCPath], "objc_autoreleasePoolPop")
		msgSendName := "objc_msgSend"
		if runtime.GOARCH == "amd64" {
			msgSendName = "objc_msgSend_stret"
		}
		if p, err := purego.Dlsym(libs[libObjCPath], msgSendName); err == nil {
			purego.RegisterFunc(&msgRect, p)
			purego.RegisterFunc(&msgEdgeInsets, p)
		}
		withPool(func() {
			// Retained for the life of the app.
			kAXFocusedUIElement = uintptr(nsString("AXFocusedUIElement").Send(sel("retain")))
			kAXSelectedText = uintptr(nsString("AXSelectedText").Send(sel("retain")))
			kAXRole = uintptr(nsString("AXRole").Send(sel("retain")))
			kAXDOMClassList = uintptr(nsString("AXDOMClassList").Send(sel("retain")))
			kCGWindowOwnerPID = uintptr(nsString("kCGWindowOwnerPID").Send(sel("retain")))
			kCGWindowOwnerName = uintptr(nsString("kCGWindowOwnerName").Send(sel("retain")))
			kCGWindowLayer = uintptr(nsString("kCGWindowLayer").Send(sel("retain")))
			kCGWindowAlpha = uintptr(nsString("kCGWindowAlpha").Send(sel("retain")))
			kCGWindowBounds = uintptr(nsString("kCGWindowBounds").Send(sel("retain")))
		})
		if _, err := purego.Dlopen(visionPath, purego.RTLD_LAZY|purego.RTLD_GLOBAL); err == nil {
			visionLoaded = true
		}
	})
	return macErr
}

func sel(name string) objc.SEL { return objc.RegisterName(name) }

func class(name string) objc.ID { return objc.ID(objc.GetClass(name)) }

func withPool(fn func()) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	p, _, _ := purego.SyscallN(poolPush)
	defer purego.SyscallN(poolPop, p)
	fn()
}

func cstr(s string) *byte {
	b := append([]byte(s), 0)
	return &b[0]
}

func nsString(s string) objc.ID {
	return class("NSString").Send(sel("stringWithUTF8String:"), cstr(s))
}

func goString(s objc.ID) string {
	if s == 0 {
		return ""
	}
	p := objc.Send[unsafe.Pointer](s, sel("UTF8String"))
	if p == nil {
		return ""
	}
	n := 0
	for *(*byte)(unsafe.Add(p, n)) != 0 {
		n++
	}
	return string(unsafe.Slice((*byte)(p), n))
}

type macDesktop struct{}

func newDesktop() desktop { return macDesktop{} }

func (macDesktop) warmUp() { _ = loadMac() }

func (macDesktop) clipboardChangeCount() (int64, bool) {
	if loadMac() != nil {
		return 0, false
	}
	var count int64
	var ok bool
	withPool(func() {
		pb := class("NSPasteboard").Send(sel("generalPasteboard"))
		if pb != 0 {
			count = objc.Send[int64](pb, sel("changeCount"))
			ok = true
		}
	})
	return count, ok
}

func (macDesktop) trusted() bool            { return loadMac() == nil && axIsProcessTrusted() }
func (macDesktop) supportsMouseWatch() bool { return true }
func (macDesktop) supportsSystemOCR() bool  { return true }

func axStringAttr(elem, attr uintptr) string {
	var val uintptr
	if axCopyAttributeValue(elem, attr, &val) != 0 || val == 0 {
		return ""
	}
	defer cfRelease(val)
	if cfGetTypeID(val) != cfStringGetTypeID() {
		return ""
	}
	var s string
	withPool(func() { s = goString(objc.ID(val)) })
	return s
}

func axHasAttr(elem, attr uintptr) bool {
	var val uintptr
	if axCopyAttributeValue(elem, attr, &val) != 0 || val == 0 {
		return false
	}
	cfRelease(val)
	return true
}

func axShouldPreferClipboard(focused uintptr, role string) bool {
	switch role {
	case "AXTextField", "AXComboBox", "AXSearchField":
		// Single-line native input controls: AXSelectedText is exact.
		return false
	case "AXTextArea":
		// Native NSTextView preserves newlines faithfully; web/Electron DOM
		// textareas (contenteditable, Monaco, ProseMirror, etc.) expose
		// AXDOMClassList and often flatten paragraph breaks.
		return axHasAttr(focused, kAXDOMClassList)
	default:
		// AXWebArea, AXGroup, AXStaticText, AXScrollArea, AXHeading, PDF views,
		// etc.: AXSelectedText frequently drops paragraph breaks across DOM or
		// layout nodes, whereas Cmd+C preserves them cleanly.
		return true
	}
}

func (d macDesktop) selectedTextDetail() (text string, preferClipboard bool, err error) {
	if err := loadMac(); err != nil {
		return "", false, err
	}
	if !axIsProcessTrusted() {
		return "", false, errSelectionUnavailable
	}
	system := axCreateSystemWide()
	defer cfRelease(system)
	// An app that hangs does not hang the shortcut.
	axSetMessagingTimeout(system, 0.25)
	var focused uintptr
	if axCopyAttributeValue(system, kAXFocusedUIElement, &focused) != 0 || focused == 0 {
		return "", false, errSelectionUnavailable
	}
	defer cfRelease(focused)
	if cfGetTypeID(focused) != axUIElementGetTypeID() {
		return "", false, errSelectionUnavailable
	}
	axSetMessagingTimeout(focused, 0.25)
	var value uintptr
	if axCopyAttributeValue(focused, kAXSelectedText, &value) != 0 || value == 0 {
		return "", false, errSelectionUnavailable
	}
	defer cfRelease(value)
	if cfGetTypeID(value) != cfStringGetTypeID() {
		return "", false, errSelectionUnavailable
	}
	withPool(func() { text = normalizeLineBreaks(goString(objc.ID(value))) })
	if strings.TrimSpace(text) == "" {
		return "", false, nil
	}
	role := axStringAttr(focused, kAXRole)
	return text, axShouldPreferClipboard(focused, role), nil
}

func (d macDesktop) selectedText() (text string, err error) {
	text, _, err = d.selectedTextDetail()
	return text, err
}

func (macDesktop) press(code uint16) error {
	if err := loadMac(); err != nil {
		return err
	}
	const privateState, hidEventTap, maskCommand = -1, 0, 1 << 20
	src := cgEventSourceCreate(privateState)
	if src != 0 {
		defer cfRelease(src)
	}
	for _, down := range []bool{true, false} {
		ev := cgEventCreateKeyboard(src, code, down)
		if ev == 0 {
			return errors.New("CGEventCreateKeyboardEvent failed")
		}
		// Only Command: the user may still hold the Option of the
		// shortcut that asked for the press.
		cgEventSetFlags(ev, maskCommand)
		cgEventPost(hidEventTap, ev)
		cfRelease(ev)
		if down {
			time.Sleep(4 * time.Millisecond)
		}
	}
	return nil
}

func (d macDesktop) pressCopy() error  { return d.press(8) }
func (d macDesktop) pressPaste() error { return d.press(9) }

func (macDesktop) frontmostApp() (a appInfo) {
	if loadMac() != nil {
		return a
	}
	withPool(func() {
		app := class("NSWorkspace").Send(sel("sharedWorkspace")).Send(sel("frontmostApplication"))
		if app != 0 {
			a = appInfo{ID: goString(app.Send(sel("bundleIdentifier"))), Name: goString(app.Send(sel("localizedName")))}
		}
	})
	return a
}

func (macDesktop) captureRegion(ctx context.Context) ([]byte, error) {
	dir, err := os.MkdirTemp("", "myaoi-capture")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	path := filepath.Join(dir, "capture.png")
	// -i lets the user drag an area (Space for a window, Esc to cancel),
	// -x keeps quiet, -o leaves out the shadow of a window.
	if err := exec.CommandContext(ctx, "/usr/sbin/screencapture", "-i", "-x", "-o", "-t", "png", path).Run(); err != nil {
		if ctx.Err() != nil {
			return nil, errCaptureCanceled
		}
		return nil, err
	}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, errCaptureCanceled
	}
	return data, err
}

func (macDesktop) hasScreenCaptureAccess() bool {
	if loadMac() != nil || cgPreflightScreenCapture == nil {
		return true
	}
	return cgPreflightScreenCapture()
}

// displayTopSafeInset returns the top safe-area inset (e.g. MacBook Pro camera
// notch height) in logical points for the macOS display matching displayID.
// Must be called on the main thread when displayID != 0.
func displayTopSafeInset(displayID int64) int {
	if displayID == 0 || loadMac() != nil || msgEdgeInsets == nil {
		return 0
	}
	var inset int
	withPool(func() {
		screens := class("NSScreen").Send(sel("screens"))
		if screens == 0 {
			return
		}
		n := objc.Send[uint](screens, sel("count"))
		key := nsString("NSScreenNumber")
		safeSel := sel("safeAreaInsets")
		for i := range n {
			scr := screens.Send(sel("objectAtIndex:"), i)
			if scr == 0 {
				continue
			}
			desc := scr.Send(sel("deviceDescription"))
			if desc == 0 {
				continue
			}
			num := desc.Send(sel("objectForKey:"), key)
			if num == 0 {
				continue
			}
			if int64(objc.Send[uint32](num, sel("unsignedIntValue"))) != displayID {
				continue
			}
			if objc.Send[bool](scr, sel("respondsToSelector:"), safeSel) {
				insets := msgEdgeInsets(scr, safeSel)
				if insets.Top > 0 {
					inset = int(math.Ceil(insets.Top))
				}
			}
			break
		}
	})
	return inset
}

// displayNotchGeometry returns the physical camera notch rectangle (when
// present) and menu-bar height for display in global logical DIPs.
// Must be called on the main thread.
func displayNotchGeometry(display mygo.Display) notchGeometry {
	geom := notchGeometry{
		MenuBarHeight: max(0, display.WorkArea.Y-display.Bounds.Y),
	}
	if display.ID == 0 || loadMac() != nil || msgEdgeInsets == nil {
		return geom
	}
	withPool(func() {
		screens := class("NSScreen").Send(sel("screens"))
		if screens == 0 {
			return
		}
		n := objc.Send[uint](screens, sel("count"))
		key := nsString("NSScreenNumber")
		safeSel := sel("safeAreaInsets")
		frameSel := sel("frame")
		leftSel := sel("auxiliaryTopLeftArea")
		rightSel := sel("auxiliaryTopRightArea")
		for i := range n {
			scr := screens.Send(sel("objectAtIndex:"), i)
			if scr == 0 {
				continue
			}
			desc := scr.Send(sel("deviceDescription"))
			if desc == 0 {
				continue
			}
			num := desc.Send(sel("objectForKey:"), key)
			if num == 0 {
				continue
			}
			if int64(objc.Send[uint32](num, sel("unsignedIntValue"))) != display.ID {
				continue
			}
			if !objc.Send[bool](scr, sel("respondsToSelector:"), safeSel) {
				break
			}
			insets := msgEdgeInsets(scr, safeSel)
			if insets.Top <= 0 {
				break
			}
			geom.HasNotch = true
			geom.NotchHeight = int(math.Ceil(insets.Top))
			notchW := 190
			notchX := display.Bounds.X + (display.Bounds.Width-notchW)/2
			if msgRect != nil &&
				objc.Send[bool](scr, sel("respondsToSelector:"), leftSel) &&
				objc.Send[bool](scr, sel("respondsToSelector:"), rightSel) {
				scrFrame := msgRect(scr, frameSel)
				auxLeft := msgRect(scr, leftSel)
				auxRight := msgRect(scr, rightSel)
				leftEdge := auxLeft.Origin.X + auxLeft.Size.Width - scrFrame.Origin.X
				rightEdge := auxRight.Origin.X - scrFrame.Origin.X
				w := rightEdge - leftEdge
				if w >= 80 && w <= float64(display.Bounds.Width)/2 {
					notchW = int(math.Round(w))
					notchX = display.Bounds.X + int(math.Round(leftEdge))
				}
			}
			geom.NotchX = notchX
			geom.NotchWidth = notchW
			break
		}
	})
	return geom
}

// listTopWindows queries CGWindowListCopyWindowInfo for on-screen non-desktop
// windows without requiring Screen Recording permission (only window titles are
// restricted; bounds, layer, alpha, owner PID and owner name are always visible).
func listTopWindows() []topWindowInfo {
	if loadMac() != nil || cgWindowListCopyWindowInfo == nil || cgRectMakeWithDict == nil || kCGWindowBounds == 0 {
		return nil
	}
	const (
		optOnScreenOnly          uint32 = 1 << 0
		optExcludeDesktopElement uint32 = 1 << 4
	)
	var out []topWindowInfo
	withPool(func() {
		pidBundle := map[int32]string{}
		if ws := class("NSWorkspace").Send(sel("sharedWorkspace")); ws != 0 {
			if apps := ws.Send(sel("runningApplications")); apps != 0 {
				n := objc.Send[uint](apps, sel("count"))
				for i := range n {
					ra := apps.Send(sel("objectAtIndex:"), i)
					if ra == 0 {
						continue
					}
					pid := objc.Send[int32](ra, sel("processIdentifier"))
					if bid := goString(ra.Send(sel("bundleIdentifier"))); bid != "" {
						pidBundle[pid] = bid
					}
				}
			}
		}

		arr := cgWindowListCopyWindowInfo(optOnScreenOnly|optExcludeDesktopElement, 0)
		if arr == 0 {
			return
		}
		defer cfRelease(arr)

		arrObj := objc.ID(arr)
		n := objc.Send[uint](arrObj, sel("count"))
		out = make([]topWindowInfo, 0, n)
		objForKey := sel("objectForKey:")
		for i := range n {
			dict := arrObj.Send(sel("objectAtIndex:"), i)
			if dict == 0 {
				continue
			}
			boundsDict := dict.Send(objForKey, objc.ID(kCGWindowBounds))
			if boundsDict == 0 {
				continue
			}
			var rect cgRect
			if !cgRectMakeWithDict(uintptr(boundsDict), &rect) {
				continue
			}
			var pid int32
			if kCGWindowOwnerPID != 0 {
				if v := dict.Send(objForKey, objc.ID(kCGWindowOwnerPID)); v != 0 {
					pid = objc.Send[int32](v, sel("intValue"))
				}
			}
			var layer int64
			if kCGWindowLayer != 0 {
				if v := dict.Send(objForKey, objc.ID(kCGWindowLayer)); v != 0 {
					layer = objc.Send[int64](v, sel("integerValue"))
				}
			}
			alpha := 1.0
			if kCGWindowAlpha != 0 {
				if v := dict.Send(objForKey, objc.ID(kCGWindowAlpha)); v != 0 {
					alpha = objc.Send[float64](v, sel("doubleValue"))
				}
			}
			var owner string
			if kCGWindowOwnerName != 0 {
				owner = goString(dict.Send(objForKey, objc.ID(kCGWindowOwnerName)))
			}
			out = append(out, topWindowInfo{
				PID:       pid,
				BundleID:  pidBundle[pid],
				OwnerName: owner,
				Layer:     layer,
				Alpha:     alpha,
				X:         int(math.Round(rect.Origin.X)),
				Y:         int(math.Round(rect.Origin.Y)),
				Width:     int(math.Round(rect.Size.Width)),
				Height:    int(math.Round(rect.Size.Height)),
			})
		}
	})
	return out
}

// configureDynamicIslandWindow configures win so it can sit flush at y=0 over
// the macOS menu bar / camera notch across all Spaces and full-screen apps,
// while staying below the screenshot freeze overlay (NSScreenSaverWindowLevel).
func configureDynamicIslandWindow(win *mygo.Window, bounds mygo.Rectangle) {
	if win == nil || win.IsDestroyed() {
		return
	}
	mygo.RunOnMain(func() {
		if win.IsDestroyed() {
			return
		}
		if h := win.NativeHandle(); h != 0 && loadMac() == nil {
			withPool(func() {
				const (
					nsWindowStyleMaskTitled              uint  = 1 << 0
					nsWindowStyleMaskFullSizeContentView uint  = 1 << 15
					nsStatusWindowLevelPlusOne           int64 = 26
					nsCollectionCanJoinAllSpaces         uint  = 1 << 0
					nsCollectionStationary               uint  = 1 << 4
					nsCollectionIgnoresCycle             uint  = 1 << 6
					nsCollectionFullScreenAuxiliary      uint  = 1 << 8
				)
				nsWin := objc.ID(h)
				mask := objc.Send[uint](nsWin, sel("styleMask"))
				newMask := mask &^ (nsWindowStyleMaskTitled | nsWindowStyleMaskFullSizeContentView)
				if newMask != mask {
					nsWin.Send(sel("setStyleMask:"), newMask)
				}
				nsWin.Send(sel("setLevel:"), nsStatusWindowLevelPlusOne)
				nsWin.Send(sel("setCollectionBehavior:"), nsCollectionCanJoinAllSpaces|nsCollectionStationary|nsCollectionIgnoresCycle|nsCollectionFullScreenAuxiliary)
				nsWin.Send(sel("setHidesOnDeactivate:"), false)
				nsWin.Send(sel("setHasShadow:"), false)
			})
		}
	})
	win.SetBounds(bounds)
}

func (macDesktop) captureDisplay(ctx context.Context, bounds mygo.Rectangle) ([]byte, error) {
	if bounds.Width <= 0 || bounds.Height <= 0 {
		return nil, errors.New("invalid display bounds")
	}
	dir, err := os.MkdirTemp("", "myaoi-freeze")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	path := filepath.Join(dir, "screen.png")
	rectArg := fmt.Sprintf("-R%d,%d,%d,%d", bounds.X, bounds.Y, bounds.Width, bounds.Height)
	if err := exec.CommandContext(ctx, "/usr/sbin/screencapture", "-x", "-t", "png", rectArg, path).Run(); err != nil {
		return nil, err
	}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, errCaptureCanceled
	}
	return data, err
}

// elevateCaptureOverlayWindow strips the titled style mask so AppKit's
// constrainFrameRect:toScreen: does not clamp the overlay below the macOS top
// menu bar, raises it to NSScreenSaverWindowLevel (1000), and sets the exact
// full display bounds in a single atomic call.
func elevateCaptureOverlayWindow(win *mygo.Window, display mygo.Display) {
	if win == nil || win.IsDestroyed() {
		return
	}
	bounds := display.Bounds
	mygo.RunOnMain(func() {
		if win.IsDestroyed() {
			return
		}
		if h := win.NativeHandle(); h != 0 && loadMac() == nil {
			withPool(func() {
				const (
					nsWindowStyleMaskTitled              uint  = 1 << 0
					nsWindowStyleMaskFullSizeContentView uint  = 1 << 15
					nsScreenSaverWindowLevel             int64 = 1000
				)
				nsWin := objc.ID(h)
				fr := nsWin.Send(sel("firstResponder"))
				mask := objc.Send[uint](nsWin, sel("styleMask"))
				newMask := mask &^ (nsWindowStyleMaskTitled | nsWindowStyleMaskFullSizeContentView)
				if newMask != mask {
					nsWin.Send(sel("setStyleMask:"), newMask)
				}
				nsWin.Send(sel("setLevel:"), nsScreenSaverWindowLevel)
				nsWin.Send(sel("setHidesOnDeactivate:"), false)
				nsWin.Send(sel("setHasShadow:"), false)
				if fr != 0 {
					nsWin.Send(sel("makeFirstResponder:"), fr)
				}
			})
		}
	})
	win.SetBounds(bounds)
}

func activatePanelWindow(*mygo.Window) {}

func raiseDynamicIslandWindow(*mygo.Window) {}

func (macDesktop) recognizeText(ctx context.Context, png []byte) (text string, err error) {
	if err := loadMac(); err != nil {
		return "", err
	}
	if !visionLoaded || len(png) == 0 {
		return "", errors.ErrUnsupported
	}
	withPool(func() {
		request := class("VNRecognizeTextRequest").Send(sel("alloc")).Send(sel("init"))
		if request == 0 {
			err = errors.ErrUnsupported
			return
		}
		defer request.Send(sel("release"))
		request.Send(sel("setRecognitionLevel:"), 0) // accurate
		request.Send(sel("setUsesLanguageCorrection:"), true)
		langs := []objc.ID{nsString("zh-Hans"), nsString("zh-Hant"), nsString("en-US"), nsString("ja-JP"), nsString("ko-KR")}
		request.Send(sel("setRecognitionLanguages:"), class("NSArray").Send(sel("arrayWithObjects:count:"), unsafe.Pointer(&langs[0]), uint(len(langs))))
		data := class("NSData").Send(sel("dataWithBytes:length:"), unsafe.Pointer(&png[0]), uint(len(png)))
		handler := class("VNImageRequestHandler").Send(sel("alloc")).Send(sel("initWithData:options:"), data, class("NSDictionary").Send(sel("dictionary")))
		defer handler.Send(sel("release"))
		var nsErr objc.ID
		if !objc.Send[bool](handler, sel("performRequests:error:"), class("NSArray").Send(sel("arrayWithObject:"), request), unsafe.Pointer(&nsErr)) {
			err = fmt.Errorf("Vision: %s", goString(nsErr.Send(sel("localizedDescription"))))
			return
		}
		results := request.Send(sel("results"))
		n := objc.Send[uint](results, sel("count"))
		if msgRect != nil {
			ocrLines := make([]ocrLine, 0, n)
			for i := range n {
				obs := results.Send(sel("objectAtIndex:"), i)
				if obs == 0 {
					continue
				}
				cand := obs.Send(sel("topCandidates:"), uint(1)).Send(sel("firstObject"))
				if cand == 0 {
					continue
				}
				s := goString(cand.Send(sel("string")))
				if strings.TrimSpace(s) == "" {
					continue
				}
				box := msgRect(obs, sel("boundingBox"))
				ocrLines = append(ocrLines, ocrLine{
					Text:   s,
					X:      box.Origin.X,
					Y:      box.Origin.Y,
					Width:  box.Size.Width,
					Height: box.Size.Height,
				})
			}
			text = formatOCRLines(ocrLines)
		} else {
			var lines []byte
			for i := range n {
				cand := results.Send(sel("objectAtIndex:"), i).Send(sel("topCandidates:"), uint(1)).Send(sel("firstObject"))
				if cand == 0 {
					continue
				}
				if len(lines) > 0 {
					lines = append(lines, '\n')
				}
				lines = append(lines, goString(cand.Send(sel("string")))...)
			}
			text = normalizeLineBreaks(string(lines))
		}
	})
	if err == nil {
		err = ctx.Err()
	}
	return text, err
}

func (macDesktop) watchMouse(fn func(gesture string)) (stop func(), err error) {
	if err := loadMac(); err != nil {
		return nil, err
	}
	var down, up objc.ID
	var start mygo.Point
	var blocks []objc.Block
	mygo.RunOnMain(func() {
		const leftDown, leftUp = 1 << 1, 1 << 2
		location := func() mygo.Point { return mygo.Screen.CursorScreenPoint() }
		onDown := objc.NewBlock(func(_ objc.Block, _ objc.ID) {
			start = location()
			fn("press")
		})
		onUp := objc.NewBlock(func(_ objc.Block, event objc.ID) {
			end := location()
			if objc.Send[int](event, sel("clickCount")) >= 2 || math.Hypot(float64(end.X-start.X), float64(end.Y-start.Y)) > 6 {
				fn("select")
			}
		})
		blocks = []objc.Block{onDown, onUp}
		down = class("NSEvent").Send(sel("addGlobalMonitorForEventsMatchingMask:handler:"), uint64(leftDown), onDown).Send(sel("retain"))
		up = class("NSEvent").Send(sel("addGlobalMonitorForEventsMatchingMask:handler:"), uint64(leftUp), onUp).Send(sel("retain"))
	})
	return func() {
		mygo.RunOnMain(func() {
			for _, m := range []objc.ID{down, up} {
				if m != 0 {
					class("NSEvent").Send(sel("removeMonitor:"), m)
					m.Send(sel("release"))
				}
			}
			for _, b := range blocks {
				b.Release()
			}
			down, up, blocks = 0, 0, nil
		})
	}, nil
}

func (d macDesktop) listApps() []desktopApp {
	if loadMac() != nil {
		return nil
	}
	myPID := int32(os.Getpid())
	byKey := make(map[string]desktopApp)
	upsert := func(item desktopApp) {
		item.ID = strings.TrimSpace(item.ID)
		item.Name = strings.TrimSpace(item.Name)
		item.Path = strings.TrimSpace(item.Path)
		if item.ID == "" && item.Name == "" {
			return
		}
		if strings.EqualFold(item.ID, "com.ayuilos.myaoi") {
			return
		}
		key := strings.ToLower(item.ID)
		if key == "" {
			key = strings.ToLower(item.Name)
		}
		if prev, ok := byKey[key]; ok {
			if item.Running {
				prev.Running = true
			}
			if prev.Name == "" && item.Name != "" {
				prev.Name = item.Name
			}
			if prev.Path == "" && item.Path != "" {
				prev.Path = item.Path
			}
			if prev.ID == "" && item.ID != "" {
				prev.ID = item.ID
			}
			byKey[key] = prev
			return
		}
		byKey[key] = item
	}

	// 1. Running regular GUI applications from NSWorkspace.
	withPool(func() {
		ws := class("NSWorkspace").Send(sel("sharedWorkspace"))
		if ws == 0 {
			return
		}
		arr := ws.Send(sel("runningApplications"))
		if arr == 0 {
			return
		}
		n := objc.Send[uint](arr, sel("count"))
		for i := range n {
			ra := arr.Send(sel("objectAtIndex:"), i)
			if ra == 0 {
				continue
			}
			// NSApplicationActivationPolicyRegular == 0 (Dock/GUI apps only).
			if objc.Send[int64](ra, sel("activationPolicy")) != 0 {
				continue
			}
			if objc.Send[int32](ra, sel("processIdentifier")) == myPID {
				continue
			}
			id := goString(ra.Send(sel("bundleIdentifier")))
			name := goString(ra.Send(sel("localizedName")))
			var path string
			if u := ra.Send(sel("bundleURL")); u != 0 {
				path = goString(u.Send(sel("path")))
			}
			upsert(desktopApp{ID: id, Name: name, Path: path, Running: true})
		}
	})

	// 2. Installed .app bundles in standard macOS application folders.
	dirs := []string{
		"/Applications",
		"/Applications/Utilities",
		"/System/Applications",
		"/System/Applications/Utilities",
	}
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		dirs = append(dirs, filepath.Join(home, "Applications"))
	}
	for _, dir := range dirs {
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, ent := range entries {
			if !strings.HasSuffix(ent.Name(), ".app") {
				continue
			}
			full := filepath.Join(dir, ent.Name())
			if item, ok := d.inspectAppBundle(full); ok {
				upsert(item)
			}
		}
	}

	out := make([]desktopApp, 0, len(byKey))
	for _, item := range byKey {
		if item.Name == "" {
			item.Name = item.ID
		}
		out = append(out, item)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Running != out[j].Running {
			return out[i].Running
		}
		li, lj := strings.ToLower(out[i].Name), strings.ToLower(out[j].Name)
		if li != lj {
			return li < lj
		}
		return strings.ToLower(out[i].ID) < strings.ToLower(out[j].ID)
	})
	return out
}

func (macDesktop) inspectAppBundle(path string) (item desktopApp, ok bool) {
	path = strings.TrimSpace(path)
	if path == "" || loadMac() != nil {
		return item, false
	}
	withPool(func() {
		nsPath := nsString(path)
		var id, name string
		if b := class("NSBundle").Send(sel("bundleWithPath:"), nsPath); b != 0 {
			id = goString(b.Send(sel("bundleIdentifier")))
		}
		if fm := class("NSFileManager").Send(sel("defaultManager")); fm != 0 {
			name = goString(fm.Send(sel("displayNameAtPath:"), nsPath))
		}
		name = strings.TrimSuffix(strings.TrimSpace(name), ".app")
		if name == "" {
			name = strings.TrimSuffix(filepath.Base(path), ".app")
		}
		if id != "" || name != "" {
			item = desktopApp{ID: id, Name: name, Path: path}
			ok = true
		}
	})
	return item, ok
}

func (macDesktop) appIconPNG(path string) []byte {
	path = strings.TrimSpace(path)
	if path == "" || loadMac() != nil {
		return nil
	}
	var out []byte
	withPool(func() {
		ws := class("NSWorkspace").Send(sel("sharedWorkspace"))
		if ws == 0 {
			return
		}
		img := ws.Send(sel("iconForFile:"), nsString(path))
		if img == 0 {
			return
		}
		tiff := img.Send(sel("TIFFRepresentation"))
		if tiff == 0 {
			return
		}
		reps := class("NSBitmapImageRep").Send(sel("imageRepsWithData:"), tiff)
		if reps == 0 {
			return
		}
		n := objc.Send[uint](reps, sel("count"))
		if n == 0 {
			return
		}
		var best, fallback objc.ID
		bestW := int64(1 << 30)
		fallbackW := int64(0)
		for i := range n {
			rep := reps.Send(sel("objectAtIndex:"), i)
			if rep == 0 {
				continue
			}
			w := objc.Send[int64](rep, sel("pixelsWide"))
			if w >= 48 && w < bestW {
				best = rep
				bestW = w
			}
			if w > fallbackW {
				fallback = rep
				fallbackW = w
			}
		}
		if best == 0 {
			best = fallback
		}
		if best == 0 {
			return
		}
		// NSBitmapImageFileTypePNG == 4
		pngData := best.Send(sel("representationUsingType:properties:"), uintptr(4), objc.ID(0))
		if pngData == 0 {
			return
		}
		length := objc.Send[uint](pngData, sel("length"))
		ptr := objc.Send[unsafe.Pointer](pngData, sel("bytes"))
		if length == 0 || ptr == nil {
			return
		}
		out = make([]byte, length)
		copy(out, unsafe.Slice((*byte)(ptr), length))
	})
	return out
}
