package core

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	TTSSystem = "system"
	TTSAI     = "ai"

	TTSAutoOff    = "off"
	TTSAutoSource = "source"
	TTSAutoResult = "result"

	DefaultTTSRate = 1.0
)

var (
	ErrProviderNoTTS = errors.New("当前所选服务商不支持 AI 语音合成，请切换为系统离线语音或选择 OpenRouter / OpenAI / 通义千问 / 兼容 TTS 服务商")
	ErrEmptyTTSText  = errors.New("朗读文本不能为空")
)

// TTSSettings is the normalized speech readout configuration stored in Config.
type TTSSettings struct {
	Engine        string  `json:"engine"`                  // "system" | "ai"
	Provider      string  `json:"provider,omitempty"`      // provider ID for AI TTS
	Model         string  `json:"model,omitempty"`         // e.g. "gpt-4o-mini-tts", "qwen3-tts-flash"
	Voice         string  `json:"voice,omitempty"`         // "" (auto) or explicit voice name/ID
	Rate          float64 `json:"rate"`                    // 0.5..2.0 (default 1.0)
	AutoSpeak     string  `json:"autoSpeak,omitempty"`     // "off" | "source" | "result"
	CacheDisabled bool    `json:"cacheDisabled,omitempty"` // true disables local hashed audio cache
}

// CacheEnabled reports whether synthesized AI speech audio is cached locally.
func (s TTSSettings) CacheEnabled() bool { return !s.CacheDisabled }

func NormalizeTTSEngine(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case TTSAI:
		return TTSAI
	default:
		return TTSSystem
	}
}

func NormalizeTTSRate(rate float64) float64 {
	if rate <= 0 {
		return DefaultTTSRate
	}
	if rate < 0.5 {
		return 0.5
	}
	if rate > 2.0 {
		return 2.0
	}
	return rate
}

func NormalizeTTSAutoSpeak(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case TTSAutoSource:
		return TTSAutoSource
	case TTSAutoResult:
		return TTSAutoResult
	default:
		return TTSAutoOff
	}
}

func (c Config) EffectiveTTSSettings() TTSSettings {
	return TTSSettings{
		Engine:        NormalizeTTSEngine(c.TTSEngine),
		Provider:      strings.TrimSpace(c.TTSProvider),
		Model:         strings.TrimSpace(c.TTSModel),
		Voice:         strings.TrimSpace(c.TTSVoice),
		Rate:          NormalizeTTSRate(c.TTSRate),
		AutoSpeak:     NormalizeTTSAutoSpeak(c.TTSAutoSpeak),
		CacheDisabled: c.TTSCacheDisabled,
	}
}

func defaultAITTSModelForProvider(p Provider) string {
	if isQwenDashScopeTTS(p) {
		return "qwen3-tts-flash"
	}
	if isOpenRouterTTS(p) {
		return "fish-audio/s3-pro"
	}
	return "gpt-4o-mini-tts"
}

// TTSModelInfo describes one speech synthesis model and its supported parameters.
type TTSModelInfo struct {
	ID            string   `json:"id"`
	Name          string   `json:"name,omitempty"`
	Free          bool     `json:"free,omitempty"`
	Voices        []string `json:"voices,omitempty"`
	VoiceExcluded bool     `json:"voiceExcluded,omitempty"`
	Formats       []string `json:"formats,omitempty"`
	SupportsSpeed bool     `json:"supportsSpeed"`
}

func isOpenRouterTTS(p Provider) bool {
	if p.Kind == KindOpenRouter {
		return true
	}
	return strings.Contains(strings.ToLower(p.BaseURL), "openrouter.ai")
}

// ProviderSupportsAITTS reports whether p can serve an official AI TTS API
// (OpenRouter /api/v1/audio/speech, OpenAI /v1/audio/speech compatible, or
// Qwen DashScope official TTS).
func ProviderSupportsAITTS(p Provider) bool {
	if isOpenRouterTTS(p) {
		return true
	}
	switch p.Kind {
	case KindOpenAI, KindOpenRouter, KindQwen, KindCustom, KindMagpie, KindOllama, KindLMStudio:
		return true
	default:
		return false
	}
}

