---
name: myaoi
description: Drive a running Myaoi (喵译) desktop instance over its owner-only local Unix socket (`myaoi.sock`) for fast CLI translation piping, offline macOS Vision OCR, and modular Stage-Branch pipeline execution & authoring.
---

# Myaoi (喵译) Local CLI & MCP Skill

Use this skill when Myaoi is running on the user's machine and the user has enabled **Settings › Advanced › 外部 CLI / Agent 集成（允许本机 CLI / Agent 调用）**.

## Security Boundaries
- Connects exclusively to `$MYAOI_SOCK` or the user data dir's `myaoi.sock` (`0600` owner-only).
- Exposes **only `core.Workspace`** (safe blocks: `ocr`, `translate`, `rewrite`, `prompt`, `transform`, `when`).
- Never exposes API keys, session tokens, panel history, or admin-only elevated (`http`/`command`) blocks.
- Respects per-provider authorization (`ExternalProviders`) and concurrency throttling (max 4 concurrent LLM calls). Offline `transform` and local macOS Vision `ocr` work even with zero external LLM providers authorized.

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

# Offline macOS Vision OCR (falls back to authorized AI vision if configured)
myaoi cli ocr /path/to/screenshot.png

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

Capabilities exposed over MCP:
- **Resources**: `myaoi://status`, `myaoi://blocks`, `myaoi://flows`
- **Prompts**: all safe text flows & templates (rendered for direct host LLM execution with zero double-hop cost)
- **Tools (5)**: `myaoi_translate`, `myaoi_ocr`, `myaoi_run_flow` (`flow_id` or inline `flow` JSON dry-run, with `notifications/progress`), `myaoi_compose_flow`, `myaoi_save_flow`
