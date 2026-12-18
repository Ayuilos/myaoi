//go:build darwin && !ios

package main

import (
	"context"
	"errors"
	"math"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
)

const (
	avfAudioPath     = "/System/Library/Frameworks/AVFAudio.framework/AVFAudio"
	avFoundationPath = "/System/Library/Frameworks/AVFoundation.framework/AVFoundation"
)

var (
	macTTSOnce     sync.Once
	macTTSErr      error
	msgSetFloat32  func(obj objc.ID, sel objc.SEL, v float32)
	msgAudioInit   func(obj objc.ID, sel objc.SEL, data objc.ID, errPtr *objc.ID) objc.ID
)

func loadMacTTS() error {
	macTTSOnce.Do(func() {
		if err := loadMac(); err != nil {
			macTTSErr = err
			return
		}
		if _, err := purego.Dlopen(avfAudioPath, purego.RTLD_LAZY|purego.RTLD_GLOBAL); err != nil {
			if _, err2 := purego.Dlopen(avFoundationPath, purego.RTLD_LAZY|purego.RTLD_GLOBAL); err2 != nil {
				macTTSErr = err
				return
			}
		}
		libObjC, err := purego.Dlopen(libObjCPath, purego.RTLD_LAZY|purego.RTLD_GLOBAL)
		if err != nil {
			macTTSErr = err
			return
		}
		sym, err := purego.Dlsym(libObjC, "objc_msgSend")
		if err != nil {
			macTTSErr = err
			return
		}
		purego.RegisterFunc(&msgSetFloat32, sym)
		purego.RegisterFunc(&msgAudioInit, sym)
	})
	return macTTSErr
}

// macAVSpeechRate converts Myaoi's human multiplier (0.75..1.5, default 1.0)
// to Apple's AVSpeechUtterance rate scale where DefaultSpeechRate is 0.5.
func macAVSpeechRate(rate float64) float32 {
	if rate <= 0 {
		rate = 1.0
	}
	v := 0.50 + (rate-1.0)*0.24
	v = math.Max(0.25, math.Min(0.72, v))
	return float32(v)
}

type macTTS struct{}

func newPlatformTTS() platformTTS { return macTTS{} }

func (macTTS) supportsSystemTTS() bool {
	return loadMacTTS() == nil && class("AVSpeechSynthesizer") != 0
}

func (macTTS) listSystemVoices() []systemVoiceInfo {
	if loadMacTTS() != nil {
		return nil
	}
	var out []systemVoiceInfo
	withPool(func() {
		cls := class("AVSpeechSynthesisVoice")
		if cls == 0 {
			return
		}
		arr := cls.Send(sel("speechVoices"))
		if arr == 0 {
			return
		}
		n := objc.Send[uint](arr, sel("count"))
		out = make([]systemVoiceInfo, 0, n)
		for i := range n {
			v := arr.Send(sel("objectAtIndex:"), i)
			if v == 0 {
				continue
			}
			id := goString(v.Send(sel("identifier")))
			name := goString(v.Send(sel("name")))
			lang := goString(v.Send(sel("language")))
			if id == "" || name == "" {
				continue
			}
			out = append(out, systemVoiceInfo{ID: id, Name: name, Language: lang})
		}
	})
	sort.Slice(out, func(i, j int) bool {
		if out[i].Language != out[j].Language {
			return out[i].Language < out[j].Language
		}
		return out[i].Name < out[j].Name
	})
	return out
}

