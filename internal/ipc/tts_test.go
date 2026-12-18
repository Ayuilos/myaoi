package ipc

import (
	"context"
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	core "github.com/ayuilos/myaoi/internal/core"
)

type fakeDesktopSpeechBridge struct {
	spoken []string
	stops  int
}

func (f *fakeDesktopSpeechBridge) OpenPanel(context.Context, DesktopOpenReq) (DesktopOpenResp, error) {
	return DesktopOpenResp{Opened: true}, nil
}
func (f *fakeDesktopSpeechBridge) CaptureRegion(context.Context, string) ([]byte, string, bool, error) {
	return nil, "", true, nil
}
func (f *fakeDesktopSpeechBridge) Speak(_ context.Context, req TTSReq) (TTSResp, error) {
	f.spoken = append(f.spoken, req.Text)
	return TTSResp{Spoken: true, Engine: req.Engine}, nil
}
func (f *fakeDesktopSpeechBridge) StopSpeech(context.Context) error {
	f.stops++
	return nil
}

type ttsMemSecrets struct{ m map[string][]byte }

func (s *ttsMemSecrets) Get(k string) ([]byte, error) {
	v, ok := s.m[k]
	if !ok {
		return nil, os.ErrNotExist
	}
	return append([]byte(nil), v...), nil
}

func (s *ttsMemSecrets) Set(k string, v []byte) error {
	if v == nil {
		delete(s.m, k)
	} else {
		s.m[k] = append([]byte(nil), v...)
	}
	return nil
}

func TestIPCTTSEndpointPermissionsAndFlowGuard(t *testing.T) {
	fakeMP3 := []byte("ID3-ipc-fake-mp3")
	aiSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/audio/speech") {
			w.Header().Set("Content-Type", "audio/mpeg")
			_, _ = w.Write(fakeMP3)
			return
		}
		http.NotFound(w, r)
	}))
	defer aiSrv.Close()

	dir, err := os.MkdirTemp("/tmp", "myaoi-ipc-tts-*")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })

	cfg := core.DefaultConfig()
	openaiProv := core.Provider{ID: "p-openai", Kind: core.KindOpenAI, Name: "OpenAI", BaseURL: aiSrv.URL + "/v1", Model: "gpt-4o-mini"}
	cgProv := core.Provider{ID: "p-cg", Kind: core.KindChatGPT, Name: "ChatGPT", BaseURL: aiSrv.URL, Model: "gpt-5.3-codex"}
	cfg.Providers = []core.Provider{openaiProv, cgProv}
	cfg.TextProvider = openaiProv.ID
	cfg.TTSProvider = openaiProv.ID
	cfg.ExternalAPIEnabled = true
	cfg.ExternalProviders = []string{openaiProv.ID} // ChatGPT NOT allowed
	cfg.ExternalAllowDesktop = false

	k, err := core.NewWithConfig(cfg, core.Options{
		Secrets: &ttsMemSecrets{m: map[string][]byte{}},
		Speak:   func(context.Context, core.SpeakBlockRequest) error { return nil },
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := k.SaveProvider(openaiProv, "sk-ipc-test"); err != nil {
		t.Fatal(err)
	}

	bridge := &fakeDesktopSpeechBridge{}
	sock := filepath.Join(dir, "myaoi.sock")
	srv := NewServerWithDesktop(k, sock, bridge)
	if err := srv.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = srv.Close() })

	client := NewClient(sock)

	// 1. Audible playback blocked when ExternalAllowDesktop=false.
	if _, err := client.TTS(context.Background(), TTSReq{Text: "hello"}); err == nil {
		t.Fatal("expected 403 for audible TTS when ExternalAllowDesktop=false")
	}

	// 2. External flow with speak block rejected when ExternalAllowDesktop=false.
	speakFlow := core.Flow{
		ID:      "custom.ext_speak",
		Name:    "Ext Speak",
		Input:   core.MediaText,
		Enabled: true,
		Stages:  []core.FlowStage{{ID: "s1", Steps: []core.FlowStep{{ID: "sp", Block: "speak"}}}},
	}
	if _, err := client.RunFlow(context.Background(), RunFlowReq{Inline: &speakFlow, Text: "hi"}, nil); err == nil {
		t.Fatal("expected 403 for external flow containing speak block when ExternalAllowDesktop=false")
	}

	// 3. Synthesize (--out) works without ExternalAllowDesktop for authorized OpenAI provider.
	resp, err := client.TTS(context.Background(), TTSReq{Text: "hello audio", Synthesize: true})
	if err != nil {
		t.Fatalf("Synthesize TTS failed: %v", err)
	}
	gotBytes, err := base64.StdEncoding.DecodeString(resp.AudioBase64)
	if err != nil || string(gotBytes) != string(fakeMP3) {
		t.Fatalf("Synthesize audio mismatch: got=%q err=%v", gotBytes, err)
	}

	// 4. Synthesize rejected for unauthorized ChatGPT provider.
	if _, err := client.TTS(context.Background(), TTSReq{Text: "blocked", Synthesize: true, ProviderID: cgProv.ID}); err == nil {
		t.Fatal("expected 403 for unauthorized ChatGPT provider")
	}

	// 5. Enable ExternalAllowDesktop -> audible Speak and Stop work.
	if err := k.SetExternalPermissions(core.ExternalPermissions{AllowDesktop: true}); err != nil {
		t.Fatal(err)
	}
	if resp, err := client.TTS(context.Background(), TTSReq{Text: "speak aloud"}); err != nil || !resp.Spoken {
		t.Fatalf("audible TTS failed: resp=%+v err=%v", resp, err)
	}
	if resp, err := client.TTS(context.Background(), TTSReq{Stop: true}); err != nil || !resp.Stopped {
		t.Fatalf("stop TTS failed: resp=%+v err=%v", resp, err)
	}
	if len(bridge.spoken) != 1 || bridge.spoken[0] != "speak aloud" || bridge.stops != 1 {
		t.Fatalf("bridge calls mismatch: spoken=%v stops=%d", bridge.spoken, bridge.stops)
	}
}
