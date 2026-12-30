//go:build darwin && !ios

package main

import (
	"context"
	"errors"
	"fmt"
	"hash/fnv"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"sort"
	"strings"
	"structs"
	"sync"
	"sync/atomic"
	"time"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"

	core "github.com/ayuilos/myaoi/internal/core"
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
type cfRange struct {
	Location int64
	Length   int64
}
type nsEdgeInsets struct {
	Top, Left, Bottom, Right float64
}

var (
	macOnce sync.Once
	macErr  error

	axCreateSystemWide                func() uintptr
	axCreateApplication               func(pid int32) uintptr
	axGetPid                          func(element uintptr, pid *int32) int32
	axCopyAttributeValue              func(element, attribute uintptr, value *uintptr) int32
	axCopyParameterizedAttributeValue func(element, attribute, parameter uintptr, value *uintptr) int32
	axSetAttributeValue               func(element, attribute, value uintptr) int32
	axPerformAction                   func(element, action uintptr) int32
	axValueCreate                     func(theType int32, valuePtr unsafe.Pointer) uintptr
	axValueGetValue                   func(value uintptr, theType int32, valuePtr unsafe.Pointer) bool
	axTextMarkerRangeCopyStartMarker  func(markerRange uintptr) uintptr
	axTextMarkerRangeCopyEndMarker    func(markerRange uintptr) uintptr
	axTextMarkerRangeCreate           func(allocator, startMarker, endMarker uintptr) uintptr
	axTextMarkerGetBytePtr            func(marker uintptr) unsafe.Pointer
	axTextMarkerGetLength             func(marker uintptr) int
	axSetMessagingTimeout             func(element uintptr, seconds float32) int32
	axIsProcessTrusted                func() bool
	cfRetain                          func(uintptr) uintptr
	cfRelease                         func(uintptr)
	cfEqual                           func(a, b uintptr) bool
	cfGetTypeID                       func(uintptr) uint
	cfStringGetTypeID                 func() uint
	cfBooleanGetTypeID                func() uint
	cfBooleanGetValue                 func(uintptr) bool
	cfNumberGetTypeID                 func() uint
	cfNumberGetValue                  func(number uintptr, theType int, valuePtr unsafe.Pointer) bool
	cfArrayGetTypeID                  func() uint
	cfArrayGetCount                   func(arr uintptr) int
	cfArrayGetValueAtIndex            func(arr uintptr, idx int) uintptr
	cfBooleanTrue                     uintptr
	axUIElementGetTypeID              func() uint
	cgEventSourceCreate               func(state int32) uintptr
	cgEventSourceFlagsState           func(state int32) uint64
	cgEventCreateKeyboard             func(source uintptr, key uint16, down bool) uintptr
	cgEventSetFlags                   func(event uintptr, flags uint64)
	cgEventPost                       func(tap uint32, event uintptr)
	cgPreflightScreenCapture          func() bool
	cgWindowListCopyWindowInfo        func(option uint32, relativeTo uint32) uintptr
	cgRectMakeWithDict                func(dict uintptr, rect *cgRect) bool
	cgPathCreateMutable               func() uintptr
	cgPathMoveToPoint                 func(path, m uintptr, x, y float64)
	cgPathAddLineToPoint              func(path, m uintptr, x, y float64)
	cgPathCloseSubpath                func(path uintptr)
	cgPathIsEmpty                     func(path uintptr) bool
	classGetInstanceMethod            func(cls objc.Class, sel objc.SEL) uintptr
	methodGetImplementation           func(method uintptr) uintptr
	objectGetClass                    func(obj objc.ID) objc.Class
	objectSetClass                    func(obj objc.ID, cls objc.Class) objc.Class
	pthreadMainNP                     func() int32
	msgRect                           func(obj objc.ID, sel objc.SEL) cgRect
	msgEdgeInsets                     func(obj objc.ID, sel objc.SEL) nsEdgeInsets
	msgPoint                          func(obj objc.ID, sel objc.SEL) cgPoint
	msgPointArg                       func(obj objc.ID, sel objc.SEL, arg objc.ID) cgPoint
	msgConvertPoint                   func(obj objc.ID, sel objc.SEL, pt cgPoint, view objc.ID) cgPoint
	msgSetPoint                       func(obj objc.ID, sel objc.SEL, pt cgPoint)
	poolPush, poolPop                 uintptr
	visionLoaded                      bool
	kAXFocusedUIElement               uintptr
	kAXFocusedWindow                  uintptr
	kAXMainWindow                     uintptr
	kAXWindows                        uintptr
	kAXManualAccessibility            uintptr
	kAXParent                         uintptr
	kAXChildren                       uintptr
	kAXSelectedText                   uintptr
	kAXSelectedTextRange              uintptr
	kAXBoundsForRange                 uintptr
	kAXSelectedTextMarkerRange        uintptr
	kAXStringForTextMarkerRange       uintptr
	kAXBoundsForTextMarkerRange       uintptr
	kAXNextTextMarkerForTextMarker    uintptr
	kAXPreviousTextMarkerForTextMarker uintptr
	kAXPosition                       uintptr
	kAXSize                           uintptr
	kAXRole                           uintptr
	kAXDOMClassList                   uintptr
	kAXMenuBar                        uintptr
	kAXEnabled                        uintptr
	kAXPressAction                    uintptr
	kAXMenuItemCmdChar                uintptr
	kAXMenuItemCmdModifiers           uintptr
	kAXMenuItemCmdVirtualKey          uintptr
	kCGWindowOwnerPID                 uintptr
	kCGWindowOwnerName                uintptr
	kCGWindowLayer                    uintptr
	kCGWindowAlpha                    uintptr
	kCGWindowBounds                   uintptr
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
			{&cgEventSourceFlagsState, coreGraphicsPath, "CGEventSourceFlagsState"},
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
		if p, err := purego.Dlsym(libs[applicationServicesPath], "AXUIElementCreateApplication"); err == nil {
			purego.RegisterFunc(&axCreateApplication, p)
		}
		if p, err := purego.Dlsym(libs[applicationServicesPath], "AXUIElementGetPid"); err == nil {
			purego.RegisterFunc(&axGetPid, p)
		}
		if p, err := purego.Dlsym(libs[applicationServicesPath], "AXUIElementCopyParameterizedAttributeValue"); err == nil {
			purego.RegisterFunc(&axCopyParameterizedAttributeValue, p)
		}
		if p, err := purego.Dlsym(libs[applicationServicesPath], "AXUIElementSetAttributeValue"); err == nil {
			purego.RegisterFunc(&axSetAttributeValue, p)
		}
		if p, err := purego.Dlsym(libs[applicationServicesPath], "AXUIElementPerformAction"); err == nil {
			purego.RegisterFunc(&axPerformAction, p)
		}
		if p, err := purego.Dlsym(libs[applicationServicesPath], "AXValueCreate"); err == nil {
			purego.RegisterFunc(&axValueCreate, p)
		}
		if p, err := purego.Dlsym(libs[applicationServicesPath], "AXValueGetValue"); err == nil {
			purego.RegisterFunc(&axValueGetValue, p)
		}
		if p, err := purego.Dlsym(libs[applicationServicesPath], "AXTextMarkerRangeCopyStartMarker"); err == nil {
			purego.RegisterFunc(&axTextMarkerRangeCopyStartMarker, p)
		}
		if p, err := purego.Dlsym(libs[applicationServicesPath], "AXTextMarkerRangeCopyEndMarker"); err == nil {
			purego.RegisterFunc(&axTextMarkerRangeCopyEndMarker, p)
		}
		if p, err := purego.Dlsym(libs[applicationServicesPath], "AXTextMarkerRangeCreate"); err == nil {
			purego.RegisterFunc(&axTextMarkerRangeCreate, p)
		}
		if p, err := purego.Dlsym(libs[applicationServicesPath], "AXTextMarkerGetBytePtr"); err == nil {
			purego.RegisterFunc(&axTextMarkerGetBytePtr, p)
		}
		if p, err := purego.Dlsym(libs[applicationServicesPath], "AXTextMarkerGetLength"); err == nil {
			purego.RegisterFunc(&axTextMarkerGetLength, p)
		}
		if p, err := purego.Dlsym(libs[coreFoundationPath], "CFRetain"); err == nil {
			purego.RegisterFunc(&cfRetain, p)
		}
		if p, err := purego.Dlsym(libs[coreFoundationPath], "CFEqual"); err == nil {
			purego.RegisterFunc(&cfEqual, p)
		}
		if p, err := purego.Dlsym(libs[coreFoundationPath], "CFBooleanGetTypeID"); err == nil {
			purego.RegisterFunc(&cfBooleanGetTypeID, p)
		}
		if p, err := purego.Dlsym(libs[coreFoundationPath], "CFBooleanGetValue"); err == nil {
			purego.RegisterFunc(&cfBooleanGetValue, p)
		}
		if p, err := purego.Dlsym(libs[coreFoundationPath], "CFNumberGetTypeID"); err == nil {
			purego.RegisterFunc(&cfNumberGetTypeID, p)
		}
		if p, err := purego.Dlsym(libs[coreFoundationPath], "CFNumberGetValue"); err == nil {
			purego.RegisterFunc(&cfNumberGetValue, p)
		}
		if p, err := purego.Dlsym(libs[coreFoundationPath], "CFArrayGetTypeID"); err == nil {
			purego.RegisterFunc(&cfArrayGetTypeID, p)
		}
		if p, err := purego.Dlsym(libs[coreFoundationPath], "CFArrayGetCount"); err == nil {
			purego.RegisterFunc(&cfArrayGetCount, p)
		}
		if p, err := purego.Dlsym(libs[coreFoundationPath], "CFArrayGetValueAtIndex"); err == nil {
			purego.RegisterFunc(&cfArrayGetValueAtIndex, p)
		}
		if p, err := purego.Dlsym(libs[coreFoundationPath], "kCFBooleanTrue"); err == nil && p != 0 {
			cfBooleanTrue = **(**uintptr)(unsafe.Pointer(&p))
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
		if p, err := purego.Dlsym(libs[coreGraphicsPath], "CGPathCreateMutable"); err == nil {
			purego.RegisterFunc(&cgPathCreateMutable, p)
		}
		if p, err := purego.Dlsym(libs[coreGraphicsPath], "CGPathMoveToPoint"); err == nil {
			purego.RegisterFunc(&cgPathMoveToPoint, p)
		}
		if p, err := purego.Dlsym(libs[coreGraphicsPath], "CGPathAddLineToPoint"); err == nil {
			purego.RegisterFunc(&cgPathAddLineToPoint, p)
		}
		if p, err := purego.Dlsym(libs[coreGraphicsPath], "CGPathCloseSubpath"); err == nil {
			purego.RegisterFunc(&cgPathCloseSubpath, p)
		}
		if p, err := purego.Dlsym(libs[coreGraphicsPath], "CGPathIsEmpty"); err == nil {
			purego.RegisterFunc(&cgPathIsEmpty, p)
		}
		if p, err := purego.Dlsym(libs[libObjCPath], "class_getInstanceMethod"); err == nil {
			purego.RegisterFunc(&classGetInstanceMethod, p)
		}
		if p, err := purego.Dlsym(libs[libObjCPath], "method_getImplementation"); err == nil {
			purego.RegisterFunc(&methodGetImplementation, p)
		}
		if p, err := purego.Dlsym(libs[libObjCPath], "object_getClass"); err == nil {
			purego.RegisterFunc(&objectGetClass, p)
		}
		if p, err := purego.Dlsym(libs[libObjCPath], "object_setClass"); err == nil {
			purego.RegisterFunc(&objectSetClass, p)
		}
		if p, err := purego.Dlsym(purego.RTLD_DEFAULT, "pthread_main_np"); err == nil {
			purego.RegisterFunc(&pthreadMainNP, p)
		}
		poolPush, _ = purego.Dlsym(libs[libObjCPath], "objc_autoreleasePoolPush")
		poolPop, _ = purego.Dlsym(libs[libObjCPath], "objc_autoreleasePoolPop")
		if p, err := purego.Dlsym(libs[libObjCPath], "objc_msgSend"); err == nil {
			// cgPoint is 16 bytes, returned/passed in registers via objc_msgSend on both arm64 and amd64.
			purego.RegisterFunc(&msgPoint, p)
			purego.RegisterFunc(&msgPointArg, p)
			purego.RegisterFunc(&msgConvertPoint, p)
			purego.RegisterFunc(&msgSetPoint, p)
		}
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
			kAXFocusedWindow = uintptr(nsString("AXFocusedWindow").Send(sel("retain")))
			kAXMainWindow = uintptr(nsString("AXMainWindow").Send(sel("retain")))
			kAXWindows = uintptr(nsString("AXWindows").Send(sel("retain")))
			kAXManualAccessibility = uintptr(nsString("AXManualAccessibility").Send(sel("retain")))
			kAXParent = uintptr(nsString("AXParent").Send(sel("retain")))
			kAXChildren = uintptr(nsString("AXChildren").Send(sel("retain")))
			kAXSelectedText = uintptr(nsString("AXSelectedText").Send(sel("retain")))
			kAXSelectedTextRange = uintptr(nsString("AXSelectedTextRange").Send(sel("retain")))
			kAXBoundsForRange = uintptr(nsString("AXBoundsForRange").Send(sel("retain")))
			kAXSelectedTextMarkerRange = uintptr(nsString("AXSelectedTextMarkerRange").Send(sel("retain")))
			kAXStringForTextMarkerRange = uintptr(nsString("AXStringForTextMarkerRange").Send(sel("retain")))
			kAXBoundsForTextMarkerRange = uintptr(nsString("AXBoundsForTextMarkerRange").Send(sel("retain")))
			kAXNextTextMarkerForTextMarker = uintptr(nsString("AXNextTextMarkerForTextMarker").Send(sel("retain")))
			kAXPreviousTextMarkerForTextMarker = uintptr(nsString("AXPreviousTextMarkerForTextMarker").Send(sel("retain")))
			kAXPosition = uintptr(nsString("AXPosition").Send(sel("retain")))
			kAXSize = uintptr(nsString("AXSize").Send(sel("retain")))
			kAXRole = uintptr(nsString("AXRole").Send(sel("retain")))
			kAXDOMClassList = uintptr(nsString("AXDOMClassList").Send(sel("retain")))
			kAXMenuBar = uintptr(nsString("AXMenuBar").Send(sel("retain")))
			kAXEnabled = uintptr(nsString("AXEnabled").Send(sel("retain")))
			kAXPressAction = uintptr(nsString("AXPress").Send(sel("retain")))
			kAXMenuItemCmdChar = uintptr(nsString("AXMenuItemCmdChar").Send(sel("retain")))
			kAXMenuItemCmdModifiers = uintptr(nsString("AXMenuItemCmdModifiers").Send(sel("retain")))
			kAXMenuItemCmdVirtualKey = uintptr(nsString("AXMenuItemCmdVirtualKey").Send(sel("retain")))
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

func (macDesktop) warmUp() {
	if loadMac() == nil {
		mygo.RunOnMain(installMacDirectTouchBridge)
	}
}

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

var (
	axEnabledMu   sync.Mutex
	axEnabledPIDs = map[int32]bool{}
)

// ensureAppAccessibility sets AXManualAccessibility = true once per running app
// PID so Chromium/Electron browsers (Chrome, Edge, Brave, Arc, VS Code, etc.)
// expose their AXWebArea tree and text selections without turning on VoiceOver.
func ensureAppAccessibility(pid int32) {
	if pid <= 0 || pid == int32(os.Getpid()) || axCreateApplication == nil || axSetAttributeValue == nil || cfBooleanTrue == 0 || kAXManualAccessibility == 0 {
		return
	}
	axEnabledMu.Lock()
	done := axEnabledPIDs[pid]
	axEnabledMu.Unlock()
	if done {
		return
	}
	appElem := axCreateApplication(pid)
	if appElem == 0 {
		return
	}
	defer cfRelease(appElem)
	axSetMessagingTimeout(appElem, 0.25)
	rc := axSetAttributeValue(appElem, kAXManualAccessibility, cfBooleanTrue)
	// Cache on success (0) or permanent unsupported (-25205) / failure (-25200);
	// leave transient timeouts (-25204) uncached so a launching app retries.
	if rc == 0 || rc == -25205 || rc == -25200 {
		axEnabledMu.Lock()
		if len(axEnabledPIDs) > 256 {
			clear(axEnabledPIDs)
		}
		axEnabledPIDs[pid] = true
		axEnabledMu.Unlock()
	}
}

func releaseAXElements(elems []uintptr) {
	for _, e := range elems {
		if e != 0 {
			cfRelease(e)
		}
	}
}

func axIsContainerRole(role string) bool {
	switch role {
	case "AXWindow", "AXGroup", "AXSplitGroup", "AXScrollArea", "AXTabGroup", "AXLayoutArea", "AXUnknown", "":
		return true
	}
	return false
}

// axSelectionCandidates returns retained AXUIElements most likely to hold the
// active selection (system/app focused element, ancestor AXWebArea, or focused
// window's AXWebAreas for Chromium/WebKit static text selections).
func axSelectionCandidates(frontPID int32) []uintptr {
	myPID := int32(os.Getpid())
	if frontPID > 0 && frontPID != myPID {
		ensureAppAccessibility(frontPID)
	}
	const maxWebAreas = 4
	var out []uintptr
	webAreaCount := 0
	addUnique := func(elem uintptr) bool {
		if elem == 0 {
			return false
		}
		if cfGetTypeID(elem) != axUIElementGetTypeID() {
			cfRelease(elem)
			return false
		}
		if axGetPid != nil {
			var epid int32
			if axGetPid(elem, &epid) == 0 && epid == myPID {
				cfRelease(elem)
				return false
			}
		}
		for _, prev := range out {
			if prev == elem || (cfEqual != nil && cfEqual(prev, elem)) {
				cfRelease(elem)
				return false
			}
		}
		axSetMessagingTimeout(elem, 0.25)
		if axStringAttr(elem, kAXRole) == "AXWebArea" {
			webAreaCount++
		}
		out = append(out, elem)
		return true
	}

	system := axCreateSystemWide()
	if system != 0 {
		axSetMessagingTimeout(system, 0.25)
		var focused uintptr
		if axCopyAttributeValue(system, kAXFocusedUIElement, &focused) == 0 && focused != 0 {
			addUnique(focused)
		}
		cfRelease(system)
	}

	var appElem uintptr
	if frontPID > 0 && frontPID != myPID && axCreateApplication != nil {
		appElem = axCreateApplication(frontPID)
		if appElem != 0 {
			defer cfRelease(appElem)
			axSetMessagingTimeout(appElem, 0.25)
			var focused uintptr
			if axCopyAttributeValue(appElem, kAXFocusedUIElement, &focused) == 0 && focused != 0 {
				addUnique(focused)
			}
		}
	}

	// Walk up AXParent from focused elements to locate enclosing AXWebAreas.
	if webAreaCount < maxWebAreas && kAXParent != 0 && cfRetain != nil {
		seeds := append([]uintptr(nil), out...)
		for _, seed := range seeds {
			cur := cfRetain(seed)
			for range 24 {
				var parent uintptr
				if axCopyAttributeValue(cur, kAXParent, &parent) != 0 || parent == 0 {
					break
				}
				cfRelease(cur)
				cur = parent
				if cfGetTypeID(cur) != axUIElementGetTypeID() {
					break
				}
				axSetMessagingTimeout(cur, 0.25)
				if axStringAttr(cur, kAXRole) == "AXWebArea" {
					addUnique(cfRetain(cur))
					break
				}
			}
			cfRelease(cur)
			if webAreaCount >= maxWebAreas {
				break
			}
		}
	}

	// Locate up to maxWebAreas AXWebArea nodes inside the focused/main/first
	// window via bounded BFS over container roles so side panels or toolbars do
	// not hide the active content AXWebArea.
	if webAreaCount < maxWebAreas && appElem != 0 && kAXFocusedWindow != 0 && kAXChildren != 0 &&
		cfRetain != nil && cfArrayGetTypeID != nil && cfArrayGetCount != nil && cfArrayGetValueAtIndex != nil {
		var winElem uintptr
		if axCopyAttributeValue(appElem, kAXFocusedWindow, &winElem) != 0 {
			winElem = 0
		}
		if winElem == 0 && kAXMainWindow != 0 {
			if axCopyAttributeValue(appElem, kAXMainWindow, &winElem) != 0 {
				winElem = 0
			}
		}
		if winElem == 0 && kAXWindows != 0 {
			var wins uintptr
			if axCopyAttributeValue(appElem, kAXWindows, &wins) == 0 && wins != 0 {
				if cfGetTypeID(wins) == cfArrayGetTypeID() && cfArrayGetCount(wins) > 0 {
					if first := cfArrayGetValueAtIndex(wins, 0); first != 0 && cfGetTypeID(first) == axUIElementGetTypeID() {
						winElem = cfRetain(first)
					}
				}
				cfRelease(wins)
			}
		}
		if winElem != 0 {
			if cfGetTypeID(winElem) == axUIElementGetTypeID() {
				type node struct {
					elem  uintptr
					depth int
				}
				queue := []node{{elem: winElem, depth: 0}}
				visited := 0
				for len(queue) > 0 && visited < 80 && webAreaCount < maxWebAreas {
					cur := queue[0]
					queue = queue[1:]
					visited++
					axSetMessagingTimeout(cur.elem, 0.2)
					role := axStringAttr(cur.elem, kAXRole)
					if role == "AXWebArea" {
						addUnique(cur.elem)
						continue
					}
					if cur.depth < 7 && axIsContainerRole(role) {
						var arr uintptr
						if axCopyAttributeValue(cur.elem, kAXChildren, &arr) == 0 && arr != 0 {
							if cfGetTypeID(arr) == cfArrayGetTypeID() {
								n := cfArrayGetCount(arr)
								if n > 32 {
									n = 32
								}
								for i := range n {
									child := cfArrayGetValueAtIndex(arr, i)
									if child != 0 && cfGetTypeID(child) == axUIElementGetTypeID() {
										queue = append(queue, node{elem: cfRetain(child), depth: cur.depth + 1})
									}
								}
							}
							cfRelease(arr)
						}
					}
					cfRelease(cur.elem)
				}
				for _, rem := range queue {
					cfRelease(rem.elem)
				}
			} else {
				cfRelease(winElem)
			}
		}
	}

	return out
}

type axSelectionSnapshot struct {
	text            string
	preferClipboard bool
	rangeKey        string
	startRect       cgRect
	endRect         cgRect
	fullRect        cgRect
	windowRect      cgRect
	hasStart        bool
	hasEnd          bool
	hasFull         bool
	hasWindow       bool
}

type touchAnchorCache struct {
	point    mygo.Point
	hasPoint bool
	initSnap axSelectionSnapshot
	hasInit  bool
	text     string
	atNano   int64
}

var (
	lastTouchAnchorMu sync.Mutex
	lastTouchAnchor   touchAnchorCache
)

func setLastTouchAnchor(c touchAnchorCache) {
	lastTouchAnchorMu.Lock()
	lastTouchAnchor = c
	lastTouchAnchorMu.Unlock()
}

func getLastTouchAnchor() touchAnchorCache {
	lastTouchAnchorMu.Lock()
	c := lastTouchAnchor
	lastTouchAnchorMu.Unlock()
	return c
}

func axFiniteRect(r cgRect) bool {
	return !math.IsNaN(r.Origin.X) && !math.IsInf(r.Origin.X, 0) &&
		!math.IsNaN(r.Origin.Y) && !math.IsInf(r.Origin.Y, 0) &&
		!math.IsNaN(r.Size.Width) && !math.IsInf(r.Size.Width, 0) &&
		!math.IsNaN(r.Size.Height) && !math.IsInf(r.Size.Height, 0)
}

func axValidEndpointRect(r cgRect) bool {
	return axFiniteRect(r) &&
		r.Size.Height > 0 &&
		r.Size.Width >= 0 &&
		!(r.Origin.X == 0 && r.Origin.Y == 0 && r.Size.Width == 0)
}

func axValidBoxRect(r cgRect) bool {
	return axFiniteRect(r) &&
		r.Size.Width >= 0 &&
		r.Size.Height >= 0 &&
		(r.Size.Width > 0 || r.Size.Height > 0) &&
		!(r.Origin.X == 0 && r.Origin.Y == 0 && r.Size.Width == 0 && r.Size.Height == 0)
}

func axMarkerFingerprint(marker uintptr) (uint64, bool) {
	if marker == 0 || axTextMarkerGetBytePtr == nil || axTextMarkerGetLength == nil {
		return 0, false
	}
	n := axTextMarkerGetLength(marker)
	if n <= 0 || n > 4096 {
		return 0, false
	}
	ptr := axTextMarkerGetBytePtr(marker)
	if ptr == nil {
		return 0, false
	}
	h := fnv.New64a()
	_, _ = h.Write(unsafe.Slice((*byte)(ptr), n))
	return h.Sum64(), true
}

func cgRectIntersectsWindow(r, win cgRect) bool {
	const margin = 24.0
	return r.Origin.X <= win.Origin.X+win.Size.Width+margin &&
		r.Origin.X+r.Size.Width >= win.Origin.X-margin &&
		r.Origin.Y <= win.Origin.Y+win.Size.Height+margin &&
		r.Origin.Y+r.Size.Height >= win.Origin.Y-margin
}

func axFocusedWindowRect(frontPID int32) (cgRect, bool) {
	if frontPID <= 0 || frontPID == int32(os.Getpid()) || axCreateApplication == nil || axValueGetValue == nil ||
		kAXPosition == 0 || kAXSize == 0 {
		return cgRect{}, false
	}
	appElem := axCreateApplication(frontPID)
	if appElem == 0 {
		return cgRect{}, false
	}
	defer cfRelease(appElem)
	axSetMessagingTimeout(appElem, 0.2)
	var winElem uintptr
	if kAXFocusedWindow != 0 && axCopyAttributeValue(appElem, kAXFocusedWindow, &winElem) != 0 {
		winElem = 0
	}
	if winElem == 0 && kAXMainWindow != 0 {
		if axCopyAttributeValue(appElem, kAXMainWindow, &winElem) != 0 {
			winElem = 0
		}
	}
	if winElem == 0 {
		return cgRect{}, false
	}
	defer cfRelease(winElem)
	if cfGetTypeID(winElem) != axUIElementGetTypeID() {
		return cgRect{}, false
	}
	axSetMessagingTimeout(winElem, 0.2)
	var posVal, sizeVal uintptr
	if axCopyAttributeValue(winElem, kAXPosition, &posVal) != 0 || posVal == 0 {
		return cgRect{}, false
	}
	defer cfRelease(posVal)
	if axCopyAttributeValue(winElem, kAXSize, &sizeVal) != 0 || sizeVal == 0 {
		return cgRect{}, false
	}
	defer cfRelease(sizeVal)
	const (
		kAXValueCGPointType int32 = 1
		kAXValueCGSizeType  int32 = 2
	)
	var pos cgPoint
	var sz cgSize
	if !axValueGetValue(posVal, kAXValueCGPointType, unsafe.Pointer(&pos)) ||
		!axValueGetValue(sizeVal, kAXValueCGSizeType, unsafe.Pointer(&sz)) ||
		sz.Width <= 0 || sz.Height <= 0 {
		return cgRect{}, false
	}
	rect := cgRect{Origin: pos, Size: sz}
	if !axFiniteRect(rect) {
		return cgRect{}, false
	}
	return rect, true
}

func axSelectionEndpoints(elem uintptr, allowBoxFallback bool) (startRect, endRect, fullRect cgRect, hasStart, hasEnd, hasFull bool, rangeKey string) {
	if axValueGetValue == nil {
		return cgRect{}, cgRect{}, cgRect{}, false, false, false, ""
	}
	const (
		kAXValueCGPointType int32 = 1
		kAXValueCGSizeType  int32 = 2
		kAXValueCGRectType  int32 = 3
		kAXValueCFRangeType int32 = 4
	)

	queryRectForParam := func(boundsAttr, param uintptr, endpoint bool) (cgRect, bool) {
		if axCopyParameterizedAttributeValue == nil || boundsAttr == 0 || param == 0 {
			return cgRect{}, false
		}
		var boundsVal uintptr
		if axCopyParameterizedAttributeValue(elem, boundsAttr, param, &boundsVal) != 0 || boundsVal == 0 {
			return cgRect{}, false
		}
		defer cfRelease(boundsVal)
		var rect cgRect
		if !axValueGetValue(boundsVal, kAXValueCGRectType, unsafe.Pointer(&rect)) {
			return cgRect{}, false
		}
		if endpoint {
			return rect, axValidEndpointRect(rect)
		}
		return rect, axValidBoxRect(rect)
	}

	// Path A: CFRange-based selections (native AppKit text controls & some editors).
	if axCopyParameterizedAttributeValue != nil && kAXSelectedTextRange != 0 && kAXBoundsForRange != 0 {
		var rangeVal uintptr
		if axCopyAttributeValue(elem, kAXSelectedTextRange, &rangeVal) == 0 && rangeVal != 0 {
			var r cfRange
			if axValueGetValue(rangeVal, kAXValueCFRangeType, unsafe.Pointer(&r)) && r.Length > 0 {
				rangeKey = fmt.Sprintf("r:%d:%d", r.Location, r.Length)
				if fr, ok := queryRectForParam(kAXBoundsForRange, rangeVal, false); ok {
					fullRect, hasFull = fr, true
				}
				if axValueCreate != nil {
					sr := cfRange{Location: r.Location, Length: 1}
					if sv := axValueCreate(kAXValueCFRangeType, unsafe.Pointer(&sr)); sv != 0 {
						if rect, ok := queryRectForParam(kAXBoundsForRange, sv, true); ok {
							startRect, hasStart = rect, true
						}
						cfRelease(sv)
					}
					if r.Length == 1 && hasStart {
						endRect, hasEnd = startRect, true
					} else {
						er := cfRange{Location: r.Location + r.Length - 1, Length: 1}
						if ev := axValueCreate(kAXValueCFRangeType, unsafe.Pointer(&er)); ev != 0 {
							if rect, ok := queryRectForParam(kAXBoundsForRange, ev, true); ok {
								endRect, hasEnd = rect, true
							}
							cfRelease(ev)
						}
					}
				}
			}
			cfRelease(rangeVal)
		}
	}

	// Path B: TextMarkerRange-based selections (Chromium, WebKit, Electron).
	if (!hasStart || !hasEnd) && axCopyParameterizedAttributeValue != nil && kAXSelectedTextMarkerRange != 0 && kAXBoundsForTextMarkerRange != 0 {
		var markerRange uintptr
		if axCopyAttributeValue(elem, kAXSelectedTextMarkerRange, &markerRange) == 0 && markerRange != 0 {
			var startM, endM uintptr
			collapsed := false
			if axTextMarkerRangeCopyStartMarker != nil && axTextMarkerRangeCopyEndMarker != nil {
				startM = axTextMarkerRangeCopyStartMarker(markerRange)
				endM = axTextMarkerRangeCopyEndMarker(markerRange)
				if startM != 0 && endM != 0 && cfEqual != nil && cfEqual(startM, endM) {
					collapsed = true
				}
			}
			if !collapsed {
				if rangeKey == "" && startM != 0 && endM != 0 {
					if hs, okS := axMarkerFingerprint(startM); okS {
						if he, okE := axMarkerFingerprint(endM); okE {
							rangeKey = fmt.Sprintf("m:%016x:%016x", hs, he)
						}
					}
				}
				if !hasFull {
					if fr, ok := queryRectForParam(kAXBoundsForTextMarkerRange, markerRange, false); ok {
						fullRect, hasFull = fr, true
					}
				}
				if startM != 0 && endM != 0 && axTextMarkerRangeCreate != nil {
					boundsForPair := func(a, b uintptr) (cgRect, bool) {
						sub := axTextMarkerRangeCreate(0, a, b)
						if sub == 0 {
							return cgRect{}, false
						}
						defer cfRelease(sub)
						return queryRectForParam(kAXBoundsForTextMarkerRange, sub, true)
					}
					neighborRect := func(marker uintptr, prev bool) (cgRect, bool) {
						attr := kAXNextTextMarkerForTextMarker
						if prev {
							attr = kAXPreviousTextMarkerForTextMarker
						}
						if attr == 0 {
							return cgRect{}, false
						}
						var nb uintptr
						if axCopyParameterizedAttributeValue(elem, attr, marker, &nb) != 0 || nb == 0 {
							return cgRect{}, false
						}
						defer cfRelease(nb)
						if prev {
							return boundsForPair(nb, marker)
						}
						return boundsForPair(marker, nb)
					}
					markerEndpointRect := func(marker uintptr, preferPrev bool) (cgRect, bool) {
						var fallback cgRect
						hasFallback := false
						if rect, ok := neighborRect(marker, preferPrev); ok {
							if rect.Size.Width <= 160 {
								return rect, true
							}
							fallback, hasFallback = rect, true
						}
						if rect, ok := boundsForPair(marker, marker); ok && rect.Size.Width <= 160 {
							return rect, true
						}
						if rect, ok := neighborRect(marker, !preferPrev); ok {
							if rect.Size.Width <= 160 {
								return rect, true
							}
							if !hasFallback {
								fallback, hasFallback = rect, true
							}
						}
						return fallback, hasFallback
					}
					if !hasStart {
						if rect, ok := markerEndpointRect(startM, false); ok {
							startRect, hasStart = rect, true
						}
					}
					if !hasEnd {
						if rect, ok := markerEndpointRect(endM, true); ok {
							endRect, hasEnd = rect, true
						}
					}
				}
			}
			if startM != 0 {
				cfRelease(startM)
			}
			if endM != 0 {
				cfRelease(endM)
			}
			cfRelease(markerRange)
		}
	}

	// Path C: Compact non-container control fallback (e.g. single-line custom input).
	if !hasStart && !hasEnd && !hasFull && allowBoxFallback && kAXPosition != 0 && kAXSize != 0 {
		role := axStringAttr(elem, kAXRole)
		if role != "AXWebArea" && role != "AXWindow" && role != "AXGroup" && role != "AXScrollArea" {
			var posVal, sizeVal uintptr
			if axCopyAttributeValue(elem, kAXPosition, &posVal) == 0 && posVal != 0 {
				defer cfRelease(posVal)
				if axCopyAttributeValue(elem, kAXSize, &sizeVal) == 0 && sizeVal != 0 {
					defer cfRelease(sizeVal)
					var pos cgPoint
					var sz cgSize
					if axValueGetValue(posVal, kAXValueCGPointType, unsafe.Pointer(&pos)) &&
						axValueGetValue(sizeVal, kAXValueCGSizeType, unsafe.Pointer(&sz)) &&
						sz.Width > 0 && sz.Height > 0 && sz.Height <= 120 {
						fullRect = cgRect{Origin: pos, Size: sz}
						hasFull = true
					}
				}
			}
		}
	}
	return startRect, endRect, fullRect, hasStart, hasEnd, hasFull, rangeKey
}

func (d macDesktop) currentSelectionSnapshot() (snap axSelectionSnapshot, sawReadable bool, err error) {
	if err := loadMac(); err != nil {
		return axSelectionSnapshot{}, false, err
	}
	if !axIsProcessTrusted() {
		return axSelectionSnapshot{}, false, errSelectionUnavailable
	}
	_, frontPID := d.frontmostAppWithPID()
	candidates := axSelectionCandidates(frontPID)
	defer releaseAXElements(candidates)
	if len(candidates) == 0 {
		return axSelectionSnapshot{}, false, errSelectionUnavailable
	}
	winRect, hasWin := axFocusedWindowRect(frontPID)
	filterViewport := func(s *axSelectionSnapshot) {
		if !hasWin {
			return
		}
		s.windowRect = winRect
		s.hasWindow = true
		if s.hasStart && !cgRectIntersectsWindow(s.startRect, winRect) {
			s.hasStart = false
		}
		if s.hasEnd && !cgRectIntersectsWindow(s.endRect, winRect) {
			s.hasEnd = false
		}
		if s.hasFull && !cgRectIntersectsWindow(s.fullRect, winRect) {
			s.hasFull = false
		}
	}
	var firstSelected uintptr
	var firstTrimmed string
	for _, elem := range candidates {
		s, ok := axReadSelectedString(elem)
		if !ok {
			continue
		}
		sawReadable = true
		trimmed := strings.TrimSpace(s)
		if trimmed == "" {
			continue
		}
		if firstSelected == 0 {
			firstSelected = elem
			firstTrimmed = trimmed
			snap.text = s
			snap.preferClipboard = axShouldPreferClipboard(elem, axStringAttr(elem, kAXRole))
		} else if trimmed != firstTrimmed {
			continue
		}
		sr, er, fr, hs, he, hf, rk := axSelectionEndpoints(elem, false)
		if snap.rangeKey == "" && rk != "" {
			snap.rangeKey = rk
		}
		if hs || he || hf {
			snap.startRect, snap.endRect, snap.fullRect = sr, er, fr
			snap.hasStart, snap.hasEnd, snap.hasFull = hs, he, hf
			filterViewport(&snap)
			return snap, true, nil
		}
	}
	if firstSelected != 0 {
		sr, er, fr, hs, he, hf, rk := axSelectionEndpoints(firstSelected, true)
		if snap.rangeKey == "" && rk != "" {
			snap.rangeKey = rk
		}
		snap.startRect, snap.endRect, snap.fullRect = sr, er, fr
		snap.hasStart, snap.hasEnd, snap.hasFull = hs, he, hf
		filterViewport(&snap)
		return snap, true, nil
	}
	if sawReadable {
		return axSelectionSnapshot{}, true, nil
	}
	return axSelectionSnapshot{}, false, errSelectionUnavailable
}

func rectAnchorDist(a, b cgRect) float64 {
	return math.Hypot(a.Origin.X-b.Origin.X, (a.Origin.Y+a.Size.Height)-(b.Origin.Y+b.Size.Height))
}

func computeSelectionAnchor(cur axSelectionSnapshot, init *axSelectionSnapshot) (mygo.Point, bool) {
	if !cur.hasStart && !cur.hasEnd && !cur.hasFull {
		return mygo.Point{}, false
	}
	useStart := false
	if init != nil && cur.hasStart && cur.hasEnd && init.hasStart && init.hasEnd {
		startDelta := rectAnchorDist(cur.startRect, init.startRect)
		endDelta := rectAnchorDist(cur.endRect, init.endRect)
		useStart = endDelta <= 12 && startDelta > 8 && startDelta > endDelta+6
	}
	if useStart && cur.hasStart {
		// showAt adds (+10, +14) and clamps to WorkArea, placing the 30x30
		// badge right above-left of Line 1's start without covering text.
		x := int(math.Round(cur.startRect.Origin.X)) - triggerSize - 6
		y := int(math.Round(cur.startRect.Origin.Y)) - triggerSize - 18
		// Keep the shifted anchor inside the source window's bounds so
		// multi-monitor DisplayNearestPoint does not jump to an adjacent display.
		if cur.hasWindow {
			minX := int(math.Floor(cur.windowRect.Origin.X))
			minY := int(math.Floor(cur.windowRect.Origin.Y))
			if x < minX {
				x = minX
			}
			if y < minY {
				y = minY
			}
		}
		return mygo.Point{X: x, Y: y}, true
	}
	if cur.hasEnd {
		return mygo.Point{
			X: int(math.Round(cur.endRect.Origin.X + cur.endRect.Size.Width)),
			Y: int(math.Round(cur.endRect.Origin.Y + cur.endRect.Size.Height)),
		}, true
	}
	if cur.hasFull {
		return mygo.Point{
			X: int(math.Round(cur.fullRect.Origin.X + cur.fullRect.Size.Width)),
			Y: int(math.Round(cur.fullRect.Origin.Y + cur.fullRect.Size.Height)),
		}, true
	}
	return mygo.Point{
		X: int(math.Round(cur.startRect.Origin.X + cur.startRect.Size.Width)),
		Y: int(math.Round(cur.startRect.Origin.Y + cur.startRect.Size.Height)),
	}, true
}

func axReadSelectedString(elem uintptr) (text string, readable bool) {
	var value uintptr
	if axCopyAttributeValue(elem, kAXSelectedText, &value) == 0 && value != 0 {
		defer cfRelease(value)
		if cfGetTypeID(value) == cfStringGetTypeID() {
			withPool(func() { text = normalizeLineBreaks(goString(objc.ID(value))) })
			return text, true
		}
	}
	if axCopyParameterizedAttributeValue != nil && kAXSelectedTextMarkerRange != 0 && kAXStringForTextMarkerRange != 0 {
		var markerRange uintptr
		if axCopyAttributeValue(elem, kAXSelectedTextMarkerRange, &markerRange) == 0 && markerRange != 0 {
			defer cfRelease(markerRange)
			var strVal uintptr
			if axCopyParameterizedAttributeValue(elem, kAXStringForTextMarkerRange, markerRange, &strVal) == 0 && strVal != 0 {
				defer cfRelease(strVal)
				if cfGetTypeID(strVal) == cfStringGetTypeID() {
					withPool(func() { text = normalizeLineBreaks(goString(objc.ID(strVal))) })
					return text, true
				}
			}
		}
	}
	return "", false
}

func (d macDesktop) selectedTextDetail() (text string, preferClipboard bool, err error) {
	if err := loadMac(); err != nil {
		return "", false, err
	}
	if !axIsProcessTrusted() {
		return "", false, errSelectionUnavailable
	}
	_, frontPID := d.frontmostAppWithPID()
	candidates := axSelectionCandidates(frontPID)
	defer releaseAXElements(candidates)
	if len(candidates) == 0 {
		return "", false, errSelectionUnavailable
	}
	sawReadable := false
	for _, elem := range candidates {
		s, ok := axReadSelectedString(elem)
		if !ok {
			continue
		}
		sawReadable = true
		if strings.TrimSpace(s) != "" {
			role := axStringAttr(elem, kAXRole)
			return s, axShouldPreferClipboard(elem, role), nil
		}
	}
	if sawReadable {
		return "", false, nil
	}
	return "", false, errSelectionUnavailable
}

func (d macDesktop) selectedText() (text string, err error) {
	text, _, err = d.selectedTextDetail()
	return text, err
}

func (d macDesktop) selectionAnchorPoint() (mygo.Point, bool) {
	snap, _, err := d.currentSelectionSnapshot()
	cached := getLastTouchAnchor()
	nowNano := time.Now().UnixNano()
	fresh3s := cached.atNano > 0 && nowNano-cached.atNano < int64(3*time.Second)
	fresh2s := cached.atNano > 0 && nowNano-cached.atNano < int64(2*time.Second)

	trimmed := strings.TrimSpace(snap.text)
	if err == nil && trimmed != "" {
		var initPtr *axSelectionSnapshot
		if fresh3s && cached.hasInit {
			initSnap := cached.initSnap
			initPtr = &initSnap
		}
		if pt, ok := computeSelectionAnchor(snap, initPtr); ok {
			return pt, true
		}
	}
	if fresh2s && cached.hasPoint && (err != nil || trimmed == "" || trimmed == cached.text) {
		return cached.point, true
	}
	return mygo.Point{}, false
}

const (
	cgEventSourceStatePrivate         int32  = -1
	cgEventSourceStateCombinedSession int32  = 0
	cgEventSourceStateHIDSystem       int32  = 1
	cgHIDEventTap                     uint32 = 0
	cgSessionEventTap                 uint32 = 1
	cgEventFlagMaskCommand            uint64 = 1 << 20
	macVKCommand                      uint16 = 0x37
)

func macGlobalCommandFlagStates() (hidCmd, combinedCmd bool) {
	if loadMac() != nil || cgEventSourceFlagsState == nil {
		return false, false
	}
	hid := cgEventSourceFlagsState(cgEventSourceStateHIDSystem)
	comb := cgEventSourceFlagsState(cgEventSourceStateCombinedSession)
	return (hid & cgEventFlagMaskCommand) != 0, (comb & cgEventFlagMaskCommand) != 0
}

func clearStuckCommandFlagIfNeeded(src uintptr, preHIDCmd, _ bool) {
	if cgEventSourceFlagsState == nil || cgEventCreateKeyboard == nil {
		return
	}
	postHID := cgEventSourceFlagsState(cgEventSourceStateHIDSystem)
	postComb := cgEventSourceFlagsState(cgEventSourceStateCombinedSession)
	hidHeld := (postHID & cgEventFlagMaskCommand) != 0
	combHeld := (postComb & cgEventFlagMaskCommand) != 0
	if (!hidHeld && !combHeld) || (preHIDCmd && hidHeld) {
		return
	}
	ownSrc := false
	if src == 0 && cgEventSourceCreate != nil {
		src = cgEventSourceCreate(cgEventSourceStatePrivate)
		ownSrc = src != 0
	}
	if ownSrc {
		defer cfRelease(src)
	}
	if src == 0 {
		return
	}
	cmdUp := cgEventCreateKeyboard(src, macVKCommand, false)
	if cmdUp == 0 {
		return
	}
	defer cfRelease(cmdUp)
	cleanFlags := postHID &^ cgEventFlagMaskCommand
	cgEventSetFlags(cmdUp, cleanFlags)
	cgEventPost(cgSessionEventTap, cmdUp)
	if !preHIDCmd && (cgEventSourceFlagsState(cgEventSourceStateHIDSystem)&cgEventFlagMaskCommand) != 0 {
		cgEventPost(cgHIDEventTap, cmdUp)
	}
}

func (macDesktop) press(code uint16) error {
	if err := loadMac(); err != nil {
		return err
	}
	preHIDCmd, preCombCmd := macGlobalCommandFlagStates()
	src := cgEventSourceCreate(cgEventSourceStatePrivate)
	if src == 0 {
		return errors.New("CGEventSourceCreate failed")
	}
	defer cfRelease(src)

	downEv := cgEventCreateKeyboard(src, code, true)
	if downEv == 0 {
		return errors.New("CGEventCreateKeyboardEvent failed")
	}
	// Only Command on keyDown: ignore any physical Option still held from
	// triggering Myaoi's global shortcut (e.g. ⌥M). Post to kCGSessionEventTap
	// instead of kCGHIDEventTap so synthetic events bypass IOHIDPostEvent and
	// never latch global HID modifier flags on keyboardless touch devices.
	cgEventSetFlags(downEv, cgEventFlagMaskCommand)
	cgEventPost(cgSessionEventTap, downEv)
	cfRelease(downEv)

	time.Sleep(4 * time.Millisecond)

	upEv := cgEventCreateKeyboard(src, code, false)
	if upEv == 0 {
		clearStuckCommandFlagIfNeeded(src, preHIDCmd, preCombCmd)
		return errors.New("CGEventCreateKeyboardEvent failed")
	}
	curHIDCmd, _ := macGlobalCommandFlagStates()
	var upFlags uint64
	if preHIDCmd && curHIDCmd {
		upFlags = cgEventFlagMaskCommand
	}
	cgEventSetFlags(upEv, upFlags)
	cgEventPost(cgSessionEventTap, upEv)
	cfRelease(upEv)

	clearStuckCommandFlagIfNeeded(src, preHIDCmd, preCombCmd)
	return nil
}

func axBoolAttr(elem, attr uintptr) (bool, bool) {
	if cfBooleanGetTypeID == nil || cfBooleanGetValue == nil || attr == 0 {
		return false, false
	}
	var val uintptr
	if axCopyAttributeValue(elem, attr, &val) != 0 || val == 0 {
		return false, false
	}
	defer cfRelease(val)
	if cfGetTypeID(val) != cfBooleanGetTypeID() {
		return false, false
	}
	return cfBooleanGetValue(val), true
}

func axInt64Attr(elem, attr uintptr) (int64, bool) {
	if cfNumberGetTypeID == nil || cfNumberGetValue == nil || attr == 0 {
		return 0, false
	}
	var val uintptr
	if axCopyAttributeValue(elem, attr, &val) != 0 || val == 0 {
		return 0, false
	}
	defer cfRelease(val)
	if cfGetTypeID(val) != cfNumberGetTypeID() {
		return 0, false
	}
	const kCFNumberSInt64Type = 4
	var out int64
	if !cfNumberGetValue(val, kCFNumberSInt64Type, unsafe.Pointer(&out)) {
		return 0, false
	}
	return out, true
}

// axMenuItemMatchesPlainCmd reports whether an AXMenuItem represents a plain
// Command+<wantChar> shortcut (kAXMenuItemModifierNone == 0, no Shift/Option/
// Control/NoCommand, no virtual key override) and is currently enabled.
func axMenuItemMatchesPlainCmd(cmdChar string, mods int64, hasMods bool, vk int64, hasVK bool, enabled bool, wantChar string) bool {
	return enabled && strings.EqualFold(cmdChar, wantChar) && hasMods && mods == 0 && (!hasVK || vk == 0)
}

func axFindPlainCmdMenuItem(frontPID int32, wantChar string) uintptr {
	if frontPID <= 0 || frontPID == int32(os.Getpid()) || !axIsProcessTrusted() ||
		axCreateApplication == nil || axPerformAction == nil || cfRetain == nil ||
		cfArrayGetTypeID == nil || cfArrayGetCount == nil || cfArrayGetValueAtIndex == nil ||
		kAXMenuBar == 0 || kAXChildren == 0 || kAXPressAction == 0 {
		return 0
	}
	appElem := axCreateApplication(frontPID)
	if appElem == 0 {
		return 0
	}
	defer cfRelease(appElem)
	axSetMessagingTimeout(appElem, 0.2)

	var barElem uintptr
	if axCopyAttributeValue(appElem, kAXMenuBar, &barElem) != 0 || barElem == 0 {
		return 0
	}
	defer cfRelease(barElem)
	if cfGetTypeID(barElem) != axUIElementGetTypeID() {
		return 0
	}
	axSetMessagingTimeout(barElem, 0.2)

	var topArr uintptr
	if axCopyAttributeValue(barElem, kAXChildren, &topArr) != 0 || topArr == 0 {
		return 0
	}
	defer cfRelease(topArr)
	if cfGetTypeID(topArr) != cfArrayGetTypeID() {
		return 0
	}
	topCount := min(cfArrayGetCount(topArr), 12)
	if topCount <= 1 {
		return 0
	}

	// Probe index 3 (standard macOS Edit menu) first, then remaining menus
	// skipping index 0 (the Apple menu).
	order := make([]int, 0, topCount-1)
	if topCount > 3 {
		order = append(order, 3)
	}
	for i := 1; i < topCount; i++ {
		if i != 3 {
			order = append(order, i)
		}
	}

	searchTopItem := func(topItem uintptr) uintptr {
		if topItem == 0 || cfGetTypeID(topItem) != axUIElementGetTypeID() {
			return 0
		}
		var subArr uintptr
		if axCopyAttributeValue(topItem, kAXChildren, &subArr) != 0 || subArr == 0 {
			return 0
		}
		defer cfRelease(subArr)
		if cfGetTypeID(subArr) != cfArrayGetTypeID() || cfArrayGetCount(subArr) == 0 {
			return 0
		}
		menu := cfArrayGetValueAtIndex(subArr, 0)
		if menu == 0 || cfGetTypeID(menu) != axUIElementGetTypeID() {
			return 0
		}
		var itemsArr uintptr
		if axCopyAttributeValue(menu, kAXChildren, &itemsArr) != 0 || itemsArr == 0 {
			return 0
		}
		defer cfRelease(itemsArr)
		if cfGetTypeID(itemsArr) != cfArrayGetTypeID() {
			return 0
		}
		n := min(cfArrayGetCount(itemsArr), 40)
		for i := range n {
			it := cfArrayGetValueAtIndex(itemsArr, i)
			if it == 0 || cfGetTypeID(it) != axUIElementGetTypeID() {
				continue
			}
			ch := axStringAttr(it, kAXMenuItemCmdChar)
			if !strings.EqualFold(ch, wantChar) {
				continue
			}
			mods, hasMods := axInt64Attr(it, kAXMenuItemCmdModifiers)
			vk, hasVK := axInt64Attr(it, kAXMenuItemCmdVirtualKey)
			enabled, hasEn := axBoolAttr(it, kAXEnabled)
			if axMenuItemMatchesPlainCmd(ch, mods, hasMods, vk, hasVK, hasEn && enabled, wantChar) {
				return cfRetain(it)
			}
		}
		return 0
	}

	for _, idx := range order {
		if found := searchTopItem(cfArrayGetValueAtIndex(topArr, idx)); found != 0 {
			return found
		}
	}
	return 0
}

// tryMenuBarCopy triggers the frontmost application's Edit -> Copy menu item
// via Accessibility without synthesizing any keyboard events, returning true
// once NSPasteboard's changeCount advances.
func (d macDesktop) tryMenuBarCopy(frontPID int32) bool {
	item := axFindPlainCmdMenuItem(frontPID, "C")
	if item == 0 {
		return false
	}
	defer cfRelease(item)
	axSetMessagingTimeout(item, 0.2)
	before, hasCount := d.clipboardChangeCount()
	if axPerformAction(item, kAXPressAction) != 0 {
		return false
	}
	if !hasCount {
		return true
	}
	for range 12 {
		time.Sleep(5 * time.Millisecond)
		if cur, ok := d.clipboardChangeCount(); ok && cur != before {
			return true
		}
	}
	return false
}

func runMainSync(fn func()) bool {
	if pthreadMainNP != nil && pthreadMainNP() == 1 {
		fn()
		return true
	}
	ran := false
	mygo.RunOnMain(func() {
		ran = true
		fn()
	})
	return ran
}

func (d macDesktop) prepareExternalShortcutTarget() (int32, error) {
	if err := loadMac(); err != nil {
		return 0, err
	}
	frontApp, frontPID := d.frontmostAppWithPID()
	if ownApp(frontApp) {
		return 0, errSelectionUnavailable
	}
	var hadOwnFocus bool
	if !runMainSync(func() {
		withPool(func() {
			nsApp := class("NSApplication").Send(sel("sharedApplication"))
			if nsApp == 0 {
				return
			}
			keyWin := nsApp.Send(sel("keyWindow"))
			active := objc.Send[bool](nsApp, sel("isActive"))
			if keyWin == 0 && !active {
				return
			}
			hadOwnFocus = true
			if keyWin != 0 {
				keyWin.Send(sel("resignKeyWindow"))
			}
			if active {
				nsApp.Send(sel("deactivate"))
			}
			if ws := class("NSWorkspace").Send(sel("sharedWorkspace")); ws != 0 {
				if front := ws.Send(sel("frontmostApplication")); front != 0 {
					info := appInfo{
						ID:   goString(front.Send(sel("bundleIdentifier"))),
						Name: goString(front.Send(sel("localizedName"))),
					}
					if !ownApp(info) {
						const nsApplicationActivateIgnoringOtherApps = uint(1 << 1)
						front.Send(sel("activateWithOptions:"), nsApplicationActivateIgnoringOtherApps)
					}
				}
			}
		})
	}) {
		return 0, errSelectionUnavailable
	}
	if hadOwnFocus {
		time.Sleep(45 * time.Millisecond)
		frontApp, frontPID = d.frontmostAppWithPID()
		if ownApp(frontApp) {
			return 0, errSelectionUnavailable
		}
		var stillKey bool
		if !runMainSync(func() {
			withPool(func() {
				if nsApp := class("NSApplication").Send(sel("sharedApplication")); nsApp != 0 {
					stillKey = nsApp.Send(sel("keyWindow")) != 0
				}
			})
		}) || stillKey {
			return 0, errSelectionUnavailable
		}
	}
	return frontPID, nil
}

func (d macDesktop) pressCopy() error {
	frontPID, err := d.prepareExternalShortcutTarget()
	if err != nil {
		return err
	}
	if d.tryMenuBarCopy(frontPID) {
		return nil
	}
	return d.press(8)
}

func (d macDesktop) pressPaste() error {
	if _, err := d.prepareExternalShortcutTarget(); err != nil {
		return err
	}
	return d.press(9)
}

func (macDesktop) frontmostAppWithPID() (a appInfo, pid int32) {
	if loadMac() != nil {
		return a, 0
	}
	withPool(func() {
		app := class("NSWorkspace").Send(sel("sharedWorkspace")).Send(sel("frontmostApplication"))
		if app != 0 {
			a = appInfo{ID: goString(app.Send(sel("bundleIdentifier"))), Name: goString(app.Send(sel("localizedName")))}
			pid = objc.Send[int32](app, sel("processIdentifier"))
		}
	})
	return a, pid
}

func (d macDesktop) frontmostApp() appInfo {
	a, _ := d.frontmostAppWithPID()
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
	apply := func() {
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
	}
	if loadMac() == nil && pthreadMainNP != nil && pthreadMainNP() != 0 {
		apply()
	} else {
		mygo.RunOnMain(apply)
	}
	win.SetBounds(bounds)
}

type islandShapeEntry struct {
	rects []mygo.Rectangle
	winH  float64
}

var (
	islandShapeMu      sync.RWMutex
	islandEventShapes  = map[objc.ID]islandShapeEntry{}
	islandPanelClsMu   sync.Mutex
	islandPanelClasses = map[objc.Class]objc.Class{}
	islandPanelIsSub   = map[objc.Class]bool{}
)

// buildIslandCGPath builds a +1 retained mutable CGPath from top-left DIP
// rectangles converted into AppKit bottom-left window coordinates. Scalar
// CGPath calls avoid passing 32-byte CGRect structs by value across purego.
func buildIslandCGPath(winH float64, rects []mygo.Rectangle) uintptr {
	if cgPathCreateMutable == nil || cgPathMoveToPoint == nil || cgPathAddLineToPoint == nil || cgPathCloseSubpath == nil {
		return 0
	}
	p := cgPathCreateMutable()
	if p == 0 {
		return 0
	}
	for _, r := range rects {
		if r.Width <= 0 || r.Height <= 0 {
			continue
		}
		x0 := float64(r.X)
		y0 := winH - float64(r.Y) - float64(r.Height)
		x1 := x0 + float64(r.Width)
		y1 := y0 + float64(r.Height)
		cgPathMoveToPoint(p, 0, x0, y0)
		cgPathAddLineToPoint(p, 0, x1, y0)
		cgPathAddLineToPoint(p, 0, x1, y1)
		cgPathAddLineToPoint(p, 0, x0, y1)
		cgPathCloseSubpath(p)
	}
	return p
}

func islandCreateEventShapePath(self objc.ID, _ objc.SEL) uintptr {
	islandShapeMu.RLock()
	entry, ok := islandEventShapes[self]
	islandShapeMu.RUnlock()
	if !ok {
		return 0
	}
	winH := entry.winH
	if msgRect != nil && self != 0 && objc.Send[bool](self, sel("respondsToSelector:"), sel("frame")) {
		if h := msgRect(self, sel("frame")).Size.Height; h > 0 {
			winH = h
		}
	}
	return buildIslandCGPath(winH, entry.rects)
}

func ensureIslandShapedPanel(nsWin objc.ID) bool {
	if nsWin == 0 || objectGetClass == nil || objectSetClass == nil ||
		cgPathCreateMutable == nil || cgPathMoveToPoint == nil || cgPathAddLineToPoint == nil || cgPathCloseSubpath == nil {
		return false
	}
	if !objc.Send[bool](nsWin, sel("respondsToSelector:"), sel("_createEventShapePath")) {
		return false
	}
	islandPanelClsMu.Lock()
	defer islandPanelClsMu.Unlock()
	curCls := objectGetClass(nsWin)
	if curCls == 0 {
		return false
	}
	if islandPanelIsSub[curCls] {
		return true
	}
	subCls, ok := islandPanelClasses[curCls]
	if !ok {
		name := "MyaoiIslandPanel"
		if len(islandPanelClasses) > 0 {
			name = fmt.Sprintf("MyaoiIslandPanel_%d", len(islandPanelClasses))
		}
		subCls = objc.GetClass(name)
		if subCls == 0 {
			var err error
			subCls, err = objc.RegisterClass(
				name,
				curCls,
				nil,
				nil,
				[]objc.MethodDef{
					{Cmd: sel("_createEventShapePath"), Fn: islandCreateEventShapePath},
					{Cmd: sel("_createTouchEventShapePath"), Fn: islandCreateEventShapePath},
				},
			)
			if err != nil || subCls == 0 {
				return false
			}
		}
		islandPanelClasses[curCls] = subCls
		islandPanelIsSub[subCls] = true
	}
	objectSetClass(nsWin, subCls)
	return true
}

func refreshIslandWindowEventShape(nsWin objc.ID) {
	if nsWin == 0 {
		return
	}
	if objc.Send[bool](nsWin, sel("respondsToSelector:"), sel("_setIsEventShapeValid:")) {
		nsWin.Send(sel("_setIsEventShapeValid:"), false)
	}
	const nsWindowStyleMaskFullSizeContentView uint = 1 << 15
	mask := objc.Send[uint](nsWin, sel("styleMask"))
	nsWin.Send(sel("setStyleMask:"), mask^nsWindowStyleMaskFullSizeContentView)
	nsWin.Send(sel("setStyleMask:"), mask)
	nsWin.Send(sel("setHasShadow:"), false)
}

// setDynamicIslandInputRegion clips WindowServer mouse and direct-touch hit
// testing to rects via NSWindow's _createEventShapePath /
// _createTouchEventShapePath instead of toggling ignoresMouseEvents on
// MouseMoved, so direct touchscreen taps hit the Dynamic Island on first
// contact while touches outside the pill still pass through.
func setDynamicIslandInputRegion(win *mygo.Window, rects []mygo.Rectangle) {
	if win == nil || win.IsDestroyed() {
		return
	}
	if loadMac() != nil {
		win.SetInputRegion(rects)
		return
	}
	apply := func() {
		if win.IsDestroyed() {
			if rects == nil {
				islandShapeMu.Lock()
				clear(islandEventShapes)
				islandShapeMu.Unlock()
			}
			return
		}
		h := win.NativeHandle()
		if h == 0 {
			win.SetInputRegion(rects)
			return
		}
		nsWin := objc.ID(h)
		usedShape := false
		withPool(func() {
			if !ensureIslandShapedPanel(nsWin) {
				return
			}
			usedShape = true
			if rects == nil {
				islandShapeMu.Lock()
				_, had := islandEventShapes[nsWin]
				delete(islandEventShapes, nsWin)
				islandShapeMu.Unlock()
				nsWin.Send(sel("setIgnoresMouseEvents:"), false)
				if had {
					refreshIslandWindowEventShape(nsWin)
				}
				return
			}
			winH := 0.0
			if msgRect != nil {
				winH = msgRect(nsWin, sel("frame")).Size.Height
			}
			if len(rects) == 0 {
				islandShapeMu.Lock()
				islandEventShapes[nsWin] = islandShapeEntry{rects: nil, winH: winH}
				islandShapeMu.Unlock()
				nsWin.Send(sel("setIgnoresMouseEvents:"), true)
				refreshIslandWindowEventShape(nsWin)
				return
			}
			cp := append([]mygo.Rectangle(nil), rects...)
			islandShapeMu.Lock()
			prev, ok := islandEventShapes[nsWin]
			unchanged := ok && prev.winH == winH && slices.Equal(prev.rects, cp)
			if !unchanged {
				islandEventShapes[nsWin] = islandShapeEntry{rects: cp, winH: winH}
			}
			islandShapeMu.Unlock()
			if unchanged && !objc.Send[bool](nsWin, sel("ignoresMouseEvents")) {
				return
			}
			nsWin.Send(sel("setIgnoresMouseEvents:"), false)
			refreshIslandWindowEventShape(nsWin)
		})
		if !usedShape {
			win.SetInputRegion(rects)
		}
	}
	if pthreadMainNP != nil && pthreadMainNP() != 0 {
		apply()
		return
	}
	mygo.RunOnMain(apply)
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

// yieldPanelKeyFocus resigns key-window focus from the floating panel,
// deactivates Myaoi when no other Myaoi window owns key focus, and returns
// activation to the frontmost external app (needed on macOS 26 direct-touch
// devices where touching an external app may not trigger panel OnBlur).
func yieldPanelKeyFocus(win *mygo.Window) {
	if win == nil || win.IsDestroyed() || loadMac() != nil {
		return
	}
	doYield := func() {
		withPool(func() {
			nsApp := class("NSApplication").Send(sel("sharedApplication"))
			if nsApp == 0 {
				return
			}
			var nsWin objc.ID
			if !win.IsDestroyed() {
				if h := win.NativeHandle(); h != 0 {
					nsWin = objc.ID(h)
				}
			}
			keyWin := nsApp.Send(sel("keyWindow"))
			if keyWin != 0 && keyWin != nsWin {
				return
			}
			panelIsKey := nsWin != 0 && objc.Send[bool](nsWin, sel("isKeyWindow"))
			active := objc.Send[bool](nsApp, sel("isActive"))
			if !panelIsKey && !active {
				return
			}
			if panelIsKey {
				nsWin.Send(sel("resignKeyWindow"))
			}
			if active {
				nsApp.Send(sel("deactivate"))
			}
			if ws := class("NSWorkspace").Send(sel("sharedWorkspace")); ws != 0 {
				if front := ws.Send(sel("frontmostApplication")); front != 0 {
					info := appInfo{
						ID:   goString(front.Send(sel("bundleIdentifier"))),
						Name: goString(front.Send(sel("localizedName"))),
					}
					if !ownApp(info) {
						const nsApplicationActivateIgnoringOtherApps = uint(1 << 1)
						front.Send(sel("activateWithOptions:"), nsApplicationActivateIgnoringOtherApps)
					}
				}
			}
		})
	}
	if pthreadMainNP != nil && pthreadMainNP() != 0 {
		doYield()
		return
	}
	mygo.RunOnMain(doYield)
}

func raiseDynamicIslandWindow(*mygo.Window) {}

func macVisionSymbologyToCore(sym string) string {
	switch sym {
	case "VNBarcodeSymbologyMicroQR":
		return core.SymbologyMicroQR
	case "VNBarcodeSymbologyAztec":
		return core.SymbologyAztec
	case "VNBarcodeSymbologyDataMatrix":
		return core.SymbologyDataMatrix
	default:
		return core.SymbologyQR
	}
}

// macVision2DSymbologies configures req to scan ONLY 2D matrix codes
// (QR / MicroQR / Aztec / DataMatrix) supported by the running macOS Vision
// runtime, keeping 1D barcodes disabled so desktop stripes never false-trigger.
func macVision2DSymbologies(req objc.ID) {
	if req == 0 {
		return
	}
	wanted := []string{
		"VNBarcodeSymbologyQR",
		"VNBarcodeSymbologyMicroQR",
		"VNBarcodeSymbologyAztec",
		"VNBarcodeSymbologyDataMatrix",
	}
	var supported objc.ID
	if objc.Send[bool](req, sel("respondsToSelector:"), sel("supportedSymbologiesAndReturnError:")) {
		var nsErr objc.ID
		supported = req.Send(sel("supportedSymbologiesAndReturnError:"), unsafe.Pointer(&nsErr))
	} else {
		cls := class("VNDetectBarcodesRequest")
		if cls != 0 && objc.Send[bool](cls, sel("respondsToSelector:"), sel("supportedSymbologies")) {
			supported = cls.Send(sel("supportedSymbologies"))
		}
	}
	picked := make([]objc.ID, 0, len(wanted))
	if supported == 0 {
		// On runtimes that do not expose supported symbologies, only pass the
		// universally available QR symbology (MicroQR requires macOS 12+).
		picked = append(picked, nsString("VNBarcodeSymbologyQR"))
	} else {
		for _, name := range wanted {
			ns := nsString(name)
			if objc.Send[bool](supported, sel("containsObject:"), ns) {
				picked = append(picked, ns)
			}
		}
	}
	if len(picked) > 0 {
		arr := class("NSArray").Send(sel("arrayWithObjects:count:"), unsafe.Pointer(&picked[0]), uint(len(picked)))
		runtime.KeepAlive(picked)
		req.Send(sel("setSymbologies:"), arr)
	}
}

func macExtractVisionBarcodes(barcodeReq objc.ID) []core.Barcode {
	if barcodeReq == 0 {
		return nil
	}
	results := barcodeReq.Send(sel("results"))
	if results == 0 {
		return nil
	}
	n := objc.Send[uint](results, sel("count"))
	if n == 0 {
		return nil
	}
	out := make([]core.Barcode, 0, n)
	for i := range n {
		obs := results.Send(sel("objectAtIndex:"), i)
		if obs == 0 {
			continue
		}
		payload := strings.TrimSpace(goString(obs.Send(sel("payloadStringValue"))))
		if payload == "" {
			continue
		}
		sym := macVisionSymbologyToCore(goString(obs.Send(sel("symbology"))))
		var rect core.BarcodeRect
		if msgRect != nil {
			box := msgRect(obs, sel("boundingBox"))
			rect = core.NormalizeBarcodeRect(core.BarcodeRect{
				X:      box.Origin.X,
				Y:      1.0 - (box.Origin.Y + box.Size.Height),
				Width:  box.Size.Width,
				Height: box.Size.Height,
			})
		}
		out = append(out, core.ClassifyBarcode(sym, payload, rect))
	}
	return dedupeAndSortBarcodes(out)
}

func (macDesktop) detectBarcodes(ctx context.Context, png []byte) (codes []core.Barcode, err error) {
	if len(png) == 0 {
		return nil, nil
	}
	if loadMac() == nil && visionLoaded {
		withPool(func() {
			req := class("VNDetectBarcodesRequest").Send(sel("alloc")).Send(sel("init"))
			if req == 0 {
				return
			}
			defer req.Send(sel("release"))
			macVision2DSymbologies(req)
			data := class("NSData").Send(sel("dataWithBytes:length:"), unsafe.Pointer(&png[0]), uint(len(png)))
			runtime.KeepAlive(png)
			handler := class("VNImageRequestHandler").Send(sel("alloc")).Send(sel("initWithData:options:"), data, class("NSDictionary").Send(sel("dictionary")))
			defer handler.Send(sel("release"))
			var nsErr objc.ID
			if objc.Send[bool](handler, sel("performRequests:error:"), class("NSArray").Send(sel("arrayWithObject:"), req), unsafe.Pointer(&nsErr)) {
				codes = macExtractVisionBarcodes(req)
			}
		})
	}
	if len(codes) == 0 {
		codes, _ = decodeBarcodesPureGo(png)
	}
	if err == nil {
		err = ctx.Err()
	}
	return codes, err
}

func (macDesktop) recognizeRich(ctx context.Context, png []byte) (text string, codes []core.Barcode, err error) {
	if err := loadMac(); err != nil {
		return "", nil, err
	}
	if !visionLoaded || len(png) == 0 {
		return "", nil, errors.ErrUnsupported
	}
	withPool(func() {
		textReq := class("VNRecognizeTextRequest").Send(sel("alloc")).Send(sel("init"))
		if textReq == 0 {
			err = errors.ErrUnsupported
			return
		}
		defer textReq.Send(sel("release"))
		textReq.Send(sel("setRecognitionLevel:"), 0) // accurate
		textReq.Send(sel("setUsesLanguageCorrection:"), true)
		langs := []objc.ID{nsString("zh-Hans"), nsString("zh-Hant"), nsString("en-US"), nsString("ja-JP"), nsString("ko-KR")}
		textReq.Send(sel("setRecognitionLanguages:"), class("NSArray").Send(sel("arrayWithObjects:count:"), unsafe.Pointer(&langs[0]), uint(len(langs))))
		runtime.KeepAlive(langs)

		barcodeReq := class("VNDetectBarcodesRequest").Send(sel("alloc")).Send(sel("init"))
		if barcodeReq != 0 {
			defer barcodeReq.Send(sel("release"))
			macVision2DSymbologies(barcodeReq)
		}

		data := class("NSData").Send(sel("dataWithBytes:length:"), unsafe.Pointer(&png[0]), uint(len(png)))
		runtime.KeepAlive(png)
		handler := class("VNImageRequestHandler").Send(sel("alloc")).Send(sel("initWithData:options:"), data, class("NSDictionary").Send(sel("dictionary")))
		defer handler.Send(sel("release"))

		var reqArr objc.ID
		if barcodeReq != 0 {
			reqs := []objc.ID{textReq, barcodeReq}
			reqArr = class("NSArray").Send(sel("arrayWithObjects:count:"), unsafe.Pointer(&reqs[0]), uint(len(reqs)))
			runtime.KeepAlive(reqs)
		} else {
			reqArr = class("NSArray").Send(sel("arrayWithObject:"), textReq)
		}
		var nsErr objc.ID
		if !objc.Send[bool](handler, sel("performRequests:error:"), reqArr, unsafe.Pointer(&nsErr)) {
			codes, _ = decodeBarcodesPureGo(png)
			err = fmt.Errorf("Vision: %s", goString(nsErr.Send(sel("localizedDescription"))))
			return
		}

		codes = macExtractVisionBarcodes(barcodeReq)
		if len(codes) == 0 {
			codes, _ = decodeBarcodesPureGo(png)
		}

		results := textReq.Send(sel("results"))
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
			ocrLines = filterOCRLinesOutsideBarcodes(ocrLines, codes)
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
	return text, codes, err
}

func (d macDesktop) recognizeText(ctx context.Context, png []byte) (string, error) {
	text, codes, err := d.recognizeRich(ctx, png)
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(text) != "" {
		return text, nil
	}
	return core.JoinBarcodePayloads(codes), nil
}

type objcPoint struct {
	_    structs.HostLayout
	X, Y float64
}

// objcDouble wraps a single float64 in a HostLayout struct because purego's
// NewCallback supports HFA/SSE struct returns (returned in d0 on arm64 and
// xmm0 on amd64, ABI-identical to C double) while rejecting bare float64.
type objcDouble struct {
	_ structs.HostLayout
	V float64
}

type touchScrollEventData struct {
	locInWin      objcPoint
	dx, dy        float64
	phase         int
	momentumPhase int
	timestamp     float64
}

type touchPanState struct {
	mode           touchPanMode
	grabOffsetX    float64
	grabOffsetTop  float64
	lastTr         cgPoint
	locInWin       cgPoint
	momentumGen    uint64
	momentumActive bool
}

type touchScreenBounds struct {
	Frame   cgRect
	Visible cgRect
}

var (
	touchScrollClassOnce    sync.Once
	touchScrollEventObj     objc.ID
	curTouchScroll          touchScrollEventData
	macTouchBridgeInstalled bool
	touchPanStates          = map[objc.ID]*touchPanState{}
	touchWindowPolicies     = map[objc.ID]touchWindowPolicy{}
	lastOwnTouchNano        atomic.Int64
	lastDirectTouchNano     atomic.Int64
	callOrigTouchesBegan    func(self objc.ID, cmd objc.SEL, ev objc.ID)
	callOrigPan             func(self objc.ID, cmd objc.SEL, pan objc.ID)
)

func registerTouchWindowPolicy(win *mygo.Window, policy touchWindowPolicy) func() {
	if win == nil || win.IsDestroyed() || loadMac() != nil {
		return func() {}
	}
	var regWin objc.ID
	apply := func() {
		if win.IsDestroyed() {
			return
		}
		if h := win.NativeHandle(); h != 0 {
			regWin = objc.ID(h)
			touchWindowPolicies[regWin] = policy
		}
	}
	if pthreadMainNP != nil && pthreadMainNP() == 1 {
		apply()
	} else {
		mygo.RunOnMain(apply)
	}
	var once sync.Once
	return func() {
		once.Do(func() {
			remove := func() {
				if regWin != 0 {
					delete(touchWindowPolicies, regWin)
					regWin = 0
				}
			}
			if pthreadMainNP != nil && pthreadMainNP() == 1 {
				remove()
			} else {
				mygo.RunOnMain(remove)
			}
		})
	}
}

func isRecentDirectTouch() bool {
	t := lastDirectTouchNano.Load()
	return t > 0 && time.Now().UnixNano()-t < 600_000_000
}

func registerTouchScrollEventClass() {
	touchScrollClassOnce.Do(func() {
		if loadMac() != nil {
			return
		}
		withPool(func() {
			cls := objc.GetClass("MyaoiTouchScrollEvent")
			if cls == 0 {
				var err error
				cls, err = objc.RegisterClass(
					"MyaoiTouchScrollEvent",
					objc.GetClass("NSObject"),
					nil,
					nil,
					[]objc.MethodDef{
						{Cmd: sel("locationInWindow"), Fn: func(_ objc.ID, _ objc.SEL) objcPoint { return curTouchScroll.locInWin }},
						{Cmd: sel("scrollingDeltaX"), Fn: func(_ objc.ID, _ objc.SEL) objcDouble { return objcDouble{V: curTouchScroll.dx} }},
						{Cmd: sel("scrollingDeltaY"), Fn: func(_ objc.ID, _ objc.SEL) objcDouble { return objcDouble{V: curTouchScroll.dy} }},
						{Cmd: sel("deltaX"), Fn: func(_ objc.ID, _ objc.SEL) objcDouble { return objcDouble{V: curTouchScroll.dx} }},
						{Cmd: sel("deltaY"), Fn: func(_ objc.ID, _ objc.SEL) objcDouble { return objcDouble{V: curTouchScroll.dy} }},
						{Cmd: sel("hasPreciseScrollingDeltas"), Fn: func(_ objc.ID, _ objc.SEL) bool { return true }},
						{Cmd: sel("phase"), Fn: func(_ objc.ID, _ objc.SEL) int { return curTouchScroll.phase }},
						{Cmd: sel("momentumPhase"), Fn: func(_ objc.ID, _ objc.SEL) int { return curTouchScroll.momentumPhase }},
						{Cmd: sel("modifierFlags"), Fn: func(_ objc.ID, _ objc.SEL) uint { return 0 }},
						{Cmd: sel("type"), Fn: func(_ objc.ID, _ objc.SEL) uint { return 22 }},
						{Cmd: sel("timestamp"), Fn: func(_ objc.ID, _ objc.SEL) objcDouble { return objcDouble{V: curTouchScroll.timestamp} }},
					},
				)
				if err != nil {
					return
				}
			}
			touchScrollEventObj = objc.ID(cls).Send(sel("alloc")).Send(sel("init")).Send(sel("retain"))
		})
	})
}

func emitTouchScroll(view objc.ID, locInWin cgPoint, dx, dy float64, phase, momentumPhase int) {
	if view == 0 || touchScrollEventObj == 0 {
		return
	}
	curTouchScroll = touchScrollEventData{
		locInWin:      objcPoint{X: locInWin.X, Y: locInWin.Y},
		dx:            dx,
		dy:            dy,
		phase:         phase,
		momentumPhase: momentumPhase,
		timestamp:     float64(time.Now().UnixNano()) / 1e9,
	}
	view.Send(sel("scrollWheel:"), touchScrollEventObj)
}

func resolveTouchPanMode(nsWin objc.ID, windowLevel int64, isPanel bool, ptInView, tr cgPoint) (touchPanMode, func()) {
	if windowLevel >= 1000 || windowLevel == 26 {
		return touchPanPassthrough, nil
	}
	if nsWin != 0 {
		if pol, ok := touchWindowPolicies[nsWin]; ok && pol.classify != nil {
			return pol.classify(ptInView.X, ptInView.Y, tr.X, tr.Y), pol.onDragStart
		}
	}
	if isPanel {
		return touchPanPassthrough, nil
	}
	return touchPanScroll, nil
}

func currentTouchScreenBounds() []touchScreenBounds {
	if loadMac() != nil || msgRect == nil {
		return nil
	}
	var out []touchScreenBounds
	withPool(func() {
		screens := class("NSScreen").Send(sel("screens"))
		if screens == 0 {
			return
		}
		n := objc.Send[uint](screens, sel("count"))
		out = make([]touchScreenBounds, 0, n)
		for i := range n {
			sc := screens.Send(sel("objectAtIndex:"), i)
			if sc == 0 {
				continue
			}
			out = append(out, touchScreenBounds{
				Frame:   msgRect(sc, sel("frame")),
				Visible: msgRect(sc, sel("visibleFrame")),
			})
		}
	})
	return out
}

func computeTouchDragWindowOrigin(curFrame cgRect, locInWin cgPoint, grabOffsetX, grabOffsetTop float64, screens []touchScreenBounds) cgPoint {
	fingerScreen := cgPoint{
		X: curFrame.Origin.X + locInWin.X,
		Y: curFrame.Origin.Y + locInWin.Y,
	}
	origin := cgPoint{
		X: fingerScreen.X - grabOffsetX,
		Y: (fingerScreen.Y + grabOffsetTop) - curFrame.Size.Height,
	}
	if len(screens) == 0 {
		return origin
	}
	targetIdx := -1
	for i, sc := range screens {
		f := sc.Frame
		if fingerScreen.X >= f.Origin.X && fingerScreen.X < f.Origin.X+f.Size.Width &&
			fingerScreen.Y >= f.Origin.Y && fingerScreen.Y < f.Origin.Y+f.Size.Height {
			targetIdx = i
			break
		}
	}
	if targetIdx < 0 {
		bestDist := math.MaxFloat64
		for i, sc := range screens {
			f := sc.Frame
			cx := f.Origin.X + f.Size.Width/2
			cy := f.Origin.Y + f.Size.Height/2
			dx := fingerScreen.X - cx
			dy := fingerScreen.Y - cy
			if d := dx*dx + dy*dy; d < bestDist {
				bestDist = d
				targetIdx = i
			}
		}
	}
	if targetIdx < 0 {
		return origin
	}
	v := screens[targetIdx].Visible
	if v.Size.Width <= 0 || v.Size.Height <= 0 {
		v = screens[targetIdx].Frame
	}
	if v.Size.Width <= 0 || v.Size.Height <= 0 {
		return origin
	}
	maxTop := v.Origin.Y + v.Size.Height
	if origin.Y+curFrame.Size.Height > maxTop {
		origin.Y = maxTop - curFrame.Size.Height
	}
	minTop := v.Origin.Y + min(48, curFrame.Size.Height)
	if origin.Y+curFrame.Size.Height < minTop {
		origin.Y = minTop - curFrame.Size.Height
	}
	keepW := min(64, curFrame.Size.Width)
	if origin.X+curFrame.Size.Width < v.Origin.X+keepW {
		origin.X = v.Origin.X + keepW - curFrame.Size.Width
	}
	if origin.X > v.Origin.X+v.Size.Width-keepW {
		origin.X = v.Origin.X + v.Size.Width - keepW
	}
	return origin
}

func moveTouchDraggedWindow(self objc.ID, pan objc.ID, st *touchPanState) {
	if self == 0 || pan == 0 || st == nil || msgSetPoint == nil || msgRect == nil {
		return
	}
	nsWin := self.Send(sel("window"))
	if nsWin == 0 {
		return
	}
	ptInView := msgPointArg(pan, sel("locationInView:"), self)
	locInWin := msgConvertPoint(self, sel("convertPoint:toView:"), ptInView, 0)
	curFrame := msgRect(nsWin, sel("frame"))
	newOrigin := computeTouchDragWindowOrigin(curFrame, locInWin, st.grabOffsetX, st.grabOffsetTop, currentTouchScreenBounds())
	if math.Abs(newOrigin.X-curFrame.Origin.X) >= 0.25 || math.Abs(newOrigin.Y-curFrame.Origin.Y) >= 0.25 {
		msgSetPoint(nsWin, sel("setFrameOrigin:"), newOrigin)
	}
}

func stopTouchPanMomentum(view objc.ID, emitEnd bool) {
	st := touchPanStates[view]
	if st == nil {
		return
	}
	st.momentumGen++
	if st.momentumActive {
		st.momentumActive = false
		if emitEnd {
			emitTouchScroll(view, st.locInWin, 0, 0, 0, 8)
		}
	}
}

func startTouchPanMomentum(view objc.ID, st *touchPanState, vel cgPoint) {
	clamp := func(v float64) float64 { return max(-80, min(80, v)) }
	vx := clamp(vel.X * 0.016)
	vy := clamp(vel.Y * 0.016)
	if math.Hypot(vx, vy) < 0.5 {
		delete(touchPanStates, view)
		return
	}
	st.momentumGen++
	gen := st.momentumGen
	st.momentumActive = true
	first := true
	var step func()
	step = func() {
		time.AfterFunc(16*time.Millisecond, func() {
			mygo.RunOnMain(func() {
				cur := touchPanStates[view]
				if cur != st || !st.momentumActive || st.momentumGen != gen {
					return
				}
				win := view.Send(sel("window"))
				if win == 0 || !objc.Send[bool](win, sel("isVisible")) {
					st.momentumActive = false
					delete(touchPanStates, view)
					return
				}
				mPhase := 4 // NSEventPhaseChanged
				if first {
					mPhase = 1 // NSEventPhaseBegan
					first = false
				}
				emitTouchScroll(view, st.locInWin, vx, vy, 0, mPhase)
				vx *= 0.92
				vy *= 0.92
				if math.Hypot(vx, vy) < 0.5 {
					st.momentumActive = false
					emitTouchScroll(view, st.locInWin, 0, 0, 0, 8) // NSEventPhaseEnded
					delete(touchPanStates, view)
					return
				}
				step()
			})
		})
	}
	step()
}

// installMacDirectTouchBridge hooks MyGoSurfaceView on macOS 26+ direct-touch
// devices so 1-finger pans translate into pixel-precise scrollWheel events
// with inertial momentum while keeping taps, titlebar window dragging, and
// screenshot capture dragging intact. Must run on the main thread.
func installMacDirectTouchBridge() {
	if macTouchBridgeInstalled || loadMac() != nil {
		return
	}
	registerTouchScrollEventClass()
	if touchScrollEventObj == 0 || classGetInstanceMethod == nil || methodGetImplementation == nil || msgPointArg == nil || msgConvertPoint == nil || msgSetPoint == nil {
		return
	}
	surfCls := objc.GetClass("MyGoSurfaceView")
	nsViewCls := objc.GetClass("NSView")
	if surfCls == 0 || nsViewCls == 0 {
		return
	}
	macTouchBridgeInstalled = true

	if m := classGetInstanceMethod(nsViewCls, sel("touchesBeganWithEvent:")); m != 0 {
		if imp := methodGetImplementation(m); imp != 0 {
			purego.RegisterFunc(&callOrigTouchesBegan, imp)
			surfCls.AddMethod(
				sel("touchesBeganWithEvent:"),
				objc.NewIMP(func(self objc.ID, cmd objc.SEL, ev objc.ID) {
					now := time.Now().UnixNano()
					lastOwnTouchNano.Store(now)
					lastDirectTouchNano.Store(now)
					stopTouchPanMomentum(self, true)
					callOrigTouchesBegan(self, cmd, ev)
				}),
				"v@:@",
			)
		}
	}

	panSel := sel("_panForLeftMouseRecognized:")
	panMethod := classGetInstanceMethod(nsViewCls, panSel)
	if panMethod == 0 {
		return
	}
	origIMP := methodGetImplementation(panMethod)
	if origIMP == 0 {
		return
	}
	purego.RegisterFunc(&callOrigPan, origIMP)
	surfCls.AddMethod(
		panSel,
		objc.NewIMP(func(self objc.ID, cmd objc.SEL, pan objc.ID) {
			now := time.Now().UnixNano()
			lastOwnTouchNano.Store(now)
			lastDirectTouchNano.Store(now)
			state := objc.Send[int](pan, sel("state"))
			st := touchPanStates[self]
			switch state {
			case 1: // NSGestureRecognizerStateBegan
				stopTouchPanMomentum(self, true)
				nsWin := self.Send(sel("window"))
				if nsWin == 0 {
					return
				}
				level := objc.Send[int64](nsWin, sel("level"))
				isPanel := objc.Send[bool](nsWin, sel("isKindOfClass:"), class("NSPanel"))
				ptInView := msgPointArg(pan, sel("locationInView:"), self)
				tr := msgPointArg(pan, sel("translationInView:"), self)
				locInWin := msgConvertPoint(self, sel("convertPoint:toView:"), ptInView, 0)
				if st == nil {
					if len(touchPanStates) > 32 {
						clear(touchPanStates)
					}
					st = &touchPanState{}
					touchPanStates[self] = st
				}
				mode, onDragStart := resolveTouchPanMode(nsWin, level, isPanel, ptInView, tr)
				st.mode = mode
				switch mode {
				case touchPanPassthrough:
					callOrigPan(self, cmd, pan)
					return
				case touchPanDragWindow:
					if onDragStart != nil {
						onDragStart()
					}
					winFrame := msgRect(nsWin, sel("frame"))
					st.grabOffsetX = locInWin.X
					st.grabOffsetTop = winFrame.Size.Height - locInWin.Y
					return
				default:
					st.lastTr = tr
					st.locInWin = locInWin
					emitTouchScroll(self, locInWin, 0, 0, 1, 0) // NSEventPhaseBegan
					if tr.X != 0 || tr.Y != 0 {
						emitTouchScroll(self, locInWin, tr.X, tr.Y, 4, 0) // NSEventPhaseChanged
					}
				}
			case 2: // NSGestureRecognizerStateChanged
				if st == nil {
					return
				}
				switch st.mode {
				case touchPanPassthrough:
					callOrigPan(self, cmd, pan)
					return
				case touchPanDragWindow:
					moveTouchDraggedWindow(self, pan, st)
					return
				default:
					ptInView := msgPointArg(pan, sel("locationInView:"), self)
					locInWin := msgConvertPoint(self, sel("convertPoint:toView:"), ptInView, 0)
					tr := msgPointArg(pan, sel("translationInView:"), self)
					dx, dy := tr.X-st.lastTr.X, tr.Y-st.lastTr.Y
					st.lastTr = tr
					st.locInWin = locInWin
					if dx != 0 || dy != 0 {
						emitTouchScroll(self, locInWin, dx, dy, 4, 0)
					}
				}
			case 3: // NSGestureRecognizerStateEnded
				if st == nil {
					return
				}
				switch st.mode {
				case touchPanPassthrough:
					callOrigPan(self, cmd, pan)
					delete(touchPanStates, self)
					return
				case touchPanDragWindow:
					moveTouchDraggedWindow(self, pan, st)
					delete(touchPanStates, self)
					return
				default:
					ptInView := msgPointArg(pan, sel("locationInView:"), self)
					locInWin := msgConvertPoint(self, sel("convertPoint:toView:"), ptInView, 0)
					tr := msgPointArg(pan, sel("translationInView:"), self)
					dx, dy := tr.X-st.lastTr.X, tr.Y-st.lastTr.Y
					st.lastTr = tr
					st.locInWin = locInWin
					if dx != 0 || dy != 0 {
						emitTouchScroll(self, locInWin, dx, dy, 4, 0)
					}
					emitTouchScroll(self, locInWin, 0, 0, 8, 0) // NSEventPhaseEnded
					vel := msgPointArg(pan, sel("velocityInView:"), self)
					if math.Hypot(vel.X, vel.Y) >= 90 {
						startTouchPanMomentum(self, st, vel)
					} else {
						delete(touchPanStates, self)
					}
				}
			default: // Cancelled (4) / Failed (5)
				if st == nil {
					return
				}
				switch st.mode {
				case touchPanPassthrough:
					callOrigPan(self, cmd, pan)
					delete(touchPanStates, self)
					return
				case touchPanDragWindow:
					delete(touchPanStates, self)
					return
				default:
					emitTouchScroll(self, st.locInWin, 0, 0, 16, 0) // NSEventPhaseCancelled
					delete(touchPanStates, self)
				}
			}
		}),
		"v@:@",
	)
}

func (d macDesktop) watchExternalTouch(onExternalTouch func()) (stop func(), err error) {
	if err := loadMac(); err != nil {
		return nil, err
	}
	var monitors []objc.ID
	var blocks []objc.Block
	var stopped atomic.Bool
	var extSeq atomic.Uint64
	var lastExtEventNano atomic.Int64

	mygo.RunOnMain(func() {
		installMacDirectTouchBridge()
		const (
			leftDown    = uint64(1) << 1
			rightDown   = uint64(1) << 3
			leftDrag    = uint64(1) << 6
			gestureMask = uint64(1) << 29
			directTouch = uint64(1) << 37
		)
		onLocal := objc.NewBlock(func(_ objc.Block, ev objc.ID) objc.ID {
			now := time.Now().UnixNano()
			lastOwnTouchNano.Store(now)
			if ev != 0 && objc.Send[uint](ev, sel("type")) == 37 {
				lastDirectTouchNano.Store(now)
			}
			return ev
		})
		if locObs := class("NSEvent").Send(sel("addLocalMonitorForEventsMatchingMask:handler:"), leftDown|rightDown|leftDrag|gestureMask|directTouch, onLocal); locObs != 0 {
			blocks = append(blocks, onLocal)
			monitors = append(monitors, locObs.Send(sel("retain")))
		} else {
			onLocal.Release()
		}

		scheduleExternal := func() {
			if stopped.Load() {
				return
			}
			nowNano := time.Now().UnixNano()
			if nowNano-lastOwnTouchNano.Load() < 250_000_000 {
				return
			}
			if prev := lastExtEventNano.Swap(nowNano); prev > 0 && nowNano-prev < 35_000_000 {
				return
			}
			seq := extSeq.Add(1)
			time.AfterFunc(45*time.Millisecond, func() {
				mygo.RunOnMain(func() {
					if !stopped.Load() && extSeq.Load() == seq && time.Now().UnixNano()-lastOwnTouchNano.Load() >= 250_000_000 {
						onExternalTouch()
					}
				})
			})
		}

		bgSel := sel("addBackgroundTouchMonitorWithHandler:")
		if objc.Send[bool](class("NSEvent"), sel("respondsToSelector:"), bgSel) {
			onBgTouch := objc.NewBlock(func(_ objc.Block) {
				scheduleExternal()
			})
			if bgObs := class("NSEvent").Send(bgSel, onBgTouch); bgObs != 0 {
				blocks = append(blocks, onBgTouch)
				monitors = append(monitors, bgObs.Send(sel("retain")))
			} else {
				onBgTouch.Release()
			}
		}

		onGlobal := objc.NewBlock(func(_ objc.Block, ev objc.ID) {
			if ev != 0 && objc.Send[uint](ev, sel("type")) == 37 {
				hasBegan, _ := inspectDirectTouchEvent(ev)
				if !hasBegan {
					return
				}
			}
			scheduleExternal()
		})
		if globObs := class("NSEvent").Send(sel("addGlobalMonitorForEventsMatchingMask:handler:"), leftDown|directTouch, onGlobal); globObs != 0 {
			blocks = append(blocks, onGlobal)
			monitors = append(monitors, globObs.Send(sel("retain")))
		} else {
			onGlobal.Release()
		}
	})
	return func() {
		stopped.Store(true)
		extSeq.Add(1)
		mygo.RunOnMain(func() {
			for _, m := range monitors {
				if m != 0 {
					class("NSEvent").Send(sel("removeMonitor:"), m)
					m.Send(sel("release"))
				}
			}
			for _, b := range blocks {
				b.Release()
			}
			monitors, blocks = nil, nil
		})
	}, nil
}

func inspectDirectTouchEvent(ev objc.ID) (hasBegan, hasActive bool) {
	if ev == 0 {
		return false, false
	}
	withPool(func() {
		if objc.Send[uint](ev, sel("type")) != 37 {
			return
		}
		touches := ev.Send(sel("allTouches"))
		if touches == 0 {
			return
		}
		arr := touches.Send(sel("allObjects"))
		if arr == 0 {
			return
		}
		n := objc.Send[uint](arr, sel("count"))
		for i := range n {
			t := arr.Send(sel("objectAtIndex:"), i)
			if t == 0 {
				continue
			}
			phase := objc.Send[uint](t, sel("phase"))
			if (phase & 0x1) != 0 { // NSTouchPhaseBegan
				hasBegan = true
			}
			if (phase & 0x7) != 0 { // Began | Moved | Stationary
				hasActive = true
			}
		}
	})
	return hasBegan, hasActive
}

func sameSelectionSnapshot(a, b axSelectionSnapshot, tol float64) bool {
	if strings.TrimSpace(a.text) != strings.TrimSpace(b.text) {
		return false
	}
	// When both snapshots carry a document-level range/marker identity, use it
	// directly so viewport scrolling an unchanged selection does not re-trigger
	// the floating badge, while selecting an identical word elsewhere still does.
	if a.rangeKey != "" && b.rangeKey != "" {
		return a.rangeKey == b.rangeKey
	}
	if a.hasStart && b.hasStart && rectAnchorDist(a.startRect, b.startRect) > tol {
		return false
	}
	if a.hasEnd && b.hasEnd && rectAnchorDist(a.endRect, b.endRect) > tol {
		return false
	}
	if (!a.hasStart || !b.hasStart) && (!a.hasEnd || !b.hasEnd) && a.hasFull && b.hasFull {
		if math.Hypot(a.fullRect.Origin.X-b.fullRect.Origin.X, a.fullRect.Origin.Y-b.fullRect.Origin.Y) > tol {
			return false
		}
		ax1, ay1 := a.fullRect.Origin.X+a.fullRect.Size.Width, a.fullRect.Origin.Y+a.fullRect.Size.Height
		bx1, by1 := b.fullRect.Origin.X+b.fullRect.Size.Width, b.fullRect.Origin.Y+b.fullRect.Size.Height
		if math.Hypot(ax1-bx1, ay1-by1) > tol {
			return false
		}
	}
	return true
}

type touchTickAction int

const (
	touchTickNone touchTickAction = iota
	touchTickHide
	touchTickShow
	touchTickStop
)

const (
	touchPollInterval     = 110 * time.Millisecond
	touchSettleRequired   = 3
	touchMaxTotalTicks    = 110
	touchMaxIdleAfterEmit = 38
)

type touchSelectionTracker struct {
	baseline      axSelectionSnapshot
	initSnap      axSelectionSnapshot
	hasInit       bool
	prevSnap      axSelectionSnapshot
	settledTicks  int
	hasEmitted    bool
	emittedSnap   axSelectionSnapshot
	idleAfterEmit int
	totalTicks    int
}

func newTouchSelectionTracker(initial, prevBaseline axSelectionSnapshot, hasPrevBaseline, rapid bool) *touchSelectionTracker {
	initial.text = strings.TrimSpace(initial.text)
	prevBaseline.text = strings.TrimSpace(prevBaseline.text)
	var base axSelectionSnapshot
	if initial.text == "" {
		base = axSelectionSnapshot{}
	} else if rapid && hasPrevBaseline {
		base = prevBaseline
	} else {
		base = initial
	}
	tr := &touchSelectionTracker{baseline: base}
	if base.text != "" && (base.hasStart || base.hasEnd || base.hasFull) {
		tr.initSnap = base
		tr.hasInit = true
	}
	return tr
}

func (tr *touchSelectionTracker) step(cur axSelectionSnapshot, readErr error, fingerHeld bool) (touchTickAction, mygo.Point, bool) {
	tr.totalTicks++
	if tr.totalTicks > touchMaxTotalTicks {
		return touchTickStop, mygo.Point{}, false
	}
	cur.text = strings.TrimSpace(cur.text)
	if readErr == nil && cur.text == "" {
		tr.baseline = axSelectionSnapshot{}
		tr.prevSnap = axSelectionSnapshot{}
		tr.initSnap = axSelectionSnapshot{}
		tr.hasInit = false
		tr.settledTicks = 0
		if tr.hasEmitted {
			tr.hasEmitted = false
			tr.idleAfterEmit = 0
			return touchTickHide, mygo.Point{}, false
		}
		return touchTickNone, mygo.Point{}, false
	}
	if readErr != nil || cur.text == "" {
		tr.settledTicks = 0
		return touchTickNone, mygo.Point{}, false
	}
	if tr.hasEmitted {
		if sameSelectionSnapshot(cur, tr.emittedSnap, 4) {
			tr.idleAfterEmit++
			if tr.idleAfterEmit >= touchMaxIdleAfterEmit {
				return touchTickStop, mygo.Point{}, false
			}
			return touchTickNone, mygo.Point{}, false
		}
		tr.hasEmitted = false
		tr.idleAfterEmit = 0
		tr.prevSnap = cur
		if fingerHeld {
			tr.settledTicks = 0
		} else {
			tr.settledTicks = 1
		}
		return touchTickHide, mygo.Point{}, false
	}
	if sameSelectionSnapshot(cur, tr.baseline, 12) {
		tr.prevSnap = axSelectionSnapshot{}
		tr.settledTicks = 0
		return touchTickNone, mygo.Point{}, false
	}
	if !tr.hasInit {
		tr.initSnap = cur
		tr.hasInit = true
	}
	if fingerHeld || tr.settledTicks == 0 || !sameSelectionSnapshot(cur, tr.prevSnap, 3) {
		tr.prevSnap = cur
		if fingerHeld {
			tr.settledTicks = 0
		} else {
			tr.settledTicks = 1
		}
		return touchTickNone, mygo.Point{}, false
	}
	tr.settledTicks++
	if tr.settledTicks < touchSettleRequired {
		tr.prevSnap = cur
		return touchTickNone, mygo.Point{}, false
	}
	tr.hasEmitted = true
	tr.emittedSnap = cur
	tr.baseline = cur
	tr.idleAfterEmit = 0
	var initPtr *axSelectionSnapshot
	if tr.hasInit {
		initCopy := tr.initSnap
		initPtr = &initCopy
	}
	pt, ok := computeSelectionAnchor(cur, initPtr)
	return touchTickShow, pt, ok
}

func (d macDesktop) watchMouse(fn func(gesture string)) (stop func(), err error) {
	if err := loadMac(); err != nil {
		return nil, err
	}
	var monitors []objc.ID
	var start mygo.Point
	var blocks []objc.Block
	var stopped atomic.Bool
	var bgTouchSeq atomic.Uint64
	var lastBgTouchNano atomic.Int64
	var lastBgTouchDownNano atomic.Int64
	var activeDirectTouches atomic.Bool
	var cursorTouchMu sync.Mutex
	var cursorAtTouchDown mygo.Point
	var baselineMu sync.Mutex
	var prevTouchSnap axSelectionSnapshot
	var hasTouchBaseline bool

	mygo.RunOnMain(func() {
		installMacDirectTouchBridge()
		warmFrontmostAX := func() {
			go func() {
				if app, pid := d.frontmostAppWithPID(); !ownApp(app) && pid > 0 {
					ensureAppAccessibility(pid)
				}
			}()
		}
		const leftDown, leftUp, directTouch = uint64(1) << 1, uint64(1) << 2, uint64(1) << 37
		location := func() mygo.Point { return mygo.Screen.CursorScreenPoint() }
		var downAccepted bool
		isSyntheticTouchMouse := func(pt mygo.Point) bool {
			t := lastBgTouchDownNano.Load()
			if t <= 0 {
				return false
			}
			maxAge := int64(500 * time.Millisecond)
			if activeDirectTouches.Load() {
				maxAge = int64(4 * time.Second)
			}
			if time.Now().UnixNano()-t >= maxAge {
				return false
			}
			cursorTouchMu.Lock()
			at := cursorAtTouchDown
			cursorTouchMu.Unlock()
			return math.Hypot(float64(pt.X-at.X), float64(pt.Y-at.Y)) <= 2
		}
		onDown := objc.NewBlock(func(_ objc.Block, _ objc.ID) {
			curPt := location()
			if isSyntheticTouchMouse(curPt) {
				downAccepted = false
				return
			}
			downAccepted = true
			lastBgTouchDownNano.Store(0)
			activeDirectTouches.Store(false)
			bgTouchSeq.Add(1)
			warmFrontmostAX()
			start = curPt
			fn("press")
		})
		onUp := objc.NewBlock(func(_ objc.Block, event objc.ID) {
			if !downAccepted {
				return
			}
			downAccepted = false
			end := location()
			if isSyntheticTouchMouse(end) {
				return
			}
			if objc.Send[int](event, sel("clickCount")) >= 2 || math.Hypot(float64(end.X-start.X), float64(end.Y-start.Y)) > 6 {
				fn("select")
			}
		})
		blocks = []objc.Block{onDown, onUp}
		down := class("NSEvent").Send(sel("addGlobalMonitorForEventsMatchingMask:handler:"), leftDown, onDown).Send(sel("retain"))
		up := class("NSEvent").Send(sel("addGlobalMonitorForEventsMatchingMask:handler:"), leftUp, onUp).Send(sel("retain"))
		monitors = append(monitors, down, up)

		startTouchSelectionWatch := func() {
			if stopped.Load() {
				return
			}
			nowNano := time.Now().UnixNano()
			if nowNano-lastOwnTouchNano.Load() < 250_000_000 {
				return
			}
			prevNano := lastBgTouchNano.Swap(nowNano)
			if prevNano > 0 && nowNano-prevNano < 35_000_000 {
				return
			}
			curCursor := location()
			cursorTouchMu.Lock()
			cursorAtTouchDown = curCursor
			cursorTouchMu.Unlock()
			lastBgTouchDownNano.Store(nowNano)

			warmFrontmostAX()
			seq := bgTouchSeq.Add(1)
			rapid := prevNano > 0 && nowNano-prevNano < int64(550*time.Millisecond)
			time.AfterFunc(45*time.Millisecond, func() {
				mygo.RunOnMain(func() {
					if !stopped.Load() && bgTouchSeq.Load() == seq && time.Now().UnixNano()-lastOwnTouchNano.Load() >= 250_000_000 {
						fn("touch-press")
					}
				})
			})
			go func() {
				app, pid := d.frontmostAppWithPID()
				if ownApp(app) {
					return
				}
				if pid > 0 {
					ensureAppAccessibility(pid)
				}
				initSnap, _, _ := d.currentSelectionSnapshot()
				if stopped.Load() || bgTouchSeq.Load() != seq {
					return
				}
				baselineMu.Lock()
				prevSnap := prevTouchSnap
				hasPrev := hasTouchBaseline
				tracker := newTouchSelectionTracker(initSnap, prevSnap, hasPrev, rapid)
				if strings.TrimSpace(initSnap.text) == "" {
					prevTouchSnap = axSelectionSnapshot{}
					hasTouchBaseline = true
				} else if !rapid || !hasPrev {
					prevTouchSnap = initSnap
					prevTouchSnap.text = strings.TrimSpace(prevTouchSnap.text)
					hasTouchBaseline = true
				}
				baselineMu.Unlock()

				for {
					time.Sleep(touchPollInterval)
					if stopped.Load() || bgTouchSeq.Load() != seq {
						return
					}
					if ownApp(d.frontmostApp()) || time.Now().UnixNano()-lastOwnTouchNano.Load() < 250_000_000 {
						return
					}
					curSnap, _, err := d.currentSelectionSnapshot()
					if stopped.Load() || bgTouchSeq.Load() != seq {
						return
					}
					if err == nil && strings.TrimSpace(curSnap.text) == "" {
						baselineMu.Lock()
						prevTouchSnap = axSelectionSnapshot{}
						hasTouchBaseline = true
						baselineMu.Unlock()
					}
					var pressed uint
					withPool(func() {
						pressed = objc.Send[uint](class("NSEvent"), sel("pressedMouseButtons"))
					})
					directHeld := activeDirectTouches.Load()
					if directHeld {
						if lastDT := lastDirectTouchNano.Load(); lastDT > 0 && time.Now().UnixNano()-lastDT > int64(4*time.Second) {
							activeDirectTouches.Store(false)
							directHeld = false
						}
					}
					act, pt, hasPt := tracker.step(curSnap, err, pressed != 0 || directHeld)
					switch act {
					case touchTickHide:
						mygo.RunOnMain(func() {
							if !stopped.Load() && bgTouchSeq.Load() == seq {
								fn("touch-press")
							}
						})
					case touchTickShow:
						trimmed := strings.TrimSpace(curSnap.text)
						curCopy := curSnap
						curCopy.text = trimmed
						baselineMu.Lock()
						prevTouchSnap = curCopy
						hasTouchBaseline = true
						baselineMu.Unlock()
						setLastTouchAnchor(touchAnchorCache{
							point:    pt,
							hasPoint: hasPt,
							initSnap: tracker.initSnap,
							hasInit:  tracker.hasInit,
							text:     trimmed,
							atNano:   time.Now().UnixNano(),
						})
						mygo.RunOnMain(func() {
							if !stopped.Load() && bgTouchSeq.Load() == seq {
								fn("touch-select")
							}
						})
					case touchTickStop:
						return
					}
				}
			}()
		}

		bgSel := sel("addBackgroundTouchMonitorWithHandler:")
		if objc.Send[bool](class("NSEvent"), sel("respondsToSelector:"), bgSel) {
			onBgTouch := objc.NewBlock(func(_ objc.Block) {
				startTouchSelectionWatch()
			})
			if bgObs := class("NSEvent").Send(bgSel, onBgTouch); bgObs != 0 {
				blocks = append(blocks, onBgTouch)
				monitors = append(monitors, bgObs.Send(sel("retain")))
			} else {
				onBgTouch.Release()
			}
		}
		onGlobalDirectTouch := objc.NewBlock(func(_ objc.Block, ev objc.ID) {
			lastDirectTouchNano.Store(time.Now().UnixNano())
			hasBegan, hasActive := inspectDirectTouchEvent(ev)
			activeDirectTouches.Store(hasActive)
			if hasBegan {
				startTouchSelectionWatch()
			}
		})
		if dtObs := class("NSEvent").Send(sel("addGlobalMonitorForEventsMatchingMask:handler:"), directTouch, onGlobalDirectTouch); dtObs != 0 {
			blocks = append(blocks, onGlobalDirectTouch)
			monitors = append(monitors, dtObs.Send(sel("retain")))
		} else {
			onGlobalDirectTouch.Release()
		}
		warmFrontmostAX()
	})
	return func() {
		stopped.Store(true)
		bgTouchSeq.Add(1)
		mygo.RunOnMain(func() {
			for _, m := range monitors {
				if m != 0 {
					class("NSEvent").Send(sel("removeMonitor:"), m)
					m.Send(sel("release"))
				}
			}
			for _, b := range blocks {
				b.Release()
			}
			monitors, blocks = nil, nil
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
