package main

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	core "github.com/ayuilos/myaoi/internal/core"
	"github.com/ayuilos/myaoi/locales"
	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const (
	historyWidth  = 960
	historyHeight = 640
)

var (
	histToolbar     = s.Of(s.Direction(s.Horizontal), s.Width(s.Fill), s.Padding(12, 16), s.Gap(8), s.Align(s.Center), s.Background(s.Palette.Surface), s.BorderWidth(0, 0, 1, 0), s.BorderColor(s.Palette.Border))
	histSearch      = s.Of(s.Width(220), s.FontSize(12))
	histFilterRow   = s.Of(s.Direction(s.Horizontal), s.Gap(4), s.Align(s.Center), s.Wrap(true), s.Grow(1), s.MinWidth(0))
	histStatsStrip  = s.Of(s.Direction(s.Horizontal), s.Width(s.Fill), s.Padding(12, 16, 4, 16), s.Gap(12), s.Align(s.Stretch))
	histStatsCard   = s.Of(s.Grow(1), s.Width(0), s.Padding(12, 14), s.Radius(10), s.Background(s.Palette.Surface), s.BorderColor(s.Palette.Border), s.BorderWidth(1), cardShadow, s.Gap(8))
	histBody        = s.Of(s.Direction(s.Horizontal), s.Grow(1), s.Height(0), s.Width(s.Fill))
	histLeftPane    = s.Of(s.Width(310), s.NoShrink(true), s.Height(s.Fill), s.Padding(10, 12), s.Gap(6), s.Background(s.Palette.Surface.Alpha(0.45)), s.BorderWidth(0, 1, 0, 0), s.BorderColor(s.Palette.Border))
	histRightPane   = s.Of(s.Grow(1), s.Width(0), s.Height(s.Fill), s.Padding(16, 20), s.Gap(12))
	histRowCard     = s.Of(s.Width(s.Fill), s.Padding(10, 12), s.Radius(10), s.Background(s.Palette.Surface), s.BorderColor(s.Palette.Border), s.BorderWidth(1), s.Gap(4), s.Align(s.Start), s.Hover(s.Background(s.Palette.SurfaceHover)))
	histRowCardOn   = s.Of(histRowCard, s.Background(s.Palette.Accent.Alpha(0.08)), s.BorderColor(s.Palette.Accent), s.BorderWidth(1.5))
	histGroupLabel  = s.Of(s.FontSize(11), s.FontWeight(s.Semibold), s.TextColor(s.Palette.TextMuted), s.Padding(6, 4, 2, 4))
	histSubTab      = s.Of(s.Padding(6, 12), s.Radius(8), s.FontSize(12), s.Background(s.Transparent), s.BorderColor(s.Transparent), s.TextColor(s.Palette.TextMuted), s.Hover(s.Background(s.Palette.SurfaceHover), s.TextColor(s.Palette.Text)))
	histSubTabOn    = s.Of(histSubTab, s.Background(s.Palette.Accent.Alpha(0.14)), s.TextColor(s.Palette.Accent), s.FontWeight(s.Semibold))
	histDetailCard  = s.Of(s.Width(s.Fill), s.Padding(12, 14), s.Radius(10), s.Background(s.Palette.Surface), s.BorderColor(s.Palette.Border), s.BorderWidth(1), cardShadow, s.Gap(8))
	histStepRow     = s.Of(s.Width(s.Fill), s.Direction(s.Horizontal), s.Padding(8, 10), s.Radius(8), s.Gap(10), s.Align(s.Center), s.Background(s.Transparent), s.BorderWidth(1), s.BorderColor(s.Transparent), s.Hover(s.Background(s.Palette.SurfaceHover)))
	histStepRowOn   = s.Of(histStepRow, s.Background(s.Palette.Accent.Alpha(0.09)), s.BorderColor(s.Palette.Accent.Alpha(0.55)))
	histStatusDotOK = s.Of(s.Width(7), s.Height(7), s.Radius(999), s.Background(s.RGB(34, 150, 84)), s.NoShrink(true))
	histStatusDotWr = s.Of(s.Width(7), s.Height(7), s.Radius(999), s.Background(s.Palette.Warning), s.NoShrink(true))
	histStatusDotEr = s.Of(s.Width(7), s.Height(7), s.Radius(999), s.Background(s.Palette.Danger), s.NoShrink(true))
	histStatusDotCn = s.Of(s.Width(7), s.Height(7), s.Radius(999), s.Background(s.Palette.TextMuted), s.NoShrink(true))
	histCodeBox     = s.Of(s.Width(s.Fill), s.Padding(10, 12), s.Radius(8), s.Background(s.Palette.Background), s.BorderColor(s.Palette.Border), s.BorderWidth(1))
	histPausePillOn = s.Of(smallButton, s.Gap(5), s.Background(s.Palette.Warning.Alpha(0.16)), s.BorderColor(s.Palette.Warning.Alpha(0.45)), s.TextColor(s.Palette.Warning))

	// Kaki Sage privacy palette, harmonized with the Kaki persimmon brand colours.
	privacyTeal          = s.LightDark(s.Hex("#2E6F5E"), s.Hex("#7CC2AE"))
	privacyTealInk       = s.LightDark(s.Hex("#1E4D41"), s.Hex("#C2EBDF"))
	privacyInlineBg      = s.LightDark(s.RGBA(124, 194, 174, 0.24), s.RGBA(124, 194, 174, 0.16))
	privacyInlineBgHover = s.LightDark(s.RGBA(124, 194, 174, 0.40), s.RGBA(124, 194, 174, 0.28))
	privacyUnderline     = s.LightDark(s.RGBA(46, 111, 94, 0.62), s.RGBA(124, 194, 174, 0.72))
	privacyChipBg        = s.LightDark(s.RGBA(124, 194, 174, 0.22), s.RGBA(124, 194, 174, 0.16))
	privacyChipBgHover   = s.LightDark(s.RGBA(124, 194, 174, 0.34), s.RGBA(124, 194, 174, 0.26))
	privacyChipBgOpen    = s.LightDark(s.RGBA(124, 194, 174, 0.38), s.RGBA(124, 194, 174, 0.30))
	privacyChipBorder    = s.LightDark(s.RGBA(46, 111, 94, 0.28), s.RGBA(124, 194, 174, 0.32))
	privacyDrawerBg      = s.LightDark(s.RGBA(124, 194, 174, 0.13), s.RGBA(124, 194, 174, 0.10))
	privacyDrawerBorder  = s.LightDark(s.RGBA(46, 111, 94, 0.24), s.RGBA(124, 194, 174, 0.26))

	privacyPill     = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(3), s.Padding(1, 6), s.Radius(6), s.Background(privacyChipBg), s.BorderWidth(1), s.BorderColor(privacyChipBorder), s.Margin(0, 2), s.NoShrink(true))
	privacyBadge    = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(3), s.Padding(1, 6), s.Radius(999), s.Background(privacyChipBg), s.BorderWidth(1), s.BorderColor(privacyChipBorder), s.NoShrink(true))
	privacyBanner   = s.Of(s.Width(s.Fill), s.Padding(10, 12), s.Radius(10), s.Background(privacyDrawerBg), s.BorderWidth(1), s.BorderColor(privacyDrawerBorder), s.Gap(6))
	privacyAuditBox = s.Of(s.Width(s.Fill), s.Padding(10, 12), s.Radius(8), s.Background(privacyDrawerBg), s.BorderWidth(1), s.BorderColor(privacyDrawerBorder), s.Gap(6))
)

var privacyKindOrder = []string{
	"API_KEY", "TOKEN", "PRIVATE_KEY", "PASSWORD",
	"EMAIL", "PHONE", "ID_CARD", "BANK_CARD", "IP", "ADDRESS", "NAME", "WORD",
}

func privacyKindLabel(kind string) string {
	switch kind {
	case "API_KEY":
		return locales.PrivacyKindAPIKey()
	case "TOKEN":
		return locales.PrivacyKindToken()
	case "PRIVATE_KEY":
		return locales.PrivacyKindPrivateKey()
	case "PASSWORD":
		return locales.PrivacyKindPassword()
	case "EMAIL":
		return locales.PrivacyKindEmail()
	case "PHONE":
		return locales.PrivacyKindPhone()
	case "ID_CARD":
		return locales.PrivacyKindIDCard()
	case "BANK_CARD":
		return locales.PrivacyKindBankCard()
	case "IP":
		return locales.PrivacyKindIP()
	case "ADDRESS":
		return locales.PrivacyKindAddress()
	case "NAME":
		return locales.PrivacyKindName()
	case "WORD":
		return locales.PrivacyKindWord()
	default:
		return kind
	}
}

