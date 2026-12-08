# 喵译（Myaoi）模块化流水线架构与 AI 编排设计（Flow Architecture）

> 状态：**架构定稿（Milestone A1 可立即实施）** —— 2026-12-08
> 前置基础：已完成 `internal/core` 纯标准库无头内核重构（commit `513caed`）。
> 实施路线：**先 A 后 B**（A1 纯内核流水线引擎 → A2 内置 AI 编排器与 UI 进化 → A3 逃生舱与上下文路由 → Phase B 外部 CLI/Skill/MCP 开放）。
> 本文档现作为编码 Agent 执行 **Milestone A1（纯 `internal/core` 无头流水线引擎）** 的唯一权威技术规格书。

---

## 一、产品与架构愿景

### 1. 核心理念：底层可串并联模块化，上层由 AI 编排组合

1. **原子模块可自由串并联**：翻译、重排、视觉 OCR、通用 Prompt、本机确定性文本加工与条件门控全部抽象为统一可组合的模块原语（`BlockRegistry`）。
2. **「阶段 + 并行分支（Stage-Branch）」结构化流水线（`Flow`）**：
   - 拒绝自由连线的有环节点图（`nodes + edges`）；采用顺序 `Stages` + 阶段内并行 `Steps` 模型：
     - 天然 100% 无环（DAG）；
     - 内置 AI 与外部 Agent 生成 JSON 一次准确率极高；
     - 现有单步 `Template` 只是「1 Stage、1 `prompt` Step」的特例，彻底统一概念。
3. **顶栏 4 入口的统一演进方向（A2 落地，A1 奠基）**：
   - `翻译`、`重排`：保留最高频的极速原子拨盘（语言下拉、语气芯片）；
   - `截图识别`：从硬编码的 `OCR → 翻译` 进化为可自定义的默认图像入口流水线（`Config.OCRFlowID`，默认内置 `builtin.ocr_translate`）；
   - `模板`：进化为「流水线 & 模板（Flows）」，100% 向下兼容现有单步模板。

---

## 二、信任分级的正交模块体系（`BlockRegistry`）

遵循「**别人可以不用，但我不能没有**」的原则，同时严守 `core.Workspace` vs `core.Admin` 的编译期安全边界：

### 1. 第一层：6 个内置安全原语（`TrustSafe` —— **Milestone A1 全部落地**）

零系统破坏力，内置 AI 编排器及未来外部 `Workspace` 适配器均可自由创建、试跑与保存：

| 原语 | 形态 | 输入 → 输出 | 参数与职责 |
|---|---|---|---|
| **`ocr`** | 执行块 | `image → text` | `engine`（`"auto" \| "system" \| "ai"`，默认 `"auto"`）；可选 `prompt`（AI 识图自定义指令，如「仅提取表格/公式为 Markdown」）。 |
| **`translate`** | 执行块 | `text → text` | 可选 `target_lang`（空则取运行时目标语言；非空**必须过 `ValidTargetLang` 白名单**）；可选 `glossary`（术语提示文本）。支持流式。 |
| **`rewrite`** | 执行块 | `text → text` | 可选 `style_index`（`[0..len(RewriteStyles)-1]`）；可选 `instruction`（自定义改写指令）。支持流式。 |
| **`prompt`** | 执行块 | `any → text` | 可选 `system`；必填 `prompt`（支持 `{{input}}`、`{{text}}`、`{{prev}}`、`{{target_lang}}`、`{{source_lang}}`、`{{source_app}}`、`{{source_app_id}}` 以及引用前序阶段输出的 `{{steps.<stepID>}}`）；可选 `include_image`（`bool`，为 `true` 时附带原始截图做多模态直推）。支持流式。 |
| **`transform`** | 执行块 | `text → text` | **纯本机 Go 标准库、0ms 零费用确定性处理**。`op` 白名单：`trim` / `unwrap_lines`（修复 PDF 硬换行，保留空行、列表与代码块）/ `regex_replace`（RE2 线性时间安全）/ `regex_extract` / `join`（按模板字符串拼接多路并行结果，如 `## 译文\n{{steps.zh}}\n\n## 要点\n{{steps.points}}`）/ `glossary_lookup`（从词表提取命中术语供下一阶段注入）。 |
| **`when`** | 条件门控 | 挂载于 Stage / Step | **0ms 本地确定性路由**：支持 `inputKind`、`appID`、`appName`、`minLen`、`maxLen`、`matches`（RE2）、`notMatches`（RE2）、`nonEmpty`。 |

