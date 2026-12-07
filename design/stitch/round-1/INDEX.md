# Miffan Translator — 第 1 轮 Stitch 设计稿索引

- **Stitch 项目名称**：`Miffan Translator`
- **Stitch 项目 ID**：`17455114290053787054`
- **设计系统**：
  - 浅色：`Miffan Translator Light`（`assets/11455389204791396451`，主强调色 `#C76644`、圆角容器、毛玻璃面板、系统无衬线字体规范）
  - 深色：`Miffan Translator Dark`（`assets/14179132317376594880`，提亮陶土色 `#D97A57`、深色烟熏毛玻璃面板）
- **生成设备类型**：全量 `DESKTOP`（导出分辨率 `2560×2048`，内含居中悬浮面板或桌面上下文）

---

## 界面清单

| 编号 | 界面名称 | Stitch Screen ID | 文件名 | 一句话说明 |
| :--- | :--- | :--- | :--- | :--- |
| 01 | 聚焦面板 · 空状态（浅色） | `c2ed14f9178040b5b52578327d114760` | [01-panel-empty-light.png](./01-panel-empty-light.png) / [html](./01-panel-empty-light.html) | 居中 680px 毛玻璃面板，含米饭碗入口图标、输入框、目标语言选择、4 个能力胶囊与空状态就绪提示。 |
| 01-v1 | 聚焦面板 · 空状态变体 A（紧凑单栏） | `015a0e780e99419a9294f54f00097c41` | [01-panel-empty-light-v1.png](./01-panel-empty-light-v1.png) / [html](./01-panel-empty-light-v1.html) | 去掉中间空状态提示条，压缩为极简超紧凑单栏启动器形态。 |
| 01-v2 | 聚焦面板 · 空状态变体 B（命令面板） | `16125a6a3df04dbf92c47b2b617dd6c0` | [01-panel-empty-light-v2.png](./01-panel-empty-light-v2.png) / [html](./01-panel-empty-light-v2.html) | 展开「最近语言」快速切换与「快捷提示」两行轻量信息区，适合首次或高频切换语种。 |
| 01-dark | 聚焦面板 · 空状态（深色） | `d9a171a27f6f4b278ea06fe9e8e33bae` | [01-panel-empty-dark.png](./01-panel-empty-dark.png) / [html](./01-panel-empty-dark.html) | 深色烟熏毛玻璃版本，提亮陶土强调色 `#D97A57` 与反白米饭碗徽章。 |
| 02 | 聚焦面板 · 翻译结果（浅色） | `a311b64a2aef4746b7b3fb1bddc03f94` | [02-panel-translate-light.png](./02-panel-translate-light.png) / [html](./02-panel-translate-light.html) | 顶部能力胶囊与模型指示、可折叠编辑的英文选区原文、纯净简体中文译文与底部快捷键栏（无吉祥物）。 |
| 02-v1 | 聚焦面板 · 翻译结果变体 A（极简堆叠） | `a319271b94f04853894552dd39771537` | [02-panel-translate-light-v1.png](./02-panel-translate-light-v1.png) / [html](./02-panel-translate-light-v1.html) | 原文折叠为单行胶囊条，给中文译文留出更大字号与呼吸空间。 |
| 02-v2 | 聚焦面板 · 翻译结果变体 B（双栏对照） | `efe11b03823d4105b3abdbb193c2c59b` | [02-panel-translate-light-v2.png](./02-panel-translate-light-v2.png) / [html](./02-panel-translate-light-v2.html) | 680px 面板内采用 50/50 左右双栏，适合逐句核对英文原文与中文译文。 |
| 02-dark | 聚焦面板 · 翻译结果（深色） | `2c43578552a04c5d9f3cc0efc850d6de` | [02-panel-translate-dark.png](./02-panel-translate-dark.png) / [html](./02-panel-translate-dark.html) | 深石墨原文块配深色毛玻璃译文输出区，保持低眩光对比度且无吉祥物。 |
| 03 | 聚焦面板 · 重排（浅色） | `6db409222b304c4a95f8c9b1cf7c5a78` | [03-panel-rewrite-light.png](./03-panel-rewrite-light.png) / [html](./03-panel-rewrite-light.html) | 语气/结构预设胶囊（更正式/更简洁等）、开启「对比原文」后的上下原文与改写对比卡片。 |
| 03-dark | 聚焦面板 · 重排（深色） | `ff5c23df52d643f6a78531c03601282f` | [03-panel-rewrite-dark.png](./03-panel-rewrite-dark.png) / [html](./03-panel-rewrite-dark.html) | 深色模式重排对比面板，突出「重排结果 · 更简洁」主输出卡片。 |
| 04 | 聚焦面板 · 模板列表（浅色） | `5bfd8bbe6da84a659f161814a89c26db` | [04-panel-templates-light.png](./04-panel-templates-light.png) / [html](./04-panel-templates-light.html) | Raycast 风格可搜索模板列表，分组展示内置与自定义模板、快捷键与编辑/AI 生成入口。 |
| 04-dark | 聚焦面板 · 模板列表（深色） | `2aecf10e1e494ab5a249069a9e12a4b2` | [04-panel-templates-dark.png](./04-panel-templates-dark.png) / [html](./04-panel-templates-dark.html) | 深色模式模板命令面板，5 条示例模板完整展示且底部留白充足。 |
| 05 | 模板编辑器与 AI 生成（浅色） | `a9a47e546cd7451ea41a232e4fbe5316` | [05-template-editor-light.png](./05-template-editor-light.png) / [html](./05-template-editor-light.html) | 左侧名称/模型/快捷键与 `{{text}}`/`{{target_lang}}` 变量提示词编辑，右侧「用 AI 帮我写」生成与试运行预览。 |
| 06a | 截图 OCR · 全屏框选遮罩（浅色） | `5578946773434e80bbc30f94c31beb94` | [06a-screenshot-ocr-overlay-light.png](./06a-screenshot-ocr-overlay-light.png) / [html](./06a-screenshot-ocr-overlay-light.html) | 桌面浏览器暗化遮罩、未暗化的英文段落选框、四角手柄、十字准星与 `640 × 184` 尺寸提示条（旁侧不出译文）。 |
| 06b | 截图 OCR · 面板识别结果（浅色） | `b16a8f8d74a14110a23e3daa8950fed5` | [06b-screenshot-ocr-panel-light.png](./06b-screenshot-ocr-panel-light.png) / [html](./06b-screenshot-ocr-panel-light.html) | 框选完成后在屏幕中央面板展示：截图缩略图、可编辑识别文本与中文翻译结果。 |
| 07 | 划词悬浮小图标（浅色） | `06ec8e3793a14646a5c8a593f778543c` | [07-selection-trigger-light.png](./07-selection-trigger-light.png) / [html](./07-selection-trigger-light.html) | 浏览器选中英文段落后，光标旁仅出现一个 28×28 的极简米饭碗触发小图标，不弹出译文卡片。 |
| 08a | 设置窗口 · 通用（浅色） | `fa1193cd8ddb4467a3f1da91a72022a1` | [08a-settings-general-light.png](./08a-settings-general-light.png) / [html](./08a-settings-general-light.html) | 760×540 侧边栏设置窗，展示全局快捷键、划词悬浮开关（默认关闭）、应用黑名单与开机启动。 |
| 08b | 设置窗口 · 模型服务商（浅色） | `9bb2d1e3e5c24be996b35e3a02b4954f` | [08b-settings-providers-light.png](./08b-settings-providers-light.png) / [html](./08b-settings-providers-light.html) | 展示 OpenAI / Anthropic / Gemini / OpenAI 兼容接口切换、API Key、连接测试与默认/识图模型选择。 |
| 09 | 首次引导 · 系统权限（浅色） | `27942e5c13e04c9eb4175351a2c5ef38` | [09-onboarding-light.png](./09-onboarding-light.png) / [html](./09-onboarding-light.html) | 4 步进度条（欢迎 → 系统权限 → 配置模型 → 试用快捷键）、米饭碗吉祥物与辅助功能/屏幕录制授权卡片。 |
| 10 | 托盘菜单（浅色） | `3cf5158b555e42359aa4382e06ee15fa` | [10-tray-menu-light.png](./10-tray-menu-light.png) / [html](./10-tray-menu-light.html) | 桌面右上角菜单栏米饭碗图标与毛玻璃托盘菜单（面板唤出、截图识别、划词开关、模型切换、偏好设置与退出）。 |

