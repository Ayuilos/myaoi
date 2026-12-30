package core

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"runtime"
	"strings"
	"sync"
	"time"
)

// engine is the core's execution engine: request preparation, streaming,
// OCR routing, model listing and WorkBuddy session renewal.
var (
	ErrWBExpired     = errors.New("WorkBuddy 登录已过期，请在设置里重新登录")
	ErrWBNotSignedIn = errors.New("WorkBuddy 未登录：请在设置里登录或填写 API Key")
)

// WBRefreshError wraps a WorkBuddy session refresh failure.
type WBRefreshError struct{ Err error }

func (e *WBRefreshError) Error() string {
	return fmt.Sprintf("WorkBuddy 登录续期失败：%v", e.Err)
}
func (e *WBRefreshError) Unwrap() error { return e.Err }

type engine struct {
	store          *Store
	client         *http.Client
	systemOCR      SystemOCRFunc
	detectBarcodes BarcodeDetectorFunc
	systemRichOCR  SystemRichOCRFunc
	speak          SpeakFunc
	stream         StreamFunc
	fetchModels    FetchModelsFunc
	wbEndpoint     string
	authLog        io.Writer
	secretProvider func() []string

	refreshLocks sync.Map // provider ID -> *sync.Mutex
}

func (e *engine) setSecretProvider(fn func() []string) {
	e.secretProvider = fn
}

func newEngine(store *Store, opts Options) *engine {
	e := &engine{
		store:          store,
		client:         opts.HTTPClient,
		systemOCR:      opts.SystemOCR,
		detectBarcodes: opts.DetectBarcodes,
		systemRichOCR:  opts.SystemRichOCR,
		speak:          opts.Speak,
		stream:         opts.Stream,
		fetchModels:    opts.FetchModels,
		wbEndpoint:     opts.WorkBuddyEndpoint,
		authLog:        opts.AuthLog,
	}
	if e.client == nil {
		e.client = &http.Client{Transport: loopbackDirectTransport()}
	}
	if e.stream == nil {
		client := e.client
		e.stream = func(ctx context.Context, req ChatRequest, onDelta func(string)) error {
			return StreamChat(ctx, client, req, onDelta)
		}
	}
	return e
}

func loopbackDirectTransport() http.RoundTripper {
	base, ok := http.DefaultTransport.(*http.Transport)
	if !ok {
		return http.DefaultTransport
	}
	tr := base.Clone()
	origProxy := tr.Proxy
	tr.Proxy = func(req *http.Request) (*url.URL, error) {
		if req != nil && req.URL != nil && IsLoopbackBaseURL(req.URL.String()) {
			return nil, nil
		}
		if origProxy != nil {
			return origProxy(req)
		}
		return http.ProxyFromEnvironment(req)
	}
	return tr
}

func (e *engine) refreshLock(id string) *sync.Mutex {
	v, _ := e.refreshLocks.LoadOrStore(id, &sync.Mutex{})
	return v.(*sync.Mutex)
}

// prepareRequest readies a request to the provider: its key, and for
// WorkBuddy the client headers, renewing the sign-in when it is aged. It
// runs off the UI thread, as renewal is a network call.
func (e *engine) prepareRequest(ctx context.Context, p Provider) (ChatRequest, error) {
	return e.prepareRequestWithKey(ctx, p, e.store.apiKey(p))
}

