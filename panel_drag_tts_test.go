package main

import (
	"context"
	"sync"
	"testing"
	"time"

	core "github.com/ayuilos/myaoi/internal/core"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

type fakePlatformTTS struct {
	mu        sync.Mutex
	voices    []systemVoiceInfo
	spoken    []string
	startedCh chan struct{}
	blockCh   chan struct{}
}

func (f *fakePlatformTTS) notifyStarted() {
	if f.startedCh != nil {
		select {
		case f.startedCh <- struct{}{}:
		default:
		}
	}
}

func (f *fakePlatformTTS) supportsSystemTTS() bool { return true }
func (f *fakePlatformTTS) listSystemVoices() []systemVoiceInfo {
	return f.voices
}
func (f *fakePlatformTTS) speakSystem(ctx context.Context, text, langBCP47, voiceID string, rate float64) error {
	f.mu.Lock()
	f.spoken = append(f.spoken, text)
	ch := f.blockCh
	f.mu.Unlock()
	f.notifyStarted()
	if ch != nil {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ch:
		}
	}
	return nil
}
func (f *fakePlatformTTS) playAudio(ctx context.Context, audio []byte, format string, rate float64) error {
	f.mu.Lock()
	f.spoken = append(f.spoken, "audio:"+format)
	ch := f.blockCh
	f.mu.Unlock()
	f.notifyStarted()
	if ch != nil {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ch:
		}
	}
	return nil
}

func TestResolvePanelPositionClampingAndDefault(t *testing.T) {
	d1 := mygo.Display{
		Bounds:   mygo.Rectangle{X: 0, Y: 0, Width: 1440, Height: 900},
		WorkArea: mygo.Rectangle{X: 0, Y: 25, Width: 1440, Height: 875},
	}
	d2 := mygo.Display{
		Bounds:   mygo.Rectangle{X: 1440, Y: 0, Width: 1920, Height: 1080},
		WorkArea: mygo.Rectangle{X: 1440, Y: 25, Width: 1920, Height: 1055},
	}

	// Default (no custom pos) centers in upper-quarter of primary work area.
	x, y, _ := resolvePanelPosition(false, 0, 0, 680, 148, d1, []mygo.Display{d1, d2})
	if x != 380 || y != 25+(875-panelHeight)/4 {
		t.Fatalf("default pos = (%d, %d), want (%d, %d)", x, y, 380, 25+(875-panelHeight)/4)
	}

	// Custom pos on second display is preserved.
	x, y, _ = resolvePanelPosition(true, 1600, 200, 680, 148, d1, []mygo.Display{d1, d2})
	if x != 1600 || y != 200 {
		t.Fatalf("second display pos = (%d, %d), want (1600, 200)", x, y)
	}

	// Unplugged second display clamps back into primary display work area.
	x, y, _ = resolvePanelPosition(true, 2600, 999, 680, 148, d1, []mygo.Display{d1})
	if x < d1.WorkArea.X || x+680 > d1.WorkArea.X+d1.WorkArea.Width || y < d1.WorkArea.Y || y+148 > d1.WorkArea.Y+d1.WorkArea.Height {
		t.Fatalf("unplugged display pos not clamped into primary WorkArea: (%d, %d)", x, y)
	}
}

