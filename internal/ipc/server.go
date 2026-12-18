package ipc

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	core "github.com/ayuilos/myaoi/internal/core"
)

const (
	defaultMaxConcurrentLLM = 4
	maxJSONBodyBytes        = 1 << 20  // 1 MiB
	maxMediaBodyBytes       = 16 << 20 // 16 MiB
)

// Server exposes core.Workspace (never core.Admin) over an owner-only (0600)
// local Unix domain socket with per-provider authorization and concurrency throttling.
type Server struct {
	ws       core.Workspace
	desktop  DesktopBridge
	sockPath string
	sem      chan struct{}

	mu   sync.Mutex
	ln   net.Listener
	srv  *http.Server
	done chan struct{}
}

// NewServer creates a local UDS Workspace server bound to sockPath.
func NewServer(ws core.Workspace, sockPath string) *Server {
	return NewServerWithDesktop(ws, sockPath, nil)
}

// NewServerWithDesktop creates a local UDS Workspace server with an optional
// DesktopBridge for opt-in panel/capture actions.
func NewServerWithDesktop(ws core.Workspace, sockPath string, desktop DesktopBridge) *Server {
	return &Server{
		ws:       ws,
		desktop:  desktop,
		sockPath: sockPath,
		sem:      make(chan struct{}, defaultMaxConcurrentLLM),
	}
}

func (s *Server) extWS() (core.ExternalWorkspace, bool) {
	ext, ok := s.ws.(core.ExternalWorkspace)
	return ext, ok
}

// SocketPath returns the Unix socket path this server binds to.
func (s *Server) SocketPath() string { return s.sockPath }

// Start binds the Unix socket with 0600 permissions and begins serving.
func (s *Server) Start() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.ln != nil {
		return nil
	}
	if strings.TrimSpace(s.sockPath) == "" {
		return errors.New("empty socket path")
	}
	if err := os.MkdirAll(filepath.Dir(s.sockPath), 0o700); err != nil {
		return err
	}
	// Remove a stale socket only if no active process is listening on it.
	if _, err := os.Stat(s.sockPath); err == nil {
		conn, dialErr := net.DialTimeout("unix", s.sockPath, 150*time.Millisecond)
		if dialErr == nil {
			_ = conn.Close()
			return fmt.Errorf("socket %s is already active", s.sockPath)
		}
		_ = os.Remove(s.sockPath)
	}
	ln, err := net.Listen("unix", s.sockPath)
	if err != nil {
		return err
	}
	if err := os.Chmod(s.sockPath, 0o600); err != nil {
		_ = ln.Close()
		_ = os.Remove(s.sockPath)
		return err
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /v1/status", s.handleStatus)
	mux.HandleFunc("GET /v1/blocks", s.handleBlocks)
	mux.HandleFunc("GET /v1/flows", s.handleListFlows)
	mux.HandleFunc("POST /v1/flows", s.handleSaveFlow)
	mux.HandleFunc("DELETE /v1/flows/{id}", s.handleDeleteFlow)
	mux.HandleFunc("POST /v1/flows/validate", s.handleValidateFlow)
	mux.HandleFunc("POST /v1/flows/draft", s.handleDraftFlow)
	mux.HandleFunc("POST /v1/flows/run", s.handleRunFlow)
	mux.HandleFunc("POST /v1/translate", s.handleTranslate)
	mux.HandleFunc("POST /v1/rewrite", s.handleRewrite)
	mux.HandleFunc("POST /v1/ocr", s.handleOCR)
	mux.HandleFunc("GET /v1/history", s.handleHistory)
	mux.HandleFunc("GET /v1/layout", s.handleGetLayout)
	mux.HandleFunc("POST /v1/layout", s.handleUpdateLayout)
	mux.HandleFunc("GET /v1/theme", s.handleGetTheme)
	mux.HandleFunc("POST /v1/theme", s.handleUpdateTheme)
	mux.HandleFunc("POST /v1/theme/draft", s.handleDraftTheme)
	mux.HandleFunc("POST /v1/desktop/open", s.handleDesktopOpen)
	mux.HandleFunc("POST /v1/desktop/capture", s.handleDesktopCapture)
	mux.HandleFunc("POST /v1/tts", s.handleTTS)

	srv := &http.Server{
		Handler:           mux,
		ReadHeaderTimeout: 10 * time.Second,
	}
	done := make(chan struct{})
	s.ln = ln
	s.srv = srv
	s.done = done
	go func() {
		defer close(done)
		_ = srv.Serve(ln)
	}()
	return nil
}

// Close shuts down the HTTP server gracefully and removes the socket file.
func (s *Server) Close() error {
	s.mu.Lock()
	srv, ln, done := s.srv, s.ln, s.done
	s.srv, s.ln, s.done = nil, nil, nil
	s.mu.Unlock()
	if srv == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	err := srv.Shutdown(ctx)
	if ln != nil {
		_ = ln.Close()
	}
	if done != nil {
		<-done
	}
	_ = os.Remove(s.sockPath)
	return err
}

