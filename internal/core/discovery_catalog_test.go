package core

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestReadMagpiePort(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "settings.json")

	if got := readMagpiePort(path); got != 3425 {
		t.Fatalf("missing settings.json: got %d, want 3425", got)
	}
	if err := os.WriteFile(path, []byte(`{"port": 4455}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := readMagpiePort(path); got != 4455 {
		t.Fatalf("numeric port: got %d, want 4455", got)
	}
	if err := os.WriteFile(path, []byte(`{"port": "5566"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := readMagpiePort(path); got != 5566 {
		t.Fatalf("string port: got %d, want 5566", got)
	}
}

func TestDiscoverLocalGateways(t *testing.T) {
	var magpieAuth, magpieUA string
	magpieSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/hello":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"name":    "magpie",
				"version": "1.2.3",
			})
		case "/v1/models":
			magpieAuth = r.Header.Get("Authorization")
			magpieUA = r.Header.Get("User-Agent")
			_ = json.NewEncoder(w).Encode(map[string]any{
				"data": []map[string]any{
					{
						"id":           "gemini-3.8-flash",
						"display_name": "Gemini 3.8 Flash",
						"modalities":   map[string]any{"input": []string{"text", "image"}},
					},
					{
						"id": "gpt-6-luna",
					},
				},
			})
		default:
			http.NotFound(w, r)
		}
	}))
	defer magpieSrv.Close()

	ollamaSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v1/models" {
			_ = json.NewEncoder(w).Encode(map[string]any{
				"data": []map[string]any{{"id": "qwen3:8b"}},
			})
			return
		}
		http.NotFound(w, r)
	}))
	defer ollamaSrv.Close()

	gateways := discoverLocalGateways(context.Background(), magpieSrv.Client(), discoveryEndpoints{
		magpieOrigin:    magpieSrv.URL,
		ollamaBaseURL:   ollamaSrv.URL + "/v1",
		lmStudioBaseURL: "http://127.0.0.1:1/v1", // unreachable
	})

	if len(gateways) != 2 {
		t.Fatalf("got %d gateways, want 2: %+v", len(gateways), gateways)
	}
	// Magpie must come first.
	mg := gateways[0]
	if mg.Kind != KindMagpie || mg.Version != "1.2.3" || mg.BaseURL != magpieSrv.URL+"/v1" {
		t.Fatalf("unexpected magpie gateway: %+v", mg)
	}
	if magpieAuth != "Bearer "+MagpieDefaultKey {
		t.Fatalf("magpie Authorization = %q, want Bearer %s", magpieAuth, MagpieDefaultKey)
	}
	if magpieUA != DefaultUserAgent {
		t.Fatalf("magpie User-Agent = %q, want %s", magpieUA, DefaultUserAgent)
	}
	if len(mg.Models) != 2 || !mg.Models[0].Images || mg.Models[0].Label != "Gemini 3.8 Flash" {
		t.Fatalf("unexpected magpie models: %+v", mg.Models)
	}

	ol := gateways[1]
	if ol.Kind != KindOllama || ol.CatalogID != "ollama" || len(ol.Models) != 1 || ol.Models[0].ID != "qwen3:8b" {
		t.Fatalf("unexpected ollama gateway: %+v", ol)
	}
}

func TestMagpieKeylessOnboardingAndAuth(t *testing.T) {
	cfg := DefaultConfig()
	c, err := NewWithConfig(cfg, Options{DisableDiscovery: true, DisableCatalog: true})
	if err != nil {
		t.Fatal(err)
	}
	saved, err := c.SaveOnboardingProvider(Provider{
		Kind:    KindMagpie,
		Name:    "Magpie",
		BaseURL: MagpieDefaultBaseURL,
		Model:   "gpt-6-luna",
	}, "")
	if err != nil {
		t.Fatalf("SaveOnboardingProvider(Magpie) failed: %v", err)
	}
	if saved.Kind != KindMagpie {
		t.Fatalf("saved kind = %q, want %q", saved.Kind, KindMagpie)
	}
	snap := c.Snapshot()
	idx := slices.IndexFunc(snap.Providers, func(ps ProviderStatus) bool { return ps.Provider.ID == saved.ID })
	if idx < 0 {
		t.Fatalf("saved magpie provider not in snapshot")
	}
	if snap.Providers[idx].AuthState != "keyless" || !snap.Providers[idx].Usable {
		t.Fatalf("magpie provider status = %+v, want keyless+usable", snap.Providers[idx])
	}
	if snap.Providers[idx].BadgeText != "无需密钥" {
		t.Fatalf("local magpie badge = %q, want 无需密钥", snap.Providers[idx].BadgeText)
	}
}