// prepareRequestWithKey is prepareRequest for a draft form: tempAPIKey,
// when non-empty, is the unsaved key the form currently shows.
func (e *engine) prepareRequestWithKey(ctx context.Context, p Provider, tempAPIKey string) (ChatRequest, error) {
	key := tempAPIKey
	if key == "" {
		key = e.store.apiKey(p)
	}
	req := ChatRequest{BaseURL: p.BaseURL, Kind: p.Kind, Model: strings.TrimSpace(p.Model)}
	if p.Kind == KindChatGPT {
		sess := e.store.loadCGSession(p)
		if sess == nil {
			return req, ErrChatGPTNotSignedIn
		}
		if sess.expired() || sess.aged() {
			if !sess.refreshable() {
				if sess.expired() {
					return req, ErrChatGPTExpired
				}
			} else {
				lock := e.refreshLock(p.ID)
				lock.Lock()
				refreshed := false
				var refreshErr error
				latest := e.store.loadCGSession(p)
				if latest == nil {
					sess = nil
				} else {
					sess = latest
					if sess.expired() || sess.aged() {
						rctx, cancel := context.WithTimeout(ctx, 20*time.Second)
						err := cgRefresh(rctx, e.client, sess)
						cancel()
						if err != nil && sess.expired() {
							refreshErr = err
						}
						if err == nil {
							if err := e.store.saveCGSession(p, sess); err == nil {
								refreshed = true
							}
						}
					}
				}
				lock.Unlock()
				if refreshed {
					_ = e.store.touch()
				}
				if refreshErr != nil {
					return req, &ChatGPTRefreshError{Err: refreshErr}
				}
			}
		}
		if sess == nil {
			return req, ErrChatGPTNotSignedIn
		}
		req.APIKey = sess.AccessToken
		req.Headers = cgHeaders(sess)
		return req, nil
	}
	if p.Kind != KindWorkbuddy {
		req.APIKey = key
		if req.APIKey == "" && p.Kind == KindMagpie {
			req.APIKey = MagpieDefaultKey
		}
		if req.APIKey == "" && !IsKeylessKind(p.Kind) {
			return req, ErrNoAPIKey
		}
		return req, nil
	}

	// WorkBuddy answers a sign-in's session and an API key alike; a saved
	// sign-in goes first.
	if sess := e.store.loadSession(p); sess != nil {
		if sess.expired() || sess.aged() {
			if !sess.refreshable() {
				if sess.expired() {
					return req, ErrWBExpired
				}
			} else {
				// Refresh tokens are single-use. Serialize renewal per provider and
				// re-read the session after taking the lock: a concurrent request
				// may already have spent the old token for us.
				lock := e.refreshLock(p.ID)
				lock.Lock()
				refreshed := false
				var refreshErr error
				latest := e.store.loadSession(p)
				if latest == nil {
					sess = nil
				} else {
					sess = latest
					if sess.expired() || sess.aged() {
						rctx, cancel := context.WithTimeout(ctx, 20*time.Second)
						err := wbRefresh(rctx, e.client, e.wbEndpoint, sess)
						cancel()
						if err != nil && sess.expired() {
							refreshErr = err
						}
						if err == nil {
							if err := e.store.saveSession(p, sess); err == nil {
								refreshed = true
							}
						}
					}
				}
				lock.Unlock()
				// Broadcast after releasing the refresh mutex as well as the store
				// lock, so a subscriber can never nest back into this critical section.
				if refreshed {
					_ = e.store.touch()
				}
				if refreshErr != nil {
					return req, &WBRefreshError{Err: refreshErr}
				}
			}
		}
		if sess != nil {
			req.APIKey = sess.AccessToken
			req.Headers = wbHeaders(sess, "")
			return req, nil
		}
	}
	if key != "" {
		req.APIKey = key
		req.Headers = wbHeaders(nil, key)
		return req, nil
	}
	return req, ErrWBNotSignedIn
}

// run executes one streaming request through the provider of id.
func (e *engine) run(ctx context.Context, providerID, system, user string, image []byte, label string, onDelta func(string)) (RunResult, error) {
	p, ok := e.store.provider(providerID)
	if !ok {
		return RunResult{Label: label, ProviderID: providerID}, ErrNoProvider
	}
	return e.runWithProvider(ctx, p, "", system, user, image, label, onDelta)
}

// runWithProvider executes one streaming request through an explicit provider,
// optionally with an unsaved draft key.
func (e *engine) runWithProvider(ctx context.Context, p Provider, tempAPIKey, system, user string, image []byte, label string, onDelta func(string)) (RunResult, error) {
	return e.runWithProviderOpts(ctx, p, tempAPIKey, system, user, image, label, false, nil, onDelta)
}

