package main

import (
	"context"
	"fmt"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	core "github.com/ayuilos/myaoi/internal/core"
	"github.com/ayuilos/myaoi/locales"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/i18n"
	"github.com/egoist/mygo/plugins/permissionflow"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
)

const (
	onboardWidth  = 720
	onboardHeight = 620

	obStepWelcome     = 0
	obStepPermissions = 1
	obStepProvider    = 2
	obStepShortcuts   = 3
	obStepReady       = 4
	// obStepLocalize is the offer to translate the interface with the AI just
	// connected; it is no screen of its own in the progress dots.
	obStepLocalize = 5
)

func visibleOnboardSteps() []int {
	if runtime.GOOS == "darwin" {
		return []int{obStepWelcome, obStepPermissions, obStepProvider, obStepShortcuts, obStepReady}
	}
	return []int{obStepWelcome, obStepProvider, obStepShortcuts, obStepReady}
}

func nextOnboardStep(cur int) int {
	steps := visibleOnboardSteps()
	if i := slices.Index(steps, cur); i >= 0 && i+1 < len(steps) {
		return steps[i+1]
	}
	return obStepReady
}

func prevOnboardStep(cur int) int {
	steps := visibleOnboardSteps()
	if i := slices.Index(steps, cur); i > 0 {
		return steps[i-1]
	}
	return obStepWelcome
}

type onboardSample struct {
	label func() string
	text  string
}

var onboardSamples = []onboardSample{
	{
		label: locales.OnboardPresetTech,
		text:  "Good tools disappear when you are in flow — press one shortcut and stay focused.",
	},
	{
		label: locales.OnboardPresetEmail,
		text:  "Hi team, thanks for the quick turnaround. Could we align on the release timeline before Friday?",
	},
	{
		label: locales.OnboardPresetCode,
		text:  "// Retry with exponential backoff; cancel immediately if the caller context expires.",
	},
}

// onboarding is the state of the 5-step first-run guide.
type onboarding struct {
	step       *ui.Signal[int]
	axGranted  *ui.Signal[bool]
	scrGranted *ui.Signal[bool]

	// Welcome live preferences.
	uiLocaleTag    *ui.Signal[string]
	uiLocaleLabel  *ui.Signal[string]
	theme          *ui.Signal[int]
	activeTheme    *ui.Signal[core.CustomTheme]
	themePreset         *ui.Signal[string]
	customThemes        *ui.Signal[[]core.CustomTheme]
	customAccent        *ui.Signal[string]
	hoveredThemeID      *ui.Signal[string]
	freeNoticeDismissed *ui.Signal[bool]

	// Provider setup + connection test.
	region        *ui.Signal[int]
	kind          *ui.Signal[int]
	key           *ui.Signal[string]
	model         *ui.Signal[string]
	base          *ui.Signal[string]
	customName    *ui.Signal[string]
	catalogID     *ui.Signal[string]
	status        *ui.Signal[string]
	statusErr     *ui.Signal[bool]
	models        *ui.Signal[[]modelOption]
	account            *ui.Signal[string]
	cgCallbackFallback *ui.Signal[bool]
	cgCallbackURL      *ui.Signal[string]
	cgCallbackCh       chan string
	hasSavedKey        *ui.Signal[bool]
	savedKeyMask  *ui.Signal[string]
	loggingIn     *ui.Signal[bool]
	fetching      *ui.Signal[bool]
	testing       *ui.Signal[bool]
	testOK        *ui.Signal[bool]
	localGateways *ui.Signal[[]localGateway]
	advancedOpen  *ui.Signal[bool]
	catalogOpen   *ui.Signal[bool]
	catalogQuery  *ui.Signal[string]
	catalogHits   *ui.Signal[[]catalogProvider]
	catalogBusy   *ui.Signal[bool]

	// Shortcuts & everyday preferences.
	panelKeys      *ui.Signal[ui.KeyShortcut]
	ocrKeys        *ui.Signal[ui.KeyShortcut]
	shortcutStatus *ui.Signal[string]
	shortcutErr    *ui.Signal[bool]
	targetLang     *ui.Signal[string]
	trigger        *ui.Signal[bool]
	openLogin      *ui.Signal[bool]
	loginErr       *ui.Signal[string]

	// Live translation sandbox.
	samplePreset  *ui.Signal[int]
	sampleInput   *ui.Signal[string]
	sampleOutput  *ui.Signal[string]
	sampleBusy    *ui.Signal[bool]
	sampleErr     *ui.Signal[string]
	sampleElapsed *ui.Signal[string]
	sampleCopied  *ui.Signal[bool]
	sampleGen     int
	regionGroups  []string

	// Offer to translate the interface with the AI just connected.
	aiLocTag       string
	aiLocName      string
	aiLocDismissed bool
	aiLocBusy      *ui.Signal[bool]
	aiLocProgress  *ui.Signal[float32]
	aiLocStatus    *ui.Signal[string]
	aiLocStatusErr *ui.Signal[bool]
	aiLocDone      *ui.Signal[bool]

	skipLocaleLabel      string
	matchedID            string
	suppressRegionTarget int
	suppressKindTarget   int
	discoveryStarted     bool
	catalogStarted       bool
	keyFetchSeq          int
	skipAutoFetchKey     string
	keyFetchTimer        *time.Timer
	fetchGen             int
	topBarEl             ui.Element
	testGen              int
	loginGen             int
	post                 func(func())
	openURL              func(string)
	cancel               context.CancelFunc
	testCancel           context.CancelFunc
	sampleCancel         context.CancelFunc
	fetchCancel          context.CancelFunc
}

// stopKeyFetchTimer invalidates any pending debounced key auto-fetch.
func (o *onboarding) stopKeyFetchTimer() {
	o.keyFetchSeq++
	if o.keyFetchTimer != nil {
		o.keyFetchTimer.Stop()
		o.keyFetchTimer = nil
	}
}

// cancelLogin abandons a browser sign-in in flight; its late result is ignored.
func (o *onboarding) cancelLogin() {
	o.loginGen++
	if o.cancel != nil {
		o.cancel()
		o.cancel = nil
	}
	o.loggingIn.Set(false)
	if o.cgCallbackFallback != nil {
		o.cgCallbackFallback.Set(false)
	}
	if o.cgCallbackURL != nil {
		o.cgCallbackURL.Set("")
	}
	o.cgCallbackCh = nil
}

// resetProviderWork cancels every in-flight provider operation (sign-in, model
// fetch, connection test, debounced key fetch) so a provider switch never
// receives a stale result.
func (o *onboarding) resetProviderWork() {
	o.cancelLogin()
	if o.fetchCancel != nil {
		o.fetchCancel()
		o.fetchCancel = nil
	}
	o.fetchGen++
	o.fetching.Set(false)
	o.stopKeyFetchTimer()
	o.skipAutoFetchKey = ""
	if o.testCancel != nil {
		o.testCancel()
		o.testCancel = nil
	}
	o.testGen++
	o.testing.Set(false)
}

// onboardPreferredLanguages is a test hook over preferredLanguages.
var onboardPreferredLanguages = preferredLanguages

// isSimplifiedChineseSystem reports whether the OS preferred language is
// Simplified Chinese (e.g. zh-Hans, zh-CN, zh-SG), excluding Traditional
// Chinese (zh-Hant, zh-TW, zh-HK, zh-MO) and non-Chinese locales.
func isSimplifiedChineseSystem(langs []string) bool {
	for i, raw := range langs {
		l := strings.ToLower(strings.ReplaceAll(strings.TrimSpace(raw), "_", "-"))
		if l == "" {
			continue
		}
		if strings.Contains(l, "zh-hans") || strings.Contains(l, "zh-cn") || l == "zh-sg" {
			return true
		}
		if i == 0 && l == "zh" {
			return true
		}
		if i == 0 {
			// Primary system language is not Simplified Chinese.
			return false
		}
	}
	return false
}

// isBuiltInUILocaleSystem reports whether the OS primary language is already
// covered by Myaoi's built-in locales (Chinese or English).
func isBuiltInUILocaleSystem(langs []string) bool {
	for _, raw := range langs {
		l := strings.ToLower(strings.ReplaceAll(strings.TrimSpace(raw), "_", "-"))
		if l == "" {
			continue
		}
		return strings.HasPrefix(l, "zh") || strings.HasPrefix(l, "en")
	}
	return true
}

func groupLabelFor(group string) string {
	switch group {
	case groupCN:
		return locales.GroupCN()
	case groupGlobal:
		return locales.GroupGlobal()
	default:
		return locales.GroupCustom()
	}
}

// kindsOfGroup returns the indexes of providerKinds belonging to group.
func kindsOfGroup(group string) []int {
	var out []int
	for i, k := range providerKinds {
		if k.Group == group {
			out = append(out, i)
		}
	}
	return out
}

// onboardLocaleOptions lists the interface languages the welcome screen
// offers: system, the built-in ones, then every language pack loaded (made by
// AI later on), and the chosen language even when its pack is not loaded.
func onboardLocaleOptions(chosenTag string) ([]string, map[string]string, map[string]string) {
	tags := []string{"", "zh-Hans", "zh-Hant", "en"}
	var extra []string
	for _, tag := range locales.Catalog.Languages() {
		if tag != "" && !slices.Contains(tags, tag) && !locales.IsBuiltinLanguage(tag) && !i18n.IsPseudo(tag) {
			extra = append(extra, tag)
		}
	}
	slices.Sort(extra)
	tags = append(tags, extra...)
	if chosenTag != "" && !slices.Contains(tags, chosenTag) {
		tags = append(tags, chosenTag)
	}
	opts := make([]string, 0, len(tags))
	labelToTag := make(map[string]string, len(tags))
	tagToLabel := make(map[string]string, len(tags))
	for _, tag := range tags {
		lbl := locales.AppearanceLangFollowSystem()
		if tag != "" {
			if a := i18n.Autonym(tag); a != "" {
				lbl = a
			} else {
				lbl = tag
			}
		}
		opts = append(opts, lbl)
		labelToTag[lbl] = tag
		tagToLabel[tag] = lbl
	}
	return opts, labelToTag, tagToLabel
}

func effectiveOnboardingKind(p core.Provider) string {
	if p.Kind == kindCustom {
		norm := core.NormalizeLocalBaseURL(p.BaseURL)
		if p.CatalogID == kindOllama || norm == core.NormalizeLocalBaseURL(core.DefaultLocalBaseURL(kindOllama)) {
			return kindOllama
		}
		if p.CatalogID == kindLMStudio || norm == core.NormalizeLocalBaseURL(core.DefaultLocalBaseURL(kindLMStudio)) {
			return kindLMStudio
		}
	}
	return p.Kind
}

func newOnboarding(a *app) *onboarding {
	snap := a.kernel.Snapshot()
	cfg := snap.Config
	ks := func(accel string) ui.KeyShortcut { k, _ := ui.ParseKeyShortcut(accel); return k }

	chosenTag := ""
	if a.chosenLocale != nil {
		chosenTag = a.chosenLocale()
	}
	_, _, tagToLabel := onboardLocaleOptions(chosenTag)
	chosenLabel := tagToLabel[chosenTag]
	if chosenLabel == "" {
		chosenLabel = tagToLabel[""]
	}

	openLogin := a.openAtLogin()

	existingIsCN := false
	if p, ok := cfg.Provider(cfg.TextProvider); ok {
		effKind := effectiveOnboardingKind(p)
		if i := slices.IndexFunc(providerKinds, func(k core.ProviderKind) bool { return k.Kind == effKind }); i >= 0 {
			existingIsCN = providerKinds[i].Group == groupCN
		}
	}
	groups := []string{groupGlobal, groupCustom}
	if isSimplifiedChineseSystem(onboardPreferredLanguages()) || existingIsCN {
		groups = []string{groupCN, groupGlobal, groupCustom}
	}

	initTheme := core.ResolveActiveTheme(cfg)

	o := &onboarding{
		step:       ui.NewSignal(obStepWelcome),
		axGranted:  ui.NewSignal(false),
		scrGranted: ui.NewSignal(false),

		uiLocaleTag:    ui.NewSignal(chosenTag),
		uiLocaleLabel:  ui.NewSignal(chosenLabel),
		theme:          ui.NewSignal(cfg.Theme),
		activeTheme:    ui.NewSignal(initTheme),
		themePreset:         ui.NewSignal(cfg.ThemePreset),
		customThemes:        ui.NewSignalFunc(append([]core.CustomTheme(nil), cfg.CustomThemes...), slices.Equal),
		customAccent:        ui.NewSignal(cfg.CustomAccent),
		hoveredThemeID:      ui.NewSignal(""),
		freeNoticeDismissed: ui.NewSignal(cfg.FreeNoticeDismissed),

		region:       ui.NewSignal(0),
		regionGroups: groups,
		kind:         ui.NewSignal(0),
		key:          ui.NewSignal(""),
		model:        ui.NewSignal(""),
		base:         ui.NewSignal(""),
		customName:   ui.NewSignal(""),
		catalogID:    ui.NewSignal(""),
		status:       ui.NewSignal(""),
		statusErr:    ui.NewSignal(false),
		models:       ui.NewSignalFunc[[]modelOption](nil, func(x, y []modelOption) bool { return slices.Equal(x, y) }),
		account:            ui.NewSignal(""),
		cgCallbackFallback: ui.NewSignal(false),
		cgCallbackURL:      ui.NewSignal(""),
		hasSavedKey:        ui.NewSignal(false),
		savedKeyMask: ui.NewSignal(""),
		loggingIn:    ui.NewSignal(false),
		fetching:     ui.NewSignal(false),
		testing:      ui.NewSignal(false),
		testOK:       ui.NewSignal(false),
		localGateways: ui.NewSignalFunc[[]localGateway](nil, func(x, y []localGateway) bool {
			if len(x) != len(y) {
				return false
			}
			for i := range x {
				if x[i].ID != y[i].ID || x[i].BaseURL != y[i].BaseURL || len(x[i].Models) != len(y[i].Models) {
					return false
				}
			}
			return true
		}),
		advancedOpen: ui.NewSignal(false),
		catalogOpen:  ui.NewSignal(false),
		catalogQuery: ui.NewSignal(""),
		catalogHits: ui.NewSignalFunc[[]catalogProvider](nil, func(x, y []catalogProvider) bool {
			if len(x) != len(y) {
				return false
			}
			for i := range x {
				if x[i].ID != y[i].ID || x[i].API != y[i].API {
					return false
				}
			}
			return true
		}),
		catalogBusy: ui.NewSignal(false),

		panelKeys:      ui.NewSignal(ks(cfg.PanelShortcut)),
		ocrKeys:        ui.NewSignal(ks(cfg.OCRShortcut)),
		shortcutStatus: ui.NewSignal(""),
		shortcutErr:    ui.NewSignal(false),
		targetLang:     ui.NewSignal(cfg.TargetLang),
		trigger:        ui.NewSignal(cfg.SelectionTrigger),
		openLogin:      ui.NewSignal(openLogin),
		loginErr:       ui.NewSignal(""),

		samplePreset:  ui.NewSignal(0),
		sampleInput:   ui.NewSignal(onboardSamples[0].text),
		sampleOutput:  ui.NewSignal(""),
		sampleBusy:    ui.NewSignal(false),
		sampleErr:     ui.NewSignal(""),
		sampleElapsed: ui.NewSignal(""),
		sampleCopied:  ui.NewSignal(false),

		aiLocBusy:      ui.NewSignal(false),
		aiLocProgress:  ui.NewSignal(float32(0)),
		aiLocStatus:    ui.NewSignal(""),
		aiLocStatusErr: ui.NewSignal(false),
		aiLocDone:      ui.NewSignal(false),

		suppressRegionTarget: -1,
		suppressKindTarget:   -1,
	}

	// Pre-select the existing text provider when reopening onboarding.
	if p, ok := cfg.Provider(cfg.TextProvider); ok {
		effKind := effectiveOnboardingKind(p)
		if i := slices.IndexFunc(providerKinds, func(k core.ProviderKind) bool { return k.Kind == effKind }); i >= 0 {
			o.kind.Set(i)
			for r, g := range o.regionGroups {
				if slices.Contains(kindsOfGroup(g), i) {
					o.region.Set(r)
					break
				}
			}
		}
	}
	if idxs := kindsOfGroup(o.regionGroups[o.region.Peek()]); !slices.Contains(idxs, o.kind.Peek()) {
		o.kind.Set(idxs[0])
	}
	a.loadOnboardingKindState(o, providerKinds[o.kind.Peek()].Kind)
	return o
}

