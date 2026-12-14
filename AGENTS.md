# Myaoi (喵译) — agent notes

Desktop (macOS / Windows / Linux) AI text panel built with MyGo native UI (`github.com/egoist/mygo`, v1.0.0-beta.13, Go 1.27+). PC only; this is not the Android Miffan app, so `~/miffan/AGENTS.md` does not apply here.

## Commands

```bash
go test ./...                       # unit + headless UI tests (ui.NewTester)
go test -race -count=1 ./...
go vet ./...
go tool mygo vet .
GOOS=windows go build -o /dev/null . && GOOS=linux go build -o /dev/null .   # cross-compile check
go tool mygo generate -o /tmp/myaoi-client.ts .   # regenerate locales/catalog_gen.go after editing locales/*.json
go tool mygo dev                    # run with live reload
go tool mygo build                  # package into build/<os>-<arch>/ (+ .dmg on macOS)
```

## Layout

- `internal/core/` — pure Go stdlib headless kernel (zero `mygo` or `purego` imports):
  - `core.go` — `Core`, `OpenDataDir`, `Workspace` (safe work surface) vs `Admin` (trust-root surface).
  - `store.go` — thread-safe `Store` (`RWMutex`), deep-copied redacted `Snapshot`, out-of-lock `Subscribe`.
  - `engine.go` — unified streaming execution, Vision/AI OCR routing, per-provider serialized WorkBuddy token refresh.
  - `config.go` — `config.json` in `PathUserData`, legacy v0 migration, whitelist sanitization.
  - `vault.go` — AES-256-GCM `Vault` behind `SecretStore`, key masking.
  - `templates.go` — built-in prompts, rewrite styles, target language whitelist, user templates.
  - `flow.go`, `blocks.go`, `blocks_elevated.go`, `flow_builtin.go`, `flow_engine.go`, `flow_composer.go`, `flow_trigger.go` — modular Stage-Branch `Flow` model, `BlockRegistry` (5 safe execution blocks + `when` condition gate; 2 opt-in Admin-gated escape hatches `http` [`TrustExternal`] and `command` [`TrustSystem`], strictly rejected at `Workspace` boundary), concurrent `FlowEngine` with serialized `onEvent` & partial-success tolerance, 4 built-in flows, app-context `MatchFlowsForSource` trigger routing, and multi-turn AI `DraftFlow` composer.
  - `context.go` — `SourceContext` desktop context envelope and `AppInfo`.
  - `history.go` — Admin-only local AI execution history store (`history/YYYY-MM.jsonl`, `0600`), UTC monthly dedup, unbounded line reader with `.bak` corrupt-month protection, secret redaction, starred retention exemption, optional PNG storage (`history/images/`), stats & Markdown export.
  - `llm.go`, `workbuddy.go`, `openrouter.go` — OpenAI-compatible SSE client, WorkBuddy & OpenRouter OAuth flows.
