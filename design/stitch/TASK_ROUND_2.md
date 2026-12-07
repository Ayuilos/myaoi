# 任务：Miffan Translator 第 2 轮设计稿

继续使用第 1 轮的 Stitch 项目（ID `17455114290053787054`）和设计系统。先重新阅读 `docs/DESIGN_BRIEF.md`：新增了「已确认的设计决定」一节，吉祥物现在只有完整线稿一个版本。

## 要做的事

1. 以第 1 轮的 `01-panel-empty-light`（标准版）和 `02-panel-translate-light`（原文可折叠）为基准继续，不再延续 v1/v2 变体。
2. 新增界面：
   - `02s-panel-streaming-light` / `02s-panel-streaming-dark`：翻译流式输出中的状态。译文逐字出现，有一个很小的米饭碗吉祥物作为加载指示，放在「译文」标签旁边或状态胶囊里，不能放进译文正文区域。
   - `08c-settings-templates-light`：设置 · 模板页（模板列表，可新建、编辑、排序、设快捷键，入口「用 AI 帮我写」）。
   - `08d-settings-appearance-light`：设置 · 外观页（主题：跟随系统 / 浅色 / 深色；面板字号；面板透明度）。
   - `08e-settings-about-light`：设置 · 关于页（吉祥物线稿占位、名称「Miffan 翻译」、版本号、检查更新、开源许可）。
3. 平台标题栏：把 `08a-settings-general` 再出两版，`08a-settings-general-windows-light`（Windows 11 原生标题栏，右上角最小化/最大化/关闭，字体 Segoe UI / Microsoft YaHei）和 `08a-settings-general-linux-light`（GNOME / libadwaita 风格标题栏）。macOS 版保持红绿灯。
4. 修正：
   - `09-onboarding-light` 的权限说明文案改为：辅助功能权限「用于读取你选中的文字，并把结果替换回原文」；屏幕录制权限「用于截图识别文字」。不要再说辅助功能用于全局快捷键。
   - 所有界面里的具体模型版本号（如 GPT-4o、Claude 3.7 Sonnet）改为「服务商 · 模型名」占位，例如「OpenAI · 默认模型」。需要改的第 1 轮界面导出到 round-2，文件名不变。
5. 吉祥物：Stitch 无法导入 SVG，继续用占位，或用非常简单的碗形轮廓示意，尺寸要能看出是一只碗。不要画其他角色。

## 交付物（只能写入 `design/stitch/round-2/`）

- 每个新界面和改过的界面导出 PNG 和 HTML。
- `design/stitch/round-2/INDEX.md`：每张图的编号、名称、Stitch screen ID、文件名、一句话说明；改动了哪些第 1 轮界面；仍存在的偏差。

## 约束

- 不修改 `design/stitch/round-2/` 以外的任何文件，不执行 git commit。
- 不使用 Stitch 以外的付费或消耗点数的生成服务。
- 需要授权时等待用户在你的窗格里批准。
- 完成后用中文简要汇报。
