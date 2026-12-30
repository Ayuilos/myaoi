---
name: myaoi
description: Drive a running Myaoi (喵译) desktop instance over its owner-only local Unix socket (`myaoi.sock`) for fast CLI translation piping, offline macOS Vision OCR, and modular Stage-Branch pipeline execution & authoring.
---

# Myaoi (喵译) Local CLI & MCP Skill

Use this skill when Myaoi is running on the user's machine and the user has enabled **Settings › Advanced › 外部 CLI / Agent 集成（允许本机 CLI / Agent 调用）**.

## Security Boundaries
- Connects exclusively to `$MYAOI_SOCK` or the user data dir's `myaoi.sock` (`0600` owner-only).
- Exposes **only `core.Workspace`** by default (safe blocks: `ocr`, `translate`, `rewrite`, `prompt`, `transform`, `speak`, `when`).
- Never exposes API keys, session tokens, raw history screenshots, or external creation/editing of elevated (`http`/`command`) blocks.
- Respects per-provider authorization (`ExternalProviders`), concurrency throttling (max 4 concurrent LLM calls), and 4 granular opt-in extended capabilities in **Settings › Advanced › External CLI / Agent Integration** (`historyMode`: `off`/`starred`/`all`, `allowLayout`, `allowElevatedTrigger` + per-flow GUI opt-in, `allowDesktop`). Offline `transform` and local macOS Vision `ocr` work even with zero external LLM providers authorized.

## Quick Commands

```bash
# Check connection, OCR engine/provider/model, authorized providers, safe flow/block counts
myaoi cli status --json

# Inspect available safe pipeline blocks
myaoi cli blocks --json

# Pipe text to translate (raw stdout, or --json / --stream)
cat notes.md | myaoi cli translate --to "简体中文"
myaoi cli translate --to English --stream "本地优先的桌面工具"

# Rewrite text (style index 0..N or --instruction)
echo "pls fix asap" | myaoi cli rewrite --style 0
echo "pls fix asap" | myaoi cli rewrite --instruction "更礼貌简洁"

# Offline cross-platform OCR + 2D/QR code decoding (falls back to authorized AI vision if configured)
myaoi cli ocr /path/to/screenshot.png
myaoi cli ocr --json /path/to/screenshot.png   # returns {"text":"...","codes":[...]}

# Speech readout (opt-in desktop playback, stop, or AI TTS audio file export)
myaoi cli tts "你好，喵译"
myaoi cli tts --stop
myaoi cli tts --engine ai --voice nova --out /tmp/speech.mp3 "Hello world"

# List safe flows (built-in + custom + legacy templates)
myaoi cli flow list --json

# Run a serial or parallel flow (returns structured branches with --json)
cat paper.txt | myaoi cli flow run builtin.parallel_summary --json
myaoi cli flow run builtin.ocr_academic --image /path/to/paper.png --json

# Dry-run an unsaved inline flow JSON file (or `-` from stdin) without saving
cat paper.txt | myaoi cli flow run --file draft.json --json

# Draft a new or refined safe flow with AI (add --save to persist immediately)
myaoi cli flow draft --json "先去 PDF 硬换行，再同时给出学术译文和 3 条要点"
myaoi cli flow draft --from builtin.ocr_academic --save "把要点改为英文输出"

# Validate, save, or delete custom safe flows
myaoi cli flow validate myflow.json
myaoi cli flow save myflow.json
myaoi cli flow delete custom.my_flow

# Opt-in: search redacted history & export Markdown notes
myaoi cli history --filter starred --markdown
myaoi cli history --query "transformer" --app "Preview" --json

# Opt-in: inspect or orchestrate panel tabs (1–9), OCR flow, shortcut bindings & target languages
myaoi cli layout show --json
myaoi cli layout set --pin-flow builtin.parallel_summary --input clipboard --target-lang "简体中文"

# Opt-in: inspect, configure, or AI-draft visual themes, frosted glass, typography & motion
myaoi cli theme list --json
myaoi cli theme show --json
myaoi cli theme set --preset cerulean --mode dark --glass clear --frost clear --opacity 0.94 --radius 12 --font serif --motion minimal
myaoi cli theme draft --apply --save "深夜森林" "深夜森林护眼绿，柔和衬线阅读，极简微光"
myaoi cli theme save --activate mytheme.json
myaoi cli theme delete custom.my-theme

# Opt-in: open/populate the main panel or launch interactive region screenshot capture
myaoi cli desktop open --flow builtin.translate "draft text for review"
myaoi cli desktop capture --run-flow --show-panel --json
```

## MCP Stdio Adapter (for Claude Desktop / MCP Hosts)

Register `myaoi mcp` as a stdio MCP server (optional `--socket /path/to/myaoi.sock`):

```json
{
  "mcpServers": {
    "myaoi": {
      "command": "/path/to/myaoi",
      "args": ["mcp"]
    }
  }
}
```

Capabilities exposed over MCP (extended items appear dynamically only when enabled in Settings › Advanced):
- **Resources**: `myaoi://status`, `myaoi://blocks`, `myaoi://flows` (+ opt-in `myaoi://history`, `myaoi://layout`, `myaoi://theme`)
- **Prompts**: all safe text flows & templates (rendered for direct host LLM execution with zero double-hop cost)
- **Tools**: 5 base tools — `myaoi_translate`, `myaoi_ocr`, `myaoi_run_flow` (`flow_id` or inline `flow` JSON dry-run, with `notifications/progress`), `myaoi_compose_flow`, `myaoi_save_flow` (+ opt-in `myaoi_search_history`, `myaoi_update_layout`, `myaoi_configure_theme`, `myaoi_desktop_action`, `myaoi_speak`)