func (e *engine) runWithProviderOpts(ctx context.Context, p Provider, tempAPIKey, system, user string, image []byte, label string, skipPrivacyMask bool, temperature *float64, onDelta func(string)) (RunResult, error) {
	start := time.Now()
	result := RunResult{Label: label, ProviderID: p.ID}
	if strings.TrimSpace(p.Model) == "" {
		return result, ErrNoModel
	}
	req, err := e.prepareRequestWithKey(ctx, p, tempAPIKey)
	if err != nil {
		return result, err
	}

	var unmasker *privacyStreamUnmasker
	reqSystem, reqUser := system, user
	if len(image) > 0 && !IsOnDeviceLocalProvider(p) {
		result.SentImageToAI = true
	}
	if !skipPrivacyMask && (strings.TrimSpace(user) != "" || strings.TrimSpace(system) != "") {
		pm := e.store.Snapshot().Config.PrivacyMaskSettings()
		if pm.Enabled && (pm.Secrets || pm.Personal || len(pm.Words) > 0) {
			var known []string
			if e.secretProvider != nil {
				known = e.secretProvider()
			}
			sess := newPrivacyMaskSession(pm, known)
			maskedSys, _ := sess.Mask(system)
			maskedUser, _ := sess.Mask(user)
			if n := sess.Count(); n > 0 {
				reqUser = maskedUser
				if strings.TrimSpace(maskedSys) != "" {
					reqSystem = maskedSys + "\n" + privacyMaskPromptNote
				} else {
					reqSystem = privacyMaskPromptNote
				}
				result.MaskedCount = n
				result.MaskedItems = sess.Items()
				result.MaskedInput = maskedUser
				unmasker = sess.NewStreamUnmasker()
			}
		}
	}

	req.System, req.User, req.Image, req.Temperature = reqSystem, reqUser, image, temperature
	var mu sync.Mutex
	var text strings.Builder
	emit := func(out string) {
		if out == "" {
			return
		}
		mu.Lock()
		text.WriteString(out)
		mu.Unlock()
		if onDelta != nil {
			onDelta(out)
		}
	}
	err = e.stream(ctx, req, func(delta string) {
		if unmasker != nil {
			emit(unmasker.Write(delta))
			return
		}
		emit(delta)
	})
	if unmasker != nil {
		emit(unmasker.Flush())
	}
	result.Elapsed = time.Since(start)
	mu.Lock()
	result.Text = text.String()
	mu.Unlock()
	return result, err
}

// defaultFetchModels lists the models of a provider: WorkBuddy's from its
// product config, the others' from their OpenAI-compatible endpoint.
func (e *engine) defaultFetchModels(ctx context.Context, p Provider, apiKey string) ([]ModelOption, error) {
	if p.Kind == KindChatGPT {
		mu := e.refreshLock(p.ID)
		mu.Lock()
		sess := e.store.loadCGSession(p)
		if sess == nil {
			mu.Unlock()
			return nil, ErrChatGPTNotSignedIn
		}
		if sess.Expires > 0 && time.Now().UnixMilli() >= sess.Expires-60_000 {
			if err := cgRefresh(ctx, e.client, sess); err != nil {
				mu.Unlock()
				return nil, &ChatGPTRefreshError{Err: err}
			}
			_ = e.store.saveCGSession(p, sess)
			e.store.touch()
		}
		mu.Unlock()
		return listChatGPTModels(ctx, e.client, p.BaseURL, sess)
	}
	if p.Kind == KindWorkbuddy {
		sess := e.store.loadSession(p)
		if sess == nil && apiKey == "" {
			return nil, errors.New("WorkBuddy 未登录")
		}
		models, err := wbModels(ctx, e.client, e.wbEndpoint, sess, apiKey)
		if err != nil {
			return nil, err
		}
		out := make([]ModelOption, 0, len(models))
		for _, m := range models {
			label := m.Name
			if label != m.ID {
				label = m.Name + " · " + m.ID
			}
			out = append(out, ModelOption{ID: m.ID, Label: label, Images: m.Images})
		}
		return out, nil
	}
	return ListModels(ctx, e.client, p.BaseURL, p.Kind, apiKey)
}

// listModels lists models, through the test seam when one is injected.
func (e *engine) listModels(ctx context.Context, p Provider, tempAPIKey string) ([]ModelOption, error) {
	key := tempAPIKey
	if key == "" {
		key = e.store.apiKey(p)
	}
	if e.fetchModels != nil {
		return e.fetchModels(ctx, p, key)
	}
	return e.defaultFetchModels(ctx, p, key)
}

// systemOCRName returns the human-readable name of the current platform's
// local/system OCR engine for execution history attribution.
func systemOCRName() string {
	switch runtime.GOOS {
	case "darwin":
		return "macOS Vision"
	case "windows":
		return "Windows OCR"
	case "linux":
		return "Tesseract OCR"
	default:
		return "System OCR"
	}
}

