package core

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
)

const (
	// ModelsDevAPIURL is the standardized open-source provider & model catalog.
	ModelsDevAPIURL = "https://models.dev/api.json"
	catalogCacheTTL = 24 * time.Hour
)

// CatalogModel is a normalized model entry from models.dev.
type CatalogModel struct {
	ID          string  `json:"id"`
	Name        string  `json:"name"`
	Family      string  `json:"family,omitempty"`
	ReleaseDate string  `json:"releaseDate,omitempty"`
	Reasoning   bool    `json:"reasoning,omitempty"`
	Vision      bool    `json:"vision,omitempty"`
	OCR         bool    `json:"ocr,omitempty"`
	InputCost   float64 `json:"inputCost,omitempty"`
	OutputCost  float64 `json:"outputCost,omitempty"`
}

// CatalogProvider is a normalized provider entry from models.dev.
type CatalogProvider struct {
	ID     string         `json:"id"`
	Name   string         `json:"name"`
	API    string         `json:"api,omitempty"`
	Doc    string         `json:"doc,omitempty"`
	Models []CatalogModel `json:"models,omitempty"`
}

// CatalogIDForKind maps Myaoi's built-in provider kind to its canonical
// models.dev provider ID.
func CatalogIDForKind(kind string) string {
	switch kind {
	case KindOpenAI:
		return "openai"
	case KindAnthropic:
		return "anthropic"
	case KindGemini:
		return "google"
	case KindDeepseek:
		return "deepseek"
	case KindQwen:
		return "alibaba-cn"
	case KindOpenRouter:
		return "openrouter"
	case KindOllama:
		return "ollama"
	case KindLMStudio:
		return "lmstudio"
	default:
		return ""
	}
}

// canonicalProviderBaseURLs fills in standard OpenAI-compatible base URLs for
// top providers whose models.dev entry omits the optional `api` field.
var canonicalProviderBaseURLs = map[string]string{
	"openai":      "https://api.openai.com/v1",
	"anthropic":   "https://api.anthropic.com/v1",
	"google":      "https://generativelanguage.googleapis.com/v1beta/openai",
	"deepseek":    "https://api.deepseek.com/v1",
	"groq":        "https://api.groq.com/openai/v1",
	"xai":         "https://api.x.ai/v1",
	"mistral":     "https://api.mistral.ai/v1",
	"zhipuai":     "https://open.bigmodel.cn/api/paas/v4",
	"siliconflow": "https://api.siliconflow.cn/v1",
	"togetherai":  "https://api.together.xyz/v1",
	"fireworks":   "https://api.fireworks.ai/inference/v1",
	"perplexity":  "https://api.perplexity.ai",
	"cohere":      "https://api.cohere.ai/compatibility/v1",
	"ollama":      "http://127.0.0.1:11434/v1",
}

// Curated fast everyday translation/OCR model fallbacks used when offline or
// before the first models.dev refresh completes.
var fallbackFastModels = map[string][]string{
	KindDeepseek:   {"deepseek-flash"},
	KindQwen:       {"qwen3.8-flash"},
	KindChatGPT:    {"gpt-5.3-codex", "gpt-5.4", "gpt-5.2"},
	KindOpenAI:     {"gpt-6-luna"},
	KindAnthropic:  {"claude-haiku-5-5"},
	KindGemini:     {"gemini-3.8-flash"},
	KindOpenRouter: {"deepseek/deepseek-v4.1-flash", "google/gemini-3.8-flash", "openai/gpt-6-luna", "anthropic/claude-haiku-5.5"},
}

type catalogCacheFile struct {
	UpdatedAt time.Time                  `json:"updatedAt"`
	Providers map[string]CatalogProvider `json:"providers"`
}

type modelCatalog struct {
	mu        sync.RWMutex
	cachePath string
	url       string
	client    *http.Client
	disabled  bool
	updatedAt time.Time
	providers map[string]CatalogProvider
}