### 2. 第二层：2 个预留高阶逃生舱（`TrustExternal` / `TrustSystem` —— **A1 仅定义信任级别与注册槽位，A3 开放执行**）

- **`http`（`TrustExternal`）**：调用外部 API / Webhook（如 Notion / Flomo / 本地 RAG）。
- **`command`（`TrustSystem`）**：调用本机 CLI / 脚本 / 外部 Agent（stdin 进、stdout 出）。
- **硬性安全红线**：`Workspace.SaveFlow` 与 `DraftFlow` 永远强制 `allowElevated = false`——任何含非 `TrustSafe` 模块的流水线在 `Workspace` 边界即被静态校验拒绝。

---

## 三、Milestone A1 详细技术规范（纯 `internal/core` 范围）

### 1. 硬性边界与兼容性红线

- **零 GUI 修改**：Milestone A1 **只新增和修改 `internal/core/` 下的文件**，**不修改**根目录下任何 GUI `.go` 文件（`main.go`、`panel.go`、`settings*.go`、`onboarding.go` 等）及 `design/` 目录。
- **100% 纯 Go 标准库**：`internal/core` 严禁引入 `github.com/egoist/mygo`、`github.com/ebitengine/purego` 或任何第三方依赖。
- **既有契约零破坏**：现有 `Workspace`、`Admin` 的所有已有方法签名与行为保持 100% 不变，全仓所有既有单测与无头 UI 测试必须一字不改直接通过。
- **不执行 `git commit`**：全部改动保留在工作区等待复核。

### 2. 文件规划（`internal/core/`）

| 文件 | 职责 |
|---|---|
| `internal/core/flow.go` | `TrustLevel`、`MediaKind`、`Flow`、`FlowTrigger`、`FlowStage`、`FlowStep`、`Condition`、`FlowInput`、`FlowRequest`、`FlowEventKind`、`FlowEvent`、`StepResult`、`FlowResult`、`TemplateToFlow`、`ValidateFlow` 及深拷贝辅助函数。 |
| `internal/core/blocks.go` | `ParamSpec`、`BlockSpec`、`BlockHandler`、`BlockRegistry`、`DefaultBlockRegistry()`，实现 `ocr` / `translate` / `rewrite` / `prompt` / `transform` 五个执行处理器与参数校验器，含 `UnwrapLines` 与 `glossary_lookup`。 |
| `internal/core/flow_builtin.go` | 4 条内置示范流水线（`builtin.ocr_translate`、`builtin.ocr_academic`、`builtin.parallel_summary`、`builtin.dual_rewrite`）与 `AllFlows(customFlows []Flow, customTemplates []Template) []Flow`。 |
| `internal/core/flow_engine.go` | `FlowEngine`：串行执行 `Stages`、并发执行阶段内多分支 `Steps`、条件门控求值、互斥串行化 `onEvent` 回调、并联分支部分成功容错、`context.Context` 级联取消。 |
| `internal/core/flow_composer.go` | `FlowComposerPrompt(blocks []BlockSpec)`、`ParseFlowDraft(reply string) (Flow, error)` 及 `DraftFlow(ctx, ask string, current *Flow) (Flow, error)`（支持多轮自然语言迭代与静态校验）。 |
| `internal/core/config.go` | `Config` 新增 `Flows []Flow`（`json:"flows,omitempty"`）与 `OCRFlowID string`（`json:"ocrFlowID,omitempty"`，默认 `"builtin.ocr_translate"`）；更新 `DefaultConfig`、`copyConfig`（深拷贝 `Flows` 含嵌套 `Stages`/`Steps`/`Config` map）和 `sanitize()`。 |
| `internal/core/store.go` | `Snapshot` 新增 `Flows []Flow`（内置流 + 用户流 + 无冲突的单步模板映射）与 `Blocks []BlockSpec`（全部深拷贝）。 |
| `internal/core/core.go` | `Workspace` 新增 `Blocks()`、`RunFlow`、`ValidateFlow`、`SaveFlow`、`DeleteFlow`、`DraftFlow`；`Admin` 新增 `SetOCRFlow(flowID string) error`；`Core` 组装 `BlockRegistry` 与 `FlowEngine`。 |
| `internal/core/flow_test.go` | 全覆盖单元测试与并发竞态测试（见第四节验收清单）。 |