func formatRedactedPreview(text string) string {
	if !core.ContainsRedactedPlaceholder(text) {
		return text
	}
	var b strings.Builder
	for _, sp := range core.ParseRedactedSpans(text) {
		if sp.IsRedacted {
			b.WriteByte('[')
			b.WriteString(privacyKindLabel(sp.Kind))
			if sp.Index != "" {
				b.WriteString(" #")
				b.WriteString(sp.Index)
			}
			b.WriteByte(']')
		} else {
			b.WriteString(sp.Text)
		}
	}
	return b.String()
}

// speakableHistoryText returns history text ready for TTS playback. Unredacted
// entries are returned byte-for-byte unchanged to guarantee SHA-256 hits
// against the local AI TTS audio cache; redacted placeholders are formatted
// into natural localized labels.
func speakableHistoryText(raw string) string {
	return formatRedactedPreview(raw)
}

func renderRedactedRichText(text string, fontSize float32) {
	if !core.ContainsRedactedPlaceholder(text) {
		ui.Text(text).Selectable().Style(s.FontSize(fontSize), s.LineHeight(1.6))
		return
	}
	spans := core.ParseRedactedSpans(text)
	ui.RichText(func() {
		for _, sp := range spans {
			if !sp.IsRedacted {
				ui.Text(sp.Text)
				continue
			}
			lbl := privacyKindLabel(sp.Kind)
			if sp.Index != "" {
				lbl += " #" + sp.Index
			}
			ui.Row().Style(privacyPill).Children(func() {
				ui.Icon(iconShield).Style(s.Width(10), s.Height(10), s.TextColor(privacyTeal), s.NoShrink(true))
				ui.Text(lbl).Style(s.FontSize(11), s.FontWeight(s.Semibold), s.TextColor(privacyTeal), s.NoWrap(true))
			})
		}
	}).Selectable().Style(s.FontSize(fontSize), s.LineHeight(1.65))
}

type restoredPrivacySpan struct {
	Text    string
	Matched bool
	Item    core.PrivacyMaskItem
}

// splitRestoredPrivacySpans locates restored original sensitive values inside
// live panel output so they can be highlighted inline with a pale-cyan wash
// and dotted teal underline (Stitch Round 12 24d/24e).
func splitRestoredPrivacySpans(text string, items []core.PrivacyMaskItem) ([]restoredPrivacySpan, bool) {
	if text == "" || len(items) == 0 {
		return nil, false
	}
	seen := make(map[string]struct{}, len(items))
	targets := make([]core.PrivacyMaskItem, 0, len(items))
	for _, it := range items {
		if it.Original == "" {
			continue
		}
		if _, dup := seen[it.Original]; dup {
			continue
		}
		seen[it.Original] = struct{}{}
		targets = append(targets, it)
	}
	if len(targets) == 0 {
		return nil, false
	}
	// Longest original first so tie-breaks prefer the most specific span.
	slices.SortFunc(targets, func(a, b core.PrivacyMaskItem) int {
		if d := len(b.Original) - len(a.Original); d != 0 {
			return d
		}
		return strings.Compare(a.Original, b.Original)
	})

	var out []restoredPrivacySpan
	pos := 0
	matched := false
	for pos < len(text) {
		bestIdx := -1
		bestItem := core.PrivacyMaskItem{}
		for _, it := range targets {
			idx := strings.Index(text[pos:], it.Original)
			if idx < 0 {
				continue
			}
			absIdx := pos + idx
			if bestIdx < 0 || absIdx < bestIdx || (absIdx == bestIdx && len(it.Original) > len(bestItem.Original)) {
				bestIdx = absIdx
				bestItem = it
			}
		}
		if bestIdx < 0 {
			out = append(out, restoredPrivacySpan{Text: text[pos:]})
			break
		}
		if bestIdx > pos {
			out = append(out, restoredPrivacySpan{Text: text[pos:bestIdx]})
		}
		end := bestIdx + len(bestItem.Original)
		out = append(out, restoredPrivacySpan{
			Text:    text[bestIdx:end],
			Matched: true,
			Item:    bestItem,
		})
		matched = true
		pos = end
	}
	return out, matched
}

func renderRestoredPrivacyText(text string, items []core.PrivacyMaskItem, fontSize float32) {
	spans, matched := splitRestoredPrivacySpans(text, items)
	if !matched {
		ui.Text(text).Selectable().Style(s.FontSize(fontSize), s.LineHeight(1.6))
		return
	}
	ui.RichText(func() {
		for _, sp := range spans {
			if !sp.Matched {
				ui.Text(sp.Text)
				continue
			}
			runStyle := s.Of(
				s.Background(privacyInlineBg),
				s.DottedUnderline(true),
				s.DecorationColor(privacyUnderline),
				s.DecorationThickness(1.5),
				s.UnderlineOffset(3),
				s.Padding(0, 3),
				s.Radius(4),
				s.Hover(
					s.Background(privacyInlineBgHover),
					s.DecorationColor(privacyTeal),
				),
			)
			ui.Text(sp.Text).Style(runStyle).Tooltip(privacyKindLabel(sp.Item.Kind) + " · " + sp.Item.Placeholder)
		}
	}).Selectable().Style(s.FontSize(fontSize), s.LineHeight(1.65))
}

func isEntryRedacted(e core.HistoryEntry) bool {
	return e.MaskedCount > 0 ||
		core.ContainsRedactedPlaceholder(e.InputText) ||
		core.ContainsRedactedPlaceholder(e.OutputText)
}

func effectiveMaskedCounts(e core.HistoryEntry) (int, map[string]int) {
	if len(e.MaskedKinds) > 0 {
		cnt := e.MaskedCount
		if cnt <= 0 {
			for _, v := range e.MaskedKinds {
				cnt += v
			}
		}
		return cnt, e.MaskedKinds
	}
	inferredCnt, kinds := core.ExtractRedactedKindCounts(e.InputText, e.OutputText)
	cnt := e.MaskedCount
	if cnt <= 0 {
		cnt = inferredCnt
	}
	return cnt, kinds
}

type historyState struct {
	query               *ui.Signal[string]
	filter              *ui.Signal[string]
	entries             *ui.Signal[[]core.HistoryEntry]
	stats               *ui.Signal[core.HistoryStats]
	selectedID          *ui.Signal[string]
	detailTab           *ui.Signal[int] // 0 = result comparison, 1 = trace & steps
	selectedStepIdx     *ui.Signal[int]
	statsOpen           *ui.Signal[bool]
	sourceExpanded      *ui.Signal[bool]
	imageExpanded       *ui.Signal[bool]
	showRawPlaceholders *ui.Signal[bool]
	paused              *ui.Signal[bool]
	confirmDeleteID     *ui.Signal[string]
	toast               *ui.Signal[string]
	speakingTarget      *ui.Signal[string]
	speakingPhase       *ui.Signal[string]
	motionStyle         *ui.Signal[string]
	motionEpoch         time.Time
	post                func(func())
	clip                ui.Clipboard

	imgMu    sync.Mutex
	imgCache map[string]*ui.Bitmap
}

func newHistoryState(a *app) *historyState {
	cfg := a.config()
	var initTarget, initPhase string
	if a.tts != nil {
		initTarget = a.tts.activeTarget()
		initPhase = a.tts.activePhase()
	}
	st := &historyState{
		query:               ui.NewSignal(""),
		filter:              ui.NewSignal("all"),
		entries:             ui.NewSignalFunc[[]core.HistoryEntry](nil, nil),
		stats:               ui.NewSignalFunc(a.kernel.HistoryStats(), nil),
		selectedID:          ui.NewSignal(""),
		detailTab:           ui.NewSignal(0),
		selectedStepIdx:     ui.NewSignal(0),
		statsOpen:           ui.NewSignal(true),
		sourceExpanded:      ui.NewSignal(true),
		imageExpanded:       ui.NewSignal(false),
		showRawPlaceholders: ui.NewSignal(false),
		paused:              ui.NewSignal(cfg.HistoryPaused),
		confirmDeleteID:     ui.NewSignal(""),
		toast:               ui.NewSignal(""),
		speakingTarget:      ui.NewSignal(initTarget),
		speakingPhase:       ui.NewSignal(initPhase),
		motionStyle:         ui.NewSignal(core.NormalizeMotionStyle(cfg.MotionStyle)),
		motionEpoch:         time.Now(),
		imgCache:            map[string]*ui.Bitmap{},
	}
	st.refresh(a)
	return st
}

