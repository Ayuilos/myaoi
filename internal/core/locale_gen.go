package core

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"strings"
	"sync"
	"time"
)

// LocaleEntry is one source message to translate into a UI language pack.
type LocaleEntry struct {
	Key          string
	Source       string
	Description  string
	Placeholders []string
}

// LocaleGenProgress reports incremental batch progress during AI locale pack generation.
type LocaleGenProgress struct {
	Batch        int
	TotalBatches int
	DoneKeys     int
	TotalKeys    int
	Messages     map[string]string
}

// LocaleGenRequest configures AI generation of a dynamic UI language pack.
type LocaleGenRequest struct {
	TargetTag  string
	TargetName string
	Entries    []LocaleEntry
	Existing   map[string]string
	ProviderID string
}

// LocaleGenResult is the validated set of translated messages produced by AI.
type LocaleGenResult struct {
	Messages        map[string]string
	TranslatedCount int
	SkippedCount    int
	ProviderID      string
	Model           string
}

const (
	localeBatchSize      = 35
	localeMaxConcurrency = 2
)

// GenerateLocalePack translates UI source entries into a target language in
// validated batches. Existing valid translations are preserved so callers can
// perform incremental updates when new keys are added in later app versions.
func (c *Core) GenerateLocalePack(ctx context.Context, req LocaleGenRequest, onProgress func(LocaleGenProgress)) (LocaleGenResult, error) {
	tag := strings.TrimSpace(req.TargetTag)
	if tag == "" {
		return LocaleGenResult{}, errors.New("目标语言标识不能为空")
	}
	if len(req.Entries) == 0 {
		return LocaleGenResult{}, errors.New("没有可翻译的界面词条")
	}
	targetName := strings.TrimSpace(req.TargetName)
	if targetName == "" {
		targetName = tag
	}

	cfg := c.store.Snapshot().Config
	var p Provider
	var ok bool
	if id := strings.TrimSpace(req.ProviderID); id != "" {
		p, ok = cfg.ProviderExact(id)
	} else if tp, tok := cfg.SceneProvider("template"); tok && strings.TrimSpace(tp.Model) != "" && c.store.authState(tp) != "none" {
		p, ok = tp, true
	} else {
		p, ok = cfg.SceneProvider("text")
	}
	if !ok {
		return LocaleGenResult{}, ErrNoProvider
	}

	out := make(map[string]string, len(req.Entries))
	pending := make([]LocaleEntry, 0, len(req.Entries))
	for _, e := range req.Entries {
		if e.Key == "" || e.Source == "" {
			continue
		}
		if existing, has := req.Existing[e.Key]; has && validLocaleTranslation(e, existing) {
			out[e.Key] = existing
			continue
		}
		pending = append(pending, e)
	}

	res := LocaleGenResult{
		Messages:   out,
		ProviderID: p.ID,
		Model:      p.Model,
	}
	if len(pending) == 0 {
		return res, nil
	}

	totalKeys := len(pending)
	totalBatches := (totalKeys + localeBatchSize - 1) / localeBatchSize
	system := localeGenSystemPrompt(tag, targetName)
	runStart := time.Now()
	batchSteps := make([]HistoryStep, totalBatches)
	batchRecorded := make([]bool, totalBatches)

	runCtx, cancelRun := context.WithCancel(ctx)
	defer cancelRun()

	jobs := make(chan int, totalBatches)
	for i := range totalBatches {
		jobs <- i
	}
	close(jobs)

	var (
		mu          sync.Mutex
		progressMu  sync.Mutex
		doneBatches int
		doneKeys    int
		firstErr    error
	)

	workers := min(localeMaxConcurrency, totalBatches)
	var wg sync.WaitGroup
	wg.Add(workers)
	for range workers {
		go func() {
			defer wg.Done()
			for batchIdx := range jobs {
				if runCtx.Err() != nil {
					return
				}
				start := batchIdx * localeBatchSize
				end := min(start+localeBatchSize, totalKeys)
				batch := pending[start:end]

				userPrompt, err := buildLocaleBatchPrompt(batch)
				if err != nil {
					mu.Lock()
					if firstErr == nil {
						firstErr = err
					}
					mu.Unlock()
					cancelRun()
					return
				}

				batchStart := time.Now()
				parsed, runRes, err := c.runLocaleBatch(runCtx, p, system, userPrompt)
				batchElapsed := time.Since(batchStart)
				if err != nil {
					mu.Lock()
					batchSteps[batchIdx] = HistoryStep{
						StageIndex:   0,
						StepID:       fmt.Sprintf("batch_%d", batchIdx+1),
						StepName:     fmt.Sprintf("批次 %d/%d (%d 条)", batchIdx+1, totalBatches, len(batch)),
						Block:        "locale_batch",
						ProviderID:   p.ID,
						ProviderName: p.Name,
						Model:        p.Model,
						StartMs:      batchStart.Sub(runStart).Milliseconds(),
						ElapsedMs:    batchElapsed.Milliseconds(),
						Status:       "error",
						Prompt:       system,
						InputChars:   len([]rune(userPrompt)),
						OutputChars:  len([]rune(runRes.Text)),
						ErrText:      err.Error(),
					}
					batchRecorded[batchIdx] = true
					if firstErr == nil {
						if ctxErr := ctx.Err(); ctxErr != nil {
							firstErr = ctxErr
						} else {
							firstErr = err
						}
					}
					mu.Unlock()
					cancelRun()
					return
				}

				mu.Lock()
				batchSteps[batchIdx] = HistoryStep{
					StageIndex:   0,
					StepID:       fmt.Sprintf("batch_%d", batchIdx+1),
					StepName:     fmt.Sprintf("批次 %d/%d (%d 条)", batchIdx+1, totalBatches, len(batch)),
					Block:        "locale_batch",
					ProviderID:   p.ID,
					ProviderName: p.Name,
					Model:        p.Model,
					StartMs:      batchStart.Sub(runStart).Milliseconds(),
					ElapsedMs:    batchElapsed.Milliseconds(),
					Status:       "ok",
					Prompt:       system,
					InputChars:   len([]rune(userPrompt)),
					OutputChars:  len([]rune(runRes.Text)),
					OutputText:   fmt.Sprintf("已翻译 %d 条词条", len(batch)),
				}
				batchRecorded[batchIdx] = true
				if runRes.ProviderID != "" {
					res.ProviderID = runRes.ProviderID
				}
				for _, entry := range batch {
					val, ok := parsed[entry.Key]
					if !ok || !validLocaleTranslation(entry, val) {
						res.SkippedCount++
						continue
					}
					out[entry.Key] = val
					res.TranslatedCount++
				}
				doneBatches++
				doneKeys += len(batch)
				mu.Unlock()

				if onProgress != nil {
					progressMu.Lock()
					mu.Lock()
					pr := LocaleGenProgress{
						Batch:        doneBatches,
						TotalBatches: totalBatches,
						DoneKeys:     doneKeys,
						TotalKeys:    totalKeys,
						Messages:     maps.Clone(out),
					}
					mu.Unlock()
					onProgress(pr)
					progressMu.Unlock()
				}
			}
		}()
	}
	wg.Wait()

	var finalErr error
	if firstErr != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			finalErr = ctxErr
		} else {
			finalErr = firstErr
		}
	} else if ctxErr := ctx.Err(); ctxErr != nil {
		finalErr = ctxErr
	}

	if c.history != nil && !cfg.HistoryPaused {
		steps := make([]HistoryStep, 0, totalBatches)
		for i, ok := range batchRecorded {
			if ok {
				steps = append(steps, batchSteps[i])
			}
		}
		status := HistoryStatusOK
		errText := ""
		if finalErr != nil {
			errText = finalErr.Error()
			if errors.Is(finalErr, context.Canceled) {
				status = HistoryStatusCanceled
			} else if res.TranslatedCount > 0 {
				status = HistoryStatusPartial
			} else {
				status = HistoryStatusError
			}
		}
		c.history.Append(HistoryEntry{
			Kind:         HistoryKindSystem,
			Status:       status,
			Title:        fmt.Sprintf("AI 界面本地化 · %s (%s)", targetName, tag),
			TargetLang:   targetName,
			Source:       SourceContext{AppName: "系统后台", Origin: "system"},
			ProviderID:   p.ID,
			ProviderName: p.Name,
			Model:        p.Model,
			ElapsedMs:    time.Since(runStart).Milliseconds(),
			InputText:    fmt.Sprintf("%s (%s) · %d 条待翻译词条（%d 批次 · %d 路并发）", targetName, tag, totalKeys, totalBatches, workers),
			OutputText:   fmt.Sprintf("已翻译 %d 条，跳过 %d 条", res.TranslatedCount, res.SkippedCount),
			ErrText:      errText,
			Steps:        steps,
		}, nil, cfg)
	}

	if finalErr != nil {
		return res, finalErr
	}
	return res, nil
}

