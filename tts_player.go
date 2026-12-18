package main

import (
	"context"
	"errors"
	"strings"
	"sync"
	"time"

	core "github.com/ayuilos/myaoi/internal/core"
	"github.com/ayuilos/myaoi/locales"
)

type systemVoiceInfo struct {
	ID       string
	Name     string
	Language string
}

// platformTTS is implemented natively per OS (tts_darwin.go, tts_windows.go,
// tts_linux.go) without cgo, and faked in tests.
type platformTTS interface {
	supportsSystemTTS() bool
	listSystemVoices() []systemVoiceInfo
	speakSystem(ctx context.Context, text, langBCP47, voiceID string, rate float64) error
	playAudio(ctx context.Context, audio []byte, format string, rate float64) error
}

const (
	ttsPhaseSynthesizing = "synthesizing"
	ttsPhasePlaying      = "playing"
)

// ttsController coordinates single-active speech playback across the panel,
// settings preview, pipeline speak blocks, Dynamic Island, and IPC/CLI/MCP.
type ttsController struct {
	a    *app
	plat platformTTS

	mu     sync.Mutex
	gen    uint64
	active bool
	target string
	phase  string
	cancel context.CancelFunc
	doneCh chan struct{}
}

func newTTSController(a *app, plat platformTTS) *ttsController {
	if plat == nil {
		plat = newPlatformTTS()
	}
	return &ttsController{a: a, plat: plat}
}

func (tc *ttsController) isSpeaking() bool {
	if tc == nil {
		return false
	}
	tc.mu.Lock()
	defer tc.mu.Unlock()
	return tc.active
}

func (tc *ttsController) activeTarget() string {
	if tc == nil {
		return ""
	}
	tc.mu.Lock()
	defer tc.mu.Unlock()
	if !tc.active {
		return ""
	}
	return tc.target
}

func (tc *ttsController) activePhase() string {
	if tc == nil {
		return ""
	}
	tc.mu.Lock()
	defer tc.mu.Unlock()
	if !tc.active {
		return ""
	}
	return tc.phase
}

func (tc *ttsController) listSystemVoices() []systemVoiceInfo {
	if tc == nil || tc.plat == nil {
		return nil
	}
	return tc.plat.listSystemVoices()
}

func (tc *ttsController) stop() {
	if tc == nil {
		return
	}
	tc.mu.Lock()
	cancel := tc.cancel
	tc.gen++
	tc.active = false
	tc.target = ""
	tc.phase = ""
	tc.cancel = nil
	tc.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	if tc.a != nil {
		tc.a.onPanel(func() {
			if tc.a.panel != nil {
				if tc.a.panel.speakingTarget != nil {
					tc.a.panel.speakingTarget.Set("")
				}
				if tc.a.panel.speakingPhase != nil {
					tc.a.panel.speakingPhase.Set("")
				}
			}
			if tc.a.island != nil {
				tc.a.island.stopSpeaking()
			}
		})
		tc.a.onSettings(func(st *settingsState) {
			if st.ttsPreviewing != nil {
				st.ttsPreviewing.Set(false)
			}
		})
		tc.a.onHistory(func(st *historyState) {
			if st.speakingTarget != nil {
				st.speakingTarget.Set("")
			}
			if st.speakingPhase != nil {
				st.speakingPhase.Set("")
			}
		})
	}
}

type speakOptions struct {
	Target     string
	Text       string
	Engine     string // "" follows config
	ProviderID string
	Model      string
	Voice      string
	Rate       float64 // <= 0 follows config
	Wait       bool    // block until speech finishes or ctx cancels
}

