//go:build windows

package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/png"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unicode/utf16"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"

	core "github.com/ayuilos/myaoi/internal/core"
	"github.com/egoist/mygo"
)

var (
	user32                       = windows.NewLazySystemDLL("user32.dll")
	gdi32                        = windows.NewLazySystemDLL("gdi32.dll")
	shell32                      = windows.NewLazySystemDLL("shell32.dll")
	kernel32                     = windows.NewLazySystemDLL("kernel32.dll")
	ole32                        = windows.NewLazySystemDLL("ole32.dll")
	oleaut32                     = windows.NewLazySystemDLL("oleaut32.dll")
	procSendInput                = user32.NewProc("SendInput")
	procGetAsyncKeyState         = user32.NewProc("GetAsyncKeyState")
	procGetForegroundWindow      = user32.NewProc("GetForegroundWindow")
	procSetForegroundWindow      = user32.NewProc("SetForegroundWindow")
	procBringWindowToTop         = user32.NewProc("BringWindowToTop")
	procAttachThreadInput        = user32.NewProc("AttachThreadInput")
	procSetActiveWindow          = user32.NewProc("SetActiveWindow")
	procIsHungAppWindow          = user32.NewProc("IsHungAppWindow")
	procGetWindowThreadProcessId = user32.NewProc("GetWindowThreadProcessId")
	procGetCursorPos             = user32.NewProc("GetCursorPos")
	procWindowFromPoint          = user32.NewProc("WindowFromPoint")
	procGetClipboardSequence     = user32.NewProc("GetClipboardSequenceNumber")
	procGetMonitorInfoW          = user32.NewProc("GetMonitorInfoW")
	procGetDC                    = user32.NewProc("GetDC")
	procReleaseDC                = user32.NewProc("ReleaseDC")
	procSetWindowPos             = user32.NewProc("SetWindowPos")
	procGetWindowLongPtrW        = user32.NewProc("GetWindowLongPtrW")
	procSetWindowLongPtrW        = user32.NewProc("SetWindowLongPtrW")
	procSetWindowsHookExW        = user32.NewProc("SetWindowsHookExW")
	procUnhookWindowsHookEx      = user32.NewProc("UnhookWindowsHookEx")
	procCallNextHookEx           = user32.NewProc("CallNextHookEx")
	procGetMessageW              = user32.NewProc("GetMessageW")
	procPostThreadMessageW       = user32.NewProc("PostThreadMessageW")
	procGetDoubleClickTime       = user32.NewProc("GetDoubleClickTime")
	procEnumWindows              = user32.NewProc("EnumWindows")
	procIsWindowVisible          = user32.NewProc("IsWindowVisible")
	procGetWindowTextLengthW     = user32.NewProc("GetWindowTextLengthW")
	procGetIconInfo              = user32.NewProc("GetIconInfo")
	procDestroyIcon              = user32.NewProc("DestroyIcon")
	procGetCurrentThreadId       = kernel32.NewProc("GetCurrentThreadId")

	procCreateCompatibleDC     = gdi32.NewProc("CreateCompatibleDC")
	procDeleteDC               = gdi32.NewProc("DeleteDC")
	procCreateCompatibleBitmap = gdi32.NewProc("CreateCompatibleBitmap")
	procSelectObject           = gdi32.NewProc("SelectObject")
	procDeleteObject           = gdi32.NewProc("DeleteObject")
	procBitBlt                 = gdi32.NewProc("BitBlt")
	procGetDIBits              = gdi32.NewProc("GetDIBits")
	procGetObjectW             = gdi32.NewProc("GetObjectW")

	procSHGetFileInfoW = shell32.NewProc("SHGetFileInfoW")

	procCoInitializeEx   = ole32.NewProc("CoInitializeEx")
	procCoUninitialize   = ole32.NewProc("CoUninitialize")
	procCoCreateInstance = ole32.NewProc("CoCreateInstance")

	procSysStringLen  = oleaut32.NewProc("SysStringLen")
	procSysFreeString = oleaut32.NewProc("SysFreeString")
)

// keyInput is an INPUT of type INPUT_KEYBOARD, as large as the union.
type keyInput struct {
	typ   uint32
	_     uint32
	vk    uint16
	scan  uint16
	flags uint32
	time  uint32
	extra uintptr
	_     [8]byte
}

type winRect struct {
	Left, Top, Right, Bottom int32
}

type winMonitorInfo struct {
	CbSize  uint32
	Monitor winRect
	Work    winRect
	Flags   uint32
}

type winBitmapInfoHeader struct {
	Size          uint32
	Width         int32
	Height        int32
	Planes        uint16
	BitCount      uint16
	Compression   uint32
	SizeImage     uint32
	XPelsPerMeter int32
	YPelsPerMeter int32
	ClrUsed       uint32
	ClrImportant  uint32
}

type winPoint struct {
	X, Y int32
}

type winMSLLHookStruct struct {
	Pt        winPoint
	MouseData uint32
	Flags     uint32
	Time      uint32
	ExtraInfo uintptr
}

type winMsg struct {
	Hwnd    uintptr
	Message uint32
	WParam  uintptr
	LParam  uintptr
	Time    uint32
	Pt      winPoint
	Private uint32
}

type winSHFileInfoW struct {
	HIcon       uintptr
	IIcon       int32
	Attributes  uint32
	DisplayName [260]uint16
	TypeName    [80]uint16
}

type winIconInfo struct {
	FIcon    int32
	XHotspot uint32
	YHotspot uint32
	HbmMask  uintptr
	HbmColor uintptr
}

type winBitmap struct {
	Type       int32
	Width      int32
	Height     int32
	WidthBytes int32
	Planes     uint16
	BitsPixel  uint16
	Bits       uintptr
}