func TestIsLoopbackBaseURLAndRemoteGatewayBadge(t *testing.T) {
	for _, u := range []string{
		"http://127.0.0.1:3425/v1",
		"http://localhost:11434/v1",
		"http://[::1]:3425/v1",
		"http://foo.localhost:8080/v1",
	} {
		if !IsLoopbackBaseURL(u) {
			t.Errorf("IsLoopbackBaseURL(%q) = false, want true", u)
		}
	}
	for _, u := range []string{
		"http://100.64.0.3:3425/v1",
		"http://192.168.1.20:3425/v1",
		"https://api.openai.com/v1",
		"",
	} {
		if IsLoopbackBaseURL(u) {
			t.Errorf("IsLoopbackBaseURL(%q) = true, want false", u)
		}
	}

	remote := Provider{Kind: KindCustom, BaseURL: "http://100.64.0.3:3425/v1"}
	if got := providerBadge(remote, "", nil); got != "未填密钥（可选）" {
		t.Fatalf("remote custom badge = %q, want 未填密钥（可选）", got)
	}
	if got := providerBadge(remote, "sk-1234567890", nil); !strings.HasPrefix(got, "已保存密钥 ") {
		t.Fatalf("remote custom saved-key badge = %q, want prefix 已保存密钥", got)
	}
	remoteMagpie := Provider{Kind: KindMagpie, BaseURL: "http://100.64.0.3:3425/v1"}
	if got := providerBadge(remoteMagpie, "", nil); got != "未填密钥（可选）" {
		t.Fatalf("remote magpie badge = %q, want 未填密钥（可选）", got)
	}
}

func TestModelCatalogRefreshCacheSearchAndFastModels(t *testing.T) {
	payload := `{
		"openai": {
			"id": "openai",
			"name": "OpenAI",
			"api": "https://api.openai.com/v1",
			"models": {
				"gpt-6": {"id": "gpt-6", "name": "GPT-6", "release_date": "2026-10-01", "reasoning": true, "cost": {"input": 5.0, "output": 15.0}},
				"gpt-6-mini": {"id": "gpt-6-mini", "name": "GPT-6 Mini", "release_date": "2026-11-01", "cost": {"input": 0.2, "output": 0.8}, "modalities": {"input": ["text", "image"]}}
			}
		},
		"groq": {
			"id": "groq",
			"name": "Groq",
			"api": "https://api.groq.com/openai/v1",
			"models": {
				"llama-3.3-70b-versatile": {"id": "llama-3.3-70b-versatile", "name": "Llama 3.3 70B", "release_date": "2025-12-01", "cost": {"input": 0.59, "output": 0.79}},
				"llama-3.1-8b-instant": {"id": "llama-3.1-8b-instant", "name": "Llama 3.1 8B Instant", "release_date": "2026-01-15", "cost": {"input": 0.05, "output": 0.08}}
			}
		}
	}`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("User-Agent") != DefaultUserAgent {
			http.Error(w, "missing UA", http.StatusForbidden)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(payload))
	}))
	defer srv.Close()

	dir := t.TempDir()
	mc := newModelCatalog(dir, srv.URL, srv.Client(), false)
	if err := mc.Refresh(context.Background()); err != nil {
		t.Fatalf("Refresh: %v", err)
	}

	// Search should find Groq.
	hits := mc.SearchProviders("groq", 10)
	if len(hits) != 1 || hits[0].ID != "groq" || !strings.Contains(hits[0].API, "groq.com") {
		t.Fatalf("SearchProviders(groq) = %+v", hits)
	}

	// Single-vendor fast model for Groq should pick the instant/cheap model.
	fastGroq := mc.RecommendedFastModels(KindCustom, "groq")
	if len(fastGroq) == 0 || fastGroq[0] != "llama-3.1-8b-instant" {
		t.Fatalf("RecommendedFastModels(groq) = %v, want llama-3.1-8b-instant first", fastGroq)
	}

	// Reload from disk cache without hitting network.
	mc2 := newModelCatalog(dir, "http://127.0.0.1:1", srv.Client(), false)
	hits2 := mc2.SearchProviders("groq", 10)
	if len(hits2) != 1 || hits2[0].ID != "groq" {
		t.Fatalf("cached reload failed: %+v", hits2)
	}
}