// recognize reads the text of a screenshot, with the system OCR first and
// the configured vision model where the system cannot.
func (e *engine) recognize(ctx context.Context, png []byte) (string, error) {
	res, _, _, err := e.recognizeWithSource(ctx, png)
	return res.Text, err
}

// recognizeImage executes AI OCR on png through provider p using either a
// native dedicated OCR protocol (Mistral /v1/ocr, Zhipu /layout_parsing,
// DeepSeek /v1/tools/ocr) or OpenAI-compatible /chat/completions with
// dedicated OCR prompt, temperature=0 decoding, and cleanup.
func (e *engine) recognizeImage(ctx context.Context, p Provider, tempAPIKey string, protocolOverride OCRProtocol, customPrompt string, image []byte, label string, recordPrompt func(string), onDelta func(string)) (RunResult, error) {
	start := time.Now()
	result := RunResult{Label: label, ProviderID: p.ID}
	prof := ResolveOCRProfile(p, NormalizeOCRProtocol(string(protocolOverride)))
	if strings.TrimSpace(p.Model) == "" && prof.Protocol != OCRProtocolDeepSeek {
		return result, ErrNoModel
	}
	sentRemote := len(image) > 0 && !prof.LocalOnDevice

	switch prof.Protocol {
	case OCRProtocolMistral, OCRProtocolZhipuLayout, OCRProtocolDeepSeek:
		req, err := e.prepareRequestWithKey(ctx, p, tempAPIKey)
		if err != nil {
			result.Elapsed = time.Since(start)
			return result, err
		}
		// Only mark SentImageToAI after pre-flight auth succeeds and we are
		// actually transmitting image bytes over the network.
		result.SentImageToAI = sentRemote
		var text string
		switch prof.Protocol {
		case OCRProtocolMistral:
			if recordPrompt != nil {
				recordPrompt("[mistral /v1/ocr]")
			}
			text, err = RecognizeMistralOCR(ctx, e.client, req, image)
		case OCRProtocolZhipuLayout:
			if recordPrompt != nil {
				recordPrompt("[zhipu /layout_parsing]")
			}
			text, err = RecognizeZhipuLayoutOCR(ctx, e.client, req, image)
		case OCRProtocolDeepSeek:
			if recordPrompt != nil {
				recordPrompt("[deepseek /v1/tools/ocr]")
			}
			text, err = RecognizeDeepSeekOCR(ctx, e.client, req, image)
		}
		result.Elapsed = time.Since(start)
		if err != nil {
			return result, err
		}
		text = CleanOCROutput(text, prof.StripGrounding)
		result.Text = text
		if text != "" && onDelta != nil {
			onDelta(text)
		}
		return result, nil
	default:
		prompt := strings.TrimSpace(customPrompt)
		if prompt == "" {
			prompt = prof.DefaultPrompt
		}
		if recordPrompt != nil {
			recordPrompt(prompt)
		}
		var temp *float64
		if prof.Dedicated {
			zero := 0.0
			temp = &zero
		}
		res, err := e.runWithProviderOpts(ctx, p, tempAPIKey, "", prompt, image, label, true, temp, onDelta)
		if err != nil {
			return res, err
		}
		res.Text = CleanOCROutput(res.Text, prof.StripGrounding)
		return res, nil
	}
}

func stripEchoedBarcodeLines(text string, codes []Barcode) string {
	if strings.TrimSpace(text) == "" || len(codes) == 0 {
		return strings.TrimSpace(text)
	}
	payloads := make(map[string]struct{}, len(codes))
	for _, c := range codes {
		if c.Kind == BarcodeKindNaturalText {
			continue
		}
		if p := strings.TrimSpace(c.Payload); p != "" {
			payloads[p] = struct{}{}
		}
	}
	if len(payloads) == 0 {
		return strings.TrimSpace(text)
	}
	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	kept := make([]string, 0, len(lines))
	for _, l := range lines {
		if _, match := payloads[strings.TrimSpace(l)]; match {
			continue
		}
		kept = append(kept, l)
	}
	return strings.TrimSpace(strings.Join(kept, "\n"))
}