func (a *app) loadOnboardingKindState(o *onboarding, kind string) {
	o.resetProviderWork()
	o.testOK.Set(false)
	o.status.Set("")
	o.statusErr.Set(false)
	o.models.Set(nil)
	o.key.Set("")
	o.customName.Set("")
	o.catalogID.Set("")
	o.account.Set("")
	o.hasSavedKey.Set(false)
	o.savedKeyMask.Set("")
	o.matchedID = ""

	snap := a.kernel.Snapshot()
	// Prefer the active TextProvider when it belongs to this kind, then an
	// exact ID match, then any saved provider of the same kind.
	var matched *core.ProviderStatus
	if snap.Config.TextProvider != "" {
		for i := range snap.Providers {
			ps := &snap.Providers[i]
			if ps.Provider.ID == snap.Config.TextProvider && effectiveOnboardingKind(ps.Provider) == kind {
				matched = ps
				break
			}
		}
	}
	if matched == nil {
		for i := range snap.Providers {
			ps := &snap.Providers[i]
			if ps.Provider.ID == kind && effectiveOnboardingKind(ps.Provider) == kind {
				matched = ps
				break
			}
			if matched == nil && ps.Provider.Kind == kind {
				matched = ps
			}
		}
	}
	if matched == nil && (kind == kindOllama || kind == kindLMStudio) {
		// Saved before these runtimes had cards of their own: an OpenAI
		// compatible provider that is the same service.
		for i := range snap.Providers {
			ps := &snap.Providers[i]
			if ps.Provider.Kind == kindCustom && effectiveOnboardingKind(ps.Provider) == kind {
				matched = ps
				break
			}
		}
	}
	if matched != nil {
		o.matchedID = matched.Provider.ID
	}
	defer func() {
		if core.IsLocalKind(kind) && !a.syncOnboardingLocalGateway(o) && o.post != nil {
			// Not found by discovery (yet): ask the address itself, quietly.
			a.fetchOnboardingModels(o, a.onboardingProvider(o), true, "")
		}
	}()
	if matched != nil {
		o.model.Set(matched.Provider.Model)
		if kind != kindCustom && strings.TrimSpace(matched.Provider.Model) == "" {
			if recs := a.kernel.RecommendedFastModels(kind, matched.Provider.CatalogID); len(recs) > 0 {
				o.model.Set(recs[0])
			}
		}
		o.base.Set(matched.Provider.BaseURL)
		o.catalogID.Set(matched.Provider.CatalogID)
		if kind == kindCustom {
			o.customName.Set(matched.Provider.Name)
		}
		o.hasSavedKey.Set(matched.HasKey)
		o.savedKeyMask.Set(matched.MaskedKey)
		if matched.AuthState == "session" {
			name := matched.AccountName
			if name == "" {
				name = locales.ProvidersWBDefaultAccount()
			}
			o.account.Set(name)
		}
		return
	}
	if core.IsLocalKind(kind) {
		o.base.Set(core.DefaultLocalBaseURL(kind))
	} else {
		o.base.Set(kindBaseURL(kind))
	}
	// An OpenAI compatible server is the user's own pick: nothing to suggest.
	if recs := a.kernel.RecommendedFastModels(kind, ""); kind != kindCustom && len(recs) > 0 {
		o.model.Set(recs[0])
	} else {
		o.model.Set("")
	}
}

// syncOnboardingLocalGateway fills the screen from the local runtime
// discovery found at the address of the kind chosen, so that it shows as
// connected with its models. It reports whether there was one.
func (a *app) syncOnboardingLocalGateway(o *onboarding) bool {
	i := o.kind.Peek()
	if i < 0 || i >= len(providerKinds) || !core.IsLocalKind(providerKinds[i].Kind) {
		return false
	}
	kind := providerKinds[i].Kind
	base := core.NormalizeLocalBaseURL(o.base.Peek())
	for _, gw := range o.localGateways.Peek() {
		if gw.Kind != kind || (base != "" && base != core.NormalizeLocalBaseURL(gw.BaseURL)) {
			continue
		}
		o.models.Set(gw.Models)
		if strings.TrimSpace(o.model.Peek()) == "" {
			o.model.Set(core.PickDefaultChatModel(gw.Models))
		}
		if len(gw.Models) > 0 {
			o.status.Set(localGatewayDetectedMeta(gw))
		} else {
			o.status.Set(locales.OnboardLocalDetectedMetaNoCount())
		}
		o.statusErr.Set(false)
		o.testOK.Set(true)
		return true
	}
	return false
}

func providerTagline(kind string) string {
	switch kind {
	case kindMagpie:
		return locales.OnboardTagMagpie()
	case kindOllama:
		return locales.OnboardTagOllama()
	case kindLMStudio:
		return locales.OnboardTagLMStudio()
	case kindWorkbuddy:
		return locales.OnboardTagWorkbuddy()
	case kindChatGPT:
		return locales.OnboardTagChatGPT()
	case kindDeepseek:
		return locales.OnboardTagDeepseek()
	case kindQwen:
		return locales.OnboardTagQwen()
	case kindOpenRouter:
		return locales.OnboardTagOpenRouter()
	case kindOpenAI:
		return locales.OnboardTagOpenAI()
	case kindAnthropic:
		return locales.OnboardTagAnthropic()
	case kindGemini:
		return locales.OnboardTagGemini()
	default:
		return locales.OnboardTagCustom()
	}
}

func (o *onboarding) cancelBackground() {
	o.stopKeyFetchTimer()
	if o.fetchCancel != nil {
		o.fetchCancel()
		o.fetchCancel = nil
	}
	if o.cancel != nil {
		o.cancel()
		o.cancel = nil
	}
	if o.testCancel != nil {
		o.testCancel()
		o.testCancel = nil
	}
	if o.sampleCancel != nil {
		o.sampleCancel()
		o.sampleCancel = nil
	}
}

func (a *app) showOnboarding() {
	mygo.App.Focus()
	if a.onboardWin != nil {
		a.onboardWin.Show()
		a.onboardWin.Focus()
		return
	}
	o := newOnboarding(a)
	a.onboardWin = mygo.NewWindow(mygo.WindowOptions{
		Title:           locales.OnboardWindowTitle(appName()),
		Width:           onboardWidth,
		Height:          onboardHeight,
		DisableResize:   true,
		DisableMaximize: true,
		DisableMinimize: true,
		TitleBarStyle:   mygo.TitleBarHiddenInset,
		Content:         ui.View(func() { a.onboardingView(o) }),
	})
	unregisterTouch := registerTouchWindowPolicy(a.onboardWin, touchWindowPolicy{
		classify: func(x, y, _, _ float64) touchPanMode {
			if uiElementContains(o.topBarEl, x, y) {
				return touchPanDragWindow
			}
			return touchPanScroll
		},
	})
	a.onboardWin.OnClosed(func() {
		unregisterTouch()
		a.onboardWin = nil
		o.cancelBackground()
		if !a.config().Onboarded {
			_ = a.kernel.SetOnboarded(true)
		}
	})
	a.onboardWin.Center()
	a.onboardWin.Focus()
}

func (a *app) finishOnboarding() {
	if w := a.onboardWin; w != nil {
		a.onboardWin = nil
		w.Close()
	}
	_ = a.kernel.SetOnboarded(true)
}

func obPageGradientForTheme(th core.CustomTheme) ui.LinearGradient {
	lightFrom := s.Hex(th.Light.Surface).MixOklab(s.Hex(th.Light.Background), 0.35)
	lightTo := s.Hex(th.Light.Background).MixOklab(s.Hex(th.Light.Accent), 0.10)
	darkFrom := s.Hex(th.Dark.Background)
	darkTo := s.Hex(th.Dark.Surface).MixOklab(s.Hex(th.Dark.Accent), 0.12)
	return ui.LinearGradient{
		From:  s.LightDark(lightFrom, darkFrom),
		To:    s.LightDark(lightTo, darkTo),
		Angle: 155,
		Oklab: true,
	}
}

func obPageStyleForTheme(th core.CustomTheme) s.Attr {
	return s.Of(
		s.Width(s.Fill),
		s.Height(s.Fill),
		s.Background(s.Palette.Background),
		ui.GradientFill(obPageGradientForTheme(th)),
	)
}

var (
	obStepShell = s.Of(
		s.Width(s.Fill),
		s.Grow(1),
		ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: 180 * time.Millisecond, Ease: ui.EaseOut}, Pose: true}),
		s.Enter(s.Translate(0, 10)),
	)
	obBodyScroll = s.Of(
		s.Width(s.Fill),
		s.MaxWidth(544),
		s.Gap(12),
		s.Padding(4, 2),
	)
	obHero = s.Of(
		s.Width(s.Fill),
		s.Align(s.Center),
		s.Gap(10),
	)
	obTitle       = s.Of(s.FontSize(25), s.FontWeight(s.Bold), s.TextColor(s.Palette.Text), s.TextAlign(s.Center))
	obHeroCaption = s.Of(s.FontSize(13), s.TextColor(s.Palette.TextMuted), s.TextAlign(s.Center), s.MaxWidth(520))
	obButtons     = s.Of(
		s.Direction(s.Horizontal),
		s.Gap(10),
		s.Align(s.Center),
		s.Width(s.Fill),
		s.Padding(14, 32, 20, 32),
		s.NoShrink(true),
	)
	obPrimaryButton = s.Of(
		s.FontSize(13),
		s.FontWeight(s.Semibold),
		s.Padding(9, 20),
		s.Radius(999),
		s.Background(s.Palette.Accent),
		s.BorderColor(s.Transparent),
		s.TextColor(s.Palette.AccentText),
		s.Hover(s.Background(s.Palette.AccentHover)),
		s.Pressed(s.Background(s.Palette.AccentPressed)),
		s.NoShrink(true),
		pillShadow,
	)
	obSecondaryButton = s.Of(
		s.FontSize(12),
		s.FontWeight(s.Medium),
		s.Padding(8, 14),
		s.Radius(999),
		s.Background(s.Palette.Surface.Alpha(0.72)),
		s.BorderColor(s.Palette.Border.Alpha(0.75)),
		s.BorderWidth(1),
		s.TextColor(s.Palette.Text),
		s.Hover(s.Background(s.Palette.SurfaceHover)),
		s.NoShrink(true),
	)
	obQuietButton = s.Of(
		s.FontSize(12),
		s.Padding(7, 8),
		s.Radius(999),
		s.Background(s.Transparent),
		s.BorderColor(s.Transparent),
		s.TextColor(s.Palette.TextMuted),
		s.Hover(s.TextColor(s.Palette.Text)),
		s.NoShrink(true),
	)
	obTopBar = s.Of(
		s.Direction(s.Horizontal),
		s.Align(s.Center),
		s.Width(s.Fill),
		s.Height(38),
		s.Padding(7, 18, 0, 18),
		s.NoShrink(true),
	)
	obTopSkip = s.Of(
		s.FontSize(12),
		s.Padding(5, 10),
		s.Radius(999),
		s.Background(s.Transparent),
		s.BorderColor(s.Transparent),
		s.TextColor(s.Palette.TextMuted),
		s.Hover(s.Background(s.Palette.Surface.Alpha(0.65)), s.TextColor(s.Palette.Text)),
		s.NoShrink(true),
	)
	obProgressRow = s.Of(
		s.Direction(s.Horizontal),
		s.Align(s.Center),
		s.Justify(s.Center),
		s.Gap(6),
		s.Width(s.Fill),
		s.Height(12),
		s.NoShrink(true),
	)
	obProgressDot = s.Of(
		s.Width(6),
		s.Height(6),
		s.Radius(999),
		s.Background(s.Palette.TextMuted.Alpha(0.25)),
		s.NoShrink(true),
		ui.Animate(&ui.Transition{Animation: ui.Snappy, Pose: true}),
	)
	obProgressDotDone = s.Of(
		obProgressDot,
		s.Background(s.Palette.Accent.Alpha(0.48)),
	)
	obProgressDotOn = s.Of(
		obProgressDot,
		s.Width(18),
		s.Background(s.Palette.Accent),
	)
	obCard = s.Of(
		s.Width(s.Fill),
		s.MaxWidth(540),
		s.Padding(16, 18),
		s.Radius(18),
		s.Background(s.Palette.Surface.Alpha(0.78)),
		s.BorderColor(s.Palette.Border.Alpha(0.70)),
		s.BorderWidth(1),
		s.Gap(12),
		cardShadow,
	)
	obInsetRow = s.Of(
		s.Direction(s.Horizontal),
		s.Align(s.Center),
		s.Gap(12),
		s.Width(s.Fill),
		s.Padding(10, 2),
	)
	obPermIconBox = s.Of(
		s.Width(38),
		s.Height(38),
		s.Radius(12),
		s.Background(s.Palette.Accent.Alpha(0.10)),
		s.TextColor(s.Palette.Accent),
		s.Align(s.Center),
		s.Justify(s.Center),
		s.NoShrink(true),
	)
	obGrantedBadge = s.Of(
		s.Direction(s.Horizontal),
		s.Align(s.Center),
		s.Gap(4),
		s.Padding(4, 10),
		s.Radius(999),
		s.FontSize(11),
		s.FontWeight(s.Semibold),
		s.Background(s.Palette.Success.Alpha(0.14)),
		s.TextColor(s.Palette.Success),
		s.NoShrink(true),
	)
	obGatewayBanner = s.Of(
		s.Direction(s.Horizontal),
		s.Align(s.Center),
		s.Gap(10),
		s.Width(s.Fill),
		s.Padding(7, 10),
		s.Radius(12),
		s.Background(s.Palette.Accent.Alpha(0.08)),
		s.BorderColor(s.Palette.Accent.Alpha(0.30)),
		s.BorderWidth(1),
	)
	obCatalogRow = s.Of(
		s.Direction(s.Horizontal),
		s.Align(s.Center),
		s.Gap(8),
		s.Width(s.Fill),
		s.Padding(7, 10),
		s.Radius(8),
		s.Background(s.Palette.Background.Alpha(0.55)),
		s.BorderColor(s.Palette.Border.Alpha(0.70)),
		s.BorderWidth(1),
		s.Hover(s.Background(s.Palette.SurfaceHover)),
	)
	provCard = s.Of(
		s.Grow(1),
		s.Basis(0),
		s.MinWidth(0),
		s.MinHeight(86),
		s.Padding(8, 9),
		s.Radius(14),
		s.Gap(4),
		s.Align(s.Start),
		s.Background(s.Palette.Surface.Alpha(0.72)),
		s.BorderColor(s.Palette.Border.Alpha(0.70)),
		s.BorderWidth(1),
		s.Hover(s.Background(s.Palette.SurfaceHover), s.BorderColor(s.Palette.BorderStrong)),
	)
	provCardOn = s.Of(
		provCard,
		s.Padding(7, 8),
		s.BorderColor(s.Palette.Accent),
		s.BorderWidth(2),
		s.Background(s.Palette.Accent.Alpha(0.08)),
		s.Hover(s.Background(s.Palette.Accent.Alpha(0.11)), s.BorderColor(s.Palette.Accent)),
	)
	obGroupTab = s.Of(
		s.FontSize(11),
		s.Padding(3, 9),
		s.Radius(999),
		s.Background(s.Transparent),
		s.BorderColor(s.Palette.Border.Alpha(0.70)),
		s.BorderWidth(1),
		s.TextColor(s.Palette.TextMuted),
		s.Hover(s.Background(s.Palette.SurfaceHover)),
		s.NoShrink(true),
	)
	obGroupTabOn = s.Of(
		obGroupTab,
		s.Background(s.Palette.Accent.Alpha(0.12)),
		s.BorderColor(s.Palette.Accent.Alpha(0.55)),
		s.TextColor(s.Palette.Accent),
		s.FontWeight(s.Semibold),
		s.Hover(s.Background(s.Palette.Accent.Alpha(0.16))),
	)
	obRunningBadge = s.Of(obGrantedBadge, s.Padding(2, 7), s.FontSize(10.5))
	obSectionLabel = s.Of(
		s.FontSize(12),
		s.FontWeight(s.Semibold),
		s.TextColor(s.Palette.TextMuted),
	)
	obConnectRow = s.Of(
		s.Direction(s.Horizontal),
		s.Align(s.Center),
		s.Gap(10),
		s.Width(s.Fill),
		s.Padding(8, 10),
		s.Radius(10),
		s.Background(s.Palette.Background.Alpha(0.48)),
		s.BorderColor(s.Palette.Border.Alpha(0.55)),
		s.BorderWidth(1),
	)
	obModelCard = s.Of(
		s.Grow(1),
		s.Basis(0),
		s.MinWidth(0),
		s.MinHeight(62),
		s.Padding(9, 10),
		s.Radius(12),
		s.Align(s.Center),
		s.Background(s.Palette.Background.Alpha(0.48)),
		s.BorderColor(s.Palette.Border.Alpha(0.60)),
		s.BorderWidth(1),
		s.TextColor(s.Palette.Text),
		s.Hover(s.Background(s.Palette.SurfaceHover), s.BorderColor(s.Palette.BorderStrong)),
	)
	obModelCardOn = s.Of(
		obModelCard,
		s.Padding(8, 9),
		s.Background(s.Palette.Accent.Alpha(0.07)),
		s.BorderColor(s.Palette.Accent),
		s.BorderWidth(2),
		s.Hover(s.Background(s.Palette.Accent.Alpha(0.10)), s.BorderColor(s.Palette.Accent)),
	)
	obModelChip = s.Of(
		s.Padding(4, 10),
		s.Radius(999),
		s.FontSize(11),
		s.Background(s.Palette.Background.Alpha(0.55)),
		s.BorderColor(s.Palette.Border.Alpha(0.70)),
		s.BorderWidth(1),
		s.TextColor(s.Palette.TextMuted),
		s.Hover(s.Background(s.Palette.SurfaceHover)),
	)
	obModelChipOn = s.Of(
		obModelChip,
		s.Background(s.Palette.Accent.Alpha(0.14)),
		s.BorderColor(s.Palette.Accent.Alpha(0.45)),
		s.TextColor(s.Palette.Accent),
		s.FontWeight(s.Semibold),
		s.Hover(s.Background(s.Palette.Accent.Alpha(0.18))),
	)
	obSandboxInput = s.Of(
		s.Grow(1),
		s.Height(64),
		s.FontSize(13),
	)
	obSandboxResult = s.Of(
		s.Width(s.Fill),
		s.Padding(12, 14),
		s.Radius(12),
		s.Background(s.Palette.Background.Alpha(0.58)),
		s.BorderColor(s.Palette.Border.Alpha(0.70)),
		s.BorderWidth(1),
		s.Gap(8),
	)
)