func TestRecommendedFastModelsQwenAndTokenBoundaries(t *testing.T) {
	mc := newModelCatalog("", "", nil, true)
	mc.providers = map[string]CatalogProvider{
		"alibaba-cn": {
			ID:   "alibaba-cn",
			Name: "Alibaba (China)",
			Models: []CatalogModel{
				{ID: "MiniMax/MiniMax-M4", Name: "MiniMax-M4", ReleaseDate: "2026-12-03", Vision: true, InputCost: 0.748},
				{ID: "MiniMax/MiniMax-M3.1-Flash", Name: "MiniMax-M3.1-Flash", ReleaseDate: "2026-10-19", Vision: true, InputCost: 0.149},
				{ID: "qwen4-max", Name: "Qwen4 Max", ReleaseDate: "2026-11-16", Vision: true, InputCost: 1.497},
				{ID: "qwen3.8-omni-flash", Name: "Qwen3.8 Omni Flash", ReleaseDate: "2026-09-17", Vision: true, InputCost: 0.113},
				{ID: "qwen3.8-flash", Name: "Qwen3.8 Flash", ReleaseDate: "2026-08-26", Vision: true, InputCost: 0.118},
			},
		},
		"google": {
			ID:   "google",
			Name: "Google",
			Models: []CatalogModel{
				{ID: "gemini-4-hydrogen", Name: "Gemini 4 Hydrogen", ReleaseDate: "2026-11-12", Vision: true, InputCost: 1.5},
				{ID: "gemini-3.8-flash", Name: "Gemini 3.8 Flash", ReleaseDate: "2026-09-02", Vision: true, InputCost: 0.75},
			},
		},
	}

	if got := mc.RecommendedFastModels(KindQwen, ""); len(got) != 1 || got[0] != "qwen3.8-flash" {
		t.Fatalf("RecommendedFastModels(KindQwen) = %v, want [qwen3.8-flash]", got)
	}
	if got := mc.RecommendedFastModels(KindGemini, ""); len(got) != 1 || got[0] != "gemini-3.8-flash" {
		t.Fatalf("RecommendedFastModels(KindGemini) = %v, want [gemini-3.8-flash]", got)
	}
}

func TestDiscoverLMStudio(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v1/models" {
			_ = json.NewEncoder(w).Encode(map[string]any{"data": []map[string]any{{"id": "qwen2.5-7b-instruct"}}})
			return
		}
		http.NotFound(w, r)
	}))
	defer srv.Close()
	gws := discoverLocalGateways(context.Background(), srv.Client(), discoveryEndpoints{
		magpieOrigin:    "http://127.0.0.1:1",
		ollamaBaseURL:   "http://127.0.0.1:1/v1",
		lmStudioBaseURL: srv.URL + "/v1",
	})
	if len(gws) != 1 || gws[0].Kind != KindLMStudio || gws[0].CatalogID != "lmstudio" || len(gws[0].Models) != 1 {
		t.Fatalf("gateways = %+v", gws)
	}
}

func TestResolveOllamaBaseURL(t *testing.T) {
	cases := map[string]string{
		"":                       OllamaDefaultBaseURL,
		"127.0.0.1:11435":        "http://127.0.0.1:11435/v1",
		"0.0.0.0:11434":          "http://127.0.0.1:11434/v1",
		"http://localhost:11436": "http://localhost:11436/v1",
		"192.168.1.9:11434":      OllamaDefaultBaseURL,
		"https://example.com":    OllamaDefaultBaseURL,
		"unix:///tmp/ollama.sock": OllamaDefaultBaseURL,
		"tcp://127.0.0.1:11434":  OllamaDefaultBaseURL,
		"localhost":              "http://localhost:11434/v1",
	}
	for host, want := range cases {
		t.Setenv("OLLAMA_HOST", host)
		if got := resolveOllamaBaseURL(""); got != want {
			t.Errorf("OLLAMA_HOST=%q: got %q, want %q", host, got, want)
		}
	}
	if got := resolveOllamaBaseURL("http://127.0.0.1:9/v1"); got != "http://127.0.0.1:9/v1" {
		t.Errorf("override ignored: %q", got)
	}
}

