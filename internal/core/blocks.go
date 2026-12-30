package core

import (
	"context"
	"errors"
	"fmt"
	"math"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"
)

// ParamSpec describes one JSON-ish configuration parameter of a block.
type ParamSpec struct {
	Name        string   `json:"name"`
	Type        string   `json:"type"` // "string" | "int" | "bool" | "string[]" | "map"
	Required    bool     `json:"required,omitempty"`
	Enum        []string `json:"enum,omitempty"`
	Description string   `json:"description"`
}

// BlockSpec is the portable description of one pipeline module.
type BlockSpec struct {
	Kind        string      `json:"kind"`
	Title       string      `json:"title"`
	Description string      `json:"description"`
	Input       MediaKind   `json:"input"`
	Output      MediaKind   `json:"output"`
	Trust       TrustLevel  `json:"trust"`
	Streaming   bool        `json:"streaming"`
	Params      []ParamSpec `json:"params,omitempty"`
}

// BlockInput is the execution input handed to a block handler. RunLLM is
// already bound to the step's provider; EmitDelta is nil for non-streaming
// blocks.
type BlockInput struct {
	StepID             string
	Text               string
	Image              []byte
	InputText          string
	TargetLang         string
	RewriteStyle       *int
	RewriteInstruction string
	DefaultOCREngine   string
	ProviderID         string
	Source             SourceContext
	StepOutputs        map[string]string
	Params             map[string]any
	EmitDelta          func(string)
	RecordPrompt       func(string)
	RunLLM         func(ctx context.Context, system, user string, image []byte, onDelta func(string)) (RunResult, error)
	RunOCR         func(ctx context.Context, customPrompt string, image []byte, onDelta func(string)) (RunResult, error)
	RecognizeRich  func(ctx context.Context, mode, customPrompt string, image []byte) (OCRResult, bool, error)
	RecordBarcodes func(codes []Barcode, shortCircuit bool)
	SystemOCR      func(ctx context.Context, image []byte) (string, error)
	Speak          SpeakFunc
	HTTPClient     *http.Client
}

// BlockHandler executes one block and returns its text output.
type BlockHandler func(ctx context.Context, in BlockInput) (string, error)

type blockEntry struct {
	spec    BlockSpec
	handler BlockHandler
	extra   func(map[string]any) error
}

// BlockRegistry is a thread-safe registry of block specs and handlers.
type BlockRegistry struct {
	mu     sync.RWMutex
	order  []string
	blocks map[string]blockEntry
}

// NewBlockRegistry returns an empty registry.
func NewBlockRegistry() *BlockRegistry {
	return &BlockRegistry{blocks: map[string]blockEntry{}}
}

// Register adds a block kind. A nil handler is a reserved slot (used by the
// elevated A3 escape hatches) and fails only if execution is attempted.
func (r *BlockRegistry) Register(spec BlockSpec, handler BlockHandler) error {
	spec.Kind = strings.TrimSpace(spec.Kind)
	if spec.Kind == "" || !stepIDPattern.MatchString(spec.Kind) {
		return errors.New("模块 kind 不能为空且只能包含字母、数字、下划线和连字符")
	}
	if !validMediaKind(spec.Input) || !validMediaKind(spec.Output) {
		return errors.New("模块输入输出类型无效")
	}
	switch spec.Trust {
	case TrustSafe, TrustExternal, TrustSystem:
	default:
		return errors.New("模块信任级别无效")
	}
	if spec.Trust == TrustSafe && handler == nil {
		return errors.New("安全模块必须有执行处理器")
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, exists := r.blocks[spec.Kind]; exists {
		return fmt.Errorf("模块 %q 已注册", spec.Kind)
	}
	entry := blockEntry{spec: copyBlockSpec(spec), handler: handler, extra: builtinParamValidators[spec.Kind]}
	r.blocks[spec.Kind] = entry
	r.order = append(r.order, spec.Kind)
	return nil
}

// Spec returns a copy of one registered block spec.
func (r *BlockRegistry) Spec(kind string) (BlockSpec, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	entry, ok := r.blocks[kind]
	if !ok {
		return BlockSpec{}, false
	}
	return copyBlockSpec(entry.spec), true
}

func (r *BlockRegistry) handler(kind string) (BlockHandler, BlockSpec, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	entry, ok := r.blocks[kind]
	return entry.handler, copyBlockSpec(entry.spec), ok
}

// Blocks returns every registered spec in registration order, deeply copied.
func (r *BlockRegistry) Blocks() []BlockSpec {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]BlockSpec, 0, len(r.order))
	for _, kind := range r.order {
		out = append(out, copyBlockSpec(r.blocks[kind].spec))
	}
	return out
}