func (a *app) onboardingView(o *onboarding) {
	c := ui.Current()
	o.post, o.openURL = c.Post, c.OpenURL
	cfg := a.config()
	cfg.Theme = o.theme.Peek()
	applyConfigTheme(cfg)

	// Permissions change in System Settings: poll while the guide is open.
	refresh := func() {
		if runtime.GOOS == "darwin" {
			o.axGranted.Set(a.desk.trusted())
			o.scrGranted.Set(a.screenAllowed())
		}
	}
	c.Post(refresh)
	ticker := time.NewTicker(time.Second)
	done := make(chan struct{})
	go func() {
		for {
			select {
			case <-done:
				return
			case <-ticker.C:
				c.Post(refresh)
			}
		}
	}()
	ui.OnCleanup(func() {
		ticker.Stop()
		close(done)
		o.cancelBackground()
	})

	// The translation of the interface runs in the background of the app: follow
	// it for the offer after the AI step, and switch to the language when done.
	offLocaleJob := a.subscribeLocaleJob(func(job aiLocaleJobState, refreshPacks bool) {
		c.Post(func() {
			if o.aiLocTag == "" || job.Tag != o.aiLocTag {
				return
			}
			o.aiLocBusy.Set(job.Busy)
			o.aiLocProgress.Set(localeJobRatio(job))
			o.aiLocStatus.Set(job.Status)
			o.aiLocStatusErr.Set(job.StatusErr)
			if refreshPacks {
				if applyTag := a.consumeLocaleApplyTag(); applyTag != "" {
					if a.setLocale != nil {
						a.setLocale(applyTag)
					}
					o.uiLocaleTag.Set(applyTag)
				}
			}
			if !job.Busy && job.Completed && !job.StatusErr {
				o.aiLocDone.Set(true)
			}
		})
	})
	ui.OnCleanup(offLocaleJob)

	// Stay synced if theme preset / custom accent changes in Settings or CLI.
	offCore := a.kernel.Subscribe(func(_ core.Snapshot) {
		c.Post(func() {
			latest := a.config()
			if o.theme.Peek() != latest.Theme {
				o.theme.Set(latest.Theme)
			}
			o.themePreset.Set(latest.ThemePreset)
			o.customAccent.Set(latest.CustomAccent)
			o.customThemes.Set(append([]core.CustomTheme(nil), latest.CustomThemes...))
			o.activeTheme.Set(core.ResolveActiveTheme(latest))
			o.freeNoticeDismissed.Set(latest.FreeNoticeDismissed)
			applyConfigTheme(latest)
		})
	})
	ui.OnCleanup(offCore)

	// Keep theme reactive across all steps when changed on Step 1.
	ui.Watch(o.theme.Get, func(v, prev int) {
		if v == prev {
			return
		}
		cfg := a.config()
		if cfg.Theme == v {
			applyConfigTheme(cfg)
			return
		}
		cfg.Theme = v
		applyConfigTheme(cfg)
		_ = a.kernel.SetAppearance(v, cfg.FontSize)
	})

	ui.Column().Style(s.Dynamic(func() s.Attr {
		return obPageStyleForTheme(o.activeTheme.Get())
	})).Children(func() {
		a.onboardingTopBar(o)
		onboardingProgress(o)
		ui.Column().Style(s.Width(s.Fill), s.Grow(1)).Children(func() {
			stepShell := func(step int, fn func()) {
				ui.Show(func() bool { return o.step.Get() == step }, func() {
					ui.Column().Style(obStepShell).Children(fn)
				})
			}
			stepShell(obStepWelcome, func() { a.welcomeStep(o) })
			stepShell(obStepPermissions, func() { a.permissionsStep(o) })
			stepShell(obStepProvider, func() { a.modelStep(o) })
			stepShell(obStepShortcuts, func() { a.shortcutsStep(o) })
			stepShell(obStepReady, func() { a.readyStep(o) })
			stepShell(obStepLocalize, func() { a.localizeStep(o) })
		})
	})
}

func (a *app) onboardingTopBar(o *onboarding) {
	c := ui.Current()
	bar := c.TitleBar()
	ui.Row().Ref(&o.topBarEl).DragWindow().Style(s.Dynamic(func() s.Attr {
		b := bar.Get()
		left, right := float32(18), float32(18)
		if b.Left > 0 {
			left = b.Left + 10
		}
		if b.Right > 0 {
			right = b.Right + 10
		}
		return s.Of(obTopBar, s.Padding(float32(7), right, float32(0), left))
	})).Children(func() {
		ui.Spacer()
		ui.Dynamic(func() {
			_ = c.Locale()
			switch o.step.Get() {
			case obStepWelcome:
				ui.Button(locales.OnboardSkipGuide).Style(obTopSkip).OnClick(a.finishOnboarding)
			case obStepPermissions:
				ui.Show(func() bool { return !(o.axGranted.Get() && o.scrGranted.Get()) }, func() {
					ui.Button(locales.OnboardLater).Style(obTopSkip).OnClick(func() { o.step.Set(nextOnboardStep(obStepPermissions)) })
				})
			case obStepProvider:
				ui.Button(locales.OnboardSkip).Style(obTopSkip).OnClick(func() { o.step.Set(nextOnboardStep(obStepProvider)) })
			}
		})
	})
}

func onboardingProgressIndex(step int) int {
	if step == obStepLocalize {
		step = obStepProvider
	}
	if i := slices.Index(visibleOnboardSteps(), step); i >= 0 {
		return i
	}
	return 0
}

func onboardingProgress(o *onboarding) {
	ui.Row().Style(obProgressRow).Children(func() {
		for i := 0; i < len(visibleOnboardSteps()); i++ {
			i := i
			ui.Box().Style(s.Dynamic(func() s.Attr {
				cur := onboardingProgressIndex(o.step.Get())
				if cur == i {
					return obProgressDotOn
				}
				if cur > i {
					return obProgressDotDone
				}
				return obProgressDot
			}))
		}
	})
}

// Step 1: calm Setup-Assistant welcome with live language and appearance choices.
func onboardingHeroText(title, subtitle func() string) {
	ui.Column().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(7)).Children(func() {
		ui.Text(title).Style(obTitle)
		ui.Text(subtitle).Style(obHeroCaption)
	})
}

func onboardingThemeChoice(o *onboarding, idx int, label string) {
	preview := func(dark bool) {
		ui.Box().Style(s.Dynamic(func() s.Attr {
			th := o.activeTheme.Get()
			bg := s.Hex(th.Light.Surface)
			if dark {
				bg = s.Hex(th.Dark.Surface)
			}
			return s.Of(
				s.Width(46), s.Height(29), s.Radius(8),
				s.Background(bg), s.BorderColor(s.Palette.Border.Alpha(0.55)), s.BorderWidth(1), s.Overflow(s.Clip),
			)
		})).Children(func() {
			ui.Column().Style(s.Padding(6, 7), s.Gap(3), s.Width(s.Fill)).Children(func() {
				ui.Box().Style(s.Dynamic(func() s.Attr {
					th := o.activeTheme.Get()
					ink := s.Hex(th.Light.Text)
					if dark {
						ink = s.Hex(th.Dark.Text)
					}
					return s.Of(s.Width(20), s.Height(3), s.Radius(2), s.Background(ink.Alpha(0.75)))
				}))
				ui.Box().Style(s.Dynamic(func() s.Attr {
					th := o.activeTheme.Get()
					ink := s.Hex(th.Light.Text)
					if dark {
						ink = s.Hex(th.Dark.Text)
					}
					return s.Of(s.Width(30), s.Height(3), s.Radius(2), s.Background(ink.Alpha(0.28)))
				}))
			})
		})
	}
	ui.Button("").Label(label).Style(s.Dynamic(func() s.Attr {
		base := s.Of(
			s.Width(68), s.MinHeight(64), s.Padding(7, 6), s.Radius(15), s.Gap(5),
			s.Align(s.Center), s.Justify(s.Center),
			s.Background(s.Transparent), s.BorderColor(s.Transparent), s.BorderWidth(1),
			s.TextColor(s.Palette.TextMuted), s.FontSize(11),
			s.Hover(s.Background(s.Palette.Surface.Alpha(0.70))),
		)
		if o.theme.Get() == idx {
			return s.Of(base, s.Background(s.Palette.Accent.Alpha(0.09)), s.BorderColor(s.Palette.Accent), s.TextColor(s.Palette.Text), s.FontWeight(s.Semibold))
		}
		return base
	})).OnClick(func() { o.theme.Set(idx) }).Children(func() {
		ui.Column().Style(s.Align(s.Center), s.Justify(s.Center), s.Gap(5), s.Width(s.Fill)).Children(func() {
			if idx == 2 {
				ui.Box().Style(
					s.Width(46), s.Height(29), s.Radius(8), s.Overflow(s.Clip),
					s.BorderColor(s.Palette.Border.Alpha(0.55)), s.BorderWidth(1),
				).Children(func() {
					ui.Row().Style(s.Direction(s.Horizontal), s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
						ui.Box().Style(s.Dynamic(func() s.Attr {
							return s.Of(s.Width(23), s.Height(s.Fill), s.Background(s.Hex(o.activeTheme.Get().Light.Surface)))
						}))
						ui.Box().Style(s.Dynamic(func() s.Attr {
							return s.Of(s.Width(23), s.Height(s.Fill), s.Background(s.Hex(o.activeTheme.Get().Dark.Surface)))
						}))
					})
				})
			} else if idx == 1 {
				preview(true)
			} else {
				preview(false)
			}
			ui.Text(label).Style(s.FontSize(11), s.TextAlign(s.Center), s.NoWrap(true))
		})
	})
}

func (a *app) applyOnboardingThemePreset(o *onboarding, id string) {
	_ = a.kernel.UpdateAppearance(core.AppearanceUpdate{ThemePreset: &id})
	latest := a.config()
	o.themePreset.Set(latest.ThemePreset)
	o.customAccent.Set(latest.CustomAccent)
	o.activeTheme.Set(core.ResolveActiveTheme(latest))
	applyConfigTheme(latest)
}

func (o *onboarding) customThemeByID(id string) (core.CustomTheme, bool) {
	for _, ct := range o.customThemes.Get() {
		if ct.ID == id {
			return ct, true
		}
	}
	return core.CustomTheme{}, false
}

func (a *app) onboardingThemeDot(o *onboarding, id string, nameFn func() string, colorFn func() s.Color) {
	ui.Button("").Label(nameFn).Tooltip(nameFn).Style(s.Dynamic(func() s.Attr {
		col := colorFn()
		base := s.Of(
			s.Width(24), s.Height(24), s.MinHeight(0), s.Padding(0), s.Radius(999),
			s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true),
			s.Background(s.Transparent), s.BorderWidth(1), s.BorderColor(s.Transparent),
			s.Hover(s.Background(s.Palette.Surface.Alpha(0.75)), s.BorderColor(s.Palette.Border)),
			s.Cursor(s.CursorPointer),
		)
		if o.themePreset.Get() == id && o.customAccent.Get() == "" {
			return s.Of(base, s.BorderWidth(1.5), s.BorderColor(col), s.Background(col.Alpha(0.12)), s.Hover(s.Background(col.Alpha(0.16)), s.BorderColor(col)))
		}
		return base
	})).OnHover(func(in bool) {
		if in {
			o.hoveredThemeID.Set(id)
		} else if o.hoveredThemeID.Peek() == id {
			o.hoveredThemeID.Set("")
		}
	}).OnClick(func() {
		a.applyOnboardingThemePreset(o, id)
	}).Children(func() {
		ui.Box().Style(s.Dynamic(func() s.Attr {
			return s.Of(
				s.Width(14), s.Height(14), s.Radius(999), s.NoShrink(true),
				s.Background(colorFn()),
				s.BorderWidth(1), s.BorderColor(s.Palette.Text.Alpha(0.14)),
			)
		}))
	})
}