const (
	vkShift, vkControl, vkMenu, vkLWin, vkRWin = 0x10, 0x11, 0x12, 0x5B, 0x5C
	keyEventFKeyUp                             = 0x0002

	srccopy    = 0x00CC0020
	captureblt = 0x40000000
	biRGB      = 0
	dibRGB     = 0

	gwlExStyle      = ^uintptr(19) // -20 (GWL_EXSTYLE)
	wsExToolWindow  = 0x00000080
	wsExNoActivate  = 0x08000000
	hwndTopMost     = ^uintptr(0) // -1
	swpNoSize       = 0x0001
	swpNoMove       = 0x0002
	swpNoActivate   = 0x0010
	swpFrameChanged = 0x0020

	whMouseLL     = 14
	wmQuit        = 0x0012
	wmLButtonDown = 0x0201
	wmLButtonUp   = 0x0202

	shgfiIcon      = 0x000000100
	shgfiLargeIcon = 0x000000000

	coinitMultithreaded = 0x0
	clsctxInprocServer  = 0x1
	uiaTextPatternID    = 10014
	uiaTextPattern2ID   = 10024
)

var (
	// Verified from Windows 11 UIAutomationCore.dll TypeLib & HKCR registry.
	clsidCUIAutomation           = windows.GUID{Data1: 0xFF48DBA4, Data2: 0x60EF, Data3: 0x4201, Data4: [8]byte{0xAA, 0x87, 0x54, 0x10, 0x3E, 0xEF, 0x59, 0x4E}}
	iidIUIAutomation             = windows.GUID{Data1: 0x30CBE57D, Data2: 0xD9D0, Data3: 0x452A, Data4: [8]byte{0xAB, 0x13, 0x7A, 0xC5, 0xAC, 0x48, 0x25, 0xEE}}
	iidIUIAutomationTextPattern  = windows.GUID{Data1: 0x32EBA289, Data2: 0x3583, Data3: 0x42C9, Data4: [8]byte{0x9C, 0x59, 0x3B, 0x6D, 0x9A, 0x1E, 0x9B, 0x6A}}
	iidIUIAutomationTextPattern2 = windows.GUID{Data1: 0x506A921A, Data2: 0xFCC9, Data3: 0x409F, Data4: [8]byte{0xB2, 0x3B, 0x37, 0xEB, 0x74, 0x10, 0x68, 0x72}}
)

type winDesktop struct{}

func newDesktop() desktop { return winDesktop{} }

func (winDesktop) trusted() bool { return true }

func (winDesktop) supportsMouseWatch() bool { return true }

var (
	winPowerShellOnce sync.Once
	winPowerShellBin  string
)

func detectPowerShell() string {
	winPowerShellOnce.Do(func() {
		if p, err := exec.LookPath("powershell.exe"); err == nil {
			winPowerShellBin = p
		}
	})
	return winPowerShellBin
}

func (winDesktop) supportsSystemOCR() bool { return detectPowerShell() != "" }

// comObj is a raw COM interface pointer whose first field points to the
// interface's virtual method table. Using a typed Go pointer avoids any
// uintptr-to-unsafe.Pointer conversions (100% go vet clean on amd64 & arm64).
type comObj struct {
	vtbl *[96]uintptr
}

func comRelease(obj *comObj) {
	if obj != nil && obj.vtbl != nil {
		syscall.SyscallN(obj.vtbl[2], uintptr(unsafe.Pointer(obj)))
	}
}

func bstrToString(bstr *uint16) string {
	if bstr == nil {
		return ""
	}
	n, _, _ := procSysStringLen.Call(uintptr(unsafe.Pointer(bstr)))
	if n == 0 {
		return ""
	}
	return string(utf16.Decode(unsafe.Slice(bstr, int(n))))
}

func packWinPoint(pt winPoint) uintptr {
	return uintptr(uint64(uint32(pt.X)) | (uint64(uint32(pt.Y)) << 32))
}

func uiaExtractSelectionFromPattern(pat *comObj) (string, bool) {
	if pat == nil || pat.vtbl == nil {
		return "", false
	}
	// IUIAutomationTextPattern::GetSelection (slot 5)
	var arr *comObj
	hr, _, _ := syscall.SyscallN(pat.vtbl[5], uintptr(unsafe.Pointer(pat)), uintptr(unsafe.Pointer(&arr)))
	if int32(hr) < 0 || arr == nil {
		return "", false
	}
	defer comRelease(arr)

	// IUIAutomationTextRangeArray::get_Length (slot 3)
	var count int32
	hr, _, _ = syscall.SyscallN(arr.vtbl[3], uintptr(unsafe.Pointer(arr)), uintptr(unsafe.Pointer(&count)))
	if int32(hr) < 0 || count <= 0 {
		return "", false
	}
	if count > 64 {
		count = 64
	}
	var parts []string
	for i := int32(0); i < count; i++ {
		// IUIAutomationTextRangeArray::GetElement (slot 4)
		var rng *comObj
		hr, _, _ = syscall.SyscallN(arr.vtbl[4], uintptr(unsafe.Pointer(arr)), uintptr(i), uintptr(unsafe.Pointer(&rng)))
		if int32(hr) < 0 || rng == nil {
			continue
		}
		// IUIAutomationTextRange::GetText (slot 12), maxLength = -1 (full text)
		var bstr *uint16
		hr, _, _ = syscall.SyscallN(rng.vtbl[12], uintptr(unsafe.Pointer(rng)), ^uintptr(0), uintptr(unsafe.Pointer(&bstr)))
		if int32(hr) >= 0 && bstr != nil {
			s := bstrToString(bstr)
			procSysFreeString.Call(uintptr(unsafe.Pointer(bstr)))
			if s != "" {
				parts = append(parts, s)
			}
		}
		comRelease(rng)
	}
	if len(parts) == 0 {
		return "", false
	}
	text := normalizeLineBreaks(strings.Join(parts, "\n"))
	if strings.TrimSpace(text) == "" {
		return "", false
	}
	return text, true
}

