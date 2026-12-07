# Myaoi (喵译) — agent notes

Desktop (macOS / Windows / Linux) AI text panel built with MyGo native UI (`github.com/egoist/mygo`, v1.0.0-beta.2, Go 1.27+). PC only; this is not the Android Miffan app, so `~/miffan/AGENTS.md` does not apply here.

## Commands

```bash
go test ./...                       # unit + headless UI tests (ui.NewTester)
go test -race -count=1 ./...
go vet ./...
GOOS=windows go build -o /dev/null . && GOOS=linux go build -o /dev/null .   # cross-compile check
go tool mygo dev                    # run with live reload
go tool mygo build                  # package into build/<os>-<arch>/ (+ .dmg on macOS)
```

## Layout

- `main.go` — app lifecycle: single instance, tray, panel window, global shortcuts (⌥M panel, ⌥⇧M screenshot OCR; fallbacks if occupied), selection and screenshot flows.
- `panel.go` — central panel view: modes 翻译/重排/截图识别/模板, streaming output, copy/replace/regenerate, collapsible source. Biggest file.
- `settings.go`, `settings_templates.go` — settings window (5 tabs: 通用/服务商与模型/提示词模板/外观/关于). API keys go to `mygo.Secrets`, never `config.json`.
- `onboarding.go` — 4-step first-run flow (permissions → provider → shortcuts → done).
- `config.go` — `config.json` in `PathUserData`.
- `llm.go` — OpenAI-compatible streaming chat client (SSE).
- `prompts.go`, `templates.go` — built-in modes/prompts and user templates with `{{text}}`/`{{target_lang}}`.
- `theme.go` — light/dark/system themes.
- `trigger.go` — 划词悬浮 floating icon window.
- `desktop.go` + `desktop_darwin.go` / `desktop_windows.go` / `desktop_linux.go` — platform integration. macOS is implemented in **pure Go** via `github.com/ebitengine/purego` + the objc runtime (AX selected-text read, synthetic Cmd+C/V, frontmost-app detection, global mouse monitor, Vision OCR). Windows/Linux are stubs. **No cgo anywhere.** The Swift native module approach was abandoned (broken toolchain on the dev machine); do not resurrect `modules/macdesktop`.
- `e2e.go` — build tag `e2e`: imports the automation plugin (`MYGO_AUTOMATION` socket) and honors `MYAOI_DATA` for an isolated config dir.
- `resources/` — icon and tray PNGs rendered from `brand/mascot/*.svg` with `rsvg-convert`.
- `docs/DESIGN_BRIEF.md`, `design/stitch/`, `design/e2e/` — product and UI design source of truth; e2e screenshots.

## Conventions

- Results always show in the central panel; the mascot never appears inside results.
- Background goroutines update signals only via the `Post` captured from `ui.Current()` in the view.
- Screenshot OCR uses `/usr/sbin/screencapture -i` (the system interactive region picker) rather than a custom overlay.
- Nothing is committed to git yet — the user reviews first. Do not commit unless asked.

## End-to-end harness

```bash
go build -tags e2e -o /tmp/myaoi-e2e .
(cd /tmp && MYAOI_DATA=/tmp/myaoi-e2e-data MYGO_AUTOMATION=/tmp/myaoi.sock /tmp/myaoi-e2e &)
mygo-automation open && mygo-automation snapshot   # drive UI: click/fill/key/screenshot
```

A fake OpenAI-compatible server on 127.0.0.1:28765 (model `fake-mini`/`fake-pro`) serves deterministic translations; point the e2e config's provider at it. `desktop_darwin_test.go` verifies Vision OCR on a rendered image for real.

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
the user once ever. `vault.go` implements it behind the `secretStore` interface — never write
secrets directly to `mygo.Secrets`. Legacy keychain items from the adhoc-signed builds can't be
deleted by the new signing identity; migration runs once (marker `vault.migrated`) and leaves them.
