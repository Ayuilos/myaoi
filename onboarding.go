package main

import (
	"context"
	"fmt"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"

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
	onboardWidth  = 680
	onboardHeight = 580

	obStepWelcome     = 0
	obStepPermissions = 1
	obStepProvider    = 2
	obStepShortcuts   = 3
	obStepReady       = 4
)

func visibleOnboardSteps() []int {
	if runtime.GOOS == "darwin" {
		return []int{obStepWelcome, obStepPermissions, obStepProvider, obStepShortcuts, obStepReady}
	}
	return []int{obStepWelcome, obStepProvider, obStepShortcuts, obStepReady}
}

func onboardStepTitle(step int) string {
	switch step {
	case obStepWelcome:
		return locales.OnboardStepWelcome()
	case obStepPermissions:
		return locales.OnboardStepPermissions()
	case obStepProvider:
		return locales.OnboardStepModel()
	case obStepShortcuts:
		return locales.OnboardStepShortcuts()
	default:
		return locales.OnboardStepDone()
	}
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
	uiLocaleTag   *ui.Signal[string]
	uiLocaleLabel *ui.Signal[string]
	theme         *ui.Signal[int]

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
	account       *ui.Signal[string]
	hasSavedKey   *ui.Signal[bool]
	savedKeyMask  *ui.Signal[string]
	loggingIn     *ui.Signal[bool]
	fetching      *ui.Signal[bool]
	testing       *ui.Signal[bool]
	testOK        *ui.Signal[bool]
	localGateways *ui.Signal[[]localGateway]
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

	syncingLocale    bool
	suppressKindLoad bool
	discoveryStarted bool
	catalogStarted   bool
	post             func(func())
	openURL          func(string)
	cancel           context.CancelFunc
	testCancel       context.CancelFunc
	sampleCancel     context.CancelFunc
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

func onboardLocaleOptions() ([]string, map[string]string, map[string]string) {
	tags := []string{"", "zh-Hans", "zh-Hant", "en"}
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

func newOnboarding(a *app) *onboarding {
	snap := a.kernel.Snapshot()
	cfg := snap.Config
	ks := func(accel string) ui.KeyShortcut { k, _ := ui.ParseKeyShortcut(accel); return k }

	chosenTag := ""
	if a.chosenLocale != nil {
		chosenTag = a.chosenLocale()
	}
	_, _, tagToLabel := onboardLocaleOptions()
	chosenLabel := tagToLabel[chosenTag]
	if chosenLabel == "" {
		chosenLabel = tagToLabel[""]
	}

	openLogin := a.openAtLogin()

	existingIsCN := false
	if p, ok := cfg.Provider(cfg.TextProvider); ok {
		if i := slices.IndexFunc(providerKinds, func(k core.ProviderKind) bool { return k.Kind == p.Kind }); i >= 0 {
			existingIsCN = providerKinds[i].Group == groupCN
		}
	}
	groups := []string{groupGlobal, groupCustom}
	if isSimplifiedChineseSystem(onboardPreferredLanguages()) || existingIsCN {
		groups = []string{groupCN, groupGlobal, groupCustom}
	}

	o := &onboarding{
		step:       ui.NewSignal(obStepWelcome),
		axGranted:  ui.NewSignal(false),
		scrGranted: ui.NewSignal(false),

		uiLocaleTag:   ui.NewSignal(chosenTag),
		uiLocaleLabel: ui.NewSignal(chosenLabel),
		theme:         ui.NewSignal(cfg.Theme),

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
		account:      ui.NewSignal(""),
		hasSavedKey:  ui.NewSignal(false),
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
	}

	// Pre-select the existing text provider when reopening onboarding.
	if p, ok := cfg.Provider(cfg.TextProvider); ok {
		if i := slices.IndexFunc(providerKinds, func(k core.ProviderKind) bool { return k.Kind == p.Kind }); i >= 0 {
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
	if o.testCancel != nil {
		o.testCancel()
		o.testCancel = nil
	}
	o.testing.Set(false)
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

	snap := a.kernel.Snapshot()
	// Prefer exact ID match (onboarding saves with ID == kind), then any provider of the same kind.
	var matched *core.ProviderStatus
	for i := range snap.Providers {
		ps := &snap.Providers[i]
		if ps.Provider.ID == kind {
			matched = ps
			break
		}
		if matched == nil && ps.Provider.Kind == kind {
			matched = ps
		}
	}
	if matched != nil {
		o.model.Set(matched.Provider.Model)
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
	o.base.Set(kindBaseURL(kind))
	if recs := a.kernel.RecommendedFastModels(kind, ""); len(recs) > 0 {
		o.model.Set(recs[0])
	} else {
		o.model.Set("")
	}
}

func providerTagline(kind string) string {
	switch kind {
	case kindMagpie:
		return locales.OnboardTagMagpie()
	case kindWorkbuddy:
		return locales.OnboardTagWorkbuddy()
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
		Content:         ui.View(func() { a.onboardingView(o) }),
	})
	a.onboardWin.OnClosed(func() {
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

var (
	obPage = s.Of(
		s.Width(s.Fill),
		s.Height(s.Fill),
		s.Padding(20, 32, 18, 32),
		s.Gap(14),
		s.Background(s.Palette.Background),
	)
	obBodyScroll = s.Of(
		s.Width(s.Fill),
		s.Gap(12),
		s.Padding(2, 2, 4, 2),
	)
	obTitle   = s.Of(s.FontSize(20), s.FontWeight(s.Bold), s.TextColor(s.Palette.Text))
	obButtons = s.Of(
		s.Direction(s.Horizontal),
		s.Gap(10),
		s.Align(s.Center),
		s.Width(s.Fill),
		s.Padding(12, 0, 0, 0),
		s.BorderWidth(1, 0, 0, 0),
		s.BorderColor(s.Palette.Border),
		s.NoShrink(true),
	)
	obStepLine = s.Of(
		s.Width(18),
		s.Height(1),
		s.Background(s.Palette.Border),
		s.NoShrink(true),
	)
	obStepLineDone = s.Of(
		obStepLine,
		s.Background(s.Palette.Accent.Alpha(0.45)),
	)
	obStepPill = s.Of(
		s.Direction(s.Horizontal),
		s.Align(s.Center),
		s.Gap(5),
		s.Padding(4, 10),
		s.Radius(999),
		s.FontSize(12),
		s.Background(s.Transparent),
		s.BorderWidth(0),
		s.TextColor(s.Palette.TextMuted),
		s.NoShrink(true),
	)
	obStepPillDone = s.Of(
		obStepPill,
		s.TextColor(s.Palette.Text),
		s.Hover(s.Background(s.Palette.SurfaceHover)),
	)
	obStepPillOn = s.Of(
		obStepPill,
		s.Background(s.Palette.Accent),
		s.TextColor(s.Palette.AccentText),
		s.FontWeight(s.Semibold),
		s.Hover(s.Background(s.Palette.AccentHover)),
	)
	obStepCircle = s.Of(
		s.Width(16),
		s.Height(16),
		s.Radius(999),
		s.FontSize(10),
		s.FontWeight(s.Bold),
		s.Align(s.Center),
		s.Justify(s.Center),
		s.Background(s.Palette.Border),
		s.TextColor(s.Palette.TextMuted),
		s.NoShrink(true),
	)
	obStepCircleDone = s.Of(
		obStepCircle,
		s.Background(s.Palette.Accent.Alpha(0.16)),
		s.TextColor(s.Palette.Accent),
	)
	obStepCircleOn = s.Of(
		obStepCircle,
		s.Background(s.RGB(255, 255, 255).Alpha(0.24)),
		s.TextColor(s.Palette.AccentText),
	)
	obFeatureCard = s.Of(
		s.Grow(1),
		s.Align(s.Center),
		s.Justify(s.Center),
		s.Padding(14, 10),
		s.Gap(8),
		s.Radius(12),
		s.Background(s.Palette.Surface),
		s.BorderColor(s.Palette.Border),
		s.BorderWidth(1),
		cardShadow,
	)
	obPermCard = s.Of(
		s.Direction(s.Horizontal),
		s.Gap(12),
		s.Align(s.Center),
		s.Width(s.Fill),
		s.Padding(14, 16),
		s.Radius(12),
		s.Background(s.Palette.Surface),
		s.BorderColor(s.Palette.Border),
		s.BorderWidth(1),
		cardShadow,
	)
	obPermIconBox = s.Of(
		s.Width(36),
		s.Height(36),
		s.Radius(10),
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
	obStatusBanner = s.Of(
		s.Direction(s.Horizontal),
		s.Align(s.Center),
		s.Gap(8),
		s.Width(s.Fill),
		s.Padding(10, 14),
		s.Radius(10),
		s.Background(s.Palette.Surface),
		s.BorderColor(s.Palette.Border),
		s.BorderWidth(1),
	)
	obGatewayBanner = s.Of(
		s.Direction(s.Horizontal),
		s.Align(s.Center),
		s.Gap(10),
		s.Width(s.Fill),
		s.Padding(10, 14),
		s.Radius(10),
		s.Background(s.Palette.Accent.Alpha(0.08)),
		s.BorderColor(s.Palette.Accent.Alpha(0.35)),
		s.BorderWidth(1),
	)
	obCatalogRow = s.Of(
		s.Direction(s.Horizontal),
		s.Align(s.Center),
		s.Gap(8),
		s.Width(s.Fill),
		s.Padding(7, 10),
		s.Radius(8),
		s.Background(s.Palette.Background),
		s.BorderColor(s.Palette.Border),
		s.BorderWidth(1),
		s.Hover(s.Background(s.Palette.SurfaceHover)),
	)
	provCard = s.Of(
		s.Grow(1),
		s.Padding(10, 12),
		s.Radius(10),
		s.Gap(2),
		s.Align(s.Start),
		s.Background(s.Palette.Surface),
		s.BorderColor(s.Palette.Border),
		s.BorderWidth(1),
		s.Hover(s.Background(s.Palette.SurfaceHover)),
	)
	provCardOn = s.Of(
		provCard,
		s.BorderColor(s.Palette.Accent),
		s.BorderWidth(2),
		s.Background(s.Palette.Accent.Alpha(0.08)),
		s.Hover(s.Background(s.Palette.Accent.Alpha(0.11))),
	)
	obModelChip = s.Of(
		s.Padding(4, 10),
		s.Radius(999),
		s.FontSize(11),
		s.Background(s.Palette.Background),
		s.BorderColor(s.Palette.Border),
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
		s.Height(58),
		s.FontSize(13),
	)
	obSandboxResult = s.Of(
		s.Width(s.Fill),
		s.Padding(12, 14),
		s.Radius(10),
		s.Background(s.Palette.Background),
		s.BorderColor(s.Palette.Border),
		s.BorderWidth(1),
		s.Gap(8),
	)
)

func (a *app) onboardingView(o *onboarding) {
	c := ui.Current()
	o.post, o.openURL = c.Post, c.OpenURL
	applyTheme(o.theme.Peek())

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

	// Keep theme reactive across all steps when changed on Step 1.
	ui.Watch(o.theme.Get, func(v, prev int) {
		if v == prev {
			return
		}
		applyTheme(v)
		_ = a.kernel.SetAppearance(v, a.config().FontSize)
	})

	ui.Column().Style(obPage).Children(func() {
		a.onboardingStepper(o)
		ui.Show(func() bool { return o.step.Get() == obStepWelcome }, func() { a.welcomeStep(o) })
		ui.Show(func() bool { return o.step.Get() == obStepPermissions }, func() { a.permissionsStep(o) })
		ui.Show(func() bool { return o.step.Get() == obStepProvider }, func() { a.modelStep(o) })
		ui.Show(func() bool { return o.step.Get() == obStepShortcuts }, func() { a.shortcutsStep(o) })
		ui.Show(func() bool { return o.step.Get() == obStepReady }, func() { a.readyStep(o) })
	})
}

func (a *app) onboardingStepper(o *onboarding) {
	steps := visibleOnboardSteps()
	ui.Row().Style(s.Direction(s.Horizontal), s.Gap(4), s.Align(s.Center), s.Justify(s.Center), s.Width(s.Fill), s.NoShrink(true)).Children(func() {
		for idx, stepID := range steps {
			idx := idx
			stepID := stepID
			if idx > 0 {
				ui.Box().Style(s.Dynamic(func() s.Attr {
					curIdx := slices.Index(steps, o.step.Get())
					if curIdx >= idx {
						return obStepLineDone
					}
					return obStepLine
				}))
			}
			ui.Button("").Label(func() string { return onboardStepTitle(stepID) }).Style(s.Dynamic(func() s.Attr {
				cur := o.step.Get()
				if cur == stepID {
					return obStepPillOn
				}
				if slices.Index(steps, cur) > idx {
					return obStepPillDone
				}
				return obStepPill
			})).OnClick(func() {
				curIdx := slices.Index(steps, o.step.Peek())
				if idx < curIdx {
					o.step.Set(stepID)
				}
			}).Children(func() {
				ui.Box().Style(s.Dynamic(func() s.Attr {
					cur := o.step.Get()
					if cur == stepID {
						return obStepCircleOn
					}
					if slices.Index(steps, cur) > idx {
						return obStepCircleDone
					}
					return obStepCircle
				})).Children(func() {
					ui.Text(func() string {
						curIdx := slices.Index(steps, o.step.Get())
						if curIdx > idx {
							return "✓"
						}
						return strconv.Itoa(idx + 1)
					}).Style(s.FontSize(10), s.FontWeight(s.Bold))
				})
				ui.Text(func() string { return onboardStepTitle(stepID) }).Style(s.FontSize(12), s.NoWrap(true))
			})
		}
	})
}

// Step 1: Ultra-minimal Welcome with 4 handcrafted multi-color SVG feature cards
// and live Language + Theme preview (zero extra marketing copy).
func (a *app) welcomeStep(o *onboarding) {
	c := ui.Current()
	ui.Column().Style(s.Grow(1), s.Width(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.Gap(20)).Children(func() {
		// Centered Hero: Mascot + Title only.
		ui.Column().Style(s.Align(s.Center), s.Gap(10)).Children(func() {
			ui.Box().Style(s.Width(64), s.Height(64), s.Radius(18), s.Background(paleSky), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
				ui.Image(mascot()).Style(s.Width(46), s.Height(46))
			})
			ui.Text(func() string { return locales.OnboardWelcomeTitle(appName()) }).Style(s.FontSize(22), s.FontWeight(s.Bold))
		})

		// 4 clean capability tiles: vector SVG art + plain label only.
		caps := []struct {
			art   *ui.SVG
			label func() string
		}{
			{artFeatureTranslate, locales.OnboardCapTranslate},
			{artFeatureOCR, locales.OnboardCapOCR},
			{artFeatureRewrite, locales.OnboardCapRewrite},
			{artFeaturePipeline, locales.OnboardCapPipeline},
		}
		ui.Row().Style(s.Direction(s.Horizontal), s.Gap(10), s.Width(s.Fill)).Children(func() {
			for _, item := range caps {
				item := item
				ui.Column().Style(obFeatureCard).Children(func() {
					ui.Image(item.art).Style(s.Width(64), s.Height(64))
					ui.Text(item.label).Style(s.FontSize(12), s.FontWeight(s.Semibold), s.NoWrap(true))
				})
			}
		})

		// Live Preferences Card: Language + Theme + AI localization hint.
		ui.Column().Style(group, s.Gap(10)).Children(func() {
			ui.Row().Style(s.Direction(s.Horizontal), s.Gap(16), s.Align(s.Start), s.Width(s.Fill)).Children(func() {
				ui.Column().Style(s.Width(0), s.Grow(1), s.Gap(6)).Children(func() {
					ui.Text(locales.AppearanceLangSection).Style(s.FontSize(12), s.FontWeight(s.Semibold))
					ui.Dynamic(func() {
						_ = c.Locale()
						opts, _, _ := onboardLocaleOptions()
						ui.Select(o.uiLocaleLabel, opts).Label(locales.AppearanceLangSection).Style(s.Width(s.Fill))
					})
				})
				ui.Column().Style(s.Width(0), s.Grow(1), s.Gap(6)).Children(func() {
					ui.Text(locales.AppearanceTheme).Style(s.FontSize(12), s.FontWeight(s.Semibold))
					ui.Dynamic(func() {
						_ = c.Locale()
						ui.Segmented(o.theme, localizedThemeLabels()...).FillEqually().Label(locales.AppearanceTheme())
					})
				})
			})
			ui.Row().Style(s.Direction(s.Horizontal), s.Gap(6), s.Align(s.Center), s.Width(s.Fill)).Children(func() {
				ui.Icon(iconSparkles).Style(s.Width(12), s.Height(12), s.TextColor(s.Palette.Accent), s.NoShrink(true))
				ui.Text(locales.OnboardAILocaleHint).Style(caption, s.Grow(1))
			})
		})
	})

	ui.Watch(c.Locale, func(_, _ string) {
		_, _, tagToLabel := onboardLocaleOptions()
		if lbl, ok := tagToLabel[o.uiLocaleTag.Peek()]; ok && lbl != o.uiLocaleLabel.Peek() {
			o.syncingLocale = true
			o.uiLocaleLabel.Set(lbl)
			o.syncingLocale = false
		}
	})

	ui.Watch(o.uiLocaleLabel.Get, func(lbl, prev string) {
		if o.syncingLocale || lbl == "" || lbl == prev {
			return
		}
		_, labelToTag, _ := onboardLocaleOptions()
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
		ui.Button(locales.OnboardSkipGuide).Style(linkButton).OnClick(a.finishOnboarding)
		ui.Spacer()
		ui.PrimaryButton(func() string { return locales.OnboardStartSetup() + " →" }).OnClick(func() {
			o.step.Set(nextOnboardStep(obStepWelcome))
		})
	})
}

// Step 2: System Permissions (macOS only).
func obScrollBody(fn func()) {
	ui.ScrollView().Style(s.Grow(1), s.Width(s.Fill), s.Height(0)).Children(func() {
		ui.Column().Style(obBodyScroll).Children(fn)
	})
}

func (a *app) permissionsStep(o *onboarding) {
	obScrollBody(func() {
		ui.Row().Style(s.Direction(s.Horizontal), s.Gap(12), s.Align(s.Center)).Children(func() {
			ui.Box().Style(s.Width(44), s.Height(44), s.Radius(12), s.Background(paleSky), s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true)).Children(func() {
				ui.Image(mascot()).Style(s.Width(32), s.Height(32))
			})
			ui.Column().Style(s.Gap(4), s.Grow(1)).Children(func() {
				ui.Row().Style(s.Direction(s.Horizontal), s.Gap(8), s.Align(s.Center)).Children(func() {
					ui.Text(locales.OnboardPermTitle).Style(obTitle)
					ui.Row().Style(badge, s.Direction(s.Horizontal), s.Gap(4), s.Align(s.Center)).Children(func() {
						ui.Icon(iconShield).Style(s.Width(11), s.Height(11))
						ui.Text(locales.OnboardPermPrivacyBadge).Style(s.FontSize(11))
					})
				})
				ui.Text(func() string { return locales.OnboardPermDesc(appName()) }).Style(caption)
			})
		})

		permCard := func(ic *ui.SVG, title, tag, note, extra func() string, required bool, granted *ui.Signal[bool], p permissionflow.Permission) {
			ui.Row().Style(obPermCard).Children(func() {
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
					ui.Button(func() string { return locales.OnboardPermBtn() + " →" }).Style(smallButton).OnClick(func() {
						a.guidePermission(p)
					})
				})
			})
		}

		permCard(iconSliders, locales.GeneralPermAxTitle, locales.OnboardPermRequired, locales.GeneralPermAxNote, nil, true, o.axGranted, permissionflow.Accessibility)
		permCard(iconCrop, locales.GeneralPermScrTitle, locales.OnboardPermOptional, locales.GeneralPermScrNote, func() string { return locales.OnboardPermScrRestart(appName()) }, false, o.scrGranted, permissionflow.ScreenRecording)

		ui.Row().Style(obStatusBanner).Children(func() {
			ui.Box().Style(s.Dynamic(func() s.Attr {
				col := s.Palette.Accent
				if o.axGranted.Get() {
					col = s.Palette.Success
				}
				return s.Of(s.Width(8), s.Height(8), s.Radius(999), s.Background(col), s.NoShrink(true))
			}))
			ui.Text(func() string {
				if o.axGranted.Get() && o.scrGranted.Get() {
					return locales.OnboardPermStatusAllReady()
				}
				if o.axGranted.Get() {
					return locales.OnboardPermStatusAxReady()
				}
				return locales.OnboardPermStatusPending()
			}).Style(caption, s.TextColor(s.Palette.Text))
		})
	})

	ui.Row().Style(obButtons).Children(func() {
		ui.Button(locales.OnboardPrev).OnClick(func() { o.step.Set(prevOnboardStep(obStepPermissions)) })
		ui.Spacer()
		ui.Show(func() bool { return !(o.axGranted.Get() && o.scrGranted.Get()) }, func() {
			ui.Button(locales.OnboardLater).Style(linkButton).OnClick(func() { o.step.Set(nextOnboardStep(obStepPermissions)) })
		})
		ui.PrimaryButton(func() string {
			if o.axGranted.Get() && o.scrGranted.Get() {
				return locales.OnboardPermContinueReady() + " →"
			}
			return locales.OnboardContinue() + " →"
		}).OnClick(func() { o.step.Set(nextOnboardStep(obStepPermissions)) })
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

// providerBlurb is a line on what signing in to a kind means.
func providerBlurb(kind string) string {
	switch kind {
	case kindMagpie:
		return locales.OnboardBlurbMagpie()
	case kindWorkbuddy:
		return locales.OnboardBlurbWorkbuddy()
	case kindDeepseek:
		return locales.OnboardBlurbDeepseek()
	case kindQwen:
		return locales.OnboardBlurbQwen()
	case kindOpenRouter:
		return locales.OnboardBlurbOpenRouter()
	case kindOpenAI:
		return locales.OnboardBlurbOpenAI()
	case kindAnthropic:
		return locales.OnboardBlurbAnthropic()
	case kindGemini:
		return locales.OnboardBlurbGemini()
	}
	return locales.OnboardBlurbCustom()
}

// Step 3: Connect AI Provider + Local Gateway Auto-Discovery + models.dev Catalog + Connection Test.
func (a *app) modelStep(o *onboarding) {
	c := ui.Current()
	kind := func() string { return providerKinds[o.kind.Get()].Kind }

	// Kick off non-blocking localhost gateway discovery once when Step 3 mounts.
	if !o.discoveryStarted {
		o.discoveryStarted = true
		dCtx, dCancel := context.WithTimeout(context.Background(), 2*time.Second)
		ui.OnCleanup(dCancel)
		post := c.Post
		go func() {
			defer dCancel()
			gws := a.kernel.DiscoverLocalGateways(dCtx)
			if dCtx.Err() != nil || len(gws) == 0 {
				return
			}
			post(func() {
				o.localGateways.Set(gws)
			})
		}()
	}

	ui.Watch(o.region.Get, func(r, prev int) {
		if o.suppressKindLoad {
			return
		}
		if r != prev && r >= 0 && r < len(o.regionGroups) {
			o.kind.Set(kindsOfGroup(o.regionGroups[r])[0])
		}
	})
	ui.Watch(o.kind.Get, func(kIdx, prev int) {
		if o.suppressKindLoad {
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

	obScrollBody(func() {
		ui.Column().Style(s.Gap(3)).Children(func() {
			ui.Text(locales.OnboardModelTitle).Style(obTitle)
			ui.Text(locales.OnboardModelVaultDesc).Style(caption)
		})

		// Local gateway auto-discovery banner (Magpie, Ollama, LM Studio).
		ui.Dynamic(func() {
			_ = c.Locale()
			gws := o.localGateways.Get()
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
							meta := locales.OnboardLocalDetectedMetaNoCount()
							if len(gw.Models) > 0 {
								meta = locales.OnboardLocalDetectedMeta(len(gw.Models))
							}
							ui.Text(meta).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
						})
						ui.PrimaryButton(locales.OnboardLocalOneClick).Style(smallButton).OnClick(func() {
							a.applyOnboardingGateway(o, gw)
						})
					})
				}
			})
		})

		ui.Row().Style(s.Direction(s.Horizontal), s.Gap(10), s.Align(s.Center), s.Width(s.Fill)).Children(func() {
			ui.Text(locales.OnboardRegion).Style(caption)
			ui.Spacer()
			ui.Dynamic(func() {
				_ = c.Locale()
				labels := make([]string, len(o.regionGroups))
				for i, g := range o.regionGroups {
					labels[i] = groupLabelFor(g)
				}
				ui.Segmented(o.region, labels...).Label(locales.OnboardRegion())
			})
		})

		// Selectable provider cards with brand SVG icons and concise taglines.
		ui.Dynamic(func() {
			_ = c.Locale()
			r := o.region.Get()
			if r < 0 || r >= len(o.regionGroups) {
				r = 0
			}
			idxs := kindsOfGroup(o.regionGroups[r])
			ui.Row().Style(s.Direction(s.Horizontal), s.Gap(8), s.Wrap(true), s.Width(s.Fill)).Children(func() {
				for _, i := range idxs {
					i := i
					k := providerKinds[i].Kind
					ui.Button("").Label(localizedKindName(k)).Style(s.Dynamic(func() s.Attr {
						if o.kind.Get() == i {
							return provCardOn
						}
						return provCard
					})).OnClick(func() { o.kind.Set(i) }).Children(func() {
						ui.Column().Style(s.Gap(3), s.Width(s.Fill)).Children(func() {
							ui.Row().Style(s.Direction(s.Horizontal), s.Gap(6), s.Align(s.Center), s.Width(s.Fill)).Children(func() {
								ui.Icon(providerIcon(k, "")).Style(s.Width(15), s.Height(15), s.TextColor(s.Palette.Text), s.NoShrink(true))
								ui.Text(localizedKindName(k)).Style(s.FontSize(13), s.FontWeight(s.Bold), s.NoWrap(true))
							})
							ui.Text(providerTagline(k)).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
						})
					})
				}
			})
		})

		// Collapsible 300+ models.dev provider directory search.
		ui.Column().Style(s.Gap(6), s.Width(s.Fill)).Children(func() {
			ui.Button(func() string {
				if o.catalogOpen.Get() {
					return "▾ " + locales.OnboardMoreProvidersToggle()
				}
				return "▸ " + locales.OnboardMoreProvidersToggle()
			}).Style(linkButton, s.AlignSelf(s.Start)).OnClick(func() {
				open := !o.catalogOpen.Peek()
				o.catalogOpen.Set(open)
				if open {
					a.ensureOnboardingCatalog(o)
				}
			})
			ui.Show(o.catalogOpen, func() {
				ui.Column().Style(group).Children(func() {
					ui.TextInput(o.catalogQuery).Placeholder(locales.OnboardMoreProvidersSearch).Label(locales.OnboardMoreProvidersToggle()).Style(fieldStyle)
					ui.Dynamic(func() {
						_ = c.Locale()
						if o.catalogBusy.Get() && len(o.catalogHits.Get()) == 0 {
							ui.Text(locales.OnboardCatalogLoading).Style(caption)
							return
						}
						hits := o.catalogHits.Get()
						if len(hits) == 0 {
							ui.Text(locales.OnboardCatalogEmpty).Style(caption)
							return
						}
						ui.Column().Style(s.Gap(4), s.Width(s.Fill)).Children(func() {
							for _, cp := range hits {
								cp := cp
								ui.Button("").Label(cp.Name).Style(obCatalogRow).OnClick(func() {
									a.applyOnboardingCatalogProvider(o, cp)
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

		// Credentials + Model + Connection Test card.
		ui.Column().Style(group).Children(func() {
			// WorkBuddy OAuth or key.
			ui.Show(func() bool { return kind() == kindWorkbuddy }, func() { a.wbSignInView(o) })

			// OpenRouter PKCE or key.
			ui.Show(func() bool { return kind() == kindOpenRouter }, func() {
				ui.Row().Style(s.Direction(s.Horizontal), s.Gap(10), s.Align(s.Center)).Children(func() {
					ui.Show(o.loggingIn, func() {
						ui.Text(locales.ProvidersBrowserAuthWait).Style(statusText)
						ui.Button(locales.ProvidersCancel).Style(smallButton).OnClick(func() {
							if o.cancel != nil {
								o.cancel()
							}
						})
					}, func() {
						ui.Button(locales.ProvidersORConnectRec).Style(smallButton).OnClick(func() { a.onboardingORSignIn(o) })
					})
					ui.Text(locales.OnboardOrPasteKey).Style(caption)
				})
			})

			// Standard API key providers.
			ui.Show(func() bool { return kind() != kindWorkbuddy && kind() != kindCustom && kind() != kindMagpie }, func() {
				ui.Row().Style(s.Direction(s.Horizontal), s.Gap(8), s.Align(s.Center), s.Width(s.Fill)).Children(func() {
					ui.Text("API Key").Style(s.FontSize(12), s.FontWeight(s.Semibold))
					ui.Show(o.hasSavedKey, func() {
						ui.Text(func() string { return locales.ProvidersBadgeKeySaved(o.savedKeyMask.Get()) }).Style(obGrantedBadge)
					})
					ui.Spacer()
					ui.Dynamic(func() {
						_ = c.Locale()
						if u := providerKeyURL(kind()); u != "" {
							ui.Link(locales.OnboardGetKeyLink(), u).Style(s.FontSize(11)).Label(locales.OnboardGetKeyLink())
						}
					})
				})
				ui.TextInput(o.key).Password(true).Placeholder("API Key").Label("API Key").Style(fieldStyle)
			})

			// Magpie gateway (keyless on localhost; optional API key for remote/LAN gateways).
			ui.Show(func() bool { return kind() == kindMagpie }, func() {
				ui.Text(locales.OnboardBlurbMagpie).Style(caption)
				ui.TextInput(o.base).Placeholder(core.MagpieDefaultBaseURL).Label(locales.ProvidersBaseURL()).Style(fieldStyle)
				ui.TextInput(o.key).Password(true).Placeholder(locales.ProvidersKeyOptionalPlaceholder).Label("API Key").Style(fieldStyle)
			})

			// Custom OpenAI-compatible endpoint (including models.dev catalog picks).
			ui.Show(func() bool { return kind() == kindCustom }, func() {
				ui.Show(func() bool { return strings.TrimSpace(o.customName.Get()) != "" }, func() {
					ui.Row().Style(s.Direction(s.Horizontal), s.Gap(6), s.Align(s.Center)).Children(func() {
						ui.Icon(func() *ui.SVG { return providerIcon(kindCustom, o.catalogID.Get()) }).Style(s.Width(15), s.Height(15), s.TextColor(s.Palette.Accent), s.NoShrink(true))
						ui.Text(o.customName).Style(s.FontSize(12), s.FontWeight(s.Semibold))
					})
				})
				ui.TextInput(o.base).Placeholder("http://127.0.0.1:11434/v1").Label(locales.ProvidersBaseURL()).Style(fieldStyle)
				ui.TextInput(o.key).Password(true).Placeholder(locales.ProvidersKeyOptionalPlaceholder).Label("API Key").Style(fieldStyle)
			})

			// Model picker + quick-pick recommended chips.
			a.modelPicker(o.post, o.model, o.models, o.fetching, o.status, func() provider {
				return a.onboardingProvider(o)
			}, func() string { return strings.TrimSpace(o.key.Peek()) })

			ui.Dynamic(func() {
				_ = c.Locale()
				recs := a.kernel.RecommendedFastModels(kind(), o.catalogID.Get())
				if len(recs) == 0 {
					return
				}
				ui.Row().Style(s.Direction(s.Horizontal), s.Gap(6), s.Align(s.Center), s.Wrap(true), s.Width(s.Fill)).Children(func() {
					ui.Text(locales.OnboardRecommendedModels).Style(caption)
					for _, m := range recs {
						m := m
						ui.Button(m).Style(s.Dynamic(func() s.Attr {
							if strings.TrimSpace(o.model.Get()) == m {
								return obModelChipOn
							}
							return obModelChip
						})).OnClick(func() {
							o.model.Set(m)
							o.testOK.Set(false)
						})
					}
				})
			})

			ui.Divider()

			// Inline Connection Test bar.
			ui.Row().Style(s.Direction(s.Horizontal), s.Gap(10), s.Align(s.Center), s.Width(s.Fill)).Children(func() {
				ui.Button(func() string {
					if o.testing.Get() {
						return locales.ProvidersTestingBtn()
					}
					return locales.ProvidersTestBtn()
				}).Style(smallButton).Disabled(o.testing).OnClick(func() { a.testOnboardingProvider(o) })
				ui.Text(o.status).Style(s.Dynamic(func() s.Attr {
					if o.statusErr.Get() {
						return s.Of(caption, s.TextColor(s.Palette.Danger), s.Grow(1))
					}
					if o.testOK.Get() {
						return s.Of(caption, s.TextColor(s.Palette.Success), s.FontWeight(s.Semibold), s.Grow(1))
					}
					return s.Of(caption, s.Grow(1))
				}))
			})
		})
	})

	ui.Row().Style(obButtons).Children(func() {
		ui.Button(locales.OnboardPrev).OnClick(func() { o.step.Set(prevOnboardStep(obStepProvider)) })
		ui.Spacer()
		ui.Button(locales.OnboardSkip).Style(linkButton).OnClick(func() { o.step.Set(nextOnboardStep(obStepProvider)) })
		ui.PrimaryButton(func() string { return locales.OnboardSaveAndContinue() + " →" }).OnClick(func() {
			if err := a.saveOnboardingProvider(o); err != nil {
				o.statusErr.Set(true)
				o.testOK.Set(false)
				o.status.Set(localizeCoreError(err))
				return
			}
			o.statusErr.Set(false)
			o.step.Set(nextOnboardStep(obStepProvider))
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
	post := o.post
	go func() {
		defer cancel()
		start := time.Now()
		result, err := a.kernel.TestProvider(ctx, p, key)
		sec := strconv.FormatFloat(time.Since(start).Seconds(), 'f', 1, 64)
		post(func() {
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

// wbSignInView is the WorkBuddy sign-in of the guide: the login button or
// the account signed in, and the API key as another way in.
func (a *app) wbSignInView(o *onboarding) {
	ui.Row().Style(s.Direction(s.Horizontal), s.Gap(10), s.Align(s.Center)).Children(func() {
		ui.Show(func() bool { return o.account.Get() != "" }, func() {
			ui.Text(func() string { return locales.ProvidersSignedInAs(o.account.Get()) }).Style(obGrantedBadge)
		}, func() {
			ui.Show(o.loggingIn, func() {
				ui.Text(locales.ProvidersWaitBrowserLogin).Style(statusText)
				ui.Button(locales.ProvidersCancel).Style(smallButton).OnClick(func() {
					if o.cancel != nil {
						o.cancel()
					}
				})
			}, func() {
				ui.PrimaryButton(locales.ProvidersSignInWB).Style(smallButton).OnClick(func() { a.onboardingSignIn(o) })
			})
		})
	})
	ui.Link(locales.OnboardWBKeyLink(), wbKeysPage).Style(s.FontSize(11)).Label(locales.OnboardWBKeyLinkLabel())
	ui.TextInput(o.key).Password(true).Placeholder(locales.OnboardWBKeyPlaceholder).Label("API Key").Style(fieldStyle)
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
	post, openURL := o.post, o.openURL
	go func() {
		defer cancel()
		key, err := a.kernel.ConnectOpenRouter(ctx, "", func(u string) { post(func() { openURL(u) }) })
		post(func() {
			o.loggingIn.Set(false)
			if err != nil {
				if ctx.Err() == nil {
					o.statusErr.Set(true)
					o.status.Set(locales.ProvidersConnectFailed(localizeCoreError(err)))
				}
				return
			}
			o.key.Set(key)
			o.statusErr.Set(false)
			o.status.Set(locales.OnboardORConnected())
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
	post, openURL := o.post, o.openURL
	provider := a.onboardingProvider(o)
	go func() {
		defer cancel()
		account, err := a.kernel.SignInWorkBuddy(ctx, provider, func(u string) { post(func() { openURL(u) }) })
		post(func() {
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
			a.fetchModels(post, o.model, o.models, o.fetching, o.status, provider, true)
		})
	}()
}

func (a *app) onboardingProvider(o *onboarding) provider {
	k := providerKinds[o.kind.Peek()]
	base := k.BaseURL
	if k.Kind == kindCustom || k.Kind == kindMagpie {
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
	return provider{
		ID:        k.Kind,
		Kind:      k.Kind,
		CatalogID: strings.TrimSpace(o.catalogID.Peek()),
		Name:      name,
		BaseURL:   base,
		Model:     strings.TrimSpace(o.model.Peek()),
	}
}

func (a *app) selectOnboardingKind(o *onboarding, targetKind string) {
	kIdx := slices.IndexFunc(providerKinds, func(k core.ProviderKind) bool { return k.Kind == targetKind })
	if kIdx < 0 {
		return
	}
	o.suppressKindLoad = true
	defer func() { o.suppressKindLoad = false }()
	for r, g := range o.regionGroups {
		if slices.Contains(kindsOfGroup(g), kIdx) {
			o.region.Set(r)
			break
		}
	}
	o.kind.Set(kIdx)
}

func (a *app) applyOnboardingGateway(o *onboarding, gw localGateway) {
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
		o.model.Set(gw.Models[0].ID)
		o.status.Set(locales.OnboardLocalDetectedMeta(len(gw.Models)))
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
	a.selectOnboardingKind(o, kindCustom)
	o.customName.Set(cp.Name)
	o.catalogID.Set(cp.ID)
	o.base.Set(cp.API)
	o.key.Set("")
	o.hasSavedKey.Set(false)
	o.savedKeyMask.Set("")
	o.models.Set(nil)
	if recs := a.kernel.RecommendedFastModels(kindCustom, cp.ID); len(recs) > 0 {
		o.model.Set(recs[0])
	} else if len(cp.Models) > 0 {
		o.model.Set(cp.Models[0].ID)
	} else {
		o.model.Set("")
	}
	o.status.Set("")
	o.statusErr.Set(false)
	o.testOK.Set(false)
	o.catalogOpen.Set(false)
}

// modelPicker is the model row of the guide and the settings: a manual
// input, a dropdown of the models fetched, and the fetch button.
func (a *app) modelPicker(post func(func()), model *ui.Signal[string], models *ui.Signal[[]modelOption], fetching *ui.Signal[bool], status *ui.Signal[string], p func() provider, key func() string) {
	ui.Row().Style(settingRow).Children(func() {
		ui.TextInput(model).Placeholder(locales.ProvidersModelPlaceholder).Label(locales.ProvidersModelLabel()).Style(s.Grow(1))
		ui.Button(locales.ProvidersFetchModelsBtn).Style(smallButton).Disabled(fetching.Get).OnClick(func() {
			a.fetchModels(post, model, models, fetching, status, p(), false, key())
		})
	})
	ui.Show(func() bool { return len(models.Get()) > 0 }, func() {
		ui.Select(model, modelIDs(models)).Label(locales.ProvidersSelectModelLabel()).Style(s.Width(s.Fill))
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

func (a *app) fetchModels(post func(func()), model *ui.Signal[string], models *ui.Signal[[]modelOption], fetching *ui.Signal[bool], status *ui.Signal[string], p provider, silent bool, keys ...string) {
	if fetching.Peek() {
		return
	}
	fetching.Set(true)
	if !silent {
		status.Set(locales.ProvidersFetchingModels())
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		key := ""
		if len(keys) > 0 {
			key = keys[0]
		}
		list, err := a.kernel.ListDraftModels(ctx, p, key)
		post(func() {
			fetching.Set(false)
			if err != nil {
				status.Set(locales.ProvidersFetchFailed(localizeCoreError(err)))
				return
			}
			models.Set(list)
			if model.Peek() == "" && len(list) > 0 {
				pick := list[0].ID
				for _, m := range list {
					if m.Free {
						pick = m.ID
						break
					}
				}
				model.Set(pick)
			}
			status.Set(locales.ProvidersModelsFound(len(list)))
		})
	}()
}

func itoa(n int) string {
	return strconv.Itoa(n)
}

func (a *app) saveOnboardingProvider(o *onboarding) error {
	p := a.onboardingProvider(o)
	if err := validateBaseURL(p.BaseURL); err != nil {
		return err
	}
	_, err := a.kernel.SaveOnboardingProvider(p, strings.TrimSpace(o.key.Peek()))
	return err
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
		ui.Column().Style(s.Gap(3)).Children(func() {
			ui.Text(locales.OnboardShortcutsTitle).Style(obTitle)
			ui.Text(locales.OnboardShortcutsSubtitle).Style(caption)
		})

		// Global shortcuts card.
		ui.Column().Style(group).Children(func() {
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
		ui.Column().Style(group).Children(func() {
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
		ui.Button(locales.OnboardPrev).OnClick(func() { o.step.Set(prevOnboardStep(obStepShortcuts)) })
		ui.Spacer()
		ui.PrimaryButton(func() string { return locales.OnboardGoSandbox() + " →" }).OnClick(func() {
			o.step.Set(nextOnboardStep(obStepShortcuts))
		})
	})
}

// Step 5: Interactive Live Translation Sandbox & Ready.
func (a *app) readyStep(o *onboarding) {
	obScrollBody(func() {
		// Compact Ready Header with configuration summary pills.
		ui.Row().Style(s.Direction(s.Horizontal), s.Gap(12), s.Align(s.Center)).Children(func() {
			ui.Box().Style(s.Width(48), s.Height(48), s.Radius(14), s.Background(paleSky), s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true)).Children(func() {
				ui.Image(mascot()).Style(s.Width(34), s.Height(34))
			})
			ui.Column().Style(s.Gap(6), s.Grow(1)).Children(func() {
				ui.Text(locales.OnboardReadyTitle).Style(obTitle)
				ui.Row().Style(s.Direction(s.Horizontal), s.Gap(6), s.Align(s.Center), s.Wrap(true)).Children(func() {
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
		})

		// Interactive Live Translation Sandbox Card.
		ui.Column().Style(group).Children(func() {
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
		ui.Button(locales.OnboardPrev).OnClick(func() { o.step.Set(prevOnboardStep(obStepReady)) })
		ui.Button(locales.OnboardOpenSettings).Style(linkButton).OnClick(func() {
			a.finishOnboarding()
			a.showSettings(tabGeneral)
		})
		if !isBuiltInUILocaleSystem(onboardPreferredLanguages()) {
			ui.Show(func() bool { return a.hasUsableProvider() }, func() {
				ui.Button(func() string { return "✦ " + locales.OnboardLocalizeWithAIBtn() }).Style(linkButton, s.TextColor(s.Palette.Accent)).OnClick(func() {
					a.finishOnboarding()
					a.showSettings(tabAppearance)
				})
			})
		}
		ui.Spacer()
		ui.PrimaryButton(func() string { return locales.OnboardFinishStart(appName()) }).OnClick(func() {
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
