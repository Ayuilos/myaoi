# 喵译（Myaoi）Stitch Round 3 界面索引

- **Stitch Project ID**: `17455114290053787054`
- **Light Design System**: `assets/11455389204791396451`
- **Dark Design System**: `assets/14179132317376594880`
- **交付范围**: 共 23 张桌面端界面（每张含 PNG 与 HTML 共 46 个文件），外加本索引文档 `INDEX.md`。

## 第 3 轮核心变更要点

1. **品牌更名**：所有产品名称与品牌文案由原名统一改为 **「喵译」**（英文名 **「Myaoi」**）；关于页（`08e`）保留副标题 **「Myaoi · Myaoi by Miffan」**；不出现旧名与 Spoon 概念。
2. **「书猫（Book-Cat）」吉祥物全面替换**：移除全部米饭碗图标，改为米黄内页（`#F6DE9C`）、陶土红书封（`#C76644`）、圆润双猫耳与竖椭圆眼鼻点组成的「书猫」（小尺寸入口与托盘省去卷尾；`08e` 关于页与 `09` 引导页配合 `#CFE6F7` 浅天蓝圆角底卡展示完整含卷尾形象）。仅出现在空态面板、流式指示器、划词悬浮触发点、系统托盘、引导页、关于页与设置侧栏小图标，译文与改写结果区不放吉祥物。
3. **全局快捷键同步更新**：唤出面板统一改为 `⌥M`（Windows / Linux 为 `Alt + M`），截图识别文字改为 `⌥⇧M`（Windows / Linux 为 `Alt + Shift + M`），并同步更新设置说明文案中的「书猫小图标」。
4. **沿用第 2 轮架构与文案决策**：保持 `01`「喵译就绪」默认空态、`02` 可折叠原文布局、`08a` 原生三平台标题栏（macOS 红黄绿灯 / Windows 11 标题栏按钮 / Linux GNOME libadwaita 分栏头栏）、通用服务商模型占位符（无具体版本号）及 `09` 本地权限说明文案。

---

## 界面总览表（23 屏）