// ValidateConfig validates the JSON-ish parameter map of kind.
func (r *BlockRegistry) ValidateConfig(kind string, cfg map[string]any) error {
	r.mu.RLock()
	entry, ok := r.blocks[kind]
	r.mu.RUnlock()
	if !ok {
		return fmt.Errorf("模块 %q 未注册", kind)
	}
	if err := validateParamShape(copyBlockSpec(entry.spec), cfg); err != nil {
		return err
	}
	if entry.extra != nil {
		return entry.extra(cfg)
	}
	return nil
}

func copyBlockSpec(in BlockSpec) BlockSpec {
	out := in
	out.Params = make([]ParamSpec, len(in.Params))
	for i, p := range in.Params {
		out.Params[i] = p
		out.Params[i].Enum = append([]string(nil), p.Enum...)
	}
	return out
}

func copyBlockSpecs(in []BlockSpec) []BlockSpec {
	if in == nil {
		return nil
	}
	out := make([]BlockSpec, len(in))
	for i, spec := range in {
		out[i] = copyBlockSpec(spec)
	}
	return out
}

func validateParamShape(spec BlockSpec, cfg map[string]any) error {
	known := map[string]ParamSpec{}
	for _, p := range spec.Params {
		known[p.Name] = p
		if _, present := cfg[p.Name]; !present && p.Required {
			return fmt.Errorf("缺少必填参数 %q", p.Name)
		}
	}
	for name, value := range cfg {
		p, ok := known[name]
		if !ok {
			return fmt.Errorf("未知参数 %q", name)
		}
		if err := validateParamValue(p, value); err != nil {
			return fmt.Errorf("参数 %q：%w", name, err)
		}
	}
	return nil
}

func validateParamValue(p ParamSpec, value any) error {
	valid := false
	switch p.Type {
	case "string":
		_, valid = value.(string)
	case "int":
		_, valid = intParamValue(value)
	case "bool":
		_, valid = value.(bool)
	case "string[]":
		switch x := value.(type) {
		case []string:
			valid = true
		case []any:
			valid = true
			for _, item := range x {
				if _, ok := item.(string); !ok {
					valid = false
					break
				}
			}
		}
	case "map":
		_, valid = value.(map[string]any)
	default:
		valid = true
	}
	if !valid {
		return fmt.Errorf("类型必须是 %s", p.Type)
	}
	if len(p.Enum) > 0 {
		if s, ok := value.(string); ok && s != "" && !slices.Contains(p.Enum, s) {
			return fmt.Errorf("必须是 %s 之一", strings.Join(p.Enum, " / "))
		}
	}
	return nil
}

func intParamValue(v any) (int, bool) {
	switch x := v.(type) {
	case int:
		return x, true
	case int32:
		return int(x), true
	case int64:
		return int(x), true
	case float64:
		if math.Trunc(x) == x && x >= math.MinInt && x <= math.MaxInt {
			return int(x), true
		}
	case float32:
		if math.Trunc(float64(x)) == float64(x) {
			return int(x), true
		}
	}
	return 0, false
}

func stringParam(cfg map[string]any, name string) string {
	s, _ := cfg[name].(string)
	return s
}

func boolParam(cfg map[string]any, name string) bool {
	b, _ := cfg[name].(bool)
	return b
}