func RecommendedTTSModels(kind string) []string {
	switch kind {
	case KindQwen:
		return []string{"qwen3-tts-flash", "qwen-tts"}
	case KindOpenRouter:
		return []string{
			"fish-audio/s3-pro",
			"fish-audio/s3-pro:free",
			"fish-audio/s2.1-pro",
			"fish-audio/s2.1-pro-free:free",
			"fish-audio/s1",
			"fish-audio/drama-3",
			"qwen/qwen-audio-3.1-tts-flash",
			"stepfun/stepaudio-3-tts",
			"elevenlabs/eleven-v4-turbo",
			"elevenlabs/eleven-flash-v2.5",
			"google/gemini-3.8-flash-tts",
			"minimax/speech-2.8-turbo",
			"x-ai/grok-voice-tts-1.0",
			"hexgrad/kokoro-82m",
		}
	default:
		return []string{"gpt-4o-mini-tts", "tts-1", "tts-1-hd"}
	}
}

func RecommendedTTSVoices(kind string) []string {
	return RecommendedTTSVoicesForModel(kind, "")
}

func RecommendedTTSVoicesForModel(kind, model string) []string {
	switch kind {
	case KindQwen:
		return []string{"Cherry", "Serena", "Ethan", "Chelsie"}
	case KindOpenRouter:
		m := strings.ToLower(strings.TrimSpace(model))
		switch {
		case m == "", strings.HasPrefix(m, "fish-audio/"), m == "qwen/qwen-audio-3.1-tts-next", m == "bytedance-seed/seed-audio-1-0":
			return nil
		case strings.HasPrefix(m, "stepfun/"):
			return []string{"lively-girl", "livelybreezy-female", "elegantgentle-female", "magnetic-voiced-male", "vibrant-youth", "soft-spoken-gentleman", "zixinnansheng"}
		case strings.HasPrefix(m, "qwen/qwen3-tts"):
			return []string{"vivian", "serena", "uncle_fu", "dylan", "eric", "ryan"}
		case strings.HasPrefix(m, "qwen/"):
			return []string{"longanhuan_v3.1", "longanlingxin_v3.1", "longanfengyue_v3.1", "xunanchuan_v3.1", "yuxiaoyun_v3.1", "qiaoxiaojiao_v3.1"}
		case strings.HasPrefix(m, "elevenlabs/"):
			return []string{"george", "sarah", "adam", "alice", "bella", "bill", "chris", "daniel", "jessica", "lily"}
		case strings.HasPrefix(m, "google/gemini-"):
			return []string{"Zephyr", "Puck", "Charon", "Kore", "Fenrir", "Leda", "Aoede"}
		case strings.HasPrefix(m, "minimax/"):
			return []string{"English_expressive_narrator", "English_radiant_girl", "English_magnetic_voiced_man"}
		case strings.HasPrefix(m, "x-ai/"):
			return []string{"eve", "ara", "rex", "sal", "leo"}
		case strings.HasPrefix(m, "hexgrad/kokoro"):
			return []string{"af_alloy", "af_bella", "af_heart", "af_jessica", "af_kore"}
		case strings.HasPrefix(m, "mistralai/voxtral"):
			return []string{"en_paul_neutral", "en_paul_happy", "en_paul_confident", "en_paul_excited"}
		case strings.HasPrefix(m, "openai/"):
			return []string{"nova", "alloy", "coral", "ash", "sage", "shimmer", "echo", "onyx"}
		default:
			return nil
		}
	default:
		return []string{"nova", "alloy", "coral", "ash", "sage", "shimmer", "echo", "onyx"}
	}
}

func inferOpenRouterTTSSpec(model string) TTSModelInfo {
	m := strings.ToLower(strings.TrimSpace(model))
	spec := TTSModelInfo{
		ID:            model,
		Free:          strings.HasSuffix(m, ":free"),
		Voices:        RecommendedTTSVoicesForModel(KindOpenRouter, model),
		VoiceExcluded: m == "qwen/qwen-audio-3.1-tts-next",
		Formats:       []string{"mp3", "pcm"},
		SupportsSpeed: true,
	}
	switch {
	case strings.HasPrefix(m, "google/gemini-"):
		spec.Formats = []string{"wav", "pcm"}
		spec.SupportsSpeed = false
	case strings.HasPrefix(m, "heygen/"):
		spec.Formats = []string{"pcm"}
		spec.SupportsSpeed = false
	case strings.HasPrefix(m, "elevenlabs/eleven-v4"), strings.HasPrefix(m, "assemblyai/"), strings.HasPrefix(m, "mistralai/voxtral"):
		spec.SupportsSpeed = false
	}
	return spec
}

