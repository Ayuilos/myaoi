package core

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestResolveOCRProfile(t *testing.T) {
	cases := []struct {
		name          string
		provider      Provider
		override      OCRProtocol
		wantFamily    string
		wantDedicated bool
		wantProto     OCRProtocol
		wantPromptSub string
		wantStrip     bool
		wantOnDevice  bool
	}{
		{
			name:          "mistral_native",
			provider:      Provider{Kind: KindCustom, CatalogID: "mistral", BaseURL: "https://api.mistral.ai/v1", Model: "mistral-ocr-latest"},
			override:      OCRProtocolAuto,
			wantFamily:    "mistral-ocr",
			wantDedicated: true,
			wantProto:     OCRProtocolMistral,
		},
		{
			name:          "mistral_via_openrouter_stays_chat",
			provider:      Provider{Kind: KindOpenRouter, BaseURL: "https://openrouter.ai/api/v1", Model: "mistralai/mistral-ocr-latest"},
			override:      OCRProtocolAuto,
			wantFamily:    "mistral-ocr",
			wantDedicated: true,
			wantProto:     OCRProtocolChat,
			wantPromptSub: "Transcribe all the text",
		},
		{
			name:          "mistral_via_magpie_stays_chat",
			provider:      Provider{Kind: KindMagpie, BaseURL: "http://127.0.0.1:3425/v1", Model: "mistral-ocr-latest"},
			override:      OCRProtocolAuto,
			wantFamily:    "mistral-ocr",
			wantDedicated: true,
			wantProto:     OCRProtocolChat,
			wantPromptSub: "Transcribe all the text",
		},
		{
			name:          "mistral_via_custom_proxy_stays_chat",
			provider:      Provider{Kind: KindCustom, BaseURL: "https://oneapi.example.com/v1", Model: "mistral-ocr-latest"},
			override:      OCRProtocolAuto,
			wantFamily:    "mistral-ocr",
			wantDedicated: true,
			wantProto:     OCRProtocolChat,
			wantPromptSub: "Transcribe all the text",
		},
		{
			name:          "zhipu_cloud_glm_ocr",
			provider:      Provider{Kind: KindCustom, CatalogID: "zhipuai", BaseURL: "https://open.bigmodel.cn/api/paas/v4", Model: "glm-ocr"},
			override:      OCRProtocolAuto,
			wantFamily:    "glm-ocr",
			wantDedicated: true,
			wantProto:     OCRProtocolZhipuLayout,
			wantPromptSub: "Text Recognition:",
			wantStrip:     true,
		},
		{
			name:          "zhipu_cloud_glm_ocr_override_to_chat_keeps_prompt",
			provider:      Provider{Kind: KindCustom, CatalogID: "zhipuai", BaseURL: "https://open.bigmodel.cn/api/paas/v4", Model: "glm-ocr"},
			override:      OCRProtocolChat,
			wantFamily:    "glm-ocr",
			wantDedicated: true,
			wantProto:     OCRProtocolChat,
			wantPromptSub: "Text Recognition:",
			wantStrip:     true,
		},
		{
			name:          "zhipu_coding_plan_excluded_from_layout_parsing",
			provider:      Provider{Kind: KindCustom, CatalogID: "zhipuai-coding-plan", BaseURL: "https://open.bigmodel.cn/api/coding/paas/v4", Model: "glm-ocr"},
			override:      OCRProtocolAuto,
			wantFamily:    "glm-ocr",
			wantDedicated: true,
			wantProto:     OCRProtocolChat,
			wantPromptSub: "Text Recognition:",
			wantStrip:     true,
		},
		{
			name:          "generic_ocr_alias_keeps_rich_prompt",
			provider:      Provider{Kind: KindOllama, BaseURL: "http://127.0.0.1:11434/v1", Model: "qwen2.5-vl-ocr"},
			override:      OCRProtocolAuto,
			wantFamily:    "ocr",
			wantDedicated: true,
			wantProto:     OCRProtocolChat,
			wantPromptSub: "Preserve paragraphs",
			wantStrip:     true,
			wantOnDevice:  true,
		},
		{
			name:          "ollama_local_glm_ocr",
			provider:      Provider{Kind: KindOllama, BaseURL: "http://127.0.0.1:11434/v1", Model: "glm-ocr:latest"},
			override:      OCRProtocolAuto,
			wantFamily:    "glm-ocr",
			wantDedicated: true,
			wantProto:     OCRProtocolChat,
			wantPromptSub: "Text Recognition:",
			wantStrip:     true,
			wantOnDevice:  true,
		},
		{
			name:          "magpie_local_proxy_is_not_on_device",
			provider:      Provider{Kind: KindMagpie, BaseURL: "http://127.0.0.1:3425/v1", Model: "deepseek-ocr"},
			override:      OCRProtocolAuto,
			wantFamily:    "deepseek-ocr",
			wantDedicated: true,
			wantProto:     OCRProtocolChat,
			wantPromptSub: "Free OCR.",
			wantStrip:     true,
			wantOnDevice:  false,
		},
		{
			name:          "siliconflow_paddleocr_vl",
			provider:      Provider{Kind: KindCustom, CatalogID: "siliconflow", BaseURL: "https://api.siliconflow.cn/v1", Model: "PaddlePaddle/PaddleOCR-VL"},
			override:      OCRProtocolAuto,
			wantFamily:    "paddleocr-vl",
			wantDedicated: true,
			wantProto:     OCRProtocolChat,
			wantPromptSub: "OCR:",
			wantStrip:     true,
		},
		{
			name:          "dots_ocr",
			provider:      Provider{Kind: KindLMStudio, BaseURL: "http://localhost:1234/v1", Model: "rednote-hilab/dots.ocr"},
			override:      OCRProtocolAuto,
			wantFamily:    "dots-ocr",
			wantDedicated: true,
			wantProto:     OCRProtocolChat,
			wantPromptSub: "Extract all text",
			wantStrip:     true,
			wantOnDevice:  true,
		},
		{
			name:          "olmocr",
			provider:      Provider{Kind: KindCustom, BaseURL: "https://example.com/v1", Model: "allenai/olmOCR-2-7B"},
			override:      OCRProtocolAuto,
			wantFamily:    "olmocr",
			wantDedicated: true,
			wantProto:     OCRProtocolChat,
			wantPromptSub: "one page of a document",
			wantStrip:     true,
		},
		{
			name:          "lighton_ocr",
			provider:      Provider{Kind: KindCustom, BaseURL: "https://example.com/v1", Model: "lightonai/LightOnOCR-2-1B"},
			override:      OCRProtocolAuto,
			wantFamily:    "lighton-ocr",
			wantDedicated: true,
			wantProto:     OCRProtocolChat,
			wantPromptSub: "Transcribe all visible text",
			wantStrip:     true,
		},
		{
			name:          "general_vlm",
			provider:      Provider{Kind: KindOpenAI, BaseURL: "https://api.openai.com/v1", Model: "gpt-6-luna"},
			override:      OCRProtocolAuto,
			wantFamily:    "general",
			wantDedicated: false,
			wantProto:     OCRProtocolChat,
			wantPromptSub: "Transcribe all the text",
		},
		{
			name:          "explicit_override_to_mistral",
			provider:      Provider{Kind: KindCustom, BaseURL: "https://proxy.example.com/v1", Model: "my-custom-ocr"},
			override:      OCRProtocolMistral,
			wantFamily:    "ocr",
			wantDedicated: true,
			wantProto:     OCRProtocolMistral,
			wantStrip:     true,
		},
		{
			name:          "explicit_override_mistral_to_chat",
			provider:      Provider{Kind: KindCustom, BaseURL: "https://api.mistral.ai/v1", Model: "mistral-ocr-latest"},
			override:      OCRProtocolChat,
			wantFamily:    "mistral-ocr",
			wantDedicated: true,
			wantProto:     OCRProtocolChat,
			wantPromptSub: "Transcribe all the text",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := ResolveOCRProfile(tc.provider, tc.override)
			if got.Family != tc.wantFamily {
				t.Fatalf("Family = %q, want %q", got.Family, tc.wantFamily)
			}
			if got.Dedicated != tc.wantDedicated {
				t.Fatalf("Dedicated = %v, want %v", got.Dedicated, tc.wantDedicated)
			}
			if got.Protocol != tc.wantProto {
				t.Fatalf("Protocol = %q, want %q", got.Protocol, tc.wantProto)
			}
			if tc.wantPromptSub != "" && !strings.Contains(got.DefaultPrompt, tc.wantPromptSub) {
				t.Fatalf("DefaultPrompt = %q, want substring %q", got.DefaultPrompt, tc.wantPromptSub)
			}
			if got.StripGrounding != tc.wantStrip {
				t.Fatalf("StripGrounding = %v, want %v", got.StripGrounding, tc.wantStrip)
			}
			if got.LocalOnDevice != tc.wantOnDevice {
				t.Fatalf("LocalOnDevice = %v, want %v", got.LocalOnDevice, tc.wantOnDevice)
			}
		})
	}
}

