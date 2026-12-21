<div align="center">

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/assets/social-preview-dark.png">
  <source media="(prefers-color-scheme: light)" srcset="docs/assets/social-preview-light.png">
  <img alt="Myaoi (喵译) — Native Spotlight AI Translation, OCR & Pipelines" src="docs/assets/social-preview-light.png" width="760">
</picture>

<br/>
<br/>

[![Release](https://img.shields.io/github/v/release/ayuilos/myaoi?style=flat-square&color=141210)](https://github.com/ayuilos/myaoi/releases)
[![Website](https://img.shields.io/badge/website-myaoi.ayuilos.me-2E77B8?style=flat-square)](https://myaoi.ayuilos.me)
[![Platform](https://img.shields.io/badge/platform-macOS%20%7C%20Windows%20%7C%20Linux-515154?style=flat-square)](https://github.com/ayuilos/myaoi/releases)
[![Built with Go + MyGo](https://img.shields.io/badge/built%20with-Go%20%2B%20MyGo-141210?style=flat-square)](https://github.com/egoist/mygo)
[![License](https://img.shields.io/badge/license-PolyForm%20Noncommercial%201.0.0-6E6E73?style=flat-square)](LICENSE)

**English** · [简体中文](README.zh-CN.md) · [Official Website](https://myaoi.ayuilos.me) · [AI Manual (`llms.txt`)](llms.txt) · [Changelog](CHANGELOG.md) · [Releases](https://github.com/ayuilos/myaoi/releases)

</div>

---

**Myaoi (喵译)** is a fast, native, local-first desktop AI translation, OCR, and modular pipeline panel built with Go and [MyGo](https://github.com/egoist/mygo) (no Electron, no WebView). Summon it anywhere like macOS Spotlight, translate or run multi-step pipelines, and replace text in place.

## Feature Overview

<p align="center">
  <a href="https://myaoi.ayuilos.me/#film">
    <img src="docs/assets/myaoi-teaser-en.webp" alt="Myaoi v0.3.1 7-second brand teaser — Spotlight translation, frozen-screen OCR, 60fps AI speech readout, local privacy masking, and AI Theme Studio" width="760">
  </a>
  <br/>
  <sub><b>7-Second Brand Film</b> — Watch the 60fps version with sound on <a href="https://myaoi.ayuilos.me/#film">myaoi.ayuilos.me</a>.</sub>
</p>

<p align="center">
  <img src="design/marketing/myaoi-v030-bento-en.png" alt="Myaoi v0.3.0 Feature Overview — 6 paired themes & Liquid Glass studio, instant selection translation & in-place replace, freeze-screen OCR, local privacy masking, Dynamic Island background progress, <10MB native Go + MyGo build, BYOK & local models, modular pipelines, CLI & MCP" width="760">
</p>

## Live App Showcase

<p align="center">
  <img src="docs/assets/app-panel-spotlight.png" alt="Myaoi v0.3.0 compact 148px Spotlight idle panel" width="760">
  <br/>
  <sub><b>Compact Spotlight Bar</b> — 148px idle height anchored in the upper center with the monoline Book-Cat mark, expanding smoothly downward when results stream in.</sub>
</p>

<p align="center">
  <img src="docs/assets/app-settings-appearance.png" alt="Myaoi v0.3.0 Appearance & Liquid Glass Studio with 6 presets and AI Theme Studio" width="760">
  <br/>
  <sub><b>Appearance &amp; Liquid Glass Studio</b> — 6 paired Light &amp; Dark presets, custom #RRGGBB accents, native Liquid Glass / Frosted / Solid backdrops, and AI Theme Studio (also scriptable via CLI &amp; MCP).</sub>
</p>

<p align="center">
  <img src="docs/assets/app-panel-parallel.png" alt="Myaoi v0.3.0 parallel pipeline side-by-side split result" width="760">
  <br/>
  <sub><b>Stage-Branch Parallel Pipelines</b> — Run serial + parallel workflows (e.g., Translate // Key Points) with hybrid side-by-side or tabbed results.</sub>
</p>

<p align="center">
  <img src="docs/assets/app-settings-slots.png" alt="Myaoi v0.3.0 Panel Functional Tabs studio in Settings" width="760">
  <br/>
  <sub><b>Customizable Panel Tabs (1–9)</b> — Drag-to-reorder top-bar preview, isolated sessions, and 7 input sources including cross-tab output/source chaining.</sub>
</p>

<p align="center">
  <img src="docs/assets/app-panel-dark.png" alt="Myaoi v0.3.0 dark mode translation result" width="760">
  <br/>
  <sub><b>Paired Dark Mode</b> — Automatic Light / Dark / System appearance across all 6 presets and custom themes, with live ⌘ / ⌥ modifier shortcut hints.</sub>
</p>

## Highlights

- **Spotlight-grade speed & Dynamic Island**: Native Go + MyGo UI (`<10 MB`, zero WebView overhead); `⌥M` captures selection and translates immediately, `⌘↵` replaces text in place and restores your clipboard, and native Dynamic Island (macOS notch-fusion / auto-yield & Windows floating capsule) tracks background progress.
- **Appearance, Liquid Glass & AI Theme Studio**: 6 paired Light + Dark presets (`Kaki`, `Cerulean`, `Matcha`, `Obsidian`, `Nord`, `Rose`), custom `#RRGGBB` WCAG AA palette derivation, live Liquid Glass / Frosted / Solid backdrops, Serif/Mono/Sans reading fonts, and natural-language AI Theme Studio — hot-swapping across every window and controllable via `myaoi cli theme` & MCP.
- **1–9 customizable top-bar tabs**: Pin any built-in or custom pipeline, isolate screenshot OCR sessions so results persist when switching tabs, and chain one tab's output into another.
- **Modular Stage-Branch pipelines**: Combine zero-latency local transforms (PDF line-unwrap, regex, glossary) with serial/parallel AI steps, AI flow drafting, and foreground-app auto-suggestions.
- **Local-first privacy & default-ON pre-send masking**: All API keys and OAuth tokens are sealed in a single AES-256-GCM vault (`vault.enc`) keyed by one OS keychain secret. Before sending text prompts to any AI provider (raw images sent to AI Vision OCR are not masked), Myaoi locally replaces detected secrets (API keys, private keys, Bearer/JWT tokens, passwords) and PII (emails, phones, IDs, bank cards, internal IPs, detailed Chinese addresses, custom words) with reversible placeholders, restores them live while streaming with subtle inline highlights, and keeps local history logs redacted — with a calm collapsible `🛡 Masked N` inspection drawer and 1-click allowlist for non-secret PII/words. Zero cloud relay, zero telemetry.
- **Frozen-screen interactive OCR & local Execution History**: Full-screen time-freeze screenshot overlay with 8-handle resize, arrow-key nudging, notch-safe HUD, and Retina-exact cropping; built-in Quick History (`⌘Y`) and History & Logs Workbench (`⌘⇧Y`) with 7-day stats, inline redacted badges, execution trace waterfalls, and Markdown export.
- **Dynamic AI locales + CLI & MCP**: Built-in `en` / `zh-Hans` / `zh-Hant` plus on-demand AI generation of any UI language pack; optional owner-only Unix socket (`myaoi.sock`) exposing `myaoi cli` and `myaoi mcp`.

## Installation

Download the latest build from **[GitHub Releases](https://github.com/ayuilos/myaoi/releases)** (in-app Ed25519-signed delta updates included).

| Platform | Status | Notes |
|---|---|---|
| **macOS** (Apple Silicon & Intel) | **Full Support** | Global hotkeys, Accessibility selection capture & in-place replace, floating trigger icon, frozen-screen interactive capture overlay, offline Apple Vision OCR, AI Vision OCR, pre-send privacy masking, local History & Logs |
| **Windows** (`amd64` & `arm64`) | **Full Support** | Global hotkeys (`Alt+M` / `Alt+Shift+M`), UI Automation selection capture & floating selection trigger, in-place replace, frozen-screen interactive capture overlay, offline Windows OCR & AI Vision OCR, app blocklist picker |
| **Linux** (`amd64` & `arm64`) | **Full Support** | Global hotkeys (X11 & Wayland portal), primary/clipboard selection capture, frozen-screen interactive capture overlay (KDE KWin / wlroots / X11; GNOME Wayland via interactive portal fallback), local Tesseract OCR & AI Vision OCR, X11 floating trigger, XDG app blocklist picker |

> **macOS first-open tip**: Releases are currently self-signed (not Apple-notarized). If macOS warns that the app cannot be verified or appears damaged after dragging to `/Applications`, run once:
> ```bash
> xattr -cr /Applications/Myaoi.app
> ```

## Documentation — Ask Your AI

Instead of a heavy multi-page wiki, Myaoi ships a single, dense, always-accurate AI reference manual: **[`llms.txt`](llms.txt)**.

- Paste or link [`llms.txt`](llms.txt) to any LLM — or click **Settings › About › Copy for AI** inside the app — to ask about shortcuts, cross-tab chaining, pipeline authoring, CLI/MCP integration, or macOS permission troubleshooting.
- Agent & CLI skill reference: [`skills/myaoi/SKILL.md`](skills/myaoi/SKILL.md).

## License & Brand Notice

Licensed under **[PolyForm Noncommercial 1.0.0](LICENSE)**:

- **Free for personal & workplace use**: Individuals and employees are granted free permission to download and use official Myaoi release binaries distributed by `ayuilos`.
- **No commercial forks or repackaging**: Forking, rebranding, or redistributing this codebase as a paid or commercial product is strictly prohibited.
- **Brand & mascot reservation**: The names **Myaoi** / **喵译** and the **Book-Cat (书猫)** mascot artwork are reserved to `ayuilos`.
