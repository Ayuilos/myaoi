//go:build windows

package main

import (
	"context"
	"errors"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/egoist/mygo"
)

var (
	user32                       = windows.NewLazySystemDLL("user32.dll")
	procSendInput                = user32.NewProc("SendInput")
	procGetAsyncKeyState         = user32.NewProc("GetAsyncKeyState")
	procGetForegroundWindow      = user32.NewProc("GetForegroundWindow")
	procGetWindowThreadProcessId = user32.NewProc("GetWindowThreadProcessId")
	procGetClipboardSequence     = user32.NewProc("GetClipboardSequenceNumber")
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

const (
	vkShift, vkControl, vkMenu, vkLWin, vkRWin = 0x10, 0x11, 0x12, 0x5B, 0x5C
	keyEventFKeyUp                             = 0x0002
)

type winDesktop struct{}

func newDesktop() desktop { return winDesktop{} }

func (winDesktop) trusted() bool { return true }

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
		for _, vk := range []uintptr{vkShift, vkMenu, vkLWin, vkRWin} {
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

func (winDesktop) frontmostApp() appInfo {
	hwnd, _, _ := procGetForegroundWindow.Call()
	if hwnd == 0 {
		return appInfo{}
	}
	var pid uint32
	procGetWindowThreadProcessId.Call(hwnd, uintptr(unsafe.Pointer(&pid)))
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return appInfo{}
	}
	defer windows.CloseHandle(h)
	buf := make([]uint16, windows.MAX_PATH)
	n := uint32(len(buf))
	if windows.QueryFullProcessImageName(h, 0, &buf[0], &n) != nil {
		return appInfo{}
	}
	exe := filepath.Base(windows.UTF16ToString(buf[:n]))
	return appInfo{ID: exe, Name: strings.TrimSuffix(exe, filepath.Ext(exe))}
}

// captureRegion opens the system's snipping, which puts what the user
// selects on the clipboard.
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

func (winDesktop) recognizeText(context.Context, []byte) (string, error) {
	return "", errors.ErrUnsupported
}

func (winDesktop) watchMouse(func(string)) (func(), error) { return nil, errors.ErrUnsupported }

func elevateCaptureOverlayWindow(*mygo.Window, mygo.Rectangle) {}

func displayTopSafeInset(int64) int { return 0 }