func intParam(cfg map[string]any, name string) (int, bool) {
	v, ok := cfg[name]
	if !ok {
		return 0, false
	}
	n, ok := intParamValue(v)
	return n, ok
}

func validateOCRParams(cfg map[string]any) error {
	engine := stringParam(cfg, "engine")
	if engine != "" && engine != "auto" && engine != "system" && engine != "ai" {
		return errors.New("ocr.engine 必须是 auto、system 或 ai")
	}
	return nil
}

func validateTranslateParams(cfg map[string]any) error {
	if target := stringParam(cfg, "target_lang"); target != "" && !ValidTargetLang(target) {
		return errInvalidTargetLang
	}
	return nil
}

func validateRewriteParams(cfg map[string]any) error {
	if n, ok := intParam(cfg, "style_index"); ok && (n < 0 || n >= len(RewriteStyles)) {
		return errors.New("rewrite.style_index 超出支持范围")
	}
	return nil
}

func validatePromptParams(cfg map[string]any) error {
	if strings.TrimSpace(stringParam(cfg, "prompt")) == "" {
		return errors.New("prompt.prompt 不能为空")
	}
	return nil
}

var transformOps = []string{"trim", "unwrap_lines", "regex_replace", "regex_extract", "join", "glossary_lookup"}

func validateTransformParams(cfg map[string]any) error {
	op := stringParam(cfg, "op")
	if !slices.Contains(transformOps, op) {
		return errors.New("transform.op 必须是 trim / unwrap_lines / regex_replace / regex_extract / join / glossary_lookup 之一")
	}
	switch op {
	case "regex_replace", "regex_extract":
		pattern := stringParam(cfg, "pattern")
		if pattern == "" {
			return errors.New("transform.pattern 不能为空")
		}
		if _, err := regexp.Compile(pattern); err != nil {
			return fmt.Errorf("transform.pattern 正则无效：%w", err)
		}
	case "join":
		if stringParam(cfg, "template") == "" {
			return errors.New("transform.template 不能为空")
		}
	case "glossary_lookup":
		if strings.TrimSpace(stringParam(cfg, "glossary")) == "" {
			return errors.New("transform.glossary 不能为空")
		}
	}
	return nil
}

var builtinParamValidators = map[string]func(map[string]any) error{
	"ocr":       validateOCRParams,
	"translate": validateTranslateParams,
	"rewrite":   validateRewriteParams,
	"prompt":    validatePromptParams,
	"transform": validateTransformParams,
	"speak":     validateSpeakParams,
	"http":      validateHTTPParams,
	"command":   validateCommandParams,
}

