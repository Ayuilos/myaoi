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
	"mime/multipart"
	"net/http"
	"net/textproto"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"sync"
)

// ErrOCRImageRequired is returned when an OCR call is invoked without image data.
var ErrOCRImageRequired = errors.New("ocr requires an image input")

// OCRProtocol selects how AI screenshot OCR requests are formatted and sent.
type OCRProtocol string

const (
	OCRProtocolAuto        OCRProtocol = "auto"
	OCRProtocolChat        OCRProtocol = "chat"
	OCRProtocolMistral     OCRProtocol = "mistral"
	OCRProtocolZhipuLayout OCRProtocol = "zhipu_layout"
	OCRProtocolDeepSeek    OCRProtocol = "deepseek"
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
	case OCRProtocolDeepSeek:
		return OCRProtocolDeepSeek
	default:
		return OCRProtocolAuto
	}
}

// ValidOCRProtocol reports whether raw is a recognized OCRProtocol value
// (including empty string as an alias for auto).
func ValidOCRProtocol(raw string) bool {
	switch OCRProtocol(strings.TrimSpace(strings.ToLower(raw))) {
	case "", OCRProtocolAuto, OCRProtocolChat, OCRProtocolMistral, OCRProtocolZhipuLayout, OCRProtocolDeepSeek:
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

func parsedProviderURL(raw string) (host, path string, ok bool) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Host == "" {
		return "", "", false
	}
	return strings.ToLower(strings.TrimSpace(u.Hostname())), strings.ToLower(u.Path), true
}

func isMistralCloudEndpoint(p Provider) bool {
	if p.Kind == KindMagpie || p.Kind == KindOpenRouter {
		return false
	}
	if strings.EqualFold(strings.TrimSpace(p.CatalogID), "mistral") {
		return true
	}
	host, _, ok := parsedProviderURL(p.BaseURL)
	return ok && (host == "api.mistral.ai" || host == "mistral.ai" || strings.HasSuffix(host, ".mistral.ai"))
}

func isZhipuCloudEndpoint(p Provider) bool {
	if p.Kind == KindMagpie || p.Kind == KindOpenRouter {
		return false
	}
	cid := strings.ToLower(strings.TrimSpace(p.CatalogID))
	if cid == "zhipuai-coding-plan" {
		return false
	}
	host, path, ok := parsedProviderURL(p.BaseURL)
	if ok && strings.Contains(path, "/api/coding/") {
		return false
	}
	if cid == "zhipuai" {
		return true
	}
	return ok && (host == "open.bigmodel.cn" || host == "bigmodel.cn" || strings.HasSuffix(host, ".bigmodel.cn") ||
		host == "api.z.ai" || host == "z.ai" || strings.HasSuffix(host, ".z.ai"))
}

func isSiliconFlowEndpoint(p Provider) bool {
	if p.Kind == KindMagpie || p.Kind == KindOpenRouter {
		return false
	}
	if strings.EqualFold(strings.TrimSpace(p.CatalogID), "siliconflow") {
		return true
	}
	host, _, ok := parsedProviderURL(p.BaseURL)
	return ok && (host == "api.siliconflow.cn" || host == "api.siliconflow.com" || strings.Contains(host, "siliconflow"))
}

func isDeepSeekCloudEndpoint(p Provider) bool {
	if p.Kind == KindMagpie || p.Kind == KindOpenRouter || p.Kind == KindOllama || p.Kind == KindLMStudio {
		return false
	}
	raw := strings.TrimSpace(p.BaseURL)
	if raw == "" {
		return p.Kind == KindDeepseek || strings.EqualFold(strings.TrimSpace(p.CatalogID), "deepseek")
	}
	host, _, ok := parsedProviderURL(raw)
	return ok && (host == "api.deepseek.com" || host == "deepseek.com" || strings.HasSuffix(host, ".deepseek.com"))
}

func isQwenCloudEndpoint(p Provider) bool {
	if p.Kind == KindMagpie || p.Kind == KindOpenRouter || p.Kind == KindOllama || p.Kind == KindLMStudio {
		return false
	}
	cid := strings.ToLower(strings.TrimSpace(p.CatalogID))
	if strings.Contains(cid, "coding") {
		return false
	}
	raw := strings.TrimSpace(p.BaseURL)
	if raw == "" {
		return p.Kind == KindQwen || cid == "alibaba-cn" || cid == "alibaba" || cid == "dashscope"
	}
	host, path, ok := parsedProviderURL(raw)
	if !ok {
		return false
	}
	if strings.HasPrefix(host, "coding.") || strings.Contains(host, "coding-") || strings.Contains(path, "/coding/") {
		return false
	}
	return host == "dashscope.aliyuncs.com" ||
		host == "dashscope-intl.aliyuncs.com" ||
		host == "dashscope-us.aliyuncs.com" ||
		host == "dashscope-finance.aliyuncs.com" ||
		strings.HasSuffix(host, ".dashscope.aliyuncs.com")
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
		if isMistralCloudEndpoint(p) {
			prof.Protocol = OCRProtocolMistral
			prof.DefaultPrompt = ""
		} else {
			prof.Protocol = OCRProtocolChat
			prof.DefaultPrompt = OCRPrompt
		}
	case strings.Contains(id, "glm-ocr") || strings.Contains(id, "glm_ocr"):
		prof.Family = "glm-ocr"
		prof.Dedicated = true
		prof.DefaultPrompt = "Text Recognition:"
		prof.StripGrounding = true
		if isZhipuCloudEndpoint(p) {
			prof.Protocol = OCRProtocolZhipuLayout
		} else {
			prof.Protocol = OCRProtocolChat
		}
	case strings.Contains(id, "deepseek-ocr") || strings.Contains(id, "deepseek_ocr"):
		prof.Family = "deepseek-ocr"
		prof.Dedicated = true
		prof.StripGrounding = true
		if isDeepSeekCloudEndpoint(p) {
			prof.Protocol = OCRProtocolDeepSeek
			prof.DefaultPrompt = ""
		} else {
			prof.Protocol = OCRProtocolChat
			prof.DefaultPrompt = "Free OCR."
		}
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
	case strings.Contains(id, "qwen") && slices.Contains(modelTokens(id), "ocr"):
		prof.Family = "qwen-ocr"
		prof.Dedicated = true
		prof.Protocol = OCRProtocolChat
		prof.DefaultPrompt = "Read all the text in the image."
		prof.StripGrounding = true
	case IsDedicatedOCRModel(id):
		prof.Family = "ocr"
		prof.Dedicated = true
		prof.Protocol = OCRProtocolChat
		prof.DefaultPrompt = OCRPrompt
		prof.StripGrounding = true
	}

	ov := NormalizeOCRProtocol(string(override))
	if ov != OCRProtocolAuto {
		prof.Protocol = ov
		if ov == OCRProtocolDeepSeek {
			prof.StripGrounding = true
		}
		if ov == OCRProtocolChat && strings.TrimSpace(prof.DefaultPrompt) == "" {
			prof.DefaultPrompt = OCRPrompt
		}
	}
	return prof
}

