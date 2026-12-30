package ipc

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	core "github.com/ayuilos/myaoi/internal/core"
)

// ErrNotRunning is returned when the Myaoi Unix socket is missing or refuses connections.
var ErrNotRunning = errors.New("无法连接到运行中的喵译")

// ProviderSummary is the strictly redacted provider status exposed over local IPC.
type ProviderSummary struct {
	ID              string `json:"id"`
	Kind            string `json:"kind"`
	Name            string `json:"name"`
	Model           string `json:"model"`
	AuthState       string `json:"authState"`
	Usable          bool   `json:"usable"`
	ExternalAllowed bool   `json:"externalAllowed"`
}

// StatusResponse summarizes the running Myaoi workspace without secrets or history.
type StatusResponse struct {
	Rev                uint64            `json:"rev"`
	TargetLang         string            `json:"targetLang"`
	TargetLanguages    []string          `json:"targetLanguages,omitempty"`
	OCREngine          string            `json:"ocrEngine,omitempty"`
	OCRProvider        string            `json:"ocrProvider,omitempty"`
	OCRModel           string            `json:"ocrModel,omitempty"`
	OCRFlowID          string            `json:"ocrFlowID"`
	ExternalAPIEnabled bool                     `json:"externalAPIEnabled"`
	Permissions        core.ExternalPermissions `json:"permissions"`
	DesktopAvailable   bool                     `json:"desktopAvailable,omitempty"`
	Providers          []ProviderSummary        `json:"providers"`
	FlowCount          int                      `json:"flowCount"`
	BlockCount         int                      `json:"blockCount"`
}

type HistoryListResp struct {
	Mode     string              `json:"mode"`
	Entries  []core.HistoryEntry `json:"entries,omitempty"`
	Markdown string              `json:"markdown,omitempty"`
}

type DesktopOpenReq struct {
	Text       string `json:"text,omitempty"`
	FlowID     string `json:"flowID,omitempty"`
	SlotID     string `json:"slotID,omitempty"`
	TargetLang string `json:"targetLang,omitempty"`
	Run        bool   `json:"run,omitempty"`
}

type DesktopOpenResp struct {
	Opened       bool   `json:"opened"`
	ActiveSlotID string `json:"activeSlotID,omitempty"`
	FlowID       string `json:"flowID,omitempty"`
}

type DesktopCaptureReq struct {
	FlowID     string `json:"flowID,omitempty"`
	RunFlow    bool   `json:"runFlow,omitempty"`
	ShowPanel  bool   `json:"showPanel,omitempty"`
	TargetLang string `json:"targetLang,omitempty"`
}

type DesktopCaptureResp struct {
	Canceled   bool            `json:"canceled,omitempty"`
	FlowID     string          `json:"flowID,omitempty"`
	OCRText    string          `json:"ocrText,omitempty"`
	Codes      []core.Barcode  `json:"codes,omitempty"`
	FlowResult *FlowResultJSON `json:"flowResult,omitempty"`
}

// DesktopBridge connects local IPC desktop actions to the native GUI shell
// without introducing any mygo dependency into internal/ipc.
type DesktopBridge interface {
	OpenPanel(ctx context.Context, req DesktopOpenReq) (DesktopOpenResp, error)
	CaptureRegion(ctx context.Context, preferredFlowID string) (png []byte, chosenFlowID string, canceled bool, err error)
}

// SpeechBridge is an optional interface implemented alongside DesktopBridge to
// support audible local TTS playback and stop commands over IPC.
type SpeechBridge interface {
	Speak(ctx context.Context, req TTSReq) (TTSResp, error)
	StopSpeech(ctx context.Context) error
}

type TTSReq struct {
	Text       string             `json:"text,omitempty"`
	Stop       bool               `json:"stop,omitempty"`
	Synthesize bool               `json:"synthesize,omitempty"`
	Engine     string             `json:"engine,omitempty"`
	ProviderID string             `json:"providerID,omitempty"`
	Model      string             `json:"model,omitempty"`
	Voice      string             `json:"voice,omitempty"`
	Rate       float64            `json:"rate,omitempty"`
	Format     string             `json:"format,omitempty"`
	Source     core.SourceContext `json:"source,omitempty"`
}

type TTSResp struct {
	Spoken      bool   `json:"spoken,omitempty"`
	Stopped     bool   `json:"stopped,omitempty"`
	Engine      string `json:"engine,omitempty"`
	ProviderID  string `json:"providerID,omitempty"`
	Model       string `json:"model,omitempty"`
	Voice       string `json:"voice,omitempty"`
	Format      string `json:"format,omitempty"`
	AudioBase64 string `json:"audioBase64,omitempty"`
}