func (c *Core) runLocaleBatch(ctx context.Context, p Provider, system, userPrompt string) (map[string]string, RunResult, error) {
	var lastErr error
	var lastRes RunResult
	for attempt := range 2 {
		if err := ctx.Err(); err != nil {
			return nil, lastRes, err
		}
		prompt := userPrompt
		if attempt > 0 {
			prompt += "\n\nIMPORTANT: Your previous response was not valid JSON. Return ONLY a raw JSON object mapping each key to its translated string, with no markdown fences or extra text."
		}
		res, err := c.engine.runWithProviderOpts(ctx, p, "", system, prompt, nil, "locale-gen", true, nil, nil)
		lastRes = res
		if err != nil {
			return nil, res, err
		}
		parsed, err := parseLocaleBatchJSON(res.Text)
		if err == nil {
			return parsed, res, nil
		}
		lastErr = err
	}
	return nil, lastRes, lastErr
}

func localeGenSystemPrompt(tag, targetName string) string {
	return fmt.Sprintf(
		"You are localizing the desktop AI translation app \"Myaoi\" into %s (BCP 47 locale tag: %s).\n"+
			"You will receive a JSON array of UI string entries, each with \"key\", \"source\" (English), optional \"description\", and optional \"placeholders\".\n"+
			"Rules:\n"+
			"1. Output ONLY a valid JSON object mapping each \"key\" to its translated string in %s. No Markdown fences, no commentary.\n"+
			"2. Preserve every {placeholder} token name verbatim (e.g. {count}, {name}, {app}) and preserve any ICU MessageFormat syntax (plural/select) accurately for %s.\n"+
			"3. Keep labels, buttons, tabs and hints concise and natural for a native macOS/Windows/Linux desktop app.\n"+
			"4. Keep keyboard symbols (⌘, ⌥, ⇧, ↵, Esc, Tab), technical identifiers (API Key, HTTP, URL, MCP, CLI, OCR, WorkBuddy, OpenRouter, DeepSeek, OpenAI, Anthropic, Gemini, Danger Zone), and the brand name \"Myaoi\" (unless Chinese) natural and intact.",
		targetName, tag, targetName, targetName,
	)
}