func TestCleanOCROutput(t *testing.T) {
	raw := "<|grounding|><|ref|>section_header<|/ref|><|det|>[[10, 20, 300, 50]]<|/det|>\nHello Title\n\n\n<|ref|>list_item<|/ref|><|det|>[[10, 55, 400, 70]]<|/det|>\n    Indented item\n<|ref|>Body text<|/ref|><|det|>[[10, 60, 500, 120]]<|/det|><|end_of_sentence|>"
	got := CleanOCROutput(raw, true)
	want := "Hello Title\n\n    Indented item\nBody text"
	if got != want {
		t.Fatalf("CleanOCROutput grounding = %q, want %q", got, want)
	}

	fenced := "```markdown\n# Heading\n\nParagraph\n```"
	if got := CleanOCROutput(fenced, true); got != "# Heading\n\nParagraph" {
		t.Fatalf("CleanOCROutput markdown fence = %q", got)
	}

	// Language-tagged code blocks MUST NOT be unwrapped (P1-5).
	codeShot := "```go\nfunc main() {\n\tprintln(\"hi\")\n}\n```"
	if got := CleanOCROutput(codeShot, true); got != codeShot {
		t.Fatalf("CleanOCROutput stripped go code fence: got %q, want %q", got, codeShot)
	}

	// Non-grounding general VLM preserves markdown fences verbatim.
	if got := CleanOCROutput(fenced, false); got != fenced {
		t.Fatalf("CleanOCROutput non-strip mutated fenced output: %q", got)
	}
}