- `internal/ipc/` — pure Go stdlib local Unix Domain Socket (`$PathUserData/myaoi.sock`, `0600`) Workspace HTTP/NDJSON server & client with per-provider `ExternalProviders` allowlist, concurrency semaphore (cap 4), and strict `TrustSafe` filtering (never holds `core.Admin`).
- `internal/cli/` — pure Go stdlib `myaoi cli ...` subcommand router (`status`, `blocks`, `translate`, `rewrite`, `ocr`, `flow list|run|draft|validate|save|delete`) supporting stdin piping, `--json`, and `--stream`.
- `internal/mcp/` — pure Go stdlib thin JSON-RPC 2.0 MCP stdio adapter (`myaoi mcp`) over `internal/ipc.Client`, exposing 3 resources, safe flow/template Prompts, 5 annotated Tools, `notifications/progress`, and `notifications/cancelled`.
- `main.go` — desktop GUI shell lifecycle + top-of-`main()` zero-GUI CLI/MCP subcommand dispatch (before `RequestSingleInstanceLock()`, ignoring macOS `-psn_*`): single instance, wires `core.OpenDataDir` + `Subscribe` to windows/tray/mouse and opt-in `ipc.Server` lifecycle, global shortcuts (⌥M panel, ⌥⇧M screenshot OCR; fallbacks if occupied), selection and `OCRFlowID`-powered screenshot flows.
- `panel.go` — central panel view consuming `core.Workspace` (and `core.Admin.RunFlowAdmin` only for human-authored opt-in elevated flows): modes 翻译/重排/截图识别/流水线, app-context flow suggestion strip on summon, serial step progress strip & intermediate output inspector, hybrid parallel layout (2-branch default side-by-side split with 1-click toggle to tabs; 3+ auto-tabs), OCR flow switching & edit-rerun, copy/replace/regenerate, collapsible source, lazy-loaded `mascot` bitmap (`sync.OnceValue`).
- `settings.go`, `settings_templates.go` — settings window (5 tabs: 通用/服务商与模型/流水线与模板/外观/关于) consuming `core.Admin` (and `core.Workspace` for safe flows/templates); includes default OCR flow selector, default-off opt-in toggles for `http`/`command` elevated blocks and external Unix socket CLI/Agent integration (with per-provider authorization, WorkBuddy unchecked by default), unified flow/template management, structured Stage-Branch AI Flow Composer (multi-turn `DraftFlow`, app trigger config, step-by-step dry-run), and redacted `ProviderStatus` from `Snapshot`, never raw secrets.
- `onboarding.go` — Setup-Assistant-style first-run flow (welcome → macOS permissions → provider → shortcuts → live-sandbox ready; permission step omitted off macOS) consuming `core.Admin`.
- `history.go` — standalone History & Logs Workbench (`⌘⇧Y`) and shared history/retention UI helpers.
- `capture_overlay.go` — multi-monitor frozen-screen interactive screenshot overlay (time-freeze, 4-rect dark scrim cutout, 8-handle resize/move/nudge, notch-safe branded HUD with OCR flow switcher, two-step confirmation bar, async session lifecycle, background Retina PNG crop).
- `core_types.go`, `modes.go`, `appname.go` — shell-side aliases for `core` value types, panel mode enums, localized app name.
- `llms.txt` — authoritative AI usage & reference manual embedded into the binary via `version.go` (`//go:embed llms.txt`) for Settings › About › Copy for AI.
- `theme.go` — light/dark/system themes.
- `trigger.go` — 划词悬浮 floating icon window.
- `dynamic_island.go` — native macOS (notch-fusion / auto-yield floating) and Windows (floating top-center) Dynamic Island window: fixed-envelope `SetInputRegion` click pass-through, 60fps spring morph, hover preview, 4s/5s hover-pausable completion/error cards. Timer/poller callbacks go through `onUI` (atomic window pointers, dropped after `close()`); `hideWindow` is re-entrant and must never cancel `settleTimer` mid-retract.
- `desktop.go` + `desktop_darwin.go` / `desktop_windows.go` / `desktop_linux.go` — platform integration. macOS is implemented in **pure Go** via `github.com/ebitengine/purego` + the objc runtime (AX selected-text read, synthetic Cmd+C/V, frontmost-app detection, global mouse monitor, Vision OCR). Windows/Linux are stubs. **No cgo anywhere.** The Swift native module approach was abandoned (broken toolchain on the dev machine); do not resurrect `modules/macdesktop`.
- `e2e.go` — build tag `e2e`: imports the automation plugin (`MYGO_AUTOMATION` socket) and honors `MYAOI_DATA` for an isolated config dir.
- `resources/` — icon and tray PNGs rendered from `brand/mascot/*.svg` with `rsvg-convert`.
- `docs/DESIGN_BRIEF.md`, `docs/FLOW_ARCHITECTURE_DESIGN.md`, `docs/MCP_API_DESIGN.md`, `skills/myaoi/SKILL.md`, `design/stitch/`, `design/e2e/` — product/architecture design source of truth, agent skill manual, and e2e screenshots.

## Conventions