// uiaReadElementSelection takes ownership of startElem and walks up at most 6
// ControlView ancestors within expectedPID looking for a TextPattern selection.
func uiaReadElementSelection(walker, startElem *comObj, expectedPID int32) (string, bool) {
	cur := startElem
	for depth := 0; depth < 6 && cur != nil; depth++ {
		// IUIAutomationElement::get_CurrentProcessId (slot 20)
		if expectedPID > 0 {
			var pid int32
			hr, _, _ := syscall.SyscallN(cur.vtbl[20], uintptr(unsafe.Pointer(cur)), uintptr(unsafe.Pointer(&pid)))
			if int32(hr) >= 0 && pid > 0 && pid != expectedPID {
				comRelease(cur)
				return "", false
			}
		}

		// Try TextPattern2 first, then TextPattern (both expose GetSelection at slot 5).
		// IUIAutomationElement::GetCurrentPatternAs (slot 14)
		var pat *comObj
		hr, _, _ := syscall.SyscallN(
			cur.vtbl[14],
			uintptr(unsafe.Pointer(cur)),
			uintptr(uiaTextPattern2ID),
			uintptr(unsafe.Pointer(&iidIUIAutomationTextPattern2)),
			uintptr(unsafe.Pointer(&pat)),
		)
		if int32(hr) < 0 || pat == nil {
			pat = nil
			hr, _, _ = syscall.SyscallN(
				cur.vtbl[14],
				uintptr(unsafe.Pointer(cur)),
				uintptr(uiaTextPatternID),
				uintptr(unsafe.Pointer(&iidIUIAutomationTextPattern)),
				uintptr(unsafe.Pointer(&pat)),
			)
		}
		if int32(hr) >= 0 && pat != nil {
			text, ok := uiaExtractSelectionFromPattern(pat)
			comRelease(pat)
			if ok {
				comRelease(cur)
				return text, true
			}
		}

		if walker == nil {
			comRelease(cur)
			return "", false
		}
		// IUIAutomationTreeWalker::GetParentElement (slot 3)
		var parent *comObj
		hr, _, _ = syscall.SyscallN(walker.vtbl[3], uintptr(unsafe.Pointer(walker)), uintptr(unsafe.Pointer(cur)), uintptr(unsafe.Pointer(&parent)))
		comRelease(cur)
		if int32(hr) < 0 || parent == nil {
			return "", false
		}
		cur = parent
	}
	if cur != nil {
		comRelease(cur)
	}
	return "", false
}

type uiaResult struct {
	text string
	err  error
}

type uiaRequest struct {
	resp chan uiaResult
}

var (
	uiaOnce  sync.Once
	uiaReqCh chan uiaRequest
)

func ensureUIAWorker() {
	uiaOnce.Do(func() {
		uiaReqCh = make(chan uiaRequest, 1)
		go func() {
			runtime.LockOSThread()
			defer runtime.UnlockOSThread()

			hr, _, _ := procCoInitializeEx.Call(0, coinitMultithreaded)
			if int32(hr) == 0 || int32(hr) == 1 {
				defer procCoUninitialize.Call()
			}

			var uia *comObj
			hr, _, _ = procCoCreateInstance.Call(
				uintptr(unsafe.Pointer(&clsidCUIAutomation)),
				0,
				clsctxInprocServer,
				uintptr(unsafe.Pointer(&iidIUIAutomation)),
				uintptr(unsafe.Pointer(&uia)),
			)
			var walker *comObj
			if int32(hr) >= 0 && uia != nil {
				defer comRelease(uia)
				// IUIAutomation::get_ControlViewWalker (slot 14)
				hrw, _, _ := syscall.SyscallN(uia.vtbl[14], uintptr(unsafe.Pointer(uia)), uintptr(unsafe.Pointer(&walker)))
				if int32(hrw) >= 0 && walker != nil {
					defer comRelease(walker)
				} else {
					walker = nil
				}
			} else {
				uia = nil
			}

			myPID := uint32(os.Getpid())
			for req := range uiaReqCh {
				if uia == nil {
					req.resp <- uiaResult{err: errSelectionUnavailable}
					continue
				}
				hwnd, _, _ := procGetForegroundWindow.Call()
				var fgPID uint32
				if hwnd != 0 {
					procGetWindowThreadProcessId.Call(hwnd, uintptr(unsafe.Pointer(&fgPID)))
				}
				if fgPID != 0 && fgPID == myPID {
					req.resp <- uiaResult{err: errSelectionUnavailable}
					continue
				}

				// 1. Focused element (and up to 6 ControlView ancestors within fgPID).
				var el *comObj
				if h, _, _ := syscall.SyscallN(uia.vtbl[8], uintptr(unsafe.Pointer(uia)), uintptr(unsafe.Pointer(&el))); int32(h) >= 0 && el != nil {
					if text, ok := uiaReadElementSelection(walker, el, int32(fgPID)); ok {
						req.resp <- uiaResult{text: text}
						continue
					}
				}

				// 2. Element under cursor (handles selections in unfocussed panes / viewports).
				var pt winPoint
				if okPt, _, _ := procGetCursorPos.Call(uintptr(unsafe.Pointer(&pt))); okPt != 0 {
					el = nil
					if h, _, _ := syscall.SyscallN(uia.vtbl[7], uintptr(unsafe.Pointer(uia)), packWinPoint(pt), uintptr(unsafe.Pointer(&el))); int32(h) >= 0 && el != nil {
						if text, ok := uiaReadElementSelection(walker, el, int32(fgPID)); ok {
							req.resp <- uiaResult{text: text}
							continue
						}
					}
				}

				// 3. Foreground window root element (e.g. Notepad / Win32 RichEdit).
				if hwnd != 0 {
					el = nil
					if h, _, _ := syscall.SyscallN(uia.vtbl[6], uintptr(unsafe.Pointer(uia)), hwnd, uintptr(unsafe.Pointer(&el))); int32(h) >= 0 && el != nil {
						if text, ok := uiaReadElementSelection(walker, el, int32(fgPID)); ok {
							req.resp <- uiaResult{text: text}
							continue
						}
					}
				}

				req.resp <- uiaResult{err: errSelectionUnavailable}
			}
		}()
	})
}

func (winDesktop) warmUp() {
	ensureUIAWorker()
}