func (e *engine) recognizeRichWithSource(ctx context.Context, png []byte, modeOverride, customPrompt string, stepProto OCRProtocol) (OCRResult, bool, string, error) {
	return e.recognizeRichWithProvider(ctx, png, modeOverride, customPrompt, stepProto, Provider{}, false)
}

func (e *engine) recognizeRichWithProvider(ctx context.Context, png []byte, modeOverride, customPrompt string, stepProto OCRProtocol, explicitProv Provider, hasExplicitProv bool) (OCRResult, bool, string, error) {
	start := time.Now()
	cfg := e.store.Snapshot().Config
	mode := strings.ToLower(strings.TrimSpace(modeOverride))
	if mode == "" {
		mode = "auto"
	}
	useSystem := mode == "system" || (mode == "auto" && cfg.OCREngine != OCRAI)

	var (
		codes        []Barcode
		text         string
		ranLocalText bool
	)
	if useSystem {
		if e.systemRichOCR != nil {
			ranLocalText = true
			t, cs, err := e.systemRichOCR(ctx, png)
			if err == nil {
				return OCRResult{
					Text:    strings.TrimSpace(t),
					Codes:   cs,
					Elapsed: time.Since(start),
				}, true, systemOCRName() + " (system OCR)", nil
			}
			codes = cs
			if mode == "system" || !errors.Is(err, errors.ErrUnsupported) {
				if len(codes) > 0 {
					return OCRResult{Codes: codes, Elapsed: time.Since(start)}, true, "Local 2D Barcode Decoder (system OCR)", nil
				}
				return OCRResult{Codes: cs, Elapsed: time.Since(start)}, true, systemOCRName() + " (system OCR)", err
			}
		} else {
			if e.detectBarcodes != nil {
				if cs, derr := e.detectBarcodes(ctx, png); derr == nil && len(cs) > 0 {
					codes = cs
				}
			}
			if e.systemOCR != nil {
				ranLocalText = true
				t, err := e.systemOCR(ctx, png)
				if err == nil {
					return OCRResult{
						Text:    stripEchoedBarcodeLines(t, codes),
						Codes:   codes,
						Elapsed: time.Since(start),
					}, true, systemOCRName() + " (system OCR)", nil
				}
				if mode == "system" || !errors.Is(err, errors.ErrUnsupported) {
					if len(codes) > 0 {
						return OCRResult{Codes: codes, Elapsed: time.Since(start)}, true, "Local 2D Barcode Decoder (system OCR)", nil
					}
					return OCRResult{Codes: codes, Elapsed: time.Since(start)}, true, systemOCRName() + " (system OCR)", err
				}
			} else if mode == "system" {
				if len(codes) > 0 {
					return OCRResult{Codes: codes, Elapsed: time.Since(start)}, true, "Local 2D Barcode Decoder (system OCR)", nil
				}
				return OCRResult{Elapsed: time.Since(start)}, true, systemOCRName() + " (system OCR)", errors.ErrUnsupported
			}
		}
	} else if e.detectBarcodes != nil {
		if cs, derr := e.detectBarcodes(ctx, png); derr == nil && len(cs) > 0 {
			codes = cs
		}
	} else if e.systemRichOCR != nil {
		// Even when OCRAI is selected, probe local barcode detection if no
		// standalone detector was wired.
		if _, cs, _ := e.systemRichOCR(ctx, png); len(cs) > 0 {
			codes = cs
		}
	}

	// Privacy & token guard: when AI OCR would run on a tightly cropped pure QR
	// code (dominant barcode area >= 36% of image and no custom AI prompt),
	// short-circuit completely offline so pure QR codes never leave the device.
	if len(codes) > 0 && strings.TrimSpace(customPrompt) == "" && BarcodeTotalAreaRatio(codes) >= 0.36 {
		return OCRResult{
			Text:          "",
			Codes:         codes,
			Elapsed:       time.Since(start),
			SentImageToAI: false,
		}, true, "Local 2D Barcode Decoder (system OCR)", nil
	}

	var (
		p  Provider
		ok bool
	)
	if hasExplicitProv {
		p, ok = explicitProv, true
	} else {
		p, ok = cfg.SceneProvider("ocr")
	}
	if !ok {
		if len(codes) > 0 {
			return OCRResult{
				Text:          "",
				Codes:         codes,
				Elapsed:       time.Since(start),
				SentImageToAI: false,
			}, true, "Local 2D Barcode Decoder (system OCR)", nil
		}
		return OCRResult{Elapsed: time.Since(start)}, false, "", ErrNoProvider
	}

	// Hard privacy boundary: images containing a Wi-Fi password or 2FA OTP QR
	// must NEVER be uploaded to a remote cloud AI vision provider regardless of
	// crop ratio or custom prompt. Stay completely offline (opportunistically
	// extracting surrounding text via local system OCR if available).
	if BarcodeContainsSensitiveSecret(codes) && !IsOnDeviceLocalProvider(p) {
		var localText string
		if !ranLocalText {
			if e.systemRichOCR != nil {
				if t, cs, err := e.systemRichOCR(ctx, png); err == nil {
					localText = strings.TrimSpace(t)
					if len(cs) > len(codes) {
						codes = cs
					}
				}
			} else if e.systemOCR != nil {
				if t, err := e.systemOCR(ctx, png); err == nil {
					localText = stripEchoedBarcodeLines(t, codes)
				}
			}
		}
		return OCRResult{
			Text:          localText,
			Codes:         codes,
			Elapsed:       time.Since(start),
			SentImageToAI: false,
		}, true, "Local 2D Barcode Decoder (system OCR)", nil
	}

	proto := stepProto
	if proto == "" || proto == OCRProtocolAuto {
		if p.ID != "" && p.ID == cfg.OCRProvider {
			proto = NormalizeOCRProtocol(cfg.OCRProtocol)
		}
	}
	recordedPrompt := ""
	result, err := e.recognizeImage(ctx, p, "", proto, customPrompt, png, "截图识别", func(pr string) {
		recordedPrompt = pr
	}, nil)
	if err != nil {
		if len(codes) > 0 {
			// Preserve locally decoded QR codes rather than discarding them if remote AI OCR fails.
			return OCRResult{
				Text:          "",
				Codes:         codes,
				Elapsed:       time.Since(start),
				SentImageToAI: result.SentImageToAI,
			}, true, recordedPrompt, nil
		}
		return OCRResult{ProviderID: result.ProviderID, Elapsed: time.Since(start), SentImageToAI: result.SentImageToAI}, false, recordedPrompt, err
	}
	text = stripEchoedBarcodeLines(result.Text, codes)
	return OCRResult{
		Text:          text,
		Codes:         codes,
		ProviderID:    result.ProviderID,
		Elapsed:       time.Since(start),
		SentImageToAI: result.SentImageToAI,
	}, false, recordedPrompt, nil
}

