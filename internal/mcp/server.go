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
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"

	core "github.com/ayuilos/myaoi/internal/core"
	"github.com/ayuilos/myaoi/internal/ipc"
)

const supportedProtocolVersion = "2025-06-18"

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

	protoVer atomic.Value // negotiated MCP protocolVersion string

	writeMu sync.Mutex
	out     io.Writer

	cancelMu sync.Mutex
	inFlight map[string]context.CancelFunc
	wg       sync.WaitGroup
}

func (s *Server) negotiatedProtocolVersion() string {
	if v, ok := s.protoVer.Load().(string); ok && v != "" {
		return v
	}
	return supportedProtocolVersion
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
		res = s.handleResourcesList(ctx)
	case "resources/read":
		res, err = s.handleResourcesRead(ctx, req.Params)
	case "prompts/list":
		res, err = s.handlePromptsList(ctx)
	case "prompts/get":
		res, err = s.handlePromptsGet(ctx, req.Params)
	case "tools/list":
		res = s.handleToolsList(ctx)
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
	switch p.ProtocolVersion {
	case "2024-11-05", "2025-03-26", "2025-06-18":
		ver = p.ProtocolVersion
	}
	s.protoVer.Store(ver)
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

func (s *Server) activePerms(ctx context.Context) (core.ExternalPermissions, bool) {
	st, err := s.client.Status(ctx)
	if err != nil {
		return core.ExternalPermissions{HistoryMode: core.ExternalHistoryOff}, false
	}
	return st.Permissions, st.DesktopAvailable
}

func (s *Server) handleResourcesList(ctx context.Context) map[string]any {
	resources := []map[string]any{
		{"uri": "myaoi://status", "name": "Myaoi Status", "description": "Redacted workspace status and provider authorization state", "mimeType": "application/json"},
		{"uri": "myaoi://blocks", "name": "Safe Pipeline Blocks", "description": "Available TrustSafe modular flow blocks", "mimeType": "application/json"},
		{"uri": "myaoi://flows", "name": "Safe Flows & Templates", "description": "Built-in and custom safe flows (plus any human-authorized externally triggerable flows)", "mimeType": "application/json"},
	}
	perms, _ := s.activePerms(ctx)
	if perms.HistoryMode != "" && perms.HistoryMode != core.ExternalHistoryOff {
		resources = append(resources, map[string]any{
			"uri":         "myaoi://history",
			"name":        "Authorized Redacted History",
			"description": "Recent authorized redacted Myaoi text history entries (starred-only or all text per user setting)",
			"mimeType":    "application/json",
		})
	}
	if perms.AllowLayout {
		resources = append(resources,
			map[string]any{
				"uri":         "myaoi://layout",
				"name":        "Workspace Layout & Languages",
				"description": "Current Myaoi panel top-bar tabs (1-9), default OCR flow, shortcut flow targets, and target languages",
				"mimeType":    "application/json",
			},
			map[string]any{
				"uri":         "myaoi://theme",
				"name":        "Appearance & Theme Settings",
				"description": "Current Myaoi theme palette, glass material, frosting density, window opacity, typography, radius, density, panel width, motion style, tray icon style, built-in presets, and saved custom themes",
				"mimeType":    "application/json",
			},
		)
	}
	return map[string]any{"resources": resources}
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
	case "myaoi://history":
		payload, err = s.client.History(ctx, core.HistoryQuery{Limit: 20}, false)
	case "myaoi://layout":
		if perms, _ := s.activePerms(ctx); !perms.AllowLayout {
			return nil, core.ErrExternalLayoutDisabled
		}
		payload, err = s.client.GetLayout(ctx)
	case "myaoi://theme":
		if perms, _ := s.activePerms(ctx); !perms.AllowLayout {
			return nil, core.ErrExternalLayoutDisabled
		}
		payload, err = s.client.GetTheme(ctx)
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
	case "speak":
		return "Speak text aloud via Myaoi TTS (pass-through: returns input text unchanged)."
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

func (s *Server) handleToolsList(ctx context.Context) map[string]any {
	tools := []map[string]any{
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
			"description": "Recognize text and decode 2D matrix codes (QR / Aztec / DataMatrix, plus MicroQR on macOS Vision) from a local PNG file or base64 PNG image (prefers local offline system OCR and 2D barcode decoding).",
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"image_path":   map[string]any{"type": "string", "description": "Path to a local PNG image file"},
					"image_base64": map[string]any{"type": "string", "description": "Base64-encoded PNG image bytes"},
					"format":       map[string]any{"type": "string", "enum": []string{"text", "json"}, "description": "Output format: text (default) or json (returns {text, codes})"},
				},
			},
			"annotations": map[string]any{"readOnlyHint": true, "destructiveHint": false, "idempotentHint": true, "openWorldHint": true},
		},
		{
			"name":        "myaoi_run_flow",
			"description": "Execute a saved/built-in safe Myaoi Stage-Branch pipeline (or human-authorized elevated flow) by flow_id, or dry-run an unsaved inline safe flow JSON object via flow, and return structured branch outputs.",
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"flow_id":     map[string]any{"type": "string", "description": "ID of a saved built-in/custom safe flow or human-authorized elevated flow (provide either flow_id or flow)"},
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
	}

	perms, desktopAvail := s.activePerms(ctx)
	if perms.HistoryMode != "" && perms.HistoryMode != core.ExternalHistoryOff {
		tools = append(tools, map[string]any{
			"name":        "myaoi_search_history",
			"description": "Read-only search and Markdown export over authorized redacted Myaoi text history (starred-only or all text per user setting; never exposes raw screenshots).",
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"query":    map[string]any{"type": "string", "description": "Optional keyword query"},
					"filter":   map[string]any{"type": "string", "description": "Optional filter: all | starred | translate_rewrite | ocr | flow | system_external"},
					"app_name": map[string]any{"type": "string", "description": "Optional source app name filter"},
					"app_id":   map[string]any{"type": "string", "description": "Optional source app bundle ID filter"},
					"limit":    map[string]any{"type": "integer", "description": "Max entries to return (default 20, max 500)"},
					"format":   map[string]any{"type": "string", "enum": []string{"json", "markdown"}, "description": "Output format: json (default) or markdown"},
				},
			},
			"annotations": map[string]any{"readOnlyHint": true, "destructiveHint": false, "idempotentHint": true, "openWorldHint": false},
		})
	}
	if perms.AllowLayout {
		tools = append(tools, map[string]any{
			"name":        "myaoi_update_layout",
			"description": "Update Myaoi panel top-bar tabs (1-9), default OCR flow, shortcut target flow bindings, or target languages (opt-in workspace layout orchestration).",
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"target_lang":             map[string]any{"type": "string", "description": "New default target language (must be whitelisted)"},
					"custom_target_languages": map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "Replace custom target language list"},
					"ocr_flow_id":             map[string]any{"type": "string", "description": "Default screenshot OCR image flow ID"},
					"panel_shortcut_flow_id":  map[string]any{"type": "string", "description": "Flow ID bound to panel shortcut (empty string resets to default)"},
					"ocr_shortcut_flow_id":    map[string]any{"type": "string", "description": "Flow ID bound to screenshot shortcut (empty string resets to default)"},
					"panel_slots":             map[string]any{"type": "array", "items": map[string]any{"type": "object"}, "description": "Full replacement list of 1-9 core.PanelSlot objects"},
					"pin_flow_id":             map[string]any{"type": "string", "description": "Convenience: pin this flow ID to the top bar"},
					"pin_slot_name":           map[string]any{"type": "string", "description": "Optional display name for pin_flow_id"},
					"pin_input_source":        map[string]any{"type": "string", "description": "Optional input source for pin_flow_id (shared|isolated|selection|clipboard|screenshot)"},
					"unpin_slot_id":           map[string]any{"type": "string", "description": "Convenience: remove this slot ID from the top bar"},
				},
			},
			"annotations": map[string]any{"readOnlyHint": false, "destructiveHint": false, "idempotentHint": true, "openWorldHint": false},
		}, map[string]any{
			"name":        "myaoi_configure_theme",
			"description": "Configure Myaoi visual theme, frosted glass material, frosting density, opacity, corner radius, UI density, font family/size, panel width, silk-light motion, tray icon style, delete a custom theme, or draft/apply a cohesive theme from a natural-language prompt via AI.",
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"mode":            map[string]any{"type": "string", "enum": []string{"light", "dark", "system"}, "description": "Color appearance mode"},
					"preset":          map[string]any{"type": "string", "description": "Built-in preset ID (kaki|cerulean|matcha|obsidian|nord|rose) or saved custom theme ID"},
					"accent":          map[string]any{"type": "string", "description": "Custom accent hex color (#RRGGBB); derives full WCAG AA light & dark palettes"},
					"glass_material":  map[string]any{"type": "string", "enum": []string{"frosted", "clear", "solid", "acrylic", "mica"}, "description": "Window backdrop glass material"},
					"glass_frost":     map[string]any{"type": "string", "enum": []string{"clear", "balanced", "dense"}, "description": "Card frosting surface opacity density"},
					"window_opacity":  map[string]any{"type": "number", "description": "Overall window opacity (0.75 to 1.00)"},
					"corner_radius":   map[string]any{"type": "integer", "enum": []int{4, 8, 12}, "description": "Control & card corner radius scale"},
					"ui_density":      map[string]any{"type": "string", "enum": []string{"compact", "standard", "roomy"}, "description": "UI spacing density"},
					"font_family":     map[string]any{"type": "string", "description": "Font family preset (sans|serif|mono) or installed system font family name"},
					"font_size":       map[string]any{"type": "integer", "description": "Result text font size in px (14, 16, or 18) or index (0, 1, 2)"},
					"panel_width":     map[string]any{"type": "string", "enum": []string{"compact", "standard", "wide"}, "description": "Main panel width preset"},
					"motion_style":    map[string]any{"type": "string", "enum": []string{"silk", "minimal", "off"}, "description": "Streaming silk-light animation style"},
					"tray_icon_style": map[string]any{"type": "string", "enum": []string{"template", "color"}, "description": "macOS menu-bar tray icon style"},
					"delete_theme_id": map[string]any{"type": "string", "description": "Delete a saved custom theme by ID"},
					"prompt":          map[string]any{"type": "string", "description": "Natural-language vibe prompt to draft a theme via AI Theme Composer"},
					"apply":           map[string]any{"type": "boolean", "description": "When prompt is set, immediately apply the AI-drafted theme & ergonomic recommendations"},
					"save_as":         map[string]any{"type": "string", "description": "When prompt is set, save the AI-drafted theme under this display name"},
				},
			},
			"annotations": map[string]any{"readOnlyHint": false, "destructiveHint": false, "idempotentHint": false, "openWorldHint": true},
		})
	}
	if perms.AllowDesktop && desktopAvail {
		tools = append(tools, map[string]any{
			"name":        "myaoi_desktop_action",
			"description": "Interact with the running Myaoi desktop UI: open/populate the main panel for human review or launch interactive region screenshot capture (never auto-pastes into other apps).",
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"action":      map[string]any{"type": "string", "enum": []string{"open_panel", "capture_screen"}, "description": "Desktop action to perform"},
					"text":        map[string]any{"type": "string", "description": "For open_panel: text to load into the panel"},
					"flow_id":     map[string]any{"type": "string", "description": "Optional flow ID to activate or run"},
					"slot_id":     map[string]any{"type": "string", "description": "For open_panel: optional panel slot ID to activate"},
					"target_lang": map[string]any{"type": "string", "description": "Optional target language"},
					"run":         map[string]any{"type": "boolean", "description": "For open_panel: immediately execute after populating text"},
					"run_flow":    map[string]any{"type": "boolean", "description": "For capture_screen: run the default/chosen image flow instead of OCR-only"},
					"show_panel":  map[string]any{"type": "boolean", "description": "For capture_screen: also show the result in the main panel"},
				},
				"required": []string{"action"},
			},
			"annotations": map[string]any{"readOnlyHint": false, "destructiveHint": false, "idempotentHint": false, "openWorldHint": true},
		}, map[string]any{
			"name":        "myaoi_speak",
			"description": "Speak text aloud via Myaoi TTS (offline system voice or authorized AI speech model), stop active speech, or export synthesized AI speech audio to a local file.",
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"text":        map[string]any{"type": "string", "description": "Text to speak aloud or synthesize"},
					"stop":        map[string]any{"type": "boolean", "description": "Stop active speech playback"},
					"engine":      map[string]any{"type": "string", "enum": []string{"system", "ai"}, "description": "Optional TTS engine override (defaults to Myaoi setting)"},
					"provider_id": map[string]any{"type": "string", "description": "Optional authorized AI TTS provider ID"},
					"model":       map[string]any{"type": "string", "description": "Optional AI TTS model override"},
					"voice":       map[string]any{"type": "string", "description": "Optional voice name or ID"},
					"rate":        map[string]any{"type": "number", "description": "Optional playback speed (0.5 to 2.0)"},
					"output_path": map[string]any{"type": "string", "description": "Optional local file path to export synthesized AI audio (mp3/wav) instead of playing aloud"},
				},
			},
			"annotations": map[string]any{"readOnlyHint": false, "destructiveHint": false, "idempotentHint": false, "openWorldHint": true},
		})
	}
	return map[string]any{"tools": tools}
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
			Format      string `json:"format"`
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
		resp, err := s.client.RecognizeImageDetail(ctx, png)
		if err != nil {
			return toolTextResult(err.Error(), true), nil
		}
		emitStructured := s.negotiatedProtocolVersion() >= "2025-06-18"
		if strings.EqualFold(strings.TrimSpace(a.Format), "json") {
			raw, _ := json.Marshal(resp)
			res := toolTextResult(string(raw), false)
			if emitStructured {
				res["structuredContent"] = resp
			}
			return res, nil
		}
		outText := resp.Text
		if len(resp.Codes) > 0 {
			joined := core.JoinBarcodePayloads(resp.Codes)
			if strings.TrimSpace(outText) == "" {
				outText = joined
			} else if joined != "" && outText != joined {
				var sb strings.Builder
				sb.WriteString(outText)
				sb.WriteString("\n\n[Detected QR/2D Codes]")
				seen := make(map[string]struct{}, len(resp.Codes))
				for _, c := range resp.Codes {
					p := strings.TrimSpace(c.Payload)
					if p == "" {
						continue
					}
					if _, dup := seen[p]; dup {
						continue
					}
					seen[p] = struct{}{}
					sb.WriteString("\n- ")
					sb.WriteString(p)
				}
				outText = sb.String()
			}
			res := toolTextResult(outText, false)
			if emitStructured {
				res["structuredContent"] = resp
			}
			return res, nil
		}
		return toolTextResult(outText, false), nil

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

	case "myaoi_search_history":
		var a struct {
			Query   string `json:"query"`
			Filter  string `json:"filter"`
			AppName string `json:"app_name"`
			AppID   string `json:"app_id"`
			Limit   int    `json:"limit"`
			Format  string `json:"format"`
		}
		if err := json.Unmarshal(p.Arguments, &a); err != nil {
			return toolTextResult("invalid arguments", true), nil
		}
		if a.Limit <= 0 {
			a.Limit = 20
		}
		asMD := strings.EqualFold(strings.TrimSpace(a.Format), "markdown")
		resp, err := s.client.History(ctx, core.HistoryQuery{
			Text:    a.Query,
			Filter:  a.Filter,
			AppName: a.AppName,
			AppID:   a.AppID,
			Limit:   a.Limit,
		}, asMD)
		if err != nil {
			return toolTextResult(err.Error(), true), nil
		}
		if asMD {
			return toolTextResult(resp.Markdown, false), nil
		}
		data, _ := json.MarshalIndent(resp, "", "  ")
		return toolTextResult(string(data), false), nil

	case "myaoi_update_layout":
		var a struct {
			TargetLang            *string           `json:"target_lang"`
			CustomTargetLanguages *[]string         `json:"custom_target_languages"`
			OCRFlowID             *string           `json:"ocr_flow_id"`
			PanelShortcutFlowID   *string           `json:"panel_shortcut_flow_id"`
			OCRShortcutFlowID     *string           `json:"ocr_shortcut_flow_id"`
			PanelSlots            *[]core.PanelSlot `json:"panel_slots"`
			PinFlowID             string            `json:"pin_flow_id"`
			PinSlotName           string            `json:"pin_slot_name"`
			PinInputSource        string            `json:"pin_input_source"`
			UnpinSlotID           string            `json:"unpin_slot_id"`
		}
		if err := json.Unmarshal(p.Arguments, &a); err != nil {
			return toolTextResult("invalid arguments", true), nil
		}
		req := core.ExternalLayoutUpdate{
			TargetLang:            a.TargetLang,
			CustomTargetLanguages: a.CustomTargetLanguages,
			OCRFlowID:             a.OCRFlowID,
			PanelShortcutFlowID:   a.PanelShortcutFlowID,
			OCRShortcutFlowID:     a.OCRShortcutFlowID,
			PanelSlots:            a.PanelSlots,
		}
		if req.PanelSlots == nil && (strings.TrimSpace(a.PinFlowID) != "" || strings.TrimSpace(a.UnpinSlotID) != "") {
			cur, err := s.client.GetLayout(ctx)
			if err != nil {
				return toolTextResult(err.Error(), true), nil
			}
			slots := append([]core.PanelSlot(nil), cur.PanelSlots...)
			if uid := strings.TrimSpace(a.UnpinSlotID); uid != "" {
				slots = slices.DeleteFunc(slots, func(sl core.PanelSlot) bool { return sl.ID == uid })
			}
			if pid := strings.TrimSpace(a.PinFlowID); pid != "" {
				inKind := core.InputSourceKind(strings.TrimSpace(a.PinInputSource))
				allowSwap := false
				if inKind == "" {
					inKind = core.InputShared
					if fs, ferr := s.client.Flows(ctx); ferr == nil {
						if fi := slices.IndexFunc(fs, func(f core.Flow) bool { return f.ID == pid }); fi >= 0 && core.FlowIsImageInput(fs[fi]) {
							inKind = core.InputScreenshot
							allowSwap = true
						}
					}
				}
				if idx := slices.IndexFunc(slots, func(sl core.PanelSlot) bool { return sl.Kind == core.SlotKindFlow && sl.FlowID == pid }); idx >= 0 {
					if strings.TrimSpace(a.PinSlotName) != "" {
						slots[idx].Name = strings.TrimSpace(a.PinSlotName)
					}
					if strings.TrimSpace(a.PinInputSource) != "" {
						slots[idx].InputSource = core.SlotInputSource{Kind: inKind}
					}
				} else {
					slots, _ = core.InsertPinnedPanelSlot(slots, core.PanelSlot{
						Name:         strings.TrimSpace(a.PinSlotName),
						Kind:         core.SlotKindFlow,
						FlowID:       pid,
						InputSource:  core.SlotInputSource{Kind: inKind},
						AllowOCRSwap: allowSwap,
					})
				}
			}
			req.PanelSlots = &slots
		}
		updated, err := s.client.UpdateLayout(ctx, req)
		if err != nil {
			return toolTextResult(err.Error(), true), nil
		}
		data, _ := json.MarshalIndent(updated, "", "  ")
		return toolTextResult(string(data), false), nil

	case "myaoi_configure_theme":
		var a struct {
			Mode          *string  `json:"mode"`
			Preset        *string  `json:"preset"`
			Accent        *string  `json:"accent"`
			GlassMaterial *string  `json:"glass_material"`
			GlassFrost    *string  `json:"glass_frost"`
			WindowOpacity *float64 `json:"window_opacity"`
			CornerRadius  *int     `json:"corner_radius"`
			UIDensity     *string  `json:"ui_density"`
			FontFamily    *string  `json:"font_family"`
			FontSize      *int     `json:"font_size"`
			PanelWidth    *string  `json:"panel_width"`
			MotionStyle   *string  `json:"motion_style"`
			TrayIconStyle *string  `json:"tray_icon_style"`
			DeleteThemeID string   `json:"delete_theme_id"`
			Prompt        string   `json:"prompt"`
			Apply         bool     `json:"apply"`
			SaveAs        string   `json:"save_as"`
		}
		if err := json.Unmarshal(p.Arguments, &a); err != nil {
			return toolTextResult("invalid arguments", true), nil
		}
		if strings.TrimSpace(a.Prompt) != "" {
			resp, err := s.client.DraftTheme(ctx, ipc.DraftThemeReq{
				Prompt: a.Prompt,
				Apply:  a.Apply,
				SaveAs: a.SaveAs,
			})
			if err != nil {
				if errors.Is(err, context.Canceled) {
					return nil, err
				}
				return toolTextResult(err.Error(), true), nil
			}
			data, _ := json.MarshalIndent(resp, "", "  ")
			return toolTextResult(string(data), false), nil
		}
		if strings.TrimSpace(a.DeleteThemeID) != "" {
			st, err := s.client.MutateTheme(ctx, ipc.ThemeMutateReq{DeleteThemeID: a.DeleteThemeID})
			if err != nil {
				return toolTextResult(err.Error(), true), nil
			}
			data, _ := json.MarshalIndent(st, "", "  ")
			return toolTextResult(string(data), false), nil
		}
		upd := core.AppearanceUpdate{
			ThemePreset:    a.Preset,
			CustomAccent:   a.Accent,
			GlassMaterial:  a.GlassMaterial,
			GlassFrost:     a.GlassFrost,
			WindowOpacity:  a.WindowOpacity,
			CornerRadius:   a.CornerRadius,
			UIDensity:      a.UIDensity,
			FontFamily:     a.FontFamily,
			PanelWidthMode: a.PanelWidth,
			MotionStyle:    a.MotionStyle,
			TrayIconStyle:  a.TrayIconStyle,
		}
		if a.Mode != nil {
			idx, ok := core.ParseThemeMode(*a.Mode)
			if !ok {
				return toolTextResult("mode must be light, dark, or system", true), nil
			}
			upd.Theme = &idx
		}
		if a.FontSize != nil {
			fs := *a.FontSize
			switch fs {
			case 14:
				fs = 0
			case 16:
				fs = 1
			case 18:
				fs = 2
			}
			upd.FontSize = &fs
		}
		st, err := s.client.MutateTheme(ctx, ipc.ThemeMutateReq{Update: &upd})
		if err != nil {
			return toolTextResult(err.Error(), true), nil
		}
		data, _ := json.MarshalIndent(st, "", "  ")
		return toolTextResult(string(data), false), nil

	case "myaoi_desktop_action":
		var a struct {
			Action     string `json:"action"`
			Text       string `json:"text"`
			FlowID     string `json:"flow_id"`
			SlotID     string `json:"slot_id"`
			TargetLang string `json:"target_lang"`
			Run        bool   `json:"run"`
			RunFlow    bool   `json:"run_flow"`
			ShowPanel  bool   `json:"show_panel"`
		}
		if err := json.Unmarshal(p.Arguments, &a); err != nil {
			return toolTextResult("invalid arguments", true), nil
		}
		switch strings.TrimSpace(a.Action) {
		case "open_panel":
			resp, err := s.client.DesktopOpen(ctx, ipc.DesktopOpenReq{
				Text:       a.Text,
				FlowID:     a.FlowID,
				SlotID:     a.SlotID,
				TargetLang: a.TargetLang,
				Run:        a.Run,
			})
			if err != nil {
				return toolTextResult(err.Error(), true), nil
			}
			data, _ := json.MarshalIndent(resp, "", "  ")
			return toolTextResult(string(data), false), nil
		case "capture_screen":
			resp, err := s.client.DesktopCapture(ctx, ipc.DesktopCaptureReq{
				FlowID:     a.FlowID,
				RunFlow:    a.RunFlow,
				ShowPanel:  a.ShowPanel,
				TargetLang: a.TargetLang,
			})
			if err != nil {
				if errors.Is(err, context.Canceled) {
					return nil, err
				}
				return toolTextResult(err.Error(), true), nil
			}
			data, _ := json.MarshalIndent(resp, "", "  ")
			return toolTextResult(string(data), false), nil
		default:
			return toolTextResult("action must be open_panel or capture_screen", true), nil
		}

	case "myaoi_speak":
		var a struct {
			Text       string  `json:"text"`
			Stop       bool    `json:"stop"`
			Engine     string  `json:"engine"`
			ProviderID string  `json:"provider_id"`
			Model      string  `json:"model"`
			Voice      string  `json:"voice"`
			Rate       float64 `json:"rate"`
			OutputPath string  `json:"output_path"`
		}
		if err := json.Unmarshal(p.Arguments, &a); err != nil {
			return toolTextResult("invalid arguments", true), nil
		}
		outPath := strings.TrimSpace(a.OutputPath)
		req := ipc.TTSReq{
			Text:       a.Text,
			Stop:       a.Stop,
			Synthesize: outPath != "" && !a.Stop,
			Engine:     a.Engine,
			ProviderID: a.ProviderID,
			Model:      a.Model,
			Voice:      a.Voice,
			Rate:       a.Rate,
		}
		if outPath != "" {
			ext := strings.ToLower(strings.TrimPrefix(filepath.Ext(outPath), "."))
			switch ext {
			case "mp3", "wav":
				req.Format = ext
			}
		}
		resp, err := s.client.TTS(ctx, req)
		if err != nil {
			if errors.Is(err, context.Canceled) {
				return nil, err
			}
			return toolTextResult(err.Error(), true), nil
		}
		if outPath != "" && !a.Stop {
			raw, err := base64.StdEncoding.DecodeString(resp.AudioBase64)
			if err != nil {
				return toolTextResult(fmt.Sprintf("decode audio failed: %v", err), true), nil
			}
			if err := os.WriteFile(outPath, raw, 0o644); err != nil {
				return toolTextResult(err.Error(), true), nil
			}
			resp.AudioBase64 = ""
			payload := map[string]any{
				"output_path": outPath,
				"bytes":       len(raw),
				"engine":      resp.Engine,
				"provider_id": resp.ProviderID,
				"model":       resp.Model,
				"voice":       resp.Voice,
				"format":      resp.Format,
			}
			data, _ := json.MarshalIndent(payload, "", "  ")
			return toolTextResult(string(data), false), nil
		}
		data, _ := json.MarshalIndent(resp, "", "  ")
		return toolTextResult(string(data), false), nil

	default:
		return nil, fmt.Errorf("unknown tool: %s", p.Name)
	}
}