func (st *historyState) refresh(a *app) {
	items := a.kernel.ListHistory(core.HistoryQuery{
		Text:   st.query.Peek(),
		Filter: st.filter.Peek(),
	})
	st.entries.Set(items)
	st.stats.Set(a.kernel.HistoryStats())
	cfg := a.config()
	st.paused.Set(cfg.HistoryPaused)
	if st.motionStyle != nil {
		st.motionStyle.Set(core.NormalizeMotionStyle(cfg.MotionStyle))
	}
	sel := st.selectedID.Peek()
	if sel == "" || !slices.ContainsFunc(items, func(e core.HistoryEntry) bool { return e.ID == sel }) {
		if len(items) > 0 {
			st.selectedID.Set(items[0].ID)
			st.selectedStepIdx.Set(0)
		} else {
			st.selectedID.Set("")
		}
	}
}

func (st *historyState) selectedEntry() (core.HistoryEntry, bool) {
	id := st.selectedID.Get()
	for _, e := range st.entries.Get() {
		if e.ID == id {
			return e, true
		}
	}
	return core.HistoryEntry{}, false
}

func (st *historyState) selectedEntryPeek() (core.HistoryEntry, bool) {
	id := st.selectedID.Peek()
	for _, e := range st.entries.Peek() {
		if e.ID == id {
			return e, true
		}
	}
	return core.HistoryEntry{}, false
}

func (st *historyState) cachedImage(a *app, entryID string) *ui.Bitmap {
	st.imgMu.Lock()
	if bmp, ok := st.imgCache[entryID]; ok {
		st.imgMu.Unlock()
		return bmp
	}
	st.imgMu.Unlock()

	raw, err := a.kernel.ReadHistoryImage(entryID)
	if err != nil || len(raw) == 0 {
		return nil
	}
	bmp, err := ui.DecodeBitmap(raw)
	if err != nil {
		return nil
	}
	st.imgMu.Lock()
	if len(st.imgCache) >= 16 {
		clear(st.imgCache)
	}
	st.imgCache[entryID] = bmp
	st.imgMu.Unlock()
	return bmp
}

func (st *historyState) showToast(msg string) {
	st.toast.Set(msg)
	post := st.post
	if post == nil {
		return
	}
	time.AfterFunc(2200*time.Millisecond, func() {
		post(func() {
			if st.toast.Peek() == msg {
				st.toast.Set("")
			}
		})
	})
}

func (a *app) onHistory(fn func(*historyState)) {
	if a == nil || fn == nil {
		return
	}
	if pw := a.panelWinAtomic.Load(); pw != nil {
		if pw.IsDestroyed() {
			return
		}
		pw.Update(func() {
			if hw := a.historyWin; hw != nil && !hw.IsDestroyed() {
				hw.Update(func() {
					if a.history != nil && a.historyWin == hw && !hw.IsDestroyed() {
						fn(a.history)
					}
				})
			}
		})
		return
	}
	if st := a.history; st != nil && st.post != nil {
		st.post(func() {
			if a.history == st {
				fn(st)
			}
		})
	}
}

func (a *app) showHistory() {
	if a.historyWin != nil && !a.historyWin.IsDestroyed() {
		a.historyWin.Focus()
		if a.history != nil {
			a.historyWin.Update(func() { a.history.refresh(a) })
		}
		return
	}
	st := newHistoryState(a)
	a.history = st
	win := mygo.NewWindow(mygo.WindowOptions{
		Title:     locales.HistoryWindowTitle(appName()),
		Width:     historyWidth,
		Height:    historyHeight,
		MinWidth:  780,
		MinHeight: 520,
		Content:   ui.View(func() { a.historyView(st) }),
	})
	a.historyWin = win
	unsub := a.kernel.SubscribeHistory(func() {
		win.Update(func() {
			if a.historyWin == win && !win.IsDestroyed() && a.history == st {
				st.refresh(a)
			}
		})
	})
	win.OnClose(func(*mygo.CloseEvent) {
		unsub()
		if a.tts != nil && strings.HasPrefix(a.tts.activeTarget(), "hist-win:") {
			a.stopTTS()
		}
		if a.historyWin == win {
			a.historyWin = nil
			a.history = nil
		}
	})
}

func historyStatusDotStyle(status core.HistoryStatus) s.Attr {
	switch status {
	case core.HistoryStatusOK:
		return histStatusDotOK
	case core.HistoryStatusPartial:
		return histStatusDotWr
	case core.HistoryStatusError:
		return histStatusDotEr
	default:
		return histStatusDotCn
	}
}

func historyStatusLabel(status core.HistoryStatus) string {
	switch status {
	case core.HistoryStatusOK:
		return locales.HistoryStatusOK()
	case core.HistoryStatusPartial:
		return locales.HistoryStatusPartial()
	case core.HistoryStatusError:
		return locales.HistoryStatusError()
	default:
		return locales.HistoryStatusCanceled()
	}
}

func historyOriginBadge(e core.HistoryEntry) string {
	if e.Source.AppName != "" {
		return e.Source.AppName
	}
	switch e.Kind {
	case core.HistoryKindSystem:
		return locales.HistoryBadgeSystem()
	case core.HistoryKindExternal:
		return locales.HistoryBadgeExternal()
	case core.HistoryKindOCR:
		return locales.HistoryFilterOCR()
	}
	return ""
}

func historyRelativeTime(t time.Time, now time.Time) string {
	if t.IsZero() {
		return ""
	}
	d := now.Sub(t)
	if d < time.Minute {
		return locales.HistoryJustNow()
	}
	if d < time.Hour {
		return locales.HistoryMinsAgo(strconv.Itoa(int(d.Minutes())))
	}
	if d < 24*time.Hour && sameLocalDay(t, now) {
		return locales.HistoryHoursAgo(strconv.Itoa(int(d.Hours())))
	}
	return t.Local().Format("15:04")
}

func sameLocalDay(a, b time.Time) bool {
	al, bl := a.Local(), b.Local()
	return al.Year() == bl.Year() && al.Month() == bl.Month() && al.Day() == bl.Day()
}

func historyDayGroup(t, now time.Time) string {
	if sameLocalDay(t, now) {
		return locales.HistoryGroupToday()
	}
	if sameLocalDay(t, now.AddDate(0, 0, -1)) {
		return locales.HistoryGroupYesterday()
	}
	return locales.HistoryGroupEarlier()
}

func formatElapsedShort(ms int64) string {
	if ms < 1000 {
		return fmt.Sprintf("%dms", ms)
	}
	return fmt.Sprintf("%.2fs", float64(ms)/1000)
}

func weekdayShortLabel(w time.Weekday, isToday bool) string {
	if isToday {
		return locales.HistoryGroupToday()
	}
	switch w {
	case time.Monday:
		return "Mon"
	case time.Tuesday:
		return "Tue"
	case time.Wednesday:
		return "Wed"
	case time.Thursday:
		return "Thu"
	case time.Friday:
		return "Fri"
	case time.Saturday:
		return "Sat"
	default:
		return "Sun"
	}
}

func historyFinalStageBranches(steps []core.HistoryStep) []core.HistoryStep {
	if len(steps) == 0 {
		return nil
	}
	maxStage := -1
	for _, st := range steps {
		if st.Status != "skipped" && st.StageIndex > maxStage {
			maxStage = st.StageIndex
		}
	}
	if maxStage < 0 {
		return nil
	}
	var out []core.HistoryStep
	for _, st := range steps {
		if st.StageIndex == maxStage {
			out = append(out, st)
		}
	}
	return out
}

func (a *app) toggleHistoryWinSpeakOutput(st *historyState) {
	if st == nil || a.tts == nil {
		return
	}
	if cur := a.tts.activeTarget(); strings.HasPrefix(cur, "hist-win:") && !strings.HasPrefix(cur, "hist-win:src:") {
		a.stopTTS()
		return
	}
	e, ok := st.selectedEntryPeek()
	if !ok {
		return
	}
	if st.detailTab.Peek() == 1 && len(e.Steps) > 0 {
		selIdx := min(max(st.selectedStepIdx.Peek(), 0), len(e.Steps)-1)
		if step := e.Steps[selIdx]; strings.TrimSpace(step.OutputText) != "" {
			target := fmt.Sprintf("hist-win:step:%s:%d:%s", e.ID, selIdx, step.StepID)
			a.toggleSpeakTarget(target, speakableHistoryText(step.OutputText))
			return
		}
	}
	a.toggleSpeakTarget("hist-win:out:"+e.ID, speakableHistoryText(e.OutputText))
}