func (a *app) welcomeStep(o *onboarding) {
	c := ui.Current()
	customThemeIDs := ui.NewMemoFunc(func() []string {
		list := o.customThemes.Get()
		ids := make([]string, len(list))
		for i, t := range list {
			ids[i] = t.ID
		}
		return ids
	}, slices.Equal)
	themeLabelForID := func(id string) string {
		for _, bt := range core.BuiltinThemes() {
			if bt.ID == id {
				return localizedPresetName(bt.ID, bt.Name)
			}
		}
		if ct, ok := o.customThemeByID(id); ok {
			return ct.Name
		}
		return ""
	}
	ui.ScrollView().Style(s.Grow(1), s.Width(s.Fill), s.Height(0), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(20), s.Padding(4, 36)).Children(func() {
			ui.Column().Style(obHero).Children(func() {
				ui.Image(mascot()).Style(s.Width(72), s.Height(72))
				onboardingHeroText(func() string { return locales.OnboardWelcomeTitle(appName()) }, locales.OnboardHelloSubtitle)
			})

			ui.Row().Style(s.Direction(s.Horizontal), s.Gap(32), s.Align(s.Start), s.Justify(s.Center), s.Width(s.Fill)).Children(func() {
				ui.Column().Style(s.Width(210), s.Gap(7), s.NoShrink(true)).Children(func() {
					ui.Row().Style(s.Direction(s.Horizontal), s.Height(16), s.Align(s.Center), s.Width(s.Fill)).Children(func() {
						ui.Text(locales.AppearanceLangSection).Style(s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(s.Palette.TextMuted))
					})
					ui.Dynamic(func() {
						_ = c.Locale()
						opts, _, _ := onboardLocaleOptions(o.uiLocaleTag.Get())
						ui.Select(o.uiLocaleLabel, opts).Label(locales.AppearanceLangSection).Style(s.Width(s.Fill))
					})
					ui.Row().Style(s.Direction(s.Horizontal), s.Gap(5), s.Align(s.Start), s.Width(s.Fill), s.Padding(2, 0, 0, 0)).Children(func() {
						ui.Icon(iconSparkles).Style(s.Width(11), s.Height(11), s.TextColor(s.Palette.Accent), s.NoShrink(true), s.Margin(2, 0, 0, 0))
						ui.Text(func() string {
							_ = c.Locale()
							if _, name, ok := a.missingSystemLocale(); ok {
								return locales.OnboardAILocaleHintForLang(name)
							}
							return locales.OnboardAILocaleHint()
						}).Style(s.Grow(1), s.FontSize(11), s.TextColor(s.Palette.TextMuted))
					})
				})

				ui.Column().Style(s.Width(220), s.Gap(7), s.NoShrink(true)).Children(func() {
					ui.Row().Style(s.Direction(s.Horizontal), s.Width(s.Fill), s.Height(16), s.Align(s.Center), s.Gap(6)).Children(func() {
						ui.Text(locales.AppearanceTheme).Style(s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(s.Palette.TextMuted), s.NoShrink(true))
						ui.Spacer()
						ui.Text(func() string {
							_ = c.Locale()
							if h := o.hoveredThemeID.Get(); h != "" {
								if lbl := themeLabelForID(h); lbl != "" {
									return lbl
								}
							}
							th := o.activeTheme.Get()
							if o.customAccent.Get() != "" {
								return locales.AppearanceCustomBadge()
							}
							return localizedPresetName(th.ID, th.Name)
						}).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
					})
					ui.Dynamic(func() {
						_ = c.Locale()
						labels := localizedThemeLabels()
						ui.Row().Style(s.Direction(s.Horizontal), s.Gap(8), s.Align(s.Center)).Children(func() {
							for i, label := range labels {
								i, label := i, label
								onboardingThemeChoice(o, i, label)
							}
						})
					})
					ui.Row().Style(s.Direction(s.Horizontal), s.Gap(7), s.Align(s.Center), s.Justify(s.Center), s.Width(s.Fill), s.Wrap(true), s.Padding(2, 0, 0, 0)).Children(func() {
						for _, bt := range core.BuiltinThemes() {
							bt := bt
							dotColor := s.LightDark(s.Hex(bt.Light.Accent), s.Hex(bt.Dark.Accent))
							a.onboardingThemeDot(
								o,
								bt.ID,
								func() string { return localizedPresetName(bt.ID, bt.Name) },
								func() s.Color { return dotColor },
							)
						}
						ui.For(customThemeIDs, func(id string) string { return id }, func(id string) {
							a.onboardingThemeDot(
								o,
								id,
								func() string {
									if ct, ok := o.customThemeByID(id); ok {
										return ct.Name
									}
									return id
								},
								func() s.Color {
									if ct, ok := o.customThemeByID(id); ok {
										return s.LightDark(s.Hex(ct.Light.Accent), s.Hex(ct.Dark.Accent))
									}
									return s.Palette.Accent
								},
							)
						})
					})
				})
			})

			ui.Show(func() bool { return !o.freeNoticeDismissed.Get() }, func() {
				ui.Row().Style(
					s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(12),
					s.Width(s.Fill), s.MaxWidth(462), s.Padding(8, 12), s.Radius(11),
					s.Background(s.Palette.Surface.Alpha(0.45)),
					s.BorderWidth(1), s.BorderColor(s.Palette.Border.Alpha(0.48)),
				).Children(func() {
					ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
						ui.Row().Style(s.Direction(s.Horizontal), s.Gap(5), s.Align(s.Center)).Children(func() {
							ui.Icon(iconShield).Style(s.Width(12), s.Height(12), s.TextColor(s.Palette.TextMuted), s.NoShrink(true))
							ui.Text(locales.FreeNoticeBadge).Style(s.FontSize(11.5), s.FontWeight(s.Semibold), s.TextColor(s.Palette.TextMuted))
						})
						ui.Text(locales.FreeNoticeFull).Style(s.FontSize(10.5), s.TextColor(s.Palette.TextMuted.Alpha(0.85)))
					})
					ui.Button(locales.PanelFreeNoticeDismiss).Style(
						s.FontSize(11), s.FontWeight(s.Semibold), s.Padding(3, 11), s.MinHeight(24), s.Radius(999),
						s.NoShrink(true),
						s.Background(s.Palette.Surface.Alpha(0.85)),
						s.BorderWidth(1), s.BorderColor(s.Palette.Border.Alpha(0.85)),
						s.TextColor(s.Palette.Text),
						s.Hover(s.Background(s.Palette.Accent), s.BorderColor(s.Palette.Accent), s.TextColor(s.Palette.AccentText)),
						s.Pressed(s.Background(s.Palette.AccentPressed), s.BorderColor(s.Palette.AccentPressed), s.TextColor(s.Palette.AccentText)),
					).OnClick(func() {
						o.freeNoticeDismissed.Set(true)
						_ = a.kernel.DismissFreeNotice()
					})
				})
			})
		})
	})

	ui.Watch(c.Locale, func(_, _ string) {
		_, _, tagToLabel := onboardLocaleOptions(o.uiLocaleTag.Peek())
		if lbl, ok := tagToLabel[o.uiLocaleTag.Peek()]; ok && lbl != o.uiLocaleLabel.Peek() {
			// The label follows the language; it must not set the language again.
			o.skipLocaleLabel = lbl
			o.uiLocaleLabel.Set(lbl)
		}
	})

	// The first run only records the label the screen opens with: a language
	// chosen before (a pack made by AI included) must not be reset by it.
	localeLabelReady := false
	ui.Watch(o.uiLocaleLabel.Get, func(lbl, prev string) {
		if !localeLabelReady {
			localeLabelReady = true
			return
		}
		if lbl == o.skipLocaleLabel {
			o.skipLocaleLabel = ""
			return
		}
		if lbl == "" || lbl == prev {
			return
		}
		_, labelToTag, _ := onboardLocaleOptions(o.uiLocaleTag.Peek())
		tag, ok := labelToTag[lbl]
		if !ok || tag == o.uiLocaleTag.Peek() {
			return
		}
		o.uiLocaleTag.Set(tag)
		if a.setLocale != nil {
			a.setLocale(tag)
		}
	})

	ui.Row().Style(obButtons).Children(func() {
		ui.Text(locales.OnboardEditLaterNote).Style(caption, s.Grow(1))
		ui.PrimaryButton(locales.OnboardStartSetup).Style(obPrimaryButton).OnClick(func() {
			o.step.Set(nextOnboardStep(obStepWelcome))
		})
	})
}

// Step 2: privacy-first system permissions (macOS only).
func obScrollBody(fn func()) {
	ui.ScrollView().Style(s.Grow(1), s.Width(s.Fill), s.Height(0), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
		ui.Column().Style(obBodyScroll).Children(fn)
	})
}

func (a *app) permissionsStep(o *onboarding) {
	ui.Column().Style(s.Width(s.Fill), s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Gap(22), s.Padding(0, 32)).Children(func() {
		ui.Column().Style(obHero).Children(func() {
			onboardingHeroText(locales.OnboardPermTitle, func() string { return locales.OnboardPermDesc(appName()) })
		})

		ui.Column().Style(obCard, s.Padding(6, 18)).Children(func() {
			permRow := func(ic *ui.SVG, title, tag, note, extra func() string, required bool, granted *ui.Signal[bool], p permissionflow.Permission, divider bool) {
				ui.Row().Style(obInsetRow).Children(func() {
					ui.Box().Style(obPermIconBox).Children(func() {
						ui.Icon(ic).Style(s.Width(18), s.Height(18))
					})
					ui.Column().Style(rowLabel).Children(func() {
						ui.Row().Style(s.Direction(s.Horizontal), s.Gap(6), s.Align(s.Center)).Children(func() {
							ui.Text(title).Style(s.FontSize(13), s.FontWeight(s.Bold))
							tagStyle := badge
							if required {
								tagStyle = badgeAccent
							}
							ui.Text(tag).Style(tagStyle)
						})
						ui.Text(note).Style(caption)
						if extra != nil {
							ui.Text(extra).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
						}
					})
					ui.Show(granted, func() {
						ui.Row().Style(obGrantedBadge).Children(func() {
							ui.Icon(iconCheck).Style(s.Width(12), s.Height(12))
							ui.Text(locales.GeneralPermGranted).Style(s.FontSize(11), s.FontWeight(s.Semibold))
						})
					}, func() {
						ui.Button(locales.OnboardPermBtn).Style(obSecondaryButton).OnClick(func() {
							a.guidePermission(p)
						})
					})
				})
				if divider {
					ui.Divider()
				}
			}

			permRow(iconSliders, locales.GeneralPermAxTitle, locales.OnboardPermRequired, locales.GeneralPermAxNote, nil, true, o.axGranted, permissionflow.Accessibility, true)
			permRow(iconCrop, locales.GeneralPermScrTitle, locales.OnboardPermOptional, locales.GeneralPermScrNote, func() string { return locales.OnboardPermScrRestart(appName()) }, false, o.scrGranted, permissionflow.ScreenRecording, false)
		})

		ui.Row().Style(s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.Center), s.Gap(7), s.Width(s.Fill)).Children(func() {
			ui.Box().Style(s.Dynamic(func() s.Attr {
				col := s.Palette.Accent
				if o.axGranted.Get() {
					col = s.Palette.Success
				}
				return s.Of(s.Width(7), s.Height(7), s.Radius(999), s.Background(col), s.NoShrink(true))
			}))
			ui.Text(func() string {
				if o.axGranted.Get() && o.scrGranted.Get() {
					return locales.OnboardPermStatusAllReady()
				}
				if o.axGranted.Get() {
					return locales.OnboardPermStatusAxReady()
				}
				return locales.OnboardPermStatusPending()
			}).Style(caption, s.TextAlign(s.Center))
		})
	})

	ui.Row().Style(obButtons).Children(func() {
		ui.Button(locales.OnboardPrev).Style(obQuietButton).OnClick(func() { o.step.Set(prevOnboardStep(obStepPermissions)) })
		ui.Spacer()
		ui.PrimaryButton(locales.OnboardContinue).Style(obPrimaryButton).OnClick(func() { o.step.Set(nextOnboardStep(obStepPermissions)) })
	})
}

// providerKeyURL is where a key of the kind is made.
func providerKeyURL(kind string) string {
	switch kind {
	case kindWorkbuddy:
		return "https://www.workbuddy.cn/profile/keys"
	case kindDeepseek:
		return "https://platform.deepseek.com/api_keys"
	case kindQwen:
		return "https://bailian.console.aliyun.com/?tab=model#/api-key"
	case kindOpenRouter:
		return "https://openrouter.ai/settings/keys"
	case kindOpenAI:
		return "https://platform.openai.com/api-keys"
	case kindAnthropic:
		return "https://console.anthropic.com/settings/keys"
	case kindGemini:
		return "https://aistudio.google.com/app/apikey"
	}
	return ""
}

