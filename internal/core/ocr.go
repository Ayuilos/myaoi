package core

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"io"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"sync"
)

// OCRProtocol selects how AI screenshot OCR requests are formatted and sent.
type OCRProtocol string

const (
	OCRProtocolAuto        OCRProtocol = "auto"
	OCRProtocolChat        OCRProtocol = "chat"
	OCRProtocolMistral     OCRProtocol = "mistral"
	OCRProtocolZhipuLayout OCRProtocol = "zhipu_layout"
)

// NormalizeOCRProtocol maps empty or unknown protocol strings to OCRProtocolAuto.
func NormalizeOCRProtocol(raw string) OCRProtocol {
	switch OCRProtocol(strings.TrimSpace(strings.ToLower(raw))) {
	case OCRProtocolChat:
		return OCRProtocolChat
	case OCRProtocolMistral:
		return OCRProtocolMistral
	case OCRProtocolZhipuLayout:
		return OCRProtocolZhipuLayout
	default:
		return OCRProtocolAuto
	}
}

// ValidOCRProtocol reports whether raw is a recognized OCRProtocol value
// (including empty string as an alias for auto).
func ValidOCRProtocol(raw string) bool {
	switch OCRProtocol(strings.TrimSpace(strings.ToLower(raw))) {
	case "", OCRProtocolAuto, OCRProtocolChat, OCRProtocolMistral, OCRProtocolZhipuLayout:
		return true
	default:
		return false
	}
}

// OCRModelProfile describes how a given provider+model should be invoked for OCR.
type OCRModelProfile struct {
	Family         string
	Dedicated      bool
	Protocol       OCRProtocol
	DefaultPrompt  string
	StripGrounding bool
	LocalOnDevice  bool
}

// IsOnDeviceLocalProvider reports whether p executes inference strictly on this
// machine (Ollama or LM Studio on loopback). Local cloud-forwarding gateways
// such as Magpie return false because images still leave the device.
func IsOnDeviceLocalProvider(p Provider) bool {
	return (p.Kind == KindOllama || p.Kind == KindLMStudio) && IsLoopbackBaseURL(p.BaseURL)
}

func isZhipuCloudEndpoint(p Provider) bool {
	base := strings.ToLower(strings.TrimSpace(p.BaseURL))
	cid := strings.ToLower(strings.TrimSpace(p.CatalogID))
	return strings.Contains(base, "bigmodel.cn") ||
		strings.Contains(base, "api.z.ai") ||
		cid == "zhipuai" ||
		cid == "zhipuai-coding-plan"
}

// IsDedicatedOCRModel reports whether modelID names a specialized OCR / document
// parsing model (as opposed to a general-purpose multimodal chat model).
func IsDedicatedOCRModel(modelID string) bool {
	id := strings.ToLower(strings.TrimSpace(modelID))
	if id == "" {
		return false
	}
	for _, sub := range []string{
		"mistral-ocr",
		"glm-ocr", "glm_ocr",
		"deepseek-ocr", "deepseek_ocr",
		"paddleocr",
		"dots.ocr", "dots-ocr", "dots.mocr",
		"olmocr",
		"lightonocr",
		"mineru",
		"chandra-ocr",
		"got-ocr",
		"nanonets-ocr",
		"rolmocr",
		"dolphin-ocr",
	} {
		if strings.Contains(id, sub) {
			return true
		}
	}
	return slices.Contains(modelTokens(id), "ocr")
}

