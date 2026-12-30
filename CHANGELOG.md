# Changelog

All notable changes to Myaoi (喵译) are documented in this file.
The format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and release notes in the in-app updater are read directly from each version heading below.

## [0.3.8] - 2026-12-30

### Added
- **Offline Cross-Platform QR & 2D Matrix Code Recognition**:
  - **Live Frozen-Screen 2D/QR Auto-Highlight (`⌥⇧M` / `Alt+Shift+M`)**: Asynchronously scans frozen displays offline for 2D matrix codes (Apple Vision `QR` / `MicroQR` / `Aztec` / `DataMatrix` on macOS; pure-Go zero-cgo `QR` / `Aztec` / `DataMatrix` including inverted dark-mode and multi-QR canvases on Windows and Linux) with luminous cutouts and floating summary capsules — click a code to jump directly to the Panel's structured QR Card, or click **Copy** for instant 1-tap copy & exit with a Dynamic Island confirmation card while dragging anywhere outside still draws a normal region selection.
  - **0-Token Local Short-Circuit & Structured Panel Cards**: Dominant structured QR codes short-circuit locally at 0 tokens and zero cloud upload into dedicated cards for **URLs** (ASCII `http`/`https` 1-click open; Punycode `xn--` & raw UTF-8 IDN homograph domains show an amber warning and require 2-step confirmation), **Wi-Fi** (SSID, security type, password masked by default with 1-click copy), **2FA `otpauth://`** (issuer, account, masked secret), **Contacts** (`vCard` / `MeCard` / `mailto:` / `tel:`), **External App Schemes** (copy-only by default with inline 2-step launch confirmation; dangerous `javascript:` / `file:` / `data:` / `smb:` / `ms-appinstaller:` schemes strictly blocked), and **Plain Text** (foreign natural-language prose flows automatically into translation; opaque codes/tokens offer 1-click **Translate Text**).
  - **Dual-Track Mixed-Poster Translation**: Screenshots combining body text and QR codes strip stray OCR noise inside QR bounding boxes so translations stay free of raw URLs, while docking a frosted **QR Companion Strip** above the panel footer (with multi-QR `1 / N` switching and a **Details** card overlay).
  - **End-to-End Secret & Cloud-Upload Guards**: Screenshots containing Wi-Fi passwords or 2FA secrets never upload to remote cloud AI OCR regardless of crop ratio, suppress `AutoSpeak` readout, mask transient Dynamic Island completion summaries, scrub secrets from `history/YYYY-MM.jsonl` and pre-send privacy masking, and suppress raw screenshot PNG archival on disk.
  - **CLI & MCP Structured Output**: `myaoi cli ocr --json` and `myaoi_ocr` MCP (`format: "json"` and MCP `2025-06-18` `structuredContent`) now return structured decoded `codes` metadata alongside recognized `text`.

### Improved & Fixed
- **MyGo Runtime Upgrade**: Upgraded `github.com/egoist/mygo` from `v1.0.0-beta.18` to `v1.0.0-beta.19`.

## [0.3.7] - 2026-12-29

### Improved & Fixed
- **Apple Setup-Assistant Update Window Redesign**: Rebuilt the native Update Window to share Myaoi's Onboarding visual language — theme-reactive `155°` Oklab ambient canvas, dynamic `c.TitleBar()` traffic-light drag band (eliminating macOS traffic-light overlap), centered haloed Book-Cat squircle emblem, dedicated `376 × 266` centered vertical status sheets (`Up to Date`, `Checking`, `Check Failed`, `Unavailable`) with zero excess vertical whitespace, and a `580 × 564` update sheet with a centered `Original / Translate / Summary` capsule switcher, translucent `18px` frosted reading card, contextual selection actions, and zero-jump inline footer download progress.
- **MyGo Runtime Upgrade**: Upgraded `github.com/egoist/mygo` from `v1.0.0-beta.17` to `v1.0.0-beta.18` (including upstream cross-block release-notes selection unification and macOS resize frame synchronization).

## [0.3.6] - 2026-12-29