// DefaultBlockRegistry returns the built-in execution blocks: 5 safe blocks
// available to Workspace and AI composer, plus 2 opt-in Admin-only elevated
// escape hatches (http, command) rejected at the Workspace trust boundary.
func DefaultBlockRegistry() *BlockRegistry {
	reg := NewBlockRegistry()
	must := func(spec BlockSpec, handler BlockHandler) {
		if err := reg.Register(spec, handler); err != nil {
			panic(err)
		}
	}
	must(BlockSpec{
		Kind: "ocr", Title: "视觉 OCR", Description: "从截图图像中提取文字，优先本机识别，可降级到视觉模型。",
		Input: MediaImage, Output: MediaText, Trust: TrustSafe,
		Params: []ParamSpec{
			{Name: "engine", Type: "string", Enum: []string{"auto", "system", "ai"}, Description: "识别引擎；空为 auto"},
			{Name: "prompt", Type: "string", Description: "AI 识图的自定义指令"},
		},
	}, handleOCRBlock)
	must(BlockSpec{
		Kind: "translate", Title: "翻译", Description: "把文本翻译到目标语言，可附带术语表。",
		Input: MediaText, Output: MediaText, Trust: TrustSafe, Streaming: true,
		Params: []ParamSpec{
			{Name: "target_lang", Type: "string", Description: "目标语言；空为运行时目标语言"},
			{Name: "glossary", Type: "string", Description: "术语提示文本"},
		},
	}, handleTranslateBlock)
	must(BlockSpec{
		Kind: "rewrite", Title: "重排", Description: "按预设风格或自定义指令改写文本。",
		Input: MediaText, Output: MediaText, Trust: TrustSafe, Streaming: true,
		Params: []ParamSpec{
			{Name: "style_index", Type: "int", Description: "内置重排风格序号"},
			{Name: "instruction", Type: "string", Description: "自定义改写指令"},
		},
	}, handleRewriteBlock)
	must(BlockSpec{
		Kind: "prompt", Title: "通用 Prompt", Description: "用自定义提示词处理文本，可附带原始截图。",
		Input: MediaAny, Output: MediaText, Trust: TrustSafe, Streaming: true,
		Params: []ParamSpec{
			{Name: "system", Type: "string", Description: "系统提示词"},
			{Name: "prompt", Type: "string", Required: true, Description: "用户提示词模板"},
			{Name: "include_image", Type: "bool", Description: "附带原始截图"},
		},
	}, handlePromptBlock)
	must(BlockSpec{
		Kind: "transform", Title: "本机文本加工", Description: "零成本确定性文本转换。",
		Input: MediaText, Output: MediaText, Trust: TrustSafe,
		Params: []ParamSpec{
			{Name: "op", Type: "string", Required: true, Enum: transformOps, Description: "转换操作"},
			{Name: "pattern", Type: "string", Description: "正则表达式（RE2）"},
			{Name: "replacement", Type: "string", Description: "正则替换模板"},
			{Name: "template", Type: "string", Description: "join 拼接模板"},
			{Name: "glossary", Type: "string", Description: "术语表文本"},
		},
	}, handleTransformBlock)
	must(BlockSpec{
		Kind: "speak", Title: "语音朗读", Description: "朗读当前步骤文本（使用系统离线语音或 AI 语音），并将文本原样向下游透传。",
		Input: MediaText, Output: MediaText, Trust: TrustSafe,
		Params: []ParamSpec{
			{Name: "engine", Type: "string", Enum: []string{"system", "ai"}, Description: "语音引擎；空则跟随设置"},
			{Name: "voice", Type: "string", Description: "指定音色；空则跟随设置或自动匹配"},
			{Name: "rate", Type: "string", Description: "语速倍率（0.5–2.0）；空则跟随设置"},
		},
	}, handleSpeakBlock)
	must(BlockSpec{
		Kind: "http", Title: "外部 HTTP", Description: "调用外部 Webhook 或本地 HTTP API（需管理员手动开启）。",
		Input: MediaText, Output: MediaText, Trust: TrustExternal,
		Params: []ParamSpec{
			{Name: "url", Type: "string", Required: true, Description: "HTTP 或 HTTPS 目标地址"},
			{Name: "method", Type: "string", Enum: httpMethods, Description: "请求方法；默认 POST"},
			{Name: "body", Type: "string", Description: "请求正文模板；空则发送上一步输出"},
			{Name: "headers", Type: "map", Description: "自定义请求头键值"},
			{Name: "content_type", Type: "string", Description: "自定义 Content-Type"},
			{Name: "timeout_sec", Type: "int", Description: "超时秒数（1–60，默认 15）"},
		},
	}, handleHTTPBlock)
	must(BlockSpec{
		Kind: "command", Title: "本机命令", Description: "直接执行本机 CLI 程序（stdin 进、stdout 出，不经 shell；需管理员手动开启）。",
		Input: MediaText, Output: MediaText, Trust: TrustSystem,
		Params: []ParamSpec{
			{Name: "program", Type: "string", Required: true, Description: "可执行程序名或路径"},
			{Name: "args", Type: "string[]", Description: "命令行参数列表"},
			{Name: "stdin", Type: "string", Description: "标准输入模板；空则传入上一步输出"},
			{Name: "timeout_sec", Type: "int", Description: "超时秒数（1–60，默认 15）"},
		},
	}, handleCommandBlock)
	return reg
}

func llmText(result RunResult, err error) (string, error) {
	if err != nil {
		return "", err
	}
	return result.Text, nil
}