---

## 自检发现、简报偏差与待决策项

### 1. 自检过程与已修复的问题
- 逐张核对了全部 20 张 PNG，确认：无移动端元素、无额外自创角色（无鲸鱼少女等）、结果仅在中央面板显示（`06a` 与 `07` 均未在选区旁直接展示译文）、译文区不放吉祥物。
- 初次生成的 `04-panel-templates-light`、`04-panel-templates-dark`、`06a-screenshot-ocr-overlay-light`、`08b-settings-providers-light` 分别存在「第 5 行模板被底部裁切」「框选区左侧文字重复裁切」「下拉框文字底部轻微裁切」问题，已重新生成并替换导出文件，复核后均已消除。

### 2. 与简报的偏差或工具限制说明
1. **吉祥物线稿还原度**：Stitch 不支持直接上传外部 SVG 作为图标组件，界面中的米饭碗图标为模型按描述绘制的简化线稿（在 `01`、`07`、`08a/08b`、`09`、`10` 中已出现碗与双竖眼轮廓，且无多余角色）。实际开发时请统一替换为仓库内标准资产：`brand/mascot/miffan-bowl-line.svg`（空状态 / 引导页 / 关于页）与 `brand/mascot/miffan-bowl-glyph.svg`（托盘 / 划词小图标 / 标题栏）。
2. **画布导出尺寸**：Stitch MCP 的 `DESKTOP` 设备统一导出 `2560×2048` 视口截图，无法锁定为 `1440×900`；其中 `06a`、`06b`、`07`、`10` 内部均以标准桌面视口布局呈现上下文，核心面板与设置窗按 680px 与 760×540 比例呈现。
3. **未单独出图的子状态（可在第 2 轮按需补充）**：
   - 简报第 2 项提到的「流式输出加载小吉祥物指示」在本轮聚焦于完成态（`02-panel-translate-*`），暂未单独截一张流式输出中态；
   - 设置窗口（`08`）本轮重点输出了「通用」与「模型服务商」两个核心标签页，其余三个侧边栏标签页（「模板」「外观」「关于（含米饭碗吉祥物）」）尚未单独展开；
   - `06b` 左上角菜单栏背景中 Apple Logo 渲染为缺字方框 `☒`（属背景桌面条装饰细节，不影响中央主体面板）。

### 3. 需要您拍板的几个设计选择
1. **01 空状态面板的默认信息密度**：
   - `01` 标准版（保留「Miffan 翻译就绪」小条，兼顾品牌温度）vs. `01-v1` 极简单栏（最接近 Raycast/Spotlight 的极低高度）vs. `01-v2` 命令面板（自带最近语言快切，高度略高）。
2. **02 翻译结果的默认布局**：
   - `02` 原文可折叠堆叠（长段落阅读体验好）vs. `02-v1` 默认收起原文（最省空间，直接看译文）vs. `02-v2` 左右双栏对照（无需折叠即可对照逐句校对，但单栏行宽较窄）。
3. **03 重排模式的对比方式**：当前采用上下对比（原文在上、结果在下）并由右上角「对比原文」开关控制，是否需要同时提供左右分栏对比？
4. **08 设置窗口的跨平台标题栏风格**：当前设计稿带有 macOS 左上角三色红绿灯，基于 MyGo 原生 UI 在 Windows / Linux 端是否保持系统原生标题栏以贴合各平台桌面习惯？
