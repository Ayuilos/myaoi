# Miffan Translator — 第 2 轮 Stitch 设计稿索引

- **Stitch 项目名称**：`Miffan Translator`
- **Stitch 项目 ID**：`17455114290053787054`
- **设计系统**：
  - 浅色：`Miffan Translator Light`（`assets/11455389204791396451`）
  - 深色：`Miffan Translator Dark`（`assets/14179132317376594880`）
- **基准规范**：按评审后的 `docs/DESIGN_BRIEF.md` 执行——聚焦面板空状态采用标准版、翻译结果采用原文可折叠堆叠布局、普通窗口按平台使用原生标题栏、全界面统一使用「服务商 · 模型名」占位符、吉祥物统一仅保留完整线稿版。

---

## 本轮新增与更新界面清单（共 17 张）

### A. 新增界面（7 张）

| 编号 | 界面名称 | Stitch Screen ID | 文件名 | 一句话说明 |
| :--- | :--- | :--- | :--- | :--- |
| 02s | 聚焦面板 · 翻译流式输出中（浅色） | `ea05ce337dda4d1c8d4cc47b780ec426` | [02s-panel-streaming-light.png](./02s-panel-streaming-light.png) / [html](./02s-panel-streaming-light.html) | 原文可折叠，译文正在逐字流式输出（末尾带闪烁光标），小米饭碗加载指示置于右上「生成中…」状态胶囊内，底部提供「停止生成 Esc」。 |
| 02s-dark | 聚焦面板 · 翻译流式输出中（深色） | `0e44350de85b4ca798d8337d61253d7e` | [02s-panel-streaming-dark.png](./02s-panel-streaming-dark.png) / [html](./02s-panel-streaming-dark.html) | 深色烟熏毛玻璃版流式输出态，高亮陶土光标配深色「生成中…」碗形加载胶囊，译文区无吉祥物。 |
| 08a-win | 设置窗口 · 通用（Windows 11 浅色） | `ede0f566a22e4fe6bbded79156d3e8b2` | [08a-settings-general-windows-light.png](./08a-settings-general-windows-light.png) / [html](./08a-settings-general-windows-light.html) | 采用 Windows 11 原生标题栏（右上角最小化 `─` / 最大化 `□` / 关闭 `✕`）、`Alt + Space` 快捷键与「常驻系统托盘」文案，无 macOS 红绿灯。 |
| 08a-linux | 设置窗口 · 通用（Linux GNOME 浅色） | `ebdb5f5b784844cd9b6926f87a15df61` | [08a-settings-general-linux-light.png](./08a-settings-general-linux-light.png) / [html](./08a-settings-general-linux-light.html) | 采用 GNOME / libadwaita 分栏顶栏与右上角圆形窗口按钮、boxed-list 卡片布局，适配 Wayland 桌面风格。 |
| 08c | 设置窗口 · 模板（浅色） | `05859a000983471f9a7670c0dd87fdd8` | [08c-settings-templates-light.png](./08c-settings-templates-light.png) / [html](./08c-settings-templates-light.html) | 支持模板搜索、分类筛选、拖拽排序手柄（`⋮⋮`）、快捷编辑、快捷键绑定与「用 AI 帮我写」入口，全部使用模型占位符。 |
| 08d | 设置窗口 · 外观（浅色） | `9791cb2e7cb44ce49b69907fa02f5200` | [08d-settings-appearance-light.png](./08d-settings-appearance-light.png) / [html](./08d-settings-appearance-light.html) | 提供主题切换（跟随系统 / 浅色 / 深色三张缩略卡）、正文与译文字号分段选择（小 / 标准 / 大）及毛玻璃背景透明度滑块（`85%`）。 |
| 08e | 设置窗口 · 关于（浅色） | `a733e371adc44739a4391f15eefca47a` | [08e-settings-about-light.png](./08e-settings-about-light.png) / [html](./08e-settings-about-light.html) | 展示清晰的线稿米饭碗吉祥物、应用名称「Miffan 翻译」、版本号、`检查更新` 按钮及官方网站 / 开源许可 / 隐私说明卡片。 |

### B. 修订的第 1 轮界面（10 张，文件名保持不变）