func (winDesktop) selectedText() (string, error) {
	ensureUIAWorker()
	req := uiaRequest{resp: make(chan uiaResult, 1)}
	timer := time.NewTimer(350 * time.Millisecond)
	defer timer.Stop()
	select {
	case uiaReqCh <- req:
	case <-timer.C:
		return "", errSelectionUnavailable
	}
	select {
	case res := <-req.resp:
		if res.err != nil {
			return "", res.err
		}
		return res.text, nil
	case <-timer.C:
		return "", errSelectionUnavailable
	}
}

func (winDesktop) clipboardChangeCount() (int64, bool) {
	seq, _, _ := procGetClipboardSequence.Call()
	return int64(seq), true
}

// waitForModifiers waits a moment for the user to let go of the keys of
// the shortcut, which would otherwise join the keys pressed.
func waitForModifiers() {
	for range 25 {
		held := false
		for _, vk := range []uintptr{vkShift, vkControl, vkMenu, vkLWin, vkRWin} {
			if r, _, _ := procGetAsyncKeyState.Call(vk); r&0x8000 != 0 {
				held = true
			}
		}
		if !held {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func pressCtrl(vk uint16) error {
	waitForModifiers()
	in := []keyInput{
		{typ: 1, vk: vkControl}, {typ: 1, vk: vk},
		{typ: 1, vk: vk, flags: keyEventFKeyUp}, {typ: 1, vk: vkControl, flags: keyEventFKeyUp},
	}
	n, _, err := procSendInput.Call(uintptr(len(in)), uintptr(unsafe.Pointer(&in[0])), unsafe.Sizeof(in[0]))
	if int(n) != len(in) {
		return err
	}
	return nil
}

func (winDesktop) pressCopy() error  { return pressCtrl('C') }
func (winDesktop) pressPaste() error { return pressCtrl('V') }

func queryProcessExePath(pid uint32) string {
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return ""
	}
	defer windows.CloseHandle(h)
	buf := make([]uint16, windows.MAX_PATH)
	n := uint32(len(buf))
	if windows.QueryFullProcessImageName(h, 0, &buf[0], &n) != nil {
		return ""
	}
	return windows.UTF16ToString(buf[:n])
}

func (winDesktop) frontmostApp() appInfo {
	hwnd, _, _ := procGetForegroundWindow.Call()
	if hwnd == 0 {
		return appInfo{}
	}
	var pid uint32
	procGetWindowThreadProcessId.Call(hwnd, uintptr(unsafe.Pointer(&pid)))
	full := queryProcessExePath(pid)
	if full == "" {
		return appInfo{}
	}
	exe := filepath.Base(full)
	return appInfo{ID: exe, Name: strings.TrimSuffix(exe, filepath.Ext(exe))}
}

// captureDisplayInfo captures the exact physical pixel rectangle of disp via
// Win32 GDI BitBlt so Windows gets the same instant frozen-screen capture
// overlay as macOS.
func (d winDesktop) captureDisplayInfo(ctx context.Context, disp mygo.Display) ([]byte, error) {
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if disp.ID != 0 {
		var mi winMonitorInfo
		mi.CbSize = uint32(unsafe.Sizeof(mi))
		if ok, _, _ := procGetMonitorInfoW.Call(uintptr(disp.ID), uintptr(unsafe.Pointer(&mi))); ok != 0 {
			x := int(mi.Monitor.Left)
			y := int(mi.Monitor.Top)
			w := int(mi.Monitor.Right - mi.Monitor.Left)
			h := int(mi.Monitor.Bottom - mi.Monitor.Top)
			if w > 0 && h > 0 {
				return captureGDIPixelRect(x, y, w, h)
			}
		}
	}
	scale := disp.ScaleFactor
	if scale <= 0 {
		scale = 1
	}
	x := int(math.Round(float64(disp.Bounds.X) * scale))
	y := int(math.Round(float64(disp.Bounds.Y) * scale))
	w := int(math.Round(float64(disp.Bounds.Width) * scale))
	h := int(math.Round(float64(disp.Bounds.Height) * scale))
	return captureGDIPixelRect(x, y, w, h)
}

func (d winDesktop) captureDisplay(ctx context.Context, bounds mygo.Rectangle) ([]byte, error) {
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	return captureGDIPixelRect(bounds.X, bounds.Y, bounds.Width, bounds.Height)
}

func captureGDIPixelRect(x, y, w, h int) ([]byte, error) {
	if w <= 0 || h <= 0 {
		return nil, errors.New("invalid capture dimensions")
	}
	hdcScreen, _, err := procGetDC.Call(0)
	if hdcScreen == 0 {
		return nil, fmt.Errorf("GetDC failed: %w", err)
	}
	defer procReleaseDC.Call(0, hdcScreen)

	hdcMem, _, err := procCreateCompatibleDC.Call(hdcScreen)
	if hdcMem == 0 {
		return nil, fmt.Errorf("CreateCompatibleDC failed: %w", err)
	}
	defer procDeleteDC.Call(hdcMem)

	hBmp, _, err := procCreateCompatibleBitmap.Call(hdcScreen, uintptr(w), uintptr(h))
	if hBmp == 0 {
		return nil, fmt.Errorf("CreateCompatibleBitmap failed: %w", err)
	}
	defer procDeleteObject.Call(hBmp)

	oldObj, _, _ := procSelectObject.Call(hdcMem, hBmp)
	defer procSelectObject.Call(hdcMem, oldObj)

	if ok, _, err := procBitBlt.Call(
		hdcMem, 0, 0, uintptr(w), uintptr(h),
		hdcScreen, uintptr(int32(x)), uintptr(int32(y)),
		uintptr(srccopy|captureblt),
	); ok == 0 {
		return nil, fmt.Errorf("BitBlt failed: %w", err)
	}

	bi := winBitmapInfoHeader{
		Size:        uint32(unsafe.Sizeof(winBitmapInfoHeader{})),
		Width:       int32(w),
		Height:      -int32(h), // top-down DIB
		Planes:      1,
		BitCount:    32,
		Compression: biRGB,
	}
	bgra := make([]byte, w*h*4)
	lines, _, err := procGetDIBits.Call(
		hdcMem, hBmp, 0, uintptr(h),
		uintptr(unsafe.Pointer(&bgra[0])),
		uintptr(unsafe.Pointer(&bi)),
		dibRGB,
	)
	if lines == 0 {
		return nil, fmt.Errorf("GetDIBits failed: %w", err)
	}
	return encodeBGRA32ToPNG(bgra, w, h)
}

// captureRegion opens the system's snipping, which puts what the user
// selects on the clipboard (fallback if frozen-screen overlay is unavailable).
func (winDesktop) captureRegion(ctx context.Context) ([]byte, error) {
	seq, _, _ := procGetClipboardSequence.Call()
	if err := exec.Command("explorer.exe", "ms-screenclip:").Start(); err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	for {
		select {
		case <-ctx.Done():
			return nil, errCaptureCanceled
		case <-time.After(150 * time.Millisecond):
		}
		if s, _, _ := procGetClipboardSequence.Call(); s != seq {
			if img := mygo.Clipboard.ReadImage(); img != nil {
				return img, nil
			}
		}
	}
}

const winOCRScript = `
param([string]$ImgPath)
$ErrorActionPreference = 'Stop'
Add-Type -AssemblyName System.Runtime.WindowsRuntime
$null = [Windows.Storage.StorageFile, Windows.Storage, ContentType=WindowsRuntime]
$null = [Windows.Graphics.Imaging.BitmapDecoder, Windows.Graphics.Imaging, ContentType=WindowsRuntime]
$null = [Windows.Media.Ocr.OcrEngine, Windows.Media.Ocr, ContentType=WindowsRuntime]
$asTaskGeneric = ([System.WindowsRuntimeSystemExtensions].GetMethods() | Where-Object {
    $_.Name -eq 'AsTask' -and $_.GetParameters().Count -eq 1 -and $_.GetParameters()[0].ParameterType.Name -eq 'IAsyncOperation` + "`1" + `'
})[0]
function Await-Op($op, $resultType) {
    $netTask = $asTaskGeneric.MakeGenericMethod($resultType).Invoke($null, @($op))
    $netTask.Wait() | Out-Null
    return $netTask.Result
}
$engine = [Windows.Media.Ocr.OcrEngine]::TryCreateFromUserProfileLanguages()
if ($null -eq $engine) {
    exit 3
}
$file = Await-Op ([Windows.Storage.StorageFile]::GetFileFromPathAsync($ImgPath)) ([Windows.Storage.StorageFile])
$stream = Await-Op ($file.OpenAsync([Windows.Storage.FileAccessMode]::Read)) ([Windows.Storage.Streams.IRandomAccessStream])
$decoder = Await-Op ([Windows.Graphics.Imaging.BitmapDecoder]::CreateAsync($stream)) ([Windows.Graphics.Imaging.BitmapDecoder])
$origW = [double]$decoder.PixelWidth
$origH = [double]$decoder.PixelHeight
$maxDim = [double][Windows.Media.Ocr.OcrEngine]::MaxImageDimension
$scale = 1.0
if ($maxDim -gt 0 -and ($origW -gt $maxDim -or $origH -gt $maxDim)) {
    $scale = [Math]::Min($maxDim / $origW, $maxDim / $origH)
    $transform = New-Object Windows.Graphics.Imaging.BitmapTransform
    $transform.ScaledWidth = [uint32][Math]::Max(1, [Math]::Floor($origW * $scale))
    $transform.ScaledHeight = [uint32][Math]::Max(1, [Math]::Floor($origH * $scale))
    $bitmap = Await-Op ($decoder.GetSoftwareBitmapAsync($decoder.BitmapPixelFormat, $decoder.BitmapAlphaMode, $transform, [Windows.Graphics.Imaging.ExifOrientationMode]::RespectExifOrientation, [Windows.Graphics.Imaging.ColorManagementMode]::ColorManageToSRgb)) ([Windows.Graphics.Imaging.SoftwareBitmap])
} else {
    $bitmap = Await-Op ($decoder.GetSoftwareBitmapAsync()) ([Windows.Graphics.Imaging.SoftwareBitmap])
}
$result = Await-Op ($engine.RecognizeAsync($bitmap)) ([Windows.Media.Ocr.OcrResult])
$invScale = 1.0 / $scale
$outLines = @()
foreach ($line in $result.Lines) {
    $minX = [double]::MaxValue; $minY = [double]::MaxValue
    $maxX = 0.0; $maxY = 0.0
    foreach ($word in $line.Words) {
        $r = $word.BoundingRect
        if ($r.X -lt $minX) { $minX = $r.X }
        if ($r.Y -lt $minY) { $minY = $r.Y }
        if (($r.X + $r.Width) -gt $maxX) { $maxX = $r.X + $r.Width }
        if (($r.Y + $r.Height) -gt $maxY) { $maxY = $r.Y + $r.Height }
    }
    if ($minX -eq [double]::MaxValue) { $minX = 0; $minY = 0 }
    $outLines += @{
        text = $line.Text
        x = $minX * $invScale
        y = $minY * $invScale
        w = [Math]::Max(1.0, ($maxX - $minX) * $invScale)
        h = [Math]::Max(1.0, ($maxY - $minY) * $invScale)
    }
}
$payload = @{
    width = [int]$origW
    height = [int]$origH
    lines = $outLines
}
[Console]::OutputEncoding = [System.Text.Encoding]::UTF8
$payload | ConvertTo-Json -Depth 4 -Compress
`

func (winDesktop) detectBarcodes(_ context.Context, pngBytes []byte) ([]core.Barcode, error) {
	return decodeBarcodesPureGo(pngBytes)
}

func (winDesktop) recognizeRich(ctx context.Context, pngBytes []byte) (string, []core.Barcode, error) {
	if len(pngBytes) == 0 {
		return "", nil, errors.ErrUnsupported
	}
	codes, _ := decodeBarcodesPureGo(pngBytes)
	ps := detectPowerShell()
	if ps == "" {
		if len(codes) > 0 {
			return "", codes, nil
		}
		return "", nil, errors.ErrUnsupported
	}
	dir, err := os.MkdirTemp("", "myaoi-win-ocr")
	if err != nil {
		return "", codes, err
	}
	defer os.RemoveAll(dir)
	imgPath := filepath.Join(dir, "input.png")
	if err := os.WriteFile(imgPath, pngBytes, 0o600); err != nil {
		return "", codes, err
	}
	scriptPath := filepath.Join(dir, "ocr.ps1")
	if err := os.WriteFile(scriptPath, []byte(winOCRScript), 0o600); err != nil {
		return "", codes, err
	}

	cmd := exec.CommandContext(ctx, ps,
		"-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass",
		"-File", scriptPath, "-ImgPath", imgPath,
	)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) && exitErr.ExitCode() == 3 {
			if len(codes) > 0 {
				return "", codes, nil
			}
			return "", nil, errors.ErrUnsupported
		}
		return "", codes, fmt.Errorf("windows ocr: %w (%s)", err, strings.TrimSpace(stderr.String()))
	}
	lines, err := parseWindowsOCRJSON(stdout.Bytes())
	if err != nil {
		return "", codes, err
	}
	lines = filterOCRLinesOutsideBarcodes(lines, codes)
	if len(lines) == 0 {
		return "", codes, nil
	}
	return formatOCRLines(lines), codes, nil
}