func newModelCatalog(dataDir, url string, client *http.Client, disabled bool) *modelCatalog {
	if url == "" {
		url = ModelsDevAPIURL
	}
	if client == nil {
		client = &http.Client{Timeout: 10 * time.Second}
	}
	mc := &modelCatalog{
		url:       url,
		client:    client,
		disabled:  disabled,
		providers: map[string]CatalogProvider{},
	}
	if dataDir != "" {
		mc.cachePath = filepath.Join(dataDir, "models_catalog.json")
		mc.loadCache()
	}
	return mc
}

func (mc *modelCatalog) loadCache() {
	if mc.cachePath == "" {
		return
	}
	data, err := os.ReadFile(mc.cachePath)
	if err != nil {
		return
	}
	var c catalogCacheFile
	if err := json.Unmarshal(data, &c); err != nil || len(c.Providers) == 0 {
		return
	}
	mc.mu.Lock()
	mc.updatedAt = c.UpdatedAt
	mc.providers = c.Providers
	mc.mu.Unlock()
}

func (mc *modelCatalog) saveCache(updatedAt time.Time, providers map[string]CatalogProvider) {
	if mc.cachePath == "" {
		return
	}
	data, err := json.Marshal(catalogCacheFile{UpdatedAt: updatedAt, Providers: providers})
	if err != nil {
		return
	}
	dir := filepath.Dir(mc.cachePath)
	_ = os.MkdirAll(dir, 0o700)
	f, err := os.CreateTemp(dir, "models_catalog-*.tmp")
	if err != nil {
		return
	}
	tmp := f.Name()
	if _, err := f.Write(data); err != nil {
		_ = f.Close()
		_ = os.Remove(tmp)
		return
	}
	if err := f.Chmod(0o600); err != nil {
		_ = f.Close()
		_ = os.Remove(tmp)
		return
	}
	if err := f.Close(); err != nil {
		_ = os.Remove(tmp)
		return
	}
	if err := os.Rename(tmp, mc.cachePath); err != nil {
		_ = os.Remove(tmp)
	}
}

func isSafeCatalogAPI(raw string) bool {
	u := strings.TrimSpace(raw)
	if u == "" || strings.ContainsAny(u, "{}$") {
		return false
	}
	if ValidateBaseURL(u) != nil {
		return false
	}
	return strings.HasPrefix(strings.ToLower(u), "https://") || IsLoopbackBaseURL(u)
}

func (mc *modelCatalog) Refresh(ctx context.Context) error {
	if mc.disabled {
		return nil
	}
	mc.mu.RLock()
	fresh := len(mc.providers) > 0 && time.Since(mc.updatedAt) < catalogCacheTTL
	mc.mu.RUnlock()
	if fresh {
		return nil
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, mc.url, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", DefaultUserAgent)
	resp, err := mc.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return errors.New("models.dev HTTP " + resp.Status)
	}
	providers, err := parseModelsDevJSON(io.LimitReader(resp.Body, 16<<20))
	if err != nil {
		return err
	}
	now := time.Now()
	mc.mu.Lock()
	mc.updatedAt = now
	mc.providers = providers
	mc.mu.Unlock()
	mc.saveCache(now, providers)
	return nil
}