func (macTTS) speakSystem(ctx context.Context, text, langBCP47, voiceID string, rate float64) error {
	if err := loadMacTTS(); err != nil {
		return err
	}
	synthCls := class("AVSpeechSynthesizer")
	uttCls := class("AVSpeechUtterance")
	voiceCls := class("AVSpeechSynthesisVoice")
	if synthCls == 0 || uttCls == 0 {
		return errors.ErrUnsupported
	}

	var synth objc.ID
	withPool(func() {
		synth = synthCls.Send(sel("alloc")).Send(sel("init"))
		if synth == 0 {
			return
		}
		utt := uttCls.Send(sel("speechUtteranceWithString:"), nsString(text))
		if utt == 0 {
			synth.Send(sel("release"))
			synth = 0
			return
		}
		msgSetFloat32(utt, sel("setRate:"), macAVSpeechRate(rate))
		if voiceCls != 0 {
			var v objc.ID
			if strings.TrimSpace(voiceID) != "" {
				v = voiceCls.Send(sel("voiceWithIdentifier:"), nsString(voiceID))
			}
			if v == 0 && strings.TrimSpace(langBCP47) != "" {
				v = voiceCls.Send(sel("voiceWithLanguage:"), nsString(langBCP47))
			}
			if v != 0 {
				utt.Send(sel("setVoice:"), v)
			}
		}
		synth.Send(sel("speakUtterance:"), utt)
	})
	if synth == 0 {
		return errors.New("无法初始化 macOS 系统语音合成器")
	}
	defer func() {
		withPool(func() {
			synth.Send(sel("stopSpeakingAtBoundary:"), uintptr(0))
			synth.Send(sel("release"))
		})
	}()

	// Wait briefly for AVSpeechSynthesizer to transition into isSpeaking, then
	// poll until finished or canceled.
	startAt := time.Now()
	seenSpeaking := false
	ticker := time.NewTicker(60 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
			speaking := false
			withPool(func() {
				speaking = objc.Send[bool](synth, sel("isSpeaking"))
			})
			if speaking {
				seenSpeaking = true
				continue
			}
			if seenSpeaking || time.Since(startAt) > 450*time.Millisecond {
				return nil
			}
		}
	}
}

func (macTTS) playAudio(ctx context.Context, audio []byte, format string, rate float64) error {
	if len(audio) == 0 {
		return nil
	}
	if err := loadMacTTS(); err != nil {
		return err
	}
	playerCls := class("AVAudioPlayer")
	dataCls := class("NSData")
	if playerCls == 0 || dataCls == 0 {
		return errors.ErrUnsupported
	}

	var player objc.ID
	var initErr error
	withPool(func() {
		nsData := dataCls.Send(sel("dataWithBytes:length:"), uintptr(unsafe.Pointer(&audio[0])), uintptr(len(audio)))
		runtime.KeepAlive(audio)
		if nsData == 0 {
			initErr = errors.New("无法加载音频缓冲区")
			return
		}
		var errID objc.ID
		alloc := playerCls.Send(sel("alloc"))
		player = msgAudioInit(alloc, sel("initWithData:error:"), nsData, &errID)
		if player == 0 {
			if errID != 0 {
				initErr = errors.New(goString(errID.Send(sel("localizedDescription"))))
			} else {
				initErr = errors.New("macOS 音频播放器初始化失败")
			}
			return
		}
		if rate > 0 && math.Abs(rate-1.0) > 0.02 {
			player.Send(sel("setEnableRate:"), uintptr(1))
			r := float32(math.Max(0.5, math.Min(2.0, rate)))
			msgSetFloat32(player, sel("setRate:"), r)
		}
		player.Send(sel("prepareToPlay"))
		if !objc.Send[bool](player, sel("play")) {
			player.Send(sel("release"))
			player = 0
			initErr = errors.New("音频播放启动失败")
		}
	})
	if initErr != nil {
		return initErr
	}
	if player == 0 {
		return errors.New("音频播放启动失败")
	}
	defer func() {
		withPool(func() {
			player.Send(sel("stop"))
			player.Send(sel("release"))
		})
	}()

	ticker := time.NewTicker(60 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
			playing := false
			withPool(func() {
				playing = objc.Send[bool](player, sel("isPlaying"))
			})
			if !playing {
				return nil
			}
		}
	}
}