func allBarcodesNaturalText(codes []Barcode) bool {
	if len(codes) == 0 {
		return false
	}
	for _, c := range codes {
		if c.Kind != BarcodeKindNaturalText {
			return false
		}
	}
	return true
}

func handleOCRBlock(ctx context.Context, in BlockInput) (string, error) {
	if len(in.Image) == 0 {
		return "", ErrOCRImageRequired
	}
	mode := stringParam(in.Params, "engine")
	if mode == "" {
		mode = "auto"
	}
	customPrompt := strings.TrimSpace(interpolateFlowText(stringParam(in.Params, "prompt"), in))
	if in.RecognizeRich != nil {
		res, _, err := in.RecognizeRich(ctx, mode, customPrompt, in.Image)
		if err != nil {
			return "", err
		}
		text := strings.TrimSpace(res.Text)
		if len(res.Codes) == 0 {
			if text == "" {
				return "", ErrEmptyOCR
			}
			return text, nil
		}
		if text != "" {
			if in.RecordBarcodes != nil {
				in.RecordBarcodes(res.Codes, false)
			}
			return text, nil
		}
		shortCircuit := !allBarcodesNaturalText(res.Codes)
		if in.RecordBarcodes != nil {
			in.RecordBarcodes(res.Codes, shortCircuit)
		}
		joined := JoinBarcodePayloads(res.Codes)
		if joined == "" {
			return "", ErrEmptyOCR
		}
		return joined, nil
	}
	useSystem := mode == "system" || (mode == "auto" && in.DefaultOCREngine != OCRAI)
	if useSystem && in.SystemOCR != nil {
		text, err := in.SystemOCR(ctx, in.Image)
		if err == nil {
			if in.RecordPrompt != nil {
				in.RecordPrompt(systemOCRName() + " (system OCR)")
			}
			text = strings.TrimSpace(text)
			if text == "" {
				return "", ErrEmptyOCR
			}
			return text, nil
		}
		if mode == "system" || !errors.Is(err, errors.ErrUnsupported) {
			if in.RecordPrompt != nil {
				in.RecordPrompt(systemOCRName() + " (system OCR)")
			}
			return "", err
		}
	} else if mode == "system" {
		if in.RecordPrompt != nil {
			in.RecordPrompt(systemOCRName() + " (system OCR)")
		}
		return "", errors.ErrUnsupported
	}
	var (
		result RunResult
		err    error
	)
	if in.RunOCR != nil {
		result, err = in.RunOCR(ctx, customPrompt, in.Image, nil)
	} else {
		prompt := customPrompt
		if prompt == "" {
			prompt = OCRPrompt
		}
		if in.RecordPrompt != nil {
			in.RecordPrompt(prompt)
		}
		result, err = in.RunLLM(ctx, "", prompt, in.Image, nil)
	}
	text, err2 := llmText(result, err)
	if err2 != nil {
		return "", err2
	}
	text = strings.TrimSpace(text)
	if text == "" {
		return "", ErrEmptyOCR
	}
	return text, nil
}

func handleTranslateBlock(ctx context.Context, in BlockInput) (string, error) {
	target := strings.TrimSpace(stringParam(in.Params, "target_lang"))
	if target == "" {
		target = in.TargetLang
	}
	system := TranslatePrompt(target)
	if glossary := strings.TrimSpace(interpolateFlowText(stringParam(in.Params, "glossary"), in)); glossary != "" {
		system += "\n\nUse these glossary entries consistently where they apply:\n" + glossary
	}
	if in.RecordPrompt != nil {
		in.RecordPrompt(system)
	}
	result, err := in.RunLLM(ctx, system, in.Text, nil, in.EmitDelta)
	return llmText(result, err)
}

