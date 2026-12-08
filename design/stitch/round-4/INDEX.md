# Myaoi（喵译）Stitch Round 4 — 模块化流水线与 AI 编排增量原型

- **Stitch Project ID**: `17455114290053787054`
- **设计任务书**: [`../TASK_ROUND_4.md`](../TASK_ROUND_4.md)
- **对应架构规格**: [`../../../docs/FLOW_ARCHITECTURE_DESIGN.md`](../../../docs/FLOW_ARCHITECTURE_DESIGN.md)
- **设计基线**: 在 [Round 3](../round-3/INDEX.md) 的「喵译」品牌（书本猫吉祥物、暖陶土 `#C76644` / `#D97A57` 强调色、原生 macOS Spotlight 面板与五标签设置页）基础上增量演进，采用 `edit_screens` 保持视觉语言零漂移。

## 画面索引（共 10 张，20 个文件）

| 编号 | 文件名 | 主题 | 衍生自 Round 3 画面 | Stitch Screen ID | 文件 | 说明 |
|---|---|---|---|---|---|---|
| 11 | `11-panel-flow-serial-light` | 浅色 | `4b581a1058844d66add1cd21ebf4a1ae` | `f444acbb081d4a118df812c41bfa7fa3` | [PNG](11-panel-flow-serial-light.png) · [HTML](11-panel-flow-serial-light.html) | 中央面板 · 串联流水线执行态（顶部「流水线 ⌘4」、紧凑步骤进度条 `① 识图 ✓ → ② 去断行 ✓ → ③ 学术译文 ✓`、中间变换胶囊、流式最终结果） |
| 11 | `11-panel-flow-serial-dark` | 深色 | `d1b3e317371d454c981d0d92d90b60de` | `9348ebfa01114969917542b559e0d74d` | [PNG](11-panel-flow-serial-dark.png) · [HTML](11-panel-flow-serial-dark.html) | 中央面板 · 串联流水线执行态（深色暖炭灰版本） |
| 12a | `12a-panel-flow-parallel-tabs-light` | 浅色 | `4b581a1058844d66add1cd21ebf4a1ae` | `b4e198f161bb4117a52c98647fee30cf` | [PNG](12a-panel-flow-parallel-tabs-light.png) · [HTML](12a-panel-flow-parallel-tabs-light.html) | 中央面板 · 并联结果 **A 方案（紧凑分支标签页）**：全宽阅读区 + 分支切换胶囊（`学术译文 ✓` / `核心要点 ●`）与右侧 `2 路并行 · 1.4s` 徽章 |
| 12b | `12b-panel-flow-parallel-split-light` | 浅色 | `4b581a1058844d66add1cd21ebf4a1ae` | `a37f424d41a3404c8aa4ba62c9012923` | [PNG](12b-panel-flow-parallel-split-light.png) · [HTML](12b-panel-flow-parallel-split-light.html) | 中央面板 · 并联结果 **B 方案（左右并排双栏）**：双列并行卡片、独立复制按钮、焦点分支陶土顶条与 `←/→ 切换焦点分支` 提示 |
| 12 | `12-panel-flow-parallel-dark` | 深色 | `d1b3e317371d454c981d0d92d90b60de` | `368dc77a93054730811daffa4e19e276` | [PNG](12-panel-flow-parallel-dark.png) · [HTML](12-panel-flow-parallel-dark.html) | 中央面板 · 并联结果执行态（深色版本） |
| 13 | `13-panel-flow-list-light` | 浅色 | `5bfd8bbe6da84a659f161814a89c26db` | `3a202bb21c204d00839b001fd1e8c65e` | [PNG](13-panel-flow-list-light.png) · [HTML](13-panel-flow-list-light.html) | 中央面板 · 流水线与模板搜索/选择列表（含顶部 `+ 用 AI 组合` 入口、串/并联徽章、快捷键 `⌥1`–`⌥5`、底栏 `⌘E 编辑` / `⌘N 用 AI 组合`） |
| 13 | `13-panel-flow-list-dark` | 深色 | `2aecf10e1e494ab5a249069a9e12a4b2` | `579151cc1edc4b4990c8114d6c191bd1` | [PNG](13-panel-flow-list-dark.png) · [HTML](13-panel-flow-list-dark.html) | 中央面板 · 流水线与模板搜索/选择列表（深色版本，含 `全部 / 内置模板 / 自定义` 过滤胶囊） |
| 14 | `14-panel-ocr-flow-light` | 浅色 | `78300b64e0464b0590fce5a469e012c8` | `02020d264e914e489f080855f2e02758` | [PNG](14-panel-ocr-flow-light.png) · [HTML](14-panel-ocr-flow-light.html) | 中央面板 · 截图识别流水线化（顶栏 `流水线: 论文截图精读 ▾` + `重新框选 ⌥⇧M`、可编辑识图文本 + `重跑流水线 ↵`、3 步进度条） |
| 15 | `15-settings-flows-light` | 浅色 | `cd35b5df3a9d4292b89d71621e6ade8f` | `2bbfbad255fb4935ba37ae250117da53` | [PNG](15-settings-flows-light.png) · [HTML](15-settings-flows-light.html) | 设置页 · 「流水线与模板」管理标签（保留 Round 3 左侧栏与书本猫徽标，新增 `✦ 用 AI 组合流水线` 主 CTA、分类筛选与步骤概览卡） |
| 16 | `16-flow-composer-light` | 浅色 | `97815ec68e694587a66f9b28a25034b8` | `4661ae1c109843a69fe6cb96d58f3a42` | [PNG](16-flow-composer-light.png) · [HTML](16-flow-composer-light.html) | AI 流水线编排与结构化步骤编辑器（自然语言微调栏 + 垂直 Stage-Branch 卡片 + 折叠触发/高阶设置 + 逐步骤试运行预览） |