// ResolveOCRProfile infers the optimal protocol, prompt, and cleanup rules for
// running screenshot OCR against provider p, honoring an explicit protocol
// override when provided.
func ResolveOCRProfile(p Provider, override OCRProtocol) OCRModelProfile {
	id := strings.ToLower(strings.TrimSpace(p.Model))
	prof := OCRModelProfile{
		Family:        "general",
		Dedicated:     false,
		Protocol:      OCRProtocolChat,
		DefaultPrompt: OCRPrompt,
		LocalOnDevice: IsOnDeviceLocalProvider(p),
	}

	switch {
	case strings.Contains(id, "mistral-ocr"):
		prof.Family = "mistral-ocr"
		prof.Dedicated = true
		if p.Kind == KindOpenRouter {
			prof.Protocol = OCRProtocolChat
			prof.DefaultPrompt = OCRPrompt
		} else {
			prof.Protocol = OCRProtocolMistral
			prof.DefaultPrompt = ""
		}
	case strings.Contains(id, "glm-ocr") || strings.Contains(id, "glm_ocr"):
		prof.Family = "glm-ocr"
		prof.Dedicated = true
		if isZhipuCloudEndpoint(p) {
			prof.Protocol = OCRProtocolZhipuLayout
			prof.DefaultPrompt = ""
		} else {
			prof.Protocol = OCRProtocolChat
			prof.DefaultPrompt = "Text Recognition:"
			prof.StripGrounding = true
		}
	case strings.Contains(id, "deepseek-ocr") || strings.Contains(id, "deepseek_ocr"):
		prof.Family = "deepseek-ocr"
		prof.Dedicated = true
		prof.Protocol = OCRProtocolChat
		prof.DefaultPrompt = "Free OCR."
		prof.StripGrounding = true
	case strings.Contains(id, "paddleocr"):
		prof.Family = "paddleocr-vl"
		prof.Dedicated = true
		prof.Protocol = OCRProtocolChat
		prof.DefaultPrompt = "OCR:"
		prof.StripGrounding = true
	case strings.Contains(id, "dots.ocr") || strings.Contains(id, "dots-ocr") || strings.Contains(id, "dots.mocr"):
		prof.Family = "dots-ocr"
		prof.Dedicated = true
		prof.Protocol = OCRProtocolChat
		prof.DefaultPrompt = "Extract all text in this image in reading order as clean plain text or Markdown. Output only the extracted text."
		prof.StripGrounding = true
	case strings.Contains(id, "olmocr"):
		prof.Family = "olmocr"
		prof.Dedicated = true
		prof.Protocol = OCRProtocolChat
		prof.DefaultPrompt = "Below is the image of one page of a document. Return the plain text representation of this document as if you were reading it naturally. Do not hallucinate."
		prof.StripGrounding = true
	case strings.Contains(id, "lightonocr"):
		prof.Family = "lighton-ocr"
		prof.Dedicated = true
		prof.Protocol = OCRProtocolChat
		prof.DefaultPrompt = "Transcribe all visible text faithfully in reading order. Output only the text."
		prof.StripGrounding = true
	case IsDedicatedOCRModel(id):
		prof.Family = "ocr"
		prof.Dedicated = true
		prof.Protocol = OCRProtocolChat
		prof.DefaultPrompt = "Transcribe all text in this image faithfully in reading order. Output only the text."
		prof.StripGrounding = true
	}

	ov := NormalizeOCRProtocol(string(override))
	if ov != OCRProtocolAuto {
		prof.Protocol = ov
		if ov == OCRProtocolChat && strings.TrimSpace(prof.DefaultPrompt) == "" {
			prof.DefaultPrompt = OCRPrompt
		}
	}
	return prof
}

var (
	reOCRLayoutRefDet = regexp.MustCompile(`(?i)<\|ref\|>\s*(?:title|sub_title|text|table|equation|image|image_caption|header|footer|footnote|page_number|list|caption)\s*<\|/ref\|>\s*<\|det\|>[\s\S]*?<\|/det\|>\s*`)
	reOCRDetBlock     = regexp.MustCompile(`<\|det\|>[\s\S]*?<\|/det\|>`)
	reOCRRefBlock     = regexp.MustCompile(`<\|ref\|>([\s\S]*?)<\|/ref\|>`)
	reOCRSpecialTok   = regexp.MustCompile(`<\|(?:grounding|end_of_sentence|endoftext)\|>`)
	reOCRMultiBlank   = regexp.MustCompile(`\n{3,}`)
)

