# Changelog

All notable changes to Myaoi (喵译) are documented in this file.
The format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and release notes in the in-app updater are read directly from each version heading below.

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