func TestOCREndpointURLHandlingAndRecommendedExclusions(t *testing.T) {
	cases := []struct {
		base, suffix, bare, want string
	}{
		{"https://api.mistral.ai/v1", "/ocr", "/v1/ocr", "https://api.mistral.ai/v1/ocr"},
		{"https://api.mistral.ai", "/ocr", "/v1/ocr", "https://api.mistral.ai/v1/ocr"},
		{"https://api.mistral.ai/v1/chat/completions", "/ocr", "/v1/ocr", "https://api.mistral.ai/v1/ocr"},
		{"https://gw.example.com/v1?api-version=2025-01-01", "/ocr", "/v1/ocr", "https://gw.example.com/v1/ocr?api-version=2025-01-01"},
		{"https://open.bigmodel.cn", "/layout_parsing", "/api/paas/v4/layout_parsing", "https://open.bigmodel.cn/api/paas/v4/layout_parsing"},
		{"https://open.bigmodel.cn/api/paas/v4/layout_parsing", "/layout_parsing", "/api/paas/v4/layout_parsing", "https://open.bigmodel.cn/api/paas/v4/layout_parsing"},
	}
	for _, tc := range cases {
		if got := ocrEndpoint(tc.base, tc.suffix, tc.bare); got != tc.want {
			t.Fatalf("ocrEndpoint(%q, %q, %q) = %q, want %q", tc.base, tc.suffix, tc.bare, got, tc.want)
		}
	}
	if recs := RecommendedOCRModels(KindCustom, "zhipuai-coding-plan", "https://open.bigmodel.cn/api/coding/paas/v4"); len(recs) != 0 {
		t.Fatalf("zhipuai-coding-plan must not be recommended glm-ocr: %+v", recs)
	}
}