type TranslateReq struct {
	Text       string             `json:"text"`
	TargetLang string             `json:"targetLang,omitempty"`
	ProviderID string             `json:"providerID,omitempty"`
	Source     core.SourceContext `json:"source,omitempty"`
}

type RewriteReq struct {
	Text              string             `json:"text"`
	StyleIndex        int                `json:"styleIndex"`
	CustomInstruction string             `json:"customInstruction,omitempty"`
	ProviderID        string             `json:"providerID,omitempty"`
	Source            core.SourceContext `json:"source,omitempty"`
}

type OCRReq struct {
	ImageBase64 string             `json:"imageBase64"`
	Source      core.SourceContext `json:"source,omitempty"`
}

type OCRResp struct {
	Text  string         `json:"text"`
	Codes []core.Barcode `json:"codes,omitempty"`
}

type RunFlowReq struct {
	FlowID      string             `json:"flowID,omitempty"`
	Inline      *core.Flow         `json:"inline,omitempty"`
	Text        string             `json:"text,omitempty"`
	ImageBase64 string             `json:"imageBase64,omitempty"`
	TargetLang  string             `json:"targetLang,omitempty"`
	Source      core.SourceContext `json:"source,omitempty"`
}

type DraftFlowReq struct {
	Ask     string             `json:"ask"`
	Current *core.Flow         `json:"current,omitempty"`
	Source  core.SourceContext `json:"source,omitempty"`
}

type ThemeMutateReq struct {
	Update        *core.AppearanceUpdate `json:"update,omitempty"`
	SaveTheme     *core.CustomTheme      `json:"saveTheme,omitempty"`
	ActivateSaved bool                   `json:"activateSaved,omitempty"`
	DeleteThemeID string                 `json:"deleteThemeID,omitempty"`
}

type DraftThemeReq struct {
	Prompt string             `json:"prompt"`
	Apply  bool               `json:"apply,omitempty"`
	SaveAs string             `json:"saveAs,omitempty"`
	Source core.SourceContext `json:"source,omitempty"`
}

type DraftThemeResp struct {
	Draft   core.ThemeDraft         `json:"draft"`
	Applied bool                    `json:"applied,omitempty"`
	SavedID string                  `json:"savedID,omitempty"`
	State   core.ExternalThemeState `json:"state"`
}

type ErrorResponse struct {
	Error string `json:"error"`
}

// StreamEvent is one NDJSON line returned by streaming IPC endpoints (?stream=1).
type StreamEvent struct {
	Type       string          `json:"type"` // "delta" | "event" | "result" | "error"
	Delta      string          `json:"delta,omitempty"`
	Event      *FlowEventJSON  `json:"event,omitempty"`
	RunResult  *core.RunResult `json:"runResult,omitempty"`
	FlowResult *FlowResultJSON `json:"flowResult,omitempty"`
	Error      string          `json:"error,omitempty"`
}

// FlowEventJSON is the JSON-serializable wire representation of core.FlowEvent.
type FlowEventJSON struct {
	Kind             core.FlowEventKind `json:"kind"`
	StageIndex       int                `json:"stageIndex"`
	StepID           string             `json:"stepID,omitempty"`
	StepName         string             `json:"stepName,omitempty"`
	Block            string             `json:"block,omitempty"`
	Delta            string             `json:"delta,omitempty"`
	Output           string             `json:"output,omitempty"`
	ElapsedMs        int64              `json:"elapsedMs,omitempty"`
	Codes            []core.Barcode     `json:"codes,omitempty"`
	QRShortCircuited bool               `json:"qrShortCircuited,omitempty"`
	Error            string             `json:"error,omitempty"`
}

// StepResultJSON is the JSON-serializable wire representation of core.StepResult.
type StepResultJSON struct {
	StageIndex       int            `json:"stageIndex"`
	StepID           string         `json:"stepID"`
	StepName         string         `json:"stepName,omitempty"`
	Block            string         `json:"block"`
	ProviderID       string         `json:"providerID,omitempty"`
	Output           string         `json:"output,omitempty"`
	Skipped          bool           `json:"skipped,omitempty"`
	ElapsedMs        int64          `json:"elapsedMs,omitempty"`
	Codes            []core.Barcode `json:"codes,omitempty"`
	QRShortCircuited bool           `json:"qrShortCircuited,omitempty"`
	Error            string         `json:"error,omitempty"`
}

