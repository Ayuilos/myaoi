package core

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

func TestDetectSpeechLangBCP47AndShortAutoSpeak(t *testing.T) {
	langCases := []struct {
		text string
		want string
	}{
		{"你好世界", "zh-CN"},
		{"こんにちは世界", "ja-JP"},
		{"안녕하세요", "ko-KR"},
		{"Привет мир", "ru-RU"},
		{"Straße über", "de-DE"},
		{"¿Cómo estás?", "es-ES"},
		{"Bonjour café", "fr-FR"},
		{"ephemeral", "en-US"},
	}
	for _, tc := range langCases {
		if got := DetectSpeechLangBCP47(tc.text); got != tc.want {
			t.Errorf("DetectSpeechLangBCP47(%q) = %q, want %q", tc.text, got, tc.want)
		}
	}

	if !IsShortAutoSpeakText("ephemeral") {
		t.Error("single English word should qualify for short auto-speak")
	}
	if !IsShortAutoSpeakText("本地优先") {
		t.Error("short Chinese phrase should qualify for short auto-speak")
	}
	if IsShortAutoSpeakText("line one\nline two") {
		t.Error("multi-line text must not auto-speak")
	}
	if IsShortAutoSpeakText(strings.Repeat("a ", 50)) {
		t.Error("long paragraph must not auto-speak")
	}
}

func TestSynthesizeSpeechOpenAIAndQwen(t *testing.T) {
	fakeMP3 := []byte("ID3-fake-mp3-audio-bytes")
	fakeWAV := []byte("RIFF-fake-wav-audio-bytes")

	var openaiBody map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/audio/speech"):
			_ = json.NewDecoder(r.Body).Decode(&openaiBody)
			w.Header().Set("Content-Type", "audio/mpeg")
			_, _ = w.Write(fakeMP3)
		case strings.Contains(r.URL.Path, "multimodal-generation/generation"):
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{
				"output": map[string]any{
					"audio": map[string]any{
						"data": base64.StdEncoding.EncodeToString(fakeWAV),
					},
				},
			})
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	cfg := DefaultConfig()
	openaiProv := Provider{ID: "p-openai", Kind: KindOpenAI, Name: "OpenAI", BaseURL: srv.URL + "/v1", Model: "gpt-4o-mini"}
	qwenProv := Provider{ID: "p-qwen", Kind: KindQwen, Name: "Qwen", BaseURL: srv.URL + "/compatible-mode/v1", Model: "qwen-plus"}
	cgProv := Provider{ID: "p-cg", Kind: KindChatGPT, Name: "ChatGPT", BaseURL: srv.URL, Model: "gpt-5.3-codex"}
	cfg.Providers = []Provider{openaiProv, qwenProv, cgProv}
	cfg.TextProvider = openaiProv.ID
	cfg.TTSEngine = TTSAI
	cfg.TTSProvider = openaiProv.ID

	secrets := &cgMemSecrets{m: map[string][]byte{}}
	k, err := NewWithConfig(cfg, Options{Secrets: secrets})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := k.SaveProvider(openaiProv, "sk-openai-test"); err != nil {
		t.Fatal(err)
	}
	if _, err := k.SaveProvider(qwenProv, "sk-qwen-test"); err != nil {
		t.Fatal(err)
	}

	// OpenAI /v1/audio/speech
	res, err := k.SynthesizeSpeech(context.Background(), SynthesizeRequest{
		Text:  "Hello Myaoi",
		Voice: "nova",
		Rate:  1.25,
	})
	if err != nil {
		t.Fatalf("OpenAI SynthesizeSpeech: %v", err)
	}
	if string(res.Audio) != string(fakeMP3) {
		t.Fatalf("OpenAI audio = %q, want %q", res.Audio, fakeMP3)
	}
	if openaiBody["model"] != "gpt-4o-mini-tts" || openaiBody["voice"] != "nova" {
		t.Fatalf("unexpected OpenAI TTS payload: %+v", openaiBody)
	}

	// Qwen DashScope multimodal-generation
	qRes, err := k.SynthesizeSpeech(context.Background(), SynthesizeRequest{
		Text:       "你好喵译",
		ProviderID: qwenProv.ID,
		Voice:      "Cherry",
	})
	if err != nil {
		t.Fatalf("Qwen SynthesizeSpeech: %v", err)
	}
	if string(qRes.Audio) != string(fakeWAV) {
		t.Fatalf("Qwen audio = %q, want %q", qRes.Audio, fakeWAV)
	}

	// Unsupported provider (ChatGPT subscription) must return ErrProviderNoTTS
	_, err = k.SynthesizeSpeech(context.Background(), SynthesizeRequest{
		Text:       "blocked",
		ProviderID: cgProv.ID,
	})
	if !errors.Is(err, ErrProviderNoTTS) {
		t.Fatalf("expected ErrProviderNoTTS for KindChatGPT, got %v", err)
	}
}