// Step 3: Connect AI Provider + Local Gateway Auto-Discovery + models.dev Catalog + Connection Test.
func (a *app) modelStep(o *onboarding) {
	c := ui.Current()
	kind := func() string {
		if i := o.kind.Get(); i >= 0 && i < len(providerKinds) {
			return providerKinds[i].Kind
		}
		return kindCustom
	}

	// Kick off non-blocking localhost gateway discovery once when Step 3 mounts.
	if !o.discoveryStarted {
		o.discoveryStarted = true
		dCtx, dCancel := context.WithTimeout(context.Background(), 2*time.Second)
		discoveryDone := false
		ui.OnCleanup(func() {
			dCancel()
			if !discoveryDone {
				o.discoveryStarted = false
			}
		})
		post := c.Post
		go func() {
			defer dCancel()
			gws := a.kernel.DiscoverLocalGateways(dCtx)
			if dCtx.Err() != nil {
				return
			}
			post(func() {
				discoveryDone = true
				if len(gws) == 0 {
					return
				}
				o.localGateways.Set(gws)
				if !o.testOK.Peek() && len(o.models.Peek()) == 0 {
					a.syncOnboardingLocalGateway(o)
				}
			})
		}()
	}

	mounted := true
	ui.OnCleanup(func() {
		mounted = false
		o.stopKeyFetchTimer()
	})
	// A watch applies once as it is made; the first run only records the
	// state the step opened with, so coming back to this step keeps the
	// provider, key and models as they were.
	regionReady, kindReady, keyReady := false, false, false
	ui.Watch(o.region.Get, func(r, prev int) {
		if !regionReady {
			regionReady = true
			return
		}
		if r == o.suppressRegionTarget {
			o.suppressRegionTarget = -1
			return
		}
		if r != prev && r >= 0 && r < len(o.regionGroups) {
			o.kind.Set(kindsOfGroup(o.regionGroups[r])[0])
		}
	})
	ui.Watch(o.kind.Get, func(kIdx, prev int) {
		if !kindReady {
			kindReady = true
			return
		}
		if kIdx == o.suppressKindTarget {
			o.suppressKindTarget = -1
			return
		}
		if kIdx != prev && kIdx >= 0 && kIdx < len(providerKinds) {
			a.loadOnboardingKindState(o, providerKinds[kIdx].Kind)
		}
	})
	ui.Watch(o.catalogQuery.Get, func(q, prev string) {
		if q == prev {
			return
		}
		o.catalogHits.Set(a.kernel.SearchCatalogProviders(q, 8))
	})
	ui.Watch(o.key.Get, func(key, prev string) {
		key = strings.TrimSpace(key)
		if !keyReady {
			keyReady = true
			return
		}
		o.stopKeyFetchTimer()
		if key != "" && key == o.skipAutoFetchKey {
			o.skipAutoFetchKey = ""
			return
		}
		curKind := kindCustom
		if i := o.kind.Peek(); i >= 0 && i < len(providerKinds) {
			curKind = providerKinds[i].Kind
		}
		if key == strings.TrimSpace(prev) || len(key) < 20 || core.IsLocalKind(curKind) {
			return
		}
		seq := o.keyFetchSeq
		post := o.post
		o.keyFetchTimer = time.AfterFunc(700*time.Millisecond, func() {
			post(func() {
				if !mounted || seq != o.keyFetchSeq || o.step.Peek() != obStepProvider {
					return
				}
				nowKind := kindCustom
				if i := o.kind.Peek(); i >= 0 && i < len(providerKinds) {
					nowKind = providerKinds[i].Kind
				}
				if nowKind != curKind || strings.TrimSpace(o.key.Peek()) != key {
					return
				}
				a.fetchOnboardingModels(o, a.onboardingProvider(o), true, key)
			})
		})
	})

	obScrollBody(func() {
		ui.Column().Style(s.Width(s.Fill), s.Padding(0, 0, 2, 0)).Children(func() {
			onboardingHeroText(locales.OnboardModelTitle, locales.OnboardModelVaultDesc)
		})

		// Local gateway auto-discovery banner (Magpie, Ollama, LM Studio).
		ui.Dynamic(func() {
			_ = c.Locale()
			gws := a.onboardingVisibleGateways(o)
			if len(gws) == 0 {
				return
			}
			ui.Column().Style(s.Gap(6), s.Width(s.Fill)).Children(func() {
				for _, gw := range gws {
					gw := gw
					ui.Row().Style(obGatewayBanner).Children(func() {
						ui.Icon(providerIcon(gw.Kind, gw.CatalogID)).Style(s.Width(18), s.Height(18), s.TextColor(s.Palette.Accent), s.NoShrink(true))
						ui.Column().Style(s.Gap(1), s.Grow(1)).Children(func() {
							ui.Text(locales.OnboardLocalDetectedTitle(gw.Name)).Style(s.FontSize(13), s.FontWeight(s.Bold), s.TextColor(s.Palette.Text))
							ui.Text(localGatewayDetectedMeta(gw)).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
						})
						ui.PrimaryButton(locales.OnboardLocalOneClick).Style(smallButton).OnClick(func() {
							a.applyOnboardingGateway(o, gw)
						})
					})
				}
			})
		})

		ui.Row().Style(s.Direction(s.Horizontal), s.Align(s.Center), s.Width(s.Fill)).Children(func() {
			ui.Text(locales.OnboardProviderStepLabel).Style(obSectionLabel)
			ui.Spacer()
			if len(o.regionGroups) > 1 {
				ui.Dynamic(func() {
					_ = c.Locale()
					ui.Row().Style(s.Direction(s.Horizontal), s.Gap(4), s.Align(s.Center)).Children(func() {
						for r, g := range o.regionGroups {
							r, g := r, g
							ui.Button(groupLabelFor(g)).Style(s.Dynamic(func() s.Attr {
								if o.region.Get() == r {
									return obGroupTabOn
								}
								return obGroupTab
							})).OnClick(func() { o.region.Set(r) })
						}
					})
				})
			}
		})

		ui.Dynamic(func() {
			_ = c.Locale()
			r := o.region.Get()
			if r < 0 || r >= len(o.regionGroups) {
				r = 0
			}
			idxs := kindsOfGroup(o.regionGroups[r])
			isLocalGroup := o.regionGroups[r] == groupCustom
			running := o.localGateways.Get()
			ui.Row().Style(s.Direction(s.Horizontal), s.Gap(8), s.Width(s.Fill)).Children(func() {
				for pos, i := range idxs {
					pos, i := pos, i
					k := providerKinds[i].Kind
					cardStyle, selectedStyle := provCard, provCardOn
					ui.Button("").Label(localizedKindName(k)).Style(s.Dynamic(func() s.Attr {
						if o.kind.Get() == i {
							return selectedStyle
						}
						return cardStyle
					})).OnClick(func() { o.kind.Set(i) }).Children(func() {
						ui.Column().Style(s.Gap(6), s.Width(s.Fill)).Children(func() {
							ui.Row().Style(s.Direction(s.Horizontal), s.Align(s.Center), s.Width(s.Fill)).Children(func() {
								ui.Box().Style(s.Width(26), s.Height(26), s.Radius(8), s.Background(s.Palette.Background.Alpha(0.72)), s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true)).Children(func() {
									ui.Icon(providerIcon(k, "")).Style(s.Width(15), s.Height(15), s.TextColor(s.Palette.Text))
								})
								ui.Spacer()
								if isLocalGroup {
									if core.IsLocalKind(k) && slices.ContainsFunc(running, func(gw localGateway) bool { return gw.Kind == k }) {
										ui.Text(locales.OnboardLocalRunningBadge).Style(obRunningBadge)
									}
								} else if pos == 0 {
									ui.Text(locales.OnboardRecommendedBadge).Style(badgeAccent)
								}
							})
							ui.Column().Style(s.Gap(2), s.Width(s.Fill)).Children(func() {
								ui.Text(localizedKindName(k)).Style(s.FontSize(13), s.FontWeight(s.Bold), s.NoWrap(true))
								ui.Text(providerTagline(k)).Style(s.FontSize(10.5), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
							})
						})
					})
				}
			})
		})

		ui.Column().Style(obCard, s.Padding(12, 14), s.Gap(10)).Children(func() {
			ui.Row().Style(s.Direction(s.Horizontal), s.Align(s.Center), s.Width(s.Fill)).Children(func() {
				ui.Text(locales.OnboardConnectModelStepLabel).Style(s.FontSize(13), s.FontWeight(s.Bold))
				ui.Spacer()
				ui.Show(o.testOK, func() {
					ui.Row().Style(obGrantedBadge).Children(func() {
						ui.Icon(iconCheck).Style(s.Width(12), s.Height(12))
						ui.Text(locales.OnboardConnectedShort).Style(s.FontSize(11), s.FontWeight(s.Semibold))
					})
				})
			})

			a.onboardingCredentialView(o, kind)
			a.onboardingModelCards(o, kind)

			ui.Row().Style(s.Direction(s.Horizontal), s.Gap(8), s.Align(s.Center), s.Width(s.Fill)).Children(func() {
				ui.Dynamic(func() {
					if o.status.Get() == "" {
						return
					}
					ui.Text(o.status).Style(s.Dynamic(func() s.Attr {
						if o.statusErr.Get() {
							return s.Of(caption, s.TextColor(s.Palette.Danger), s.SingleLine(true), s.MaxWidth(260))
						}
						if o.testOK.Get() {
							return s.Of(caption, s.TextColor(s.Palette.Success), s.FontWeight(s.Semibold), s.SingleLine(true), s.MaxWidth(260))
						}
						return s.Of(caption, s.SingleLine(true), s.MaxWidth(260))
					}))
				})
				ui.Spacer()
				ui.Button(func() string {
					if o.testing.Get() {
						return locales.ProvidersTestingBtn()
					}
					return locales.ProvidersTestBtn()
				}).Style(smallButton).Disabled(o.testing).OnClick(func() { a.testOnboardingProvider(o) })
				// An OpenAI compatible server shows its key, model and catalog directly.
				ui.Show(func() bool { return kind() != kindCustom }, func() {
					ui.Button(func() string {
						if o.advancedOpen.Get() {
							return "▾ " + locales.OnboardAdvancedOptions()
						}
						return "▸ " + locales.OnboardAdvancedOptions()
					}).Style(linkButton).Label(locales.OnboardAdvancedOptions()).OnClick(func() {
						o.advancedOpen.Set(!o.advancedOpen.Peek())
					})
				})
			})

			ui.Show(func() bool { return o.advancedOpen.Get() && kind() != kindCustom }, func() {
				a.onboardingAdvancedView(o, kind)
			})
		})
	})

	ui.Row().Style(obButtons).Children(func() {
		ui.Button(locales.OnboardPrev).Style(obQuietButton).OnClick(func() { o.step.Set(prevOnboardStep(obStepProvider)) })
		ui.Spacer()
		ui.PrimaryButton(locales.OnboardSaveAndContinue).Style(obPrimaryButton).OnClick(func() {
			if err := a.saveOnboardingProvider(o); err != nil {
				o.statusErr.Set(true)
				o.testOK.Set(false)
				o.status.Set(localizeCoreError(err))
				return
			}
			o.statusErr.Set(false)
			if tag, name, ok := a.shouldOfferOnboardingLocalize(o); ok {
				o.aiLocTag, o.aiLocName = tag, name
				o.aiLocDone.Set(false)
				o.aiLocBusy.Set(false)
				o.aiLocStatus.Set("")
				o.aiLocStatusErr.Set(false)
				o.step.Set(obStepLocalize)
				return
			}
			o.step.Set(nextOnboardStep(obStepProvider))
		})
	})
}

func (a *app) onboardingCredentialView(o *onboarding, kind func() string) {
	ui.Show(func() bool { return kind() == kindChatGPT }, func() {
		ui.Column().Style(s.Gap(8), s.Width(s.Fill)).Children(func() {
			ui.Row().Style(obConnectRow).Children(func() {
				ui.Show(func() bool { return o.account.Get() != "" }, func() {
					ui.Icon(iconCheck).Style(s.Width(14), s.Height(14), s.TextColor(s.Palette.Success), s.NoShrink(true))
					ui.Text(func() string { return locales.ProvidersSignedInAs(o.account.Get()) }).Style(s.FontSize(12), s.TextColor(s.Palette.Text), s.Grow(1), s.SingleLine(true))
				}, func() {
					ui.Show(o.loggingIn, func() {
						ui.Text(locales.ProvidersWaitBrowserLogin).Style(statusText, s.Grow(1))
						ui.Show(func() bool { return !o.cgCallbackFallback.Get() }, func() {
							ui.Button(locales.ProvidersCallbackPasteToggle).Style(linkButton).OnClick(func() {
								o.cgCallbackFallback.Set(true)
							})
						})
						ui.Button(locales.ProvidersCancel).Style(smallButton).OnClick(o.cancelLogin)
					}, func() {
						ui.Text(locales.OnboardSignInFetchModels).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.Grow(1))
						ui.PrimaryButton(locales.ProvidersSignInChatGPT).Style(smallButton).OnClick(func() { a.onboardingChatGPTSignIn(o) })
					})
				})
			})
			ui.Show(func() bool { return o.loggingIn.Get() && o.cgCallbackFallback.Get() }, func() {
				ui.Column().Style(s.Gap(6), s.Width(s.Fill), s.Padding(8, 10), s.Radius(8),
					s.Background(s.Palette.Warning.Alpha(0.08)), s.BorderColor(s.Palette.Warning.Alpha(0.32)), s.BorderWidth(1)).Children(func() {
					ui.Text(locales.ProvidersCallbackFallbackHint).Style(caption, s.TextColor(s.Palette.Warning))
					ui.Row().Style(s.Direction(s.Horizontal), s.Gap(8), s.Align(s.Center), s.Width(s.Fill)).Children(func() {
						ui.TextInput(o.cgCallbackURL).Placeholder(locales.ProvidersCallbackPlaceholder).Label(locales.ProvidersCallbackPasteToggle).Style(s.Grow(1))
						ui.PrimaryButton(locales.ProvidersCallbackSubmit).Style(smallButton).OnClick(func() {
							raw := strings.TrimSpace(o.cgCallbackURL.Peek())
							if raw != "" && o.cgCallbackCh != nil {
								select {
								case o.cgCallbackCh <- raw:
								default:
								}
							}
						})
					})
				})
			})
		})
	})

	ui.Show(func() bool { return kind() == kindWorkbuddy }, func() {
		ui.Row().Style(obConnectRow).Children(func() {
			ui.Show(func() bool { return o.account.Get() != "" }, func() {
				ui.Icon(iconCheck).Style(s.Width(14), s.Height(14), s.TextColor(s.Palette.Success), s.NoShrink(true))
				ui.Text(func() string { return locales.ProvidersSignedInAs(o.account.Get()) }).Style(s.FontSize(12), s.TextColor(s.Palette.Text), s.Grow(1), s.SingleLine(true))
			}, func() {
				ui.Show(o.loggingIn, func() {
					ui.Text(locales.ProvidersWaitBrowserLogin).Style(statusText, s.Grow(1))
					ui.Button(locales.ProvidersCancel).Style(smallButton).OnClick(o.cancelLogin)
				}, func() {
					ui.Text(locales.OnboardSignInFetchModels).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.Grow(1))
					ui.PrimaryButton(locales.ProvidersSignInWB).Style(smallButton).OnClick(func() { a.onboardingSignIn(o) })
				})
			})
		})
		ui.Show(o.advancedOpen, func() {
			ui.Link(locales.OnboardWBKeyLink(), wbKeysPage).Style(s.FontSize(11)).Label(locales.OnboardWBKeyLinkLabel())
			ui.TextInput(o.key).Password(true).Placeholder(locales.OnboardWBKeyPlaceholder).Label("API Key").Style(fieldStyle)
		})
	})

	ui.Show(func() bool { return kind() == kindOpenRouter }, func() {
		ui.Row().Style(obConnectRow).Children(func() {
			ui.Show(func() bool { return strings.TrimSpace(o.key.Get()) != "" || o.hasSavedKey.Get() }, func() {
				ui.Icon(iconCheck).Style(s.Width(14), s.Height(14), s.TextColor(s.Palette.Success), s.NoShrink(true))
				ui.Text(locales.OnboardORConnected).Style(s.FontSize(12), s.TextColor(s.Palette.Text), s.Grow(1), s.SingleLine(true))
			}, func() {
				ui.Show(o.loggingIn, func() {
					ui.Text(locales.ProvidersBrowserAuthWait).Style(statusText, s.Grow(1))
					ui.Button(locales.ProvidersCancel).Style(smallButton).OnClick(o.cancelLogin)
				}, func() {
					ui.Text(locales.OnboardSignInFetchModels).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.Grow(1))
					ui.PrimaryButton(locales.ProvidersORConnectRec).Style(smallButton).OnClick(func() { a.onboardingORSignIn(o) })
				})
			})
		})
	})

	ui.Show(func() bool {
		if kind() == kindWorkbuddy || kind() == kindChatGPT || kind() == kindCustom || core.IsLocalKind(kind()) {
			return false
		}
		return kind() != kindOpenRouter || o.advancedOpen.Get()
	}, func() {
		ui.Column().Style(s.Gap(6), s.Width(s.Fill)).Children(func() {
			ui.Row().Style(s.Direction(s.Horizontal), s.Gap(8), s.Align(s.Center), s.Width(s.Fill)).Children(func() {
				ui.Text("API Key").Style(s.FontSize(12), s.FontWeight(s.Semibold))
				ui.Show(o.hasSavedKey, func() {
					ui.Text(func() string { return locales.ProvidersBadgeKeySaved(o.savedKeyMask.Get()) }).Style(obGrantedBadge)
				})
				ui.Spacer()
				ui.Dynamic(func() {
					if u := providerKeyURL(kind()); u != "" {
						ui.Link(locales.OnboardGetKeyLink(), u).Style(s.FontSize(11)).Label(locales.OnboardGetKeyLink())
					}
				})
			})
			ui.TextInput(o.key).Password(true).Placeholder("sk-…").Label("API Key").Style(fieldStyle)
			ui.Show(func() bool { return strings.TrimSpace(o.key.Get()) == "" && !o.hasSavedKey.Get() }, func() {
				ui.Text(locales.OnboardEnterKeyFetchModels).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
			})
		})
	})

	ui.Show(func() bool { return core.IsLocalKind(kind()) }, func() {
		ui.Column().Style(s.Gap(6), s.Width(s.Fill)).Children(func() {
			ui.Text(locales.ProvidersBaseURL).Style(s.FontSize(12), s.FontWeight(s.Semibold))
			ui.TextInput(o.base).Placeholder(func() string { return core.DefaultLocalBaseURL(kind()) }).Label(locales.ProvidersBaseURL()).Style(fieldStyle)
			ui.Show(o.advancedOpen, func() {
				ui.TextInput(o.key).Password(true).Placeholder(locales.ProvidersKeyOptionalPlaceholder).Label("API Key").Style(fieldStyle)
			})
		})
	})

	ui.Show(func() bool { return kind() == kindCustom }, func() {
		ui.Column().Style(s.Gap(6), s.Width(s.Fill)).Children(func() {
			ui.Show(func() bool { return strings.TrimSpace(o.customName.Get()) != "" }, func() {
				ui.Row().Style(s.Direction(s.Horizontal), s.Gap(6), s.Align(s.Center)).Children(func() {
					ui.Icon(func() *ui.SVG { return providerIcon(kindCustom, o.catalogID.Get()) }).Style(s.Width(15), s.Height(15), s.TextColor(s.Palette.Accent), s.NoShrink(true))
					ui.Text(o.customName).Style(s.FontSize(12), s.FontWeight(s.Semibold))
				})
			})
			catalogProviderPickerView(o.catalogOpen, o.catalogQuery, o.catalogHits, o.catalogBusy,
				func() { a.ensureOnboardingCatalog(o) },
				func(cp catalogProvider) { a.applyOnboardingCatalogProvider(o, cp) })
			ui.Text(locales.ProvidersBaseURL).Style(s.FontSize(12), s.FontWeight(s.Semibold))
			ui.TextInput(o.base).Placeholder("https://api.example.com/v1").Label(locales.ProvidersBaseURL()).Style(fieldStyle)
			ui.Row().Style(s.Direction(s.Horizontal), s.Gap(8), s.Align(s.Center), s.Width(s.Fill)).Children(func() {
				ui.Text("API Key").Style(s.FontSize(12), s.FontWeight(s.Semibold))
				ui.Show(o.hasSavedKey, func() {
					ui.Text(func() string { return locales.ProvidersBadgeKeySaved(o.savedKeyMask.Get()) }).Style(obGrantedBadge)
				})
			})
			ui.TextInput(o.key).Password(true).Placeholder(func() string {
				if o.hasSavedKey.Get() {
					return locales.ProvidersKeySavedPlaceholder()
				}
				if o.catalogID.Get() != "" {
					return "sk-…"
				}
				return locales.ProvidersKeyOptionalPlaceholder()
			}).Label("API Key").Style(fieldStyle)
		})
	})
}