func (s *Server) acquire(ctx context.Context) (func(), error) {
	select {
	case s.sem <- struct{}{}:
		return func() { <-s.sem }, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, code int, err error) {
	msg := ""
	if err != nil {
		msg = err.Error()
	}
	writeJSON(w, code, ErrorResponse{Error: msg})
}

func decodeBody(w http.ResponseWriter, r *http.Request, limit int64, dst any) error {
	r.Body = http.MaxBytesReader(w, r.Body, limit)
	dec := json.NewDecoder(r.Body)
	if err := dec.Decode(dst); err != nil {
		return fmt.Errorf("无效的请求 JSON：%w", err)
	}
	return nil
}

func checkProviderAllowed(cfg core.Config, explicitID, fallbackID string) error {
	var p core.Provider
	var ok bool
	if explicitID != "" {
		p, ok = cfg.ProviderExact(explicitID)
		if !ok {
			return errors.New("指定的服务商不存在")
		}
	} else {
		p, ok = cfg.Provider(fallbackID)
		if !ok {
			return core.ErrNoProvider
		}
	}
	if !slices.Contains(cfg.ExternalProviders, p.ID) {
		return fmt.Errorf("服务商 %q 未授权外部 CLI/Agent 调用，请在「设置 › 高级 › 外部 CLI / Agent 集成」中勾选", p.Name)
	}
	return nil
}

func cloneFlowForExternal(f core.Flow) core.Flow {
	out := f
	if len(f.Stages) > 0 {
		out.Stages = make([]core.FlowStage, len(f.Stages))
		for i, st := range f.Stages {
			stCopy := st
			if len(st.Steps) > 0 {
				stCopy.Steps = make([]core.FlowStep, len(st.Steps))
				for j, step := range st.Steps {
					stepCopy := step
					if len(step.Config) > 0 {
						cfgCopy := make(map[string]any, len(step.Config))
						for k, v := range step.Config {
							cfgCopy[k] = v
						}
						stepCopy.Config = cfgCopy
					}
					stCopy.Steps[j] = stepCopy
				}
			}
			out.Stages[i] = stCopy
		}
	}
	return out
}

func prepareExternalFlow(cfg core.Config, f core.Flow) (core.Flow, bool, bool, error) {
	out := cloneFlowForExternal(f)
	usesLLM := false
	pinnedSystemOCR := false
	for si := range out.Stages {
		for ti := range out.Stages[si].Steps {
			step := &out.Stages[si].Steps[ti]
			switch step.Block {
			case "transform", "http", "command":
				continue
			case "speak":
				if !cfg.ExternalAllowDesktop {
					return core.Flow{}, false, false, core.ErrExternalDesktopDisabled
				}
				eng, _ := step.Config["engine"].(string)
				eng = strings.ToLower(strings.TrimSpace(eng))
				if eng == core.TTSAI || ((eng == "" || eng == "auto") && cfg.EffectiveTTSSettings().Engine == core.TTSAI) {
					fb := cfg.TTSProvider
					if fb == "" {
						fb = cfg.TextProvider
					}
					if err := checkProviderAllowed(cfg, step.Provider, fb); err != nil {
						return core.Flow{}, false, false, err
					}
					usesLLM = true
				}
				continue
			case "ocr":
				eng, _ := step.Config["engine"].(string)
				if eng == "system" {
					continue
				}
				if eng == "ai" || ((eng == "" || eng == "auto") && cfg.OCREngine == core.OCRAI) {
					if err := checkProviderAllowed(cfg, step.Provider, cfg.OCRProvider); err != nil {
						return core.Flow{}, false, false, err
					}
					usesLLM = true
				} else {
					if checkProviderAllowed(cfg, step.Provider, cfg.OCRProvider) != nil {
						// Pin unauthorized auto OCR steps to offline system OCR so
						// SystemOCR=nil / ErrUnsupported cannot fall through to AI.
						if step.Config == nil {
							step.Config = map[string]any{}
						}
						step.Config["engine"] = "system"
						pinnedSystemOCR = true
					} else {
						usesLLM = true
					}
				}
			default:
				if err := checkProviderAllowed(cfg, step.Provider, cfg.TextProvider); err != nil {
					return core.Flow{}, false, false, err
				}
				usesLLM = true
			}
		}
	}
	return out, usesLLM, pinnedSystemOCR, nil
}

func (s *Server) safeBlocks() []core.BlockSpec {
	var out []core.BlockSpec
	for _, b := range s.ws.Blocks() {
		if b.Trust == core.TrustSafe {
			out = append(out, b)
		}
	}
	return out
}

func (s *Server) safeFlows(snap core.Snapshot) []core.Flow {
	ext, hasExt := s.extWS()
	var out []core.Flow
	for _, f := range snap.Flows {
		if s.ws.ValidateFlow(f) == nil || (hasExt && ext.CanExternalTriggerFlow(f)) {
			out = append(out, f)
		}
	}
	return out
}

func (s *Server) handleStatus(w http.ResponseWriter, r *http.Request) {
	snap := s.ws.Snapshot()
	provs := make([]ProviderSummary, 0, len(snap.Providers))
	for _, ps := range snap.Providers {
		provs = append(provs, ProviderSummary{
			ID:              ps.Provider.ID,
			Kind:            ps.Provider.Kind,
			Name:            ps.Provider.Name,
			Model:           ps.Provider.Model,
			AuthState:       ps.AuthState,
			Usable:          ps.Usable,
			ExternalAllowed: slices.Contains(snap.Config.ExternalProviders, ps.Provider.ID),
		})
	}
	ocrProvID, ocrModel := "", ""
	if ocrProv, ok := snap.Config.SceneProvider("ocr"); ok {
		ocrProvID, ocrModel = ocrProv.ID, ocrProv.Model
	}
	writeJSON(w, http.StatusOK, StatusResponse{
		Rev:                snap.Rev,
		TargetLang:         snap.Config.TargetLang,
		TargetLanguages:    snap.Config.AllTargetLanguages(),
		OCREngine:          snap.Config.OCREngine,
		OCRProvider:        ocrProvID,
		OCRModel:           ocrModel,
		OCRFlowID:          snap.Config.OCRFlowID,
		ExternalAPIEnabled: snap.Config.ExternalAPIEnabled,
		Permissions:        snap.Config.ExternalPermissions(),
		DesktopAvailable:   s.desktop != nil,
		Providers:          provs,
		FlowCount:          len(s.safeFlows(snap)),
		BlockCount:         len(s.safeBlocks()),
	})
}

func (s *Server) handleBlocks(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.safeBlocks())
}