func TestMistral422DetailArrayAndBase64Scrubbing(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusUnprocessableEntity)
		_, _ = w.Write([]byte(`{"detail":[{"loc":["body","document"],"msg":"invalid image","input":"data:image/png;base64,iVBORw0KGgoAAAANSUhEUg=="}]}`))
	}))
	defer srv.Close()

	_, err := RecognizeMistralOCR(context.Background(), srv.Client(), ChatRequest{
		BaseURL: srv.URL + "/v1",
		Model:   "mistral-ocr-latest",
	}, tinyTestPNG())
	if err == nil || !strings.Contains(err.Error(), "invalid image") || strings.Contains(err.Error(), "iVBORw0") {
		t.Fatalf("expected clean parsed 422 message without base64, got %v", err)
	}
}

func TestRecognizeMistralOCRAndTestProvider(t *testing.T) {
	var gotPath string
	var gotAuth string
	var gotBody map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotAuth = r.Header.Get("Authorization")
		raw, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(raw, &gotBody)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"pages":[{"index":0,"markdown":"# Page 1"},{"index":1,"markdown":"Body 2"}]}`))
	}))
	defer srv.Close()

	c, err := OpenDataDir(t.TempDir(), newMemorySecrets(), Options{
		HTTPClient:     srv.Client(),
		DisableCatalog: true,
	})
	if err != nil {
		t.Fatal(err)
	}

	p := Provider{
		ID:        "mistral",
		Name:      "Mistral",
		Kind:      KindCustom,
		CatalogID: "mistral",
		BaseURL:   srv.URL + "/v1",
		Model:     "mistral-ocr-latest",
	}
	if _, err := c.SaveProvider(p, "msk-test"); err != nil {
		t.Fatal(err)
	}
	if err := c.SetOCREngine(OCRAI); err != nil {
		t.Fatal(err)
	}
	if err := c.SetSceneAssignments(
		SceneTarget{ProviderID: "mistral"},
		SceneTarget{ProviderID: "mistral", Model: "mistral-ocr-latest"},
		SceneTarget{ProviderID: "mistral"},
	); err != nil {
		t.Fatal(err)
	}

	// 1. Direct RecognizeImage through Workspace + verify history SentImageToAI & prompt (P1-6).
	text, err := c.RecognizeImage(context.Background(), tinyTestPNG())
	if err != nil {
		t.Fatalf("Recognize: %v", err)
	}
	if text != "# Page 1\n\nBody 2" {
		t.Fatalf("text = %q, want %q", text, "# Page 1\n\nBody 2")
	}
	if gotPath != "/v1/ocr" {
		t.Fatalf("path = %q, want /v1/ocr", gotPath)
	}
	if gotAuth != "Bearer msk-test" {
		t.Fatalf("auth = %q, want Bearer msk-test", gotAuth)
	}
	doc, _ := gotBody["document"].(map[string]any)
	if doc["type"] != "image_url" || !strings.HasPrefix(doc["image_url"].(string), "data:image/png;base64,") {
		t.Fatalf("unexpected mistral document payload: %#v", gotBody)
	}
	hist := c.ListHistory(HistoryQuery{Limit: 5})
	if len(hist) == 0 {
		t.Fatalf("ListHistory empty")
	}
	if !hist[0].SentImageToAI || len(hist[0].Steps) == 0 || hist[0].Steps[0].Prompt != "[mistral /v1/ocr]" {
		t.Fatalf("expected SentImageToAI=true and prompt=[mistral /v1/ocr] in history, got %+v", hist[0])
	}

	// 2. TestProvider on dedicated Mistral OCR provider succeeds cleanly.
	res, err := c.TestProvider(context.Background(), p, "msk-test")
	if err != nil {
		t.Fatalf("TestProvider on Mistral OCR failed: %v", err)
	}
	if res.Text == "" {
		t.Fatalf("expected non-empty TestProvider reply")
	}

	// 3. P1-3: Global cfg.OCRProtocol == "mistral" must NOT poison TestProvider on another provider (e.g. Ollama glm-ocr).
	if err := c.SetOCRProtocol(string(OCRProtocolMistral)); err != nil {
		t.Fatal(err)
	}
	var ollamaPath string
	ollamaSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ollamaPath = r.URL.Path
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"OK"}}]}`))
	}))
	defer ollamaSrv.Close()
	if _, err := c.TestProvider(context.Background(), Provider{
		ID:      "ollama-other",
		Name:    "Ollama",
		Kind:    KindOllama,
		BaseURL: ollamaSrv.URL + "/v1",
		Model:   "glm-ocr:latest",
	}, ""); err != nil {
		t.Fatalf("TestProvider on other provider failed under global mistral OCRProtocol: %v", err)
	}
	if ollamaPath != "/v1/chat/completions" {
		t.Fatalf("other provider hit %q, want /v1/chat/completions", ollamaPath)
	}
}

