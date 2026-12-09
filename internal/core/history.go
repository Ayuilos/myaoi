package core

import (
	"bufio"
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode"
	"unicode/utf8"
)

// HistoryKind classifies what kind of execution produced a history entry.
type HistoryKind string

const (
	HistoryKindTranslate HistoryKind = "translate"
	HistoryKindRewrite   HistoryKind = "rewrite"
	HistoryKindOCR       HistoryKind = "ocr"
	HistoryKindFlow      HistoryKind = "flow"
	HistoryKindSystem    HistoryKind = "system"
	HistoryKindExternal  HistoryKind = "external"
)

// HistoryStatus classifies the outcome of an execution.
type HistoryStatus string

const (
	HistoryStatusOK       HistoryStatus = "ok"
	HistoryStatusPartial  HistoryStatus = "partial"
	HistoryStatusError    HistoryStatus = "error"
	HistoryStatusCanceled HistoryStatus = "canceled"
)

// HistoryStep records one step or batch inside an execution trace for waterfall
// visualization and debugging. Secrets (API keys, auth headers, tokens) are
// never stored here.
type HistoryStep struct {
	StageIndex   int    `json:"stageIndex"`
	StepID       string `json:"stepID"`
	StepName     string `json:"stepName"`
	Block        string `json:"block"`
	ProviderID   string `json:"providerID,omitempty"`
	ProviderName string `json:"providerName,omitempty"`
	Model        string `json:"model,omitempty"`
	StartMs      int64  `json:"startMs"`
	ElapsedMs    int64  `json:"elapsedMs"`
	Status       string `json:"status"` // "ok" | "error" | "skipped"
	InputText    string `json:"inputText,omitempty"`
	Prompt       string `json:"prompt,omitempty"`
	OutputText   string `json:"outputText,omitempty"`
	ErrText      string `json:"errText,omitempty"`
	InputChars   int    `json:"inputChars,omitempty"`
	OutputChars  int    `json:"outputChars,omitempty"`
	EstInTokens  int    `json:"estInTokens,omitempty"`
	EstOutTokens int    `json:"estOutTokens,omitempty"`
}

// HistoryEntry is one persisted AI or pipeline execution record.
type HistoryEntry struct {
	ID           string        `json:"id"`
	CreatedAt    time.Time     `json:"createdAt"`
	Kind         HistoryKind   `json:"kind"`
	Status       HistoryStatus `json:"status"`
	Title        string        `json:"title"`
	FlowID       string        `json:"flowID,omitempty"`
	TargetLang   string        `json:"targetLang,omitempty"`
	Source       SourceContext `json:"source"`
	ProviderID   string        `json:"providerID,omitempty"`
	ProviderName string        `json:"providerName,omitempty"`
	Model        string        `json:"model,omitempty"`
	ElapsedMs    int64         `json:"elapsedMs"`
	InputText    string        `json:"inputText"`
	OutputText   string        `json:"outputText"`
	ErrText      string        `json:"errText,omitempty"`
	InputChars   int           `json:"inputChars"`
	OutputChars  int           `json:"outputChars"`
	EstInTokens  int           `json:"estInTokens"`
	EstOutTokens int           `json:"estOutTokens"`
	Starred      bool          `json:"starred,omitempty"`
	ImageFile    string        `json:"imageFile,omitempty"`
	Steps        []HistoryStep `json:"steps,omitempty"`
}

// HistoryQuery filters history entries for the panel quick-history view and the
// standalone History & Logs workbench.
type HistoryQuery struct {
	Text    string
	Filter  string // "all" | "starred" | "translate_rewrite" | "ocr" | "flow" | "system_external"
	AppName string
	AppID   string
	Limit   int
}

// HistoryDayBucket summarizes one calendar day for the 7-day activity chart.
type HistoryDayBucket struct {
	Date    string
	Weekday time.Weekday
	Count   int
	IsToday bool
}

// HistoryModelShare summarizes one provider/model's usage share.
type HistoryModelShare struct {
	ProviderName string
	Model        string
	Count        int
	Percent      int
}