type onboardingModelChoice struct {
	id      string
	title   string
	caption string
}

func (a *app) onboardingModelChoices(o *onboarding, kind string) []onboardingModelChoice {
	// An OpenAI compatible server is the user's own pick, whichever service
	// of the catalog it is: nothing is suggested for it.
	if kind == kindCustom {
		return nil
	}
	const maxChoices = 3
	fetched := map[string]modelOption{}
	for _, m := range o.models.Get() {
		fetched[m.ID] = m
	}
	seen := map[string]bool{}
	out := make([]onboardingModelChoice, 0, maxChoices)
	add := func(id string) {
		id = strings.TrimSpace(id)
		if id == "" || seen[id] || len(out) >= maxChoices {
			return
		}
		seen[id] = true
		opt, ok := fetched[id]
		out = append(out, onboardingModelChoice{
			id:      id,
			title:   onboardingModelTitle(id),
			caption: onboardingModelCaption(id, opt, ok),
		})
	}
	for _, id := range a.kernel.RecommendedFastModels(kind, o.catalogID.Get()) {
		add(id)
	}
	models := o.models.Get()
	for _, m := range models {
		if core.IsChatModelOption(m) {
			add(m.ID)
		}
	}
	for _, m := range models {
		if !core.IsChatModelOption(m) {
			add(m.ID)
		}
	}
	return out
}

func onboardingModelTitle(id string) string {
	base := strings.TrimSpace(id)
	if i := strings.LastIndex(base, "/"); i >= 0 {
		base = base[i+1:]
	}
	base = strings.TrimSuffix(base, ":free")
	parts := strings.FieldsFunc(base, func(r rune) bool { return r == '-' || r == '_' || r == ' ' })
	for i, part := range parts {
		lower := strings.ToLower(part)
		switch lower {
		case "gpt", "glm", "api", "o1", "o3", "o4":
			parts[i] = strings.ToUpper(part)
		case "deepseek":
			parts[i] = "DeepSeek"
		case "kimi":
			parts[i] = "Kimi"
		case "qwen":
			parts[i] = "Qwen"
		case "claude":
			parts[i] = "Claude"
		case "gemini":
			parts[i] = "Gemini"
		default:
			if part != "" {
				r, size := utf8.DecodeRuneInString(part)
				parts[i] = strings.ToUpper(string(r)) + part[size:]
			}
		}
	}
	if len(parts) == 0 {
		return id
	}
	// "5-5" in claude-opus-5-5 is a version, 5.5.
	words := make([]string, 0, len(parts))
	for i, part := range parts {
		if i > 0 && isDigits(part) && isDigits(parts[i-1]) {
			words[len(words)-1] += "." + part
			continue
		}
		words = append(words, part)
	}
	return strings.Join(words, " ")
}

func isDigits(s string) bool {
	return s != "" && strings.Trim(s, "0123456789") == ""
}

func onboardingModelCaption(id string, opt modelOption, ok bool) string {
	if (ok && opt.OCR) || core.IsDedicatedOCRModel(id) {
		return locales.ProvidersTagOCR()
	}
	if ok {
		if opt.Free {
			return locales.OnboardModelFreeCaption()
		}
		if opt.Images {
			return locales.OnboardModelVisionCaption()
		}
	}
	lower := strings.ToLower(id)
	if strings.Contains(lower, "flash") || strings.Contains(lower, "mini") || strings.Contains(lower, "haiku") || strings.Contains(lower, "nano") || strings.Contains(lower, "lite") {
		return locales.OnboardModelFastCaption()
	}
	return locales.OnboardModelBalancedCaption()
}

func (a *app) onboardingModelCards(o *onboarding, kind func() string) {
	c := ui.Current()
	ui.Dynamic(func() {
		_ = c.Locale()
		choices := a.onboardingModelChoices(o, kind())
		if len(choices) == 0 {
			calm := func(text func() string) {
				ui.Text(text).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.TextAlign(s.Center), s.Width(s.Fill))
			}
			if o.fetching.Get() {
				calm(locales.ProvidersFetchingModels)
				return
			}
			if (kind() == kindWorkbuddy || kind() == kindChatGPT) && o.account.Get() == "" && strings.TrimSpace(o.key.Get()) == "" && !o.hasSavedKey.Get() {
				calm(locales.OnboardModelsAfterSignIn)
				return
			}
			hasFetched := len(o.models.Get()) > 0
			note := ""
			if !hasFetched {
				switch {
				case kind() == kindCustom && o.catalogID.Get() != "":
					note = locales.OnboardEnterKeyFetchModels()
				case core.IsLocalKind(kind()) || kind() == kindCustom:
					note = locales.OnboardLocalFetchModels()
				case kind() == kindWorkbuddy || kind() == kindChatGPT:
					// Signed in, yet the list did not load: the key note would mislead.
					note = ""
				default:
					note = locales.OnboardEnterKeyFetchModels()
				}
			}
			ui.Column().Style(s.Gap(6), s.Width(s.Fill)).Children(func() {
				if note != "" {
					ui.Text(note).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
				}
				ui.Row().Style(s.Direction(s.Horizontal), s.Gap(8), s.Align(s.Center), s.Width(s.Fill)).Children(func() {
					ui.TextInput(o.model).Placeholder(locales.ProvidersModelPlaceholder).Label(locales.ProvidersModelLabel()).Style(s.Grow(1))
					ui.Button(locales.ProvidersFetchModelsBtn).Style(smallButton).Disabled(o.fetching.Get).OnClick(func() {
						a.fetchOnboardingModels(o, a.onboardingProvider(o), false, strings.TrimSpace(o.key.Peek()))
					})
				})
				if hasFetched {
					ui.Combobox(o.model, modelIDs(o.models)).Placeholder(locales.ProvidersFilterModelsPlaceholder).Label(locales.ProvidersSelectModelLabel()).Style(s.Width(s.Fill))
				}
			})
			return
		}
		ui.Row().Style(s.Direction(s.Horizontal), s.Gap(8), s.Width(s.Fill)).Children(func() {
			for _, choice := range choices {
				choice := choice
				ui.Button("").Label(choice.id).Style(s.Dynamic(func() s.Attr {
					if strings.TrimSpace(o.model.Get()) == choice.id {
						return obModelCardOn
					}
					return obModelCard
				})).OnClick(func() {
					o.model.Set(choice.id)
					o.testOK.Set(false)
				}).Children(func() {
					ui.Column().Style(s.Gap(3), s.Width(s.Fill)).Children(func() {
						ui.Row().Style(s.Direction(s.Horizontal), s.Align(s.Center), s.Width(s.Fill)).Children(func() {
							ui.Text(choice.title).Style(s.FontSize(11.5), s.FontWeight(s.Bold), s.SingleLine(true), s.Grow(1))
							ui.Show(func() bool { return strings.TrimSpace(o.model.Get()) == choice.id }, func() {
								ui.Icon(iconCheck).Style(s.Width(13), s.Height(13), s.TextColor(s.Palette.Accent), s.NoShrink(true))
							})
						})
						ui.Text(choice.caption).Style(s.FontSize(10.5), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
					})
				})
			}
		})
	})
}

// onboardingVisibleGateways are the detected local runtimes the guide still
// offers to connect: not those already saved as a provider, nor the one the
// screen has just connected.
func (a *app) onboardingVisibleGateways(o *onboarding) []localGateway {
	gws := o.localGateways.Get()
	curKind, curBase := kindCustom, ""
	if i := o.kind.Get(); i >= 0 && i < len(providerKinds) {
		curKind = providerKinds[i].Kind
	}
	curBase = core.NormalizeLocalBaseURL(o.base.Get())
	connected := o.testOK.Get() || len(o.models.Get()) > 0
	saved := a.config().Providers
	var out []localGateway
	for _, gw := range gws {
		if slices.ContainsFunc(saved, func(p core.Provider) bool { return core.GatewayMatchesProvider(gw, p) }) {
			continue
		}
		if connected && ((core.IsLocalKind(gw.Kind) && curKind == gw.Kind) || (curBase != "" && curBase == core.NormalizeLocalBaseURL(gw.BaseURL))) {
			continue
		}
		out = append(out, gw)
	}
	return out
}

func (a *app) onboardingAdvancedView(o *onboarding, kind func() string) {
	ui.Column().Style(s.Gap(8), s.Width(s.Fill)).Children(func() {
		ui.Divider()
		ui.Show(func() bool { return len(a.onboardingModelChoices(o, kind())) > 0 }, func() { a.modelPicker(o) })

		catalogProviderPickerView(o.catalogOpen, o.catalogQuery, o.catalogHits, o.catalogBusy,
			func() { a.ensureOnboardingCatalog(o) },
			func(cp catalogProvider) { a.applyOnboardingCatalogProvider(o, cp) })
	})
}

// catalogProviderPickerView is the "more providers" disclosure with its search
// and list of the models.dev catalog, shared by the guide and the settings.
func catalogProviderPickerView(
	open *ui.Signal[bool],
	query *ui.Signal[string],
	hits *ui.Signal[[]catalogProvider],
	busy *ui.Signal[bool],
	onOpen func(),
	onPick func(catalogProvider),
) {
	c := ui.Current()
	ui.Column().Style(s.Gap(6), s.Width(s.Fill)).Children(func() {
		ui.Button(func() string {
			if open.Get() {
				return "▾ " + locales.OnboardMoreProvidersToggle()
			}
			return "▸ " + locales.OnboardMoreProvidersToggle()
		}).Style(linkButton, s.AlignSelf(s.Start)).Label(locales.OnboardMoreProvidersToggle()).OnClick(func() {
			next := !open.Peek()
			open.Set(next)
			if next && onOpen != nil {
				onOpen()
			}
		})
		ui.Show(open, func() {
			ui.Column().Style(obCard, s.Padding(12, 14), s.Gap(8)).Children(func() {
				ui.TextInput(query).Placeholder(locales.OnboardMoreProvidersSearch).Label(locales.OnboardMoreProvidersToggle()).Style(fieldStyle)
				ui.Dynamic(func() {
					_ = c.Locale()
					isBusy := busy.Get()
					list := hits.Get()
					if isBusy && len(list) == 0 {
						ui.Text(locales.OnboardCatalogLoading).Style(caption)
						return
					}
					if len(list) == 0 {
						ui.Text(locales.OnboardCatalogEmpty).Style(caption)
						return
					}
					ui.Column().Style(s.Gap(4), s.Width(s.Fill)).Children(func() {
						for _, cp := range list {
							cp := cp
							ui.Button("").Label(cp.Name).Style(obCatalogRow).OnClick(func() {
								if onPick != nil {
									onPick(cp)
								}
							}).Children(func() {
								ui.Icon(providerIcon(kindCustom, cp.ID)).Style(s.Width(15), s.Height(15), s.TextColor(s.Palette.Text), s.NoShrink(true))
								ui.Text(cp.Name).Style(s.FontSize(12), s.FontWeight(s.Semibold), s.NoWrap(true))
								ui.Text(cp.API).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.SingleLine(true), s.Grow(1))
							})
						}
					})
				})
			})
		})
	})
}

func (a *app) testOnboardingProvider(o *onboarding) {
	if o.testing.Peek() {
		return
	}
	p := a.onboardingProvider(o)
	key := strings.TrimSpace(o.key.Peek())
	if err := validateBaseURL(p.BaseURL); err != nil {
		o.statusErr.Set(true)
		o.testOK.Set(false)
		o.status.Set(localizeCoreError(err))
		return
	}
	if p.Model == "" {
		o.statusErr.Set(true)
		o.testOK.Set(false)
		o.status.Set(localizeCoreError(errNoModel))
		return
	}
	o.testing.Set(true)
	o.testOK.Set(false)
	o.statusErr.Set(false)
	o.status.Set(locales.ProvidersTestingStatus())
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	o.testCancel = cancel
	o.testGen++
	gen := o.testGen
	post := o.post
	go func() {
		defer cancel()
		start := time.Now()
		result, err := a.kernel.TestProvider(ctx, p, key)
		sec := strconv.FormatFloat(time.Since(start).Seconds(), 'f', 1, 64)
		post(func() {
			if gen != o.testGen {
				return
			}
			o.testing.Set(false)
			if err != nil {
				if ctx.Err() == context.Canceled {
					return
				}
				o.statusErr.Set(true)
				o.testOK.Set(false)
				o.status.Set(locales.ProvidersConnectFailed(localizeCoreError(err)))
				return
			}
			o.statusErr.Set(false)
			o.testOK.Set(true)
			o.status.Set(locales.ProvidersTestOK(sec, firstLine(result.Text)))
		})
	}()
}

func (a *app) onboardingORSignIn(o *onboarding) {
	if o.loggingIn.Peek() {
		return
	}
	o.loggingIn.Set(true)
	o.status.Set("")
	o.statusErr.Set(false)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	o.cancel = cancel
	o.loginGen++
	gen := o.loginGen
	post, openURL := o.post, o.openURL
	provider := a.onboardingProvider(o)
	go func() {
		defer cancel()
		key, err := a.kernel.ConnectOpenRouter(ctx, "", func(u string) { post(func() { openURL(u) }) })
		post(func() {
			if gen != o.loginGen {
				return
			}
			o.loggingIn.Set(false)
			if err != nil {
				if ctx.Err() == nil {
					o.statusErr.Set(true)
					o.status.Set(locales.ProvidersConnectFailed(localizeCoreError(err)))
				}
				return
			}
			trimmed := strings.TrimSpace(key)
			if strings.TrimSpace(o.key.Peek()) != trimmed {
				// This key is fetched right here; the key watcher must not
				// fetch it a second time.
				o.skipAutoFetchKey = trimmed
			}
			o.key.Set(key)
			o.statusErr.Set(false)
			o.status.Set(locales.OnboardORConnected())
			a.fetchOnboardingModels(o, provider, true, trimmed)
		})
	}()
}