func TestRecognizeZhipuLayoutOCRVariants(t *testing.T) {
	responses := []struct {
		name string
		body string
		want string
	}{
		{"md_results", `{"md_results":"# 智谱识别结果\n\n段落一"}`, "# 智谱识别结果\n\n段落一"},
		{"choices_fallback", `{"choices":[{"message":{"role":"assistant","content":"Choices OCR"}}]}`, "Choices OCR"},
		{"layout_details_1d", `{"layout_details":[{"text":"第一段"},{"content":"第二段"}]}`, "第一段\n\n第二段"},
		{"layout_details_2d", `{"layout_details":[[{"text":"页1块1"},{"text":"页1块2"}]]}`, "页1块1\n\n页1块2"},
	}

	for _, tc := range responses {
		t.Run(tc.name, func(t *testing.T) {
			var gotPath string
			var gotFile string
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				gotPath = r.URL.Path
				var req map[string]any
				_ = json.NewDecoder(r.Body).Decode(&req)
				gotFile, _ = req["file"].(string)
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(tc.body))
			}))
			defer srv.Close()

			got, err := RecognizeZhipuLayoutOCR(context.Background(), srv.Client(), ChatRequest{
				BaseURL: srv.URL + "/api/paas/v4",
				APIKey:  "zk-test",
				Model:   "glm-ocr",
			}, tinyTestPNG())
			if err != nil {
				t.Fatalf("RecognizeZhipuLayoutOCR: %v", err)
			}
			if got != tc.want {
				t.Fatalf("got %q, want %q", got, tc.want)
			}
			if gotPath != "/api/paas/v4/layout_parsing" {
				t.Fatalf("path = %q, want /api/paas/v4/layout_parsing", gotPath)
			}
			if !strings.HasPrefix(gotFile, "data:image/png;base64,") {
				t.Fatalf("file payload missing base64 data URI: %q", gotFile)
			}
		})
	}
}