var (
	reOCRLayoutRefDet      = regexp.MustCompile(`(?mi)^[ \t]*<[|｜]ref[|｜]>\s*(?:title|sub[_-]title|section[_-]header|text|table|table[_-]caption|table[_-]footnote|equation|formula|image|image[_-]caption|picture|figure|figure[_-]caption|header|page[_-]header|footer|page[_-]footer|footnote|page[_-]number|list|list[_-]item|caption|code|abstract|reference|author|标题|主标题|副标题|子标题|节标题|章节标题|一级标题|二级标题|三级标题|正文|文本|段落|表格|表|表格标题|表题|表注|公式|行间公式|图片|插图|图像|图片标题|图题|图注|页眉|页脚|脚注|页码|列表|列表项|代码|代码块|摘要|参考文献|引用|作者|目录|水印)\s*<[|｜]/ref[|｜]>\s*<[|｜](?:det|box)[|｜]>[\s\S]*?<[|｜]/(?:det|box)[|｜]>[ \t]*\n`)
	reOCRNonTextLayoutLine = regexp.MustCompile(`(?mi)^[ \t]*<[|｜]ref[|｜]>\s*(?:image|picture|figure|图片|插图|图像)\s*<[|｜]/ref[|｜]>\s*<[|｜](?:det|box)[|｜]>[\s\S]*?<[|｜]/(?:det|box)[|｜]>[ \t]*(?:\n|$)`)
	reOCRDetBlock          = regexp.MustCompile(`<[|｜](?:det|box)[|｜]>[\s\S]*?<[|｜]/(?:det|box)[|｜]>`)
	reOCRRefBlock          = regexp.MustCompile(`<[|｜]ref[|｜]>([\s\S]*?)<[|｜]/ref[|｜]>`)
	reOCRSpecialTok        = regexp.MustCompile(`<[|｜](?:grounding|end_of_sentence|endoftext|begin▁of▁sentence|end▁of▁sentence)[|｜]>`)
	reOCRMultiBlank        = regexp.MustCompile(`\n{3,}`)
	reOCRBase64Data        = regexp.MustCompile(`data:image/[^"'\s]+`)
)