func (a *app) onboardingChatGPTSignIn(o *onboarding) {
	if o.loggingIn.Peek() {
		return
	}
	o.loggingIn.Set(true)
	o.cgCallbackFallback.Set(false)
	o.cgCallbackURL.Set("")
	o.status.Set("")
	o.statusErr.Set(false)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	o.cancel = cancel
	o.loginGen++
	gen := o.loginGen
	cbCh := make(chan string, 1)
	o.cgCallbackCh = cbCh
	post, openURL := o.post, o.openURL
	provider := a.onboardingProvider(o)
	go func() {
		defer cancel()
		account, err := a.kernel.SignInChatGPT(ctx, provider, core.ChatGPTSignInOptions{
			OpenURL: func(u string) { post(func() { openURL(u) }) },
			OnPortBusy: func() {
				post(func() {
					if gen == o.loginGen {
						o.cgCallbackFallback.Set(true)
					}
				})
			},
			ManualCallback: cbCh,
		})
		post(func() {
			if gen != o.loginGen {
				return
			}
			o.loggingIn.Set(false)
			o.cgCallbackFallback.Set(false)
			o.cgCallbackURL.Set("")
			o.cgCallbackCh = nil
			if err != nil {
				if ctx.Err() == nil {
					o.statusErr.Set(true)
					o.status.Set(locales.ProvidersSignInFailed(localizeCoreError(err)))
				}
				return
			}
			if account == "" {
				account = "ChatGPT"
			}
			o.account.Set(account)
			a.fetchOnboardingModels(o, provider, true, "")
		})
	}()
}

func (a *app) onboardingSignIn(o *onboarding) {
	if o.loggingIn.Peek() {
		return
	}
	o.loggingIn.Set(true)
	o.status.Set("")
	o.statusErr.Set(false)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	o.cancel = cancel
	o.loginGen++
	gen := o.loginGen
	post, openURL := o.post, o.openURL
	provider := a.onboardingProvider(o)
	go func() {
		defer cancel()
		account, err := a.kernel.SignInWorkBuddy(ctx, provider, func(u string) { post(func() { openURL(u) }) })
		post(func() {
			if gen != o.loginGen {
				return
			}
			o.loggingIn.Set(false)
			if err != nil {
				if ctx.Err() == nil {
					o.statusErr.Set(true)
					o.status.Set(locales.ProvidersSignInFailed(localizeCoreError(err)))
				}
				return
			}
			name := account
			if name == "" {
				name = locales.ProvidersWBDefaultAccount()
			}
			o.account.Set(name)
			a.fetchOnboardingModels(o, provider, true, "")
		})
	}()
}

func (a *app) onboardingProvider(o *onboarding) provider {
	k := providerKinds[o.kind.Peek()]
	base := k.BaseURL
	if k.Kind == kindCustom || core.IsLocalKind(k.Kind) {
		if b := strings.TrimSpace(o.base.Peek()); b != "" {
			base = b
		}
	}
	name := k.Name
	if k.Kind == kindCustom {
		if n := strings.TrimSpace(o.customName.Peek()); n != "" {
			name = n
		}
	}
	id := o.matchedID
	if id == "" {
		cfg := a.config()
		if k.Kind == kindWorkbuddy || k.Kind == kindChatGPT {
			id = k.Kind
		} else if _, exists := cfg.ProviderExact(k.Kind); !exists {
			id = k.Kind
		}
	}
	return provider{
		ID:        id,
		Kind:      k.Kind,
		CatalogID: strings.TrimSpace(o.catalogID.Peek()),
		Name:      name,
		BaseURL:   base,
		Model:     strings.TrimSpace(o.model.Peek()),
	}
}

// selectOnboardingKind moves the provider choice to targetKind without the
// kind watcher reloading the state of the kind: the caller fills it in. A
// watch runs after the handler that set the signal, so the watcher consumes
// these targets itself rather than a flag a defer would clear too early.
func (a *app) selectOnboardingKind(o *onboarding, targetKind string) {
	kIdx := slices.IndexFunc(providerKinds, func(k core.ProviderKind) bool { return k.Kind == targetKind })
	if kIdx < 0 {
		return
	}
	for r, g := range o.regionGroups {
		if slices.Contains(kindsOfGroup(g), kIdx) {
			if o.region.Peek() != r {
				o.suppressRegionTarget = r
				o.region.Set(r)
			}
			break
		}
	}
	if o.kind.Peek() != kIdx {
		o.suppressKindTarget = kIdx
		o.kind.Set(kIdx)
	}
}

func (a *app) applyOnboardingGateway(o *onboarding, gw localGateway) {
	o.resetProviderWork()
	o.matchedID = ""
	a.selectOnboardingKind(o, gw.Kind)
	o.base.Set(gw.BaseURL)
	o.key.Set("")
	o.hasSavedKey.Set(false)
	o.savedKeyMask.Set("")
	o.catalogID.Set(gw.CatalogID)
	if gw.Kind == kindCustom {
		o.customName.Set(gw.Name)
	} else {
		o.customName.Set("")
	}
	o.models.Set(gw.Models)
	if len(gw.Models) > 0 {
		o.model.Set(core.PickDefaultChatModel(gw.Models))
		o.status.Set(localGatewayDetectedMeta(gw))
	} else {
		o.model.Set("")
		o.status.Set(locales.OnboardLocalDetectedMetaNoCount())
	}
	o.statusErr.Set(false)
	o.testOK.Set(true)
}

func (a *app) ensureOnboardingCatalog(o *onboarding) {
	o.catalogHits.Set(a.kernel.SearchCatalogProviders(o.catalogQuery.Peek(), 8))
	if o.catalogStarted {
		return
	}
	o.catalogStarted = true
	o.catalogBusy.Set(true)
	post := o.post
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = a.kernel.RefreshCatalog(ctx)
		if post == nil {
			return
		}
		post(func() {
			o.catalogBusy.Set(false)
			o.catalogHits.Set(a.kernel.SearchCatalogProviders(o.catalogQuery.Peek(), 8))
		})
	}()
}

func (a *app) applyOnboardingCatalogProvider(o *onboarding, cp catalogProvider) {
	o.resetProviderWork()
	o.matchedID = ""
	a.selectOnboardingKind(o, kindCustom)
	o.customName.Set(cp.Name)
	o.catalogID.Set(cp.ID)
	o.base.Set(cp.API)
	o.key.Set("")
	o.hasSavedKey.Set(false)
	o.savedKeyMask.Set("")
	o.models.Set(nil)
	// Whoever picks a service of the catalog knows the model they want.
	o.model.Set("")
	o.status.Set("")
	o.statusErr.Set(false)
	o.testOK.Set(false)
	o.catalogOpen.Set(false)
	o.advancedOpen.Set(false)
}

// modelPicker is the model row of the advanced options: a manual input, a
// dropdown of the models fetched, and the fetch button.
func (a *app) modelPicker(o *onboarding) {
	ui.Row().Style(settingRow).Children(func() {
		ui.TextInput(o.model).Placeholder(locales.ProvidersModelPlaceholder).Label(locales.ProvidersModelLabel()).Style(s.Grow(1))
		ui.Button(locales.ProvidersFetchModelsBtn).Style(smallButton).Disabled(o.fetching.Get).OnClick(func() {
			a.fetchOnboardingModels(o, a.onboardingProvider(o), false, strings.TrimSpace(o.key.Peek()))
		})
	})
	ui.Show(func() bool { return len(o.models.Get()) > 0 }, func() {
		ui.Select(o.model, modelIDs(o.models)).Label(locales.ProvidersSelectModelLabel()).Style(s.Width(s.Fill))
	})
}

func modelIDs(models *ui.Signal[[]modelOption]) func() []string {
	return func() []string {
		out := make([]string, 0, len(models.Get()))
		for _, m := range models.Get() {
			out = append(out, m.ID)
		}
		return out
	}
}

