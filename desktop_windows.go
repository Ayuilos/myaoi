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
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"

	"github.com/egoist/mygo"
)

var (
	user32                       = windows.NewLazySystemDLL("user32.dll")
	gdi32                        = windows.NewLazySystemDLL("gdi32.dll")
	shell32                      = windows.NewLazySystemDLL("shell32.dll")
	kernel32                     = windows.NewLazySystemDLL("kernel32.dll")
	procSendInput                = user32.NewProc("SendInput")
	procGetAsyncKeyState         = user32.NewProc("GetAsyncKeyState")
	procGetForegroundWindow      = user32.NewProc("GetForegroundWindow")
	procGetWindowThreadProcessId = user32.NewProc("GetWindowThreadProcessId")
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
)

type winDesktop struct{}

func newDesktop() desktop { return winDesktop{} }

func (winDesktop) trusted() bool { return true }

// Temporarily disabled until Windows UI Automation (TextPattern.GetSelection)
// is implemented and live-tested on Windows, so selection trigger never sends
// synthetic Ctrl+C on arbitrary mouse drags.
func (winDesktop) supportsMouseWatch() bool { return false }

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

func (winDesktop) selectedText() (string, error) { return "", errSelectionUnavailable }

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

// recognizeText uses Windows 10/11's built-in Windows.Media.Ocr engine via
// PowerShell WinRT projection (ABI-safe on amd64 & arm64, zero cgo).
func (winDesktop) recognizeText(ctx context.Context, pngBytes []byte) (string, error) {
	if len(pngBytes) == 0 {
		return "", errors.ErrUnsupported
	}
	ps := detectPowerShell()
	if ps == "" {
		return "", errors.ErrUnsupported
	}
	dir, err := os.MkdirTemp("", "myaoi-win-ocr")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(dir)
	imgPath := filepath.Join(dir, "input.png")
	if err := os.WriteFile(imgPath, pngBytes, 0o600); err != nil {
		return "", err
	}
	scriptPath := filepath.Join(dir, "ocr.ps1")
	if err := os.WriteFile(scriptPath, []byte(winOCRScript), 0o600); err != nil {
		return "", err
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
			return "", errors.ErrUnsupported
		}
		return "", fmt.Errorf("windows ocr: %w (%s)", err, strings.TrimSpace(stderr.String()))
	}
	lines, err := parseWindowsOCRJSON(stdout.Bytes())
	if err != nil {
		return "", err
	}
	if len(lines) == 0 {
		return "", nil
	}
	return formatOCRLines(lines), nil
}

// Low-level mouse hook state (singleton while selection trigger is enabled).
var (
	winMouseHookMu sync.Mutex
	winMouseHookID atomic.Uintptr
	winMouseEvents atomic.Pointer[chan string]
	winMouseDblMs  atomic.Int64
	winMouseDownPt winPoint // accessed only on the single hook OS thread
	winMouseLastUp time.Time
	winMouseLastPt winPoint
	winMouseCBOnce sync.Once
	winMouseCB     uintptr
)

func winMouseHookProc(nCode int32, wParam uintptr, lParam unsafe.Pointer) uintptr {
	if nCode >= 0 && lParam != nil {
		info := (*winMSLLHookStruct)(lParam)
		switch uint32(wParam) {
		case wmLButtonDown:
			winMouseDownPt = info.Pt
			if chPtr := winMouseEvents.Load(); chPtr != nil {
				select {
				case *chPtr <- "press":
				default:
				}
			}
		case wmLButtonUp:
			now := time.Now()
			dragDist := math.Hypot(float64(info.Pt.X-winMouseDownPt.X), float64(info.Pt.Y-winMouseDownPt.Y))
			dblWindow := time.Duration(winMouseDblMs.Load()) * time.Millisecond
			dbl := !winMouseLastUp.IsZero() && now.Sub(winMouseLastUp) <= dblWindow &&
				math.Hypot(float64(info.Pt.X-winMouseLastPt.X), float64(info.Pt.Y-winMouseLastPt.Y)) <= 8
			winMouseLastUp = now
			winMouseLastPt = info.Pt
			if dragDist > 6 || dbl {
				if chPtr := winMouseEvents.Load(); chPtr != nil {
					select {
					case *chPtr <- "select":
					default:
					}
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
	winMouseDblMs.Store(int64(dblMs))

	evCh := make(chan string, 32)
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
		for {
			select {
			case <-stopDispatch:
				return
			case g := <-evCh:
				gesture := g
				mygo.RunOnMain(func() { fn(gesture) })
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

func displayTopSafeInset(int64) int { return 0 }
