//go:build linux && !android

package main

import (
	"context"
	"errors"
	"math"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

type linuxTTS struct{}

func newPlatformTTS() platformTTS { return linuxTTS{} }

func (linuxTTS) supportsSystemTTS() bool {
	for _, bin := range []string{"spd-say", "espeak-ng", "espeak"} {
		if _, err := exec.LookPath(bin); err == nil {
			return true
		}
	}
	return false
}

func (linuxTTS) listSystemVoices() []systemVoiceInfo { return nil }

func (linuxTTS) speakSystem(ctx context.Context, text, langBCP47, voiceID string, rate float64) error {
	if rate <= 0 {
		rate = 1.0
	}
	if _, err := exec.LookPath("spd-say"); err == nil {
		spdRate := int(math.Round((rate - 1.0) * 80.0))
		if spdRate < -100 {
			spdRate = -100
		}
		if spdRate > 100 {
			spdRate = 100
		}
		args := []string{"--wait", "-r", strconv.Itoa(spdRate), "-e"}
		if lang := strings.SplitN(langBCP47, "-", 2)[0]; lang != "" {
			args = append(args, "-l", lang)
		}
		cmd := exec.CommandContext(ctx, "spd-say", args...)
		cmd.Stdin = strings.NewReader(text)
		err := cmd.Run()
		if ctx.Err() != nil {
			cancelCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			_ = exec.CommandContext(cancelCtx, "spd-say", "--cancel").Run()
			cancel()
			return ctx.Err()
		}
		return err
	}
	for _, bin := range []string{"espeak-ng", "espeak"} {
		if _, err := exec.LookPath(bin); err == nil {
			wpm := int(math.Round(175.0 * rate))
			cmd := exec.CommandContext(ctx, bin, "-s", strconv.Itoa(wpm), "--stdin")
			cmd.Stdin = strings.NewReader(text)
			return cmd.Run()
		}
	}
	return errors.New("未找到本机语音引擎：请安装 speech-dispatcher (spd-say) 或 espeak-ng")
}

func (linuxTTS) playAudio(ctx context.Context, audio []byte, format string, rate float64) error {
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

	players := [][]string{
		{"ffplay", "-nodisp", "-autoexit", "-loglevel", "quiet", path},
		{"mpv", "--no-video", "--really-quiet", path},
		{"paplay", path},
		{"aplay", "-q", path},
	}
	for _, p := range players {
		if _, err := exec.LookPath(p[0]); err != nil {
			continue
		}
		return exec.CommandContext(ctx, p[0], p[1:]...).Run()
	}
	return errors.New("未找到本机音频播放器：请安装 ffplay、mpv 或 paplay")
}
