package core

import (
	"bufio"
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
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
	StageIndex      int    `json:"stageIndex"`
	StepID          string `json:"stepID"`
	StepName        string `json:"stepName"`
	Block           string `json:"block"`
	ProviderID      string `json:"providerID,omitempty"`
	ProviderName    string `json:"providerName,omitempty"`
	Model           string `json:"model,omitempty"`
	StartMs         int64  `json:"startMs"`
	ElapsedMs       int64  `json:"elapsedMs"`
	Status          string `json:"status"` // "ok" | "error" | "skipped"
	InputText       string `json:"inputText,omitempty"`
	Prompt          string `json:"prompt,omitempty"`
	OutputText      string `json:"outputText,omitempty"`
	ErrText         string `json:"errText,omitempty"`
	InputChars      int    `json:"inputChars,omitempty"`
	OutputChars     int    `json:"outputChars,omitempty"`
	EstInTokens     int    `json:"estInTokens,omitempty"`
	EstOutTokens    int    `json:"estOutTokens,omitempty"`
	MaskedCount     int    `json:"maskedCount,omitempty"`
	RedactedRequest string `json:"redactedRequest,omitempty"`
	SentImageToAI   bool   `json:"sentImageToAI,omitempty"`
}

// HistoryEntry is one persisted AI or pipeline execution record.
type HistoryEntry struct {
	ID            string            `json:"id"`
	CreatedAt     time.Time         `json:"createdAt"`
	Kind          HistoryKind       `json:"kind"`
	Status        HistoryStatus     `json:"status"`
	Title         string            `json:"title"`
	FlowID        string            `json:"flowID,omitempty"`
	TargetLang    string            `json:"targetLang,omitempty"`
	Source        SourceContext     `json:"source"`
	ProviderID    string            `json:"providerID,omitempty"`
	ProviderName  string            `json:"providerName,omitempty"`
	Model         string            `json:"model,omitempty"`
	ElapsedMs     int64             `json:"elapsedMs"`
	InputText     string            `json:"inputText"`
	OutputText    string            `json:"outputText"`
	ErrText       string            `json:"errText,omitempty"`
	InputChars    int               `json:"inputChars"`
	OutputChars   int               `json:"outputChars"`
	EstInTokens   int               `json:"estInTokens"`
	EstOutTokens  int               `json:"estOutTokens"`
	Starred       bool              `json:"starred,omitempty"`
	ImageFile     string            `json:"imageFile,omitempty"`
	MaskedCount   int               `json:"maskedCount,omitempty"`
	MaskedKinds   map[string]int    `json:"maskedKinds,omitempty"`
	SentImageToAI bool              `json:"sentImageToAI,omitempty"`
	MaskedItems   []PrivacyMaskItem `json:"-"`
	Steps         []HistoryStep     `json:"steps,omitempty"`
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
	TotalAll      int
	Total7d       int
	TodayCount    int
	StarredCount  int
	MaskedCount7d int
	AvgElapsedMs  int64
	SuccessRate   float64
	Daily         []HistoryDayBucket
	Models        []HistoryModelShare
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
	if len(e.MaskedKinds) > 0 {
		km := make(map[string]int, len(e.MaskedKinds))
		for k, v := range e.MaskedKinds {
			km[k] = v
		}
		e.MaskedKinds = km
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

const (
	maxHistoryFieldBytes        = 256 * 1024
	maxHistoryStepFieldBytes    = 64 * 1024
	maxHistoryStepDupInputBytes = 4 * 1024
)

var (
	reHistAuthHeader = regexp.MustCompile(`(?i)((?:authorization|proxy-authorization)\s*:\s*(?:bearer|basic|token|api[-_]?key)\s+)[^\s"',;]+`)
	reHistBearer     = regexp.MustCompile(`(?i)(\bbearer\s+)[A-Za-z0-9._\-~+/]{12,}=*`)
	reHistAPIKeyKV   = regexp.MustCompile(`(?i)((?:x-api-key|api[-_]?key|access[-_]?token)\s*[:=]\s*["']?)[A-Za-z0-9._\-]{12,}`)
	reHistKeyPrefix  = regexp.MustCompile(`\b(?:sk-(?:proj-|ant-|or-v1-|live-|test-)?[A-Za-z0-9_\-]{12,}|gh[pousr]_[A-Za-z0-9_]{20,}|AIza[0-9A-Za-z\-_]{20,}|AKIA[0-9A-Z]{16})\b`)
)

func truncateHistoryText(s string, maxBytes int) string {
	if maxBytes <= 0 || len(s) <= maxBytes {
		return s
	}
	cut := maxBytes
	for cut > 0 && !utf8.RuneStart(s[cut]) {
		cut--
	}
	return s[:cut] + "\n…[truncated]"
}

func redactHistorySecrets(s string, known []string) string {
	if s == "" {
		return ""
	}
	if len(known) > 0 {
		for _, secret := range known {
			if len(secret) >= 8 && strings.Contains(s, secret) {
				s = strings.ReplaceAll(s, secret, "[REDACTED]")
			}
		}
	}
	s = reHistAuthHeader.ReplaceAllString(s, "${1}[REDACTED]")
	s = reHistBearer.ReplaceAllString(s, "${1}[REDACTED]")
	s = reHistAPIKeyKV.ReplaceAllString(s, "${1}[REDACTED]")
	s = reHistKeyPrefix.ReplaceAllString(s, "[REDACTED]")
	if sp := FindWiFiPasswordSpans(s); len(sp) > 0 {
		s = replaceSpansWith(s, sp, "[REDACTED]")
	}
	if sp := FindOTPSecretSpans(s); len(sp) > 0 {
		s = replaceSpansWith(s, sp, "[REDACTED]")
	}
	return s
}

func prepareKnownSecrets(raw []string) []string {
	if len(raw) == 0 {
		return nil
	}
	seen := make(map[string]struct{}, len(raw))
	out := make([]string, 0, len(raw))
	for _, s := range raw {
		s = strings.TrimSpace(s)
		if len(s) < 8 {
			continue
		}
		if _, ok := seen[s]; ok {
			continue
		}
		seen[s] = struct{}{}
		out = append(out, s)
	}
	slices.SortFunc(out, func(a, b string) int {
		if c := cmp.Compare(len(b), len(a)); c != 0 {
			return c
		}
		return cmp.Compare(a, b)
	})
	return out
}

func historyMonthKey(t time.Time) string {
	return t.UTC().Format("2006-01")
}

// historyStore manages thread-safe in-memory and monthly JSONL persistence of
// AI execution history. When dataDir is empty, it runs purely in memory.
type historyStore struct {
	mu               sync.RWMutex
	dir              string // $dataDir/history (empty in memory mode)
	entries          []HistoryEntry
	memImages        map[string][]byte
	entrySourceMonth map[string]string
	dupSourceMonths  map[string][]string
	unreadableMonths map[string]bool
	corruptMonths    map[string]bool
	secretProvider   func() []string

	subMu   sync.Mutex
	nextSub int
	subs    map[int]func()
}

func newHistoryStore(dataDir string) *historyStore {
	hs := &historyStore{
		memImages:        map[string][]byte{},
		entrySourceMonth: map[string]string{},
		dupSourceMonths:  map[string][]string{},
		unreadableMonths: map[string]bool{},
		corruptMonths:    map[string]bool{},
		subs:             map[int]func(){},
	}
	if strings.TrimSpace(dataDir) != "" {
		hs.dir = filepath.Join(dataDir, "history")
		hs.loadDisk()
	}
	return hs
}

func (h *historyStore) setSecretProvider(fn func() []string) {
	h.mu.Lock()
	h.secretProvider = fn
	h.mu.Unlock()
}

func (h *historyStore) loadDisk() {
	files, err := os.ReadDir(h.dir)
	if err != nil {
		return
	}
	slices.SortFunc(files, func(a, b os.DirEntry) int {
		return cmp.Compare(a.Name(), b.Name())
	})
	var all []HistoryEntry
	seenIdx := map[string]int{}
	for _, f := range files {
		if f.IsDir() || !strings.HasSuffix(f.Name(), ".jsonl") {
			continue
		}
		fileMonth := strings.TrimSuffix(f.Name(), ".jsonl")
		fp, err := os.Open(filepath.Join(h.dir, f.Name()))
		if err != nil {
			h.unreadableMonths[fileMonth] = true
			continue
		}
		rd := bufio.NewReaderSize(fp, 64*1024)
		for {
			rawLine, readErr := rd.ReadBytes('\n')
			if len(rawLine) > 0 {
				line := strings.TrimSpace(string(rawLine))
				if line != "" {
					var e HistoryEntry
					if json.Unmarshal([]byte(line), &e) == nil && e.ID != "" {
						if idx, exists := seenIdx[e.ID]; exists {
							e.Starred = e.Starred || all[idx].Starred
							if prevMonth := h.entrySourceMonth[e.ID]; prevMonth != "" && prevMonth != fileMonth {
								h.dupSourceMonths[e.ID] = append(h.dupSourceMonths[e.ID], prevMonth)
							}
							all[idx] = e
						} else {
							seenIdx[e.ID] = len(all)
							all = append(all, e)
						}
						h.entrySourceMonth[e.ID] = fileMonth
					} else {
						h.corruptMonths[fileMonth] = true
					}
				}
			}
			if readErr != nil {
				if !errors.Is(readErr, io.EOF) {
					h.unreadableMonths[fileMonth] = true
				}
				break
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

func (h *historyStore) markEntryMonthsLocked(e HistoryEntry, dirty map[string]bool) {
	dirty[historyMonthKey(e.CreatedAt)] = true
	if src := h.entrySourceMonth[e.ID]; src != "" {
		dirty[src] = true
	}
	for _, dup := range h.dupSourceMonths[e.ID] {
		if dup != "" {
			dirty[dup] = true
		}
	}
}

func (h *historyStore) forgetEntryMonthsLocked(id string) {
	delete(h.entrySourceMonth, id)
	delete(h.dupSourceMonths, id)
}

func (h *historyStore) rewriteMonthsLocked(months map[string]bool) error {
	if h.dir == "" || len(months) == 0 {
		return nil
	}
	for m := range months {
		if h.unreadableMonths[m] {
			return fmt.Errorf("历史月份文件 %s 读取不完整，拒绝覆盖以防数据丢失", m)
		}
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
		if h.corruptMonths[m] {
			bak := path + ".bak"
			if _, err := os.Stat(bak); errors.Is(err, fs.ErrNotExist) {
				if raw, rerr := os.ReadFile(path); rerr == nil {
					_ = os.WriteFile(bak, raw, 0o600)
				}
			}
			delete(h.corruptMonths, m)
		}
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
		for _, item := range items {
			h.entrySourceMonth[item.ID] = m
			delete(h.dupSourceMonths, item.ID)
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

	// Read secretProvider outside h.mu so we never hold h.mu while inspecting secrets.
	h.mu.RLock()
	secretFn := h.secretProvider
	h.mu.RUnlock()
	var knownSecrets []string
	if secretFn != nil {
		knownSecrets = prepareKnownSecrets(secretFn())
	}

	origInput := entry.InputText
	pm := cfg.PrivacyMaskSettings()
	var pmSess *privacyMaskSession
	if pm.Enabled && (pm.Secrets || pm.Personal || len(pm.Words) > 0) {
		pmSess = newPrivacyMaskSession(pm, knownSecrets)
		if len(entry.MaskedItems) > 0 {
			pmSess.Preseed(entry.MaskedItems)
		}
	}
	// Clear transient MaskedItems so raw original values are never retained in memory.
	entry.MaskedItems = nil
	scrub := func(text string, limit int) string {
		if text == "" {
			return ""
		}
		if pmSess != nil {
			text, _ = pmSess.Mask(text)
		}
		return truncateHistoryText(redactHistorySecrets(text, knownSecrets), limit)
	}
	entry.InputText = scrub(entry.InputText, maxHistoryFieldBytes)
	entry.OutputText = scrub(entry.OutputText, maxHistoryFieldBytes)
	entry.ErrText = scrub(entry.ErrText, maxHistoryFieldBytes)
	for i := range entry.Steps {
		st := &entry.Steps[i]
		if st.InputText == origInput && len(st.InputText) > maxHistoryStepDupInputBytes {
			st.InputText = ""
		} else {
			st.InputText = scrub(st.InputText, maxHistoryStepFieldBytes)
		}
		st.Prompt = scrub(st.Prompt, maxHistoryStepFieldBytes)
		st.OutputText = scrub(st.OutputText, maxHistoryStepFieldBytes)
		st.ErrText = scrub(st.ErrText, maxHistoryStepFieldBytes)
		st.RedactedRequest = scrub(st.RedactedRequest, maxHistoryStepFieldBytes)
	}
	if pmSess != nil && pmSess.Count() > 0 {
		if entry.MaskedCount == 0 {
			entry.MaskedCount = pmSess.Count()
		}
		if len(entry.MaskedKinds) == 0 {
			entry.MaskedKinds = pmSess.KindCounts()
		}
	}

	h.mu.Lock()
	if cfg.HistorySaveScreenshots && len(imagePNG) > 0 {
		imgName := entry.ID + ".png"
		if safeHistoryImageName(imgName) {
			if h.dir == "" {
				h.memImages[imgName] = append([]byte(nil), imagePNG...)
				entry.ImageFile = imgName
			} else if err := os.MkdirAll(filepath.Join(h.dir, "images"), 0o700); err == nil {
				if err := os.WriteFile(h.imagePath(imgName), imagePNG, 0o600); err == nil {
					entry.ImageFile = imgName
				}
			}
		}
	}
	stored := copyHistoryEntry(entry)
	h.entries = append([]HistoryEntry{stored}, h.entries...)
	h.entrySourceMonth[stored.ID] = historyMonthKey(stored.CreatedAt)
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
	maxExternal := 0
	if hs.MaxEntries > 0 {
		maxExternal = max(100, hs.MaxEntries/4)
	}
	kept := make([]HistoryEntry, 0, len(h.entries))
	dirtyMonths := map[string]bool{}
	removed := false
	localUnstarred := 0
	extUnstarred := 0
	for _, e := range h.entries {
		// Starred entries are exempt from automatic retention and cap pruning.
		if e.Starred {
			kept = append(kept, e)
			continue
		}
		expired := !cutoff.IsZero() && e.CreatedAt.Before(cutoff)
		overflow := false
		if hs.MaxEntries > 0 {
			if e.Kind == HistoryKindExternal {
				overflow = extUnstarred >= maxExternal
			} else {
				overflow = localUnstarred >= hs.MaxEntries
			}
		}
		if expired || overflow {
			removed = true
			h.markEntryMonthsLocked(e, dirtyMonths)
			h.forgetEntryMonthsLocked(e.ID)
			h.deleteImageLocked(e.ImageFile)
			continue
		}
		if e.Kind == HistoryKindExternal {
			extUnstarred++
		} else {
			localUnstarred++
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

func validHistoryFilter(filter string) bool {
	switch strings.TrimSpace(filter) {
	case "", "all", "starred", "translate_rewrite", "ocr", "flow", "system_external":
		return true
	default:
		return false
	}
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
		return false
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

func resolveProviderName(names map[string]string, id, fallback string) string {
	if len(names) > 0 && id != "" {
		if live := strings.TrimSpace(names[id]); live != "" {
			return live
		}
	}
	return fallback
}

func applyHistoryProviderNames(e *HistoryEntry, names map[string]string) {
	if e == nil || len(names) == 0 {
		return
	}
	e.ProviderName = resolveProviderName(names, e.ProviderID, e.ProviderName)
	for i := range e.Steps {
		e.Steps[i].ProviderName = resolveProviderName(names, e.Steps[i].ProviderID, e.Steps[i].ProviderName)
	}
}

func (h *historyStore) Query(q HistoryQuery) []HistoryEntry {
	return h.QueryWithProviders(q, nil)
}

func (h *historyStore) QueryWithProviders(q HistoryQuery, providerNames map[string]string) []HistoryEntry {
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
		cp := copyHistoryEntry(e)
		applyHistoryProviderNames(&cp, providerNames)
		if !matchesHistoryText(cp, lowerQ) {
			continue
		}
		out = append(out, cp)
		if q.Limit > 0 && len(out) >= q.Limit {
			break
		}
	}
	return out
}

func (h *historyStore) Get(id string) (HistoryEntry, bool) {
	return h.GetWithProviders(id, nil)
}

func (h *historyStore) GetWithProviders(id string, providerNames map[string]string) (HistoryEntry, bool) {
	h.mu.RLock()
	defer h.mu.RUnlock()
	for _, e := range h.entries {
		if e.ID == id {
			cp := copyHistoryEntry(e)
			applyHistoryProviderNames(&cp, providerNames)
			return cp, true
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
	prev := h.entries[idx].Starred
	h.entries[idx].Starred = starred
	dirty := map[string]bool{}
	h.markEntryMonthsLocked(h.entries[idx], dirty)
	err := h.rewriteMonthsLocked(dirty)
	if err != nil {
		h.entries[idx].Starred = prev
		h.mu.Unlock()
		return err
	}
	h.mu.Unlock()
	h.notify()
	return nil
}

func (h *historyStore) Delete(id string) error {
	h.mu.Lock()
	idx := slices.IndexFunc(h.entries, func(e HistoryEntry) bool { return e.ID == id })
	if idx < 0 {
		h.mu.Unlock()
		return nil
	}
	e := h.entries[idx]
	dirty := map[string]bool{}
	h.markEntryMonthsLocked(e, dirty)
	h.entries = slices.Delete(h.entries, idx, idx+1)
	if err := h.rewriteMonthsLocked(dirty); err != nil {
		h.entries = slices.Insert(h.entries, idx, e)
		h.mu.Unlock()
		return err
	}
	h.forgetEntryMonthsLocked(e.ID)
	h.deleteImageLocked(e.ImageFile)
	h.mu.Unlock()
	h.notify()
	return nil
}

func (h *historyStore) Clear(filter string) error {
	if !validHistoryFilter(filter) {
		return fmt.Errorf("无效的历史筛选条件: %q", filter)
	}
	h.mu.Lock()
	dirtyMonths := map[string]bool{}
	kept := make([]HistoryEntry, 0, len(h.entries))
	var removedEntries []HistoryEntry
	for _, e := range h.entries {
		if matchesHistoryFilter(e, filter) {
			removedEntries = append(removedEntries, e)
			h.markEntryMonthsLocked(e, dirtyMonths)
			continue
		}
		kept = append(kept, e)
	}
	if len(removedEntries) == 0 {
		h.mu.Unlock()
		return nil
	}
	prev := h.entries
	h.entries = kept
	if err := h.rewriteMonthsLocked(dirtyMonths); err != nil {
		h.entries = prev
		h.mu.Unlock()
		return err
	}
	for _, e := range removedEntries {
		h.forgetEntryMonthsLocked(e.ID)
		h.deleteImageLocked(e.ImageFile)
	}
	h.mu.Unlock()
	h.notify()
	return nil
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
	return h.StatsWithProviders(now, nil)
}

func (h *historyStore) StatsWithProviders(now time.Time, providerNames map[string]string) HistoryStats {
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
			if e.MaskedCount > 0 {
				st.MaskedCount7d++
			}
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
				provName := resolveProviderName(providerNames, e.ProviderID, e.ProviderName)
				modelCounts[modelKey{provName, e.Model}]++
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
				provName := resolveProviderName(providerNames, e.ProviderID, e.ProviderName)
				modelCounts[modelKey{provName, e.Model}]++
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