func (s *Server) handleListFlows(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.safeFlows(s.ws.Snapshot()))
}

func (s *Server) handleSaveFlow(w http.ResponseWriter, r *http.Request) {
	var f core.Flow
	if err := decodeBody(w, r, maxJSONBodyBytes, &f); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	saved, err := s.ws.SaveFlow(f)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, saved)
}

func (s *Server) handleDeleteFlow(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(r.PathValue("id"))
	if id == "" {
		writeErr(w, http.StatusBadRequest, errors.New("缺少流水线 ID"))
		return
	}
	snap := s.ws.Snapshot()
	if idx := slices.IndexFunc(snap.Flows, func(f core.Flow) bool { return f.ID == id }); idx >= 0 {
		if s.ws.ValidateFlow(snap.Flows[idx]) != nil {
			writeErr(w, http.StatusForbidden, errors.New("高阶流水线仅允许在原生设置中删除"))
			return
		}
	}
	if err := s.ws.DeleteFlow(id); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"deleted": id})
}

func (s *Server) handleValidateFlow(w http.ResponseWriter, r *http.Request) {
	var f core.Flow
	if err := decodeBody(w, r, maxJSONBodyBytes, &f); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if err := s.ws.ValidateFlow(f); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"valid": true})
}

func (s *Server) handleDraftFlow(w http.ResponseWriter, r *http.Request) {
	var req DraftFlowReq
	if err := decodeBody(w, r, maxJSONBodyBytes, &req); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	cfg := s.ws.Snapshot().Config
	if err := checkProviderAllowed(cfg, "", cfg.TemplateProvider); err != nil {
		writeErr(w, http.StatusForbidden, err)
		return
	}
	release, err := s.acquire(r.Context())
	if err != nil {
		writeErr(w, http.StatusServiceUnavailable, err)
		return
	}
	defer release()

	req.Source.Origin = core.OriginExternal
	if strings.TrimSpace(req.Source.AppName) == "" {
		req.Source.AppName = "CLI / MCP"
	}
	draft, err := s.ws.DraftFlowWithSource(r.Context(), req.Ask, req.Current, req.Source)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, draft)
}