func handleRewriteBlock(ctx context.Context, in BlockInput) (string, error) {
	instruction := strings.TrimSpace(interpolateFlowText(stringParam(in.Params, "instruction"), in))
	if n, ok := intParam(in.Params, "style_index"); ok && n >= 0 && n < len(RewriteStyles) {
		instruction = RewriteStyles[n].Instruction
	} else if instruction == "" {
		if in.RewriteStyle != nil && *in.RewriteStyle >= 0 && *in.RewriteStyle < len(RewriteStyles) {
			instruction = RewriteStyles[*in.RewriteStyle].Instruction
		} else if s := strings.TrimSpace(in.RewriteInstruction); s != "" {
			instruction = s
		}
	}
	if instruction == "" {
		instruction = "Improve its clarity and structure."
	}
	prompt := RewritePrompt(instruction)
	if in.RecordPrompt != nil {
		in.RecordPrompt(prompt)
	}
	result, err := in.RunLLM(ctx, prompt, in.Text, nil, in.EmitDelta)
	return llmText(result, err)
}

// interpolateFlowText replaces the flow template variables understood by
// prompt blocks and transform(join). Unknown variables are left untouched so
// a user can still write literal braces for a model.
func interpolateFlowText(template string, in BlockInput) string {
	if template == "" {
		return ""
	}
	return anyRefPattern.ReplaceAllStringFunc(template, func(token string) string {
		m := anyRefPattern.FindStringSubmatch(token)
		if len(m) != 2 {
			return token
		}
		key := m[1]
		switch key {
		case "input":
			return in.InputText
		case "prev", "text":
			return in.Text
		case "target_lang":
			return in.TargetLang
		case "source_lang":
			return "the language of the text"
		case "source_app":
			return in.Source.AppName
		case "source_app_id":
			return in.Source.AppID
		}
		if strings.HasPrefix(key, "steps.") {
			return in.StepOutputs[strings.TrimPrefix(key, "steps.")]
		}
		return token
	})
}

func handlePromptBlock(ctx context.Context, in BlockInput) (string, error) {
	system := interpolateFlowText(stringParam(in.Params, "system"), in)
	user := interpolateFlowText(stringParam(in.Params, "prompt"), in)
	if in.RecordPrompt != nil {
		if system != "" {
			in.RecordPrompt(system)
		} else {
			in.RecordPrompt(stringParam(in.Params, "prompt"))
		}
	}
	var image []byte
	if boolParam(in.Params, "include_image") {
		image = in.Image
	}
	result, err := in.RunLLM(ctx, system, user, image, in.EmitDelta)
	return llmText(result, err)
}

func handleTransformBlock(ctx context.Context, in BlockInput) (string, error) {
	select {
	case <-ctx.Done():
		return "", ctx.Err()
	default:
	}
	switch op := stringParam(in.Params, "op"); op {
	case "trim":
		if in.RecordPrompt != nil {
			in.RecordPrompt("transform: trim")
		}
		return strings.TrimSpace(in.Text), nil
	case "unwrap_lines":
		if in.RecordPrompt != nil {
			in.RecordPrompt("transform: unwrap_lines")
		}
		return UnwrapLines(in.Text), nil
	case "regex_replace":
		re, err := regexp.Compile(stringParam(in.Params, "pattern"))
		if err != nil {
			return "", err
		}
		return re.ReplaceAllString(in.Text, stringParam(in.Params, "replacement")), nil
	case "regex_extract":
		re, err := regexp.Compile(stringParam(in.Params, "pattern"))
		if err != nil {
			return "", err
		}
		matches := re.FindAllStringSubmatch(in.Text, -1)
		out := make([]string, 0, len(matches))
		for _, match := range matches {
			part := match[0]
			for _, group := range match[1:] {
				if group != "" {
					part = group
					break
				}
			}
			out = append(out, part)
		}
		return strings.Join(out, "\n"), nil
	case "join":
		return interpolateFlowText(stringParam(in.Params, "template"), in), nil
	case "glossary_lookup":
		return glossaryLookup(in.Text, stringParam(in.Params, "glossary")), nil
	default:
		return "", errors.New("未知 transform 操作")
	}
}