func (e *engine) detectLocalBarcodes(ctx context.Context, png []byte) ([]Barcode, error) {
	if len(png) == 0 {
		return nil, nil
	}
	if e.detectBarcodes != nil {
		return e.detectBarcodes(ctx, png)
	}
	if e.systemRichOCR != nil {
		if _, cs, _ := e.systemRichOCR(ctx, png); len(cs) > 0 {
			return cs, nil
		}
	}
	return nil, nil
}

func (e *engine) recognizeWithSource(ctx context.Context, png []byte) (RunResult, bool, string, error) {
	res, usedSystem, recordedPrompt, err := e.recognizeRichWithSource(ctx, png, "auto", "", OCRProtocolAuto)
	text := res.Text
	if strings.TrimSpace(text) == "" && len(res.Codes) > 0 {
		text = JoinBarcodePayloads(res.Codes)
	}
	return RunResult{
		Text:          text,
		ProviderID:    res.ProviderID,
		Elapsed:       res.Elapsed,
		SentImageToAI: res.SentImageToAI,
	}, usedSystem, recordedPrompt, err
}

// signInWorkBuddy runs WorkBuddy's browser sign-in and stores the session
// under p. Only the account name leaves the core.
func (e *engine) signInWorkBuddy(ctx context.Context, p Provider, openURL func(string)) (string, error) {
	si, err := wbBeginSignIn(ctx, e.client, e.wbEndpoint, e.authLog)
	if err != nil {
		return "", err
	}
	if openURL != nil {
		openURL(si.AuthURL)
	}
	sess, err := si.waitSignIn(ctx, e.client)
	if err != nil {
		return "", err
	}
	if err := e.store.saveSession(p, sess); err != nil {
		return "", err
	}
	if err := e.store.touch(); err != nil {
		return "", err
	}
	return sess.Nickname, nil
}