func (a *app) toggleHistoryWinSpeakSource(st *historyState) {
	if st == nil || a.tts == nil {
		return
	}
	e, ok := st.selectedEntryPeek()
	if !ok {
		return
	}
	a.toggleSpeakTarget("hist-win:src:"+e.ID, speakableHistoryText(e.InputText))
}

func (a *app) historySpeakButton(st *historyState, targetID, rawText, shortcutHint string, isSource bool, idleBase s.Attr) {
	c := ui.Current()
	text := speakableHistoryText(rawText)
	isSpeaking := func() bool {
		return targetID != "" && st.speakingTarget != nil && st.speakingTarget.Get() == targetID
	}
	visible := func() bool {
		return isSpeaking() || strings.TrimSpace(text) != ""
	}
	ui.Show(visible, func() {
		ui.Button("").Label(func() string {
			if isSpeaking() {
				return locales.PanelStopSpeak()
			}
			if isSource {
				if shortcutHint != "" {
					return locales.PanelSpeakSourceKey(shortcutHint)
				}
				return locales.PanelSpeakSource()
			}
			if shortcutHint != "" {
				return locales.PanelSpeakResultKey(shortcutHint)
			}
			return locales.PanelSpeakResult()
		}).Style(s.Dynamic(func() s.Attr {
			if isSpeaking() {
				return s.Of(
					linkButton,
					s.Gap(5),
					s.NoShrink(true),
					s.Padding(3, 9),
					s.Radius(999),
					s.Background(s.Palette.Accent.Alpha(0.14)),
					s.BorderWidth(1),
					s.BorderColor(s.Palette.Accent.Alpha(0.35)),
					s.TextColor(s.Palette.Accent),
					s.Hover(s.Background(s.Palette.Accent.Alpha(0.22))),
				)
			}
			return s.Of(idleBase, s.Gap(4), s.NoShrink(true))
		})).Children(func() {
			ui.Show(isSpeaking, func() {
				ui.Show(func() bool { return st.speakingPhase != nil && st.speakingPhase.Get() == ttsPhaseSynthesizing }, func() {
					liveDotView(st.motionEpoch, st.motionStyle.Get)
				}, func() {
					panelSoundWaveView(st.motionEpoch, st.motionStyle.Get)
				})
				ui.Text(func() string {
					if st.speakingPhase != nil && st.speakingPhase.Get() == ttsPhaseSynthesizing {
						return locales.PanelSynthesizingSpeech()
					}
					return locales.PanelSpeaking()
				}).Style(s.FontWeight(s.Semibold), s.NoWrap(true), s.MaxLines(1))
				ui.Icon(iconStopSquare).Style(s.Width(10), s.Height(10), s.NoShrink(true))
			}, func() {
				ui.Icon(iconVolume).Style(s.Width(13), s.Height(13), s.NoShrink(true))
				ui.Text(func() string {
					_ = c.Locale()
					if isSource {
						return locales.PanelSpeakSource()
					}
					return locales.PanelSpeakResult()
				}).Style(s.NoWrap(true), s.MaxLines(1))
			})
		}).OnClick(func() {
			if targetID != "" && st.speakingTarget != nil && st.speakingTarget.Peek() == targetID {
				a.stopTTS()
				return
			}
			a.toggleSpeakTarget(targetID, text)
		})
		ui.Show(func() bool { return cmdHeld(c) && shortcutHint != "" && !isSpeaking() }, func() {
			ui.Text(shortcutHint).Style(kbdBadge)
		})
	})
}

func (a *app) historyView(st *historyState) {
	c := ui.Current()
	st.post = c.Post
	st.clip = c.Clipboard()
	applyConfigTheme(a.config())

	ui.Watch(st.query.Get, func(_, _ string) { st.refresh(a) })
	ui.Watch(st.filter.Get, func(_, _ string) { st.refresh(a) })

	ui.Shortcut(ui.Cmd, ui.KeyW, func() {
		if a.historyWin != nil && !a.historyWin.IsDestroyed() {
			a.historyWin.Close()
		}
	})
	ui.Shortcut(ui.Cmd, ui.KeyS, func() { a.toggleHistoryWinSpeakOutput(st) })
	ui.Shortcut(ui.Cmd|ui.Shift, ui.KeyS, func() { a.toggleHistoryWinSpeakSource(st) })
	ui.Shortcut(0, ui.KeyEscape, func() {
		if a.tts != nil && strings.HasPrefix(a.tts.activeTarget(), "hist-win:") {
			a.stopTTS()
			return
		}
		if st.confirmDeleteID.Peek() != "" {
			st.confirmDeleteID.Set("")
		}
	})

	ui.Column().Style(page, s.Background(s.Palette.Background)).Children(func() {
		a.historyToolbarView(st)
		ui.Show(st.statsOpen, func() { a.historyStatsStripView(st) })
		ui.Row().Style(histBody).Children(func() {
			a.historyListPaneView(st)
			a.historyDetailPaneView(st)
		})
	})
}

func (a *app) historyToolbarView(st *historyState) {
	filters := []struct {
		id    string
		label func() string
	}{
		{"all", locales.HistoryFilterAll},
		{"starred", locales.HistoryFilterStarred},
		{"translate_rewrite", locales.HistoryFilterText},
		{"ocr", locales.HistoryFilterOCR},
		{"flow", locales.HistoryFilterFlow},
		{"system_external", locales.HistoryFilterSystem},
	}

	ui.Row().Style(histToolbar).Children(func() {
		ui.TextInput(st.query).Placeholder(locales.HistorySearchPlaceholder).Search().Label(locales.HistorySearchPlaceholder).Style(histSearch)
		ui.Row().Style(histFilterRow).Children(func() {
			for _, f := range filters {
				f := f
				ui.Button(f.label).Style(s.Dynamic(func() s.Attr {
					if st.filter.Get() == f.id {
						return chipOn
					}
					return chip
				})).OnClick(func() {
					st.filter.Set(f.id)
				})
			}
		})
		ui.Show(func() bool { return st.toast.Get() != "" }, func() {
			ui.Text(st.toast).Style(badgeAccent)
		})
		ui.Button("").Label(locales.HistoryExportBtn).Style(smallButton, s.Gap(5), s.NoShrink(true)).Children(func() {
			btnIcon(iconDownload)
			ui.Text(locales.HistoryExportBtn).Style(s.NoWrap(true), s.MaxLines(1))
		}).OnClick(func() { a.exportHistoryMarkdown(st) })

		ui.Button("").Label(locales.HistoryPrivacyPause).Style(s.Dynamic(func() s.Attr {
			if st.paused.Get() {
				return histPausePillOn
			}
			return s.Of(smallButton, s.Gap(5), s.NoShrink(true))
		})).Children(func() {
			btnIcon(iconEyeOff)
			ui.Text(func() string {
				if st.paused.Get() {
					return locales.HistoryPrivacyPaused()
				}
				return locales.HistoryPrivacyPause()
			}).Style(s.NoWrap(true), s.MaxLines(1))
		}).OnClick(func() {
			hs := a.config().HistorySettings()
			hs.Paused = !hs.Paused
			if err := a.kernel.SetHistorySettings(hs); err == nil {
				st.paused.Set(hs.Paused)
			}
		})

		ui.Button("").Label(func() string {
			if st.statsOpen.Get() {
				return locales.HistoryHideStats()
			}
			return locales.HistoryShowStats()
		}).Style(smallButton, s.Gap(5), s.NoShrink(true)).Children(func() {
			btnIcon(iconChart)
			ui.Text(func() string {
				if st.statsOpen.Get() {
					return locales.HistoryHideStats()
				}
				return locales.HistoryShowStats()
			}).Style(s.NoWrap(true), s.MaxLines(1))
		}).OnClick(func() {
			st.statsOpen.Set(!st.statsOpen.Peek())
		})
	})
}