### 3. 核心 Go 类型与接口契约

```go
package core

import (
	"context"
	"time"
)

type TrustLevel string

const (
	TrustSafe     TrustLevel = "safe"
	TrustExternal TrustLevel = "external"
	TrustSystem   TrustLevel = "system"
)

type MediaKind string

const (
	MediaText  MediaKind = "text"
	MediaImage MediaKind = "image"
	MediaAny   MediaKind = "any"
)

type FlowTrigger struct {
	AppIDs   []string `json:"appIDs,omitempty"`
	AppNames []string `json:"appNames,omitempty"`
}

type Condition struct {
	InputKind  MediaKind `json:"inputKind,omitempty"`
	AppID      string    `json:"appID,omitempty"`
	AppName    string    `json:"appName,omitempty"`
	MinLen     int       `json:"minLen,omitempty"`
	MaxLen     int       `json:"maxLen,omitempty"`
	Matches    string    `json:"matches,omitempty"`
	NotMatches string    `json:"notMatches,omitempty"`
	NonEmpty   bool      `json:"nonEmpty,omitempty"`
}

type FlowStep struct {
	ID       string         `json:"id"`
	Name     string         `json:"name,omitempty"`
	Block    string         `json:"block"`
	Provider string         `json:"provider,omitempty"`
	When     *Condition     `json:"when,omitempty"`
	Config   map[string]any `json:"config,omitempty"`
}

type FlowStage struct {
	ID    string     `json:"id,omitempty"`
	When  *Condition `json:"when,omitempty"`
	Steps []FlowStep `json:"steps"`
}

type Flow struct {
	ID          string       `json:"id"`
	Name        string       `json:"name"`
	Description string       `json:"description"`
	Input       MediaKind    `json:"input"`
	Stages      []FlowStage  `json:"stages"`
	Trigger     *FlowTrigger `json:"trigger,omitempty"`
	Enabled     bool         `json:"enabled"`
	Builtin     bool         `json:"-"`
}

type ParamSpec struct {
	Name        string   `json:"name"`
	Type        string   `json:"type"` // "string" | "int" | "bool" | "string[]" | "map"
	Required    bool     `json:"required,omitempty"`
	Enum        []string `json:"enum,omitempty"`
	Description string   `json:"description"`
}

type BlockSpec struct {
	Kind        string      `json:"kind"`
	Title       string      `json:"title"`
	Description string      `json:"description"`
	Input       MediaKind   `json:"input"`
	Output      MediaKind   `json:"output"`
	Trust       TrustLevel  `json:"trust"`
	Streaming   bool        `json:"streaming"`
	Params      []ParamSpec `json:"params,omitempty"`
}

type FlowInput struct {
	Text       string
	Image      []byte
	TargetLang string
	Source     SourceContext
}

type FlowRequest struct {
	FlowID string // 执行已保存或内置流水线（也兼容按 ID 查找旧 Template）
	Inline *Flow  // 非空时试跑未保存草稿（无需落库，供编排器逐步骤预览）
	Input  FlowInput
}

type FlowEventKind string

const (
	EventStageStart FlowEventKind = "stage_start"
	EventStepStart  FlowEventKind = "step_start"
	EventStepDelta  FlowEventKind = "step_delta"
	EventStepDone   FlowEventKind = "step_done"
	EventStepSkip   FlowEventKind = "step_skip"
	EventStepError  FlowEventKind = "step_error"
	EventFlowDone   FlowEventKind = "flow_done"
)

type FlowEvent struct {
	Kind       FlowEventKind
	StageIndex int
	StepID     string
	StepName   string
	Block      string
	Delta      string
	Output     string
	Elapsed    time.Duration
	Err        error
}

type StepResult struct {
	StageIndex int
	StepID     string
	StepName   string
	Block      string
	ProviderID string
	Output     string
	Skipped    bool
	Elapsed    time.Duration
	Err        error
}

type FlowResult struct {
	FlowID    string
	FlowName  string
	FinalText string       // 最后一个有效阶段的主输出（单步即其输出；多路并联取首条成功分支）
	Branches  []StepResult // 最后一个非全跳过阶段的所有分支结果（串联为 1 条，并联为 N 条）
	Steps     []StepResult // 全流程按阶段与步骤顺序的完整执行轨迹
	Elapsed   time.Duration
}
```