// HistoryStats summarizes recent activity for the collapsible overview strip.
type HistoryStats struct {
	TotalAll     int
	Total7d      int
	TodayCount   int
	StarredCount int
	AvgElapsedMs int64
	SuccessRate  float64
	Daily        []HistoryDayBucket
	Models       []HistoryModelShare
}

var historyIDSeq atomic.Uint64

func estimateTokens(s string) int {
	if s == "" {
		return 0
	}
	cjk, other := 0, 0
	for _, r := range s {
		if unicode.Is(unicode.Han, r) || unicode.Is(unicode.Hiragana, r) || unicode.Is(unicode.Katakana, r) || unicode.Is(unicode.Hangul, r) {
			cjk++
		} else {
			other++
		}
	}
	n := (cjk*2+2)/3 + (other+3)/4
	if n < 1 {
		return 1
	}
	return n
}

func copyHistoryEntry(e HistoryEntry) HistoryEntry {
	if len(e.Steps) > 0 {
		e.Steps = append([]HistoryStep(nil), e.Steps...)
	}
	return e
}

func safeHistoryImageName(name string) bool {
	if name == "" || !strings.HasSuffix(name, ".png") {
		return false
	}
	if strings.Contains(name, "..") || strings.ContainsAny(name, `/\`) {
		return false
	}
	return filepath.Base(name) == name
}

func historyMonthKey(t time.Time) string {
	return t.Local().Format("2006-01")
}

// historyStore manages thread-safe in-memory and monthly JSONL persistence of
// AI execution history. When dataDir is empty, it runs purely in memory.
type historyStore struct {
	mu        sync.RWMutex
	dir       string // $dataDir/history (empty in memory mode)
	entries   []HistoryEntry
	memImages map[string][]byte

	subMu   sync.Mutex
	nextSub int
	subs    map[int]func()
}

func newHistoryStore(dataDir string) *historyStore {
	hs := &historyStore{
		memImages: map[string][]byte{},
		subs:      map[int]func(){},
	}
	if strings.TrimSpace(dataDir) != "" {
		hs.dir = filepath.Join(dataDir, "history")
		hs.loadDisk()
	}
	return hs
}

func (h *historyStore) loadDisk() {
	files, err := os.ReadDir(h.dir)
	if err != nil {
		return
	}
	var all []HistoryEntry
	for _, f := range files {
		if f.IsDir() || !strings.HasSuffix(f.Name(), ".jsonl") {
			continue
		}
		fp, err := os.Open(filepath.Join(h.dir, f.Name()))
		if err != nil {
			continue
		}
		sc := bufio.NewScanner(fp)
		sc.Buffer(make([]byte, 64*1024), 4*1024*1024)
		for sc.Scan() {
			line := strings.TrimSpace(sc.Text())
			if line == "" {
				continue
			}
			var e HistoryEntry
			if json.Unmarshal([]byte(line), &e) == nil && e.ID != "" {
				all = append(all, e)
			}
		}
		_ = fp.Close()
	}
	slices.SortFunc(all, func(a, b HistoryEntry) int {
		if c := b.CreatedAt.Compare(a.CreatedAt); c != 0 {
			return c
		}
		return cmp.Compare(b.ID, a.ID)
	})
	h.entries = all
}

func (h *historyStore) Subscribe(fn func()) func() {
	if fn == nil {
		return func() {}
	}
	h.subMu.Lock()
	h.nextSub++
	id := h.nextSub
	h.subs[id] = fn
	h.subMu.Unlock()
	return func() {
		h.subMu.Lock()
		delete(h.subs, id)
		h.subMu.Unlock()
	}
}

func (h *historyStore) notify() {
	h.subMu.Lock()
	fns := make([]func(), 0, len(h.subs))
	for _, fn := range h.subs {
		fns = append(fns, fn)
	}
	h.subMu.Unlock()
	for _, fn := range fns {
		fn()
	}
}

func (h *historyStore) monthPath(month string) string {
	return filepath.Join(h.dir, month+".jsonl")
}

func (h *historyStore) imagePath(name string) string {
	return filepath.Join(h.dir, "images", name)
}

func (h *historyStore) deleteImageLocked(name string) {
	if !safeHistoryImageName(name) {
		return
	}
	if h.dir == "" {
		delete(h.memImages, name)
		return
	}
	_ = os.Remove(h.imagePath(name))
}

func (h *historyStore) rewriteMonthsLocked(months map[string]bool) error {
	if h.dir == "" || len(months) == 0 {
		return nil
	}
	if err := os.MkdirAll(h.dir, 0o700); err != nil {
		return err
	}
	byMonth := map[string][]HistoryEntry{}
	for _, e := range h.entries {
		m := historyMonthKey(e.CreatedAt)
		if months[m] {
			byMonth[m] = append(byMonth[m], e)
		}
	}
	for m := range months {
		path := h.monthPath(m)
		items := byMonth[m]
		if len(items) == 0 {
			if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
				return err
			}
			continue
		}
		// Write oldest-first inside each month file for clean append compatibility.
		var buf strings.Builder
		for i := len(items) - 1; i >= 0; i-- {
			b, err := json.Marshal(items[i])
			if err != nil {
				continue
			}
			buf.Write(b)
			buf.WriteByte('\n')
		}
		tmp := path + ".tmp"
		if err := os.WriteFile(tmp, []byte(buf.String()), 0o600); err != nil {
			return err
		}
		if err := os.Rename(tmp, path); err != nil {
			return err
		}
	}
	return nil
}

func (h *historyStore) appendLineLocked(e HistoryEntry) error {
	if h.dir == "" {
		return nil
	}
	if err := os.MkdirAll(h.dir, 0o700); err != nil {
		return err
	}
	b, err := json.Marshal(e)
	if err != nil {
		return err
	}
	f, err := os.OpenFile(h.monthPath(historyMonthKey(e.CreatedAt)), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return err
	}
	_, werr := f.Write(append(b, '\n'))
	cerr := f.Close()
	if werr != nil {
		return werr
	}
	return cerr
}

// Append persists one execution entry (unless paused) and applies retention pruning.
func (h *historyStore) Append(entry HistoryEntry, imagePNG []byte, cfg Config) HistoryEntry {
	if cfg.HistoryPaused {
		return entry
	}
	now := time.Now()
	if entry.CreatedAt.IsZero() {
		entry.CreatedAt = now
	}
	if entry.ID == "" {
		seq := historyIDSeq.Add(1)
		entry.ID = fmt.Sprintf("%s-%x", entry.CreatedAt.UTC().Format("20060102T150405.000000000"), seq)
	}
	if entry.InputChars == 0 && entry.InputText != "" {
		entry.InputChars = utf8.RuneCountInString(entry.InputText)
	}
	if entry.OutputChars == 0 && entry.OutputText != "" {
		entry.OutputChars = utf8.RuneCountInString(entry.OutputText)
	}
	if entry.EstInTokens == 0 && entry.InputText != "" {
		entry.EstInTokens = estimateTokens(entry.InputText)
	}
	if entry.EstOutTokens == 0 && entry.OutputText != "" {
		entry.EstOutTokens = estimateTokens(entry.OutputText)
	}
	for i := range entry.Steps {
		st := &entry.Steps[i]
		if st.InputChars == 0 && st.InputText != "" {
			st.InputChars = utf8.RuneCountInString(st.InputText)
		}
		if st.OutputChars == 0 && st.OutputText != "" {
			st.OutputChars = utf8.RuneCountInString(st.OutputText)
		}
		if st.EstInTokens == 0 && (st.InputText != "" || st.Prompt != "") {
			st.EstInTokens = estimateTokens(st.Prompt) + estimateTokens(st.InputText)
		}
		if st.EstOutTokens == 0 && st.OutputText != "" {
			st.EstOutTokens = estimateTokens(st.OutputText)
		}
	}

	h.mu.Lock()
	if cfg.HistorySaveScreenshots && len(imagePNG) > 0 {
		imgName := entry.ID + ".png"
		if h.dir == "" {
			h.memImages[imgName] = append([]byte(nil), imagePNG...)
			entry.ImageFile = imgName
		} else if err := os.MkdirAll(filepath.Join(h.dir, "images"), 0o700); err == nil {
			if err := os.WriteFile(h.imagePath(imgName), imagePNG, 0o600); err == nil {
				entry.ImageFile = imgName
			}
		}
	}
	stored := copyHistoryEntry(entry)
	h.entries = append([]HistoryEntry{stored}, h.entries...)
	_ = h.appendLineLocked(stored)
	h.pruneLocked(cfg, now)
	h.mu.Unlock()

	h.notify()
	return copyHistoryEntry(stored)
}

func (h *historyStore) pruneLocked(cfg Config, now time.Time) bool {
	hs := cfg.HistorySettings()
	var cutoff time.Time
	if hs.RetentionDays > 0 {
		cutoff = now.AddDate(0, 0, -hs.RetentionDays)
	}
	kept := make([]HistoryEntry, 0, len(h.entries))
	dirtyMonths := map[string]bool{}
	removed := false
	for _, e := range h.entries {
		expired := !cutoff.IsZero() && e.CreatedAt.Before(cutoff)
		overflow := hs.MaxEntries > 0 && len(kept) >= hs.MaxEntries
		if expired || overflow {
			removed = true
			dirtyMonths[historyMonthKey(e.CreatedAt)] = true
			h.deleteImageLocked(e.ImageFile)
			continue
		}
		kept = append(kept, e)
	}
	if removed {
		h.entries = kept
		_ = h.rewriteMonthsLocked(dirtyMonths)
	}
	return removed
}

func (h *historyStore) Prune(cfg Config) error {
	h.mu.Lock()
	changed := h.pruneLocked(cfg, time.Now())
	h.mu.Unlock()
	if changed {
		h.notify()
	}
	return nil
}

func matchesHistoryFilter(e HistoryEntry, filter string) bool {
	switch strings.TrimSpace(filter) {
	case "", "all":
		return true
	case "starred":
		return e.Starred
	case "translate_rewrite":
		return e.Kind == HistoryKindTranslate || e.Kind == HistoryKindRewrite
	case "ocr":
		return e.Kind == HistoryKindOCR
	case "flow":
		return e.Kind == HistoryKindFlow
	case "system_external":
		return e.Kind == HistoryKindSystem || e.Kind == HistoryKindExternal
	default:
		return true
	}
}

func matchesHistoryText(e HistoryEntry, lowerQ string) bool {
	if lowerQ == "" {
		return true
	}
	for _, s := range []string{
		e.Title, e.InputText, e.OutputText, e.Source.AppName, e.Source.AppID,
		e.ProviderName, e.Model, e.FlowID, e.TargetLang, e.ErrText,
	} {
		if s != "" && strings.Contains(strings.ToLower(s), lowerQ) {
			return true
		}
	}
	return false
}

func (h *historyStore) Query(q HistoryQuery) []HistoryEntry {
	h.mu.RLock()
	defer h.mu.RUnlock()
	lowerQ := strings.ToLower(strings.TrimSpace(q.Text))
	var out []HistoryEntry
	for _, e := range h.entries {
		if !matchesHistoryFilter(e, q.Filter) {
			continue
		}
		if q.AppID != "" && !strings.EqualFold(e.Source.AppID, q.AppID) {
			continue
		}
		if q.AppName != "" && !strings.EqualFold(e.Source.AppName, q.AppName) {
			continue
		}
		if !matchesHistoryText(e, lowerQ) {
			continue
		}
		out = append(out, copyHistoryEntry(e))
		if q.Limit > 0 && len(out) >= q.Limit {
			break
		}
	}
	return out
}

func (h *historyStore) Get(id string) (HistoryEntry, bool) {
	h.mu.RLock()
	defer h.mu.RUnlock()
	for _, e := range h.entries {
		if e.ID == id {
			return copyHistoryEntry(e), true
		}
	}
	return HistoryEntry{}, false
}

func (h *historyStore) SetStarred(id string, starred bool) error {
	h.mu.Lock()
	idx := slices.IndexFunc(h.entries, func(e HistoryEntry) bool { return e.ID == id })
	if idx < 0 {
		h.mu.Unlock()
		return errors.New("历史记录不存在")
	}
	h.entries[idx].Starred = starred
	month := historyMonthKey(h.entries[idx].CreatedAt)
	err := h.rewriteMonthsLocked(map[string]bool{month: true})
	h.mu.Unlock()
	h.notify()
	return err
}

func (h *historyStore) Delete(id string) error {
	h.mu.Lock()
	idx := slices.IndexFunc(h.entries, func(e HistoryEntry) bool { return e.ID == id })
	if idx < 0 {
		h.mu.Unlock()
		return nil
	}
	e := h.entries[idx]
	h.entries = slices.Delete(h.entries, idx, idx+1)
	h.deleteImageLocked(e.ImageFile)
	month := historyMonthKey(e.CreatedAt)
	err := h.rewriteMonthsLocked(map[string]bool{month: true})
	h.mu.Unlock()
	h.notify()
	return err
}

func (h *historyStore) Clear(filter string) error {
	h.mu.Lock()
	dirtyMonths := map[string]bool{}
	kept := make([]HistoryEntry, 0, len(h.entries))
	removed := false
	for _, e := range h.entries {
		if matchesHistoryFilter(e, filter) {
			removed = true
			dirtyMonths[historyMonthKey(e.CreatedAt)] = true
			h.deleteImageLocked(e.ImageFile)
			continue
		}
		kept = append(kept, e)
	}
	var err error
	if removed {
		h.entries = kept
		err = h.rewriteMonthsLocked(dirtyMonths)
	}
	h.mu.Unlock()
	if removed {
		h.notify()
	}
	return err
}

func (h *historyStore) ReadImage(id string) ([]byte, error) {
	h.mu.RLock()
	idx := slices.IndexFunc(h.entries, func(e HistoryEntry) bool { return e.ID == id })
	if idx < 0 {
		h.mu.RUnlock()
		return nil, fs.ErrNotExist
	}
	imgName := h.entries[idx].ImageFile
	if !safeHistoryImageName(imgName) {
		h.mu.RUnlock()
		return nil, fs.ErrNotExist
	}
	if h.dir == "" {
		raw, ok := h.memImages[imgName]
		h.mu.RUnlock()
		if !ok {
			return nil, fs.ErrNotExist
		}
		return append([]byte(nil), raw...), nil
	}
	path := h.imagePath(imgName)
	h.mu.RUnlock()
	return os.ReadFile(path)
}

func (h *historyStore) Stats(now time.Time) HistoryStats {
	h.mu.RLock()
	defer h.mu.RUnlock()
	localNow := now.Local()
	todayStart := time.Date(localNow.Year(), localNow.Month(), localNow.Day(), 0, 0, 0, 0, localNow.Location())
	weekStart := todayStart.AddDate(0, 0, -6)

	daily := make([]HistoryDayBucket, 7)
	dayIdx := make(map[string]int, 7)
	for i := range 7 {
		d := weekStart.AddDate(0, 0, i)
		key := d.Format("2006-01-02")
		daily[i] = HistoryDayBucket{
			Date:    key,
			Weekday: d.Weekday(),
			IsToday: i == 6,
		}
		dayIdx[key] = i
	}

	st := HistoryStats{
		TotalAll: len(h.entries),
		Daily:    daily,
	}

	type modelKey struct{ provider, model string }
	modelCounts := map[modelKey]int{}
	var sumElapsed int64
	var counted7d int
	var okCount7d int

	for _, e := range h.entries {
		if e.Starred {
			st.StarredCount++
		}
		lt := e.CreatedAt.Local()
		if !lt.Before(weekStart) {
			st.Total7d++
			if idx, ok := dayIdx[lt.Format("2006-01-02")]; ok {
				st.Daily[idx].Count++
				if idx == 6 {
					st.TodayCount++
				}
			}
			counted7d++
			sumElapsed += e.ElapsedMs
			if e.Status == HistoryStatusOK || e.Status == HistoryStatusPartial {
				okCount7d++
			}
			if e.Model != "" {
				modelCounts[modelKey{e.ProviderName, e.Model}]++
			}
		}
	}

	// Fall back to all-time performance/model stats if nothing in the last 7 days.
	if counted7d == 0 && len(h.entries) > 0 {
		for _, e := range h.entries {
			counted7d++
			sumElapsed += e.ElapsedMs
			if e.Status == HistoryStatusOK || e.Status == HistoryStatusPartial {
				okCount7d++
			}
			if e.Model != "" {
				modelCounts[modelKey{e.ProviderName, e.Model}]++
			}
		}
	}

	if counted7d > 0 {
		st.AvgElapsedMs = sumElapsed / int64(counted7d)
		st.SuccessRate = float64(okCount7d) * 100 / float64(counted7d)
	}

	if len(modelCounts) > 0 {
		type kv struct {
			k modelKey
			n int
		}
		totalModelCalls := 0
		var ranked []kv
		for k, n := range modelCounts {
			ranked = append(ranked, kv{k, n})
			totalModelCalls += n
		}
		slices.SortFunc(ranked, func(a, b kv) int {
			if c := cmp.Compare(b.n, a.n); c != 0 {
				return c
			}
			return cmp.Compare(a.k.model, b.k.model)
		})
		limit := min(len(ranked), 3)
		shownCount := 0
		for i := range limit {
			r := ranked[i]
			shownCount += r.n
			pct := (r.n*100 + totalModelCalls/2) / totalModelCalls
			st.Models = append(st.Models, HistoryModelShare{
				ProviderName: r.k.provider,
				Model:        r.k.model,
				Count:        r.n,
				Percent:      pct,
			})
		}
		if rem := totalModelCalls - shownCount; rem > 0 {
			pct := (rem*100 + totalModelCalls/2) / totalModelCalls
			st.Models = append(st.Models, HistoryModelShare{
				Model:   "",
				Count:   rem,
				Percent: pct,
			})
		}
	}
	return st
}

// ExportHistoryMarkdown formats entries into a clean Markdown document suitable
// for academic research notes (Obsidian, Notion, etc.).
func ExportHistoryMarkdown(entries []HistoryEntry) string {
	var b strings.Builder
	b.WriteString("# Myaoi History Export\n\n")
	if len(entries) == 0 {
		b.WriteString("_No entries._\n")
		return b.String()
	}
	for i, e := range entries {
		if i > 0 {
			b.WriteString("\n---\n\n")
		}
		title := strings.TrimSpace(e.Title)
		if title == "" {
			title = string(e.Kind)
		}
		fmt.Fprintf(&b, "## %s\n\n", title)
		var meta []string
		if !e.CreatedAt.IsZero() {
			meta = append(meta, e.CreatedAt.Local().Format("2006-01-02 15:04:05"))
		}
		if e.Source.AppName != "" {
			meta = append(meta, e.Source.AppName)
		}
		if e.ProviderName != "" && e.Model != "" {
			meta = append(meta, e.ProviderName+" · "+e.Model)
		} else if e.Model != "" {
			meta = append(meta, e.Model)
		}
		if e.ElapsedMs > 0 {
			meta = append(meta, fmt.Sprintf("%.2fs", float64(e.ElapsedMs)/1000))
		}
		if e.Starred {
			meta = append(meta, "★")
		}
		if len(meta) > 0 {
			fmt.Fprintf(&b, "- %s\n\n", strings.Join(meta, " | "))
		}
		if strings.TrimSpace(e.InputText) != "" {
			b.WriteString("### Source\n\n")
			b.WriteString(strings.TrimSpace(e.InputText))
			b.WriteString("\n\n")
		}
		branches := finalStageHistoryBranches(e.Steps)
		if len(branches) > 1 {
			for _, br := range branches {
				name := br.StepName
				if name == "" {
					name = br.StepID
				}
				fmt.Fprintf(&b, "### %s\n\n", name)
				if br.ErrText != "" {
					fmt.Fprintf(&b, "> Error: %s\n\n", br.ErrText)
				} else {
					b.WriteString(strings.TrimSpace(br.OutputText))
					b.WriteString("\n\n")
				}
			}
		} else if strings.TrimSpace(e.OutputText) != "" {
			b.WriteString("### Result\n\n")
			b.WriteString(strings.TrimSpace(e.OutputText))
			b.WriteString("\n\n")
		} else if e.ErrText != "" {
			fmt.Fprintf(&b, "> Error: %s\n\n", e.ErrText)
		}
	}
	return b.String()
}

func finalStageHistoryBranches(steps []HistoryStep) []HistoryStep {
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
	var out []HistoryStep
	for _, st := range steps {
		if st.StageIndex == maxStage {
			out = append(out, st)
		}
	}
	return out
}