// recognizeText uses Windows 10/11's built-in Windows.Media.Ocr engine via
// PowerShell WinRT projection (ABI-safe on amd64 & arm64, zero cgo).
func (d winDesktop) recognizeText(ctx context.Context, pngBytes []byte) (string, error) {
	text, codes, err := d.recognizeRich(ctx, pngBytes)
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(text) != "" {
		return text, nil
	}
	return core.JoinBarcodePayloads(codes), nil
}

type winMouseEvent struct {
	down bool
	pt   winPoint
	at   time.Time
}

// Low-level mouse hook state (singleton while selection trigger is enabled).
var (
	winMyPID       = uint32(os.Getpid())
	winMouseHookMu sync.Mutex
	winMouseHookID atomic.Uintptr
	winMouseEvents atomic.Pointer[chan winMouseEvent]
	winMouseCBOnce sync.Once
	winMouseCB     uintptr
)

func winPointHitsOwnProcess(pt winPoint) bool {
	hwnd, _, _ := procWindowFromPoint.Call(packWinPoint(pt))
	if hwnd == 0 {
		return false
	}
	var pid uint32
	procGetWindowThreadProcessId.Call(hwnd, uintptr(unsafe.Pointer(&pid)))
	return pid != 0 && pid == winMyPID
}

func winMouseHookProc(nCode int32, wParam uintptr, lParam unsafe.Pointer) uintptr {
	if nCode >= 0 && lParam != nil {
		info := (*winMSLLHookStruct)(lParam)
		switch uint32(wParam) {
		case wmLButtonDown:
			if chPtr := winMouseEvents.Load(); chPtr != nil {
				select {
				case *chPtr <- winMouseEvent{down: true, pt: info.Pt, at: time.Now()}:
				default:
				}
			}
		case wmLButtonUp:
			if chPtr := winMouseEvents.Load(); chPtr != nil {
				select {
				case *chPtr <- winMouseEvent{down: false, pt: info.Pt, at: time.Now()}:
				default:
				}
			}
		}
	}
	r, _, _ := procCallNextHookEx.Call(winMouseHookID.Load(), uintptr(nCode), wParam, uintptr(lParam))
	return r
}

