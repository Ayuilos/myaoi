package mcp

import (
	"bufio"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"
	"sync"

	core "github.com/ayuilos/myaoi/internal/core"
	"github.com/ayuilos/myaoi/internal/ipc"
)

const supportedProtocolVersion = "2025-03-26"

type rpcRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type rpcResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Result  any             `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

type rpcNotification struct {
	JSONRPC string `json:"jsonrpc"`
	Method  string `json:"method"`
	Params  any    `json:"params,omitempty"`
}

// Server is a thin JSON-RPC 2.0 MCP stdio adapter backed exclusively by an
// ipc.Client (which exposes only core.Workspace).
type Server struct {
	client  *ipc.Client
	version string

	writeMu sync.Mutex
	out     io.Writer

	cancelMu sync.Mutex
	inFlight map[string]context.CancelFunc
	wg       sync.WaitGroup
}

// NewServer creates a thin MCP stdio adapter over client.
func NewServer(client *ipc.Client, version string) *Server {
	return &Server{
		client:   client,
		version:  version,
		inFlight: map[string]context.CancelFunc{},
	}
}

// Serve reads newline-delimited JSON-RPC messages from stdin until EOF or ctx
// cancellation and writes responses/notifications to stdout.
func (s *Server) Serve(ctx context.Context, stdin io.Reader, stdout io.Writer) error {
	s.out = stdout
	sc := bufio.NewScanner(stdin)
	sc.Buffer(make([]byte, 0, 64<<10), 16<<20)

	for sc.Scan() {
		if ctx.Err() != nil {
			break
		}
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		var req rpcRequest
		if err := json.Unmarshal([]byte(line), &req); err != nil {
			s.sendResponse(nil, nil, &rpcError{Code: -32700, Message: "invalid JSON"})
			continue
		}
		if req.Method == "notifications/cancelled" {
			s.handleCancelNotification(req.Params)
			continue
		}
		if len(req.ID) == 0 || string(req.ID) == "null" {
			// Other notifications (e.g. notifications/initialized) require no response.
			continue
		}
		// Handle tools/call asynchronously so notifications/cancelled can arrive
		// while a long-running LLM or flow call is executing.
		if req.Method == "tools/call" {
			reqCopy := req
			s.wg.Add(1)
			go func() {
				defer s.wg.Done()
				s.dispatchRequest(ctx, reqCopy)
			}()
			continue
		}
		s.dispatchRequest(ctx, req)
	}
	if ctx.Err() != nil {
		s.cancelAll()
	}
	s.wg.Wait()
	return sc.Err()
}

func canonicalID(raw json.RawMessage) string {
	return strings.TrimSpace(string(raw))
}

func (s *Server) registerInFlight(id string, cancel context.CancelFunc) {
	s.cancelMu.Lock()
	s.inFlight[id] = cancel
	s.cancelMu.Unlock()
}

func (s *Server) unregisterInFlight(id string) {
	s.cancelMu.Lock()
	delete(s.inFlight, id)
	s.cancelMu.Unlock()
}

func (s *Server) handleCancelNotification(params json.RawMessage) {
	var p struct {
		RequestID json.RawMessage `json:"requestId"`
	}
	if json.Unmarshal(params, &p) != nil || len(p.RequestID) == 0 {
		return
	}
	key := canonicalID(p.RequestID)
	s.cancelMu.Lock()
	cancel := s.inFlight[key]
	s.cancelMu.Unlock()
	if cancel != nil {
		cancel()
	}
}

func (s *Server) cancelAll() {
	s.cancelMu.Lock()
	for _, cancel := range s.inFlight {
		cancel()
	}
	s.cancelMu.Unlock()
}

func (s *Server) sendResponse(id json.RawMessage, result any, rpcErr *rpcError) {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	_ = json.NewEncoder(s.out).Encode(rpcResponse{
		JSONRPC: "2.0",
		ID:      id,
		Result:  result,
		Error:   rpcErr,
	})
}

func (s *Server) sendNotification(method string, params any) {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	_ = json.NewEncoder(s.out).Encode(rpcNotification{
		JSONRPC: "2.0",
		Method:  method,
		Params:  params,
	})
}

func (s *Server) dispatchRequest(parent context.Context, req rpcRequest) {
	idKey := canonicalID(req.ID)
	ctx, cancel := context.WithCancel(parent)
	s.registerInFlight(idKey, cancel)
	defer func() {
		s.unregisterInFlight(idKey)
		cancel()
	}()

	var res any
	var err error
	switch req.Method {
	case "initialize":
		res = s.handleInitialize(req.Params)
	case "ping":
		res = map[string]any{}
	case "resources/list":
		res = s.handleResourcesList()
	case "resources/read":
		res, err = s.handleResourcesRead(ctx, req.Params)
	case "prompts/list":
		res, err = s.handlePromptsList(ctx)
	case "prompts/get":
		res, err = s.handlePromptsGet(ctx, req.Params)
	case "tools/list":
		res = s.handleToolsList()
	case "tools/call":
		res, err = s.handleToolsCall(ctx, req.Params)
	default:
		s.sendResponse(req.ID, nil, &rpcError{Code: -32601, Message: "method not found: " + req.Method})
		return
	}
	if err != nil {
		code := -32000
		if errors.Is(err, context.Canceled) {
			code = -32800
		}
		s.sendResponse(req.ID, nil, &rpcError{Code: code, Message: err.Error()})
		return
	}
	s.sendResponse(req.ID, res, nil)
}

func (s *Server) handleInitialize(params json.RawMessage) map[string]any {
	var p struct {
		ProtocolVersion string `json:"protocolVersion"`
	}
	_ = json.Unmarshal(params, &p)
	ver := supportedProtocolVersion
	if p.ProtocolVersion == "2024-11-05" || p.ProtocolVersion == "2025-03-26" {
		ver = p.ProtocolVersion
	}
	return map[string]any{
		"protocolVersion": ver,
		"capabilities": map[string]any{
			"resources": map[string]any{},
			"prompts":   map[string]any{},
			"tools":     map[string]any{},
		},
		"serverInfo": map[string]any{
			"name":    "myaoi",
			"version": s.version,
		},
	}
}

func (s *Server) handleResourcesList() map[string]any {
	return map[string]any{
		"resources": []map[string]any{
			{"uri": "myaoi://status", "name": "Myaoi Status", "description": "Redacted workspace status and provider authorization state", "mimeType": "application/json"},
			{"uri": "myaoi://blocks", "name": "Safe Pipeline Blocks", "description": "Available TrustSafe modular flow blocks", "mimeType": "application/json"},
			{"uri": "myaoi://flows", "name": "Safe Flows & Templates", "description": "Built-in and custom safe flows and legacy templates", "mimeType": "application/json"},
		},
	}
}

func (s *Server) handleResourcesRead(ctx context.Context, params json.RawMessage) (map[string]any, error) {
	var p struct {
		URI string `json:"uri"`
	}
	if err := json.Unmarshal(params, &p); err != nil {
		return nil, errors.New("invalid resources/read params")
	}
	var payload any
	var err error
	switch p.URI {
	case "myaoi://status":
		payload, err = s.client.Status(ctx)
	case "myaoi://blocks":
		payload, err = s.client.Blocks(ctx)
	case "myaoi://flows":
		payload, err = s.client.Flows(ctx)
	default:
		return nil, fmt.Errorf("unknown resource URI: %s", p.URI)
	}
	if err != nil {
		return nil, err
	}
	data, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		return nil, err
	}
	return map[string]any{
		"contents": []map[string]any{{
			"uri":      p.URI,
			"mimeType": "application/json",
			"text":     string(data),
		}},
	}, nil
}

func (s *Server) handlePromptsList(ctx context.Context) (map[string]any, error) {
	flows, err := s.client.Flows(ctx)
	if err != nil {
		return nil, err
	}
	prompts := make([]map[string]any, 0, len(flows))
	for _, f := range flows {
		if f.Input == core.MediaImage {
			continue
		}
		prompts = append(prompts, map[string]any{
			"name":        f.ID,
			"description": f.Name + " — " + f.Description,
			"arguments": []map[string]any{
				{"name": "text", "description": "Text to process", "required": true},
				{"name": "target_lang", "description": "Target language (optional)", "required": false},
			},
		})
	}
	return map[string]any{"prompts": prompts}, nil
}

func (s *Server) handlePromptsGet(ctx context.Context, params json.RawMessage) (map[string]any, error) {
	var p struct {
		Name      string            `json:"name"`
		Arguments map[string]string `json:"arguments"`
	}
	if err := json.Unmarshal(params, &p); err != nil {
		return nil, errors.New("invalid prompts/get params")
	}
	flows, err := s.client.Flows(ctx)
	if err != nil {
		return nil, err
	}
	idx := slices.IndexFunc(flows, func(f core.Flow) bool { return f.ID == p.Name })
	if idx < 0 {
		return nil, fmt.Errorf("prompt not found: %s", p.Name)
	}
	f := flows[idx]
	if f.Input == core.MediaImage {
		return nil, fmt.Errorf("prompt %s requires image input; use myaoi_run_flow instead", p.Name)
	}
	text := p.Arguments["text"]
	target := strings.TrimSpace(p.Arguments["target_lang"])
	st, stErr := s.client.Status(ctx)
	if target == "" {
		if stErr == nil && st.TargetLang != "" {
			target = st.TargetLang
		} else {
			target = core.TargetLanguages[0]
		}
	} else {
		valid := false
		if stErr == nil && len(st.TargetLanguages) > 0 {
			valid = slices.Contains(st.TargetLanguages, target)
		} else {
			valid = core.ValidTargetLang(target)
		}
		if !valid {
			return nil, core.ErrInvalidTargetLang
		}
	}
	rendered := renderFlowForHostPrompt(f, text, target)
	return map[string]any{
		"description": f.Name,
		"messages": []map[string]any{{
			"role": "user",
			"content": map[string]any{
				"type": "text",
				"text": rendered,
			},
		}},
	}, nil
}

func intFromConfig(cfg map[string]any, key string) (int, bool) {
	v, ok := cfg[key]
	if !ok {
		return 0, false
	}
	switch x := v.(type) {
	case int:
		return x, true
	case int64:
		return int(x), true
	case float64:
		if float64(int(x)) == x {
			return int(x), true
		}
	}
	return 0, false
}

func stringFromConfig(cfg map[string]any, key string) string {
	s, _ := cfg[key].(string)
	return s
}

func formatConditionSummary(c *core.Condition) string {
	if c == nil {
		return ""
	}
	var parts []string
	if c.InputKind != "" {
		parts = append(parts, "inputKind="+string(c.InputKind))
	}
	if c.AppID != "" {
		parts = append(parts, "appID="+c.AppID)
	}
	if c.AppName != "" {
		parts = append(parts, "appName="+c.AppName)
	}
	if c.MinLen > 0 {
		parts = append(parts, fmt.Sprintf("minLen>=%d", c.MinLen))
	}
	if c.MaxLen > 0 {
		parts = append(parts, fmt.Sprintf("maxLen<=%d", c.MaxLen))
	}
	if c.Matches != "" {
		parts = append(parts, fmt.Sprintf("matches=%q", c.Matches))
	}
	if c.NotMatches != "" {
		parts = append(parts, fmt.Sprintf("notMatches=%q", c.NotMatches))
	}
	if c.NonEmpty {
		parts = append(parts, "nonEmpty=true")
	}
	return strings.Join(parts, ", ")
}

func renderStepInstruction(step core.FlowStep, target string) string {
	const sourceLangText = "the language of the text"
	replaceMeta := func(s string) string {
		s = strings.ReplaceAll(s, "{{target_lang}}", target)
		s = strings.ReplaceAll(s, "{{source_lang}}", sourceLangText)
		return s
	}
	switch step.Block {
	case "prompt":
		sys := strings.TrimSpace(replaceMeta(stringFromConfig(step.Config, "system")))
		pr := strings.TrimSpace(replaceMeta(stringFromConfig(step.Config, "prompt")))
		if sys != "" && pr != "" {
			return "System: " + sys + "\nPrompt: " + pr
		}
		if sys != "" {
			return "System: " + sys
		}
		return pr
	case "translate":
		stepTarget := strings.TrimSpace(stringFromConfig(step.Config, "target_lang"))
		if stepTarget == "" {
			stepTarget = target
		}
		out := core.TranslatePrompt(stepTarget)
		if glossary := strings.TrimSpace(replaceMeta(stringFromConfig(step.Config, "glossary"))); glossary != "" {
			out += "\nUse these glossary entries consistently where they apply:\n" + glossary
		}
		return out
	case "rewrite":
		inst := strings.TrimSpace(replaceMeta(stringFromConfig(step.Config, "instruction")))
		if n, ok := intFromConfig(step.Config, "style_index"); ok && n >= 0 && n < len(core.RewriteStyles) {
			inst = core.RewriteStyles[n].Instruction
		}
		if inst == "" {
			inst = "Improve its clarity and structure."
		}
		return core.RewritePrompt(inst)
	case "transform":
		op := stringFromConfig(step.Config, "op")
		switch op {
		case "trim":
			return "Deterministic transform (trim): trim leading and trailing whitespace."
		case "unwrap_lines":
			return "Deterministic transform (unwrap_lines): unwrap hard line breaks within paragraphs while preserving blank lines, headings, lists, and fenced code blocks."
		case "regex_replace":
			return fmt.Sprintf("Deterministic transform (regex_replace): replace pattern %q with %q.", stringFromConfig(step.Config, "pattern"), stringFromConfig(step.Config, "replacement"))
		case "regex_extract":
			return fmt.Sprintf("Deterministic transform (regex_extract): extract matches of pattern %q.", stringFromConfig(step.Config, "pattern"))
		case "join":
			return "Deterministic transform (join): combine prior outputs using template:\n" + replaceMeta(stringFromConfig(step.Config, "template"))
		case "glossary_lookup":
			return "Deterministic transform (glossary_lookup): match relevant terms from glossary:\n" + stringFromConfig(step.Config, "glossary")
		default:
			return "Deterministic transform (" + op + ")."
		}
	case "ocr":
		eng := stringFromConfig(step.Config, "engine")
		if eng == "" {
			eng = "auto"
		}
		pr := strings.TrimSpace(replaceMeta(stringFromConfig(step.Config, "prompt")))
		if pr != "" {
			return fmt.Sprintf("OCR (engine=%s): %s", eng, pr)
		}
		return fmt.Sprintf("OCR (engine=%s): %s", eng, core.OCRPrompt)
	default:
		return ""
	}
}

func renderFlowForHostPrompt(f core.Flow, text, target string) string {
	// Single-step unconditional flows render directly for host LLM execution (zero double-hop).
	if len(f.Stages) == 1 && len(f.Stages[0].Steps) == 1 && f.Stages[0].When == nil && f.Stages[0].Steps[0].When == nil {
		step := f.Stages[0].Steps[0]
		switch step.Block {
		case "prompt":
			sys := stringFromConfig(step.Config, "system")
			pr := stringFromConfig(step.Config, "prompt")
			hasInputPlaceholder := strings.Contains(pr, "{{text}}") || strings.Contains(pr, "{{prev}}") || strings.Contains(pr, "{{input}}") ||
				strings.Contains(sys, "{{text}}") || strings.Contains(sys, "{{prev}}") || strings.Contains(sys, "{{input}}")
			replace := func(s string) string {
				s = strings.ReplaceAll(s, "{{target_lang}}", target)
				s = strings.ReplaceAll(s, "{{source_lang}}", "the language of the text")
				s = strings.ReplaceAll(s, "{{prev}}", text)
				s = strings.ReplaceAll(s, "{{text}}", text)
				s = strings.ReplaceAll(s, "{{input}}", text)
				return s
			}
			var out string
			if sys != "" {
				out = replace(sys) + "\n\n" + replace(pr)
			} else {
				out = replace(pr)
			}
			if !hasInputPlaceholder && text != "" {
				out += "\n\n" + text
			}
			return out
		case "translate", "rewrite":
			inst := renderStepInstruction(step, target)
			if text != "" {
				return inst + "\n\n" + text
			}
			return inst
		}
	}

	var b strings.Builder
	fmt.Fprintf(&b, "Apply Myaoi pipeline %q (%s) targeting %s.\n", f.Name, f.Description, target)
	fmt.Fprintln(&b, "Execute the stages in order. Variables: {{input}} is the original Input below; {{prev}} / {{text}} is the previous stage's output (or Input in Stage 1); {{steps.<id>}} refers to an earlier step's output.")
	for si, st := range f.Stages {
		header := fmt.Sprintf("\nStage %d", si+1)
		if len(st.Steps) > 1 {
			header += " (parallel branches — output a clearly labeled section for each branch)"
		}
		if cond := formatConditionSummary(st.When); cond != "" {
			header += " [when: " + cond + "]"
		}
		fmt.Fprintln(&b, header+":")
		for _, step := range st.Steps {
			title := step.Name
			if title == "" {
				title = step.ID
			}
			stepLine := fmt.Sprintf("- [%s] %s (%s)", step.ID, title, step.Block)
			if cond := formatConditionSummary(step.When); cond != "" {
				stepLine += " [when: " + cond + "]"
			}
			fmt.Fprintln(&b, stepLine)
			if inst := strings.TrimSpace(renderStepInstruction(step, target)); inst != "" {
				for _, line := range strings.Split(inst, "\n") {
					fmt.Fprintf(&b, "  %s\n", line)
				}
			}
		}
	}
	if text != "" {
		fmt.Fprintf(&b, "\nInput:\n%s", text)
	}
	return b.String()
}

func (s *Server) handleToolsList() map[string]any {
	return map[string]any{
		"tools": []map[string]any{
			{
				"name":        "myaoi_translate",
				"description": "Translate text to a whitelisted target language using Myaoi's configured provider.",
				"inputSchema": map[string]any{
					"type": "object",
					"properties": map[string]any{
						"text":        map[string]any{"type": "string", "description": "Source text to translate"},
						"target_lang": map[string]any{"type": "string", "description": "Target language (optional; defaults to Myaoi setting)"},
						"provider_id": map[string]any{"type": "string", "description": "Optional authorized provider ID"},
					},
					"required": []string{"text"},
				},
				"annotations": map[string]any{"readOnlyHint": true, "destructiveHint": false, "idempotentHint": false, "openWorldHint": true},
			},
			{
				"name":        "myaoi_ocr",
				"description": "Recognize text from a local PNG file or base64 PNG image (prefers local system OCR offline).",
				"inputSchema": map[string]any{
					"type": "object",
					"properties": map[string]any{
						"image_path":   map[string]any{"type": "string", "description": "Path to a local PNG image file"},
						"image_base64": map[string]any{"type": "string", "description": "Base64-encoded PNG image bytes"},
					},
				},
				"annotations": map[string]any{"readOnlyHint": true, "destructiveHint": false, "idempotentHint": true, "openWorldHint": false},
			},
			{
				"name":        "myaoi_run_flow",
				"description": "Execute a saved/built-in safe Myaoi Stage-Branch pipeline by flow_id, or dry-run an unsaved inline safe flow JSON object via flow, and return structured branch outputs.",
				"inputSchema": map[string]any{
					"type": "object",
					"properties": map[string]any{
						"flow_id":     map[string]any{"type": "string", "description": "ID of a saved built-in or custom safe flow (provide either flow_id or flow)"},
						"flow":        map[string]any{"type": "object", "description": "Optional unsaved inline safe core.Flow JSON object for dry-run without saving (provide either flow_id or flow)"},
						"text":        map[string]any{"type": "string", "description": "Input text"},
						"image_path":  map[string]any{"type": "string", "description": "Optional path to a PNG image for image flows"},
						"target_lang": map[string]any{"type": "string", "description": "Optional target language"},
					},
				},
				"annotations": map[string]any{"readOnlyHint": true, "destructiveHint": false, "idempotentHint": false, "openWorldHint": true},
			},
			{
				"name":        "myaoi_compose_flow",
				"description": "Draft a new or incrementally revised safe Myaoi Stage-Branch pipeline JSON from natural language without saving it.",
				"inputSchema": map[string]any{
					"type": "object",
					"properties": map[string]any{
						"request": map[string]any{"type": "string", "description": "Natural-language description of the pipeline to create or modify"},
						"current": map[string]any{"type": "object", "description": "Optional existing flow JSON to refine"},
					},
					"required": []string{"request"},
				},
				"annotations": map[string]any{"readOnlyHint": true, "destructiveHint": false, "idempotentHint": false, "openWorldHint": true},
			},
			{
				"name":        "myaoi_save_flow",
				"description": "Validate and save a custom safe Myaoi flow (built-in IDs and elevated http/command blocks are rejected).",
				"inputSchema": map[string]any{
					"type": "object",
					"properties": map[string]any{
						"flow": map[string]any{"type": "object", "description": "Complete safe core.Flow JSON object"},
					},
					"required": []string{"flow"},
				},
				"annotations": map[string]any{"readOnlyHint": false, "destructiveHint": false, "idempotentHint": true, "openWorldHint": false},
			},
		},
	}
}

func toolTextResult(text string, isErr bool) map[string]any {
	return map[string]any{
		"content": []map[string]any{{"type": "text", "text": text}},
		"isError": isErr,
	}
}

func (s *Server) handleToolsCall(ctx context.Context, params json.RawMessage) (map[string]any, error) {
	var p struct {
		Name      string          `json:"name"`
		Arguments json.RawMessage `json:"arguments"`
		Meta      struct {
			ProgressToken any `json:"progressToken,omitempty"`
		} `json:"_meta,omitempty"`
	}
	if err := json.Unmarshal(params, &p); err != nil {
		return nil, errors.New("invalid tools/call params")
	}

	switch p.Name {
	case "myaoi_translate":
		var a struct {
			Text       string `json:"text"`
			TargetLang string `json:"target_lang"`
			ProviderID string `json:"provider_id"`
		}
		if err := json.Unmarshal(p.Arguments, &a); err != nil {
			return toolTextResult("invalid arguments", true), nil
		}
		res, err := s.client.Translate(ctx, ipc.TranslateReq{Text: a.Text, TargetLang: a.TargetLang, ProviderID: a.ProviderID}, nil)
		if err != nil {
			if errors.Is(err, context.Canceled) {
				return nil, err
			}
			return toolTextResult(err.Error(), true), nil
		}
		return toolTextResult(res.Text, false), nil

	case "myaoi_ocr":
		var a struct {
			ImagePath   string `json:"image_path"`
			ImageBase64 string `json:"image_base64"`
		}
		if err := json.Unmarshal(p.Arguments, &a); err != nil {
			return toolTextResult("invalid arguments", true), nil
		}
		var png []byte
		var err error
		if strings.TrimSpace(a.ImagePath) != "" {
			png, err = os.ReadFile(a.ImagePath)
		} else if strings.TrimSpace(a.ImageBase64) != "" {
			png, err = base64.StdEncoding.DecodeString(strings.TrimSpace(a.ImageBase64))
		} else {
			return toolTextResult("image_path or image_base64 is required", true), nil
		}
		if err != nil {
			return toolTextResult(err.Error(), true), nil
		}
		text, err := s.client.RecognizeImage(ctx, png)
		if err != nil {
			return toolTextResult(err.Error(), true), nil
		}
		return toolTextResult(text, false), nil

	case "myaoi_run_flow":
		var a struct {
			FlowID     string     `json:"flow_id"`
			Flow       *core.Flow `json:"flow"`
			Text       string     `json:"text"`
			ImagePath  string     `json:"image_path"`
			TargetLang string     `json:"target_lang"`
		}
		if err := json.Unmarshal(p.Arguments, &a); err != nil {
			return toolTextResult("invalid arguments", true), nil
		}
		flowID := strings.TrimSpace(a.FlowID)
		hasID := flowID != ""
		hasInline := a.Flow != nil
		if !hasID && !hasInline {
			return toolTextResult("either flow_id or flow is required", true), nil
		}
		if hasID && hasInline {
			return toolTextResult("provide either flow_id or flow, not both", true), nil
		}
		var imgB64 string
		if strings.TrimSpace(a.ImagePath) != "" {
			png, err := os.ReadFile(a.ImagePath)
			if err != nil {
				return toolTextResult(err.Error(), true), nil
			}
			imgB64 = base64.StdEncoding.EncodeToString(png)
		}
		var onEvent func(ipc.FlowEventJSON)
		if p.Meta.ProgressToken != nil {
			token := p.Meta.ProgressToken
			progress := 0
			onEvent = func(ev ipc.FlowEventJSON) {
				if ev.Kind == core.EventStepDone || ev.Kind == core.EventStepStart {
					progress++
					s.sendNotification("notifications/progress", map[string]any{
						"progressToken": token,
						"progress":      progress,
						"message":       fmt.Sprintf("%s: %s", ev.Kind, ev.StepName),
					})
				}
			}
		}
		res, err := s.client.RunFlow(ctx, ipc.RunFlowReq{
			FlowID:      flowID,
			Inline:      a.Flow,
			Text:        a.Text,
			ImageBase64: imgB64,
			TargetLang:  a.TargetLang,
		}, onEvent)
		if err != nil {
			if errors.Is(err, context.Canceled) {
				return nil, err
			}
			return toolTextResult(err.Error(), true), nil
		}
		data, _ := json.MarshalIndent(res, "", "  ")
		return toolTextResult(string(data), false), nil

	case "myaoi_compose_flow":
		var a struct {
			Request string     `json:"request"`
			Current *core.Flow `json:"current"`
		}
		if err := json.Unmarshal(p.Arguments, &a); err != nil {
			return toolTextResult("invalid arguments", true), nil
		}
		draft, err := s.client.DraftFlow(ctx, a.Request, a.Current)
		if err != nil {
			return toolTextResult(err.Error(), true), nil
		}
		data, _ := json.MarshalIndent(draft, "", "  ")
		return toolTextResult(string(data), false), nil

	case "myaoi_save_flow":
		var a struct {
			Flow core.Flow `json:"flow"`
		}
		if err := json.Unmarshal(p.Arguments, &a); err != nil {
			return toolTextResult("invalid arguments", true), nil
		}
		saved, err := s.client.SaveFlow(ctx, a.Flow)
		if err != nil {
			return toolTextResult(err.Error(), true), nil
		}
		data, _ := json.MarshalIndent(saved, "", "  ")
		return toolTextResult(string(data), false), nil

	default:
		return nil, fmt.Errorf("unknown tool: %s", p.Name)
	}
}