## 视觉核查结论

1. **品牌与克制感一致**：全部 10 张图均无旧名（「Miffan 翻译」/「Spoon」）或饭碗吉祥物泄漏；结果阅读区无任何吉祥物干扰；全部模型状态均使用泛化占位（`服务商 · 默认模型`），无具体版本号。
2. **Stage-Branch 信息架构清晰**：`16-flow-composer-light` 验证了「自然语言组合栏 + 纵向阶段卡片 + 阶段内并排分支卡 + 内联试运行」可以在 680px 级桌面窗口里优雅表达串并联，无需引入连线画布（node graph）。
3. **Milestone A2 交互细节备注**：原型 `12a` / `12b` 中分支标签标注了 `⌘1` / `⌘2`，与顶栏模式快捷键（`翻译 ⌘1` / `重排 ⌘2`）存在按键冲突；进入 Milestone A2 真实实现时，分支切换建议统一改为 `⌥1` / `⌥2` 或 `←` / `→`。

## 并联输出视觉方案对比：`12a` vs `12b`（供 Milestone A2 前拍板）

| 维度 | `12a` 紧凑分支标签页（[PNG](12a-panel-flow-parallel-tabs-light.png)） | `12b` 左右并排双栏（[PNG](12b-panel-flow-parallel-split-light.png)） |
|---|---|---|
| **阅读舒适度** | **高**。结果区保持 ~640px 全宽，长译文、代码块、多段摘要排版从容不折行 | **中**。每列约 ~310px，短要点/短改写一目了然，但长译文容易频繁折行 |
| **对比效率** | 需点击或按键切换分支，适合「主译文为主、顺手看要点」 | **极高**。双栏同屏扫一眼即可对比「正式 vs 简洁」或「译文 // 核心要点」 |
| **多分支扩展性（3+ 路）** | **天然适配**，标签横向自然排列，布局不抖动 | 3 路及以上在 680px 面板内列宽过窄，仍需降级回标签页 |
| **建议落地策略** | 作为**默认通用布局**（特别适配 3+ 路与长文场景） | 作为 **2 路并联的并排对比视图**（或：2 路默认 `12b` / 用户可一键切换 `12a` ↔ `12b`，3+ 路自动 `12a`） |