func (tc *ttsController) start(parentCtx context.Context, opts speakOptions) error {
	if tc == nil || tc.a == nil {
		return errors.New("语音播放器未就绪")
	}
	text := strings.TrimSpace(opts.Text)
	if text == "" {
		return core.ErrEmptyTTSText
	}
	cfg := tc.a.config()
	ttsCfg := cfg.EffectiveTTSSettings()
	eng := strings.ToLower(strings.TrimSpace(opts.Engine))
	if eng == "" {
		eng = ttsCfg.Engine
	}
	eng = core.NormalizeTTSEngine(eng)
	voice := strings.TrimSpace(opts.Voice)
	if voice == "" {
		voice = ttsCfg.Voice
	}
	rate := opts.Rate
	if rate <= 0 {
		rate = ttsCfg.Rate
	}
	rate = core.NormalizeTTSRate(rate)
	target := strings.TrimSpace(opts.Target)
	if target == "" {
		target = "result"
	}

	if parentCtx == nil {
		parentCtx = context.Background()
	}
	ctx, cancel := context.WithCancel(parentCtx)
	doneCh := make(chan struct{})

	initialPhase := ttsPhasePlaying
	if eng == core.TTSAI {
		initialPhase = ttsPhaseSynthesizing
	}

	tc.mu.Lock()
	prevCancel := tc.cancel
	tc.gen++
	gen := tc.gen
	tc.active = true
	tc.target = target
	tc.phase = initialPhase
	tc.cancel = cancel
	tc.doneCh = doneCh
	tc.mu.Unlock()
	if prevCancel != nil {
		prevCancel()
	}

	voiceLabel := locales.TtsEngineSystem()
	if eng == core.TTSAI {
		voiceLabel = locales.TtsEngineAI()
		if voice != "" {
			voiceLabel = voiceLabel + " · " + voice
		}
	} else if voice != "" {
		voiceLabel = voiceLabel + " · " + voice
	}

	tc.a.onPanel(func() {
		if tc.a.panel != nil {
			if tc.a.panel.speakingTarget != nil {
				tc.a.panel.speakingTarget.Set(target)
			}
			if tc.a.panel.speakingPhase != nil {
				tc.a.panel.speakingPhase.Set(initialPhase)
			}
		}
		if tc.a.island != nil {
			tc.a.island.startSpeaking(gen, locales.IslandSpeakingTitle(), voiceLabel, text, initialPhase)
		}
	})
	tc.a.onSettings(func(st *settingsState) {
		if st.ttsPreviewing != nil {
			st.ttsPreviewing.Set(target == "settings-preview")
		}
	})
	tc.a.onHistory(func(st *historyState) {
		if st.speakingTarget != nil {
			st.speakingTarget.Set(target)
		}
		if st.speakingPhase != nil {
			st.speakingPhase.Set(initialPhase)
		}
	})

	runErrCh := make(chan error, 1)
	go func() {
		defer close(doneCh)
		defer cancel()
		var err error
		if eng == core.TTSAI {
			synthCtx, synthCancel := context.WithTimeout(ctx, 45*time.Second)
			res, synthErr := tc.a.workspace().SynthesizeSpeech(synthCtx, core.SynthesizeRequest{
				Text:       text,
				ProviderID: opts.ProviderID,
				Model:      opts.Model,
				Voice:      voice,
				Rate:       rate,
			})
			synthCancel()
			if synthErr != nil {
				err = synthErr
			} else if ctx.Err() == nil {
				tc.mu.Lock()
				if tc.gen == gen {
					tc.phase = ttsPhasePlaying
				}
				tc.mu.Unlock()
				tc.a.onPanel(func() {
					tc.mu.Lock()
					same := tc.gen == gen && tc.active
					tc.mu.Unlock()
					if !same {
						return
					}
					if tc.a.panel != nil && tc.a.panel.speakingPhase != nil && tc.a.panel.speakingTarget != nil && tc.a.panel.speakingTarget.Peek() == target {
						tc.a.panel.speakingPhase.Set(ttsPhasePlaying)
					}
					if tc.a.island != nil {
						tc.a.island.updateSpeakingPhase(gen, ttsPhasePlaying)
					}
				})
				tc.a.onSettings(func(st *settingsState) {
					st.refreshTTSCacheStats(tc.a)
				})
				tc.a.onHistory(func(st *historyState) {
					tc.mu.Lock()
					same := tc.gen == gen && tc.active
					tc.mu.Unlock()
					if !same {
						return
					}
					if st.speakingPhase != nil && st.speakingTarget != nil && st.speakingTarget.Peek() == target {
						st.speakingPhase.Set(ttsPhasePlaying)
					}
				})
				err = tc.plat.playAudio(ctx, res.Audio, res.Format, rate)
			}
		} else {
			lang := core.DetectSpeechLangBCP47(text)
			err = tc.plat.speakSystem(ctx, text, lang, voice, rate)
		}

		tc.mu.Lock()
		stillCurrent := tc.gen == gen
		if stillCurrent {
			tc.active = false
			tc.target = ""
			tc.phase = ""
			tc.cancel = nil
		}
		tc.mu.Unlock()

		if stillCurrent {
			finalErr := err
			tc.a.onPanel(func() {
				if tc.a.panel != nil && tc.a.panel.speakingTarget != nil && tc.a.panel.speakingTarget.Peek() == target {
					tc.a.panel.speakingTarget.Set("")
					if tc.a.panel.speakingPhase != nil {
						tc.a.panel.speakingPhase.Set("")
					}
				}
				if tc.a.island != nil {
					tc.a.island.finishSpeaking(gen)
				}
				if finalErr != nil && !errors.Is(finalErr, context.Canceled) && ctx.Err() == nil && target != "external" && target != "settings-preview" && !strings.HasPrefix(target, "hist-win:") && tc.a.panel != nil {
					tc.a.panel.err.Set(localizeCoreError(finalErr))
				}
			})
			tc.a.onSettings(func(st *settingsState) {
				if st.ttsPreviewing != nil {
					st.ttsPreviewing.Set(false)
				}
				st.refreshTTSCacheStats(tc.a)
			})
			tc.a.onHistory(func(st *historyState) {
				if st.speakingTarget != nil && st.speakingTarget.Peek() == target {
					st.speakingTarget.Set("")
					if st.speakingPhase != nil {
						st.speakingPhase.Set("")
					}
				}
				if finalErr != nil && !errors.Is(finalErr, context.Canceled) && ctx.Err() == nil && strings.HasPrefix(target, "hist-win:") {
					st.showToast(localizeCoreError(finalErr))
				}
			})
		}
		runErrCh <- err
	}()

	if opts.Wait {
		select {
		case err := <-runErrCh:
			if errors.Is(err, context.Canceled) && parentCtx.Err() == nil {
				return nil
			}
			return err
		case <-parentCtx.Done():
			tc.stop()
			return parentCtx.Err()
		}
	}
	return nil
}