// CleanOCROutput normalizes line endings and, when stripGrounding is set,
// removes grounding/bounding-box markers and plain/markdown outer code fences
// commonly emitted by specialized OCR models (preserving language-tagged code
// blocks such as ```go or ```python).
func CleanOCROutput(raw string, stripGrounding bool) string {
	s := strings.ReplaceAll(raw, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")
	if !stripGrounding {
		return strings.TrimSpace(s)
	}
	s = reOCRSpecialTok.ReplaceAllString(s, "")
	s = reOCRLayoutRefDet.ReplaceAllString(s, "")
	s = reOCRNonTextLayoutLine.ReplaceAllString(s, "")
	s = reOCRRefBlock.ReplaceAllString(s, "$1")
	s = reOCRDetBlock.ReplaceAllString(s, "")
	s = strings.TrimSpace(s)
	// Unwrap only a single outer plain/markdown/text wrapper fence; preserve
	// language-tagged code screenshots (```go, ```python, etc.).
	if strings.HasPrefix(s, "```") && strings.HasSuffix(s, "\n```") && strings.Count(s, "```") == 2 {
		if nl := strings.IndexByte(s, '\n'); nl > 0 {
			lang := strings.ToLower(strings.TrimSpace(s[3:nl]))
			switch lang {
			case "", "markdown", "md", "text", "plaintext":
				inner := s[nl+1 : len(s)-4]
				s = strings.TrimSpace(inner)
			}
		}
	}
	s = reOCRMultiBlank.ReplaceAllString(s, "\n\n")
	return strings.TrimSpace(s)
}

func ocrEndpoint(baseURL, suffix, barePath string) string {
	raw := strings.TrimSpace(baseURL)
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		base := strings.TrimRight(raw, "/")
		if strings.HasSuffix(strings.ToLower(base), strings.ToLower(suffix)) {
			return base
		}
		return base + suffix
	}
	p := strings.TrimRight(u.Path, "/")
	if strings.HasSuffix(strings.ToLower(p), "/chat/completions") {
		p = strings.TrimRight(p[:len(p)-len("/chat/completions")], "/")
	}
	switch {
	case p == "" || p == "/":
		u.Path = barePath
	case strings.HasSuffix(strings.ToLower(p), strings.ToLower(suffix)):
		u.Path = p
	default:
		u.Path = p + suffix
	}
	return u.String()
}

func extractJSONErrorMessage(raw json.RawMessage) string {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		return ""
	}
	var asStr string
	if json.Unmarshal(trimmed, &asStr) == nil && strings.TrimSpace(asStr) != "" {
		return strings.TrimSpace(asStr)
	}
	var asObj struct {
		Message string `json:"message"`
		Msg     string `json:"msg"`
		Code    string `json:"code"`
		Type    string `json:"type"`
	}
	if json.Unmarshal(trimmed, &asObj) == nil {
		if m := strings.TrimSpace(asObj.Message); m != "" {
			return m
		}
		if m := strings.TrimSpace(asObj.Msg); m != "" {
			return m
		}
		if m := strings.TrimSpace(asObj.Code); m != "" {
			return m
		}
		if m := strings.TrimSpace(asObj.Type); m != "" {
			return m
		}
	}
	var asArr []struct {
		Msg     string `json:"msg"`
		Message string `json:"message"`
	}
	if json.Unmarshal(trimmed, &asArr) == nil && len(asArr) > 0 {
		var parts []string
		for _, item := range asArr {
			if m := strings.TrimSpace(item.Msg); m != "" {
				parts = append(parts, m)
			} else if m := strings.TrimSpace(item.Message); m != "" {
				parts = append(parts, m)
			}
		}
		if len(parts) > 0 {
			return strings.Join(parts, "; ")
		}
	}
	return ""
}

