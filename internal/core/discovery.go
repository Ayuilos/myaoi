package core

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

// LocalGateway describes a locally running OpenAI-compatible AI gateway
// discovered on localhost (such as Magpie, Ollama, or LM Studio).
type LocalGateway struct {
	Kind      string        `json:"kind"`
	ID        string        `json:"id"`
	CatalogID string        `json:"catalogID,omitempty"`
	Name      string        `json:"name"`
	BaseURL   string        `json:"baseURL"`
	Version   string        `json:"version,omitempty"`
	Models    []ModelOption `json:"models,omitempty"`
}

type discoveryEndpoints struct {
	magpieSettingsPath string
	magpieOrigin       string // when non-empty, overrides settings.json/127.0.0.1:3425
	ollamaBaseURL      string
	lmStudioBaseURL    string
}

func defaultDiscoveryEndpoints() discoveryEndpoints {
	return discoveryEndpoints{
		ollamaBaseURL:   resolveOllamaBaseURL(""),
		lmStudioBaseURL: LMStudioDefaultBaseURL,
	}
}

// resolveOllamaBaseURL is where Ollama listens: override, else OLLAMA_HOST
// when it names this machine, else the default.
func resolveOllamaBaseURL(override string) string {
	if o := strings.TrimSpace(override); o != "" {
		return o
	}
	host := strings.TrimSpace(os.Getenv("OLLAMA_HOST"))
	if host == "" {
		return OllamaDefaultBaseURL
	}
	if !strings.Contains(host, "://") {
		host = "http://" + host
	}
	u, err := url.Parse(host)
	if err != nil {
		return OllamaDefaultBaseURL
	}
	h := u.Hostname()
	switch h {
	case "", "0.0.0.0", "::", "*":
		h = "127.0.0.1"
	}
	port := u.Port()
	if port == "" {
		port = "11434"
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme == "" {
		scheme = "http"
	}
	if scheme != "http" && scheme != "https" {
		return OllamaDefaultBaseURL
	}
	out := scheme + "://" + net.JoinHostPort(h, port) + "/v1"
	if !IsLoopbackBaseURL(out) {
		return OllamaDefaultBaseURL
	}
	return out
}

// DefaultLocalBaseURL is the address a local runtime is expected at.
func DefaultLocalBaseURL(kind string) string {
	switch kind {
	case KindMagpie:
		return fmt.Sprintf("http://127.0.0.1:%d/v1", readMagpiePort(magpieSettingsPath("")))
	case KindOllama:
		return resolveOllamaBaseURL("")
	case KindLMStudio:
		return LMStudioDefaultBaseURL
	}
	return KindBaseURL(kind)
}

func magpieSettingsPath(override string) string {
	if strings.TrimSpace(override) != "" {
		return override
	}
	if xdg := strings.TrimSpace(os.Getenv("XDG_CONFIG_HOME")); xdg != "" {
		return filepath.Join(xdg, "magpie", "settings.json")
	}
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		return filepath.Join(home, ".config", "magpie", "settings.json")
	}
	return ""
}

func readMagpiePort(settingsPath string) int {
	const defaultPort = 3425
	if settingsPath == "" {
		return defaultPort
	}
	data, err := os.ReadFile(settingsPath)
	if err != nil {
		return defaultPort
	}
	var raw struct {
		Port any `json:"port"`
	}
	if json.Unmarshal(data, &raw) != nil || raw.Port == nil {
		return defaultPort
	}
	switch v := raw.Port.(type) {
	case float64:
		if p := int(v); p > 0 && p <= 65535 {
			return p
		}
	case string:
		if p, err := strconv.Atoi(strings.TrimSpace(v)); err == nil && p > 0 && p <= 65535 {
			return p
		}
	}
	return defaultPort
}

// DiscoverLocalGateways concurrently probes localhost for running AI gateways
// (Magpie, Ollama, LM Studio) with tight timeouts so callers never stall.
func DiscoverLocalGateways(ctx context.Context, client *http.Client) []LocalGateway {
	return discoverLocalGateways(ctx, client, defaultDiscoveryEndpoints())
}

func discoverLocalGateways(ctx context.Context, client *http.Client, ep discoveryEndpoints) []LocalGateway {
	if client == nil {
		client = &http.Client{Timeout: 800 * time.Millisecond, Transport: loopbackDirectTransport()}
	}
	results := make([]*LocalGateway, 3)
	var wg sync.WaitGroup
	wg.Add(3)

	// 0: Magpie (highest priority — unified gateway pooling all subscriptions).
	go func() {
		defer wg.Done()
		pCtx, cancel := context.WithTimeout(ctx, 600*time.Millisecond)
		defer cancel()
		origin := strings.TrimRight(strings.TrimSpace(ep.magpieOrigin), "/")
		if origin == "" {
			port := readMagpiePort(magpieSettingsPath(ep.magpieSettingsPath))
			origin = fmt.Sprintf("http://127.0.0.1:%d", port)
		}
		req, err := http.NewRequestWithContext(pCtx, http.MethodGet, origin+"/api/hello", nil)
		if err != nil {
			return
		}
		req.Header.Set("User-Agent", DefaultUserAgent)
		resp, err := client.Do(req)
		if err != nil {
			return
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			return
		}
		var hello struct {
			Name    string `json:"name"`
			Version string `json:"version"`
		}
		if err := json.NewDecoder(io.LimitReader(resp.Body, 4096)).Decode(&hello); err != nil {
			return
		}
		if !strings.EqualFold(strings.TrimSpace(hello.Name), "magpie") {
			return
		}
		baseURL := origin + "/v1"
		models, _ := ListModels(pCtx, client, baseURL, KindMagpie, MagpieDefaultKey)
		results[0] = &LocalGateway{
			Kind:    KindMagpie,
			ID:      KindMagpie,
			Name:    "Magpie",
			BaseURL: baseURL,
			Version: strings.TrimSpace(hello.Version),
			Models:  models,
		}
	}()

	// 1: Ollama.
	go func() {
		defer wg.Done()
		if strings.TrimSpace(ep.ollamaBaseURL) == "" {
			return
		}
		pCtx, cancel := context.WithTimeout(ctx, 500*time.Millisecond)
		defer cancel()
		models, err := ListModels(pCtx, client, ep.ollamaBaseURL, KindOllama, "")
		if err != nil {
			return
		}
		results[1] = &LocalGateway{
			Kind:      KindOllama,
			ID:        KindOllama,
			CatalogID: "ollama",
			Name:      "Ollama",
			BaseURL:   ep.ollamaBaseURL,
			Models:    models,
		}
	}()

	// 2: LM Studio.
	go func() {
		defer wg.Done()
		if strings.TrimSpace(ep.lmStudioBaseURL) == "" {
			return
		}
		pCtx, cancel := context.WithTimeout(ctx, 500*time.Millisecond)
		defer cancel()
		models, err := ListModels(pCtx, client, ep.lmStudioBaseURL, KindLMStudio, "")
		if err != nil {
			return
		}
		results[2] = &LocalGateway{
			Kind:      KindLMStudio,
			ID:        KindLMStudio,
			CatalogID: "lmstudio",
			Name:      "LM Studio",
			BaseURL:   ep.lmStudioBaseURL,
			Models:    models,
		}
	}()

	wg.Wait()
	var out []LocalGateway
	for _, r := range results {
		if r != nil {
			out = append(out, *r)
		}
	}
	return out
}
