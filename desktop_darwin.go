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

	axCreateSystemWide                func() uintptr
	axCreateApplication               func(pid int32) uintptr
	axGetPid                          func(element uintptr, pid *int32) int32
	axCopyAttributeValue              func(element, attribute uintptr, value *uintptr) int32
	axCopyParameterizedAttributeValue func(element, attribute, parameter uintptr, value *uintptr) int32
	axSetAttributeValue               func(element, attribute, value uintptr) int32
	axValueGetValue                   func(value uintptr, theType int32, valuePtr unsafe.Pointer) bool
	axSetMessagingTimeout             func(element uintptr, seconds float32) int32
	axIsProcessTrusted                func() bool
	cfRetain                          func(uintptr) uintptr
	cfRelease                         func(uintptr)
	cfEqual                           func(a, b uintptr) bool
	cfGetTypeID                       func(uintptr) uint
	cfStringGetTypeID                 func() uint
	cfArrayGetTypeID                  func() uint
	cfArrayGetCount                   func(arr uintptr) int
	cfArrayGetValueAtIndex            func(arr uintptr, idx int) uintptr
	cfBooleanTrue                     uintptr
	axUIElementGetTypeID              func() uint
	cgEventSourceCreate               func(state int32) uintptr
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
	kAXPosition                       uintptr
	kAXSize                           uintptr
	kAXRole                           uintptr
	kAXDOMClassList                   uintptr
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
		if p, err := purego.Dlsym(libs[applicationServicesPath], "AXValueGetValue"); err == nil {
			purego.RegisterFunc(&axValueGetValue, p)
		}
		if p, err := purego.Dlsym(libs[coreFoundationPath], "CFRetain"); err == nil {
			purego.RegisterFunc(&cfRetain, p)
		}
		if p, err := purego.Dlsym(libs[coreFoundationPath], "CFEqual"); err == nil {
			purego.RegisterFunc(&cfEqual, p)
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
			// cgPoint is 16 bytes, returned in registers via objc_msgSend on both arm64 and amd64.
			purego.RegisterFunc(&msgPoint, p)
			purego.RegisterFunc(&msgPointArg, p)
			purego.RegisterFunc(&msgConvertPoint, p)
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
			kAXPosition = uintptr(nsString("AXPosition").Send(sel("retain")))
			kAXSize = uintptr(nsString("AXSize").Send(sel("retain")))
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
// window's AXWebArea for Chromium/WebKit static text selections).
func axSelectionCandidates(frontPID int32) []uintptr {
	myPID := int32(os.Getpid())
	if frontPID > 0 && frontPID != myPID {
		ensureAppAccessibility(frontPID)
	}
	var out []uintptr
	hasWebArea := false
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
			hasWebArea = true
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

	// Walk up AXParent from focused elements to locate an enclosing AXWebArea.
	if !hasWebArea && kAXParent != 0 && cfRetain != nil {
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
			if hasWebArea {
				break
			}
		}
	}

	// If no AXWebArea was focused or an ancestor (e.g. Chrome static page
	// selection where AXWindow holds focus), locate the active AXWebArea inside
	// the focused/main/first window with a tight bounded BFS over container roles.
	if !hasWebArea && appElem != 0 && kAXFocusedWindow != 0 && kAXChildren != 0 &&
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
				for len(queue) > 0 && visited < 64 && !hasWebArea {
					cur := queue[0]
					queue = queue[1:]
					visited++
					axSetMessagingTimeout(cur.elem, 0.2)
					role := axStringAttr(cur.elem, kAXRole)
					if role == "AXWebArea" {
						addUnique(cur.elem)
						continue
					}
					if cur.depth < 6 && axIsContainerRole(role) {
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

func axSelectionBounds(focused uintptr, allowBoxFallback bool) (cgRect, bool) {
	if axValueGetValue == nil {
		return cgRect{}, false
	}
	const (
		kAXValueCGPointType = 1
		kAXValueCGSizeType  = 2
		kAXValueCGRectType  = 3
	)
	queryParameterizedRect := func(rangeAttr, boundsAttr uintptr) (cgRect, bool) {
		if axCopyParameterizedAttributeValue == nil || rangeAttr == 0 || boundsAttr == 0 {
			return cgRect{}, false
		}
		var rangeVal uintptr
		if axCopyAttributeValue(focused, rangeAttr, &rangeVal) != 0 || rangeVal == 0 {
			return cgRect{}, false
		}
		defer cfRelease(rangeVal)
		var boundsVal uintptr
		if axCopyParameterizedAttributeValue(focused, boundsAttr, rangeVal, &boundsVal) != 0 || boundsVal == 0 {
			return cgRect{}, false
		}
		defer cfRelease(boundsVal)
		var rect cgRect
		if !axValueGetValue(boundsVal, kAXValueCGRectType, unsafe.Pointer(&rect)) {
			return cgRect{}, false
		}
		if rect.Size.Width > 0 || rect.Size.Height > 0 {
			return rect, true
		}
		return cgRect{}, false
	}
	if rect, ok := queryParameterizedRect(kAXSelectedTextRange, kAXBoundsForRange); ok {
		return rect, true
	}
	if rect, ok := queryParameterizedRect(kAXSelectedTextMarkerRange, kAXBoundsForTextMarkerRange); ok {
		return rect, true
	}
	if allowBoxFallback && kAXPosition != 0 && kAXSize != 0 {
		role := axStringAttr(focused, kAXRole)
		if role != "AXWebArea" && role != "AXWindow" && role != "AXGroup" {
			var posVal, sizeVal uintptr
			if axCopyAttributeValue(focused, kAXPosition, &posVal) == 0 && posVal != 0 {
				defer cfRelease(posVal)
				if axCopyAttributeValue(focused, kAXSize, &sizeVal) == 0 && sizeVal != 0 {
					defer cfRelease(sizeVal)
					var pos cgPoint
					var sz cgSize
					if axValueGetValue(posVal, kAXValueCGPointType, unsafe.Pointer(&pos)) &&
						axValueGetValue(sizeVal, kAXValueCGSizeType, unsafe.Pointer(&sz)) &&
						sz.Width > 0 && sz.Height > 0 && sz.Height <= 120 {
						return cgRect{Origin: pos, Size: sz}, true
					}
				}
			}
		}
	}
	return cgRect{}, false
}

func (d macDesktop) selectionAnchorPoint() (mygo.Point, bool) {
	if loadMac() != nil || !axIsProcessTrusted() || axValueGetValue == nil {
		return mygo.Point{}, false
	}
	_, frontPID := d.frontmostAppWithPID()
	candidates := axSelectionCandidates(frontPID)
	defer releaseAXElements(candidates)
	for i, elem := range candidates {
		rect, ok := axSelectionBounds(elem, i == 0)
		if !ok {
			continue
		}
		return mygo.Point{
			X: int(math.Round(rect.Origin.X + min(rect.Size.Width, 240))),
			Y: int(math.Round(rect.Origin.Y + min(rect.Size.Height, 80))),
		}, true
	}
	return mygo.Point{}, false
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

func runMainSync(fn func()) {
	if pthreadMainNP != nil && pthreadMainNP() != 0 {
		fn()
		return
	}
	done := make(chan struct{})
	mygo.RunOnMain(func() {
		defer close(done)
		fn()
	})
	<-done
}

func (d macDesktop) pressCopy() error {
	if err := loadMac(); err != nil {
		return err
	}
	if ownApp(d.frontmostApp()) {
		return errSelectionUnavailable
	}
	var hadOwnFocus bool
	runMainSync(func() {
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
	})
	if hadOwnFocus {
		time.Sleep(45 * time.Millisecond)
		if ownApp(d.frontmostApp()) {
			return errSelectionUnavailable
		}
		var stillKey bool
		runMainSync(func() {
			withPool(func() {
				if nsApp := class("NSApplication").Send(sel("sharedApplication")); nsApp != 0 {
					stillKey = nsApp.Send(sel("keyWindow")) != 0
				}
			})
		})
		if stillKey {
			return errSelectionUnavailable
		}
	}
	return d.press(8)
}

func (d macDesktop) pressPaste() error { return d.press(9) }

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
	passthrough    bool
	lastTr         cgPoint
	locInWin       cgPoint
	momentumGen    uint64
	momentumActive bool
}

var (
	touchScrollClassOnce    sync.Once
	touchScrollEventObj     objc.ID
	curTouchScroll          touchScrollEventData
	macTouchBridgeInstalled bool
	touchPanStates          = map[objc.ID]*touchPanState{}
	lastOwnTouchNano        atomic.Int64
	lastDirectTouchNano     atomic.Int64
	callOrigTouchesBegan    func(self objc.ID, cmd objc.SEL, ev objc.ID)
	callOrigPan             func(self objc.ID, cmd objc.SEL, pan objc.ID)
)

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

func shouldPassthroughTouchPan(windowLevel int64, isPanel bool, ptInView cgPoint) bool {
	if windowLevel >= 1000 || windowLevel == 26 {
		return true
	}
	if isPanel {
		return ptInView.Y < 10 || (ptInView.Y < 48 && ptInView.X < 38)
	}
	return ptInView.Y < 28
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
	if touchScrollEventObj == 0 || classGetInstanceMethod == nil || methodGetImplementation == nil || msgPointArg == nil || msgConvertPoint == nil {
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
				if st == nil {
					if len(touchPanStates) > 32 {
						clear(touchPanStates)
					}
					st = &touchPanState{}
					touchPanStates[self] = st
				}
				if shouldPassthroughTouchPan(level, isPanel, ptInView) {
					st.passthrough = true
					callOrigPan(self, cmd, pan)
					return
				}
				st.passthrough = false
				locInWin := msgConvertPoint(self, sel("convertPoint:toView:"), ptInView, 0)
				tr := msgPointArg(pan, sel("translationInView:"), self)
				st.lastTr = tr
				st.locInWin = locInWin
				emitTouchScroll(self, locInWin, 0, 0, 1, 0) // NSEventPhaseBegan
				if tr.X != 0 || tr.Y != 0 {
					emitTouchScroll(self, locInWin, tr.X, tr.Y, 4, 0) // NSEventPhaseChanged
				}
			case 2: // NSGestureRecognizerStateChanged
				if st == nil {
					return
				}
				if st.passthrough {
					callOrigPan(self, cmd, pan)
					return
				}
				ptInView := msgPointArg(pan, sel("locationInView:"), self)
				locInWin := msgConvertPoint(self, sel("convertPoint:toView:"), ptInView, 0)
				tr := msgPointArg(pan, sel("translationInView:"), self)
				dx, dy := tr.X-st.lastTr.X, tr.Y-st.lastTr.Y
				st.lastTr = tr
				st.locInWin = locInWin
				if dx != 0 || dy != 0 {
					emitTouchScroll(self, locInWin, dx, dy, 4, 0)
				}
			case 3: // NSGestureRecognizerStateEnded
				if st == nil {
					return
				}
				if st.passthrough {
					st.passthrough = false
					callOrigPan(self, cmd, pan)
					delete(touchPanStates, self)
					return
				}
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
			default: // Cancelled (4) / Failed (5)
				if st == nil {
					return
				}
				if st.passthrough {
					st.passthrough = false
					callOrigPan(self, cmd, pan)
					delete(touchPanStates, self)
					return
				}
				emitTouchScroll(self, st.locInWin, 0, 0, 16, 0) // NSEventPhaseCancelled
				delete(touchPanStates, self)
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

		onGlobal := objc.NewBlock(func(_ objc.Block, _ objc.ID) {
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
	var baselineMu sync.Mutex
	var prevTouchBaseline string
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
		onDown := objc.NewBlock(func(_ objc.Block, _ objc.ID) {
			bgTouchSeq.Add(1)
			warmFrontmostAX()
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
			warmFrontmostAX()
			seq := bgTouchSeq.Add(1)
			rapid := prevNano > 0 && nowNano-prevNano < int64(450*time.Millisecond)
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
				var baseline string
				usePrev := false
				if rapid {
					baselineMu.Lock()
					if hasTouchBaseline {
						baseline = prevTouchBaseline
						usePrev = true
					}
					baselineMu.Unlock()
				}
				if !usePrev {
					b, _, _ := d.selectedTextDetail()
					baseline = strings.TrimSpace(b)
					baselineMu.Lock()
					prevTouchBaseline = baseline
					hasTouchBaseline = true
					baselineMu.Unlock()
				}
				var prevSample string
				settledTicks := 0
				for range 36 {
					time.Sleep(180 * time.Millisecond)
					if stopped.Load() || bgTouchSeq.Load() != seq {
						return
					}
					if ownApp(d.frontmostApp()) {
						return
					}
					cur, _, err := d.selectedTextDetail()
					cur = strings.TrimSpace(cur)
					if err == nil && cur == "" {
						baseline = ""
						prevSample = ""
						settledTicks = 0
						baselineMu.Lock()
						prevTouchBaseline = ""
						hasTouchBaseline = true
						baselineMu.Unlock()
						continue
					}
					if err != nil || cur == "" || cur == baseline {
						prevSample = ""
						settledTicks = 0
						continue
					}
					var pressed uint
					withPool(func() {
						pressed = objc.Send[uint](class("NSEvent"), sel("pressedMouseButtons"))
					})
					if pressed != 0 || cur != prevSample {
						prevSample = cur
						settledTicks = 1
						continue
					}
					settledTicks++
					if settledTicks < 2 {
						continue
					}
					baselineMu.Lock()
					prevTouchBaseline = cur
					hasTouchBaseline = true
					baselineMu.Unlock()
					mygo.RunOnMain(func() {
						if !stopped.Load() && bgTouchSeq.Load() == seq {
							fn("touch-select")
						}
					})
					return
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
		onGlobalDirectTouch := objc.NewBlock(func(_ objc.Block, _ objc.ID) {
			startTouchSelectionWatch()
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