// fetchOnboardingModels lists the models of the provider being set up. A newer
// fetch (or a provider switch, which resets the work) supersedes one in
// flight, and its late answer is dropped. A silent fetch, one the user did not
// ask for, never reports its failure.
func (a *app) fetchOnboardingModels(o *onboarding, p provider, silent bool, key string) {
	if o.fetchCancel != nil {
		o.fetchCancel()
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	o.fetchCancel = cancel
	o.fetchGen++
	gen := o.fetchGen
	o.fetching.Set(true)
	if !silent {
		o.statusErr.Set(false)
		o.status.Set(locales.ProvidersFetchingModels())
	}
	post := o.post
	go func() {
		defer cancel()
		list, err := a.kernel.ListDraftModels(ctx, p, key)
		post(func() {
			if gen != o.fetchGen {
				return
			}
			o.fetching.Set(false)
			if err != nil {
				if !silent {
					o.statusErr.Set(true)
					o.status.Set(locales.ProvidersFetchFailed(localizeCoreError(err)))
				}
				return
			}
			o.models.Set(list)
			if p.Kind != kindCustom && strings.TrimSpace(o.model.Peek()) == "" && len(list) > 0 {
				o.model.Set(core.PickDefaultChatModel(list))
			}
			if silent && core.IsLocalKind(p.Kind) {
				o.testOK.Set(true)
			}
			if !silent || !o.testOK.Peek() {
				o.statusErr.Set(false)
				o.status.Set(locales.ProvidersModelsFound(len(list)))
			}
		})
	}()
}

func (a *app) saveOnboardingProvider(o *onboarding) error {
	p := a.onboardingProvider(o)
	if err := validateBaseURL(p.BaseURL); err != nil {
		return err
	}
	saved, err := a.kernel.SaveOnboardingProvider(p, strings.TrimSpace(o.key.Peek()))
	if err != nil {
		return err
	}
	if core.IsOnDeviceLocalProvider(saved) && !core.IsDedicatedOCRModel(saved.Model) {
		if ocrMod := core.PickDefaultOCRModel(o.models.Peek()); ocrMod != "" {
			_ = a.kernel.SetSceneAssignments(
				core.SceneTarget{ProviderID: saved.ID},
				core.SceneTarget{ProviderID: saved.ID, Model: ocrMod},
				core.SceneTarget{ProviderID: saved.ID},
			)
		}
	}
	return nil
}

// Step 4: Editable Global Shortcuts + Everyday Preferences.
func (a *app) shortcutsStep(o *onboarding) {
	c := ui.Current()
	cfg := a.config()
	flows := localizeFlows(core.AllFlows(cfg.Flows, cfg.Templates))
	panelDesc := locales.OnboardKeySummon()
	if cfg.PanelShortcutFlowID != "" {
		if n := flowNameByID(flows, cfg.PanelShortcutFlowID); n != "" {
			panelDesc = n
		}
	}
	ocrDesc := locales.TrayScreenshotOCR()
	if cfg.OCRShortcutFlowID != "" {
		if n := flowNameByID(flows, cfg.OCRShortcutFlowID); n != "" {
			ocrDesc = n
		}
	}

	applyShortcuts := func() {
		pk, ok := o.panelKeys.Peek().Accelerator(), o.ocrKeys.Peek().Accelerator()
		cur := a.config()
		if sameKeys(pk, cur.PanelShortcut) && sameKeys(ok, cur.OCRShortcut) {
			return
		}
		if pk != "" && pk == ok {
			o.shortcutErr.Set(true)
			o.shortcutStatus.Set(locales.GeneralShortcutConflict())
			return
		}
		_ = a.kernel.SetShortcuts(pk, ok)
		if errs := a.registerKeys(); len(errs) > 0 {
			o.shortcutErr.Set(true)
			o.shortcutStatus.Set(locales.GeneralShortcutFailed(strings.Join(errs, "; ")))
			_ = a.kernel.SetShortcuts(a.panelKeys, a.ocrKeys)
			return
		}
		a.updateTray()
		o.shortcutErr.Set(false)
		o.shortcutStatus.Set(locales.GeneralShortcutUpdated())
	}

	ui.Watch(func() string { return o.panelKeys.Get().Accelerator() }, func(_, _ string) { applyShortcuts() })
	ui.Watch(func() string { return o.ocrKeys.Get().Accelerator() }, func(_, _ string) { applyShortcuts() })
	ui.Watch(o.targetLang.Get, func(v, prev string) {
		if v != "" && v != prev && v != a.config().TargetLang {
			_ = a.kernel.SetTargetLang(v)
		}
	})
	ui.Watch(o.trigger.Get, func(v, prev bool) {
		if v != prev && v != a.config().SelectionTrigger {
			_ = a.kernel.SetSelectionBehavior(v, a.config().ClipboardFallback)
		}
	})
	ui.Watch(o.openLogin.Get, func(v, prev bool) {
		if v == prev || v == a.openAtLogin() {
			return
		}
		o.loginErr.Set("")
		if err := a.setLogin(v); err != nil {
			o.loginErr.Set(locales.GeneralLoginFailed(err.Error()))
			o.openLogin.Set(!v)
		}
	})

	obScrollBody(func() {
		ui.Column().Style(obHero, s.Gap(8), s.Padding(0, 0, 2, 0)).Children(func() {
			onboardingHeroText(locales.OnboardShortcutsTitle, locales.OnboardShortcutsSubtitle)
		})

		// Global shortcuts card.
		ui.Column().Style(obCard).Children(func() {
			settingRowView(locales.ShortcutsSlot1Label, func() string { return panelDesc }, func() {
				ui.Row().Style(s.Direction(s.Horizontal), s.Gap(8), s.Align(s.Center)).Children(func() {
					ui.Show(func() bool { return !o.shortcutErr.Get() }, func() {
						ui.Text(func() string { return "✓ " + locales.OnboardShortcutAvailable() }).Style(s.FontSize(11), s.TextColor(s.Palette.Success), s.NoShrink(true))
					})
					ui.Dynamic(func() {
						_ = c.Locale()
						ui.ShortcutRecorder(o.panelKeys).Label(locales.ShortcutsSlot1Label())
					})
				})
			})
			ui.Divider()
			settingRowView(locales.ShortcutsSlot2Label, func() string { return ocrDesc }, func() {
				ui.Row().Style(s.Direction(s.Horizontal), s.Gap(8), s.Align(s.Center)).Children(func() {
					ui.Show(func() bool { return !o.shortcutErr.Get() }, func() {
						ui.Text(func() string { return "✓ " + locales.OnboardShortcutAvailable() }).Style(s.FontSize(11), s.TextColor(s.Palette.Success), s.NoShrink(true))
					})
					ui.Dynamic(func() {
						_ = c.Locale()
						ui.ShortcutRecorder(o.ocrKeys).Label(locales.ShortcutsSlot2Label())
					})
				})
			})
			ui.Show(func() bool { return o.shortcutStatus.Get() != "" }, func() {
				ui.Text(o.shortcutStatus).Style(s.Dynamic(func() s.Attr {
					if o.shortcutErr.Get() {
						return s.Of(caption, s.TextColor(s.Palette.Danger))
					}
					return caption
				}))
			})
		})

		// Everyday preferences card.
		ui.Column().Style(obCard).Children(func() {
			settingRowView(locales.PanelTargetLang, "", func() {
				ui.Select(o.targetLang, func() []string { return a.config().AllTargetLanguages() }).Label(locales.PanelTargetLang)
			})
			ui.Divider()
			if desktopSupportsMouseWatch(a.desk) {
				settingRowView(locales.GeneralSelectionTrigger, locales.GeneralSelectionTriggerNote, func() {
					ui.Switch(o.trigger, "").Label(locales.GeneralSelectionTrigger)
				})
			} else {
				settingRowView(locales.GeneralSelectionTrigger, locales.GeneralSelectionTriggerMacOnly, func() {
					ui.Switch(o.trigger, "").Label(locales.GeneralSelectionTrigger).Disabled(true)
				})
			}
			ui.Divider()
			settingRowView(locales.GeneralOpenAtLogin, "", func() {
				ui.Switch(o.openLogin, "").Label(locales.GeneralOpenAtLogin)
			})
			ui.Show(func() bool { return o.loginErr.Get() != "" }, func() {
				ui.Text(o.loginErr).Style(caption, s.TextColor(s.Palette.Danger))
			})
		})
	})

	ui.Row().Style(obButtons).Children(func() {
		ui.Button(locales.OnboardPrev).Style(obQuietButton).OnClick(func() { o.step.Set(prevOnboardStep(obStepShortcuts)) })
		ui.Spacer()
		ui.PrimaryButton(locales.OnboardGoSandbox).Style(obPrimaryButton).OnClick(func() {
			o.step.Set(nextOnboardStep(obStepShortcuts))
		})
	})
}

// preferredNonBuiltinLocale is the language of a system whose primary language
// is none of those built in (ja-JP is ja), with its own name.
func preferredNonBuiltinLocale(langs []string) (tag, name string, ok bool) {
	if isBuiltInUILocaleSystem(langs) {
		return "", "", false
	}
	for _, raw := range langs {
		raw = strings.TrimSpace(strings.ReplaceAll(raw, "_", "-"))
		if raw == "" {
			continue
		}
		norm := i18n.Normalize(raw)
		if norm == "" {
			return "", "", false
		}
		// A variant keeps its region only where a language is offered so (pt-BR);
		// otherwise its language is the one to translate into (ja-JP is ja).
		var cands []string
		if slices.ContainsFunc(localePresets, func(p localePreset) bool { return p.Tag == norm }) {
			cands = append(cands, norm)
		}
		if base := i18n.Base(norm); base != "" && base != norm {
			cands = append(cands, base)
		}
		cands = append(cands, norm)
		for _, cand := range cands {
			if t, n, err := resolveUserLocaleTag(cand); err == nil {
				return t, n, true
			}
		}
		return "", "", false
	}
	return "", "", false
}

// shouldOfferOnboardingLocalize says whether, with the AI just connected, the
// guide should ask to translate the interface into the system's language.
func (a *app) shouldOfferOnboardingLocalize(o *onboarding) (tag, name string, ok bool) {
	if o.aiLocDismissed || !a.hasUsableProvider() {
		return "", "", false
	}
	return a.missingSystemLocale()
}

// missingSystemLocale is the language of the system when it is none built in
// and no complete pack of it is installed: the one the guide offers to make.
func (a *app) missingSystemLocale() (tag, name string, ok bool) {
	tag, name, ok = preferredNonBuiltinLocale(onboardPreferredLanguages())
	if !ok || slices.Contains(locales.Catalog.Languages(), tag) {
		return "", "", false
	}
	for _, pk := range listUserLocalePacks(a.dataDir, nil) {
		if pk.Tag == tag && pk.Missing == 0 {
			return "", "", false
		}
	}
	return tag, name, true
}

// localizeStep offers to translate the whole interface into the language of
// the system now that an AI is connected.
func (a *app) localizeStep(o *onboarding) {
	name := o.aiLocName
	obScrollBody(func() {
		ui.Column().Style(obHero, s.Gap(8), s.Padding(0, 0, 2, 0)).Children(func() {
			onboardingHeroText(
				func() string { return locales.OnboardLocalizePromptTitle(name) },
				func() string { return locales.OnboardLocalizePromptDesc(name) },
			)
		})
		ui.Column().Style(obCard, s.Gap(10)).Children(func() {
			ui.Show(o.aiLocDone, func() {
				ui.Row().Style(s.Direction(s.Horizontal), s.Gap(8), s.Align(s.Center), s.Justify(s.Center), s.Width(s.Fill)).Children(func() {
					ui.Row().Style(obGrantedBadge).Children(func() {
						ui.Icon(iconCheck).Style(s.Width(12), s.Height(12))
						ui.Text(func() string { return locales.OnboardLocalizeDoneTitle(name) }).Style(s.FontSize(12), s.FontWeight(s.Semibold))
					})
				})
			}, func() {
				ui.Show(o.aiLocBusy, func() {
					ui.Text(o.aiLocStatus).Style(caption, s.TextAlign(s.Center), s.Width(s.Fill))
					ui.Box().Style(s.Width(s.Fill), s.Height(6), s.Radius(999), s.Background(s.Palette.Border.Alpha(0.6)), s.Overflow(s.Clip)).Children(func() {
						ui.Box().Style(s.Dynamic(func() s.Attr {
							return s.Of(s.Width(s.Percent(max(o.aiLocProgress.Get(), 0.03)*100)), s.Height(6), s.Radius(999), s.Background(s.Palette.Accent))
						}))
					})
					ui.Text(locales.OnboardLocalizeBgHint).Style(caption, s.TextAlign(s.Center), s.Width(s.Fill))
				}, func() {
					ui.Row().Style(s.Direction(s.Horizontal), s.Gap(8), s.Align(s.Center), s.Justify(s.Center), s.Width(s.Fill)).Children(func() {
						ui.Icon(iconSparkles).Style(s.Width(14), s.Height(14), s.TextColor(s.Palette.Accent), s.NoShrink(true))
						ui.Text(locales.OnboardLocalizePromptHighlights).Style(caption, s.TextAlign(s.Center))
					})
					ui.Show(func() bool { return o.aiLocStatusErr.Get() && o.aiLocStatus.Get() != "" }, func() {
						ui.Text(o.aiLocStatus).Style(caption, s.TextColor(s.Palette.Danger), s.TextAlign(s.Center), s.Width(s.Fill))
					})
				})
			})
		})
	})

	ui.Row().Style(obButtons).Children(func() {
		ui.Show(func() bool { return o.aiLocDone.Get() }, func() {
			ui.Spacer()
			ui.PrimaryButton(locales.OnboardContinue).Style(obPrimaryButton).OnClick(func() { o.step.Set(nextOnboardStep(obStepProvider)) })
		}, func() {
			ui.Show(o.aiLocBusy, func() {
				ui.Button(locales.ProvidersCancel).Style(obQuietButton).OnClick(func() { a.cancelLocaleJob() })
				ui.Spacer()
				ui.PrimaryButton(locales.OnboardLocalizeBgBtn).Style(obPrimaryButton).OnClick(func() { o.step.Set(nextOnboardStep(obStepProvider)) })
			}, func() {
				ui.Button(locales.OnboardPrev).Style(obQuietButton).OnClick(func() { o.step.Set(obStepProvider) })
				ui.Button(locales.OnboardLocalizeSkipBtn).Style(obQuietButton).OnClick(func() {
					o.aiLocDismissed = true
					o.step.Set(nextOnboardStep(obStepProvider))
				})
				ui.Spacer()
				ui.PrimaryButton(func() string { return "✦ " + locales.OnboardLocalizeNowBtn(name) }).Style(obPrimaryButton).OnClick(func() {
					a.startGenerateLocalePackAutoApply(o.aiLocTag)
				})
			})
		})
	})
}

// Step 5: Interactive Live Translation Sandbox & Ready.
func (a *app) readyStep(o *onboarding) {
	c := ui.Current()
	obScrollBody(func() {
		ui.Column().Style(obHero, s.Gap(9), s.Padding(0, 0, 2, 0)).Children(func() {
			onboardingHeroText(locales.OnboardReadyTitle, func() string { return locales.OnboardReadySubtitle(appName()) })
			ui.Row().Style(s.Direction(s.Horizontal), s.Gap(6), s.Align(s.Center), s.Justify(s.Center), s.Wrap(true), s.Width(s.Fill)).Children(func() {
				ui.Show(o.axGranted, func() {
					ui.Text(func() string { return "✓ " + locales.GeneralPermAxTitle() }).Style(obGrantedBadge)
				})
				ui.Text(func() string {
					if p, ok := a.config().SceneProvider("text"); ok && p.Model != "" {
						return p.Label()
					}
					return locales.OnboardNoModelBadge()
				}).Style(badge)
				ui.Text(func() string { return keysText(a.config().PanelShortcut) }).Style(badge)
			})
		})

		// Interactive Live Translation Sandbox Card.
		ui.Column().Style(obCard).Children(func() {
			ui.Row().Style(s.Direction(s.Horizontal), s.Gap(8), s.Align(s.Center), s.Width(s.Fill)).Children(func() {
				ui.Text(locales.OnboardSandboxHeader).Style(s.FontSize(13), s.FontWeight(s.Bold), s.Grow(1))
				for idx, sample := range onboardSamples {
					idx := idx
					sample := sample
					ui.Button(sample.label).Style(s.Dynamic(func() s.Attr {
						if o.samplePreset.Get() == idx {
							return obModelChipOn
						}
						return obModelChip
					})).OnClick(func() {
						o.samplePreset.Set(idx)
						o.sampleInput.Set(sample.text)
						o.sampleOutput.Set("")
						o.sampleErr.Set("")
						o.sampleElapsed.Set("")
						o.sampleCopied.Set(false)
					})
				}
			})

			ui.Row().Style(s.Direction(s.Horizontal), s.Gap(10), s.Align(s.Center), s.Width(s.Fill)).Children(func() {
				ui.TextArea(o.sampleInput).Label(locales.PanelSourceLabel).Style(obSandboxInput)
				ui.PrimaryButton(func() string {
					if o.sampleBusy.Get() {
						return locales.PanelStop()
					}
					return "✦ " + locales.OnboardSandboxRun()
				}).Style(smallButton, s.NoShrink(true)).OnClick(func() {
					if o.sampleBusy.Peek() {
						if o.sampleCancel != nil {
							o.sampleCancel()
						}
						o.sampleBusy.Set(false)
						return
					}
					a.runOnboardingSandbox(o)
				})
			})

			ui.Column().Style(obSandboxResult).Children(func() {
				ui.Show(func() bool { return !a.hasUsableProvider() && o.sampleOutput.Get() == "" && o.sampleErr.Get() == "" }, func() {
					ui.Row().Style(s.Direction(s.Horizontal), s.Gap(10), s.Align(s.Center), s.Width(s.Fill)).Children(func() {
						ui.Text(locales.OnboardSandboxNeedProvider).Style(caption, s.Grow(1))
						ui.Button(locales.OnboardSandboxGoProvider).Style(smallButton).OnClick(func() {
							o.step.Set(obStepProvider)
						})
					})
				}, func() {
					ui.Show(func() bool { return o.sampleErr.Get() != "" }, func() {
						ui.Text(o.sampleErr).Style(caption, s.TextColor(s.Palette.Danger))
					}, func() {
						ui.Show(func() bool { return o.sampleOutput.Get() != "" || o.sampleBusy.Get() }, func() {
							ui.Row().Style(s.Direction(s.Horizontal), s.Align(s.Center), s.Width(s.Fill)).Children(func() {
								ui.Text(func() string { return locales.PanelResultTranslate(o.targetLang.Get()) }).Style(caption, s.FontWeight(s.Semibold), s.Grow(1))
								ui.Show(func() bool { return o.sampleElapsed.Get() != "" }, func() {
									ui.Text(o.sampleElapsed).Style(obGrantedBadge)
								})
							})
							ui.Text(func() string {
								if out := o.sampleOutput.Get(); out != "" {
									return out
								}
								return locales.PanelStatusGenerating()
							}).Style(s.FontSize(13), s.TextColor(s.Palette.Text))
							ui.Show(func() bool { return o.sampleOutput.Get() != "" && !o.sampleBusy.Get() }, func() {
								ui.Row().Style(s.Direction(s.Horizontal), s.Gap(10), s.Justify(s.End), s.Width(s.Fill)).Children(func() {
									ui.Button(func() string {
										if o.sampleCopied.Get() {
											return locales.PanelCopied()
										}
										return locales.PanelCopyBranch()
									}).Style(linkButton).OnClick(func() {
										if out := o.sampleOutput.Peek(); out != "" && a.clip != nil {
											_ = a.clip.Write(transfer.TextData(out))
											o.sampleCopied.Set(true)
										}
									})
									ui.Button(locales.OnboardSandboxNextSample).Style(linkButton).OnClick(func() {
										next := (o.samplePreset.Peek() + 1) % len(onboardSamples)
										o.samplePreset.Set(next)
										o.sampleInput.Set(onboardSamples[next].text)
										o.sampleOutput.Set("")
										o.sampleErr.Set("")
										o.sampleElapsed.Set("")
										o.sampleCopied.Set(false)
									})
								})
							})
						}, func() {
							ui.Text(locales.OnboardSandboxPlaceholder).Style(caption)
						})
					})
				})
			})
		})
	})

	ui.Row().Style(obButtons).Children(func() {
		ui.Button(locales.OnboardPrev).Style(obQuietButton).OnClick(func() { o.step.Set(prevOnboardStep(obStepReady)) })
		ui.Button(locales.OnboardOpenSettings).Style(obQuietButton).OnClick(func() {
			a.finishOnboarding()
			a.showSettings(tabGeneral)
		})
		if tag, _, ok := preferredNonBuiltinLocale(onboardPreferredLanguages()); ok {
			ui.Show(func() bool {
				_ = c.Locale()
				return a.hasUsableProvider() && !o.aiLocBusy.Get() && !o.aiLocDone.Get() && !slices.Contains(locales.Catalog.Languages(), tag)
			}, func() {
				ui.Button(func() string { return "✦ " + locales.OnboardLocalizeWithAIBtn() }).Style(linkButton, s.TextColor(s.Palette.Accent)).OnClick(func() {
					a.finishOnboarding()
					a.showSettings(tabAppearance)
				})
			})
		}
		ui.Spacer()
		ui.PrimaryButton(func() string { return locales.OnboardFinishStart(appName()) }).Style(obPrimaryButton).OnClick(func() {
			a.finishOnboarding()
			a.show()
		})
	})
}

func (a *app) runOnboardingSandbox(o *onboarding) {
	text := strings.TrimSpace(o.sampleInput.Peek())
	if text == "" {
		return
	}
	if o.sampleCancel != nil {
		o.sampleCancel()
	}
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	o.sampleCancel = cancel
	o.sampleGen++
	gen := o.sampleGen
	o.sampleBusy.Set(true)
	o.sampleOutput.Set("")
	o.sampleErr.Set("")
	o.sampleElapsed.Set("")
	o.sampleCopied.Set(false)

	target := o.targetLang.Peek()
	if target == "" {
		target = a.config().TargetLang
	}
	post := o.post
	start := time.Now()
	go func() {
		defer cancel()
		var buf strings.Builder
		res, err := a.workspace().Translate(ctx, core.TranslateRequest{
			Text:       text,
			TargetLang: target,
		}, func(delta string) {
			buf.WriteString(delta)
			cur := buf.String()
			post(func() {
				if o.sampleGen != gen {
					return
				}
				o.sampleOutput.Set(cur)
			})
		})
		elapsed := fmt.Sprintf("%.1fs", time.Since(start).Seconds())
		post(func() {
			if o.sampleGen != gen {
				return
			}
			o.sampleBusy.Set(false)
			if err != nil {
				if ctx.Err() == context.Canceled {
					return
				}
				o.sampleErr.Set(localizeCoreError(err))
				return
			}
			if res.Text != "" {
				o.sampleOutput.Set(res.Text)
			}
			o.sampleElapsed.Set(elapsed)
		})
	}()
}