func (winDesktop) watchMouse(fn func(gesture string)) (func(), error) {
	winMouseHookMu.Lock()
	defer winMouseHookMu.Unlock()

	if winMouseHookID.Load() != 0 {
		return nil, errors.New("mouse hook already active")
	}

	winMouseCBOnce.Do(func() {
		winMouseCB = syscall.NewCallback(winMouseHookProc)
	})

	dblMs, _, _ := procGetDoubleClickTime.Call()
	if dblMs == 0 || dblMs > 1000 {
		dblMs = 500
	}
	dblWindow := time.Duration(dblMs) * time.Millisecond

	evCh := make(chan winMouseEvent, 32)
	winMouseEvents.Store(&evCh)

	tidCh := make(chan uint32, 1)
	errCh := make(chan error, 1)
	doneCh := make(chan struct{})

	go func() {
		defer close(doneCh)
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()

		tid, _, _ := procGetCurrentThreadId.Call()
		hook, _, err := procSetWindowsHookExW.Call(whMouseLL, winMouseCB, 0, 0)
		if hook == 0 {
			errCh <- fmt.Errorf("SetWindowsHookExW: %w", err)
			return
		}
		winMouseHookID.Store(hook)
		tidCh <- uint32(tid)
		errCh <- nil
		defer func() {
			procUnhookWindowsHookEx.Call(hook)
			winMouseHookID.Store(0)
		}()

		var msg winMsg
		for {
			r, _, _ := procGetMessageW.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0)
			if int32(r) <= 0 {
				return
			}
		}
	}()

	if err := <-errCh; err != nil {
		winMouseEvents.Store(nil)
		return nil, err
	}
	tid := <-tidCh

	stopDispatch := make(chan struct{})
	go func() {
		var (
			downSeen bool
			downOwn  bool
			downPt   winPoint
			lastUp   time.Time
			lastPt   winPoint
		)
		dispatch := func(gesture string) {
			select {
			case <-stopDispatch:
				return
			default:
			}
			mygo.RunOnMain(func() { fn(gesture) })
		}
		for {
			select {
			case <-stopDispatch:
				return
			case ev := <-evCh:
				if ev.down {
					downSeen = true
					if winPointHitsOwnProcess(ev.pt) {
						downOwn = true
						continue
					}
					downOwn = false
					downPt = ev.pt
					dispatch("press")
					continue
				}
				if !downSeen {
					continue
				}
				downSeen = false
				if downOwn {
					downOwn = false
					continue
				}
				if winPointHitsOwnProcess(ev.pt) {
					continue
				}
				dragDist := math.Hypot(float64(ev.pt.X-downPt.X), float64(ev.pt.Y-downPt.Y))
				dbl := !lastUp.IsZero() && ev.at.Sub(lastUp) <= dblWindow &&
					math.Hypot(float64(ev.pt.X-lastPt.X), float64(ev.pt.Y-lastPt.Y)) <= 8
				lastUp = ev.at
				lastPt = ev.pt
				if dragDist > 6 || dbl {
					dispatch("select")
				}
			}
		}
	}()

	var stopOnce sync.Once
	return func() {
		stopOnce.Do(func() {
			close(stopDispatch)
			winMouseHookMu.Lock()
			winMouseEvents.CompareAndSwap(&evCh, nil)
			winMouseHookMu.Unlock()
			procPostThreadMessageW.Call(uintptr(tid), wmQuit, 0, 0)
			<-doneCh
		})
	}, nil
}