func cloneTTSModelInfos(in []TTSModelInfo) []TTSModelInfo {
	if len(in) == 0 {
		return nil
	}
	out := make([]TTSModelInfo, len(in))
	for i, m := range in {
		out[i] = TTSModelInfo{
			ID:            m.ID,
			Name:          m.Name,
			Free:          m.Free,
			Voices:        append([]string(nil), m.Voices...),
			VoiceExcluded: m.VoiceExcluded,
			Formats:       append([]string(nil), m.Formats...),
			SupportsSpeed: m.SupportsSpeed,
		}
	}
	return out
}

func ttsCacheKey(baseURL string) string {
	return strings.TrimRight(strings.ToLower(strings.TrimSpace(baseURL)), "/")
}

func (c *Core) cachedTTSModelInfo(baseURL, model string) (TTSModelInfo, bool) {
	c.ttsModelsMu.RLock()
	list := c.ttsModelsCache[ttsCacheKey(baseURL)]
	c.ttsModelsMu.RUnlock()
	for _, m := range list {
		if strings.EqualFold(m.ID, model) {
			return m, true
		}
	}
	return TTSModelInfo{}, false
}

// ListTTSModels discovers speech synthesis models for providerID. For OpenRouter
// it queries GET /audio/speech/models and caches per-model voice/format/speed
// capabilities for subsequent SynthesizeSpeech calls.
func (c *Core) ListTTSModels(ctx context.Context, providerID string) ([]TTSModelInfo, error) {
	cfg := c.store.Snapshot().Config
	var (
		p  Provider
		ok bool
	)
	if pid := strings.TrimSpace(providerID); pid != "" {
		p, ok = cfg.ProviderExact(pid)
		if !ok {
			return nil, ErrProviderNotFound
		}
	} else {
		p, ok = cfg.Provider("")
		if !ok {
			return nil, ErrNoProvider
		}
	}
	if !ProviderSupportsAITTS(p) {
		return nil, ErrProviderNoTTS
	}
	if !isOpenRouterTTS(p) {
		recs := RecommendedTTSModels(p.Kind)
		voices := RecommendedTTSVoices(p.Kind)
		out := make([]TTSModelInfo, 0, len(recs))
		for _, id := range recs {
			out = append(out, TTSModelInfo{
				ID:            id,
				Voices:        append([]string(nil), voices...),
				Formats:       []string{"mp3", "wav"},
				SupportsSpeed: p.Kind != KindQwen,
			})
		}
		return out, nil
	}
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint(p.BaseURL, "/audio/speech/models"), nil)
	if err != nil {
		return nil, err
	}
	httpReq.Header.Set("HTTP-Referer", "https://myaoi.ayuilos.me")
	httpReq.Header.Set("X-Title", "Myaoi")
	authorize(httpReq, p.Kind, c.store.apiKey(p))
	resp, err := c.engine.client.Do(httpReq)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, httpError(resp)
	}
	var env struct {
		Data []struct {
			ID               string `json:"id"`
			Name             string `json:"name"`
			OutputModalities []struct {
				Type                string `json:"type"`
				SupportedParameters struct {
					Voice struct {
						Type       string   `json:"type"`
						Values     []string `json:"values"`
						References string   `json:"references"`
					} `json:"voice"`
					ResponseFormat struct {
						Values []string `json:"values"`
					} `json:"response_format"`
					Speed json.RawMessage `json:"speed"`
				} `json:"supported_parameters"`
			} `json:"output_modalities"`
		} `json:"data"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 8<<20)).Decode(&env); err != nil {
		return nil, err
	}
	out := make([]TTSModelInfo, 0, len(env.Data))
	for _, m := range env.Data {
		id := strings.TrimSpace(m.ID)
		if id == "" {
			continue
		}
		info := TTSModelInfo{
			ID:   id,
			Name: strings.TrimSpace(m.Name),
			Free: strings.HasSuffix(strings.ToLower(id), ":free"),
		}
		for _, om := range m.OutputModalities {
			if om.Type != "" && om.Type != "speech" {
				continue
			}
			sp := om.SupportedParameters
			if len(sp.Voice.Values) > 0 {
				info.Voices = append([]string(nil), sp.Voice.Values...)
			}
			if strings.EqualFold(strings.TrimSpace(sp.Voice.References), "excluded") {
				info.VoiceExcluded = true
			}
			if len(sp.ResponseFormat.Values) > 0 {
				info.Formats = append([]string(nil), sp.ResponseFormat.Values...)
			}
			trimmedSpeed := strings.TrimSpace(string(sp.Speed))
			info.SupportsSpeed = trimmedSpeed != "" && trimmedSpeed != "null" && trimmedSpeed != "{}"
			break
		}
		out = append(out, info)
	}
	c.ttsModelsMu.Lock()
	if c.ttsModelsCache == nil {
		c.ttsModelsCache = map[string][]TTSModelInfo{}
	}
	c.ttsModelsCache[ttsCacheKey(p.BaseURL)] = cloneTTSModelInfos(out)
	c.ttsModelsMu.Unlock()
	return cloneTTSModelInfos(out), nil
}

func wrapPCM16LEToWAV(pcm []byte, sampleRate int) []byte {
	if sampleRate <= 0 {
		sampleRate = 24000
	}
	if len(pcm)%2 == 1 {
		pcm = pcm[:len(pcm)-1]
	}
	const maxPCM = math.MaxUint32 - 36
	if uint64(len(pcm)) > maxPCM {
		pcm = pcm[:maxPCM&^1]
	}
	const (
		numChannels   = 1
		bitsPerSample = 16
	)
	byteRate := sampleRate * numChannels * (bitsPerSample / 8)
	blockAlign := numChannels * (bitsPerSample / 8)
	dataSize := len(pcm)
	out := make([]byte, 44+dataSize)
	copy(out[0:4], "RIFF")
	binary.LittleEndian.PutUint32(out[4:8], uint32(36+dataSize))
	copy(out[8:12], "WAVE")
	copy(out[12:16], "fmt ")
	binary.LittleEndian.PutUint32(out[16:20], 16)
	binary.LittleEndian.PutUint16(out[20:22], 1)
	binary.LittleEndian.PutUint16(out[22:24], numChannels)
	binary.LittleEndian.PutUint32(out[24:28], uint32(sampleRate))
	binary.LittleEndian.PutUint32(out[28:32], uint32(byteRate))
	binary.LittleEndian.PutUint16(out[32:34], uint16(blockAlign))
	binary.LittleEndian.PutUint16(out[34:36], bitsPerSample)
	copy(out[36:40], "data")
	binary.LittleEndian.PutUint32(out[40:44], uint32(dataSize))
	copy(out[44:], pcm)
	return out
}

// DetectSpeechLangBCP47 infers a BCP-47 speech language tag from Unicode script
// distribution so offline system TTS picks an appropriate native voice even
// when the UI language differs from the spoken text.
func DetectSpeechLangBCP47(text string) string {
	var han, kana, hangul, cyrillic, latin int
	var frHint, deHint, esHint int
	for _, r := range text {
		switch {
		case (r >= 0x3040 && r <= 0x309F) || (r >= 0x30A0 && r <= 0x30FF):
			kana++
		case (r >= 0xAC00 && r <= 0xD7AF) || (r >= 0x1100 && r <= 0x11FF):
			hangul++
		case r >= 0x4E00 && r <= 0x9FFF:
			han++
		case r >= 0x0400 && r <= 0x04FF:
			cyrillic++
		case unicode.IsLetter(r):
			latin++
			switch r {
			case 'é', 'è', 'ê', 'ë', 'ç', 'œ', 'à', 'ù', 'î', 'ô':
				frHint++
			case 'ä', 'ö', 'ü', 'ß', 'Ä', 'Ö', 'Ü':
				deHint++
			case 'ñ', '¿', '¡', 'á', 'í', 'ó', 'ú':
				esHint++
			}
		}
	}
	switch {
	case kana > 0:
		return "ja-JP"
	case hangul > 0:
		return "ko-KR"
	case han > 0 && han*3 >= latin:
		return "zh-CN"
	case cyrillic > 0 && cyrillic >= latin:
		return "ru-RU"
	case deHint > 0 && deHint >= frHint && deHint >= esHint:
		return "de-DE"
	case esHint > 0 && esHint >= frHint:
		return "es-ES"
	case frHint > 0:
		return "fr-FR"
	default:
		return "en-US"
	}
}

// IsShortAutoSpeakText reports whether text qualifies as a short word/phrase
// lookup eligible for optional auto-pronunciation.
func IsShortAutoSpeakText(text string) bool {
	s := strings.TrimSpace(text)
	if s == "" || strings.Contains(s, "\n") || strings.Contains(s, "\r") {
		return false
	}
	fields := strings.Fields(s)
	if len(fields) > 5 {
		return false
	}
	if len(fields) == 1 {
		return utf8.RuneCountInString(s) <= 24
	}
	return utf8.RuneCountInString(s) <= 48
}

// SynthesizeRequest configures one official cloud/local AI TTS synthesis call.
type SynthesizeRequest struct {
	Text       string
	ProviderID string
	Model      string
	Voice      string
	Rate       float64
	Format     string // "mp3" (default) | "wav"
}

// SynthesizeResult holds the synthesized audio bytes and metadata.
type SynthesizeResult struct {
	Audio      []byte
	Format     string // "mp3" | "wav"
	MIME       string
	ProviderID string
	Model      string
	Voice      string
	Cached     bool
}

// SpeakBlockRequest is handed to core.Options.Speak when a pipeline executes a
// TrustSafe "speak" block.
type SpeakBlockRequest struct {
	StepID     string
	Text       string
	Engine     string
	ProviderID string
	Voice      string
	Rate       float64
	Source     SourceContext
}

// SpeakFunc is the host-provided audio playback hook for the "speak" block.
type SpeakFunc func(ctx context.Context, req SpeakBlockRequest) error

func isQwenDashScopeTTS(p Provider) bool {
	if p.Kind == KindQwen {
		return true
	}
	return strings.Contains(strings.ToLower(p.BaseURL), "dashscope.aliyuncs.com")
}

func dashScopeTTSEndpoint(baseURL string) string {
	b := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	for _, suf := range []string{"/compatible-mode/v1", "/compatible-mode", "/v1"} {
		if strings.HasSuffix(strings.ToLower(b), suf) {
			b = b[:len(b)-len(suf)]
			break
		}
	}
	if b == "" {
		b = "https://dashscope.aliyuncs.com"
	}
	return b + "/api/v1/services/aigc/multimodal-generation/generation"
}

func sniffAudioFormat(data []byte, fallback string) (format, mime string) {
	if len(data) >= 4 && string(data[:4]) == "RIFF" {
		return "wav", "audio/wav"
	}
	if len(data) >= 3 && string(data[:3]) == "ID3" {
		return "mp3", "audio/mpeg"
	}
	if len(data) >= 2 && data[0] == 0xFF && (data[1]&0xE0) == 0xE0 {
		return "mp3", "audio/mpeg"
	}
	if strings.EqualFold(fallback, "wav") {
		return "wav", "audio/wav"
	}
	return "mp3", "audio/mpeg"
}

func scrubKnownSecrets(text string, secrets []string) string {
	if text == "" || len(secrets) == 0 {
		return text
	}
	out := text
	for _, s := range secrets {
		if len(s) >= 8 && strings.Contains(out, s) {
			out = strings.ReplaceAll(out, s, "[REDACTED]")
		}
	}
	return out
}

// SynthesizeSpeech converts text to audio using an official AI TTS provider
// (OpenAI /v1/audio/speech compatible or Qwen DashScope official TTS).
func (c *Core) SynthesizeSpeech(ctx context.Context, req SynthesizeRequest) (SynthesizeResult, error) {
	text := strings.TrimSpace(req.Text)
	if text == "" {
		return SynthesizeResult{}, ErrEmptyTTSText
	}
	cfg := c.store.Snapshot().Config
	ttsCfg := cfg.EffectiveTTSSettings()

	provID := strings.TrimSpace(req.ProviderID)
	explicitProv := provID != ""
	if provID == "" {
		provID = ttsCfg.Provider
	}
	if provID == "" {
		provID = cfg.TextProvider
	}
	var (
		p  Provider
		ok bool
	)
	if explicitProv {
		p, ok = cfg.ProviderExact(provID)
		if !ok {
			return SynthesizeResult{}, ErrProviderNotFound
		}
	} else {
		p, ok = cfg.Provider(provID)
		if !ok {
			return SynthesizeResult{}, ErrNoProvider
		}
	}
	if !ProviderSupportsAITTS(p) {
		return SynthesizeResult{}, ErrProviderNoTTS
	}

	chatReq, err := c.engine.prepareRequest(ctx, p)
	if err != nil {
		return SynthesizeResult{}, err
	}
	if !IsOnDeviceLocalProvider(p) {
		text = scrubKnownSecrets(text, c.activeSecretValues())
	}

	model := strings.TrimSpace(req.Model)
	if model == "" {
		model = ttsCfg.Model
	}
	voice := strings.TrimSpace(req.Voice)
	if voice == "" {
		voice = ttsCfg.Voice
	}
	rate := NormalizeTTSRate(req.Rate)
	if req.Rate <= 0 {
		rate = ttsCfg.Rate
	}
	format := strings.ToLower(strings.TrimSpace(req.Format))
	if format != "wav" && format != "mp3" {
		format = "mp3"
	}

	var (
		effectiveModel  string
		effectiveVoice  string
		serverSpeedKey  string
		cacheReqFormat  string
		synthesizeFn    func() (SynthesizeResult, error)
	)
	switch {
	case isQwenDashScopeTTS(p):
		if model == "" {
			model = defaultAITTSModelForProvider(p)
		}
		if voice == "" {
			voice = "Cherry"
		}
		effectiveModel, effectiveVoice, serverSpeedKey, cacheReqFormat = model, voice, "1.000", format
		synthesizeFn = func() (SynthesizeResult, error) {
			return c.synthesizeQwenTTS(ctx, p, chatReq.APIKey, model, voice, text)
		}
	case isOpenRouterTTS(p):
		if model == "" {
			model = defaultAITTSModelForProvider(p)
		}
		spec, hasSpec := c.cachedTTSModelInfo(p.BaseURL, model)
		if !hasSpec {
			spec = inferOpenRouterTTSSpec(model)
		}
		reqFormat := pickOpenRouterAudioFormat(format, spec.Formats)
		reqVoice := strings.TrimSpace(voice)
		if spec.VoiceExcluded {
			reqVoice = ""
		} else if len(spec.Voices) > 0 && (reqVoice == "" || !slices.Contains(spec.Voices, reqVoice)) {
			reqVoice = spec.Voices[0]
		}
		speedKey := "1.000"
		if spec.SupportsSpeed && math.Abs(rate-1.0) > 1e-6 {
			speedKey = strconv.FormatFloat(rate, 'f', 3, 64)
		}
		effectiveModel, effectiveVoice, serverSpeedKey, cacheReqFormat = model, reqVoice, speedKey, reqFormat
		synthesizeFn = func() (SynthesizeResult, error) {
			return c.synthesizeOpenRouterTTS(ctx, p, chatReq, model, voice, rate, format, text)
		}
	default:
		if model == "" {
			model = defaultAITTSModelForProvider(p)
		}
		if voice == "" {
			voice = "nova"
		}
		speedKey := "1.000"
		if math.Abs(rate-1.0) > 1e-6 {
			speedKey = strconv.FormatFloat(rate, 'f', 3, 64)
		}
		effectiveModel, effectiveVoice, serverSpeedKey, cacheReqFormat = model, voice, speedKey, format
		synthesizeFn = func() (SynthesizeResult, error) {
			return c.synthesizeOpenAITTS(ctx, p, chatReq, model, voice, rate, format, text)
		}
	}

	cacheEnabled := ttsCfg.CacheEnabled() && c.ttsCache != nil
	cacheKey := ""
	if cacheEnabled {
		cacheKey = ttsAudioCacheKey(
			p.Kind,
			strings.TrimRight(strings.TrimSpace(p.BaseURL), "/"),
			effectiveModel,
			effectiveVoice,
			serverSpeedKey,
			cacheReqFormat,
			text,
		)
		if audio, cachedFmt, ok := c.ttsCache.Get(cacheKey); ok {
			mime := "audio/mpeg"
			if cachedFmt == "wav" {
				mime = "audio/wav"
			}
			return SynthesizeResult{
				Audio:      audio,
				Format:     cachedFmt,
				MIME:       mime,
				ProviderID: p.ID,
				Model:      effectiveModel,
				Voice:      effectiveVoice,
				Cached:     true,
			}, nil
		}
	}

	res, err := synthesizeFn()
	if err != nil {
		return SynthesizeResult{}, err
	}
	if cacheEnabled && len(res.Audio) > 0 {
		c.ttsCache.Put(cacheKey, res.Format, res.Audio)
	}
	return res, nil
}

func pickOpenRouterAudioFormat(want string, supported []string) string {
	if len(supported) == 0 {
		return want
	}
	if slices.Contains(supported, want) {
		return want
	}
	for _, cand := range []string{"mp3", "wav", "pcm"} {
		if slices.Contains(supported, cand) {
			return cand
		}
	}
	return supported[0]
}

func isRawAudioContainer(data []byte) bool {
	if len(data) >= 4 && string(data[:4]) == "RIFF" {
		return true
	}
	if len(data) >= 3 && string(data[:3]) == "ID3" {
		return true
	}
	if len(data) >= 2 && data[0] == 0xFF && (data[1]&0xE0) == 0xE0 {
		return true
	}
	return false
}

func (c *Core) synthesizeOpenRouterTTS(ctx context.Context, p Provider, chatReq ChatRequest, model, voice string, rate float64, format, text string) (SynthesizeResult, error) {
	spec, ok := c.cachedTTSModelInfo(p.BaseURL, model)
	if !ok {
		spec = inferOpenRouterTTSSpec(model)
	}
	reqFormat := pickOpenRouterAudioFormat(format, spec.Formats)
	reqVoice := strings.TrimSpace(voice)
	if spec.VoiceExcluded {
		reqVoice = ""
	} else if len(spec.Voices) > 0 {
		if reqVoice == "" || !slices.Contains(spec.Voices, reqVoice) {
			reqVoice = spec.Voices[0]
		}
	}

	payload := map[string]any{
		"model":           model,
		"input":           text,
		"response_format": reqFormat,
	}
	if reqVoice != "" {
		payload["voice"] = reqVoice
	}
	if spec.SupportsSpeed && math.Abs(rate-1.0) > 1e-6 {
		payload["speed"] = rate
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return SynthesizeResult{}, err
	}
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint(p.BaseURL, "/audio/speech"), bytes.NewReader(body))
	if err != nil {
		return SynthesizeResult{}, err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("HTTP-Referer", "https://myaoi.ayuilos.me")
	httpReq.Header.Set("X-Title", "Myaoi")
	authorize(httpReq, p.Kind, chatReq.APIKey)
	for k, v := range chatReq.Headers {
		httpReq.Header.Set(k, v)
	}
	resp, err := c.engine.client.Do(httpReq)
	if err != nil {
		return SynthesizeResult{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return SynthesizeResult{}, httpError(resp)
	}
	audio, err := io.ReadAll(io.LimitReader(resp.Body, (32<<20)+1))
	if err != nil {
		return SynthesizeResult{}, err
	}
	if len(audio) > 32<<20 {
		return SynthesizeResult{}, errors.New("TTS 音频响应超过 32 MiB 上限")
	}
	if len(audio) == 0 {
		return SynthesizeResult{}, errors.New("TTS 服务未返回音频数据")
	}
	ct := strings.ToLower(resp.Header.Get("Content-Type"))
	if (reqFormat == "pcm" || strings.Contains(ct, "pcm") || strings.Contains(ct, "l16")) && !isRawAudioContainer(audio) {
		if len(audio) < 2 {
			return SynthesizeResult{}, errors.New("TTS 服务返回的 PCM 音频数据不完整")
		}
		audio = wrapPCM16LEToWAV(audio, 24000)
		return SynthesizeResult{
			Audio:      audio,
			Format:     "wav",
			MIME:       "audio/wav",
			ProviderID: p.ID,
			Model:      model,
			Voice:      reqVoice,
		}, nil
	}
	f, m := sniffAudioFormat(audio, reqFormat)
	return SynthesizeResult{
		Audio:      audio,
		Format:     f,
		MIME:       m,
		ProviderID: p.ID,
		Model:      model,
		Voice:      reqVoice,
	}, nil
}

func (c *Core) synthesizeOpenAITTS(ctx context.Context, p Provider, chatReq ChatRequest, model, voice string, rate float64, format, text string) (SynthesizeResult, error) {
	payload := map[string]any{
		"model":           model,
		"input":           text,
		"voice":           voice,
		"speed":           rate,
		"response_format": format,
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return SynthesizeResult{}, err
	}
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint(p.BaseURL, "/audio/speech"), bytes.NewReader(body))
	if err != nil {
		return SynthesizeResult{}, err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	authorize(httpReq, p.Kind, chatReq.APIKey)
	for k, v := range chatReq.Headers {
		httpReq.Header.Set(k, v)
	}
	resp, err := c.engine.client.Do(httpReq)
	if err != nil {
		return SynthesizeResult{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return SynthesizeResult{}, httpError(resp)
	}
	audio, err := io.ReadAll(io.LimitReader(resp.Body, 32<<20))
	if err != nil {
		return SynthesizeResult{}, err
	}
	if len(audio) == 0 {
		return SynthesizeResult{}, errors.New("TTS 服务未返回音频数据")
	}
	f, m := sniffAudioFormat(audio, format)
	return SynthesizeResult{
		Audio:      audio,
		Format:     f,
		MIME:       m,
		ProviderID: p.ID,
		Model:      model,
		Voice:      voice,
	}, nil
}

func (c *Core) synthesizeQwenTTS(ctx context.Context, p Provider, apiKey, model, voice, text string) (SynthesizeResult, error) {
	payload := map[string]any{
		"model": model,
		"input": map[string]any{
			"text": text,
		},
		"parameters": map[string]any{
			"voice":         voice,
			"language_type": "Auto",
		},
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return SynthesizeResult{}, err
	}
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, dashScopeTTSEndpoint(p.BaseURL), bytes.NewReader(body))
	if err != nil {
		return SynthesizeResult{}, err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("User-Agent", DefaultUserAgent)
	if apiKey != "" {
		httpReq.Header.Set("Authorization", "Bearer "+apiKey)
	}
	resp, err := c.engine.client.Do(httpReq)
	if err != nil {
		return SynthesizeResult{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return SynthesizeResult{}, httpError(resp)
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
	if err != nil {
		return SynthesizeResult{}, err
	}
	var env struct {
		Code    string `json:"code"`
		Message string `json:"message"`
		Output  struct {
			Audio struct {
				URL  string `json:"url"`
				Data string `json:"data"`
			} `json:"audio"`
		} `json:"output"`
	}
	if err := json.Unmarshal(raw, &env); err != nil {
		return SynthesizeResult{}, fmt.Errorf("解析通义千问 TTS 响应失败：%w", err)
	}
	if env.Code != "" && env.Output.Audio.Data == "" && env.Output.Audio.URL == "" {
		return SynthesizeResult{}, fmt.Errorf("通义千问 TTS 失败：%s", env.Message)
	}
	var audio []byte
	if env.Output.Audio.Data != "" {
		audio, err = base64.StdEncoding.DecodeString(strings.TrimSpace(env.Output.Audio.Data))
		if err != nil {
			return SynthesizeResult{}, fmt.Errorf("解码通义千问音频失败：%w", err)
		}
	} else if u := strings.TrimSpace(env.Output.Audio.URL); u != "" {
		if err := validateRemoteAudioURL(u); err != nil {
			return SynthesizeResult{}, err
		}
		dlReq, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
		if err != nil {
			return SynthesizeResult{}, err
		}
		dlResp, err := c.engine.client.Do(dlReq)
		if err != nil {
			return SynthesizeResult{}, err
		}
		defer dlResp.Body.Close()
		if dlResp.StatusCode != http.StatusOK {
			return SynthesizeResult{}, fmt.Errorf("下载通义千问音频失败（HTTP %d）", dlResp.StatusCode)
		}
		audio, err = io.ReadAll(io.LimitReader(dlResp.Body, 32<<20))
		if err != nil {
			return SynthesizeResult{}, err
		}
	}
	if len(audio) == 0 {
		return SynthesizeResult{}, errors.New("通义千问 TTS 未返回音频内容")
	}
	f, m := sniffAudioFormat(audio, "wav")
	return SynthesizeResult{
		Audio:      audio,
		Format:     f,
		MIME:       m,
		ProviderID: p.ID,
		Model:      model,
		Voice:      voice,
	}, nil
}

func validateSpeakParams(cfg map[string]any) error {
	if r := strings.TrimSpace(stringParam(cfg, "rate")); r != "" {
		v, err := strconv.ParseFloat(r, 64)
		if err != nil || v < 0.5 || v > 2.0 {
			return errors.New("rate 必须是 0.5 到 2.0 之间的数字")
		}
	}
	return nil
}

func handleSpeakBlock(ctx context.Context, in BlockInput) (string, error) {
	if strings.TrimSpace(in.Text) == "" {
		return in.Text, nil
	}
	if in.Speak != nil {
		rate := 0.0
		if r := strings.TrimSpace(stringParam(in.Params, "rate")); r != "" {
			if v, err := strconv.ParseFloat(r, 64); err == nil {
				rate = v
			}
		}
		if err := in.Speak(ctx, SpeakBlockRequest{
			StepID:     in.StepID,
			Text:       in.Text,
			Engine:     strings.TrimSpace(stringParam(in.Params, "engine")),
			ProviderID: in.ProviderID,
			Voice:      strings.TrimSpace(stringParam(in.Params, "voice")),
			Rate:       rate,
			Source:     in.Source,
		}); err != nil {
			return "", err
		}
	}
	return in.Text, nil
}

func validateRemoteAudioURL(raw string) error {
	u, err := url.Parse(raw)
	if err != nil || !strings.EqualFold(u.Scheme, "https") {
		return errors.New("通义千问 TTS 返回了非法的音频下载链接")
	}
	host := strings.ToLower(strings.TrimSpace(u.Hostname()))
	if host == "" || host == "localhost" || strings.HasSuffix(host, ".local") || strings.HasSuffix(host, ".internal") {
		return errors.New("通义千问 TTS 返回了受限的内网音频链接")
	}
	if ip := net.ParseIP(host); ip != nil {
		if ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsUnspecified() {
			return errors.New("通义千问 TTS 返回了受限的内网音频链接")
		}
	}
	return nil
}
