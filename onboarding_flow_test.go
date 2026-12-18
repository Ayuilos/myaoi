package main

import (
	"context"
	"encoding/json"
	"errors"
	"runtime"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	core "github.com/ayuilos/myaoi/internal/core"
	"github.com/ayuilos/myaoi/locales"
	"github.com/egoist/mygo/ui"
)

// onboardingProviderStep mounts the onboarding view of a harness on the
// intelligence step in Simplified Chinese, as a user on a global system sees it.
func onboardingProviderStep(t *testing.T, h *harness) (*onboarding, *ui.Tester) {
	t.Helper()
	orig := onboardPreferredLanguages
	onboardPreferredLanguages = func() []string { return []string{"en-US"} }
	t.Cleanup(func() { onboardPreferredLanguages = orig })
	o := newOnboarding(h.a)
	tt := ui.NewTester(func() { h.a.onboardingView(o) }, onboardWidth, onboardHeight)
	t.Cleanup(func() { tt.SetLocale(""); tt.Close() })
	tt.SetLocale("")
	tt.SetLocale("zh-Hans")
	tt.Frame()
	o.step.Set(obStepProvider)
	tt.Frame()
	return o, tt
}

func kindIndex(t *testing.T, kind string) int {
	t.Helper()
	i := slices.IndexFunc(providerKinds, func(k core.ProviderKind) bool { return k.Kind == kind })
	if i < 0 {
		t.Fatalf("no provider kind %q", kind)
	}
	return i
}

// pump runs frames for d, long enough for debounce timers and goroutines.
func pump(tt *ui.Tester, d time.Duration) {
	deadline := time.Now().Add(d)
	for time.Now().Before(deadline) {
		tt.Frame()
		time.Sleep(20 * time.Millisecond)
	}
	tt.Frame()
}