func ocrHTTPError(resp *http.Response) error {
	data, _ := io.ReadAll(io.LimitReader(resp.Body, 8192))
	var e struct {
		Error   json.RawMessage `json:"error"`
		Detail  json.RawMessage `json:"detail"`
		Message string          `json:"message"`
		Msg     string          `json:"msg"`
	}
	if json.Unmarshal(data, &e) == nil {
		if m := extractJSONErrorMessage(e.Error); m != "" {
			return fmt.Errorf("HTTP %d: %s", resp.StatusCode, m)
		}
		if m := extractJSONErrorMessage(e.Detail); m != "" {
			return fmt.Errorf("HTTP %d: %s", resp.StatusCode, m)
		}
		if m := strings.TrimSpace(e.Message); m != "" {
			return fmt.Errorf("HTTP %d: %s", resp.StatusCode, m)
		}
		if m := strings.TrimSpace(e.Msg); m != "" {
			return fmt.Errorf("HTTP %d: %s", resp.StatusCode, m)
		}
	}
	raw := strings.TrimSpace(reOCRBase64Data.ReplaceAllString(string(data), "[image-data]"))
	runes := []rune(raw)
	if len(runes) > 300 {
		raw = string(runes[:300]) + "…"
	}
	return fmt.Errorf("HTTP %d: %s", resp.StatusCode, raw)
}

