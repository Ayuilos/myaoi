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
	text := p.Arguments["text"]
	target := p.Arguments["target_lang"]
	if target == "" {
		if st, err := s.client.Status(ctx); err == nil && st.TargetLang != "" {
			target = st.TargetLang
		} else {
			target = core.TargetLanguages[0]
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

func renderFlowForHostPrompt(f core.Flow, text, target string) string {
	// Single-step prompt flow renders directly for host LLM execution (zero double-hop).
	if len(f.Stages) == 1 && len(f.Stages[0].Steps) == 1 && f.Stages[0].Steps[0].Block == "prompt" {
		cfg := f.Stages[0].Steps[0].Config
		sys, _ := cfg["system"].(string)
		pr, _ := cfg["prompt"].(string)
		replace := func(s string) string {
			s = strings.ReplaceAll(s, "{{target_lang}}", target)
			s = strings.ReplaceAll(s, "{{prev}}", text)
			s = strings.ReplaceAll(s, "{{text}}", text)
			s = strings.ReplaceAll(s, "{{input}}", text)
			return s
		}
		if sys != "" {
			return replace(sys) + "\n\n" + replace(pr)
		}
		return replace(pr)
	}
	var b strings.Builder
	fmt.Fprintf(&b, "Apply Myaoi pipeline %q (%s) targeting %s.\n", f.Name, f.Description, target)
	for si, st := range f.Stages {
		fmt.Fprintf(&b, "Stage %d:\n", si+1)
		for _, step := range st.Steps {
			fmt.Fprintf(&b, "- %s (%s)\n", step.Name, step.Block)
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
				"description": "Recognize text from a local PNG file or base64 PNG image (prefers local macOS Vision OCR offline).",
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
				"description": "Execute a saved or built-in safe Myaoi Stage-Branch pipeline (serial/parallel) and return structured branch outputs.",
				"inputSchema": map[string]any{
					"type": "object",
					"properties": map[string]any{
						"flow_id":     map[string]any{"type": "string", "description": "ID of a safe built-in or custom flow"},
						"text":        map[string]any{"type": "string", "description": "Input text"},
						"image_path":  map[string]any{"type": "string", "description": "Optional path to a PNG image for image flows"},
						"target_lang": map[string]any{"type": "string", "description": "Optional target language"},
					},
					"required": []string{"flow_id"},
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
			FlowID     string `json:"flow_id"`
			Text       string `json:"text"`
			ImagePath  string `json:"image_path"`
			TargetLang string `json:"target_lang"`
		}
		if err := json.Unmarshal(p.Arguments, &a); err != nil {
			return toolTextResult("invalid arguments", true), nil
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
			FlowID:      a.FlowID,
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