// glossaryLookup filters a line-based glossary to the entries whose source
// term occurs in text. It accepts the common separators "=>", "->", ":",
// "：", "=" and tabs, preserves the matched lines verbatim and keeps their
// glossary order, so the next prompt can inject them without further parsing.
func glossaryLookup(text, glossary string) string {
	lowerText := strings.ToLower(text)
	seen := map[string]bool{}
	var out []string
	for _, line := range strings.Split(glossary, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		term := line
		for _, sep := range []string{"=>", "->", "：", ":", "=", "\t"} {
			if i := strings.Index(line, sep); i > 0 {
				term = strings.TrimSpace(line[:i])
				break
			}
		}
		if term == "" || seen[term] {
			continue
		}
		if strings.Contains(lowerText, strings.ToLower(term)) {
			seen[term] = true
			out = append(out, line)
		}
	}
	return strings.Join(out, "\n")
}

func isOrderedListStart(s string) bool {
	i := 0
	for i < len(s) && s[i] >= '0' && s[i] <= '9' {
		i++
	}
	return i > 0 && i+1 < len(s) && (s[i] == '.' || s[i] == ')') && (s[i+1] == ' ' || s[i+1] == '\t')
}

func isMarkdownListStart(s string) bool {
	return strings.HasPrefix(s, "- ") || strings.HasPrefix(s, "* ") || strings.HasPrefix(s, "+ ") || isOrderedListStart(s)
}

func isMarkdownHeading(s string) bool {
	level := 0
	for level < len(s) && s[level] == '#' {
		level++
	}
	return level > 0 && level <= 6 && level < len(s) && s[level] == ' '
}

func lastRune(s string) (rune, bool) {
	r, size := utf8.DecodeLastRuneInString(s)
	return r, size > 0
}

func firstRune(s string) (rune, bool) {
	r, size := utf8.DecodeRuneInString(s)
	return r, size > 0
}

func isCJK(r rune) bool {
	return unicode.Is(unicode.Han, r) || unicode.Is(unicode.Hiragana, r) || unicode.Is(unicode.Katakana, r) || unicode.Is(unicode.Hangul, r)
}

func isASCIILetter(r rune) bool {
	return (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z')
}

func joinWrappedLines(left, right string) string {
	if left == "" {
		return right
	}
	if strings.HasSuffix(left, "-") {
		before, ok1 := lastRune(strings.TrimSuffix(left, "-"))
		after, ok2 := firstRune(right)
		if ok1 && ok2 && isASCIILetter(before) && isASCIILetter(after) {
			return strings.TrimSuffix(left, "-") + right
		}
	}
	lr, _ := lastRune(left)
	rr, _ := firstRune(right)
	if isCJK(lr) || isCJK(rr) {
		return left + right
	}
	return left + " " + right
}

// UnwrapLines repairs hard-wrapped plain text while preserving paragraph
// breaks, Markdown headings, list item boundaries and fenced code blocks.
func UnwrapLines(text string) string {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	lines := strings.Split(text, "\n")
	out := make([]string, 0, len(lines))
	var current strings.Builder
	mergeable := false
	inFence := false
	flush := func() {
		if current.Len() > 0 {
			out = append(out, current.String())
			current.Reset()
		}
		mergeable = false
	}
	for _, raw := range lines {
		trimmed := strings.TrimSpace(raw)
		if inFence {
			out = append(out, raw)
			if strings.HasPrefix(trimmed, "```") {
				inFence = false
			}
			continue
		}
		if strings.HasPrefix(trimmed, "```") {
			flush()
			out = append(out, raw)
			inFence = true
			continue
		}
		if trimmed == "" {
			flush()
			out = append(out, "")
			continue
		}
		if isMarkdownHeading(trimmed) {
			flush()
			out = append(out, trimmed)
			continue
		}
		if isMarkdownListStart(trimmed) {
			flush()
			current.WriteString(trimmed)
			mergeable = true
			continue
		}
		if mergeable && current.Len() > 0 {
			joined := joinWrappedLines(current.String(), trimmed)
			current.Reset()
			current.WriteString(joined)
			continue
		}
		current.WriteString(trimmed)
		mergeable = true
	}
	flush()
	return strings.Join(out, "\n")
}