func parseModelsDevJSON(r io.Reader) (map[string]CatalogProvider, error) {
	var raw map[string]struct {
		ID     string `json:"id"`
		Name   string `json:"name"`
		API    string `json:"api"`
		Doc    string `json:"doc"`
		Models map[string]struct {
			ID          string `json:"id"`
			Name        string `json:"name"`
			Family      string `json:"family"`
			ReleaseDate string `json:"release_date"`
			Reasoning   bool   `json:"reasoning"`
			Modalities  struct {
				Input  []string `json:"input"`
				Output []string `json:"output"`
			} `json:"modalities"`
			Cost struct {
				Input  float64 `json:"input"`
				Output float64 `json:"output"`
			} `json:"cost"`
		} `json:"models"`
	}
	if err := json.NewDecoder(r).Decode(&raw); err != nil {
		return nil, err
	}
	out := make(map[string]CatalogProvider, len(raw))
	for pid, p := range raw {
		id := strings.TrimSpace(p.ID)
		if id == "" {
			id = pid
		}
		api := strings.TrimSpace(p.API)
		if api == "" {
			api = canonicalProviderBaseURLs[id]
		} else if !strings.Contains(api, "/v1") && !strings.Contains(api, "/v4") && !strings.Contains(api, "/openai") && strings.HasPrefix(api, "https://") {
			if c, ok := canonicalProviderBaseURLs[id]; ok {
				api = c
			}
		}
		if !isSafeCatalogAPI(api) {
			api = ""
		}
		models := make([]CatalogModel, 0, len(p.Models))
		for mid, m := range p.Models {
			// Skip non-text-output models (pure embeddings, audio-only, image-gen-only).
			if len(m.Modalities.Output) > 0 && !slices.Contains(m.Modalities.Output, "text") {
				continue
			}
			mID := strings.TrimSpace(m.ID)
			if mID == "" {
				mID = mid
			}
			isOCR := IsDedicatedOCRModel(mID)
			models = append(models, CatalogModel{
				ID:          mID,
				Name:        strings.TrimSpace(m.Name),
				Family:      strings.TrimSpace(m.Family),
				ReleaseDate: strings.TrimSpace(m.ReleaseDate),
				Reasoning:   m.Reasoning,
				Vision:      slices.Contains(m.Modalities.Input, "image") || isOCR,
				OCR:         isOCR,
				InputCost:   m.Cost.Input,
				OutputCost:  m.Cost.Output,
			})
		}
		slices.SortFunc(models, func(a, b CatalogModel) int {
			if a.ReleaseDate != b.ReleaseDate {
				return strings.Compare(b.ReleaseDate, a.ReleaseDate)
			}
			return strings.Compare(a.ID, b.ID)
		})
		name := strings.TrimSpace(p.Name)
		if name == "" {
			name = id
		}
		out[id] = CatalogProvider{
			ID:     id,
			Name:   name,
			API:    api,
			Doc:    strings.TrimSpace(p.Doc),
			Models: models,
		}
	}
	return out, nil
}

// SearchProviders returns catalog providers that have a usable OpenAI-compatible
// API URL, filtered by query (empty query returns popular providers first).
func (mc *modelCatalog) SearchProviders(query string, limit int) []CatalogProvider {
	if limit <= 0 {
		limit = 12
	}
	q := strings.ToLower(strings.TrimSpace(query))
	mc.mu.RLock()
	defer mc.mu.RUnlock()

	type scored struct {
		p     CatalogProvider
		score int
	}
	popularOrder := []string{"groq", "mistral", "xai", "moonshotai", "zhipuai", "siliconflow", "togetherai", "fireworks", "perplexity", "cohere", "ollama"}
	var hits []scored
	for _, p := range mc.providers {
		if !isSafeCatalogAPI(p.API) || len(p.Models) == 0 {
			continue
		}
		if q == "" {
			idx := slices.Index(popularOrder, p.ID)
			if idx < 0 {
				continue
			}
			hits = append(hits, scored{p: p, score: idx})
			continue
		}
		lid := strings.ToLower(p.ID)
		lname := strings.ToLower(p.Name)
		switch {
		case lid == q || lname == q:
			hits = append(hits, scored{p: p, score: 0})
		case strings.HasPrefix(lid, q) || strings.HasPrefix(lname, q):
			hits = append(hits, scored{p: p, score: 1})
		case strings.Contains(lid, q) || strings.Contains(lname, q):
			hits = append(hits, scored{p: p, score: 2})
		}
	}
	slices.SortFunc(hits, func(a, b scored) int {
		if a.score != b.score {
			return a.score - b.score
		}
		return strings.Compare(strings.ToLower(a.p.Name), strings.ToLower(b.p.Name))
	})
	if len(hits) > limit {
		hits = hits[:limit]
	}
	out := make([]CatalogProvider, len(hits))
	for i, h := range hits {
		out[i] = h.p
	}
	return out
}