func TestSpeakBlockPassThroughInFlowEngine(t *testing.T) {
	var spoken atomic.Value
	k, err := NewWithConfig(DefaultConfig(), Options{
		Secrets: &cgMemSecrets{m: map[string][]byte{}},
		Speak: func(ctx context.Context, req SpeakBlockRequest) error {
			spoken.Store(req.Text)
			return nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	flow := Flow{
		ID:      "custom.speak_test",
		Name:    "Speak Test",
		Input:   MediaText,
		Enabled: true,
		Stages: []FlowStage{
			{ID: "s1", Steps: []FlowStep{{ID: "trim", Block: "transform", Config: map[string]any{"op": "trim"}}}},
			{ID: "s2", Steps: []FlowStep{{ID: "read", Block: "speak", Config: map[string]any{"engine": "system"}}}},
		},
	}
	res, err := k.RunFlow(context.Background(), FlowRequest{
		Inline: &flow,
		Input:  FlowInput{Text: "  hello world  "},
	}, nil)
	if err != nil {
		t.Fatalf("RunFlow with speak block: %v", err)
	}
	if res.FinalText != "hello world" {
		t.Fatalf("FinalText = %q, want pass-through 'hello world'", res.FinalText)
	}
	if got, _ := spoken.Load().(string); got != "hello world" {
		t.Fatalf("spoken text = %q, want 'hello world'", got)
	}
}

func TestOpenRouterTTSSynthesisFishAudioGeminiAndPCM(t *testing.T) {
	if !ProviderSupportsAITTS(Provider{Kind: KindOpenRouter, BaseURL: "https://openrouter.ai/api/v1"}) {
		t.Fatal("KindOpenRouter must support AI TTS")
	}

	fakeMP3 := []byte("ID3-fish-audio-mp3")
	fakeWAV := []byte("RIFF-gemini-wav")
	fakePCM := []byte{0x01, 0x00, 0x02, 0x00, 0x03, 0x00, 0x04, 0x00}

	var lastBody map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/audio/speech/models"):
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{
				"data": [
					{
						"id": "fish-audio/s3-pro",
						"name": "Fish Audio: S3 Pro",
						"output_modalities": [{
							"type": "speech",
							"supported_parameters": {
								"voice": {"type": "unknown"},
								"response_format": {"type": "enum", "values": ["mp3", "pcm"]},
								"speed": {"type": "range", "min": 0.5, "max": 2}
							}
						}]
					},
					{
						"id": "google/gemini-3.8-flash-tts",
						"name": "Google: Gemini 3.8 Flash TTS",
						"output_modalities": [{
							"type": "speech",
							"supported_parameters": {
								"voice": {"type": "enum", "values": ["Zephyr", "Puck"]},
								"response_format": {"type": "enum", "values": ["pcm", "wav"]}
							}
						}]
					},
					{
						"id": "heygen/heygen-voice-1-turbo",
						"name": "HeyGen: Voice 1 Turbo",
						"output_modalities": [{
							"type": "speech",
							"supported_parameters": {
								"voice": {"type": "enum", "values": ["nadine"]},
								"response_format": {"type": "enum", "values": ["pcm"]}
							}
						}]
					},
					{
						"id": "qwen/qwen-audio-3.1-tts-next",
						"name": "Qwen: Qwen-Audio-3.1-TTS Next",
						"output_modalities": [{
							"type": "speech",
							"supported_parameters": {
								"voice": {"type": "unknown", "references": "excluded"},
								"response_format": {"type": "enum", "values": ["mp3", "pcm", "wav"]},
								"speed": {"type": "range", "min": 0.5, "max": 2}
							}
						}]
					}
				]
			}`))
		case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/audio/speech"):
			lastBody = nil
			_ = json.NewDecoder(r.Body).Decode(&lastBody)
			switch lastBody["model"] {
			case "google/gemini-3.8-flash-tts":
				w.Header().Set("Content-Type", "audio/wav")
				_, _ = w.Write(fakeWAV)
			case "heygen/heygen-voice-1-turbo":
				w.Header().Set("Content-Type", "audio/pcm")
				_, _ = w.Write(fakePCM)
			default:
				w.Header().Set("Content-Type", "audio/mpeg")
				_, _ = w.Write(fakeMP3)
			}
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	cfg := DefaultConfig()
	orProv := Provider{ID: "p-or", Kind: KindOpenRouter, Name: "OpenRouter", BaseURL: srv.URL + "/api/v1", Model: "openai/gpt-4o-mini"}
	cfg.Providers = []Provider{orProv}
	cfg.TextProvider = orProv.ID
	cfg.TTSEngine = TTSAI
	cfg.TTSProvider = orProv.ID

	k, err := NewWithConfig(cfg, Options{Secrets: &cgMemSecrets{m: map[string][]byte{}}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := k.SaveProvider(orProv, "sk-or-test"); err != nil {
		t.Fatal(err)
	}

	models, err := k.ListTTSModels(context.Background(), orProv.ID)
	if err != nil {
		t.Fatalf("ListTTSModels: %v", err)
	}
	if len(models) != 4 || models[0].ID != "fish-audio/s3-pro" || !models[3].VoiceExcluded {
		t.Fatalf("unexpected ListTTSModels result: %+v", models)
	}

	// 1. Default OpenRouter model uses fish-audio/s3-pro, omits voice when blank, omits speed at 1.0x.
	res, err := k.SynthesizeSpeech(context.Background(), SynthesizeRequest{
		Text: "Hello Fish Audio",
	})
	if err != nil {
		t.Fatalf("OpenRouter default Fish Audio synthesis: %v", err)
	}
	if res.Model != "fish-audio/s3-pro" || string(res.Audio) != string(fakeMP3) {
		t.Fatalf("unexpected Fish Audio result: model=%q audio=%q", res.Model, res.Audio)
	}
	if _, hasVoice := lastBody["voice"]; hasVoice {
		t.Fatalf("blank voice on fish-audio/s3-pro must omit voice field, got %+v", lastBody)
	}
	if _, hasSpeed := lastBody["speed"]; hasSpeed {
		t.Fatalf("1.0x speed on OpenRouter should omit speed field, got %+v", lastBody)
	}

	// 2. Non-1.0x speed on Fish Audio sends speed; explicit voice ID is forwarded.
	if _, err := k.SynthesizeSpeech(context.Background(), SynthesizeRequest{
		Text:  "Faster Fish Audio",
		Voice: "custom-fish-ref-id",
		Rate:  1.25,
	}); err != nil {
		t.Fatalf("Fish Audio 1.25x synthesis: %v", err)
	}
	if lastBody["voice"] != "custom-fish-ref-id" || lastBody["speed"] != 1.25 {
		t.Fatalf("expected custom voice & 1.25 speed, got %+v", lastBody)
	}

	// 3. Gemini TTS auto-switches response_format to wav, picks default Zephyr voice, and omits unsupported speed.
	gRes, err := k.SynthesizeSpeech(context.Background(), SynthesizeRequest{
		Text:  "Hello Gemini TTS",
		Model: "google/gemini-3.8-flash-tts",
		Rate:  1.25,
	})
	if err != nil {
		t.Fatalf("Gemini TTS synthesis: %v", err)
	}
	if gRes.Format != "wav" || lastBody["response_format"] != "wav" || lastBody["voice"] != "Zephyr" {
		t.Fatalf("unexpected Gemini TTS payload/result: body=%+v format=%q", lastBody, gRes.Format)
	}
	if _, hasSpeed := lastBody["speed"]; hasSpeed {
		t.Fatalf("Gemini TTS does not support speed, got %+v", lastBody)
	}

	// 4. PCM-only model (HeyGen) wraps raw 24kHz PCM into playable RIFF WAV.
	pRes, err := k.SynthesizeSpeech(context.Background(), SynthesizeRequest{
		Text:  "Hello HeyGen PCM",
		Model: "heygen/heygen-voice-1-turbo",
	})
	if err != nil {
		t.Fatalf("HeyGen PCM synthesis: %v", err)
	}
	if pRes.Format != "wav" || len(pRes.Audio) != 44+len(fakePCM) || string(pRes.Audio[:4]) != "RIFF" {
		t.Fatalf("expected 44-byte RIFF WAV wrapper around PCM, got format=%q len=%d", pRes.Format, len(pRes.Audio))
	}

	// 5. Voice-excluded model omits voice even if caller passed one.
	if _, err := k.SynthesizeSpeech(context.Background(), SynthesizeRequest{
		Text:  "Prompt-driven Qwen TTS",
		Model: "qwen/qwen-audio-3.1-tts-next",
		Voice: "stale-voice",
	}); err != nil {
		t.Fatalf("Qwen Next TTS synthesis: %v", err)
	}
	if _, hasVoice := lastBody["voice"]; hasVoice {
		t.Fatalf("voice-excluded model must omit voice, got %+v", lastBody)
	}
}