func TestStreamChatNonSSEJSONAndMisconfiguredProxySSE(t *testing.T) {
	// 1. Non-SSE JSON served with text/plain still decodes cleanly.
	srvJSON := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain")
		_, _ = w.Write([]byte(`  {"choices":[{"message":{"role":"assistant","content":"Non-SSE OCR Text"}}]}`))
	}))
	defer srvJSON.Close()

	var got strings.Builder
	if err := StreamChat(context.Background(), srvJSON.Client(), ChatRequest{
		BaseURL: srvJSON.URL,
		Model:   "glm-ocr",
		User:    "Text Recognition:",
		Image:   tinyTestPNG(),
	}, func(d string) { got.WriteString(d) }); err != nil {
		t.Fatalf("StreamChat JSON fallback: %v", err)
	}
	if got.String() != "Non-SSE OCR Text" {
		t.Fatalf("got %q, want %q", got.String(), "Non-SSE OCR Text")
	}

	// 2. SSE stream behind proxy with Content-Type: application/json still streams cleanly (P1-4).
	srvSSE := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte("data: {\"choices\":[{\"delta\":{\"content\":\"Hello \"}}]}\n\ndata: {\"choices\":[{\"delta\":{\"content\":\"SSE\"}}]}\n\ndata: [DONE]\n"))
	}))
	defer srvSSE.Close()
	got.Reset()
	if err := StreamChat(context.Background(), srvSSE.Client(), ChatRequest{
		BaseURL: srvSSE.URL,
		Model:   "gpt-6-luna",
		User:    "hi",
	}, func(d string) { got.WriteString(d) }); err != nil {
		t.Fatalf("StreamChat SSE with application/json header: %v", err)
	}
	if got.String() != "Hello SSE" {
		t.Fatalf("got %q, want %q", got.String(), "Hello SSE")
	}

	// 3. HTTP-200 JSON string error returns error instead of silent empty output.
	srvErr := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"error":"upstream quota exceeded"}`))
	}))
	defer srvErr.Close()
	if err := StreamChat(context.Background(), srvErr.Client(), ChatRequest{
		BaseURL: srvErr.URL,
		Model:   "glm-ocr",
		User:    "hi",
	}, nil); err == nil || !strings.Contains(err.Error(), "upstream quota exceeded") {
		t.Fatalf("expected string error surfaced, got %v", err)
	}
}

func TestFlowOCRBlockDedicatedPromptAndLocalPrivacy(t *testing.T) {
	var seenPrompts []string
	c, err := OpenDataDir(t.TempDir(), newMemorySecrets(), Options{
		DisableCatalog: true,
		Stream: func(_ context.Context, r ChatRequest, onDelta func(string)) error {
			seenPrompts = append(seenPrompts, r.User)
			onDelta("<|ref|>text<|/ref|><|det|>[[0,0,10,10]]<|/det|>\nRecognized local text")
			return nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	// 1. On-device Ollama glm-ocr -> tailored "Text Recognition:" prompt, grounding stripped, SentImageToAI == false.
	if _, err := c.SaveProvider(Provider{
		ID:      "ollama",
		Name:    "Ollama",
		Kind:    KindOllama,
		BaseURL: "http://127.0.0.1:11434/v1",
		Model:   "qwen3:8b",
	}, ""); err != nil {
		t.Fatal(err)
	}
	if err := c.SetOCREngine(OCRAI); err != nil {
		t.Fatal(err)
	}
	if err := c.SetSceneAssignments(
		SceneTarget{ProviderID: "ollama", Model: "qwen3:8b"},
		SceneTarget{ProviderID: "ollama", Model: "glm-ocr:latest"},
		SceneTarget{ProviderID: "ollama", Model: "qwen3:8b"},
	); err != nil {
		t.Fatal(err)
	}

	ocrOnlyFlow := Flow{
		ID:    "test.ocr_only",
		Name:  "OCR Only",
		Input: MediaImage,
		Stages: []FlowStage{{
			Steps: []FlowStep{{ID: "s1", Name: "OCR", Block: "ocr", Config: map[string]any{"engine": "ai"}}},
		}},
	}
	res, err := c.RunFlow(context.Background(), FlowRequest{Inline: &ocrOnlyFlow, Input: FlowInput{Image: tinyTestPNG()}}, nil)
	if err != nil {
		t.Fatalf("RunFlow local ollama ocr: %v", err)
	}
	if res.FinalText != "Recognized local text" {
		t.Fatalf("FinalText = %q, want %q", res.FinalText, "Recognized local text")
	}
	if res.SentImageToAI {
		t.Fatalf("local Ollama loopback OCR must keep SentImageToAI=false")
	}
	if len(seenPrompts) != 1 || seenPrompts[0] != "Text Recognition:" {
		t.Fatalf("expected dedicated glm-ocr prompt, got %v", seenPrompts)
	}

	// 2. Explicit custom prompt in flow step overrides model default prompt.
	customFlow := Flow{
		ID:    "test.ocr_custom_prompt",
		Name:  "OCR Custom",
		Input: MediaImage,
		Stages: []FlowStage{{
			Steps: []FlowStep{{ID: "s1", Name: "OCR", Block: "ocr", Config: map[string]any{"engine": "ai", "prompt": "Extract table only"}}},
		}},
	}
	if _, err := c.RunFlow(context.Background(), FlowRequest{Inline: &customFlow, Input: FlowInput{Image: tinyTestPNG()}}, nil); err != nil {
		t.Fatalf("RunFlow custom prompt: %v", err)
	}
	if len(seenPrompts) != 2 || seenPrompts[1] != "Extract table only" {
		t.Fatalf("expected custom prompt override, got %v", seenPrompts)
	}

	// 3. Magpie on 127.0.0.1 proxies to cloud -> SentImageToAI MUST be true.
	if _, err := c.SaveProvider(Provider{
		ID:      "magpie",
		Name:    "Magpie",
		Kind:    KindMagpie,
		BaseURL: "http://127.0.0.1:3425/v1",
		Model:   "deepseek-ocr",
	}, ""); err != nil {
		t.Fatal(err)
	}
	if err := c.SetSceneAssignments(
		SceneTarget{ProviderID: "ollama", Model: "qwen3:8b"},
		SceneTarget{ProviderID: "magpie", Model: "deepseek-ocr"},
		SceneTarget{ProviderID: "ollama", Model: "qwen3:8b"},
	); err != nil {
		t.Fatal(err)
	}
	resMagpie, err := c.RunFlow(context.Background(), FlowRequest{Inline: &ocrOnlyFlow, Input: FlowInput{Image: tinyTestPNG()}}, nil)
	if err != nil {
		t.Fatalf("RunFlow magpie ocr: %v", err)
	}
	if !resMagpie.SentImageToAI {
		t.Fatalf("Magpie local proxy must mark SentImageToAI=true")
	}
	if len(seenPrompts) != 3 || seenPrompts[2] != "Free OCR." {
		t.Fatalf("expected deepseek-ocr prompt 'Free OCR.', got %v", seenPrompts)
	}
}

func TestListModelsAndPickDefaultChatSkipsDedicatedOCR(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":[{"id":"glm-ocr:latest"},{"id":"deepseek-ocr:3b"},{"id":"qwen3:8b"}]}`))
	}))
	defer srv.Close()

	models, err := ListModels(context.Background(), srv.Client(), srv.URL, KindOllama, "")
	if err != nil {
		t.Fatalf("ListModels: %v", err)
	}
	byID := map[string]ModelOption{}
	for _, m := range models {
		byID[m.ID] = m
	}
	if !byID["glm-ocr:latest"].OCR || !byID["glm-ocr:latest"].Images {
		t.Fatalf("glm-ocr should be tagged OCR=true, Images=true: %+v", byID["glm-ocr:latest"])
	}
	if !byID["deepseek-ocr:3b"].OCR || !byID["deepseek-ocr:3b"].Images {
		t.Fatalf("deepseek-ocr should be tagged OCR=true, Images=true: %+v", byID["deepseek-ocr:3b"])
	}
	if byID["qwen3:8b"].OCR {
		t.Fatalf("qwen3:8b should not be tagged OCR: %+v", byID["qwen3:8b"])
	}
	if pick := PickDefaultChatModel(models); pick != "qwen3:8b" {
		t.Fatalf("PickDefaultChatModel = %q, want qwen3:8b (must skip dedicated OCR models)", pick)
	}
}