// A gateway or catalog provider applied from a click must keep the models and
// the connection it just filled in: the kind watcher runs after the click's
// batch, and must not reload the kind's own (empty) state over them.
func TestOnboardingGatewayAndCatalogApplySurvivesFlush(t *testing.T) {
	h := newHarness(t, defaultConfig(), newSecrets())
	o, tt := onboardingProviderStep(t, h)

	models := []modelOption{
		{ID: "deepseek/deepseek-v4.1-flash"},
		{ID: "openai/gpt-6-luna"},
		{ID: "google/gemini-3.8-flash"},
	}
	o.localGateways.Set([]localGateway{{Kind: kindMagpie, ID: "magpie", Name: "Magpie", BaseURL: "http://127.0.0.1:3425/v1", Models: models}})
	tt.Frame()
	if err := tt.Click("一键接入"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Frame()
	if got := o.kind.Peek(); got != kindIndex(t, kindMagpie) {
		t.Fatalf("kind = %d, want Magpie", got)
	}
	if !o.testOK.Peek() || len(o.models.Peek()) != 3 || o.model.Peek() != "deepseek/deepseek-v4.1-flash" {
		t.Fatalf("gateway state lost after flush: ok=%v models=%d model=%q", o.testOK.Peek(), len(o.models.Peek()), o.model.Peek())
	}
	if o.base.Peek() != "http://127.0.0.1:3425/v1" {
		t.Fatalf("base = %q", o.base.Peek())
	}
	for _, want := range []string{"DeepSeek V4.1 Flash", "已连接"} {
		if !tt.HasText(want) {
			t.Errorf("missing %q in %q", want, tt.Texts())
		}
	}

	// A models.dev provider picked from the advanced list.
	o.catalogHits.Set([]catalogProvider{{ID: "zeta", Name: "ZetaAI", API: "https://api.zeta.example/v1", Models: []core.CatalogModel{{ID: "zeta-mini"}}}})
	o.catalogOpen.Set(true)
	o.advancedOpen.Set(true)
	tt.Resize(onboardWidth, 1400)
	tt.Frame()
	if err := tt.Click("ZetaAI"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Frame()
	if got := o.kind.Peek(); got != kindIndex(t, kindCustom) {
		t.Fatalf("kind = %d, want custom", got)
	}
	if o.customName.Peek() != "ZetaAI" || o.catalogID.Peek() != "zeta" || o.base.Peek() != "https://api.zeta.example/v1" || o.model.Peek() != "" {
		t.Fatalf("catalog state lost after flush: name=%q catalog=%q base=%q model=%q", o.customName.Peek(), o.catalogID.Peek(), o.base.Peek(), o.model.Peek())
	}
	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("untracked reads: %q", u)
	}
	if e := tt.StaticEffects(); len(e) > 0 {
		t.Errorf("static effects: %q", e)
	}
}

// Someone who picks OpenAI compatible, or a service of the catalog, knows the
// model they want: none is suggested or guessed, and the catalog is at hand.
func TestOnboardingCustomAndCatalogHaveNoRecommendedModels(t *testing.T) {
	h := newHarness(t, defaultConfig(), newSecrets())
	h.models = func(context.Context, core.Provider, string) ([]core.ModelOption, error) {
		return []core.ModelOption{{ID: "m-alpha"}, {ID: "m-beta"}}, nil
	}
	o, tt := onboardingProviderStep(t, h)
	if err := tt.Click("本地 / 自定义"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("OpenAI 兼容"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Frame()
	if got := o.kind.Peek(); got != kindIndex(t, kindCustom) {
		t.Fatalf("kind = %d, want custom", got)
	}
	if o.model.Peek() != "" || len(h.a.onboardingModelChoices(o, kindCustom)) != 0 {
		t.Fatalf("model %q suggested for OpenAI compatible", o.model.Peek())
	}
	if !tt.HasText("▸ 更多服务商（来自 models.dev，300+）") {
		t.Fatalf("catalog not at hand without the advanced options: %q", tt.Texts())
	}
	if tt.HasText("▸ 其他模型 / 高级选项") {
		t.Errorf("advanced options offered for OpenAI compatible: %q", tt.Texts())
	}

	o.catalogHits.Set([]catalogProvider{{ID: "groq", Name: "Groq", API: "https://api.groq.com/openai/v1", Models: []core.CatalogModel{{ID: "llama-3.1-8b-instant"}}}})
	o.catalogOpen.Set(true)
	tt.Resize(onboardWidth, 1400)
	tt.Frame()
	if err := tt.Click("Groq"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Frame()
	if o.catalogID.Peek() != "groq" || o.customName.Peek() != "Groq" || o.base.Peek() != "https://api.groq.com/openai/v1" || o.model.Peek() != "" {
		t.Fatalf("catalog pick: id=%q name=%q base=%q model=%q", o.catalogID.Peek(), o.customName.Peek(), o.base.Peek(), o.model.Peek())
	}
	if tt.HasText("Llama 3.1 8b Instant") || len(h.a.onboardingModelChoices(o, kindCustom)) != 0 {
		t.Errorf("model suggested for a catalog provider: %q", tt.Texts())
	}

	if err := tt.Click("获取模型列表"); err != nil {
		t.Fatal(err)
	}
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline) && len(o.models.Peek()) == 0; {
		tt.Frame()
		time.Sleep(20 * time.Millisecond)
	}
	tt.Frame()
	if len(o.models.Peek()) != 2 || o.model.Peek() != "" || len(h.a.onboardingModelChoices(o, kindCustom)) != 0 {
		t.Fatalf("fetched %d models, model %q, choices %d", len(o.models.Peek()), o.model.Peek(), len(h.a.onboardingModelChoices(o, kindCustom)))
	}
	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("untracked reads: %q", u)
	}
	if e := tt.StaticEffects(); len(e) > 0 {
		t.Errorf("static effects: %q", e)
	}
}

func TestOnboardingKeyAutoFetchEdgeCases(t *testing.T) {
	h := newHarness(t, defaultConfig(), newSecrets())
	var hits atomic.Int32
	var fail atomic.Bool
	h.models = func(context.Context, core.Provider, string) ([]core.ModelOption, error) {
		hits.Add(1)
		if fail.Load() {
			return nil, errors.New("401 unauthorized")
		}
		return []core.ModelOption{{ID: "m-one"}, {ID: "m-two"}}, nil
	}
	o, tt := onboardingProviderStep(t, h)
	wait := 1000 * time.Millisecond

	// A key shorter than 20 characters is not fetched.
	o.key.Set("short-key")
	pump(tt, wait)
	if n := hits.Load(); n != 0 {
		t.Fatalf("short key fetched %d times", n)
	}

	// A plausible key is fetched once, after the debounce.
	o.key.Set(strings.Repeat("a", 24))
	tt.Frame()
	if n := hits.Load(); n != 0 {
		t.Fatalf("fetched before the debounce: %d", n)
	}
	pump(tt, wait)
	if n := hits.Load(); n != 1 {
		t.Fatalf("hits = %d, want 1", n)
	}
	if len(o.models.Peek()) != 2 || !strings.Contains(o.status.Peek(), "2") {
		t.Fatalf("models %v, status %q", o.models.Peek(), o.status.Peek())
	}

	// Rapid typing fetches only the last key.
	for _, k := range []string{strings.Repeat("b", 21), strings.Repeat("b", 22), strings.Repeat("b", 23)} {
		o.key.Set(k)
		tt.Frame()
		time.Sleep(100 * time.Millisecond)
		tt.Frame()
	}
	pump(tt, wait)
	if n := hits.Load(); n != 2 {
		t.Fatalf("hits = %d after rapid typing, want 2", n)
	}

	// A key the sign-in just fetched itself is not fetched again.
	oauth := strings.Repeat("c", 30)
	o.skipAutoFetchKey = oauth
	o.key.Set(oauth)
	pump(tt, wait)
	if n := hits.Load(); n != 2 {
		t.Fatalf("OAuth key fetched again: hits = %d", n)
	}

	// Leaving the step cancels a fetch still waiting.
	o.key.Set(strings.Repeat("d", 25))
	tt.Frame()
	o.step.Set(obStepShortcuts)
	pump(tt, wait)
	if n := hits.Load(); n != 2 {
		t.Fatalf("fetched after leaving the step: hits = %d", n)
	}

	// Coming back with the key already there does not fetch it.
	o.step.Set(obStepProvider)
	pump(tt, wait)
	if n := hits.Load(); n != 2 {
		t.Fatalf("remount fetched: hits = %d", n)
	}
	if got := o.kind.Peek(); got != kindIndex(t, kindOpenAI) {
		t.Fatalf("remount changed the kind: %d", got)
	}
	if o.key.Peek() != strings.Repeat("d", 25) {
		t.Fatalf("remount lost the key: %q", o.key.Peek())
	}

	// A failing silent fetch stays quiet.
	fail.Store(true)
	o.status.Set("")
	o.statusErr.Set(false)
	o.key.Set(strings.Repeat("e", 26))
	pump(tt, wait)
	if n := hits.Load(); n != 3 {
		t.Fatalf("hits = %d, want 3", n)
	}
	if o.status.Peek() != "" || o.statusErr.Peek() {
		t.Fatalf("silent failure reported: %q err=%v", o.status.Peek(), o.statusErr.Peek())
	}

	// Switching provider drops the pending fetch of the old one.
	fail.Store(false)
	o.key.Set(strings.Repeat("f", 27))
	tt.Frame()
	o.kind.Set(kindIndex(t, kindGemini))
	pump(tt, wait)
	if n := hits.Load(); n != 3 {
		t.Fatalf("fetched after a provider switch: hits = %d", n)
	}
	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("untracked reads: %q", u)
	}
	if e := tt.StaticEffects(); len(e) > 0 {
		t.Errorf("static effects: %q", e)
	}
}

func TestOnboardingScrollCenteringAndOverflow(t *testing.T) {
	h := newHarness(t, defaultConfig(), newSecrets())
	o, tt := onboardingProviderStep(t, h)

	// The title sits as far below the progress dots as the quiet footer row of
	// the lower card sits above the buttons: the collapsed step is centered.
	title, ok := tt.Find("选择智能引擎")
	if !ok {
		t.Fatalf("no title in %q", tt.Texts())
	}
	test, ok := tt.Find("测试连接")
	if !ok {
		t.Fatalf("no test button in %q", tt.Texts())
	}
	back, ok := tt.Find("上一步")
	if !ok {
		t.Fatalf("no back button in %q", tt.Texts())
	}
	top := title.Y - 50
	bottom := back.Y - 14 - (test.Y + test.H + 14)
	t.Logf("title.Y=%.1f test bottom=%.1f back.Y=%.1f top gap=%.1f bottom gap=%.1f", title.Y, test.Y+test.H, back.Y, top, bottom)
	if top < 0 || bottom < 0 {
		t.Fatalf("collapsed step is clipped: top gap %.1f, bottom gap %.1f", top, bottom)
	}

	// Opening the advanced options overflows: the content starts at the top
	// and nothing above it is cut off.
	if err := tt.Click("其他模型 / 高级选项"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	title2, ok := tt.Find("选择智能引擎")
	if !ok {
		t.Fatalf("no title after opening advanced: %q", tt.Texts())
	}
	if title2.Y < 50 {
		t.Fatalf("title cut off at the top when overflowing: y=%.1f", title2.Y)
	}
	if err := tt.Click("其他模型 / 高级选项"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()

	for _, step := range visibleOnboardSteps() {
		o.step.Set(step)
		tt.Frame()
		tt.Frame()
	}
	// Dots: one per visible step.
	want := 4
	if runtime.GOOS == "darwin" {
		want = 5
	}
	if got := len(visibleOnboardSteps()); got != want {
		t.Fatalf("visible steps = %d, want %d", got, want)
	}
	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("untracked reads: %q", u)
	}
	if e := tt.StaticEffects(); len(e) > 0 {
		t.Errorf("static effects: %q", e)
	}
}

func TestOnboardingModelTitle(t *testing.T) {
	for id, want := range map[string]string{
		"claude-opus-5-5":              "Claude Opus 5.5",
		"agy-cli/claude-sonnet-5-5":    "Claude Sonnet 5.5",
		"deepseek/deepseek-v4.1-flash": "DeepSeek V4.1 Flash",
		"openai/gpt-6-luna":            "GPT 6 Luna",
		"google/gemini-3.8-flash:free": "Gemini 3.8 Flash",
		"été-modèle":                   "Été Modèle",
		"":                             "",
	} {
		if got := onboardingModelTitle(id); got != want {
			t.Errorf("onboardingModelTitle(%q) = %q, want %q", id, got, want)
		}
	}
}

// A provider saved without a model (the default config's OpenAI) opens the
// guide with its recommended fast model chosen, so Save never lacks one.
func TestOnboardingSavedProviderWithoutModelGetsRecommendation(t *testing.T) {
	h := newHarness(t, defaultConfig(), newSecrets())
	if p, ok := h.a.config().Provider(h.a.config().TextProvider); !ok || p.Model != "" {
		t.Fatalf("test needs a saved provider without a model: %+v", p)
	}
	o := newOnboarding(h.a)
	if got := o.model.Peek(); got != "gpt-6-luna" {
		t.Fatalf("model = %q, want the recommended gpt-6-luna", got)
	}
}

func TestOnboardingLocalGatewayDedupAndLocalCards(t *testing.T) {
	cfg := testConfig()
	cfg.Providers = append(cfg.Providers, core.Provider{ID: "magpie", Kind: kindMagpie, Name: "Magpie", BaseURL: core.MagpieDefaultBaseURL, Model: "m"})
	h := newHarness(t, cfg, newSecrets("provider.openai", "sk"))
	h.models = func(context.Context, core.Provider, string) ([]core.ModelOption, error) {
		return nil, errors.New("nothing listens")
	}
	o, tt := onboardingProviderStep(t, h)
	o.localGateways.Set([]localGateway{
		{Kind: kindMagpie, ID: "magpie", Name: "Magpie", BaseURL: core.MagpieDefaultBaseURL, Models: []modelOption{{ID: "x"}}},
		{Kind: kindOllama, ID: "ollama", CatalogID: "ollama", Name: "Ollama", BaseURL: "http://127.0.0.1:11434/v1",
			Models: []modelOption{{ID: "nomic-embed-text:latest"}, {ID: "qwen3:8b"}}},
	})
	tt.Frame()
	// Magpie is already a provider: only Ollama is offered.
	if tt.HasText("检测到本机正在运行 Magpie") {
		t.Errorf("configured Magpie offered again: %q", tt.Texts())
	}
	if !tt.HasText("检测到本机正在运行 Ollama") {
		t.Fatalf("Ollama not offered: %q", tt.Texts())
	}
	if err := tt.Click("本地 / 自定义"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	for _, want := range []string{"Ollama", "LM Studio", "Magpie", "OpenAI 兼容", "运行中"} {
		if !tt.HasText(want) {
			t.Errorf("missing %q in %q", want, tt.Texts())
		}
	}
	// The first local card is the running Ollama: connected at once, so no offer.
	if tt.HasText("检测到本机正在运行 Ollama") {
		t.Errorf("connected runtime still offered: %q", tt.Texts())
	}
	if err := tt.Click("海外"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("检测到本机正在运行 Ollama") {
		t.Fatalf("Ollama not offered again once left: %q", tt.Texts())
	}
	if err := tt.Click("一键接入"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Frame()
	if got := o.kind.Peek(); got != kindIndex(t, kindOllama) {
		t.Fatalf("kind = %d, want Ollama", got)
	}
	if o.model.Peek() != "qwen3:8b" {
		t.Fatalf("model = %q, want the chat model, not the embedding", o.model.Peek())
	}
	if tt.HasText("检测到本机正在运行 Ollama") {
		t.Errorf("connected runtime still offered: %q", tt.Texts())
	}

	// Choosing another local card by hand connects it from discovery.
	if err := tt.Click("Magpie"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Frame()
	if !o.testOK.Peek() || len(o.models.Peek()) != 1 {
		t.Fatalf("Magpie card not connected from discovery: ok=%v models=%v", o.testOK.Peek(), o.models.Peek())
	}
	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("untracked reads: %q", u)
	}
	if e := tt.StaticEffects(); len(e) > 0 {
		t.Errorf("static effects: %q", e)
	}
}

// A language pack made later (by AI) is a language of the guide, and opening
// the guide with it chosen must not reset it to the system's.
func TestOnboardingPreservesDynamicUserLocale(t *testing.T) {
	h := newHarness(t, testConfig(), newSecrets())
	entries := locales.SourceEntries()
	if _, _, err := saveUserLocalePack(h.a.dataDir, "sv", entries, map[string]string{entries[0].Key: "Hej"}); err != nil {
		t.Fatal(err)
	}
	h.mu.Lock()
	h.chosenLoc = "sv"
	h.mu.Unlock()
	var calls []string
	prev := h.a.setLocale
	h.a.setLocale = func(tag string) { calls = append(calls, tag); prev(tag) }

	opts, _, tagToLabel := onboardLocaleOptions("sv")
	if !slices.Contains(opts, "svenska") && !slices.Contains(opts, i18nAutonym("sv")) {
		t.Fatalf("sv not offered: %q", opts)
	}
	o := newOnboarding(h.a)
	if o.uiLocaleTag.Peek() != "sv" || o.uiLocaleLabel.Peek() != tagToLabel["sv"] {
		t.Fatalf("guide opened with tag %q label %q", o.uiLocaleTag.Peek(), o.uiLocaleLabel.Peek())
	}
	tt := ui.NewTester(func() { h.a.onboardingView(o) }, onboardWidth, onboardHeight)
	t.Cleanup(func() { tt.SetLocale(""); tt.Close() })
	tt.SetLocale("")
	tt.SetLocale("zh-Hans")
	tt.Frame()
	tt.Frame()
	if len(calls) != 0 {
		t.Fatalf("opening the guide changed the language: %v", calls)
	}
	if h.a.chosenLocale() != "sv" {
		t.Fatalf("chosen locale = %q", h.a.chosenLocale())
	}
}

func i18nAutonym(tag string) string {
	_, _, m := onboardLocaleOptions(tag)
	return m[tag]
}

func localizeHarness(t *testing.T, langs []string) (*harness, *onboarding, *ui.Tester) {
	t.Helper()
	orig := onboardPreferredLanguages
	onboardPreferredLanguages = func() []string { return langs }
	t.Cleanup(func() { onboardPreferredLanguages = orig })
	h := newHarness(t, testConfig(), newSecrets("provider.openai", "sk"))
	h.stream = func(_ context.Context, r core.ChatRequest, onDelta func(string)) error {
		var batch []struct {
			Key    string `json:"key"`
			Source string `json:"source"`
		}
		if err := json.Unmarshal([]byte(r.User), &batch); err != nil {
			return err
		}
		out := make(map[string]string, len(batch))
		for _, item := range batch {
			out[item.Key] = "[X] " + item.Source
		}
		raw, err := json.Marshal(out)
		if err != nil {
			return err
		}
		onDelta(string(raw))
		return nil
	}
	o := newOnboarding(h.a)
	tt := ui.NewTester(func() { h.a.onboardingView(o) }, onboardWidth, onboardHeight)
	t.Cleanup(func() { tt.SetLocale(""); tt.Close() })
	prev := h.a.setLocale
	h.a.setLocale = func(tag string) {
		prev(tag)
		eff := tag
		if eff == "" {
			eff = "zh-Hans"
		}
		tt.SetLocale(eff)
	}
	tt.SetLocale("")
	tt.SetLocale("zh-Hans")
	tt.Frame()
	o.step.Set(obStepProvider)
	tt.Frame()
	return h, o, tt
}

func TestOnboardingPostAILocalizePrompt(t *testing.T) {
	h, o, tt := localizeHarness(t, []string{"nl-NL", "en-US"})
	if err := tt.Click("保存并继续"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if o.step.Peek() != obStepLocalize || !tt.HasText("Nederlands") {
		t.Fatalf("step %d, texts %q, status %q", o.step.Peek(), tt.Texts(), o.status.Peek())
	}
	if err := tt.Click("✦ 立即翻译为 Nederlands"); err != nil {
		t.Fatal(err)
	}
	for deadline := time.Now().Add(15 * time.Second); time.Now().Before(deadline) && !o.aiLocDone.Peek(); {
		tt.Frame()
		time.Sleep(20 * time.Millisecond)
	}
	tt.Frame()
	if !o.aiLocDone.Peek() || h.a.chosenLocale() != "nl" {
		t.Fatalf("done=%v chosen=%q status=%q err=%v", o.aiLocDone.Peek(), h.a.chosenLocale(), o.aiLocStatus.Peek(), o.aiLocStatusErr.Peek())
	}
	if err := tt.Click("[X] Continue"); err != nil {
		t.Fatalf("%v; texts %q", err, tt.Texts())
	}
	tt.Frame()
	if o.step.Peek() != obStepShortcuts {
		t.Fatalf("step = %d, want shortcuts", o.step.Peek())
	}
	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("untracked reads: %q", u)
	}
	if e := tt.StaticEffects(); len(e) > 0 {
		t.Errorf("static effects: %q", e)
	}
}

func TestOnboardingLocalizePromptCanBeSkipped(t *testing.T) {
	_, o, tt := localizeHarness(t, []string{"pl-PL", "en-US"})
	if err := tt.Click("保存并继续"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if o.step.Peek() != obStepLocalize {
		t.Fatalf("step = %d, want the offer", o.step.Peek())
	}
	if err := tt.Click("暂时保持当前语言"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if o.step.Peek() != obStepShortcuts || !o.aiLocDismissed {
		t.Fatalf("step %d dismissed %v", o.step.Peek(), o.aiLocDismissed)
	}
}

func TestPreferredNonBuiltinLocale(t *testing.T) {
	for langs, want := range map[string]string{
		"ja-JP,en-US": "ja", "ko-KR": "ko", "pt-BR": "pt-BR", "en-US": "", "zh-Hans-CN": "", "zh-TW,ja": "",
	} {
		tag, _, ok := preferredNonBuiltinLocale(strings.Split(langs, ","))
		if (want == "") == ok || tag != want {
			t.Errorf("%s -> %q ok=%v, want %q", langs, tag, ok, want)
		}
	}
}

func TestOnboardingReturningCustomTextProviderMatchesAndShowsSavedKey(t *testing.T) {
	origLangs := onboardPreferredLanguages
	onboardPreferredLanguages = func() []string { return []string{"zh-Hans-CN"} }
	t.Cleanup(func() { onboardPreferredLanguages = origLangs })

	cfg := defaultConfig()
	cfg.Providers = []core.Provider{
		{ID: "custom", Kind: kindCustom, Name: "Local vLLM", BaseURL: "http://127.0.0.1:8000/v1", Model: "vllm-1"},
		{ID: "custom-2", Kind: kindCustom, CatalogID: "groq", Name: "Groq", BaseURL: "https://api.groq.com/openai/v1", Model: "llama-3.3"},
	}
	cfg.TextProvider = "custom-2"
	sec := newSecrets()
	_ = sec.Set("provider.custom-2", []byte("sk-groq-1234567890"))
	h := newHarness(t, cfg, sec, "https://example.invalid")

	o := newOnboarding(h.a)
	tt := ui.NewTester(func() { h.a.onboardingView(o) }, onboardWidth, onboardHeight)
	t.Cleanup(func() { tt.SetLocale(""); tt.Close() })
	tt.SetLocale("zh-Hans")
	tt.Frame()
	o.step.Set(obStepProvider)
	tt.Frame()

	if o.matchedID != "custom-2" || o.base.Peek() != "https://api.groq.com/openai/v1" || !o.hasSavedKey.Peek() {
		t.Fatalf("matchedID=%q base=%q hasSavedKey=%v", o.matchedID, o.base.Peek(), o.hasSavedKey.Peek())
	}
	if p := h.a.onboardingProvider(o); p.ID != "custom-2" {
		t.Fatalf("onboardingProvider ID = %q, want custom-2", p.ID)
	}
	if !tt.HasText(locales.ProvidersBadgeKeySaved(o.savedKeyMask.Peek())) {
		t.Fatalf("missing saved-key badge on kindCustom: %q", tt.Texts())
	}
}

func TestOnboardingBackgroundLocalizeAutoAppliesWithoutSubscribers(t *testing.T) {
	h := newHarness(t, testConfig(), newSecrets("provider.openai", "sk"))
	h.stream = func(_ context.Context, r core.ChatRequest, onDelta func(string)) error {
		var batch []struct {
			Key    string `json:"key"`
			Source string `json:"source"`
		}
		if err := json.Unmarshal([]byte(r.User), &batch); err != nil {
			return err
		}
		out := make(map[string]string, len(batch))
		for _, item := range batch {
			out[item.Key] = "[PT] " + item.Source
		}
		raw, err := json.Marshal(out)
		if err != nil {
			return err
		}
		onDelta(string(raw))
		return nil
	}
	// Simulate closing onboarding before the background job finishes (zero subscribers).
	// Override setLocale with a goroutine-safe spy (production uses mygo.App.SetLocale
	// which marshals to the main thread; newHarness's default calls h.tt.SetLocale directly).
	applied := make(chan string, 1)
	h.a.setLocale = func(tag string) {
		applied <- tag
	}
	h.a.startGenerateLocalePackAutoApply("pt")
	select {
	case got := <-applied:
		if got != "pt" {
			t.Fatalf("setLocale called with %q, want pt", got)
		}
	case <-time.After(15 * time.Second):
		t.Fatal("timed out waiting for background auto-apply setLocale")
	}
	if rem := h.a.consumeLocaleApplyTag(); rem != "" {
		t.Fatalf("ApplyTag not consumed: %q", rem)
	}
}

func TestOnboardingWelcomeThemeJewelDotsPicker(t *testing.T) {
	h := newHarness(t, defaultConfig(), newSecrets())
	savedCustom, err := h.a.kernel.SaveCustomTheme(core.CustomTheme{
		Name: "森林薄雾",
		Light: core.ThemePalette{
			Accent: "#2E8B57",
		},
		Dark: core.ThemePalette{
			Accent: "#3CB371",
		},
	})
	if err != nil {
		t.Fatalf("SaveCustomTheme: %v", err)
	}

	o := newOnboarding(h.a)
	tt := ui.NewTester(func() { h.a.onboardingView(o) }, onboardWidth, onboardHeight)
	t.Cleanup(func() { tt.SetLocale(""); tt.Close() })
	tt.SetLocale("")
	tt.SetLocale("zh-Hans")
	tt.Frame()

	// Default active theme name appears quietly in the Appearance header.
	if !tt.HasText(locales.AppearancePresetKakiName()) {
		t.Fatalf("welcome step missing default theme caption %q in %q", locales.AppearancePresetKakiName(), tt.Texts())
	}

	// Pick Cerulean jewel dot by accessible label.
	if err := tt.Click(locales.AppearancePresetCeruleanName()); err != nil {
		t.Fatalf("click Cerulean dot: %v", err)
	}
	tt.Frame()
	if got := h.a.config().ThemePreset; got != core.ThemePresetCerulean {
		t.Fatalf("ThemePreset after clicking Cerulean = %q, want %q", got, core.ThemePresetCerulean)
	}
	if got := o.activeTheme.Peek().ID; got != core.ThemePresetCerulean {
		t.Fatalf("activeTheme.ID = %q, want %q", got, core.ThemePresetCerulean)
	}
	if !tt.HasText(locales.AppearancePresetCeruleanName()) {
		t.Fatalf("welcome header missing updated theme caption %q", locales.AppearancePresetCeruleanName())
	}

	// Pick saved custom user theme dot.
	if err := tt.Click("森林薄雾"); err != nil {
		t.Fatalf("click custom theme dot: %v", err)
	}
	tt.Frame()
	if got := h.a.config().ThemePreset; got != savedCustom.ID {
		t.Fatalf("ThemePreset after clicking custom theme = %q, want %q", got, savedCustom.ID)
	}
	if !tt.HasText("森林薄雾") {
		t.Fatalf("welcome header missing custom theme caption")
	}

	// Pick Obsidian and Matcha dots.
	if err := tt.Click(locales.AppearancePresetObsidianName()); err != nil {
		t.Fatalf("click Obsidian dot: %v", err)
	}
	tt.Frame()
	if got := h.a.config().ThemePreset; got != core.ThemePresetObsidian {
		t.Fatalf("ThemePreset after clicking Obsidian = %q, want %q", got, core.ThemePresetObsidian)
	}

	if err := tt.Click(locales.AppearancePresetMatchaName()); err != nil {
		t.Fatalf("click Matcha dot: %v", err)
	}
	tt.Frame()
	if got := h.a.config().ThemePreset; got != core.ThemePresetMatcha {
		t.Fatalf("ThemePreset after clicking Matcha = %q, want %q", got, core.ThemePresetMatcha)
	}

	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("onboarding untracked reads: %q", u)
	}
	if e := tt.StaticEffects(); len(e) > 0 {
		t.Errorf("onboarding static effects: %q", e)
	}
	if w := tt.OwnedWrites(); len(w) > 0 {
		t.Errorf("onboarding owned writes: %q", w)
	}
}