#### `Workspace` 与 `Admin` 增量接口（仅追加，不改现有方法）

```go
// 追加到 Workspace：
Blocks() []BlockSpec
RunFlow(ctx context.Context, req FlowRequest, onEvent func(FlowEvent)) (FlowResult, error)
ValidateFlow(f Flow) error
SaveFlow(f Flow) (Flow, error)
DeleteFlow(id string) error
DraftFlow(ctx context.Context, ask string, current *Flow) (Flow, error)

// 追加到 Admin：
SetOCRFlow(flowID string) error
```

### 4. 关键语义与不变量（Invariants）

1. **静态校验（`ValidateFlow(reg, f, allowElevated)`）**：
   - `Name` 去空白非空；`Input` 必须为 `MediaText`、`MediaImage` 或 `MediaAny`（保存时若为空默认补 `MediaText`）；
   - `len(Stages) >= 1`，每个 Stage `len(Steps) >= 1`；
   - `Step.ID` 全流唯一且仅含 `[a-zA-Z0-9_-]`（为空时可在 `SaveFlow` 前不自动猜，校验拒绝或规范化——**规定：校验要求 `Step.ID` 非空且合法，避免 `{{steps.<id>}}` 不可预测**；内置流与 `ParseFlowDraft` 保证所有步骤均有合法唯一 ID）；
   - `Step.Block` 必须在 `BlockRegistry` 中已注册；`allowElevated == false` 时，若 `BlockSpec.Trust != TrustSafe` 必须拒绝；
   - `{{steps.<id>}}` 引用检查：只允许引用**严格位于前序 Stage** 中已定义的 `Step.ID`（禁止引用自身、同阶段并行兄弟或后续阶段，天然杜绝数据竞争与死锁）；
   - 媒体类型匹配：若某步骤块要求 `MediaImage`（如 `ocr`），则 `f.Input` 必须是 `MediaImage` 或 `MediaAny`；
   - 各模块参数强校验：
     - `translate.target_lang` 非空时必须通过 `ValidTargetLang`；
     - `ocr.engine` 若非空必须为 `"auto" | "system" | "ai"`；
     - `rewrite.style_index` 若提供必须在 `[0, len(RewriteStyles)-1]`；
     - `prompt.prompt` 必填且去空白非空；
     - `transform.op` 必须在白名单内，且 `regex_replace` / `regex_extract` 的 `pattern` 必须能通过 `regexp.Compile`；
     - 所有 `Condition.Matches` / `NotMatches` 必须能通过 `regexp.Compile`；
   - 禁止覆盖或删除 `Builtin == true` 或 `strings.HasPrefix(id, "builtin.")` 的流水线。