func TestSetOCRProtocolPersistenceAndSanitize(t *testing.T) {
	c, err := OpenDataDir(t.TempDir(), newMemorySecrets(), Options{
		DisableCatalog: true,
	})
	if err != nil {
		t.Fatal(err)
	}

	if got := c.Snapshot().Config.OCRProtocol; got != string(OCRProtocolAuto) {
		t.Fatalf("default OCRProtocol = %q, want auto", got)
	}
	if err := c.SetOCRProtocol("invalid-proto"); err == nil {
		t.Fatalf("expected error for invalid OCRProtocol")
	}
	for _, proto := range []OCRProtocol{OCRProtocolMistral, OCRProtocolZhipuLayout, OCRProtocolChat, OCRProtocolAuto} {
		if err := c.SetOCRProtocol(string(proto)); err != nil {
			t.Fatalf("SetOCRProtocol(%q): %v", proto, err)
		}
		if got := c.Snapshot().Config.OCRProtocol; got != string(proto) {
			t.Fatalf("OCRProtocol = %q, want %q", got, proto)
		}
	}
}

func TestOCRPreFlightAuthErrorNotMarkedSentAndSystemFallbackHistory(t *testing.T) {
	// System OCR returns ErrUnsupported -> falls back to AI provider without API key ->
	// must NOT set SentImageToAI=true and must NOT attribute error to system-ocr in history (P2-1 & P2-9).
	c, err := OpenDataDir(t.TempDir(), newMemorySecrets(), Options{
		DisableCatalog: true,
		SystemOCR: func(_ context.Context, _ []byte) (string, error) {
			return "", errors.ErrUnsupported
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.SaveProvider(Provider{
		ID:      "openai-nokey",
		Name:    "OpenAI NoKey",
		Kind:    KindOpenAI,
		BaseURL: "https://api.openai.com/v1",
		Model:   "gpt-6-luna",
	}, ""); err != nil {
		t.Fatal(err)
	}
	if err := c.SetSceneAssignments(
		SceneTarget{ProviderID: "openai-nokey"},
		SceneTarget{ProviderID: "openai-nokey", Model: "gpt-6-luna"},
		SceneTarget{ProviderID: "openai-nokey"},
	); err != nil {
		t.Fatal(err)
	}
	f := Flow{
		ID:    "test.fallback_err",
		Name:  "Fallback Err",
		Input: MediaImage,
		Stages: []FlowStage{{
			Steps: []FlowStep{{ID: "s1", Name: "OCR", Block: "ocr", Config: map[string]any{"engine": "auto"}}},
		}},
	}
	res, err := c.RunFlow(context.Background(), FlowRequest{Inline: &f, Input: FlowInput{Image: tinyTestPNG()}}, nil)
	if err == nil {
		t.Fatalf("expected ErrNoAPIKey")
	}
	if res.SentImageToAI {
		t.Fatalf("pre-flight auth failure must keep SentImageToAI=false")
	}
	hist := c.ListHistory(HistoryQuery{Limit: 5})
	if len(hist) == 0 || len(hist[0].Steps) == 0 {
		t.Fatalf("ListHistory: hist=%+v", hist)
	}
	if hist[0].Steps[0].Model == "system-ocr" {
		t.Fatalf("AI pre-flight error after system OCR fallback must not be attributed to system-ocr: %+v", hist[0].Steps[0])
	}
}