// App enumeration and icon extraction for the interactive blocklist picker.
var (
	winEnumWinMu   sync.Mutex
	winEnumWinSink func(hwnd uintptr)
	winEnumWinCB   uintptr
)

func (winDesktop) listApps() []desktopApp {
	myPID := uint32(os.Getpid())
	byKey := make(map[string]desktopApp)
	upsert := func(item desktopApp) {
		item.ID = strings.TrimSpace(item.ID)
		item.Name = strings.TrimSpace(item.Name)
		item.Path = strings.TrimSpace(item.Path)
		if item.ID == "" {
			return
		}
		if strings.EqualFold(item.ID, "myaoi.exe") {
			return
		}
		key := strings.ToLower(item.ID)
		if prev, ok := byKey[key]; ok {
			if item.Running {
				prev.Running = true
			}
			if prev.Path == "" && item.Path != "" {
				prev.Path = item.Path
			}
			byKey[key] = prev
			return
		}
		byKey[key] = item
	}

	// 1. Running visible GUI applications via EnumWindows.
	winEnumWinMu.Lock()
	if winEnumWinCB == 0 {
		winEnumWinCB = syscall.NewCallback(func(hwnd, _ uintptr) uintptr {
			if winEnumWinSink != nil {
				winEnumWinSink(hwnd)
			}
			return 1
		})
	}
	winEnumWinSink = func(hwnd uintptr) {
		if vis, _, _ := procIsWindowVisible.Call(hwnd); vis == 0 {
			return
		}
		if titleLen, _, _ := procGetWindowTextLengthW.Call(hwnd); titleLen == 0 {
			return
		}
		var pid uint32
		procGetWindowThreadProcessId.Call(hwnd, uintptr(unsafe.Pointer(&pid)))
		if pid == 0 || pid == myPID {
			return
		}
		full := queryProcessExePath(pid)
		if full == "" {
			return
		}
		exe := filepath.Base(full)
		upsert(desktopApp{
			ID:      exe,
			Name:    strings.TrimSuffix(exe, filepath.Ext(exe)),
			Path:    full,
			Running: true,
		})
	}
	procEnumWindows.Call(winEnumWinCB, 0)
	winEnumWinSink = nil
	winEnumWinMu.Unlock()

	// 2. Installed apps registered under Windows App Paths.
	for _, root := range []registry.Key{registry.LOCAL_MACHINE, registry.CURRENT_USER} {
		k, err := registry.OpenKey(root, `SOFTWARE\Microsoft\Windows\CurrentVersion\App Paths`, registry.READ)
		if err != nil {
			continue
		}
		subkeys, _ := k.ReadSubKeyNames(-1)
		for _, sub := range subkeys {
			sk, err := registry.OpenKey(k, sub, registry.READ)
			if err != nil {
				continue
			}
			val, _, err := sk.GetStringValue("")
			sk.Close()
			if err != nil {
				continue
			}
			full := strings.Trim(strings.TrimSpace(val), `"`)
			if full == "" {
				continue
			}
			exe := filepath.Base(full)
			if !strings.HasSuffix(strings.ToLower(exe), ".exe") {
				continue
			}
			upsert(desktopApp{
				ID:   exe,
				Name: strings.TrimSuffix(exe, filepath.Ext(exe)),
				Path: full,
			})
		}
		k.Close()
	}

	out := make([]desktopApp, 0, len(byKey))
	for _, item := range byKey {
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

func (winDesktop) inspectAppBundle(path string) (desktopApp, bool) {
	path = strings.TrimSpace(path)
	if path == "" {
		return desktopApp{}, false
	}
	exe := filepath.Base(path)
	if exe == "" || exe == "." || exe == `\` {
		return desktopApp{}, false
	}
	return desktopApp{
		ID:   exe,
		Name: strings.TrimSuffix(exe, filepath.Ext(exe)),
		Path: path,
	}, true
}

func (winDesktop) appIconPNG(path string) []byte {
	path = strings.TrimSpace(path)
	if path == "" {
		return nil
	}
	p16, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return nil
	}
	var shfi winSHFileInfoW
	r, _, _ := procSHGetFileInfoW.Call(
		uintptr(unsafe.Pointer(p16)), 0,
		uintptr(unsafe.Pointer(&shfi)),
		unsafe.Sizeof(shfi),
		shgfiIcon|shgfiLargeIcon,
	)
	if r == 0 || shfi.HIcon == 0 {
		return nil
	}
	defer procDestroyIcon.Call(shfi.HIcon)

	var ii winIconInfo
	if ok, _, _ := procGetIconInfo.Call(shfi.HIcon, uintptr(unsafe.Pointer(&ii))); ok == 0 {
		return nil
	}
	if ii.HbmMask != 0 {
		defer procDeleteObject.Call(ii.HbmMask)
	}
	if ii.HbmColor == 0 {
		return nil
	}
	defer procDeleteObject.Call(ii.HbmColor)

	var bm winBitmap
	if n, _, _ := procGetObjectW.Call(ii.HbmColor, unsafe.Sizeof(bm), uintptr(unsafe.Pointer(&bm))); n == 0 {
		return nil
	}
	w, h := int(bm.Width), int(bm.Height)
	if w <= 0 || h <= 0 || w > 512 || h > 512 {
		return nil
	}
	hdc, _, _ := procGetDC.Call(0)
	if hdc == 0 {
		return nil
	}
	defer procReleaseDC.Call(0, hdc)

	bi := winBitmapInfoHeader{
		Size:        uint32(unsafe.Sizeof(winBitmapInfoHeader{})),
		Width:       int32(w),
		Height:      -int32(h),
		Planes:      1,
		BitCount:    32,
		Compression: biRGB,
	}
	bgra := make([]byte, w*h*4)
	lines, _, _ := procGetDIBits.Call(
		hdc, ii.HbmColor, 0, uintptr(h),
		uintptr(unsafe.Pointer(&bgra[0])),
		uintptr(unsafe.Pointer(&bi)),
		dibRGB,
	)
	if lines == 0 {
		return nil
	}
	// Preserve alpha if present; if all alpha bytes are 0, treat as opaque.
	hasAlpha := false
	for i := 3; i < len(bgra); i += 4 {
		if bgra[i] != 0 {
			hasAlpha = true
			break
		}
	}
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for i := 0; i < len(bgra); i += 4 {
		img.Pix[i] = bgra[i+2]
		img.Pix[i+1] = bgra[i+1]
		img.Pix[i+2] = bgra[i]
		if hasAlpha {
			img.Pix[i+3] = bgra[i+3]
		} else {
			img.Pix[i+3] = 0xff
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil
	}
	return buf.Bytes()
}

func elevateCaptureOverlayWindow(win *mygo.Window, display mygo.Display) {
	if win == nil || win.IsDestroyed() {
		return
	}
	mygo.RunOnMain(func() {
		if win.IsDestroyed() {
			return
		}
		if hwnd := win.NativeHandle(); hwnd != 0 {
			ex, _, _ := procGetWindowLongPtrW.Call(hwnd, gwlExStyle)
			procSetWindowLongPtrW.Call(hwnd, gwlExStyle, ex|wsExToolWindow)
			procSetWindowPos.Call(hwnd, hwndTopMost, 0, 0, 0, 0, swpNoMove|swpNoSize|swpNoActivate|swpFrameChanged)
		}
	})
	win.SetBounds(display.Bounds)
}

func yieldPanelKeyFocus(*mygo.Window) {}

// activatePanelWindow ensures the floating panel actually becomes the Win32
// foreground window after Show/Focus so Windows 11 DWM renders active Acrylic
// rather than falling back to its opaque inactive fill when an asynchronous
// summon (ShowInactive -> readSelection -> Focus, or post-capture show) hits
// Windows' foreground lock.
func activatePanelWindow(win *mygo.Window) {
	if win == nil || win.IsDestroyed() {
		return
	}
	mygo.RunOnMain(func() {
		if win.IsDestroyed() {
			return
		}
		hwnd := win.NativeHandle()
		if hwnd == 0 {
			return
		}
		fg, _, _ := procGetForegroundWindow.Call()
		if fg == hwnd {
			return
		}
		procBringWindowToTop.Call(hwnd)
		procSetForegroundWindow.Call(hwnd)
		fg, _, _ = procGetForegroundWindow.Call()
		if fg == hwnd || fg == 0 {
			return
		}
		if hung, _, _ := procIsHungAppWindow.Call(fg); uint32(hung) != 0 {
			return
		}
		rawFgTID, _, _ := procGetWindowThreadProcessId.Call(fg, 0)
		rawMyTID, _, _ := procGetCurrentThreadId.Call()
		fgTID, myTID := uintptr(uint32(rawFgTID)), uintptr(uint32(rawMyTID))
		if fgTID == 0 || fgTID == myTID {
			return
		}
		attached, _, _ := procAttachThreadInput.Call(myTID, fgTID, 1)
		if uint32(attached) == 0 {
			return
		}
		defer procAttachThreadInput.Call(myTID, fgTID, 0)
		procBringWindowToTop.Call(hwnd)
		procSetForegroundWindow.Call(hwnd)
		procSetActiveWindow.Call(hwnd)
	})
}

func displayTopSafeInset(int64) int { return 0 }

func displayNotchGeometry(d mygo.Display) notchGeometry {
	return notchGeometry{MenuBarHeight: max(0, d.WorkArea.Y-d.Bounds.Y)}
}

func listTopWindows() []topWindowInfo { return nil }

func configureDynamicIslandWindow(win *mygo.Window, bounds mygo.Rectangle) {
	if win == nil || win.IsDestroyed() {
		return
	}
	win.SetBounds(bounds)
	mygo.RunOnMain(func() {
		if win.IsDestroyed() {
			return
		}
		hwnd := win.NativeHandle()
		if hwnd == 0 {
			return
		}
		ex, _, _ := procGetWindowLongPtrW.Call(hwnd, gwlExStyle)
		if want := ex | wsExToolWindow | wsExNoActivate; want != ex {
			procSetWindowLongPtrW.Call(hwnd, gwlExStyle, want)
		}
		procSetWindowPos.Call(hwnd, hwndTopMost, 0, 0, 0, 0, swpNoMove|swpNoSize|swpNoActivate|swpFrameChanged)
	})
}

// raiseDynamicIslandWindow keeps the island above other topmost windows
// without activating it, so it never takes the keyboard from the user's app.
func raiseDynamicIslandWindow(win *mygo.Window) {
	if win == nil || win.IsDestroyed() {
		return
	}
	mygo.RunOnMain(func() {
		if win.IsDestroyed() {
			return
		}
		if hwnd := win.NativeHandle(); hwnd != 0 {
			procSetWindowPos.Call(hwnd, hwndTopMost, 0, 0, 0, 0, swpNoMove|swpNoSize|swpNoActivate)
		}
	})
}

func setDynamicIslandInputRegion(win *mygo.Window, rects []mygo.Rectangle) {
	if win != nil && !win.IsDestroyed() {
		win.SetInputRegion(rects)
	}
}

func isRecentDirectTouch() bool { return false }

func registerTouchWindowPolicy(*mygo.Window, touchWindowPolicy) func() { return func() {} }