| 编号 | 界面名称 | Stitch Screen ID | 文件名 | 修订内容说明 |
| :--- | :--- | :--- | :--- | :--- |
| 01 | 聚焦面板 · 空状态（浅色） | `e3b7222acb9a453599f85d5d749ab4cd` | [01-panel-empty-light.png](./01-panel-empty-light.png) / [html](./01-panel-empty-light.html) | 沿用标准版布局，将 `GPT-4o · ⌥Space` 改为 `OpenAI · 默认模型 · ⌥Space`。 |
| 01-dark | 聚焦面板 · 空状态（深色） | `9b55aa0ddebd4426b94d6407925f4729` | [01-panel-empty-dark.png](./01-panel-empty-dark.png) / [html](./01-panel-empty-dark.html) | 深色标准版空状态，同步将模型名称改为 `OpenAI · 默认模型 · ⌥Space`。 |
| 02 | 聚焦面板 · 翻译结果（浅色） | `4b581a1058844d66add1cd21ebf4a1ae` | [02-panel-translate-light.png](./02-panel-translate-light.png) / [html](./02-panel-translate-light.html) | 沿用原文可折叠堆叠布局，将 `Claude 3.7 Sonnet` 改为 `Anthropic · 默认模型`。 |
| 02-dark | 聚焦面板 · 翻译结果（深色） | `d1b3e317371d454c981d0d92d90b60de` | [02-panel-translate-dark.png](./02-panel-translate-dark.png) / [html](./02-panel-translate-dark.html) | 深色翻译结果面板，同步将模型名称改为 `Anthropic · 默认模型`。 |
| 03 | 聚焦面板 · 重排（浅色） | `3c53b1ccb6c444a08269a8530fe77050` | [03-panel-rewrite-light.png](./03-panel-rewrite-light.png) / [html](./03-panel-rewrite-light.html) | 将右上模型胶囊从 `GPT-4o` 改为 `OpenAI · 默认模型`。 |
| 03-dark | 聚焦面板 · 重排（深色） | `697901f87eb24b27826e017f32a9b5dc` | [03-panel-rewrite-dark.png](./03-panel-rewrite-dark.png) / [html](./03-panel-rewrite-dark.html) | 深色重排面板，同步将模型胶囊改为 `OpenAI · 默认模型`。 |
| 05 | 模板编辑器与 AI 生成（浅色） | `97815ec68e694587a66f9b28a25034b8` | [05-template-editor-light.png](./05-template-editor-light.png) / [html](./05-template-editor-light.html) | 默认模型下拉框改为 `Anthropic · 默认模型`，且移除下拉选项中的具体模型版本号。 |
| 08b | 设置窗口 · 模型服务商（浅色） | `8256b9e4bf64469eb271dca001d82cb3` | [08b-settings-providers-light.png](./08b-settings-providers-light.png) / [html](./08b-settings-providers-light.html) | 下拉框与已配置模型列表全部替换为 `Anthropic · 默认模型` / `OpenAI · 识图模型` / `OpenAI · 默认模型` / `Gemini · 默认模型` / `OpenAI 兼容 · 自定义模型`。 |
| 09 | 首次引导 · 系统权限（浅色） | `b44a19b956424d42bb6c96051d824346` | [09-onboarding-light.png](./09-onboarding-light.png) / [html](./09-onboarding-light.html) | 修正权限文案：辅助功能改为「用于读取你选中的文字，并把结果替换回原文」，屏幕录制改为「用于截图识别文字」，并放大清晰化米饭碗图标。 |
| 10 | 托盘菜单（浅色） | `23f23ac42fd7481b94f68748eb9284fe` | [10-tray-menu-light.png](./10-tray-menu-light.png) / [html](./10-tray-menu-light.html) | 将菜单中的 `当前模型：Claude 3.7 Sonnet` 改为 `当前模型：Anthropic · 默认模型`。 |

---

## 第 1 轮界面改动情况汇总

- **已修改并重新导出至 `round-2/`（10 张）**：`01-panel-empty-light`、`01-panel-empty-dark`、`02-panel-translate-light`、`02-panel-translate-dark`、`03-panel-rewrite-light`、`03-panel-rewrite-dark`、`05-template-editor-light`、`08b-settings-providers-light`、`09-onboarding-light`、`10-tray-menu-light`。
- **未改动、继续沿用 `round-1/`（6 张）**：`04-panel-templates-light`、`04-panel-templates-dark`、`06a-screenshot-ocr-overlay-light`、`06b-screenshot-ocr-panel-light`、`07-selection-trigger-light`、`08a-settings-general-light`（macOS 红绿灯版通用设置，本轮无具体模型名且符合 macOS 原生标题栏要求）。
- **已淘汰（不再延续）**：`01-panel-empty-light-v1/v2`、`02-panel-translate-light-v1/v2`。

---

## 仍存在的偏差与说明

1. **吉祥物单版本线稿**：按更新后的简报，现在吉祥物仅保留完整线稿 `brand/mascot/miffan-bowl-line.svg`。由于 Stitch 无法导入外部 SVG，本轮界面中的米饭碗为模型绘制的清晰碗形轮廓示意（在 `01`、`02s`、`08e`、`09`、`10` 等处均可清晰辨识为一只碗）；正式客户端研发时需统一替换为 `brand/mascot/miffan-bowl-line.svg`（含 16–32px 场景的缩放适配验证）。
2. **Stitch 导出视口分辨率**：`DESKTOP` 设备固定导出 `2560×2048` 截图，无法锁定为 `1440×900`；窗口及悬浮面板仍按 `680px` 与 `760×540` 比例居中呈现。
3. **跨平台与深色覆盖范围**：
   - Windows 11 与 Linux GNOME 原生标题栏按任务要求针对 `08a-settings-general` 各出了一版；其余普通窗口（`05`、`08b–08e`、`09`）及设置页面均以 macOS 浅色为主，尚未为每个子页单独补齐深色版与 Windows/Linux 三端全套。
   - 设置窗口页脚统一标注了 `v0.1.0`（对应 `08e` 关于页版本号），而 `round-1/08a-settings-general-light` 仍显示 `v1.2.0`（因 `08a` macOS 版无需按任务要求重出，仅在 `round-1` 留存）。