### Added
- **Native AI-Powered Update Center**: Replaced the stock generic updater dialog with Myaoi's first-party native Update Window built directly on `mygo.Updater` (100% compatible with existing `updater.json` preferences), featuring Myaoi's active light/dark theme palette, macOS hidden-inset draggable header (mouse & direct touch), Book-Cat brand header with `vCurrent → vNew` pill badge, and rolled-back update notices.
- **On-Demand AI Changelog Translation & Plain-Language Summary**: Release notes stay single-language English upstream and can be switched on demand inside the Update Window between **Original**, **Translate Notes** (streaming Markdown translation preserving headings, lists, code, links, and shortcuts), and **Quick Summary** (3–6 plain-language user highlights), with an inline target-language selector that automatically follows non-English UI locales (or your main panel `TargetLang` when the UI is English). Translations and summaries are cached locally in `updater-notes-cache.json` (`0600`, invalidated automatically on source changes) without polluting daily translation history, and degrade gracefully with an inline **Configure Provider** / **Retry** banner when no AI provider is configured.
- **Cross-Paragraph Selection & In-Process Main Panel Handoff**: Release notes render via MyGo's unified selectable Markdown engine so drag selection, `⌘A` Select All, and `⌘C` Copy span headings, nested lists, and code blocks cleanly without capturing list bullets. Drag-selecting text pops Myaoi's floating selection trigger badge in-process (zero Accessibility IPC or clipboard pollution), right-clicking offers **Translate Selection in Panel**, toolbar actions switch reactively to **Translate Selection** / **Copy Selection**, and pressing `⌥M` while the Update Window is focused opens the floating Main Panel with that exact selection while keeping the Update Window open.
- **Calm Dynamic Island Background Update Alerts**: When a background check discovers a new unskipped version (with automatic downloads off), macOS & Windows Dynamic Island displays a 6-second hover-pausable update card (`View Update` / `×`) queued politely behind any active translation, speech readout, or screenshot capture, while persistently surfacing the version badge in the menu bar tray (`Check for Updates… (vX.Y.Z available)`) and **Settings › About**; when Dynamic Island is off or unsupported (Linux), the Update Window opens directly.

## [0.3.5] - 2026-12-28