// RecognizeMistralOCR sends png to a Mistral-compatible POST /v1/ocr endpoint
// and returns the concatenated Markdown text across all returned pages.
func RecognizeMistralOCR(ctx context.Context, client *http.Client, r ChatRequest, pngData []byte) (string, error) {
	if len(pngData) == 0 {
		return "", ErrOCRImageRequired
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
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, ocrEndpoint(r.BaseURL, "/ocr", "/v1/ocr"), bytes.NewReader(body))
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
		Error json.RawMessage `json:"error"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 16<<20)).Decode(&out); err != nil {
		return "", fmt.Errorf("bad mistral ocr response: %w", err)
	}
	if m := extractJSONErrorMessage(out.Error); m != "" {
		return "", errors.New(m)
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
		return "", ErrOCRImageRequired
	}
	payload := map[string]any{
		"model": r.Model,
		"file":  "data:image/png;base64," + base64.StdEncoding.EncodeToString(pngData),
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, ocrEndpoint(r.BaseURL, "/layout_parsing", "/api/paas/v4/layout_parsing"), bytes.NewReader(body))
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
		Error         json.RawMessage `json:"error"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 16<<20)).Decode(&out); err != nil {
		return "", fmt.Errorf("bad zhipu layout_parsing response: %w", err)
	}
	if m := extractJSONErrorMessage(out.Error); m != "" {
		return "", errors.New(m)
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

// RecognizeDeepSeekOCR sends pngData to DeepSeek's official
// POST /v1/tools/ocr multipart endpoint (strictly two fields: purpose + file).
func RecognizeDeepSeekOCR(ctx context.Context, client *http.Client, r ChatRequest, pngData []byte) (string, error) {
	if len(pngData) == 0 {
		return "", ErrOCRImageRequired
	}
	mimeType := http.DetectContentType(pngData)
	filename := "screenshot.png"
	contentType := "image/png"
	switch mimeType {
	case "image/jpeg":
		filename = "screenshot.jpg"
		contentType = "image/jpeg"
	case "image/webp":
		filename = "screenshot.webp"
		contentType = "image/webp"
	case "image/gif":
		filename = "screenshot.gif"
		contentType = "image/gif"
	}

	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	if err := mw.WriteField("purpose", "text_recognition"); err != nil {
		return "", err
	}
	hdr := make(textproto.MIMEHeader)
	hdr.Set("Content-Disposition", fmt.Sprintf(`form-data; name="file"; filename=%q`, filename))
	hdr.Set("Content-Type", contentType)
	part, err := mw.CreatePart(hdr)
	if err != nil {
		return "", err
	}
	if _, err := part.Write(pngData); err != nil {
		return "", err
	}
	if err := mw.Close(); err != nil {
		return "", err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, ocrEndpoint(r.BaseURL, "/tools/ocr", "/v1/tools/ocr"), &buf)
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", mw.FormDataContentType())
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
			Index int    `json:"index"`
			Text  string `json:"text"`
		} `json:"pages"`
		Error json.RawMessage `json:"error"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 16<<20)).Decode(&out); err != nil {
		return "", fmt.Errorf("bad deepseek ocr response: %w", err)
	}
	if trimmed := bytes.TrimSpace(out.Error); len(trimmed) > 0 && !bytes.Equal(trimmed, []byte("null")) {
		m := extractJSONErrorMessage(trimmed)
		if m == "" {
			m = "deepseek ocr error"
		}
		return "", errors.New(m)
	}
	slices.SortStableFunc(out.Pages, func(a, b struct {
		Index int    `json:"index"`
		Text  string `json:"text"`
	}) int {
		return a.Index - b.Index
	})
	var parts []string
	for _, pg := range out.Pages {
		if t := strings.TrimSpace(pg.Text); t != "" {
			parts = append(parts, t)
		}
	}
	return strings.Join(parts, "\n\n"), nil
}

// RecommendedOCRModels returns curated dedicated OCR model IDs for known
// providers whose /models listing may omit specialized OCR endpoints.
func RecommendedOCRModels(kind, catalogID, baseURL string) []ModelOption {
	p := Provider{Kind: kind, CatalogID: catalogID, BaseURL: baseURL}
	switch {
	case isDeepSeekCloudEndpoint(p):
		return []ModelOption{
			{ID: "deepseek-ocr", Label: "deepseek-ocr", Images: true, OCR: true},
		}
	case isQwenCloudEndpoint(p):
		return []ModelOption{
			{ID: "qwen3.5-ocr", Label: "qwen3.5-ocr", Images: true, OCR: true},
			{ID: "qwen-vl-ocr", Label: "qwen-vl-ocr", Images: true, OCR: true},
		}
	case isMistralCloudEndpoint(p):
		return []ModelOption{
			{ID: "mistral-ocr-latest", Label: "mistral-ocr-latest", Images: true, OCR: true},
		}
	case isZhipuCloudEndpoint(p):
		return []ModelOption{
			{ID: "glm-ocr", Label: "glm-ocr", Images: true, OCR: true},
		}
	case isSiliconFlowEndpoint(p):
		return []ModelOption{
			{ID: "deepseek-ai/DeepSeek-OCR", Label: "deepseek-ai/DeepSeek-OCR", Images: true, OCR: true},
			{ID: "PaddlePaddle/PaddleOCR-VL", Label: "PaddlePaddle/PaddleOCR-VL", Images: true, OCR: true},
		}
	default:
		return nil
	}
}

// PickDefaultOCRModel returns the best dedicated OCR model ID from models
// using a deterministic family priority, or "" if none are dedicated OCR models.
func PickDefaultOCRModel(models []ModelOption) string {
	priorities := [][]string{
		{"glm-ocr", "glm_ocr"},
		{"deepseek-ocr", "deepseek_ocr"},
		{"paddleocr"},
		{"lightonocr"},
		{"dots.ocr", "dots-ocr", "dots.mocr"},
		{"olmocr"},
	}
	for _, subs := range priorities {
		for _, m := range models {
			id := strings.ToLower(strings.TrimSpace(m.ID))
			if id == "" {
				continue
			}
			for _, sub := range subs {
				if strings.Contains(id, sub) {
					return m.ID
				}
			}
		}
	}
	for _, m := range models {
		if strings.TrimSpace(m.ID) != "" && (m.OCR || IsDedicatedOCRModel(m.ID)) {
			return m.ID
		}
	}
	return ""
}

// LocalOCRCandidate pairs an on-device local runtime (Ollama or LM Studio on
// loopback) with the best installed dedicated OCR model detected on it.
type LocalOCRCandidate struct {
	Gateway LocalGateway
	Model   string
}

// FindLocalOCRCandidate scans discovered local gateways and returns the first
// strictly on-device runtime (Ollama or LM Studio on loopback, never Magpie)
// that already has a dedicated OCR model installed.
func FindLocalOCRCandidate(gws []LocalGateway) (LocalOCRCandidate, bool) {
	for _, gw := range gws {
		if !IsOnDeviceLocalProvider(Provider{Kind: gw.Kind, BaseURL: gw.BaseURL}) {
			continue
		}
		if model := PickDefaultOCRModel(gw.Models); model != "" {
			return LocalOCRCandidate{Gateway: gw, Model: model}, true
		}
	}
	return LocalOCRCandidate{}, false
}

var tinyTestPNG = sync.OnceValue(func() []byte {
	img := image.NewRGBA(image.Rect(0, 0, 64, 64))
	for y := 0; y < 64; y++ {
		for x := 0; x < 64; x++ {
			img.SetRGBA(x, y, color.RGBA{255, 255, 255, 255})
		}
	}
	var buf bytes.Buffer
	_ = png.Encode(&buf, img)
	return buf.Bytes()
})