// FlowResultJSON is the JSON-serializable wire representation of core.FlowResult.
type FlowResultJSON struct {
	FlowID           string           `json:"flowID"`
	FlowName         string           `json:"flowName"`
	FinalText        string           `json:"finalText"`
	Branches         []StepResultJSON `json:"branches,omitempty"`
	Steps            []StepResultJSON `json:"steps,omitempty"`
	ElapsedMs        int64            `json:"elapsedMs,omitempty"`
	Codes            []core.Barcode   `json:"codes,omitempty"`
	QRShortCircuited bool             `json:"qrShortCircuited,omitempty"`
}

func toFlowEventJSON(ev core.FlowEvent) FlowEventJSON {
	out := FlowEventJSON{
		Kind:             ev.Kind,
		StageIndex:       ev.StageIndex,
		StepID:           ev.StepID,
		StepName:         ev.StepName,
		Block:            ev.Block,
		Delta:            ev.Delta,
		Output:           ev.Output,
		ElapsedMs:        ev.Elapsed.Milliseconds(),
		Codes:            append([]core.Barcode(nil), ev.Codes...),
		QRShortCircuited: ev.QRShortCircuited,
	}
	if ev.Err != nil {
		out.Error = ev.Err.Error()
	}
	return out
}

func toStepResultJSON(r core.StepResult) StepResultJSON {
	out := StepResultJSON{
		StageIndex:       r.StageIndex,
		StepID:           r.StepID,
		StepName:         r.StepName,
		Block:            r.Block,
		ProviderID:       r.ProviderID,
		Output:           r.Output,
		Skipped:          r.Skipped,
		ElapsedMs:        r.Elapsed.Milliseconds(),
		Codes:            append([]core.Barcode(nil), r.Codes...),
		QRShortCircuited: r.QRShortCircuited,
	}
	if r.Err != nil {
		out.Error = r.Err.Error()
	}
	return out
}

func toFlowResultJSON(r core.FlowResult) FlowResultJSON {
	out := FlowResultJSON{
		FlowID:           r.FlowID,
		FlowName:         r.FlowName,
		FinalText:        r.FinalText,
		ElapsedMs:        r.Elapsed.Milliseconds(),
		Codes:            append([]core.Barcode(nil), r.Codes...),
		QRShortCircuited: r.QRShortCircuited,
	}
	if len(r.Branches) > 0 {
		out.Branches = make([]StepResultJSON, len(r.Branches))
		for i, b := range r.Branches {
			out.Branches[i] = toStepResultJSON(b)
		}
	}
	if len(r.Steps) > 0 {
		out.Steps = make([]StepResultJSON, len(r.Steps))
		for i, s := range r.Steps {
			out.Steps[i] = toStepResultJSON(s)
		}
	}
	return out
}

// UserDataDir returns the default Myaoi user data directory, honoring MYAOI_DATA.
func UserDataDir() string {
	if d := strings.TrimSpace(os.Getenv("MYAOI_DATA")); d != "" {
		return d
	}
	home, _ := os.UserHomeDir()
	switch runtime.GOOS {
	case "darwin":
		return filepath.Join(home, "Library", "Application Support", "Myaoi")
	case "windows":
		if appData := os.Getenv("APPDATA"); appData != "" {
			return filepath.Join(appData, "Myaoi")
		}
		return filepath.Join(home, "AppData", "Roaming", "Myaoi")
	default:
		if xdg := os.Getenv("XDG_CONFIG_HOME"); xdg != "" {
			return filepath.Join(xdg, "Myaoi")
		}
		return filepath.Join(home, ".config", "Myaoi")
	}
}

// DefaultSocketPath returns the Unix socket path inside dataDir.
func DefaultSocketPath(dataDir string) string {
	if strings.TrimSpace(dataDir) == "" {
		dataDir = UserDataDir()
	}
	return filepath.Join(dataDir, "myaoi.sock")
}

// ResolveSocketPath resolves the socket path in precedence order:
// explicit flag > MYAOI_SOCK env > DefaultSocketPath(UserDataDir()).
func ResolveSocketPath(flagValue string) string {
	if v := strings.TrimSpace(flagValue); v != "" {
		return v
	}
	if v := strings.TrimSpace(os.Getenv("MYAOI_SOCK")); v != "" {
		return v
	}
	return DefaultSocketPath(UserDataDir())
}