func (s *Server) handleTranslate(w http.ResponseWriter, r *http.Request) {
	var req TranslateReq
	if err := decodeBody(w, r, maxJSONBodyBytes, &req); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	cfg := s.ws.Snapshot().Config
	if err := checkProviderAllowed(cfg, req.ProviderID, cfg.TextProvider); err != nil {
		writeErr(w, http.StatusForbidden, err)
		return
	}
	release, err := s.acquire(r.Context())
	if err != nil {
		writeErr(w, http.StatusServiceUnavailable, err)
		return
	}
	defer release()

	req.Source.Origin = core.OriginExternal
	if strings.TrimSpace(req.Source.AppName) == "" {
		req.Source.AppName = "CLI / MCP"
	}
	creq := core.TranslateRequest{
		Text:       req.Text,
		TargetLang: req.TargetLang,
		ProviderID: req.ProviderID,
		Source:     req.Source,
	}
	if r.URL.Query().Get("stream") == "1" {
		w.Header().Set("Content-Type", "application/x-ndjson; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		enc := json.NewEncoder(w)
		flusher, _ := w.(http.Flusher)
		var writeMu sync.Mutex
		send := func(ev StreamEvent) {
			writeMu.Lock()
			defer writeMu.Unlock()
			_ = enc.Encode(ev)
			if flusher != nil {
				flusher.Flush()
			}
		}
		res, err := s.ws.Translate(r.Context(), creq, func(delta string) {
			send(StreamEvent{Type: "delta", Delta: delta})
		})
		if err != nil {
			send(StreamEvent{Type: "error", Error: err.Error()})
			return
		}
		send(StreamEvent{Type: "result", RunResult: &res})
		return
	}

	res, err := s.ws.Translate(r.Context(), creq, nil)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleRewrite(w http.ResponseWriter, r *http.Request) {
	var req RewriteReq
	if err := decodeBody(w, r, maxJSONBodyBytes, &req); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	cfg := s.ws.Snapshot().Config
	if err := checkProviderAllowed(cfg, req.ProviderID, cfg.TextProvider); err != nil {
		writeErr(w, http.StatusForbidden, err)
		return
	}
	release, err := s.acquire(r.Context())
	if err != nil {
		writeErr(w, http.StatusServiceUnavailable, err)
		return
	}
	defer release()

	req.Source.Origin = core.OriginExternal
	if strings.TrimSpace(req.Source.AppName) == "" {
		req.Source.AppName = "CLI / MCP"
	}
	res, err := s.ws.Rewrite(r.Context(), core.RewriteRequest{
		Text:              req.Text,
		StyleIndex:        req.StyleIndex,
		CustomInstruction: req.CustomInstruction,
		ProviderID:        req.ProviderID,
		Source:            req.Source,
	}, nil)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleOCR(w http.ResponseWriter, r *http.Request) {
	var req OCRReq
	if err := decodeBody(w, r, maxMediaBodyBytes, &req); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	png, err := base64.StdEncoding.DecodeString(strings.TrimSpace(req.ImageBase64))
	if err != nil || len(png) == 0 {
		writeErr(w, http.StatusBadRequest, errors.New("请提供有效的 base64 图像数据"))
		return
	}
	req.Source.Origin = core.OriginExternal
	if strings.TrimSpace(req.Source.AppName) == "" {
		req.Source.AppName = "CLI / MCP"
	}
	cfg := s.ws.Snapshot().Config
	if cfg.OCREngine == core.OCRAI {
		if err := checkProviderAllowed(cfg, "", cfg.OCRProvider); err != nil {
			writeErr(w, http.StatusForbidden, err)
			return
		}
		release, err := s.acquire(r.Context())
		if err != nil {
			writeErr(w, http.StatusServiceUnavailable, err)
			return
		}
		defer release()
		text, err := s.ws.RecognizeImageWithSource(r.Context(), png, req.Source)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, http.StatusOK, OCRResp{Text: text})
		return
	}
	allowErr := checkProviderAllowed(cfg, "", cfg.OCRProvider)
	if allowErr == nil {
		release, err := s.acquire(r.Context())
		if err != nil {
			writeErr(w, http.StatusServiceUnavailable, err)
			return
		}
		defer release()
		text, err := s.ws.RecognizeImageWithSource(r.Context(), png, req.Source)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, http.StatusOK, OCRResp{Text: text})
		return
	}
	sysOCR := core.Flow{
		ID: "ipc.ocr_system", Name: "系统文字识别", Input: core.MediaImage, Enabled: true,
		Stages: []core.FlowStage{{ID: "s1", Steps: []core.FlowStep{{ID: "ocr", Block: "ocr", Config: map[string]any{"engine": "system"}}}}},
	}
	res, err := s.ws.RunFlow(r.Context(), core.FlowRequest{
		Inline: &sysOCR,
		Input: core.FlowInput{
			Image:  png,
			Source: req.Source,
		},
	}, nil)
	if err != nil {
		if errors.Is(err, errors.ErrUnsupported) {
			writeErr(w, http.StatusForbidden, allowErr)
			return
		}
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, OCRResp{Text: res.FinalText})
}

func (s *Server) handleRunFlow(w http.ResponseWriter, r *http.Request) {
	var req RunFlowReq
	if err := decodeBody(w, r, maxMediaBodyBytes, &req); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	var img []byte
	if strings.TrimSpace(req.ImageBase64) != "" {
		decoded, err := base64.StdEncoding.DecodeString(strings.TrimSpace(req.ImageBase64))
		if err != nil {
			writeErr(w, http.StatusBadRequest, errors.New("imageBase64 解码失败"))
			return
		}
		img = decoded
	}

	snap := s.ws.Snapshot()
	var targetFlow core.Flow
	elevatedSaved := false
	if req.Inline != nil {
		targetFlow = *req.Inline
		// Inline flows are ALWAYS strictly TrustSafe; elevated blocks are never allowed inline.
		if err := s.ws.ValidateFlow(targetFlow); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
	} else {
		i := slices.IndexFunc(snap.Flows, func(f core.Flow) bool { return f.ID == req.FlowID })
		if i < 0 {
			writeErr(w, http.StatusNotFound, errors.New("流水线不存在"))
			return
		}
		targetFlow = snap.Flows[i]
		if err := s.ws.ValidateFlow(targetFlow); err != nil {
			ext, ok := s.extWS()
			if !ok || !ext.CanExternalTriggerFlow(targetFlow) {
				writeErr(w, http.StatusForbidden, core.ErrExternalElevatedDisabled)
				return
			}
			elevatedSaved = true
		}
	}
	execFlow, usesLLM, pinnedSystemOCR, err := prepareExternalFlow(snap.Config, targetFlow)
	if err != nil {
		writeErr(w, http.StatusForbidden, err)
		return
	}
	if usesLLM {
		release, err := s.acquire(r.Context())
		if err != nil {
			writeErr(w, http.StatusServiceUnavailable, err)
			return
		}
		defer release()
	}

	req.Source.Origin = core.OriginExternal
	if strings.TrimSpace(req.Source.AppName) == "" {
		req.Source.AppName = "CLI / MCP"
	}
	flowInput := core.FlowInput{
		Text:       req.Text,
		Image:      img,
		TargetLang: req.TargetLang,
		Source:     req.Source,
	}
	runExec := func(onEvent func(core.FlowEvent)) (core.FlowResult, error) {
		if elevatedSaved {
			ext, _ := s.extWS()
			return ext.ExternalRunSavedFlow(r.Context(), req.FlowID, flowInput, pinnedSystemOCR, onEvent)
		}
		return s.ws.RunFlow(r.Context(), core.FlowRequest{
			Inline: &execFlow,
			Input:  flowInput,
		}, onEvent)
	}

	if r.URL.Query().Get("stream") == "1" {
		w.Header().Set("Content-Type", "application/x-ndjson; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		enc := json.NewEncoder(w)
		flusher, _ := w.(http.Flusher)
		var writeMu sync.Mutex
		send := func(ev StreamEvent) {
			writeMu.Lock()
			defer writeMu.Unlock()
			_ = enc.Encode(ev)
			if flusher != nil {
				flusher.Flush()
			}
		}
		res, err := runExec(func(ev core.FlowEvent) {
			ej := toFlowEventJSON(ev)
			send(StreamEvent{Type: "event", Event: &ej})
		})
		if err != nil {
			send(StreamEvent{Type: "error", Error: err.Error()})
			return
		}
		rj := toFlowResultJSON(res)
		send(StreamEvent{Type: "result", FlowResult: &rj})
		return
	}

	res, err := runExec(nil)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, toFlowResultJSON(res))
}

func (s *Server) handleHistory(w http.ResponseWriter, r *http.Request) {
	ext, ok := s.extWS()
	if !ok {
		writeErr(w, http.StatusForbidden, core.ErrExternalHistoryDisabled)
		return
	}
	q := core.HistoryQuery{
		Text:    strings.TrimSpace(r.URL.Query().Get("q")),
		Filter:  strings.TrimSpace(r.URL.Query().Get("filter")),
		AppName: strings.TrimSpace(r.URL.Query().Get("appName")),
		AppID:   strings.TrimSpace(r.URL.Query().Get("appID")),
	}
	if rawLimit := strings.TrimSpace(r.URL.Query().Get("limit")); rawLimit != "" {
		if n, err := strconv.Atoi(rawLimit); err == nil && n > 0 {
			q.Limit = n
		}
	}
	mode := s.ws.Snapshot().Config.ExternalPermissions().HistoryMode
	if strings.EqualFold(strings.TrimSpace(r.URL.Query().Get("format")), "markdown") {
		md, err := ext.ExternalExportHistoryMarkdown(q)
		if err != nil {
			code := http.StatusBadRequest
			if errors.Is(err, core.ErrExternalHistoryDisabled) {
				code = http.StatusForbidden
			}
			writeErr(w, code, err)
			return
		}
		writeJSON(w, http.StatusOK, HistoryListResp{Mode: mode, Markdown: md})
		return
	}
	entries, err := ext.ExternalQueryHistory(q)
	if err != nil {
		code := http.StatusBadRequest
		if errors.Is(err, core.ErrExternalHistoryDisabled) {
			code = http.StatusForbidden
		}
		writeErr(w, code, err)
		return
	}
	writeJSON(w, http.StatusOK, HistoryListResp{Mode: mode, Entries: entries})
}

func (s *Server) handleGetLayout(w http.ResponseWriter, r *http.Request) {
	ext, ok := s.extWS()
	if !ok {
		writeErr(w, http.StatusNotImplemented, errors.New("当前内核不支持工作台布局查询"))
		return
	}
	writeJSON(w, http.StatusOK, ext.ExternalGetLayout())
}

func (s *Server) handleUpdateLayout(w http.ResponseWriter, r *http.Request) {
	ext, ok := s.extWS()
	if !ok {
		writeErr(w, http.StatusForbidden, core.ErrExternalLayoutDisabled)
		return
	}
	var req core.ExternalLayoutUpdate
	if err := decodeBody(w, r, maxJSONBodyBytes, &req); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	layout, err := ext.ExternalUpdateLayout(req)
	if err != nil {
		code := http.StatusBadRequest
		if errors.Is(err, core.ErrExternalLayoutDisabled) || errors.Is(err, core.ErrExternalElevatedDisabled) {
			code = http.StatusForbidden
		}
		writeErr(w, code, err)
		return
	}
	writeJSON(w, http.StatusOK, layout)
}

func (s *Server) handleGetTheme(w http.ResponseWriter, r *http.Request) {
	ext, ok := s.extWS()
	if !ok {
		writeErr(w, http.StatusNotImplemented, errors.New("当前内核不支持主题配置查询"))
		return
	}
	writeJSON(w, http.StatusOK, ext.ExternalGetTheme())
}

func (s *Server) handleUpdateTheme(w http.ResponseWriter, r *http.Request) {
	ext, ok := s.extWS()
	if !ok {
		writeErr(w, http.StatusForbidden, core.ErrExternalLayoutDisabled)
		return
	}
	var req ThemeMutateReq
	if err := decodeBody(w, r, maxJSONBodyBytes, &req); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	var (
		state core.ExternalThemeState
		err   error
	)
	switch {
	case strings.TrimSpace(req.DeleteThemeID) != "":
		state, err = ext.ExternalDeleteCustomTheme(req.DeleteThemeID)
	case req.SaveTheme != nil:
		_, state, err = ext.ExternalSaveCustomTheme(*req.SaveTheme, req.ActivateSaved)
		if err == nil && req.Update != nil {
			state, err = ext.ExternalUpdateTheme(*req.Update)
		}
	case req.Update != nil:
		state, err = ext.ExternalUpdateTheme(*req.Update)
	default:
		state, err = ext.ExternalUpdateTheme(core.AppearanceUpdate{})
	}
	if err != nil {
		code := http.StatusBadRequest
		if errors.Is(err, core.ErrExternalLayoutDisabled) {
			code = http.StatusForbidden
		}
		writeErr(w, code, err)
		return
	}
	writeJSON(w, http.StatusOK, state)
}

func (s *Server) handleDraftTheme(w http.ResponseWriter, r *http.Request) {
	ext, ok := s.extWS()
	if !ok {
		writeErr(w, http.StatusForbidden, core.ErrExternalLayoutDisabled)
		return
	}
	var req DraftThemeReq
	if err := decodeBody(w, r, maxJSONBodyBytes, &req); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	snap := s.ws.Snapshot()
	if !snap.Config.ExternalAllowLayout {
		writeErr(w, http.StatusForbidden, core.ErrExternalLayoutDisabled)
		return
	}
	if err := checkProviderAllowed(snap.Config, "", snap.Config.TemplateProvider); err != nil {
		writeErr(w, http.StatusForbidden, err)
		return
	}
	release, err := s.acquire(r.Context())
	if err != nil {
		writeErr(w, http.StatusServiceUnavailable, err)
		return
	}
	defer release()

	// Re-check external layout & provider permissions after acquiring the semaphore
	// in case the user revoked access while this request waited in queue.
	snap = s.ws.Snapshot()
	if !snap.Config.ExternalAllowLayout {
		writeErr(w, http.StatusForbidden, core.ErrExternalLayoutDisabled)
		return
	}
	if err := checkProviderAllowed(snap.Config, "", snap.Config.TemplateProvider); err != nil {
		writeErr(w, http.StatusForbidden, err)
		return
	}

	req.Source.Origin = core.OriginExternal
	if strings.TrimSpace(req.Source.AppName) == "" {
		req.Source.AppName = "CLI / MCP"
	}
	draft, err := s.ws.DraftThemeWithSource(r.Context(), req.Prompt, req.Source)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}

	resp := DraftThemeResp{
		Draft: draft,
		State: ext.ExternalGetTheme(),
	}
	saveName := strings.TrimSpace(req.SaveAs)
	if saveName != "" || req.Apply {
		themeToSave := draft.Theme
		if saveName != "" {
			themeToSave.ID = ""
			themeToSave.Name = saveName
			saved, state, serr := ext.ExternalSaveCustomTheme(themeToSave, req.Apply)
			if serr != nil {
				writeErr(w, http.StatusBadRequest, serr)
				return
			}
			resp.State = state
			resp.SavedID = saved.ID
		}
		if req.Apply {
			upd := core.AppearanceUpdate{}
			if saveName == "" {
				pal := draft.Theme
				upd.CustomPalette = &pal
			}
			if draft.Mode != "" {
				if idx, valid := core.ParseThemeMode(draft.Mode); valid {
					upd.Theme = &idx
				}
			}
			if draft.GlassMaterial != "" {
				gm := draft.GlassMaterial
				upd.GlassMaterial = &gm
			}
			if draft.GlassFrost != "" {
				gf := draft.GlassFrost
				upd.GlassFrost = &gf
			}
			if draft.CornerRadius > 0 {
				cr := draft.CornerRadius
				upd.CornerRadius = &cr
			}
			if draft.UIDensity != "" {
				ud := draft.UIDensity
				upd.UIDensity = &ud
			}
			if draft.FontFamily != "" {
				ff := draft.FontFamily
				upd.FontFamily = &ff
			}
			if draft.MotionStyle != "" {
				ms := draft.MotionStyle
				upd.MotionStyle = &ms
			}
			state, uerr := ext.ExternalUpdateTheme(upd)
			if uerr != nil {
				writeErr(w, http.StatusBadRequest, uerr)
				return
			}
			resp.State = state
			resp.Applied = true
		}
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) handleDesktopOpen(w http.ResponseWriter, r *http.Request) {
	var req DesktopOpenReq
	if err := decodeBody(w, r, maxJSONBodyBytes, &req); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	snap := s.ws.Snapshot()
	if !snap.Config.ExternalAllowDesktop {
		writeErr(w, http.StatusForbidden, core.ErrExternalDesktopDisabled)
		return
	}
	if s.desktop == nil {
		writeErr(w, http.StatusNotImplemented, errors.New("当前运行模式不支持桌面交互"))
		return
	}
	req.TargetLang = strings.TrimSpace(req.TargetLang)
	if req.TargetLang != "" && !snap.Config.ValidTargetLang(req.TargetLang) {
		writeErr(w, http.StatusBadRequest, core.ErrInvalidTargetLang)
		return
	}
	req.FlowID = strings.TrimSpace(req.FlowID)
	req.SlotID = strings.TrimSpace(req.SlotID)
	if req.FlowID != "" {
		idx := slices.IndexFunc(snap.Flows, func(f core.Flow) bool { return f.ID == req.FlowID })
		if idx < 0 {
			writeErr(w, http.StatusNotFound, core.ErrFlowNotFound)
			return
		}
		targetFlow := snap.Flows[idx]
		if s.ws.ValidateFlow(targetFlow) != nil {
			ext, ok := s.extWS()
			if !ok || !ext.CanExternalTriggerFlow(targetFlow) {
				writeErr(w, http.StatusForbidden, core.ErrExternalElevatedDisabled)
				return
			}
		}
		if req.Run {
			if _, _, _, err := prepareExternalFlow(snap.Config, targetFlow); err != nil {
				writeErr(w, http.StatusForbidden, err)
				return
			}
		}
	} else if req.Run && strings.TrimSpace(req.Text) != "" {
		if err := checkProviderAllowed(snap.Config, "", snap.Config.TextProvider); err != nil {
			writeErr(w, http.StatusForbidden, err)
			return
		}
	}
	resp, err := s.desktop.OpenPanel(r.Context(), req)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) handleDesktopCapture(w http.ResponseWriter, r *http.Request) {
	var req DesktopCaptureReq
	if err := decodeBody(w, r, maxJSONBodyBytes, &req); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	snap := s.ws.Snapshot()
	if !snap.Config.ExternalAllowDesktop {
		writeErr(w, http.StatusForbidden, core.ErrExternalDesktopDisabled)
		return
	}
	if s.desktop == nil {
		writeErr(w, http.StatusNotImplemented, errors.New("当前运行模式不支持桌面交互"))
		return
	}
	req.TargetLang = strings.TrimSpace(req.TargetLang)
	if req.TargetLang != "" && !snap.Config.ValidTargetLang(req.TargetLang) {
		writeErr(w, http.StatusBadRequest, core.ErrInvalidTargetLang)
		return
	}
	req.FlowID = strings.TrimSpace(req.FlowID)
	if req.FlowID != "" {
		idx := slices.IndexFunc(snap.Flows, func(f core.Flow) bool { return f.ID == req.FlowID })
		if idx < 0 {
			writeErr(w, http.StatusNotFound, core.ErrFlowNotFound)
			return
		}
		f := snap.Flows[idx]
		if f.Input != core.MediaImage && f.Input != core.MediaAny {
			writeErr(w, http.StatusBadRequest, errors.New("截图识别流水线必须接受图像输入"))
			return
		}
		if s.ws.ValidateFlow(f) != nil {
			ext, ok := s.extWS()
			if !ok || !ext.CanExternalTriggerFlow(f) {
				writeErr(w, http.StatusForbidden, core.ErrExternalElevatedDisabled)
				return
			}
		}
	}

	png, chosenFlowID, canceled, err := s.desktop.CaptureRegion(r.Context(), req.FlowID)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if canceled || len(png) == 0 {
		writeJSON(w, http.StatusOK, DesktopCaptureResp{Canceled: true})
		return
	}

	src := core.SourceContext{Origin: core.OriginExternal, AppName: "CLI / MCP"}
	if req.RunFlow || req.FlowID != "" {
		execFlowID := strings.TrimSpace(chosenFlowID)
		if execFlowID == "" {
			execFlowID = req.FlowID
		}
		if execFlowID == "" {
			execFlowID = snap.Config.OCRFlowID
		}
		snap = s.ws.Snapshot()
		idx := slices.IndexFunc(snap.Flows, func(f core.Flow) bool { return f.ID == execFlowID })
		if idx < 0 {
			writeErr(w, http.StatusNotFound, core.ErrFlowNotFound)
			return
		}
		targetFlow := snap.Flows[idx]
		elevatedSaved := false
		if s.ws.ValidateFlow(targetFlow) != nil {
			ext, ok := s.extWS()
			if !ok || !ext.CanExternalTriggerFlow(targetFlow) {
				writeErr(w, http.StatusForbidden, core.ErrExternalElevatedDisabled)
				return
			}
			elevatedSaved = true
		}
		execFlow, usesLLM, pinnedSystemOCR, err := prepareExternalFlow(snap.Config, targetFlow)
		if err != nil {
			writeErr(w, http.StatusForbidden, err)
			return
		}
		if usesLLM {
			release, err := s.acquire(r.Context())
			if err != nil {
				writeErr(w, http.StatusServiceUnavailable, err)
				return
			}
			defer release()
		}
		fInput := core.FlowInput{Image: png, TargetLang: req.TargetLang, Source: src}
		var res core.FlowResult
		if elevatedSaved {
			ext, _ := s.extWS()
			res, err = ext.ExternalRunSavedFlow(r.Context(), execFlowID, fInput, pinnedSystemOCR, nil)
		} else {
			res, err = s.ws.RunFlow(r.Context(), core.FlowRequest{Inline: &execFlow, Input: fInput}, nil)
		}
		if err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		rj := toFlowResultJSON(res)
		if req.ShowPanel && strings.TrimSpace(res.FinalText) != "" {
			_, _ = s.desktop.OpenPanel(r.Context(), DesktopOpenReq{Text: res.FinalText, Run: false})
		}
		writeJSON(w, http.StatusOK, DesktopCaptureResp{FlowID: execFlowID, FlowResult: &rj})
		return
	}

	// OCR-only capture: honor the same allowlist / offline-system-OCR rules as handleOCR.
	cfg := s.ws.Snapshot().Config
	var text string
	if cfg.OCREngine == core.OCRAI {
		if err := checkProviderAllowed(cfg, "", cfg.OCRProvider); err != nil {
			writeErr(w, http.StatusForbidden, err)
			return
		}
		release, err := s.acquire(r.Context())
		if err != nil {
			writeErr(w, http.StatusServiceUnavailable, err)
			return
		}
		defer release()
		text, err = s.ws.RecognizeImageWithSource(r.Context(), png, src)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
	} else if allowErr := checkProviderAllowed(cfg, "", cfg.OCRProvider); allowErr == nil {
		release, err := s.acquire(r.Context())
		if err != nil {
			writeErr(w, http.StatusServiceUnavailable, err)
			return
		}
		defer release()
		text, err = s.ws.RecognizeImageWithSource(r.Context(), png, src)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
	} else {
		sysOCR := core.Flow{
			ID: "ipc.ocr_system", Name: "系统文字识别", Input: core.MediaImage, Enabled: true,
			Stages: []core.FlowStage{{ID: "s1", Steps: []core.FlowStep{{ID: "ocr", Block: "ocr", Config: map[string]any{"engine": "system"}}}}},
		}
		res, err := s.ws.RunFlow(r.Context(), core.FlowRequest{
			Inline: &sysOCR,
			Input:  core.FlowInput{Image: png, Source: src},
		}, nil)
		if err != nil {
			if errors.Is(err, errors.ErrUnsupported) {
				writeErr(w, http.StatusForbidden, allowErr)
				return
			}
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		text = res.FinalText
	}
	if req.ShowPanel && strings.TrimSpace(text) != "" {
		_, _ = s.desktop.OpenPanel(r.Context(), DesktopOpenReq{Text: text, Run: false})
	}
	writeJSON(w, http.StatusOK, DesktopCaptureResp{OCRText: text})
}

func (s *Server) handleTTS(w http.ResponseWriter, r *http.Request) {
	var req TTSReq
	if err := decodeBody(w, r, maxJSONBodyBytes, &req); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	snap := s.ws.Snapshot()
	cfg := snap.Config
	ttsCfg := cfg.EffectiveTTSSettings()

	if req.Stop {
		if !cfg.ExternalAllowDesktop {
			writeErr(w, http.StatusForbidden, core.ErrExternalDesktopDisabled)
			return
		}
		sb, ok := s.desktop.(SpeechBridge)
		if !ok || sb == nil {
			writeErr(w, http.StatusNotImplemented, errors.New("当前运行模式不支持本机语音播放"))
			return
		}
		if err := sb.StopSpeech(r.Context()); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, http.StatusOK, TTSResp{Stopped: true})
		return
	}

	if strings.TrimSpace(req.Text) == "" {
		writeErr(w, http.StatusBadRequest, core.ErrEmptyTTSText)
		return
	}

	rawEng := strings.ToLower(strings.TrimSpace(req.Engine))
	if req.Synthesize {
		if rawEng == core.TTSSystem {
			writeErr(w, http.StatusBadRequest, errors.New("离线系统语音不支持直接导出音频文件，请使用 --engine ai"))
			return
		}
		fb := cfg.TTSProvider
		if fb == "" {
			fb = cfg.TextProvider
		}
		if err := checkProviderAllowed(cfg, strings.TrimSpace(req.ProviderID), fb); err != nil {
			writeErr(w, http.StatusForbidden, err)
			return
		}
		release, err := s.acquire(r.Context())
		if err != nil {
			writeErr(w, http.StatusServiceUnavailable, err)
			return
		}
		defer release()
		res, err := s.ws.SynthesizeSpeech(r.Context(), core.SynthesizeRequest{
			Text:       req.Text,
			ProviderID: strings.TrimSpace(req.ProviderID),
			Model:      strings.TrimSpace(req.Model),
			Voice:      strings.TrimSpace(req.Voice),
			Rate:       req.Rate,
			Format:     strings.TrimSpace(req.Format),
		})
		if err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, http.StatusOK, TTSResp{
			Engine:      core.TTSAI,
			ProviderID:  res.ProviderID,
			Model:       res.Model,
			Voice:       res.Voice,
			Format:      res.Format,
			AudioBase64: base64.StdEncoding.EncodeToString(res.Audio),
		})
		return
	}

	if !cfg.ExternalAllowDesktop {
		writeErr(w, http.StatusForbidden, core.ErrExternalDesktopDisabled)
		return
	}
	sb, ok := s.desktop.(SpeechBridge)
	if !ok || sb == nil {
		writeErr(w, http.StatusNotImplemented, errors.New("当前运行模式不支持本机语音播放"))
		return
	}
	eng := rawEng
	if eng == "" {
		eng = ttsCfg.Engine
	}
	eng = core.NormalizeTTSEngine(eng)
	if eng == core.TTSAI {
		fb := cfg.TTSProvider
		if fb == "" {
			fb = cfg.TextProvider
		}
		if err := checkProviderAllowed(cfg, strings.TrimSpace(req.ProviderID), fb); err != nil {
			writeErr(w, http.StatusForbidden, err)
			return
		}
		release, err := s.acquire(r.Context())
		if err != nil {
			writeErr(w, http.StatusServiceUnavailable, err)
			return
		}
		defer release()
	}
	req.Engine = eng
	resp, err := sb.Speak(r.Context(), req)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, resp)
}