func TestPanelPinTTSShortcutsEscapeAndIslandBackground(t *testing.T) {
	h := newHarness(t, testConfig(), newSecrets("provider.openai", "sk"))
	tt := h.tt
	a := h.a
	p := a.panel

	ft := &fakePlatformTTS{
		voices:  []systemVoiceInfo{{ID: "com.apple.voice.zh", Name: "Tingting", Language: "zh-CN"}},
		blockCh: make(chan struct{}),
	}
	a.tts = newTTSController(a, ft)

	// Populate source and run translation.
	p.input.Set("ephemeral")
	h.stream = func(_ context.Context, _ core.ChatRequest, onDelta func(string)) error {
		onDelta("短暂的")
		return nil
	}
	a.run()
	h.idle()
	tt.Frame()

	// Pin toggle (Cmd+P)
	if p.pinned.Peek() {
		t.Fatal("panel should start unpinned")
	}
	a.togglePanelPin()
	tt.Frame()
	if !p.pinned.Peek() {
		t.Fatal("togglePanelPin did not pin panel")
	}

	// Start speaking result (Cmd+S)
	a.toggleSpeakResult()
	tt.Frame()
	if !a.tts.isSpeaking() || p.speakingTarget.Peek() != "result" {
		t.Fatalf("expected active TTS on result, speaking=%v target=%q", a.tts.isSpeaking(), p.speakingTarget.Peek())
	}

	// 1st Esc while speaking must stop TTS without unpinning or hiding panel.
	a.escape()
	tt.Frame()
	if a.tts.isSpeaking() || p.speakingTarget.Peek() != "" {
		t.Fatalf("1st Esc should stop TTS, speaking=%v target=%q", a.tts.isSpeaking(), p.speakingTarget.Peek())
	}
	if !p.pinned.Peek() {
		t.Fatal("1st Esc while speaking should not unpin panel")
	}

	// 2nd Esc while idle + pinned must unpin first.
	a.escape()
	tt.Frame()
	if p.pinned.Peek() {
		t.Fatal("Esc while idle+pinned should unpin panel")
	}

	// Start speaking source (Cmd+Shift+S) and verify Dynamic Island takes over
	// when the panel hides in background.
	di := newDynamicIsland(a)
	di.supported = true
	di.mode = core.DynamicIslandModeFloating
	di.panelVisible = true
	a.island = di

	a.toggleSpeakSource()
	tt.Frame()
	if p.speakingTarget.Peek() != "source" {
		t.Fatalf("expected speaking source, got %q", p.speakingTarget.Peek())
	}
	di.setPanelVisible(false)
	if di.phase != islandSpeaking {
		t.Fatalf("island phase = %v, want islandSpeaking", di.phase)
	}
	if !di.shouldBeVisible() {
		t.Fatal("island should be visible when panel hides during active speech")
	}
	di.setHovered(true)
	if !di.shouldBeExpanded() {
		t.Fatal("island should expand on hover during islandSpeaking")
	}

	// Clean up speech
	a.stopTTS()
	tt.Frame()
	if di.phase != islandHidden {
		t.Fatalf("island phase after stopTTS = %v, want islandHidden", di.phase)
	}

	// Reactive hygiene check on updated panel view.
	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("panel untracked reads: %q", u)
	}
	if e := tt.StaticEffects(); len(e) > 0 {
		t.Errorf("panel static effects: %q", e)
	}
	if w := tt.OwnedWrites(); len(w) > 0 {
		t.Errorf("panel owned writes: %q", w)
	}

	// Settings Providers tab reactive hygiene check with TTS scene routing section.
	a.settings = newSettingsState(a)
	a.settings.tab.Set(tabProviders)
	stTester := ui.NewTester(a.settingsView, settingsWidth, settingsHeight)
	defer stTester.Close()
	stTester.Frame()

	// Switch TTS engine to AI and back to System
	a.settings.ttsEngine.Set(1)
	stTester.Frame()
	if a.config().EffectiveTTSSettings().Engine != core.TTSAI {
		t.Fatalf("TTS engine did not persist as ai: %q", a.config().TTSEngine)
	}
	a.settings.ttsEngine.Set(0)
	stTester.Frame()
	if a.config().EffectiveTTSSettings().Engine != core.TTSSystem {
		t.Fatalf("TTS engine did not persist as system: %q", a.config().TTSEngine)
	}

	// Toggle local AI TTS audio cache off and back on -> persists TTSCacheDisabled.
	if !a.config().EffectiveTTSSettings().CacheEnabled() {
		t.Fatal("TTS audio cache should be enabled by default")
	}
	a.settings.ttsCacheAudio.Set(false)
	stTester.Frame()
	if a.config().EffectiveTTSSettings().CacheEnabled() {
		t.Fatal("TTS audio cache did not persist as disabled")
	}
	a.settings.ttsCacheAudio.Set(true)
	stTester.Frame()
	if !a.config().EffectiveTTSSettings().CacheEnabled() {
		t.Fatal("TTS audio cache did not persist as re-enabled")
	}

	close(ft.blockCh)
	time.Sleep(10 * time.Millisecond)

	if u := stTester.Untracked(); len(u) > 0 {
		t.Errorf("settings untracked reads: %q", u)
	}
	if e := stTester.StaticEffects(); len(e) > 0 {
		t.Errorf("settings static effects: %q", e)
	}
	if w := stTester.OwnedWrites(); len(w) > 0 {
		t.Errorf("settings owned writes: %q", w)
	}
}