type localeBatchItem struct {
	Key          string   `json:"key"`
	Source       string   `json:"source"`
	Description  string   `json:"description,omitempty"`
	Placeholders []string `json:"placeholders,omitempty"`
}

func buildLocaleBatchPrompt(batch []LocaleEntry) (string, error) {
	items := make([]localeBatchItem, len(batch))
	for i, e := range batch {
		items[i] = localeBatchItem{
			Key:          e.Key,
			Source:       e.Source,
			Description:  e.Description,
			Placeholders: e.Placeholders,
		}
	}
	data, err := json.Marshal(items)
	if err != nil {
		return "", err
	}
	return string(data), nil
}

func parseLocaleBatchJSON(reply string) (map[string]string, error) {
	s := strings.TrimSpace(reply)
	if strings.HasPrefix(s, "```") {
		if nl := strings.IndexByte(s, '\n'); nl >= 0 {
			s = s[nl+1:]
		}
		s = strings.TrimSuffix(strings.TrimSpace(s), "```")
	}
	if i, j := strings.IndexByte(s, '{'), strings.LastIndexByte(s, '}'); i >= 0 && j > i {
		s = s[i : j+1]
	}
	var raw map[string]any
	if err := json.Unmarshal([]byte(s), &raw); err != nil {
		return nil, fmt.Errorf("AI 返回的语言包 JSON 无法解析：%w", err)
	}
	out := make(map[string]string, len(raw))
	for k, v := range raw {
		if str, ok := v.(string); ok {
			out[k] = strings.TrimSpace(str)
		}
	}
	return out, nil
}

// validLocaleTranslation verifies a translated string is non-empty, has
// balanced ICU braces, and preserves all source placeholder names.
func validLocaleTranslation(entry LocaleEntry, translated string) bool {
	translated = strings.TrimSpace(translated)
	if translated == "" {
		return false
	}
	if !balancedICUBraces(translated) {
		return false
	}
	for _, ph := range entry.Placeholders {
		if ph == "" {
			continue
		}
		if !strings.Contains(translated, "{"+ph+"}") && !strings.Contains(translated, "{"+ph+",") {
			return false
		}
	}
	return true
}

func balancedICUBraces(s string) bool {
	depth := 0
	inQuote := false
	for i := 0; i < len(s); i++ {
		ch := s[i]
		if ch == '\'' {
			if i+1 < len(s) && s[i+1] == '\'' {
				i++
				continue
			}
			if inQuote {
				inQuote = false
				continue
			}
			if i+1 < len(s) && (s[i+1] == '{' || s[i+1] == '}' || s[i+1] == '#') {
				inQuote = true
				continue
			}
			continue
		}
		if inQuote {
			continue
		}
		switch ch {
		case '{':
			depth++
		case '}':
			depth--
			if depth < 0 {
				return false
			}
		}
	}
	return depth == 0
}