func (a *app) exportHistoryMarkdown(st *historyState) {
	items := st.entries.Peek()
	if len(items) == 0 {
		return
	}
	md := a.kernel.ExportHistoryMarkdown(items)
	if a.historyWin != nil && !a.historyWin.IsDestroyed() {
		defaultName := fmt.Sprintf("myaoi-history-%s.md", time.Now().Format("2006-01-02"))
		defaultPath := defaultName
		if home, err := os.UserHomeDir(); err == nil && home != "" {
			defaultPath = filepath.Join(home, "Downloads", defaultName)
		}
		path, err := mygo.Dialog.Save(mygo.SaveDialogOptions{
			Parent:      a.historyWin,
			Title:       locales.HistoryExportBtn(),
			DefaultPath: defaultPath,
			Filters:     []mygo.FileFilter{{Name: "Markdown", Extensions: []string{"md"}}},
		})
		if err == nil && strings.TrimSpace(path) != "" {
			if werr := os.WriteFile(path, []byte(md), 0o600); werr == nil {
				st.showToast(locales.HistoryExported(strconv.Itoa(len(items))))
				return
			}
		}
		if err == nil {
			// User canceled dialog.
			return
		}
	}
	st.clip.SetText(md)
	st.showToast(locales.HistoryExportCopied(strconv.Itoa(len(items))))
}

func (a *app) historyStatsStripView(st *historyState) {
	ui.Dynamic(func() {
		stats := st.stats.Get()
		ui.Row().Style(histStatsStrip).Children(func() {
			// Card 1: 7-day call activity bar chart.
			ui.Column().Style(histStatsCard).Children(func() {
				ui.Row().Style(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6)).Children(func() {
					ui.Text(locales.HistoryStats7dTitle(strconv.Itoa(stats.Total7d))).Style(s.FontSize(12), s.FontWeight(s.Semibold), s.Grow(1))
					if stats.MaskedCount7d > 0 {
						ui.Row().Style(privacyBadge).Children(func() {
							ui.Icon(iconShield).Style(s.Width(10), s.Height(10), s.TextColor(privacyTeal), s.NoShrink(true))
							ui.Text(locales.HistoryStatsMasked(strconv.Itoa(stats.MaskedCount7d))).Style(s.FontSize(10), s.FontWeight(s.Semibold), s.TextColor(privacyTeal), s.NoWrap(true))
						})
					}
					ui.Text(locales.HistoryStats7dLegend()).Style(caption)
				})
				maxCount := 1
				for _, d := range stats.Daily {
					if d.Count > maxCount {
						maxCount = d.Count
					}
				}
				ui.Row().Style(s.Direction(s.Horizontal), s.Gap(8), s.Align(s.End), s.Height(46), s.Padding(4, 2, 0, 2)).Children(func() {
					for _, d := range stats.Daily {
						barH := 4
						if d.Count > 0 {
							barH = max(6, (d.Count*28)/maxCount)
						}
						barColor := s.Palette.Border
						if d.IsToday {
							barColor = s.Palette.Accent
						} else if d.Count > 0 {
							barColor = s.Palette.Accent.Alpha(0.38)
						}
						ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Gap(3)).Children(func() {
							ui.Box().Style(s.Width(16), s.Height(float32(barH)), s.Radius(4), s.Background(barColor))
							ui.Text(weekdayShortLabel(d.Weekday, d.IsToday)).Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted))
						})
					}
				})
			})

			// Card 2: Performance summary.
			ui.Column().Style(histStatsCard).Children(func() {
				ui.Text(locales.HistoryStatsPerfTitle()).Style(s.FontSize(12), s.FontWeight(s.Semibold))
				if stats.TotalAll == 0 {
					ui.Text(locales.HistoryStatsEmpty()).Style(caption)
				} else {
					avgSec := fmt.Sprintf("%.1f", float64(stats.AvgElapsedMs)/1000)
					ui.Text(locales.HistoryStatsAvgLatency(avgSec)).Style(s.FontSize(20), s.FontWeight(s.Bold))
					rateStr := fmt.Sprintf("%.1f", stats.SuccessRate)
					ui.Text(locales.HistoryStatsSuccessRate(rateStr, strconv.Itoa(stats.TodayCount))).Style(caption)
				}
			})

			// Card 3: Provider / Model share bars.
			ui.Column().Style(histStatsCard).Children(func() {
				ui.Text(locales.HistoryStatsModelsTitle()).Style(s.FontSize(12), s.FontWeight(s.Semibold))
				if len(stats.Models) == 0 {
					ui.Text(locales.HistoryStatsEmpty()).Style(caption)
				} else {
					ui.Column().Style(s.Gap(5), s.Width(s.Fill)).Children(func() {
						for i, m := range stats.Models {
							label := m.Model
							if label == "" {
								label = locales.HistoryStatsOther()
							}
							fillColor := s.Palette.Accent.Alpha(0.35)
							if i == 0 {
								fillColor = s.Palette.Accent
							} else if i == 1 {
								fillColor = s.Palette.Accent.Alpha(0.65)
							}
							pct := max(m.Percent, 4)
							ui.Row().Style(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8), s.Width(s.Fill)).Children(func() {
								ui.Text(label).Style(s.FontSize(11), s.SingleLine(true), s.Width(100), s.NoShrink(true))
								ui.Row().Style(s.Grow(1), s.Width(0), s.Height(6), s.Radius(999), s.Background(s.Palette.Border.Alpha(0.45))).Children(func() {
									ui.Box().Style(s.Grow(float32(pct)), s.Width(0), s.Height(s.Fill), s.Radius(999), s.Background(fillColor))
									if rem := 100 - pct; rem > 0 {
										ui.Box().Style(s.Grow(float32(rem)), s.Width(0), s.Height(s.Fill))
									}
								})
								ui.Text(fmt.Sprintf("%d%%", m.Percent)).Style(caption, s.Width(30), s.TextAlign(s.End), s.NoShrink(true))
							})
						}
					})
				}
			})
		})
	})
}

func (a *app) historyListPaneView(st *historyState) {
	ui.ScrollView().Style(histLeftPane).Children(func() {
		ui.Dynamic(func() {
			items := st.entries.Get()
			selID := st.selectedID.Get()
			if len(items) == 0 {
				ui.Column().Style(s.Padding(24, 12), s.Gap(6), s.Align(s.Center)).Children(func() {
					ui.Text(locales.HistoryEmptyTitle()).Style(s.FontSize(13), s.FontWeight(s.Semibold))
					ui.Text(locales.HistoryEmptyHint()).Style(caption, s.TextAlign(s.Center))
				})
				return
			}
			now := time.Now()
			lastGroup := ""
			ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
				for _, entry := range items {
					e := entry
					grp := historyDayGroup(e.CreatedAt, now)
					if grp != lastGroup {
						lastGroup = grp
						ui.Text(grp).Style(histGroupLabel)
					}
					selected := e.ID == selID
					cardSt := histRowCard
					if selected {
						cardSt = histRowCardOn
					}
					ui.Button("").Label(e.Title).Style(cardSt).Children(func() {
						ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
							ui.Row().Style(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6), s.Width(s.Fill)).Children(func() {
								ui.Box().Style(historyStatusDotStyle(e.Status))
								ui.Text(e.Title).Style(s.FontSize(12), s.FontWeight(s.Semibold), s.SingleLine(true), s.Grow(1), s.MinWidth(0))
								if orig := historyOriginBadge(e); orig != "" {
									ui.Text(orig).Style(badge, s.NoShrink(true))
								}
								if e.MaskedCount > 0 {
									ui.Row().Style(privacyBadge).Children(func() {
										ui.Icon(iconShield).Style(s.Width(10), s.Height(10), s.TextColor(privacyTeal), s.NoShrink(true))
										ui.Text(locales.HistoryRowMaskedBadge(strconv.Itoa(e.MaskedCount))).Style(s.FontSize(10), s.FontWeight(s.Semibold), s.TextColor(privacyTeal), s.NoWrap(true))
									})
								}
								if e.Starred {
									ui.Icon(iconStarFilled).Style(s.Width(12), s.Height(12), s.TextColor(s.Palette.Accent), s.NoShrink(true))
								}
							})
							if src := formatRedactedPreview(firstLine(e.InputText)); src != "" {
								ui.Text(src).Style(caption, s.SingleLine(true))
							}
							ui.Row().Style(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6), s.Width(s.Fill)).Children(func() {
								outPrev := formatRedactedPreview(firstLine(e.OutputText))
								if outPrev == "" && e.ErrText != "" {
									outPrev = e.ErrText
								}
								ui.Text(outPrev).Style(s.FontSize(12), s.SingleLine(true), s.Grow(1), s.MinWidth(0))
								ui.Text(formatElapsedShort(e.ElapsedMs)).Style(caption, s.NoShrink(true))
								ui.Text(historyRelativeTime(e.CreatedAt, now)).Style(caption, s.NoShrink(true))
							})
						})
					}).OnClick(func() {
						st.selectedID.Set(e.ID)
						st.selectedStepIdx.Set(0)
						st.confirmDeleteID.Set("")
						st.imageExpanded.Set(false)
						st.showRawPlaceholders.Set(false)
					})
				}
			})
		})
	})
}

