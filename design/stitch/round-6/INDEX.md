# 喵译（Myaoi）Stitch Round 6 — 极简聚焦（Spotlight）初始面板原型

- **Stitch Project ID**: `17455114290053787054`
- **设计任务书**: [`../TASK_ROUND_6.md`](../TASK_ROUND_6.md)
- **设计基线**: 在 Round 3 空态面板（`7ee679050b164d60a1491f63262345aa`）基础上通过 `edit_screens` 极致压缩高度，保留「喵译」书猫图标、暖纸感/暖炭灰磨砂与暖陶土强调色（`#C76644` / `#D97A57`），默认隐藏 `⌘1`–`⌘4` 角标（按住 `⌘` 时实时显现）。

## 画面索引（共 3 屏，6 个文件）

| 编号 | 文件名 | 主题 | 衍生自 | Stitch Screen ID | 文件 | 说明 |
|---|---|---|---|---|---|---|
| 18a-L | `18a-panel-spotlight-ultra-light` | 浅色 | `7ee679050b164d60a1491f63262345aa` | `3d6b0e14509d466b9f04f01a2d81ee2f` | [PNG](18a-panel-spotlight-ultra-light.png) · [HTML](18a-panel-spotlight-ultra-light.html) | **方案 A（极简双层聚焦条，~112px）**：第 1 行主输入框（书猫 + 大输入框 + `简体中文 ▾` + 设置齿轮），第 2 行紧凑功能区胶囊 + 极简状态与 `↵` `Esc` |
| 18a-D | `18a-panel-spotlight-ultra-dark` | 深色 | `3d6b0e14509d466b9f04f01a2d81ee2f` | `449662e49ee34e61a59d3cc420556be0` | [PNG](18a-panel-spotlight-ultra-dark.png) · [HTML](18a-panel-spotlight-ultra-dark.html) | **方案 A（深色暖炭灰版，~112px）**：`18a-L` 的深色磨砂对称稿 |
| 18b-L | `18b-panel-spotlight-compact-light` | 浅色 | `7ee679050b164d60a1491f63262345aa` | `f8a14513daae48d1826901168ba47162` | [PNG](18b-panel-spotlight-compact-light.png) · [HTML](18b-panel-spotlight-compact-light.html) | **方案 B（紧凑三层顶栏固定版，~148px）**：第 1 行锚定功能区顶栏 + 语言/设置，第 2 行单行输入框，第 3 行合二为一的「喵译就绪 · 服务商」与快捷键底栏 |

## 方案 A vs 方案 B 对比（供落地前拍板）

| 维度 | 方案 A：极简双层聚焦条（`18a`，~112px） | 方案 B：紧凑三层顶栏固定版（`18b`，~148px） |
|---|---|---|
| **视觉轻盈度** | **极致轻盈**，最贴近 macOS Spotlight / Raycast，打开即输入、零多余空白 | **非常紧凑**（比原 500px 压缩超过 70%），但保留了清晰的三段式呼吸感 |
| **展开连贯性** | 空态时输入框在最顶行、功能区在底行；展开结果或切换流水线列表时，要么把结果向下插在功能区下方，要么重排顶栏顺序 | **顶栏 100% 零位移**：空态、结果态、流水线列表态顶部功能区与语言/设置按钮坐标完全一致，向下平滑展开 |
| **快捷键可见性** | 仅保留最精简的 `↵` / `Esc`，默认画面最干净 | 底栏一眼可见 `Tab 切换 · ↵ 执行 · ⌥⇧M 截图 · Esc 关闭`，新手引导感更强 |