2. **执行引擎不变量（`FlowEngine`）**：
   - **事件回调串行化**：内部用 `sync.Mutex` 包裹对用户 `onEvent` 的调用，确保多路并联同时吐出 `EventStepDelta` 时调用方永远不会收到并发回调；
   - **并联部分成功容错**：一个包含 N 个步骤的 Stage 并发执行完毕后，若至少 1 个分支成功，该阶段视为成功继续（失败分支在 `StepResult.Err` 与 `EventStepError` 中如实记录，方便 UI 展示「模型 A 成功、模型 B 超时」）；仅当阶段内所有非跳过分支全部失败或 `ctx` 被取消时中止整条 Flow 并返回错误；
   - **步骤输出顺序确定性**：虽然并行分支的 goroutine 完成顺序不确定，`FlowResult.Steps` 和 `FlowResult.Branches` 必须严格按照 `Stage` 与 `Step` 定义顺序填充（按索引写入预分配切片，不依赖完成时序）；
   - **变量插值**：`prompt` 与 `transform(op="join")` 支持以下变量替换：
     - `{{input}}`（原始 `FlowInput.Text`）
     - `{{prev}}`（上一阶段主输出；第 1 阶段等价于 `{{input}}`）
     - `{{text}}`（同 `{{prev}}`，保证与旧 `Template` 100% 兼容）
     - `{{target_lang}}`（运行时已过白名单校验的目标语言）
     - `{{source_lang}}`（`"the language of the text"`）
     - `{{source_app}}`（`Source.AppName`）
     - `{{source_app_id}}`（`Source.AppID`）
     - `{{steps.<stepID>}}`（前序步骤输出）
   - **取消传播**：任何时刻 `ctx` 取消，所有正在流式执行的下游 LLM 请求与并联分支必须立刻停止并退出，不泄漏 goroutine。
3. **内置 4 条示范流水线（`flow_builtin.go`）**：
   - `builtin.ocr_translate`（「截图识别并翻译」，`Input: MediaImage`）：Stage 1 `ocr` → Stage 2 `translate`；
   - `builtin.ocr_academic`（「论文截图精读」，`Input: MediaImage`）：Stage 1 `ocr` → Stage 2 `transform(unwrap_lines)` → Stage 3 并联 `prompt(学术中文译文)` ∥ `prompt(3–5 条核心要点与专业术语)`；
   - `builtin.parallel_summary`（「长文速读（译文 ∥ 要点）」，`Input: MediaText`）：Stage 1 并联 `translate(译文)` ∥ `prompt(提炼核心要点)`；
   - `builtin.dual_rewrite`（「双语气改写（正式 ∥ 简洁）」，`Input: MediaText`）：Stage 1 并联 `rewrite(style_index=0, 更正式)` ∥ `rewrite(style_index=1, 更简洁)`。
4. **AI 流水线编排器（`flow_composer.go`）**：
   - `FlowComposerPrompt(blocks)` 动态拼入 `BlockRegistry` 中所有 `TrustSafe` 模块的 `Kind` / `Title` / `Input` / `Output` / `Params` / `Description`；
   - 必须包含明确编排准则：**「能用 1 个 `prompt` 步骤解决的任务，绝不强拆成两个同模型串行 LLM 步骤浪费延迟；仅在涉及跨模态（`ocr`）、本机确定性处理（`transform`）、异构模型接力、或多路并行对比/一文多用时才拆多步骤或并联分支」**；
   - `DraftFlow(ctx, ask, current)` 当 `current != nil` 时将当前 `Flow` JSON 一并送入上下文，支持多轮增量修改；返回前必须经过 `ParseFlowDraft` + `ValidateFlow(reg, draft, false)`。