func TestPanelBlurGuardAndPinInvariant(t *testing.T) {
	h := newHarness(t, testConfig(), newSecrets("provider.openai", "sk"))
	a := h.a
	p := a.panel

	now := time.Now()
	// Normal idle unpinned panel should not ignore blur.
	if ignore, refocus := a.shouldIgnorePanelBlur(now); ignore || refocus {
		t.Fatalf("idle unpinned blur = (%v, %v), want (false, false)", ignore, refocus)
	}

	// Pinned panel ignores blur without refocusing.
	a.setPanelPinned(true)
	if ignore, refocus := a.shouldIgnorePanelBlur(now); !ignore || refocus {
		t.Fatalf("pinned blur = (%v, %v), want (true, false)", ignore, refocus)
	}

	// Idle Esc unpins a pinned panel and hides.
	a.escape()
	if p.pinned.Peek() {
		t.Fatal("escape() should unpin a pinned panel")
	}

	// Active summon ignores blur without refocusing.
	gen, _ := a.beginSummon()
	if ignore, refocus := a.shouldIgnorePanelBlur(now); !ignore || refocus {
		t.Fatalf("summoning blur = (%v, %v), want (true, false)", ignore, refocus)
	}
	a.finishSummon(gen)

	// Within 150ms of show, transient blur is ignored and requests refocus.
	a.lastPanelShowAt = now
	if ignore, refocus := a.shouldIgnorePanelBlur(now.Add(50 * time.Millisecond)); !ignore || !refocus {
		t.Fatalf("within-settle blur = (%v, %v), want (true, true)", ignore, refocus)
	}
	// At/after 150ms, normal blur hides the panel.
	if ignore, refocus := a.shouldIgnorePanelBlur(now.Add(150 * time.Millisecond)); ignore || refocus {
		t.Fatalf("post-settle blur = (%v, %v), want (false, false)", ignore, refocus)
	}
	// Clearing lastPanelShowAt (as hide does) immediately disables settle guard.
	a.lastPanelShowAt = time.Time{}
	if ignore, refocus := a.shouldIgnorePanelBlur(now); ignore || refocus {
		t.Fatalf("after hide blur = (%v, %v), want (false, false)", ignore, refocus)
	}
}

func TestPanelResetAnimEasingAndDuration(t *testing.T) {
	if got := easePanelReset(-0.5); got != 0 {
		t.Fatalf("easePanelReset(-0.5) = %v, want 0", got)
	}
	if got := easePanelReset(0); got != 0 {
		t.Fatalf("easePanelReset(0) = %v, want 0", got)
	}
	if got := easePanelReset(1); got != 1 {
		t.Fatalf("easePanelReset(1) = %v, want 1", got)
	}
	if got := easePanelReset(1.5); got != 1 {
		t.Fatalf("easePanelReset(1.5) = %v, want 1", got)
	}
	prev := 0.0
	for i := 1; i < 20; i++ {
		cur := easePanelReset(float64(i) / 20.0)
		if cur <= prev || cur >= 1 {
			t.Fatalf("easePanelReset not strictly monotonic at step %d: prev=%v cur=%v", i, prev, cur)
		}
		prev = cur
	}
	if mid := easePanelReset(0.5); mid <= 0.9 {
		t.Fatalf("easePanelReset(0.5) = %v, want > 0.9 for crisp ease-out", mid)
	}

	if d := panelResetAnimDuration(core.MotionStyleOff, 400, 300); d != 0 {
		t.Fatalf("MotionStyleOff duration = %v, want 0", d)
	}
	if d := panelResetAnimDuration(core.MotionStyleSilk, 1, 1); d != 0 {
		t.Fatalf("sub-2px distance duration = %v, want 0", d)
	}
	if d := panelResetAnimDuration(core.MotionStyleMinimal, 400, 300); d != 150*time.Millisecond {
		t.Fatalf("MotionStyleMinimal duration = %v, want 150ms", d)
	}
	dShort := panelResetAnimDuration(core.MotionStyleSilk, 60, 0)
	dLong := panelResetAnimDuration(core.MotionStyleSilk, 800, 400)
	if dShort < 190*time.Millisecond || dShort > 280*time.Millisecond {
		t.Fatalf("silk short duration = %v, want in [190ms, 280ms]", dShort)
	}
	if dLong != 280*time.Millisecond {
		t.Fatalf("silk long duration = %v, want capped at 280ms", dLong)
	}
	if dLong <= dShort {
		t.Fatalf("silk duration did not scale with distance: short=%v long=%v", dShort, dLong)
	}
}

