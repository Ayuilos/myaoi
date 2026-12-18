//go:build windows

package main

import (
	"context"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	winmm            = windows.NewLazySystemDLL("winmm.dll")
	procMCISendStrW  = winmm.NewProc("mciSendStringW")
)

type winTTS struct{}

func newPlatformTTS() platformTTS { return winTTS{} }

func (winTTS) supportsSystemTTS() bool { return true }

func (winTTS) listSystemVoices() []systemVoiceInfo { return nil }

func winSAPIRate(rate float64) int {
	if rate <= 0 {
		rate = 1.0
	}
	r := int(math.Round((rate - 1.0) * 8.0))
	if r < -10 {
		return -10
	}
	if r > 10 {
		return 10
	}
	return r
}

func (winTTS) speakSystem(ctx context.Context, text, langBCP47, voiceID string, rate float64) error {
	sapiRate := winSAPIRate(rate)
	script := fmt.Sprintf(
		`[Console]::InputEncoding=[System.Text.Encoding]::UTF8; $t=[Console]::In.ReadToEnd(); Add-Type -AssemblyName System.Speech; $s=New-Object System.Speech.Synthesis.SpeechSynthesizer; $s.Rate=%d; $s.Speak($t)`,
		sapiRate,
	)
	cmd := exec.CommandContext(ctx, "powershell.exe", "-NoProfile", "-NonInteractive", "-WindowStyle", "Hidden", "-Command", script)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	cmd.Stdin = strings.NewReader(text)
	return cmd.Run()
}

func mciCommand(cmd string) (string, error) {
	pCmd, err := syscall.UTF16PtrFromString(cmd)
	if err != nil {
		return "", err
	}
	buf := make([]uint16, 128)
	r1, _, _ := procMCISendStrW.Call(
		uintptr(unsafe.Pointer(pCmd)),
		uintptr(unsafe.Pointer(&buf[0])),
		uintptr(len(buf)),
		0,
	)
	if r1 != 0 {
		return "", fmt.Errorf("winmm mci error %d", r1)
	}
	return syscall.UTF16ToString(buf), nil
}

func (winTTS) playAudio(ctx context.Context, audio []byte, format string, rate float64) error {
	if len(audio) == 0 {
		return nil
	}
	ext := ".mp3"
	if strings.EqualFold(format, "wav") {
		ext = ".wav"
	}
	f, err := os.CreateTemp("", "myaoi-tts-*"+ext)
	if err != nil {
		return err
	}
	path := f.Name()
	if _, err := f.Write(audio); err != nil {
		_ = f.Close()
		_ = os.Remove(path)
		return err
	}
	_ = f.Close()
	defer os.Remove(path)

	errCh := make(chan error, 1)
	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		alias := fmt.Sprintf("myaoitts_%d", time.Now().UnixNano()%100000)
		absPath, _ := filepath.Abs(path)
		if _, err := mciCommand(fmt.Sprintf(`open "%s" type mpegvideo alias %s`, absPath, alias)); err != nil {
			errCh <- err
			return
		}
		defer func() {
			_, _ = mciCommand("stop " + alias)
			_, _ = mciCommand("close " + alias)
		}()
		if _, err := mciCommand("play " + alias); err != nil {
			errCh <- err
			return
		}
		ticker := time.NewTicker(60 * time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				errCh <- ctx.Err()
				return
			case <-ticker.C:
				mode, err := mciCommand("status " + alias + " mode")
				if err != nil || !strings.EqualFold(strings.TrimSpace(mode), "playing") {
					errCh <- nil
					return
				}
			}
		}
	}()
	return <-errCh
}
