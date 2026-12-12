package core

import (
	"context"
	"encoding/json"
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
			name:          "zhipu_cloud_glm_ocr",
			provider:      Provider{Kind: KindCustom, CatalogID: "zhipuai", BaseURL: "https://open.bigmodel.cn/api/paas/v4", Model: "glm-ocr"},
			override:      OCRProtocolAuto,
			wantFamily:    "glm-ocr",
			wantDedicated: true,
			wantProto:     OCRProtocolZhipuLayout,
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
	raw := "<|grounding|><|ref|>sub_title<|/ref|><|det|>[[10, 20, 300, 50]]<|/det|>\nHello Title\n\n\n<|ref|>Body text<|/ref|><|det|>[[10, 60, 500, 120]]<|/det|><|end_of_sentence|>"
	got := CleanOCROutput(raw, true)
	want := "Hello Title\n\nBody text"
	if got != want {
		t.Fatalf("CleanOCROutput grounding = %q, want %q", got, want)
	}

	fenced := "```markdown\n# Heading\n\nParagraph\n```"
	if got := CleanOCROutput(fenced, true); got != "# Heading\n\nParagraph" {
		t.Fatalf("CleanOCROutput fence = %q", got)
	}

	// Non-grounding general VLM preserves markdown fences verbatim.
	if got := CleanOCROutput(fenced, false); got != fenced {
		t.Fatalf("CleanOCROutput non-strip mutated fenced output: %q", got)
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

	// 1. Direct RecognizeImage through Workspace.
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

	// 2. TestProvider on dedicated Mistral OCR provider succeeds cleanly.
	res, err := c.TestProvider(context.Background(), p, "msk-test")
	if err != nil {
		t.Fatalf("TestProvider on Mistral OCR failed: %v", err)
	}
	if res.Text == "" {
		t.Fatalf("expected non-empty TestProvider reply")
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

func TestStreamChatNonSSEJSONFallback(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"choices":[{"message":{"role":"assistant","content":"Non-SSE OCR Text"}}]}`))
	}))
	defer srv.Close()

	var got strings.Builder
	err := StreamChat(context.Background(), srv.Client(), ChatRequest{
		BaseURL: srv.URL,
		Model:   "glm-ocr",
		User:    "Text Recognition:",
		Image:   tinyTestPNG(),
	}, func(d string) { got.WriteString(d) })
	if err != nil {
		t.Fatalf("StreamChat JSON fallback: %v", err)
	}
	if got.String() != "Non-SSE OCR Text" {
		t.Fatalf("got %q, want %q", got.String(), "Non-SSE OCR Text")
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
