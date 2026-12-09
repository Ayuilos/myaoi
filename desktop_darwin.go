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
	cgEventSetFlags       func(event uintptr, flags uint64)
	cgEventPost           func(tap uint32, event uintptr)
	poolPush, poolPop     uintptr
	visionLoaded          bool
	kAXFocusedUIElement   uintptr
	kAXSelectedText       uintptr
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
		poolPush, _ = purego.Dlsym(libs[libObjCPath], "objc_autoreleasePoolPush")
		poolPop, _ = purego.Dlsym(libs[libObjCPath], "objc_autoreleasePoolPop")
		withPool(func() {
			// Retained for the life of the app.
			kAXFocusedUIElement = uintptr(nsString("AXFocusedUIElement").Send(sel("retain")))
			kAXSelectedText = uintptr(nsString("AXSelectedText").Send(sel("retain")))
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

func (macDesktop) trusted() bool { return loadMac() == nil && axIsProcessTrusted() }

func (d macDesktop) selectedText() (text string, err error) {
	if err := loadMac(); err != nil {
		return "", err
	}
	if !axIsProcessTrusted() {
		return "", errSelectionUnavailable
	}
	system := axCreateSystemWide()
	defer cfRelease(system)
	// An app that hangs does not hang the shortcut.
	axSetMessagingTimeout(system, 0.25)
	var focused uintptr
	if axCopyAttributeValue(system, kAXFocusedUIElement, &focused) != 0 || focused == 0 {
		return "", errSelectionUnavailable
	}
	defer cfRelease(focused)
	if cfGetTypeID(focused) != axUIElementGetTypeID() {
		return "", errSelectionUnavailable
	}
	axSetMessagingTimeout(focused, 0.25)
	var value uintptr
	if axCopyAttributeValue(focused, kAXSelectedText, &value) != 0 || value == 0 {
		return "", errSelectionUnavailable
	}
	defer cfRelease(value)
	if cfGetTypeID(value) != cfStringGetTypeID() {
		return "", errSelectionUnavailable
	}
	withPool(func() { text = goString(objc.ID(value)) })
	return text, nil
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
		return nil, err
	}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, errCaptureCanceled
	}
	return data, err
}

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
		text = string(lines)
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