func (a *app) historyDetailPaneView(st *historyState) {
	ui.ScrollView().Style(histRightPane).Children(func() {
		ui.Dynamic(func() {
			e, ok := st.selectedEntry()
			if !ok {
				ui.Column().Style(s.Padding(48, 24), s.Gap(6), s.Align(s.Center)).Children(func() {
					ui.Text(locales.HistoryEmptyTitle()).Style(s.FontSize(15), s.FontWeight(s.Semibold))
					ui.Text(locales.HistoryEmptyHint()).Style(caption)
				})
				return
			}
			tab := st.detailTab.Get()
			imgOpen := st.imageExpanded.Get()
			srcOpen := st.sourceExpanded.Get()
			showRaw := st.showRawPlaceholders.Get()
			selStep := st.selectedStepIdx.Get()
			confirmDel := st.confirmDeleteID.Get() == e.ID

			ui.Column().Style(s.Width(s.Fill), s.Gap(12)).Children(func() {
				// Metadata Header + Actions
				ui.Row().Style(s.Direction(s.Horizontal), s.Align(s.Start), s.Gap(10), s.Width(s.Fill)).Children(func() {
					ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(6)).Children(func() {
						ui.Text(e.Title).Style(s.FontSize(18), s.FontWeight(s.Bold), s.SingleLine(true))
						ui.Row().Style(s.Direction(s.Horizontal), s.Gap(6), s.Wrap(true), s.Align(s.Center)).Children(func() {
							if orig := historyOriginBadge(e); orig != "" {
								ui.Text(orig).Style(badge)
							}
							if e.ProviderName != "" || e.Model != "" {
								lbl := strings.Trim(e.ProviderName+" · "+e.Model, " ·")
								ui.Text(lbl).Style(badge)
							}
							ui.Text(formatElapsedShort(e.ElapsedMs)).Style(badge)
							ui.Text(historyStatusLabel(e.Status)).Style(badge)
							if e.InputChars > 0 || e.OutputChars > 0 {
								ui.Text(locales.HistoryCharSummary(strconv.Itoa(e.InputChars), strconv.Itoa(e.OutputChars))).Style(badge)
							}
							if e.ImageFile != "" {
								ui.Text(locales.HistoryBadgeSavedImage()).Style(badgeAccent)
							}
							ui.Text(locales.HistoryBadgeRedacted()).Style(badge)
						})
					})
					ui.Row().Style(s.Direction(s.Horizontal), s.Gap(6), s.Align(s.Center), s.NoShrink(true)).Children(func() {
						ui.Button("").Label(locales.HistoryActionStar).Style(s.Dynamic(func() s.Attr {
							if e.Starred {
								return chipOn
							}
							return smallButton
						}), s.Gap(4)).Children(func() {
							if e.Starred {
								btnIcon(iconStarFilled)
								ui.Text(locales.HistoryActionStarred()).Style(s.NoWrap(true), s.MaxLines(1))
							} else {
								btnIcon(iconStar)
								ui.Text(locales.HistoryActionStar()).Style(s.NoWrap(true), s.MaxLines(1))
							}
						}).OnClick(func() {
							_ = a.kernel.SetHistoryStarred(e.ID, !e.Starred)
							st.refresh(a)
						})
						if e.Kind != core.HistoryKindSystem {
							ui.Button(locales.HistoryActionLoad).Style(smallButton).OnClick(func() {
								a.loadHistoryEntryIntoPanel(e)
							})
						}
						if strings.TrimSpace(e.OutputText) != "" {
							a.historySpeakButton(st, "hist-win:out:"+e.ID, e.OutputText, ui.ShortcutText(ui.Cmd, ui.KeyS), false, smallButton)
							ui.PrimaryButton("").Label(locales.HistoryActionCopy).Style(smallButton, s.Gap(5)).Children(func() {
								btnIcon(iconCopy)
								ui.Text(locales.HistoryActionCopy).Style(s.NoWrap(true), s.MaxLines(1))
							}).OnClick(func() {
								st.clip.SetText(e.OutputText)
								if isEntryRedacted(e) {
									st.showToast(locales.HistoryRedactedNotice())
								} else {
									st.showToast(locales.PanelCopied())
								}
							})
						}
						if confirmDel {
							ui.Button(locales.HistoryActionConfirmDelete).Style(dangerBtnSolid).OnClick(func() {
								_ = a.kernel.DeleteHistory(e.ID)
								st.confirmDeleteID.Set("")
								st.refresh(a)
							})
						} else {
							ui.Button("").Label(locales.HistoryActionDelete).Style(dangerBtnText).Children(func() {
								btnIcon(iconTrash)
							}).OnClick(func() {
								st.confirmDeleteID.Set(e.ID)
							})
						}
					})
				})

				// Sub-tabs: Result Comparison | Trace & Steps
				ui.Row().Style(s.Direction(s.Horizontal), s.Gap(6), s.Align(s.Center), s.BorderWidth(0, 0, 1, 0), s.BorderColor(s.Palette.Border), s.Padding(0, 0, 8, 0)).Children(func() {
					ui.Button(locales.HistoryTabResult).Style(func() s.Attr {
						if tab == 0 {
							return histSubTabOn
						}
						return histSubTab
					}()).OnClick(func() { st.detailTab.Set(0) })
					ui.Button(locales.HistoryTabTrace(strconv.Itoa(len(e.Steps)))).Style(func() s.Attr {
						if tab == 1 {
							return histSubTabOn
						}
						return histSubTab
					}()).OnClick(func() { st.detailTab.Set(1) })
				})

				if tab == 0 {
					a.historyResultTabView(st, e, imgOpen, srcOpen, showRaw)
				} else {
					a.historyTraceTabView(st, e, selStep)
				}
			})
		})
	})
}