// RecommendedFastModels picks fast everyday translation/OCR model ID(s).
// Single-vendor providers return a single fast model; OpenRouter returns fast
// models across the 4 major labs.
func (mc *modelCatalog) RecommendedFastModels(kind, catalogID string) []string {
	if IsLocalKind(kind) {
		return nil
	}
	if kind == KindOpenRouter || catalogID == "openrouter" {
		return append([]string(nil), fallbackFastModels[KindOpenRouter]...)
	}
	cid := strings.TrimSpace(catalogID)
	if cid == "" {
		cid = CatalogIDForKind(kind)
	}
	if cid != "" {
		mc.mu.RLock()
		cp, ok := mc.providers[cid]
		mc.mu.RUnlock()
		if ok && len(cp.Models) > 0 {
			models := cp.Models
			if catalogID == "" || catalogID == CatalogIDForKind(kind) {
				models = filterFirstPartyModels(kind, models)
			}
			if pick := pickFastModelFromCatalog(models); pick != "" {
				return []string{pick}
			}
		}
	}
	if fb, ok := fallbackFastModels[kind]; ok {
		return append([]string(nil), fb...)
	}
	return nil
}

func modelTokens(id string) []string {
	return strings.FieldsFunc(strings.ToLower(id), func(r rune) bool {
		return r == '-' || r == '_' || r == '/' || r == '.' || r == ':' || r == ' '
	})
}

func hasAnyModelToken(tokens, targets []string) bool {
	for _, tok := range tokens {
		if slices.Contains(targets, tok) {
			return true
		}
	}
	return false
}

func filterFirstPartyModels(kind string, models []CatalogModel) []CatalogModel {
	var prefixes []string
	switch kind {
	case KindQwen:
		prefixes = []string{"qwen"}
	case KindDeepseek:
		prefixes = []string{"deepseek"}
	case KindAnthropic:
		prefixes = []string{"claude"}
	case KindGemini:
		prefixes = []string{"gemini"}
	case KindOpenAI:
		prefixes = []string{"gpt", "o1", "o3", "o4"}
	default:
		return models
	}
	var matched []CatalogModel
	for _, m := range models {
		lid := strings.ToLower(strings.TrimSpace(m.ID))
		for _, p := range prefixes {
			if strings.HasPrefix(lid, p) {
				matched = append(matched, m)
				break
			}
		}
	}
	if len(matched) > 0 {
		return matched
	}
	return models
}

func pickFastModelFromCatalog(models []CatalogModel) string {
	fastTokens := []string{"flash", "luna", "haiku", "mini", "nano", "lite", "turbo", "fast"}
	skipTokens := []string{
		"embed", "embedding", "rerank", "tts", "whisper", "speech", "audio",
		"asr", "omni", "image", "video", "realtime", "transcribe", "moderation",
		"mt", "coder", "live", "research",
	}
	previewTokens := []string{"preview", "exp", "beta"}
	var best *CatalogModel
	bestScore := -1
	for i := range models {
		m := &models[i]
		tokens := modelTokens(m.ID)
		if m.OCR || IsDedicatedOCRModel(m.ID) || hasAnyModelToken(tokens, skipTokens) {
			continue
		}
		score := 0
		if hasAnyModelToken(tokens, fastTokens) {
			score += 10
		}
		// Prefer clean canonical IDs over dated snapshots or preview suffixes.
		if !hasAnyModelToken(tokens, previewTokens) {
			score += 3
		}
		if m.Vision {
			score += 2
		}
		if m.InputCost > 0 && m.InputCost <= 1.5 {
			score += 2
		}
		if best == nil || score > bestScore || (score == bestScore && m.ReleaseDate > best.ReleaseDate) {
			best = m
			bestScore = score
		}
	}
	if best != nil {
		return best.ID
	}
	return ""
}