5. **`Transform.unwrap_lines` 行为规范**：
   - 保留双换行（空行段落分隔）、Markdown 标题（`# `）、列表项（`- ` / `* ` / `1. `）和围栏代码块（`` ``` ``）；
   - 仅将同一段落内的单行硬换行合并（英文单词间补空格，处理末尾连字符断词如 `trans-\nlation` → `translation`，中日韩字符相邻拼接不强塞多余空格）。
6. **`Config` 深拷贝与清洗**：
   - `copyConfig` 必须对 `Flows` 做完整深拷贝（包括 `Stages`、`Steps`、`Step.Config` map 及 `Trigger` 切片），确保修改 `Snapshot.Config.Flows` 或 `Snapshot.Flows` 绝不污染 `Store` 内部状态；
   - `Config.sanitize()` 清理用户 `Flows` 中混入的 `builtin.*` ID，并在 `OCRFlowID == ""` 时补默认值 `"builtin.ocr_translate"`。

---

## 四、Milestone A1 验收门禁（Acceptance Gates）

1. **`internal/core/flow_test.go` 必须覆盖**：
   - 串联流水线执行（如 `ocr → transform(unwrap_lines) → translate`），验证每步事件、耗时、中间输出与最终结果；
   - 并联分支执行（如 `builtin.parallel_summary`、`builtin.dual_rewrite`），验证并发运行、**`onEvent` 无并发竞态**、输出按定义顺序排列、以及**单分支失败时的部分成功容错**；
   - `when` 条件门控（按 `appID`、`inputKind`、`minLen`/`maxLen`、`matches`/`notMatches` 跳过或放行 Stage/Step）；
   - `transform` 全部 6 种操作（`trim`、`unwrap_lines` 含中英文与代码块、`regex_replace`、`regex_extract`、`join` 拼接前序并联结果、`glossary_lookup`）；
   - `ValidateFlow` 负面用例全覆盖：前向/同阶段 `{{steps.<id>}}` 引用拒绝、非法 `target_lang` 拒绝、非法正则拒绝、`ocr` 用于纯文本流拒绝、覆盖/删除 `builtin.*` 拒绝、自定义注册 `TrustSystem` 模块在 `Workspace.SaveFlow` 下被拒绝；
   - `DraftFlow` 单轮生成与传入 `current != nil` 的多轮增量修改（通过 fake `Stream` 测试）；
   - `SetOCRFlow` 合法图像流切换 & 拒绝纯文本流 / 不存在 ID；
   - `Config` 含 `Flows` + `OCRFlowID` 落盘回读、`Snapshot` 深拷贝不可变断言、与旧 `Templates` 100% 兼容。
2. **命令行门禁全部零报错**：
   ```bash
   go list -f '{{join .Deps "\n"}}' ./internal/core | grep -E 'mygo|purego' && exit 1 || echo "OK: pure stdlib core"
   CGO_ENABLED=0 go test -race -count=1 ./...
   go vet ./...
   go tool mygo vet .
   CGO_ENABLED=0 GOOS=windows go build -o /dev/null .
   CGO_ENABLED=0 GOOS=linux go build -o /dev/null .
   CGO_ENABLED=0 GOOS=darwin go build -o /dev/null .
   CGO_ENABLED=0 go build -tags e2e -o /dev/null .
   ```

---

## 五、后续阶段概览（不在 A1 实施范围内）

- **Milestone A2（待 Round 4 原型稿拍板后启动）**：面板支持串联步骤进度胶囊、并联分支结果切换/对比、截图模式可切换图像流水线；设置页「模板」升级为「流水线与模板」+ AI 流水线编排器（多轮微调、竖排/并排步骤卡片、逐步骤试跑）。
- **Milestone A3**：`SourceContext` 按前台 App 自动推荐/触发流水线；`Admin` 门控下的 Opt-in `http` / `command` 逃生舱模块。
- **Phase B**：基于 `$PathUserData/myaoi.sock`（`0600`）+ `myaoi` CLI + `SKILL.md`（+ 可选薄 `myaoi mcp`），向外部 Agent 暴露同一份 `BlockRegistry` 与 `Flow` 能力。