| 序号 | 界面名称 | 状态 / 来源 | Stitch Screen ID | 文件名（PNG / HTML） | 一句话说明 |
| :--- | :--- | :--- | :--- | :--- | :--- |
| 01-L | 悬浮面板空态（浅色） | 第 3 轮重生成 | `7ee679050b164d60a1491f63262345aa` | [`01-panel-empty-light.png`](01-panel-empty-light.png) / [`01-panel-empty-light.html`](01-panel-empty-light.html) | 展示输入框与「喵译就绪」徽章中的简化版书猫图标及 `⌥M` 快捷键提示。 |
| 01-D | 悬浮面板空态（深色） | 第 3 轮重生成 | `1d8046e399e34918855d3498655ad122` | [`01-panel-empty-dark.png`](01-panel-empty-dark.png) / [`01-panel-empty-dark.html`](01-panel-empty-dark.html) | 浅色空态面板的深色磨砂版本，保持「喵译就绪」书猫图标与 `⌥M` 文案。 |
| 02-L | 翻译结果面板（浅色） | 沿用第 2 轮（无变更） | `4b581a1058844d66add1cd21ebf4a1ae` | [`02-panel-translate-light.png`](02-panel-translate-light.png) / [`02-panel-translate-light.html`](02-panel-translate-light.html) | 可折叠原文预览与纯粹翻译结果输出区，不含任何品牌名、旧快捷键或吉祥物。 |
| 02-D | 翻译结果面板（深色） | 沿用第 2 轮（无变更） | `d1b3e317371d454c981d0d92d90b60de` | [`02-panel-translate-dark.png`](02-panel-translate-dark.png) / [`02-panel-translate-dark.html`](02-panel-translate-dark.html) | 浅色翻译结果面板的深色版本，保持可折叠原文与纯净输出排版。 |
| 02s-L | 翻译流式生成中（浅色） | 第 3 轮重生成 | `b1d7795b9dd848ae895f95ff5785a17c` | [`02s-panel-streaming-light.png`](02s-panel-streaming-light.png) / [`02s-panel-streaming-light.html`](02s-panel-streaming-light.html) | 右上角「生成中...」胶囊改用简化版书猫轮廓图标并保留光标流式动画与停止按钮。 |
| 02s-D | 翻译流式生成中（深色） | 第 3 轮重生成 | `06776f7779664718b8b9a0869839a0c3` | [`02s-panel-streaming-dark.png`](02s-panel-streaming-dark.png) / [`02s-panel-streaming-dark.html`](02s-panel-streaming-dark.html) | 浅色流式生成面板的深色版本，同样使用简化版书猫流式状态徽章。 |
| 03-L | 文本重排与改写面板（浅色） | 沿用第 2 轮（无变更） | `3c53b1ccb6c444a08269a8530fe77050` | [`03-panel-rewrite-light.png`](03-panel-rewrite-light.png) / [`03-panel-rewrite-light.html`](03-panel-rewrite-light.html) | 展示双版本对比改写卡片与可折叠原文，无旧品牌或快捷键残留。 |
| 03-D | 文本重排与改写面板（深色） | 沿用第 2 轮（无变更） | `697901f87eb24b27826e017f32a9b5dc` | [`03-panel-rewrite-dark.png`](03-panel-rewrite-dark.png) / [`03-panel-rewrite-dark.html`](03-panel-rewrite-dark.html) | 文本改写对比面板的深色模式版本，沿用第 2 轮定稿。 |
| 04-L | 模板快速选择列表（浅色） | 沿用第 1 轮（无变更） | `5bfd8bbe6da84a659f161814a89c26db` | [`04-panel-templates-light.png`](04-panel-templates-light.png) / [`04-panel-templates-light.html`](04-panel-templates-light.html) | 命令面板内的模板列表视图，无旧品牌、米饭碗或快捷键文案，沿用第 1 轮。 |
| 04-D | 模板快速选择列表（深色） | 沿用第 1 轮（无变更） | `2aecf10e1e494ab5a249069a9e12a4b2` | [`04-panel-templates-dark.png`](04-panel-templates-dark.png) / [`04-panel-templates-dark.html`](04-panel-templates-dark.html) | 模板快速选择列表的深色模式版本，沿用第 1 轮。 |
| 05-L | 新建模板编辑弹窗（浅色） | 沿用第 2 轮（无变更） | `97815ec68e694587a66f9b28a25034b8` | [`05-template-editor-light.png`](05-template-editor-light.png) / [`05-template-editor-light.html`](05-template-editor-light.html) | 含通用模型占位符与「用 AI 帮我写」交互的模板编辑器，无旧品牌残留。 |
| 06a-L | 截图 OCR 框选遮罩（浅色） | 第 3 轮重生成 | `3867b7c06f344f3e971815425e76829c` | [`06a-screenshot-ocr-overlay-light.png`](06a-screenshot-ocr-overlay-light.png) / [`06a-screenshot-ocr-overlay-light.html`](06a-screenshot-ocr-overlay-light.html) | 修复旧版对齐与品牌残留：顶部菜单栏无旧名，第二段位于高亮选区内且边缘无裁切。 |
| 06b-L | 截图 OCR 识别结果面板（浅色） | 第 3 轮重生成 | `78300b64e0464b0590fce5a469e012c8` | [`06b-screenshot-ocr-panel-light.png`](06b-screenshot-ocr-panel-light.png) / [`06b-screenshot-ocr-panel-light.html`](06b-screenshot-ocr-panel-light.html) | 右上「重新框选」快捷键更新为 `⌥M`（原 `⌥⇧S` 已移除），背景模糊展示截图上下文。 |
| 07-L | 划词悬浮触发图标（浅色） | 第 3 轮重生成 | `dc93cdf8937e4e45b51db2443c969570` | [`07-selection-trigger-light.png`](07-selection-trigger-light.png) / [`07-selection-trigger-light.html`](07-selection-trigger-light.html) | 选中文章句子末尾旁显示简化版「书猫」圆形悬浮触发按钮，替换原米饭碗图标。 |
| 08a-mac | 设置：通用（macOS・浅色） | 第 3 轮重生成 | `f59b4c82f9a24e89a4e7addabd4c601b` | [`08a-settings-general-light.png`](08a-settings-general-light.png) / [`08a-settings-general-light.html`](08a-settings-general-light.html) | 侧栏改用书猫图标 +「喵译」，快捷键更新为 `⌥M` / `⌥⇧M`，说明文案改为「书猫小图标」。 |
| 08a-win | 设置：通用（Windows 11・浅色） | 第 3 轮重生成 | `bbf2409cf44e492baa6410cd3905719b` | [`08a-settings-general-windows-light.png`](08a-settings-general-windows-light.png) / [`08a-settings-general-windows-light.html`](08a-settings-general-windows-light.html) | 原生 Windows 11 右上 `─ □ ✕` 按钮、书猫侧栏图标与「喵译」、`Alt + M` / `Alt + Shift + M`。 |
| 08a-lnx | 设置：通用（Linux GNOME・浅色） | 第 3 轮重生成 | `c0359288a4a84efc84e5efcf9a395297` | [`08a-settings-general-linux-light.png`](08a-settings-general-linux-light.png) / [`08a-settings-general-linux-light.html`](08a-settings-general-linux-light.html) | GNOME libadwaita 分栏标题栏与圆形控制按钮、书猫侧栏与「喵译」、`Alt + M` / `Alt + Shift + M`。 |
| 08b-L | 设置：服务商与模型（浅色） | 第 3 轮重生成 | `e11a09f29e02454b947617bc32da996f` | [`08b-settings-providers-light.png`](08b-settings-providers-light.png) / [`08b-settings-providers-light.html`](08b-settings-providers-light.html) | 侧栏替换为书猫 +「喵译」，宽松胶囊下拉选择器仅保留「Anthropic · 默认模型」等通用占位符。 |
| 08c-L | 设置：提示词模板（浅色） | 第 3 轮重生成 | `cd35b5df3a9d4292b89d71621e6ade8f` | [`08c-settings-templates-light.png`](08c-settings-templates-light.png) / [`08c-settings-templates-light.html`](08c-settings-templates-light.html) | 侧栏替换为书猫 +「喵译」，保留「用 AI 帮我写」CTA 与通用服务商占位符。 |
| 08d-L | 设置：外观与快捷键（浅色） | 第 3 轮重生成 | `594e99e278654c8dbbc3cfe371cb6525` | [`08d-settings-appearance-light.png`](08d-settings-appearance-light.png) / [`08d-settings-appearance-light.html`](08d-settings-appearance-light.html) | 侧栏替换为书猫 +「喵译」，底部快捷键参考芯片同步更新为 `⌥M` 与 `⌥⇧M`。 |
| 08e-L | 设置：关于喵译（浅色） | 第 3 轮重生成 | `9a2dbf2bc3c44cd2920b296bd1d7f29b` | [`08e-settings-about-light.png`](08e-settings-about-light.png) / [`08e-settings-about-light.html`](08e-settings-about-light.html) | `#CFE6F7` 浅天蓝圆角底卡内居中展示完整版书猫吉祥物，主标题「喵译」、副标题「Myaoi · Myaoi by Miffan」。 |
| 09-L | 首次启动引导页（浅色） | 第 3 轮重生成 | `9c01a4d912ec4580b986ee0bdc9a38ea` | [`09-onboarding-light.png`](09-onboarding-light.png) / [`09-onboarding-light.html`](09-onboarding-light.html) | `#CFE6F7` 徽章内展示完整版书猫吉祥物，保留第 2 轮「辅助功能权限」「屏幕录制权限」精准文案。 |
| 10-L | macOS 菜单栏托盘弹窗（浅色） | 第 3 轮重生成 | `a8c42b0737664fb0bbd946c145cde188` | [`10-tray-menu-light.png`](10-tray-menu-light.png) / [`10-tray-menu-light.html`](10-tray-menu-light.html) | 菜单栏图标改为简化版单色书猫轮廓，弹窗顶部为「喵译」，动作快捷键同步为 `⌥M` 与 `⌥⇧M`。 |

---

## 已知偏差与说明

- `08b-settings-providers-light` 为保持下拉选项宽松可读性（避免中文裁切），「已配置服务商」下方第 3 张（OpenAI 兼容）仅露出顶部边框作为可滚动暗示；工程实现时容器内保留正常纵向滚动即可。
- 第 1/2 轮未重生成的 7 张页面（`02`、`03`、`04`、`05`）中仅 `<title>`（浏览器标签标题，非界面可见 UI 文案）保留了各自原轮次项目标题，所有可见界面文字经扫描均零旧品牌、零米饭碗、零旧快捷键与零具体模型版本号残留（仅 `08e` 按规范保留 `Myaoi · Myaoi by Miffan`）。