func TestTranslateThenSpeakPipelineStageFeedbackAndDynamicIsland(t *testing.T) {
	cfg := testConfig()
	speakFlow := core.Flow{
		ID: "custom.translate_then_speak", Name: "翻译并朗读", Description: "先翻译再朗读", Input: core.MediaText, Enabled: true,
		Stages: []core.FlowStage{
			{ID: "s1", Steps: []core.FlowStep{{ID: "tr", Name: "翻译", Block: "translate"}}},
			{ID: "s2", Steps: []core.FlowStep{{ID: "sp", Name: "语音朗读", Block: "speak"}}},
		},
	}
	cfg.Flows = []core.Flow{speakFlow}
	h := newHarness(t, cfg, newSecrets("provider.openai", "sk"))
	tt := h.tt
	a := h.a
	p := a.panel

	ft := &fakePlatformTTS{
		voices:    []systemVoiceInfo{{ID: "com.apple.voice.zh", Name: "Tingting", Language: "zh-CN"}},
		startedCh: make(chan struct{}, 4),
		blockCh:   make(chan struct{}),
	}
	a.tts = newTTSController(a, ft)
	di := newDynamicIsland(a)
	di.supported = true
	di.mode = core.DynamicIslandModeFloating
	di.panelVisible = true
	a.island = di

	h.stream = func(_ context.Context, _ core.ChatRequest, onDelta func(string)) error {
		onDelta("早上好")
		return nil
	}
	p.input.Set("Good morning")
	a.useTemplate(speakFlow.ID)

	// Wait until Stage 2 (speak) actually enters playback.
	select {
	case <-ft.startedCh:
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for pipeline speak step to start")
	}
	// Pump queued UI posts from EventStepStart and ttsController.start.
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		tt.Frame()
		if p.speakingTarget.Peek() == "flow:sp" && p.result.Peek() == "早上好" {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	tt.Frame()

	// 1. Pipeline must still be in Stage 2 (running), NOT prematurely completed.
	if !p.busy.Peek() || !p.hereBusy.Peek() {
		t.Fatalf("pipeline finished prematurely before speech completed: busy=%v hereBusy=%v", p.busy.Peek(), p.hereBusy.Peek())
	}
	if p.result.Peek() != "早上好" {
		t.Fatalf("result during speak stage = %q, want 早上好", p.result.Peek())
	}
	out := p.outputs.Peek()[p.keyPeek()]
	if len(out.steps) != 2 || out.steps[0].status != "done" || out.steps[1].status != "running" {
		t.Fatalf("unexpected step statuses during speak stage: %+v", out.steps)
	}

	// 2. Panel UI must clearly show speaking stage status, step pill feedback, and active stop pill.
	if !tt.HasText("正在朗读…") {
		t.Fatalf("missing speaking status in panel header: %q", tt.Texts())
	}
	if !tt.HasText("② 语音朗读 · 朗读中…") {
		t.Fatalf("missing speaking suffix on step pill: %q", tt.Texts())
	}
	if _, ok := tt.Find("停止朗读"); !ok {
		t.Fatalf("missing active 停止朗读 button in result header: %q", tt.Texts())
	}

	// 3. Closing the panel while Stage 2 is speaking must immediately surface Dynamic Island with speaking feedback.
	a.hide()
	tt.Frame()
	if !di.shouldBeVisible() {
		t.Fatalf("Dynamic Island not visible after hiding panel during speak stage: phase=%v visible=%v", di.phase, di.panelVisible)
	}
	if got := di.wingTagSig.Peek(); got != "朗读中" {
		t.Fatalf("Dynamic Island wing tag = %q, want 朗读中", got)
	}

	// 4. Re-opening panel and stopping speech via 停止朗读 finishes Stage 2 cleanly without marking translation stopped.
	a.show()
	tt.Frame()
	if err := tt.Click("停止朗读"); err != nil {
		t.Fatalf("click 停止朗读 failed: %v", err)
	}
	h.idle()
	tt.Frame()
	if p.busy.Peek() || p.hereStopped.Peek() {
		t.Fatalf("stopping final speak stage should finish cleanly: busy=%v stopped=%v", p.busy.Peek(), p.hereStopped.Peek())
	}
	if p.result.Peek() != "早上好" {
		t.Fatalf("translation lost after stopping speak stage: %q", p.result.Peek())
	}
	out = p.outputs.Peek()[p.keyPeek()]
	if len(out.steps) != 2 || out.steps[1].status != "done" {
		t.Fatalf("speak step should be done after clean stop: %+v", out.steps)
	}

	// 5. Persistent background speech fallback: if speech starts while islandRunning and
	// onRunDone clears while panel is visible, hiding the panel must transition to islandSpeaking.
	di.panelVisible = true
	di.onRunStart(islandRunInfo{Gen: 99, Kind: islandRunText, WingTag: "译中", Title: "翻译"})
	di.startSpeaking(42, "正在朗读", "系统离线语音", "背景朗读文本", ttsPhasePlaying)
	di.onRunDone(99, "背景朗读文本", time.Second)
	di.setPanelVisible(false)
	if di.phase != islandSpeaking || !di.shouldBeVisible() {
		t.Fatalf("island did not resume islandSpeaking after hiding panel: phase=%v visible=%v", di.phase, di.shouldBeVisible())
	}
	di.finishSpeaking(42)
	if di.phase != islandHidden {
		t.Fatalf("island phase after finishSpeaking = %v, want islandHidden", di.phase)
	}

	close(ft.blockCh)

	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("panel untracked reads: %q", u)
	}
	if e := tt.StaticEffects(); len(e) > 0 {
		t.Errorf("panel static effects: %q", e)
	}
	if w := tt.OwnedWrites(); len(w) > 0 {
		t.Errorf("panel owned writes: %q", w)
	}
}