func (a *app) historyResultTabView(st *historyState, e core.HistoryEntry, imgOpen, srcOpen, showRaw bool) {
	// Privacy Redaction Summary Banner (Stitch Round 12 24b)
	if isEntryRedacted(e) || e.SentImageToAI {
		cnt, kinds := effectiveMaskedCounts(e)
		ui.Column().Style(privacyBanner).Children(func() {
			if isEntryRedacted(e) {
				ui.Row().Style(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8), s.Wrap(true), s.Width(s.Fill)).Children(func() {
					ui.Icon(iconShield).Style(s.Width(14), s.Height(14), s.TextColor(privacyTeal), s.NoShrink(true))
					ui.Text(locales.HistoryBannerMaskedTitle(strconv.Itoa(max(cnt, 1)))).Style(s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(privacyTealInk))
					for _, k := range privacyKindOrder {
						if n := kinds[k]; n > 0 {
							ui.Text(fmt.Sprintf("%s ×%d", privacyKindLabel(k), n)).Style(s.FontSize(11), s.TextColor(privacyTeal), s.Padding(1, 6), s.Radius(6), s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(privacyChipBorder))
						}
					}
					ui.Spacer()
					ui.Button(func() string {
						if showRaw {
							return locales.HistoryToggleRichPlaceholder()
						}
						return locales.HistoryToggleRawPlaceholder()
					}).Style(linkButton, s.FontSize(11)).OnClick(func() {
						st.showRawPlaceholders.Set(!st.showRawPlaceholders.Peek())
					})
				})
				ui.Text(locales.HistoryBannerMaskedNote()).Style(caption)
			}
			if e.SentImageToAI {
				ui.Text(locales.HistoryBannerImageWarn()).Style(s.FontSize(11), s.FontWeight(s.Medium), s.TextColor(s.Palette.Warning))
			}
		})
	}

	// Optional saved screenshot PNG preview (when user opted into HistorySaveScreenshots)
	if e.ImageFile != "" {
		ui.Column().Style(histDetailCard).Children(func() {
			ui.Row().Style(cardHead).Children(func() {
				btnIcon(iconImage)
				ui.Text(locales.HistorySectionScreenshot()).Style(cardTitle)
				ui.Button(func() string {
					if imgOpen {
						return locales.HistorySectionHideImage()
					}
					return locales.HistorySectionShowImage()
				}).Style(linkButton).OnClick(func() {
					st.imageExpanded.Set(!st.imageExpanded.Peek())
				})
			})
			if imgOpen {
				if bmp := st.cachedImage(a, e.ID); bmp != nil {
					ui.Image(bmp).Style(s.MaxWidth(560), s.MaxHeight(280), s.Radius(8))
				}
			}
		})
	}

	// Collapsible Source Card
	if strings.TrimSpace(e.InputText) != "" {
		srcTitle := locales.HistorySectionSource()
		if e.Kind == core.HistoryKindOCR {
			srcTitle = locales.HistorySectionSourceOCR()
		}
		ui.Column().Style(histDetailCard).Children(func() {
			ui.Row().Style(cardHead).Children(func() {
				ui.Text(srcTitle).Style(cardTitle)
				a.historySpeakButton(st, "hist-win:src:"+e.ID, e.InputText, ui.ShortcutText(ui.Cmd|ui.Shift, ui.KeyS), true, linkButton)
				ui.Button(func() string {
					if srcOpen {
						return locales.PanelCollapse()
					}
					return locales.PanelEdit()
				}).Style(linkButton).OnClick(func() {
					st.sourceExpanded.Set(!st.sourceExpanded.Peek())
				})
			})
			if srcOpen {
				if !showRaw && core.ContainsRedactedPlaceholder(e.InputText) {
					renderRedactedRichText(e.InputText, 13)
				} else {
					ui.Text(e.InputText).Selectable().Style(s.FontSize(13), s.LineHeight(1.55))
				}
			} else {
				ui.Text(formatRedactedPreview(firstLine(e.InputText))).Style(preview)
			}
		})
	}

	// Parallel Branch Results (if final stage had >= 2 branches) or Single Output
	branches := historyFinalStageBranches(e.Steps)
	if len(branches) > 1 {
		ui.Text(locales.HistorySectionBranches()).Style(sectionTitle)
		if len(branches) == 2 {
			ui.Row().Style(s.Direction(s.Horizontal), s.Gap(12), s.Width(s.Fill), s.Align(s.Stretch)).Children(func() {
				for i, br := range branches {
					a.historyBranchCardView(st, e.ID, i, br, true, showRaw)
				}
			})
		} else {
			ui.Column().Style(s.Gap(10), s.Width(s.Fill)).Children(func() {
				for i, br := range branches {
					a.historyBranchCardView(st, e.ID, i, br, false, showRaw)
				}
			})
		}
		return
	}

	ui.Column().Style(histDetailCard).Children(func() {
		ui.Row().Style(cardHead).Children(func() {
			ui.Text(locales.HistorySectionOutput()).Style(cardTitle)
			if strings.TrimSpace(e.OutputText) != "" {
				a.historySpeakButton(st, "hist-win:out:"+e.ID, e.OutputText, "", false, linkButton)
			}
		})
		if e.ErrText != "" && strings.TrimSpace(e.OutputText) == "" {
			ui.Text(e.ErrText).Selectable().Style(branchErrNotice)
		} else if !showRaw && core.ContainsRedactedPlaceholder(e.OutputText) {
			renderRedactedRichText(e.OutputText, 14)
		} else {
			ui.Text(e.OutputText).Selectable().Style(s.FontSize(14), s.LineHeight(1.6))
		}
	})
}

func (a *app) historyBranchCardView(st *historyState, entryID string, idx int, br core.HistoryStep, split, showRaw bool) {
	cardSt := histDetailCard
	if split {
		cardSt = s.Of(histDetailCard, s.Grow(1), s.Width(0))
	}
	name := br.StepName
	if name == "" {
		name = br.StepID
	}
	ui.Column().Style(cardSt).Children(func() {
		ui.Row().Style(cardHead).Children(func() {
			ui.Text(stepNumberBadge(idx)+" "+name).Style(s.FontSize(13), s.FontWeight(s.Semibold), s.Grow(1), s.SingleLine(true))
			if strings.TrimSpace(br.OutputText) != "" {
				a.historySpeakButton(st, "hist-win:branch:"+entryID+":"+br.StepID, br.OutputText, "", false, linkButton)
				ui.Button("").Label(locales.PanelCopyBranch).Style(linkButton, s.Gap(4)).Children(func() {
					btnIcon(iconCopy)
					ui.Text(locales.PanelCopyBranch).Style(s.NoWrap(true), s.MaxLines(1))
				}).OnClick(func() {
					st.clip.SetText(br.OutputText)
					if core.ContainsRedactedPlaceholder(br.OutputText) {
						st.showToast(locales.HistoryRedactedNotice())
					} else {
						st.showToast(locales.PanelCopied())
					}
				})
			}
		})
		if br.ErrText != "" {
			ui.Text(br.ErrText).Selectable().Style(branchErrNotice)
		} else if !showRaw && core.ContainsRedactedPlaceholder(br.OutputText) {
			renderRedactedRichText(br.OutputText, 13)
		} else {
			ui.Text(br.OutputText).Selectable().Style(s.FontSize(13), s.LineHeight(1.55))
		}
	})
}

