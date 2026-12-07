# 任务：用 Stitch 出 Miffan Translator 第 1 轮设计稿

先完整阅读 `docs/DESIGN_BRIEF.md`，以及 `brand/mascot/` 下的两个 SVG 和 `brand/mascot/preview/` 下的预览图。

## 要做的事

1. 用 Stitch MCP 新建项目，名称为 `Miffan Translator`。
2. 按简报的「视觉方向」建立设计系统（浅色 + 深色、强调色 `#C76644`、系统字体、圆角、毛玻璃面板）。
3. 生成简报「第 1 轮需要的界面」列出的 10 个界面。设备类型都用桌面端（DESKTOP）。聚焦面板（第 1–4 个界面）要浅色、深色各出一版，其余界面出浅色即可。
4. 对第 1、2 个界面（聚焦面板空状态、翻译结果）各用 `generate_variants` 再出 2 个变体，方便比较。
5. 自己检查每张图：是否符合简报（只有中央面板显示结果、没有移动端元素、吉祥物只出现在允许的位置、没有自行画出的其他角色）。不符合的用 `edit_screens` 修正。

## 交付物（只能写入 `design/stitch/round-1/`）

- 每个界面导出 PNG 截图和 HTML，文件名用编号加英文短名，如 `01-panel-empty-light.png`、`01-panel-empty-light.html`。
- `design/stitch/round-1/INDEX.md`：Stitch 项目 ID；每个界面的编号、名称、Stitch screen ID、文件名、一句话说明；以及你认为与简报有偏差、或需要用户决定的地方。

## 约束

- 不修改 `design/stitch/round-1/` 以外的任何文件，不执行 git commit。
- 不使用 Stitch 以外的付费或消耗点数的生成服务。
- 需要授权（网络、文件写入）时等待用户在你的窗格里批准，不要绕过。
- 完成后用中文简要汇报：生成了哪些界面、文件位置、发现的问题。