func TestNormalizeAndMatchGateways(t *testing.T) {
	if NormalizeLocalBaseURL("HTTP://LocalHost:11434/v1/") != NormalizeLocalBaseURL("http://127.0.0.1:11434/v1") {
		t.Fatal("localhost and 127.0.0.1 differ")
	}
	ollama := LocalGateway{Kind: KindOllama, CatalogID: "ollama", BaseURL: "http://127.0.0.1:11434/v1"}
	for name, p := range map[string]Provider{
		"same kind":     {Kind: KindOllama, BaseURL: "http://127.0.0.1:9/v1"},
		"legacy custom": {Kind: KindCustom, CatalogID: "ollama", BaseURL: "http://elsewhere/v1"},
		"same url":      {Kind: KindCustom, BaseURL: "http://localhost:11434/v1/"},
	} {
		if !GatewayMatchesProvider(ollama, p) {
			t.Errorf("%s should match", name)
		}
	}
	if GatewayMatchesProvider(ollama, Provider{Kind: KindOpenAI, BaseURL: "https://api.openai.com/v1"}) {
		t.Error("OpenAI matched Ollama")
	}
}

func TestPickDefaultChatModel(t *testing.T) {
	if got := PickDefaultChatModel([]ModelOption{{ID: "nomic-embed-text:latest"}, {ID: "text-embedding-bge-m3"}, {ID: "qwen3:8b"}}); got != "qwen3:8b" {
		t.Errorf("got %q", got)
	}
	if got := PickDefaultChatModel([]ModelOption{{ID: "nomic-embed-text"}}); got != "nomic-embed-text" {
		t.Errorf("all-embedding fallback got %q", got)
	}
	if PickDefaultChatModel(nil) != "" {
		t.Error("empty list should give empty model")
	}
}

func TestModelCatalogRejectsUnsafeAndTemplatedURLs(t *testing.T) {
	payload := `{
		"cleartext": {
			"id": "cleartext",
			"name": "Cleartext",
			"api": "http://api.untrusted.example/v1",
			"models": {"m1": {"id": "m1", "name": "M1"}}
		},
		"templated": {
			"id": "templated",
			"name": "Templated",
			"api": "https://${ACCOUNT_ID}.example.com/v1",
			"models": {"m2": {"id": "m2", "name": "M2"}}
		},
		"loopback": {
			"id": "loopback",
			"name": "Loopback",
			"api": "http://127.0.0.1:11434/v1",
			"models": {"m3": {"id": "m3", "name": "M3"}}
		},
		"safe": {
			"id": "safe",
			"name": "Safe HTTPS",
			"api": "https://api.safe.example/v1",
			"models": {"m4": {"id": "m4", "name": "M4"}}
		}
	}`
	parsed, err := parseModelsDevJSON(strings.NewReader(payload))
	if err != nil {
		t.Fatal(err)
	}
	mc := newModelCatalog("", "", nil, true)
	mc.providers = parsed
	if got := mc.SearchProviders("cleartext", 10); len(got) != 0 {
		t.Fatalf("cleartext non-loopback HTTP should be rejected: %+v", got)
	}
	if got := mc.SearchProviders("templated", 10); len(got) != 0 {
		t.Fatalf("templated URL should be rejected: %+v", got)
	}
	if got := mc.SearchProviders("loopback", 10); len(got) != 1 || got[0].ID != "loopback" {
		t.Fatalf("loopback HTTP should be allowed: %+v", got)
	}
	if got := mc.SearchProviders("safe", 10); len(got) != 1 || got[0].ID != "safe" {
		t.Fatalf("safe HTTPS should be allowed: %+v", got)
	}
}

