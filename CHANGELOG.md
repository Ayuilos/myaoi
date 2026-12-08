# Changelog

All notable changes to Myaoi (喵译) are documented in this file.
The format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and release notes in the in-app updater are read directly from each version heading below.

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