### Improved & Fixed
- **macOS Direct-Touch Panel & Onboarding Window Dragging**: Added native direct-touch 1-finger window dragging for the floating panel and first-run onboarding window on macOS 26+ touchscreens (bypassing `performWindowDragWithEvent:`'s stationary hardware-cursor limitation via `setFrameOrigin:` with top-left finger anchoring so streaming panel height growth never jumps vertically, display `visibleFrame` menu-bar/Dock/edge clamping, multi-monitor crossing, and persisted `OnMove` coordinates).
- **Overflow-Aware Touch Pan Classification & Pinned-Panel Poll Guard**: Added live UI-tree touch-pan routing (`classifyTouchPan`) so dragging the header, footer, collapsed source card, or non-overflowing body moves the panel, while overflowing results, parallel split cards, pipeline lists, quick history, horizontal 9-tab strips, and open dropdown menus retain 60fps inertial touch scrolling (and horizontal drags in non-empty text fields pass through to text selection); hardened background touch-selection polling to exit immediately when touching a non-activating pinned panel.

## [0.3.4] - 2026-12-28

### Improved & Fixed
- **macOS Synthetic Shortcut Modifier Isolation & Zero-Keyboard Copy**: Fixed global `⌘` (`Command`) modifier latching after `clipboardFallback` `⌘C` / `⌘V` synthesis on touchscreen and keyboardless Macs by switching `CGEventPost` from `kCGHIDEventTap` to `kCGSessionEventTap` with an isolated `kCGEventSourceStatePrivate` source, verifying and clearing stuck HID/session `⌘` flags after synthesis (including mid-press physical `⌘` release), adding a locale-independent zero-keyboard Accessibility `Edit → Copy` (`AXMenuBar`) primary path, and yielding panel key focus before `⌘↵` in-place replacement.
- **macOS Touch Selection Trigger Reliability & Finger-Lift Positioning**: Replaced single-shot touch selection polling with a continuous `touchSelectionTracker` state machine across mid-drag pauses and slow multi-line drags, filtered `NSEventTypeDirectTouch` phases and paired synthetic mouse events, added exact start/end character bounds (`AXBoundsForRange` / `AXBoundsForTextMarkerRange` sub-ranges) with forward/backward drag direction detection and document range/marker fingerprinting (eliminating `240×80` clamping, unselected focused-control mis-anchoring, touch-scroll false re-triggers, off-viewport edge clamping, and `(10, 10)` parked-cursor fallbacks), and expanded multi-`AXWebArea` discovery.
- **MyGo Runtime Upgrade**: Upgraded `github.com/egoist/mygo` from `v1.0.0-beta.16` to `v1.0.0-beta.17` (finger-tap menu/select opening, main-thread AppKit notification/KVO marshaling, and macOS post-update relaunch hardening).

## [0.3.3] - 2026-12-26

### Improved & Fixed
- **macOS Direct-Touch & Touchscreen Support**:
  - **60fps Inertial Touch Scrolling**: Added direct-touch pan-to-scroll bridging with inertial momentum across Settings, the Main Panel, History & Logs, and Onboarding while preserving titlebar/panel dragging and screenshot region selection.
  - **External-App & Chromium Touch Selection Trigger**: Enabled the floating selection trigger icon for direct-touch text selection across native macOS apps and Chromium/Electron browsers (`AXManualAccessibility` activation, `AXWebArea` marker-range & bounds discovery, and display-clamped anchor positioning).
  - **External-Touch Auto-Close, Focus Yield & Selection Guard**: Automatically closes unpinned panels and yields key-window focus back to the frontmost external app on external touches, and hardens clipboard selection upgrades with `selectionClipboardMatchesAX`, `pressCopy` key-window checks, and own-PID Accessibility filtering so consecutive touch selections never re-translate previous results.
  - **Touch-Ready Dynamic Island**: Switched macOS Dynamic Island hit-testing from pointer-move `ignoresMouseEvents` toggling to WindowServer mouse and direct-touch event shapes (`_createEventShapePath` / `_createTouchEventShapePath`), allowing single-tap interaction on compact pills and completion-card controls while keeping outer areas click-through and guarding against parked-cursor hover freezes.
- **MyGo Runtime Upgrade**: Upgraded `github.com/egoist/mygo` from `v1.0.0-beta.15` to `v1.0.0-beta.16`.

## [0.3.2] - 2026-12-24

### Added
- **History Speech Readout Replay**: Added inline TTS speech readout (`朗读` / `朗读原文`, `⌘S` / `⌘⇧S`) directly inside the standalone History & Logs Workbench (`⌘⇧Y`) and inline Quick History (`⌘Y`) so past translations and source texts can be replayed on demand, with instant local audio-cache hits for previously synthesized AI clips.

### Improved & Fixed
- **Panel Slot & OCR Switcher Hardening**: Fixed a stale `allowOCRSwap` state bug where reconfiguring or re-binding a panel tab from screenshot/image mode back to a text pipeline (such as moving or rebinding built-in `Translate` to the 3rd slot) could leave the hidden image-pipeline picker bar active during selection translation. Added `SlotSupportsOCRSwap` normalization across core config load/save (automatically healing existing `config.json` files on startup), synchronized `InputSource` and `AllowOCRSwap` transitions in **Settings › Panel Tabs**, fixed `slot.ocr` display-name fallback when rebound to text flows, and added defense-in-depth guards in the central panel.
- **MyGo Runtime Upgrade**: Upgraded `github.com/egoist/mygo` from `v1.0.0-beta.14` to `v1.0.0-beta.15`.

## [0.3.1] - 2026-12-19

### Added
- **ChatGPT Subscription Sign-In (`chatgpt`)**: Independent browser OAuth 2.0 PKCE sign-in for ChatGPT Plus / Pro / Team subscriptions with port-`1455` manual callback URL paste fallback, isolated session sealed in Myaoi's `vault.enc` (never reading or modifying `~/.codex/auth.json`), and default-unchecked External CLI/Agent quota protection.
- **Full-Stack Speech Readout (TTS) & Blocking `speak` Pipeline Stage**:
  - Supports **System Offline** voices (macOS `AVSpeechSynthesizer`, Windows `System.Speech`, Linux `spd-say` / `espeak-ng`) and **AI Speech** via **OpenRouter `/api/v1/audio/speech`** (defaulting to Fish Audio `fish-audio/s3-pro` with live `/audio/speech/models` discovery and raw PCM-to-WAV wrapping), OpenAI (`/v1/audio/speech`), Qwen DashScope (`qwen3-tts-flash`), and compatible endpoints.
  - Added panel readout shortcuts (`⌘S` / `⌘⇧S`), playback speed selector (`0.75×`–`1.5×`), short-lookup auto-speak, opt-in CLI/MCP speech commands (`myaoi cli tts`, `myaoi_speak`), and blocking pipeline `speak` step execution with two-phase `Synthesizing → Speaking` 60fps soundwave feedback, clean playback stop without discarding upstream translations, and seamless Dynamic Island / notch continuation when the panel closes.
  - **Configurable Local AI Speech Cache**: Synthesized AI audio is cached locally by default under `$PathUserData/tts-cache/` (opaque SHA-256 `0600` files, zero plaintext on disk, bounded 200 clips / 100 MB LRU) for zero-latency repeat replay without extra API cost, with a synced toggle and 1-click **Clear Audio Cache** in **Settings › Providers & Models › TTS** and **Settings › Advanced › History & Logs**.
- **Free Panel Dragging, 120Hz Double-Click Reset & Top-Bar Pin (`⌘P`)**: Drag the central panel anywhere across multi-monitor setups with clamped cross-restart persistence, double-click empty header chrome for a smooth 120Hz ease-out reset to default position, and pin/unpin with `⌘P`.

### Improved & Fixed
- **Custom-First Pipeline Ordering & Reordering**: User custom pipelines now appear first (`⌥1`+ priority) under **My Pipelines** with `↑` / `↓` reordering in **Settings › Pipelines & Templates**, all 9 built-in pipelines are unified and grouped by text processing, screenshot OCR, and basic actions, and pinning a pipeline inserts it immediately before the `Pipelines` library tab.
- **Pipeline History Model Attribution**: Fixed `translate → speak` pipelines to attribute the primary translation model on the top-level history entry while recording the configured TTS model (or `system-tts`) accurately on the `speak` step trace.
- **Onboarding Welcome Polish**: Added minimalist jewel theme swatch dots beneath Light / Dark / System previews on the Welcome screen and made the free-software anti-resale notice confirm-to-dismiss (`Got it` / `知道了`) synced with the main panel.
- **macOS Floating Panel & Concurrency Hardening**: Preserved `NSFloatingWindowLevel` when unpinning `Panel: true` windows, added a 150ms post-summon blur settle guard, hardened `a.onPanel` / `a.onSettings` main-thread window guards, prevented Settings › Providers mount-time TTS config writes, and verified zero races under `-race`.

## [0.3.0] - 2026-12-18

![Myaoi v0.3.0 Release Poster](https://raw.githubusercontent.com/Ayuilos/myaoi/v0.3.0/design/marketing/release-v0.3.0-poster.png)

### Added & Changed
- **Monoline Brand Identity Refresh**: Redesigned Myaoi's brand mark into a single continuous stroke uniting cat ears and an open book, rolled out across the macOS/Windows/Linux app icon, menu-bar template & color tray icons, main panel, Dynamic Island, screenshot capture HUD & overlay, selection trigger, Settings, Onboarding, website, and README showcase.
- **Appearance & Theme Customization Studio**: Reorganized **Settings › Appearance & Language** into three sub-tabs (**Theme & Glass** | **Typography & Motion** | **Interface Language**) with live zero-restart hot-swapping across every window:
  - **6 Paired Presets & Custom Themes**: Built-in Light + Dark presets (**Kaki**, **Cerulean**, **Matcha**, **Obsidian**, **Nord**, **Rose**), custom `#RRGGBB` accent color with automatic WCAG AA Light/Dark palette derivation, and saved custom themes.
  - **AI Theme Studio**: Generate WCAG-checked Light/Dark color palettes and ergonomic glass/typography/motion pairings from natural language, with instant live preview, 1-click **Revert**, and **Save Theme** — also available via `myaoi cli theme` and MCP (`myaoi://theme`, `myaoi_configure_theme`).
  - **Frosted Glass, Typography, Geometry, Motion & Chrome**: Live window backdrop material (`Frosted` / `Clear Glass` / `Solid` on macOS; `Acrylic` / `Mica` / `Solid` on Windows 11), card frosting density (`Light` / `Balanced` / `Dense`), cross-platform window opacity (`75%–100%`), font family (`Sans` / `Serif` / `Mono` / custom local font), corner radius (`4px` / `8px` / `12px`), UI spacing density (`Compact` / `Standard` / `Roomy`), main panel width (`Compact` / `Standard` / `Wide`), theme-tinted silk-light streaming motion (`Silk Light` / `Minimal` / `Off`), and macOS menu-bar tray icon style (`Monochrome` / `Theme Color`).
- **Opt-in Extended CLI & MCP Capabilities**: Added four default-OFF extended capabilities under Settings › Advanced › External CLI / Agent Integration — read-only redacted History search & Markdown export (`myaoi cli history`, `myaoi://history`, `myaoi_search_history`), Workspace panel tab, target-language & theme tuning (`myaoi cli layout`, `myaoi cli theme`, `myaoi://layout`, `myaoi://theme`, `myaoi_update_layout`, `myaoi_configure_theme`), master + per-flow opt-in triggering of human-saved elevated `http`/`command` flows by `flow_id`, and desktop panel summon & interactive region capture actions (`myaoi cli desktop open|capture`, `myaoi_desktop_action`).
- **Official Website & README Overhaul**: Redesigned the official website (`https://myaoi.ayuilos.me`) with an Apple-inspired neutral editorial aesthetic unbound from single-color brand lock-in, featuring a live interactive Appearance & Liquid Glass Studio, miniature `/v0.3.0` poster colophon, and refreshed Retina native app screenshots across `README.md` and `README.zh-CN.md`.

### Improved & Fixed
- **MyGo Runtime Upgrade**: Upgraded `github.com/egoist/mygo` from `v1.0.0-beta.13` to `v1.0.0-beta.14`.
- **Clear Liquid Glass Contrast & Esc/Enter Rerun UX**: Hardened `Clear Glass` legibility over pure black and white desktop backdrops, and added instant `↵` (`Enter`) / `⌘R` regeneration with clear UI hints after stopping a stream with `Esc`.
- **Inline Flow Dry-Run & Multi-Step MCP Prompts**: `myaoi cli flow run --file <draft.json>` and `myaoi_run_flow` now support dry-running unsaved inline Flow JSON definitions, multi-step flows expose full prompt sequences over MCP, and local history records tag external CLI/MCP runs accurately.
- **Dynamic Island Capture & Lifecycle Hardening**: Hardened screenshot-freeze suppression and window/timer lifecycle guards on Dynamic Island.

## [0.2.11] - 2026-12-14

### Added
- **Dynamic Island (macOS & Windows)**: Translations, rewrites, screenshot OCR and pipelines keep running in the background when the panel hides, and a native Dynamic Island now shows their live progress. On macOS it fuses into the camera notch (pure-black capsule with a silk-light progress rail under the notch and notch-straddling wings when expanded) and automatically yields 8pt below third-party notch utilities (Alcove, Boring Notch, NotchNook, DynamicLake, MediaMate, Atoll…) without extra permissions; non-notched displays use a standalone capsule. On Windows it is a floating, non-activating top-center capsule below any top taskbar. Hover expands live preview and step/branch progress with Open/Stop actions; completion auto-expands for 4s (errors 5s) with hover-pause countdown and 1-click Copy. Configure it in Settings › Appearance & Language › Dynamic Island (`Auto-Yield` / `Floating` / `Notch Only` / `Off` on macOS, plus an optional "Also show while panel is open").

### Improved & Fixed
- **Flicker-free expand/collapse**: The island keeps one fixed window envelope per display state and uses native input regions for click pass-through, so expanding and collapsing never resizes the window.
- **Island lifecycle hardening**: Fixed a retract race that could leave the island window stuck on screen, made timer callbacks safe against shutdown, re-checked hover leave near the pill edge, surfaced failed and skipped steps and parallel branches in the island, and hid the island instantly before a screenshot freeze.
- **MyGo Runtime Upgrade**: Upgraded `github.com/egoist/mygo` from `v1.0.0-beta.12` to `v1.0.0-beta.13`.
- **Docs**: Added the Dynamic Island to the Kaki feature Bento poster, README and `llms.txt`.

## [0.2.10] - 2026-12-13

### Improved & Fixed
- **Windows 11 Frosted Glass (Acrylic) & Foreground Activation**: Calibrated Windows 11 Desktop Acrylic root translucency (`14%` Light / `26%` Dark with `8 DIP` corner radius) and glass card surface/border alpha (`0.38` / `0.58`), and added Win32 foreground activation (`activatePanelWindow`) so the central panel consistently displays active Acrylic blur rather than an inactive solid fill.
- **OCR Engine Visibility & Settings Reliability**: Surfaced the System vs. AI OCR engine selector directly inside Settings › Providers & Models so users configuring a local or cloud AI OCR model can switch screenshot OCR immediately without leaving the tab, sanitized stale scene provider references on load and save, and rolled back local UI state cleanly on persistence errors.
- **IPC External OCR Authorization & CLI Status**: Enforced the external provider allowlist on `auto` OCR flow steps and direct `/ocr` IPC requests (preventing unauthorized AI OCR fallback when system OCR is unavailable), and exposed the active OCR engine, provider, and model in `myaoi cli status --json`.

## [0.2.9] - 2026-12-13

### Added
- **Dedicated OCR Models (Local-First & Cloud)**: Added first-class support for dedicated lightweight OCR models (`GLM-OCR`, `DeepSeek-OCR`, `Qwen3.5-OCR`, `PaddleOCR-VL`, `Mistral OCR`, `olmOCR`, `dots.ocr`, `LightOnOCR`) locally via **Ollama** / **LM Studio** and in the cloud via **DeepSeek** (`POST /v1/tools/ocr` multipart), **Qwen DashScope** (`qwen3.5-ocr` / `qwen-vl-ocr`), **Mistral** (`/v1/ocr`), **Zhipu** (`/layout_parsing`), and **SiliconFlow**.
- **Local-First OCR Experience**: Added a one-click **Use for OCR** banner in Settings › Providers & Models whenever a local loopback Ollama or LM Studio runtime already has a dedicated OCR model installed (saving the local runtime without disturbing the primary translation provider, switching OCR engine to AI, and resetting cloud-only protocols), automatic local model caching on tab open, quiet install hints (with 1-click `ollama pull glm-ocr` copy), deterministic `temperature: 0` decoding for dedicated OCR chat requests, fullwidth/ASCII grounding-tag cleanup (preserving inline grounded text and language-tagged code fences), and strict on-device offline privacy attribution (`SentImageToAI = false` only for loopback Ollama / LM Studio).
- **Enhanced Frosted Glass, Progressive Panel Height & Silk-Light Breathing Motion**: Deepened native macOS vibrancy and Windows Acrylic translucency, switched the panel to progressive content-driven height expansion (eliminating fixed-height jumps on short translations), and added calm silk-light edge rails (`panel_motion.go`) that track active generation surfaces including individual parallel branches.

### Improved & Fixed
- **MyGo Runtime Upgrade**: Upgraded `github.com/egoist/mygo` from `v1.0.0-beta.11` to `v1.0.0-beta.12` (fixing macOS display-reconnect and `ShowInactive` redraws, deferring glass shader compilation, and hardening app-bound updater signatures).
- **OCR Protocol & Discovery Hardening**: Scoped local OCR matching and model caching strictly to loopback endpoints, preserved non-SSE JSON & misconfigured-proxy SSE compatibility, excluded embedding/rerank/audio utility models from onboarding chat cards, automatically wired detected local OCR models during local onboarding, and kept `OCRProtocol` intact across live UI locale switches.
- **Website & Docs**: Adapted website keyboard shortcuts to the visitor's OS, added the Kaki feature Bento poster to README, and refreshed `llms.txt`.

## [0.2.7] - 2026-12-11

### Added & Changed
- **Kaki Brand Palette & Bento Website Redesign**: Adopted the unified warm Kaki palette across Light and Dark themes in the desktop app, app/tray icons, and the redesigned Bento website with a frosted-glass floating capsule header.
- **Overhauled Onboarding, Local AI Runtimes & `models.dev` Catalog**: Added first-class local runtime discovery and brand SVG icons for **Ollama**, **LM Studio**, and **Magpie** (skipping already-connected runtimes), brought the 300+ `models.dev` catalog picker into both onboarding and Settings › Providers & Models (suppressing guessed model suggestions for OpenAI-compatible/catalog providers), and added a post-setup AI UI localization prompt with automatic background application and dynamic user-locale preservation when reopening onboarding.
- **MyGo Runtime Upgrade**: Upgraded `github.com/egoist/mygo` from `v1.0.0-beta.10` to `v1.0.0-beta.11` and preserved `⌥1`–`⌥9` quick flow execution from focused panel inputs on macOS.

### Fixed
- **Provider, Catalog & Locale Hardening**: Preserved exact provider IDs on onboarding saves (including in-place upgrades of legacy custom Ollama configs), rejected templated/non-loopback HTTP catalog API URLs and non-HTTP Ollama host schemes, switched catalog cache writes to atomic temp files, fell back from unusable template providers during AI locale generation, added cancellation and generation guards for async model fetches and connection tests in Settings, cleared stale catalog URLs/names on provider kind switches, and made interrupted local runtime discovery retryable.
- **UI Polish**: Stabilized Settings sidebar height while holding `⌘`, synced selection trigger floating window themes, improved Light-mode accent badge/pill contrast, surfaced saved-key badges for custom providers in onboarding, and replaced hardcoded privacy accent colors with theme tokens.

## [0.2.6] - 2026-12-10

### Added
- **Linux Full Support (`amd64` & `arm64`)**: Promoted Linux from preview to full support — native KDE KWin `ScreenShot2` (`native-resolution`) frozen-screen capture and Wayland/X11 capture fallbacks (`grim`, `maim`/`import`/`scrot`, `xdg-desktop-portal`), GTK4 monitor fullscreen / `gtk4-layer-shell` overlay elevation, offline local Tesseract OCR with paragraph layout reconstruction, X11 global mouse selection watcher, native KDE KWin Wayland `frontmostApp()` via D-Bus scripting with XDG `.desktop` identity reconciliation (enabling app blocklist and app-context suggestions without `kdotool`), and interactive `.desktop` app blocklist picker with icons.
- **Windows Full Support (`amd64` & `arm64`)**: Promoted Windows from preview to full support — pure-Go COM Windows UI Automation (`IUIAutomation` `TextPattern2`/`TextPattern` on a dedicated MTA worker) enabling floating selection trigger (`WH_MOUSE_LL` with off-hook own-process hit-testing and exact 30×30 `WS_POPUP` circular badge), Win32 GDI `BitBlt` frozen-screen capture overlay with topmost elevation, offline `Windows.Media.Ocr` with `MaxImageDimension` scaling and paragraph layout reconstruction, and interactive app blocklist picker with `SHGetFileInfoW` icons.

### Improved & Fixed
- **Cross-Platform Shell & UI Polish**: Removed the classic in-window "Edit | Window" menu bar on Windows and Linux (kept on macOS), fixed English screenshot HUD flow-chip overflow, enabled non-macOS app-bundle path picking, and converged `coreChanged` window updates onto the UI main thread via `panelWinAtomic`.
- **Provider Gateway, History & Localization**: Show "Key optional (not set)" instead of "No key needed" for non-loopback keyless custom/Magpie gateways, preserved underlying credential store diagnostics in `VaultKeyError`, localized structured core/flow errors across `en`/`zh-Hans`/`zh-Hant`, mapped History provider names live by `ProviderID` (with snapshot fallback for deleted providers), attributed OCR history steps accurately per platform (`macOS Vision` / `Windows OCR` / `Tesseract OCR` / actual AI fallback provider), and fixed `RecommendedFastModels` token-boundary matching + first-party vendor filtering so Qwen recommends `qwen3.8-flash` (instead of `MiniMax-M4`) and Gemini recommends `gemini-3.8-flash`.
- **Documentation & Website**: Updated `llms.txt`, `README.md`, `README.zh-CN.md`, and website copy to reflect full macOS, Windows, and Linux support.

## [0.2.5] - 2026-12-10

### Improved
- **MyGo Runtime Upgrade**: Upgraded `github.com/egoist/mygo` from `v1.0.0-beta.7` to `v1.0.0-beta.10`.
- **Compact Panel Top Bar & Scroll-Overflow Feedback**: Made the main panel Settings button icon-only (preserving label & tooltip), replaced the wide target-language dropdown with a compact `简中` / `EN` / `JA`… picker (`ui.SelectBase` with full language names in the popup, tooltip, and accessibility `Value`) so 4 default pinned tabs fit comfortably even while holding `⌘` / `Ctrl`. Added directional left/right scroll-overflow feedback combining a reactive GPU alpha-fade mask (`Element.Mask`) with a subtle curved inner shadow & edge seam on `DrawOver`, plus dominant-axis vertical-to-horizontal wheel/trackpad scrolling.
- **Complete 3-Platform Installation Docs (`llms.txt`)**: Expanded `llms.txt` (also embedded in Settings › About › Copy for AI and served at `https://myaoi.ayuilos.me/llms.txt`) with full macOS (DMG + `install.sh`), Linux (`install.sh` with explicit Arch Linux guidance + `SHA256SUMS` local archive verification, `.deb`, `.rpm`, and WebKitGTK 6.0 dependencies), and Windows (`.exe` NSIS installer + SmartScreen notice, `install.ps1`, and portable `.tar.gz`) installation instructions, plus cross-platform MCP executable paths and data directories.
- **Official Website & Release Mirroring**: Launched the interactive Solid 2 + `@ui-sdk/solid` website (`https://myaoi.ayuilos.me`) with dedicated non-interactive mobile overview, 3-platform `/download` install guide, `llmstxt.org`-standard `<link rel="describedby" href="/llms.txt">` & HTTP `Link` header, and automated Cloudflare R2 release mirroring (`https://myaoi-dl.ayuilos.me`) with complete 17-asset `latest.json` manifests.

## [0.2.4] - 2026-12-09

### Added
- **Default-ON Pre-Send Reversible Privacy Masking**: pure-Go local detector that replaces secrets (Vault secrets, API keys, PEM & PGP private keys including encrypted/truncated blocks, Bearer/JWT tokens, quoted/prose/env/URL passwords), personal data (emails, phone numbers, checksum-verified or context-labeled ID cards & bank cards, internal/server IPv4 addresses, structured Chinese detailed addresses, explicitly labeled names), and custom words with deterministic reversible placeholders across both `system` and `user` prompts before sending to any AI provider, restores them seamlessly while streaming (with tolerant matching and 1-byte UTF-8 safety), and keeps local history logs redacted. Includes an offline preview sandbox and explicit save controls in Settings › Advanced.
- **Calm Teal Privacy UI & Audit Visualization**:
  - **Main Panel**: keeps the reading area distraction-free with inline pale-cyan + dotted-underline highlights on restored sensitive values (`ui.RichText`), a quiet `🛡 Masked N` collapsible header chip, and a scrollable inspection drawer offering 1-click **Allow** (strictly restricted to non-secret PII & custom words) and a **View masked text** toggle.
  - **History & Logs (`⌘Y` / `⌘⇧Y`)**: adds 7-day protected-item stats, list badges, readable `[Email #1]` previews, a Privacy Redaction Summary Banner with inline redacted pills and a **Show raw placeholders** toggle, per-step **Redacted Request Sent to AI** audit blocks with consistent placeholder numbering, persisted `SentImageToAI` warnings when raw screenshots are sent to AI Vision OCR, and redacted-record notices on copy/reload.

### Security & Docs
- **Hardened Boundaries**: secrets (`API_KEY`, `TOKEN`, `PASSWORD`, `PRIVATE_KEY`) can never be allowlisted into `config.json`; external IPC/MCP responses omit `MaskedItems` and `MaskedInput` (`json:"-"`).
- **Updated Documentation**: refreshed `README.md`, `README.zh-CN.md`, and the embedded `llms.txt` reference manual.

## [0.2.3] - 2026-12-09

### Added
- **Frozen-Screen Interactive Capture Overlay**: captures an instant lossless full-screen freeze ("time-freeze") across displays with a 4-rect dark scrim cutout, terracotta selection border with 8 resize handles and arrow-key nudging, live physical Retina pixel dimensions, notch-safe top branded HUD with inline OCR flow switching, two-step confirmation toolbar (`Reset` / `Cancel` / `Confirm`), full macOS top menu bar coverage, background Retina cropping, and `CGPreflightScreenCaptureAccess` fallback.
- **AI Execution History & Log Visualization**: records all AI and pipeline calls (including OCR, Flow Composer, UI locale generation, and external CLI/MCP) in owner-only (`0600`) UTC monthly JSONL files strictly isolated behind `core.Admin`. Includes dual entry points — inline Quick History (`⌘Y`) in the panel and the standalone History & Logs Workbench (`⌘⇧Y`) with collapsible 7-day activity stats, Master-Detail reader, execution trace waterfall & step inspector, Markdown export, automatic secret redaction, starred-entry retention exemption, and a user-controlled toggle for saving original screenshot PNGs.
- **Quick `⌘<digit>` Screenshot Recapture**: pressing `⌘<digit>` while already on a screenshot tab immediately triggers a fresh capture, while clicking the active tab keeps the current result.
- **Redesigned Onboarding, Magpie Discovery & `models.dev` Catalog**: refreshed first-run onboarding with clean feature spot illustrations, AI localization hint for non-Chinese users, region-aware provider choices, Magpie agent discovery, `models.dev` fast-model recommendations, and provider brand SVG icons (including Magpie and WorkBuddy).
- **Interactive App Blocklist Picker**: visual macOS running/installed app picker with app icons and Finder `.app` bundle selection in Settings › Advanced.
- **Background 2-Way Locale Generation**: concurrent 2-worker AI UI locale generation that continues in the background after closing Settings, persists partial checkpoints, displays live sidebar activity indicators, adapts sidebar width to longer translated labels, and offers an inline restart prompt.

### Fixed
- **Multi-Line & Paragraph Preservation**: preserves line and paragraph breaks in browser/Electron/PDF selection translation (upgrading AX web/document selections via `Cmd+C`) and reconstructs paragraph layout from macOS Vision OCR bounding boxes.
- **Capture Overlay & History Hardening**: eliminated potential main-thread deadlocks and orphan frozen windows under rapid `⌥⇧M` / concurrent cancellation, enforced minimum selection sizing, switched Settings history retention dropdowns to locale-safe integer signals, added unbounded JSONL reading with corrupt-file `.bak` backup and unknown-filter validation, and fixed cross-goroutine UI signal reads.

## [0.2.2] - 2026-12-09

### Added
- **Branded Screenshot Capture HUD & Viewfinder Frame**: click-through, capture-excluded floating brand HUD and corner viewfinder frame during interactive region capture, automatically matching Light and Dark themes.
- **Customizable Global Shortcut Bindings & Ephemeral Shortcut Tab**: both global shortcuts can now bind any defined flow (pinned or unpinned); unpinned flows open in a leftmost ephemeral pill tab with 1-click "Pin to Top Bar" and dismiss, and the tray menu dynamically mirrors bound flow names.
- **Drag-to-Reorder Panel Tabs with Spring Physics**: drag tabs directly in Settings › Panel Tabs with smooth spring-gliding siblings and instant persistence.
- **Reset Defaults Safety Guard**: Panel Tabs "Reset Defaults" only appears when modified, requires inline 2-step confirmation, and provides a 1-click Undo banner immediately after resetting.

### Changed
- **Instant Panel Summon & Long-Text Hardening**: 3-state Accessibility selection reads skip `Cmd+C` when empty, 5ms pasteboard sequence polling eliminates fixed delays, instant inactive pop with startup warmup, capped single-line preview (`240` runes), and SHA-256 cache hashing for long inputs.
- **Clearer Input Source Copy & Dynamic Shortcut Labels**: simplified plain-language input source descriptions and replaced hardcoded shortcut strings (`⌘`, `⌘4`, panel footer capture label, onboarding, tray refresh) with dynamic platform-aware bindings.

### Fixed
- **Button Hover/Pressed Contrast**: added proper hover and pressed colors to solid danger buttons (`Confirm Reset` / `Confirm Delete`), green `Copied ✓`, and active rewrite chips across Light and Dark themes.

## [0.2.1] - 2026-12-08

### Changed
- **Upgraded MyGo runtime to `v1.0.0-beta.7`**: brings ~37× faster zero-allocation UI layout, cleaner element binding disposal on removed views, and focus preservation across dynamic view updates.
- **Bilingual README & release automation**: added English/Chinese READMEs with authentic Retina app screenshots, vertical promo poster, serialized artifact uploads, and automatic release publishing.

### Fixed
- **macOS**: `Window.Hide()` now exits fullscreen cleanly before hiding, and packaged `.dmg` images no longer contain `.fseventsd` artifacts.
- **Windows**: removed the 1px light border artifact along the top edge of frameless floating windows (panel and selection trigger).
- **Linux**: fixed startup crashes on NVIDIA proprietary drivers under Wayland + GTK4 + Vulkan, and improved high-resolution / Wayland scroll wheel behavior.

## [0.2.0] - 2026-12-08

### Added
- **Spotlight-style compact panel (`148px` idle → `500px` expanded)**: top-anchored downward expansion with unified ready status and macOS keycap hints (`Tab`, `↵`, `⌥⇧M`, `Esc`).
- **Customizable Panel Functional Tabs (`1–9` slots)**: dedicated「面板功能区」settings studio with live WYSIWYG top-bar preview, instant-save inspector, horizontal scrolling, isolated per-slot sessions, and 7 input sources (Shared Pool, Isolated Manual, Screenshot, Clipboard, Selection, Output of Another Tab, Source of Another Tab).
- **Modular Stage-Branch Pipelines & AI Composer**: serial and parallel multi-step pipelines (`ocr`, `translate`, `rewrite`, `prompt`, `transform`, `when`), hybrid side-by-side / tabs result viewer, foreground-app trigger suggestions, and multi-turn AI flow drafting with step-by-step dry-run.
- **Full Multi-Language UI & AI Dynamic Locale Packs**: built-in `en`, `zh-Hans`, `zh-Hant` plus on-demand AI generation of any BCP 47 UI language pack and custom translation target languages.
- **Dedicated Shortcuts Tab & Live Modifier Hints**: hold `⌘` or `⌥` in the panel or settings window to reveal contextual shortcut keycaps in real time.
- **Local CLI & MCP Integration**: opt-in owner-only Unix Domain Socket (`myaoi.sock`, `0600`) exposing `myaoi cli` and `myaoi mcp` over the safe `Workspace` boundary with per-provider allowlist.
- **Signed Auto-Updates & AI Manual**: built-in Ed25519-verified delta updater (`Check for Updates…`, automatic checks/downloads, optional Beta channel) and one-click copy of `llms.txt` in Settings › About.

### Security
- Single AES-256-GCM local `vault.enc` backed by one OS credential-store master key (`vault.key`).
- Opt-in Danger Zone isolation for elevated `http` and `command` blocks (never accessible to external CLI/MCP or AI drafting).