func (a *app) historyTraceTabView(st *historyState, e core.HistoryEntry, rawSelIdx int) {
	if len(e.Steps) == 0 {
		ui.Text(locales.HistoryEmptyTitle()).Style(caption)
		return
	}
	selIdx := min(max(rawSelIdx, 0), len(e.Steps)-1)
	totalMs := e.ElapsedMs
	for _, step := range e.Steps {
		if end := step.StartMs + step.ElapsedMs; end > totalMs {
			totalMs = end
		}
	}
	if totalMs <= 0 {
		totalMs = 1
	}

	// Count steps per stage to label parallel stages.
	stageCounts := map[int]int{}
	for _, step := range e.Steps {
		stageCounts[step.StageIndex]++
	}

	// Execution Timeline Waterfall Card
	ui.Column().Style(histDetailCard).Children(func() {
		ui.Row().Style(s.Direction(s.Horizontal), s.Align(s.Center), s.Width(s.Fill), s.Gap(8)).Children(func() {
			ui.Text(locales.HistoryTraceTimeline()).Style(s.FontSize(13), s.FontWeight(s.Semibold), s.Width(170), s.NoShrink(true))
			ui.Row().Style(s.Direction(s.Horizontal), s.Grow(1), s.Justify(s.SpaceBetween)).Children(func() {
				ui.Text("0ms").Style(caption)
				ui.Text(formatElapsedShort(totalMs / 2)).Style(caption)
				ui.Text(formatElapsedShort(totalMs)).Style(caption)
			})
			ui.Text("").Style(s.Width(64), s.NoShrink(true))
		})
		ui.Divider()

		prevStage := -1
		for i, step := range e.Steps {
			i, step := i, step
			if step.StageIndex != prevStage && stageCounts[step.StageIndex] > 1 {
				ui.Row().Style(s.Padding(2, 6, 0, 6)).Children(func() {
					ui.Text(locales.HistoryTraceParallelStage()).Style(badge)
				})
			}
			prevStage = step.StageIndex

			startPct := float32(max(0, min(96, int(step.StartMs*100/totalMs))))
			durPct := float32(max(2, min(100-int(startPct), int((step.ElapsedMs*100+totalMs-1)/totalMs))))
			barColor := s.Palette.Accent
			if step.Status == "error" {
				barColor = s.Palette.Danger
			} else if step.Status == "skipped" {
				barColor = s.Palette.TextMuted.Alpha(0.35)
			} else if step.Block == "ocr" || step.Block == "transform" {
				barColor = privacyTeal
			} else if i != selIdx {
				barColor = s.Palette.Accent.Alpha(0.60)
			}

			rowSt := histStepRow
			if i == selIdx {
				rowSt = histStepRowOn
			}
			name := step.StepName
			if name == "" {
				name = step.StepID
			}
			sub := step.Model
			if sub == "" {
				sub = step.Block
			}
			mark := " ✓"
			if step.Status == "error" {
				mark = " ✕"
			} else if step.Status == "skipped" {
				mark = " ·"
			}

			ui.Button("").Label(name).Style(rowSt).Children(func() {
				ui.Column().Style(s.Width(176), s.NoShrink(true), s.Gap(2)).Children(func() {
					ui.Text(stepNumberBadge(i)+" "+name).Style(s.FontSize(12), s.FontWeight(s.Semibold), s.SingleLine(true))
					ui.Row().Style(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(4)).Children(func() {
						ui.Text(sub).Style(caption, s.SingleLine(true))
						if step.MaskedCount > 0 {
							ui.Row().Style(privacyBadge).Children(func() {
								ui.Icon(iconShield).Style(s.Width(9), s.Height(9), s.TextColor(privacyTeal), s.NoShrink(true))
								ui.Text(locales.HistoryTraceMaskedBadge(strconv.Itoa(step.MaskedCount))).Style(s.FontSize(9), s.FontWeight(s.Semibold), s.TextColor(privacyTeal), s.NoWrap(true))
							})
						}
					})
				})
				ui.Row().Style(s.Grow(1), s.Width(0), s.Height(10), s.Radius(4), s.Background(s.Palette.Background)).Children(func() {
					if startPct > 0 {
						ui.Box().Style(s.Grow(startPct), s.Width(0), s.Height(s.Fill))
					}
					ui.Box().Style(s.Grow(durPct), s.Width(0), s.Height(s.Fill), s.Radius(4), s.Background(barColor))
					if tailPct := 100 - startPct - durPct; tailPct > 0 {
						ui.Box().Style(s.Grow(tailPct), s.Width(0), s.Height(s.Fill))
					}
				})
				ui.Text(formatElapsedShort(step.ElapsedMs)+mark).Style(caption, s.Width(64), s.TextAlign(s.End), s.NoShrink(true))
			}).OnClick(func() {
				st.selectedStepIdx.Set(i)
			})
		}
	})

	// Selected Step Inspector Card
	step := e.Steps[selIdx]
	stepName := step.StepName
	if stepName == "" {
		stepName = step.StepID
	}
	ui.Column().Style(histDetailCard).Children(func() {
		ui.Row().Style(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8), s.Wrap(true), s.Width(s.Fill)).Children(func() {
			ui.Text(locales.HistoryTraceStepDetail(stepNumberBadge(selIdx)+" "+stepName)).Style(s.FontSize(13), s.FontWeight(s.Bold))
			if step.ProviderName != "" || step.Model != "" {
				ui.Text(strings.Trim(step.ProviderName+" · "+step.Model, " ·")).Style(badge)
			}
			ui.Text(formatElapsedShort(step.ElapsedMs)).Style(badge)
			if step.EstInTokens > 0 || step.EstOutTokens > 0 {
				ui.Text(locales.HistoryTraceTokens(strconv.Itoa(step.EstInTokens), strconv.Itoa(step.EstOutTokens))).Style(badge)
			}
			ui.Spacer()
			if strings.TrimSpace(step.OutputText) != "" {
				a.historySpeakButton(st, fmt.Sprintf("hist-win:step:%s:%d:%s", e.ID, selIdx, step.StepID), step.OutputText, "", false, smallButton)
				ui.Button("").Label(locales.HistoryTraceCopyStep).Style(smallButton, s.Gap(4)).Children(func() {
					btnIcon(iconCopy)
					ui.Text(locales.HistoryTraceCopyStep).Style(s.NoWrap(true), s.MaxLines(1))
				}).OnClick(func() {
					st.clip.SetText(step.OutputText)
					st.showToast(locales.PanelCopied())
				})
			}
		})

		redactedReq := strings.TrimSpace(step.RedactedRequest)
		if redactedReq == "" && (step.MaskedCount > 0 || core.ContainsRedactedPlaceholder(step.InputText)) {
			redactedReq = strings.TrimSpace(step.InputText)
		}
		if redactedReq != "" && (step.MaskedCount > 0 || core.ContainsRedactedPlaceholder(redactedReq)) {
			ui.Column().Style(privacyAuditBox).Children(func() {
				ui.Row().Style(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6)).Children(func() {
					ui.Icon(iconShield).Style(s.Width(12), s.Height(12), s.TextColor(privacyTeal), s.NoShrink(true))
					ui.Text(locales.HistoryTraceSentToAI()).Style(s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(privacyTealInk))
				})
				renderRedactedRichText(redactedReq, 12)
				ui.Text(locales.HistoryTraceSentToAINote()).Style(caption)
				if step.SentImageToAI {
					ui.Text(locales.HistoryBannerImageWarn()).Style(s.FontSize(11), s.FontWeight(s.Medium), s.TextColor(s.Palette.Warning))
				}
			})
		} else if step.SentImageToAI {
			ui.Text(locales.HistoryBannerImageWarn()).Style(s.FontSize(11), s.FontWeight(s.Medium), s.TextColor(s.Palette.Warning))
		} else if strings.TrimSpace(step.InputText) != "" {
			ui.Text(locales.HistoryTraceInput()).Style(caption)
			ui.Column().Style(histCodeBox).Children(func() {
				ui.Text(step.InputText).Selectable().Style(s.FontSize(12), s.LineHeight(1.45))
			})
		}
		if strings.TrimSpace(step.Prompt) != "" {
			ui.Row().Style(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8)).Children(func() {
				ui.Text(locales.HistoryTracePrompt()).Style(caption)
				ui.Text(locales.HistoryTracePromptRedacted()).Style(badgeAccent)
			})
			ui.Column().Style(histCodeBox).Children(func() {
				ui.Text(step.Prompt).Selectable().Style(s.FontSize(12), s.LineHeight(1.45), s.TextColor(s.Palette.TextMuted))
			})
		}
		if step.ErrText != "" {
			ui.Text(step.ErrText).Selectable().Style(branchErrNotice)
		} else if strings.TrimSpace(step.OutputText) != "" {
			ui.Text(locales.HistoryTraceOutput()).Style(caption)
			ui.Column().Style(histCodeBox).Children(func() {
				ui.Text(step.OutputText).Selectable().Style(s.FontSize(13), s.LineHeight(1.5))
			})
		}
	})
}

var (
	historyRetentionDaysValues = []int{7, 30, 90, 365, -1}
	historyMaxEntriesValues    = []int{500, 1000, 2000, 5000, -1}
)

func historyRetentionDaysLabel(days int) string {
	if days < 0 {
		return locales.AdvancedHistoryForever()
	}
	return locales.AdvancedHistoryDaysOption(strconv.Itoa(days))
}

func historyMaxEntriesLabel(n int) string {
	if n < 0 {
		return locales.AdvancedHistoryUnlimited()
	}
	return locales.AdvancedHistoryEntriesOption(strconv.Itoa(n))
}

// intSelect renders a locale-safe drop-down bound directly to an integer signal
// so switching UI languages updates the displayed text without ever reparsing
// or resetting the underlying numeric setting.
func intSelect(selected *ui.Signal[int], values []int, labelOf func(int) string, ariaLabel func() string, extra ...s.Attr) ui.Element {
	sel := ui.SelectBase(selected)
	attrs := append([]s.Attr{
		s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(8),
		s.Padding(6, 10), s.Radius(8), s.MinHeight(30),
		s.Background(s.Palette.Surface), s.TextColor(s.Palette.Text),
		s.BorderWidth(1), s.BorderColor(s.Palette.Border),
		s.Hover(s.Background(s.Palette.SurfaceHover)),
		s.Cursor(s.CursorPointer),
	}, extra...)
	el := sel.Trigger.Label(ariaLabel).Style(attrs...)
	el.Children(func() {
		ui.Text(func() string { return labelOf(selected.Get()) }).Style(s.SingleLine(true))
		ui.Text("▾").Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted), s.NoShrink(true))
	})
	sel.Popup(func(panel ui.Element) {
		panel.Style(
			s.Padding(4), s.Radius(8), s.MinWidth(130),
			s.Background(s.Palette.Surface),
			s.BorderWidth(1), s.BorderColor(s.Palette.Border),
			cardShadow,
		)
		for _, v := range values {
			val := v
			lbl := labelOf(val)
			sel.Item(val).Label(lbl).Style(
				s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6),
				s.Padding(6, 10), s.Radius(6), s.FontSize(12),
				s.TextColor(s.Palette.Text),
				s.Hover(s.Background(s.Palette.SurfaceHover)),
				s.Cursor(s.CursorPointer),
			).Children(func() {
				ui.Text(func() string {
					if selected.Get() == val {
						return "✓"
					}
					return ""
				}).Style(s.Width(12), s.NoShrink(true))
				ui.Text(lbl).Style(s.NoWrap(true))
			})
		}
	})
	return el
}