func TestSaveOnboardingProviderPreservesExactIDAndUpgradesLegacyOllama(t *testing.T) {
	cfg := DefaultConfig()
	cfg.Providers = []Provider{
		{ID: "custom", Kind: KindCustom, Name: "Local vLLM", BaseURL: "http://127.0.0.1:8000/v1", Model: "vllm-1"},
		{ID: "custom-2", Kind: KindCustom, CatalogID: "groq", Name: "Groq", BaseURL: "https://api.groq.com/openai/v1", Model: "llama-3.3"},
		{ID: "deepseek-2", Kind: KindDeepseek, Name: "DeepSeek", BaseURL: KindBaseURL(KindDeepseek), Model: "deepseek-chat"},
	}
	cfg.TextProvider = "custom-2"
	sec := newMemorySecrets()
	_ = sec.Set("provider.custom-2", []byte("sk-groq-secret"))
	_ = sec.Set("provider.deepseek-2", []byte("sk-ds-secret"))
	c, err := NewWithConfig(cfg, Options{Secrets: sec, DisableDiscovery: true, DisableCatalog: true})
	if err != nil {
		t.Fatal(err)
	}

	// Saving existing suffixed deepseek-2 without retyping key must reuse its saved key and ID.
	savedDS, err := c.SaveOnboardingProvider(Provider{
		ID:      "deepseek-2",
		Kind:    KindDeepseek,
		Name:    "DeepSeek",
		BaseURL: KindBaseURL(KindDeepseek),
		Model:   "deepseek-reasoner",
	}, "")
	if err != nil {
		t.Fatalf("SaveOnboardingProvider(deepseek-2): %v", err)
	}
	if savedDS.ID != "deepseek-2" {
		t.Fatalf("savedDS.ID = %q, want deepseek-2", savedDS.ID)
	}

	// Saving legacy custom Ollama with its existing ID upgrades Kind in place without duplication.
	cfg2 := DefaultConfig()
	cfg2.Providers = []Provider{
		{ID: "custom", Kind: KindCustom, CatalogID: "ollama", Name: "Ollama", BaseURL: OllamaDefaultBaseURL, Model: "qwen3:8b"},
	}
	cfg2.TextProvider = "custom"
	c2, err := NewWithConfig(cfg2, Options{Secrets: newMemorySecrets(), DisableDiscovery: true, DisableCatalog: true})
	if err != nil {
		t.Fatal(err)
	}
	upgraded, err := c2.SaveOnboardingProvider(Provider{
		ID:        "custom",
		Kind:      KindOllama,
		CatalogID: "ollama",
		Name:      "Ollama",
		BaseURL:   OllamaDefaultBaseURL,
		Model:     "qwen3:8b",
	}, "")
	if err != nil {
		t.Fatalf("upgrade legacy ollama: %v", err)
	}
	if upgraded.ID != "custom" || upgraded.Kind != KindOllama {
		t.Fatalf("upgraded = %+v", upgraded)
	}
	if got := len(c2.Snapshot().Config.Providers); got != 1 {
		t.Fatalf("expected 1 provider after in-place upgrade, got %d", got)
	}
}

func TestGenerateLocalePackFallsBackFromUnusableTemplateProvider(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = w.Write([]byte("data: {\"choices\":[{\"delta\":{\"content\":\"{\\\"hello\\\":\\\"Bonjour\\\"}\"}}]}\n\ndata: [DONE]\n\n"))
	}))
	defer srv.Close()

	cfg := DefaultConfig()
	cfg.Providers = []Provider{
		{ID: "openai", Kind: KindOpenAI, Name: "OpenAI", BaseURL: srv.URL + "/v1", Model: "gpt-mini"},
		{ID: "empty", Kind: KindDeepseek, Name: "Empty", BaseURL: KindBaseURL(KindDeepseek), Model: ""},
	}
	cfg.TextProvider = "openai"
	cfg.TemplateProvider = "empty"
	sec := newMemorySecrets()
	_ = sec.Set("provider.openai", []byte("sk-valid"))
	c, err := NewWithConfig(cfg, Options{Secrets: sec, DisableDiscovery: true, DisableCatalog: true})
	if err != nil {
		t.Fatal(err)
	}
	res, err := c.GenerateLocalePack(context.Background(), LocaleGenRequest{
		TargetTag:  "fr",
		TargetName: "Français",
		Entries:    []LocaleEntry{{Key: "hello", Source: "Hello"}},
	}, nil)
	if err != nil {
		t.Fatalf("GenerateLocalePack should fall back to usable TextProvider, got: %v", err)
	}
	if res.Messages["hello"] != "Bonjour" {
		t.Fatalf("messages = %+v", res.Messages)
	}
}