// CleanOCROutput normalizes line endings and, when stripGrounding is set,
// removes grounding/bounding-box markers and single outer Markdown fences
// commonly emitted by specialized OCR models.
func CleanOCROutput(raw string, stripGrounding bool) string {
	s := strings.ReplaceAll(raw, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")
	if !stripGrounding {
		return strings.TrimSpace(s)
	}
	s = reOCRLayoutRefDet.ReplaceAllString(s, "")
	s = reOCRRefBlock.ReplaceAllString(s, "$1")
	s = reOCRDetBlock.ReplaceAllString(s, "")
	s = reOCRSpecialTok.ReplaceAllString(s, "")
	s = strings.TrimSpace(s)
	// Unwrap a single outer ```markdown ... ``` or ``` ... ``` fence if present.
	if strings.HasPrefix(s, "```") && strings.HasSuffix(s, "```") && strings.Count(s, "```") == 2 {
		if nl := strings.IndexByte(s, '\n'); nl > 0 {
			inner := s[nl+1 : len(s)-3]
			s = strings.TrimSpace(inner)
		}
	}
	s = reOCRMultiBlank.ReplaceAllString(s, "\n\n")
	return strings.TrimSpace(s)
}

func ocrEndpoint(baseURL, suffix string) string {
	base := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if strings.HasSuffix(strings.ToLower(base), strings.ToLower(suffix)) {
		return base
	}
	return base + suffix
}

func ocrHTTPError(resp *http.Response) error {
	data, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
	var e struct {
		Error   *apiError `json:"error"`
		Message string    `json:"message"`
		Detail  string    `json:"detail"`
	}
	if json.Unmarshal(data, &e) == nil {
		if e.Error != nil && e.Error.Message != "" {
			return fmt.Errorf("HTTP %d: %s", resp.StatusCode, e.Error.Message)
		}
		if e.Message != "" {
			return fmt.Errorf("HTTP %d: %s", resp.StatusCode, e.Message)
		}
		if e.Detail != "" {
			return fmt.Errorf("HTTP %d: %s", resp.StatusCode, e.Detail)
		}
	}
	return fmt.Errorf("HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(data)))
}

// RecognizeMistralOCR sends png to a Mistral-compatible POST /v1/ocr endpoint
// and returns the concatenated Markdown text across all returned pages.
func RecognizeMistralOCR(ctx context.Context, client *http.Client, r ChatRequest, pngData []byte) (string, error) {
	if len(pngData) == 0 {
		return "", errors.New("ocr 需要图像输入")
	}
	payload := map[string]any{
		"model": r.Model,
		"document": map[string]string{
			"type":      "image_url",
			"image_url": "data:image/png;base64," + base64.StdEncoding.EncodeToString(pngData),
		},
		"include_image_base64": false,
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, ocrEndpoint(r.BaseURL, "/ocr"), bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	authorize(req, r.Kind, r.APIKey)
	for k, v := range r.Headers {
		req.Header.Set(k, v)
	}
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", ocrHTTPError(resp)
	}
	var out struct {
		Pages []struct {
			Markdown string `json:"markdown"`
		} `json:"pages"`
		Error *apiError `json:"error"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 16<<20)).Decode(&out); err != nil {
		return "", fmt.Errorf("bad mistral ocr response: %w", err)
	}
	if out.Error != nil && out.Error.Message != "" {
		return "", errors.New(out.Error.Message)
	}
	var parts []string
	for _, pg := range out.Pages {
		if t := strings.TrimSpace(pg.Markdown); t != "" {
			parts = append(parts, t)
		}
	}
	return strings.Join(parts, "\n\n"), nil
}

// RecognizeZhipuLayoutOCR sends png to a Zhipu BigModel / Z.AI
// POST /layout_parsing endpoint and extracts Markdown or layout block text.
func RecognizeZhipuLayoutOCR(ctx context.Context, client *http.Client, r ChatRequest, pngData []byte) (string, error) {
	if len(pngData) == 0 {
		return "", errors.New("ocr 需要图像输入")
	}
	payload := map[string]any{
		"model": r.Model,
		"file":  "data:image/png;base64," + base64.StdEncoding.EncodeToString(pngData),
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, ocrEndpoint(r.BaseURL, "/layout_parsing"), bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	authorize(req, r.Kind, r.APIKey)
	for k, v := range r.Headers {
		req.Header.Set(k, v)
	}
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", ocrHTTPError(resp)
	}
	var out struct {
		MDResults string `json:"md_results"`
		Choices   []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
		LayoutDetails json.RawMessage `json:"layout_details"`
		Error         *apiError       `json:"error"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 16<<20)).Decode(&out); err != nil {
		return "", fmt.Errorf("bad zhipu layout_parsing response: %w", err)
	}
	if out.Error != nil && out.Error.Message != "" {
		return "", errors.New(out.Error.Message)
	}
	if t := strings.TrimSpace(out.MDResults); t != "" {
		return t, nil
	}
	for _, ch := range out.Choices {
		if t := strings.TrimSpace(ch.Message.Content); t != "" {
			return t, nil
		}
	}
	if len(out.LayoutDetails) > 0 {
		if t := extractZhipuLayoutDetailsText(out.LayoutDetails); t != "" {
			return t, nil
		}
	}
	return "", nil
}

func extractZhipuLayoutDetailsText(raw json.RawMessage) string {
	type block struct {
		Text    string `json:"text"`
		Content string `json:"content"`
	}
	var parts []string
	appendBlocks := func(bs []block) {
		for _, b := range bs {
			if t := strings.TrimSpace(b.Text); t != "" {
				parts = append(parts, t)
			} else if t := strings.TrimSpace(b.Content); t != "" {
				parts = append(parts, t)
			}
		}
	}
	var flat []block
	if json.Unmarshal(raw, &flat) == nil && len(flat) > 0 {
		appendBlocks(flat)
		if len(parts) > 0 {
			return strings.Join(parts, "\n\n")
		}
	}
	var nested [][]block
	if json.Unmarshal(raw, &nested) == nil {
		for _, page := range nested {
			appendBlocks(page)
		}
	}
	return strings.Join(parts, "\n\n")
}

// RecommendedOCRModels returns curated dedicated OCR model IDs for known
// providers whose /models listing may omit specialized OCR endpoints.
func RecommendedOCRModels(kind, catalogID, baseURL string) []ModelOption {
	cid := strings.ToLower(strings.TrimSpace(catalogID))
	base := strings.ToLower(strings.TrimSpace(baseURL))
	switch {
	case cid == "mistral" || strings.Contains(base, "mistral.ai"):
		return []ModelOption{
			{ID: "mistral-ocr-latest", Label: "mistral-ocr-latest", Images: true, OCR: true},
		}
	case cid == "zhipuai" || cid == "zhipuai-coding-plan" || strings.Contains(base, "bigmodel.cn") || strings.Contains(base, "api.z.ai"):
		return []ModelOption{
			{ID: "glm-ocr", Label: "glm-ocr", Images: true, OCR: true},
		}
	case cid == "siliconflow" || strings.Contains(base, "siliconflow"):
		return []ModelOption{
			{ID: "deepseek-ai/DeepSeek-OCR", Label: "deepseek-ai/DeepSeek-OCR", Images: true, OCR: true},
			{ID: "PaddlePaddle/PaddleOCR-VL", Label: "PaddlePaddle/PaddleOCR-VL", Images: true, OCR: true},
		}
	default:
		return nil
	}
}

var tinyTestPNG = sync.OnceValue(func() []byte {
	img := image.NewRGBA(image.Rect(0, 0, 16, 16))
	for y := 0; y < 16; y++ {
		for x := 0; x < 16; x++ {
			img.SetRGBA(x, y, color.RGBA{255, 255, 255, 255})
		}
	}
	var buf bytes.Buffer
	_ = png.Encode(&buf, img)
	return buf.Bytes()
})