- `internal/core` must stay pure Go standard library (no `mygo` or `purego` imports) and never expose raw API keys or WorkBuddy session tokens in `Snapshot` or errors. Only trusted native GUI (`settings`, `onboarding`, `main`) holds `core.Admin`; panel and any future CLI/socket/MCP adapters take `core.Workspace`.
- Results always show in the central panel; the mascot never appears inside results.
- Background goroutines must snapshot UI signals on the UI thread before spawning, and update signals only via `Post` (captured from `ui.Current()`) or `Window.Update`.
- Screenshot OCR on macOS uses the frozen-screen interactive overlay (`capture_overlay.go` + `/usr/sbin/screencapture -x -R`, borderless `MyGoPanel` at `NSScreenSaverWindowLevel` covering the top menu bar), automatically falling back to `/usr/sbin/screencapture -i` when `CGPreflightScreenCaptureAccess` reports no Screen Recording permission or on non-macOS.
- **Keep `llms.txt` up to date**: Whenever adding or changing user-facing features, shortcuts, settings, providers, CLI/MCP commands, storage paths, or troubleshooting steps, update [llms.txt](llms.txt) in the same change (`version.go` embeds it via `//go:embed llms.txt` for Settings › About › Copy for AI, so it ships directly inside the binary).
- **Pre-release upstream MyGo check**: Before cutting any release (`v*`), always check upstream `github.com/egoist/mygo` for a newer version (`go list -m -versions github.com/egoist/mygo`). If a newer version exists, upgrade `mygo` first (following `.agents/skills/mygo-maintenance/SKILL.md`), verify tests/vet/cross-compile, and then cut the release. Also keep website download version bumps in a follow-up commit *after* `release.yml` finishes mirroring assets to R2 so `https://myaoi.ayuilos.me` never serves 404 download links.
- Do not commit unless asked — the user reviews first.

## End-to-end harness

```bash
go build -tags e2e -o /tmp/myaoi-e2e .
(cd /tmp && MYAOI_DATA=/tmp/myaoi-e2e-data MYGO_AUTOMATION=/tmp/myaoi.sock /tmp/myaoi-e2e &)
mygo-automation open && mygo-automation snapshot   # drive UI: click/fill/key/screenshot
```

A fake OpenAI-compatible server on 127.0.0.1:28765 (model `fake-mini`/`fake-pro`) serves deterministic translations; point the e2e config's provider at it. E2E builds use memory secrets rather than the login keychain, so rebuilt unsigned test binaries never block on keychain access prompts. `desktop_darwin_test.go` verifies Vision OCR on a rendered image for real.

## Real-desktop verification (done 2026-12-07, cua-driver)

Verified working on the user's real desktop: selection → ⌥M → streaming translation → ⌘↵ replace in the source app (clipboard restored after); ⌥⇧M → region drag → Vision OCR → editable text → translation; selection-trigger floating icon appears on drag-selection and clicking it opens the panel with the captured text; all settings tabs render.

cua-driver notes: desktop-scope coordinates are in the pixel space of the last desktop screenshot (scaled to screen points internally); desktop drags need `delivery_mode:"foreground"` or they are refused; Carbon hotkeys consume ⌥M/⌥⇧M so synthetic keypresses do not leak into the user's apps; the first click into an inactive macOS window is consumed by activation (click-through) — click once before drag-selecting text. Interactive `screencapture -i` may trigger a one-time macOS screen-recording consent prompt attributed to the parent process (bash/Myaoi) — users grant it once.

## Signing

`mygo.json` signs macOS builds with the self-signed certificate "Myaoi Open Source Signing"
(created once, key in `~/.config/myaoi-devsign/`, imported in the login keychain). The stable
identity is what stops keychain re-prompts across rebuilds — never switch to ad hoc. The cert
is not for Gatekeeper: users open via right-click or Homebrew. `cert.p12`/keys stay local, never commit.

## Secrets vault

All secrets (API keys, session sealing keys) live in ONE AES-GCM sealed file `vault.enc` in the
user data dir; the credential store holds only the 32-byte master key `vault.key`, so macOS asks
the user once ever. `internal/core/vault.go` implements it behind the `core.SecretStore` interface — never write
secrets directly to `mygo.Secrets`. Legacy keychain items from the adhoc-signed builds can't be
deleted by the new signing identity; migration runs once (marker `vault.migrated`) and leaves them.
