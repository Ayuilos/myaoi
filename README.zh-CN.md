<div align="center">

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/assets/social-preview-dark.png">
  <source media="(prefers-color-scheme: light)" srcset="docs/assets/social-preview-light.png">
  <img alt="Myaoi（喵译）— 一呼即达的本地优先 AI 聚焦翻译与流水线面板" src="docs/assets/social-preview-light.png" width="760">
</picture>

<br/>
<br/>

[![Release](https://img.shields.io/github/v/release/ayuilos/myaoi?style=flat-square&color=141210)](https://github.com/ayuilos/myaoi/releases)
[![Website](https://img.shields.io/badge/website-myaoi.ayuilos.me-2E77B8?style=flat-square)](https://myaoi.ayuilos.me)
[![Platform](https://img.shields.io/badge/platform-macOS%20%7C%20Windows%20%7C%20Linux-515154?style=flat-square)](https://github.com/ayuilos/myaoi/releases)
[![Built with Go + MyGo](https://img.shields.io/badge/built%20with-Go%20%2B%20MyGo-141210?style=flat-square)](https://github.com/egoist/mygo)
[![License](https://img.shields.io/badge/license-PolyForm%20Noncommercial%201.0.0-6E6E73?style=flat-square)](LICENSE)

[English](README.md) · **简体中文** · [官方网站](https://myaoi.ayuilos.me) · [AI 使用手册 (`llms.txt`)](llms.txt) · [更新日志](CHANGELOG.md) · [下载发布版](https://github.com/ayuilos/myaoi/releases)

</div>

---

**喵译（Myaoi）** 是一款原生、轻快、本地优先的桌面 AI 翻译、截图识别与模块化流水线聚焦面板，基于 Go 与 [MyGo](https://github.com/egoist/mygo) 原生 UI 构建（无 Electron / WebView 负担）。像 macOS 聚焦一样随呼随用，划词直译、原地替换。

## 功能一览

<p align="center">
  <a href="https://myaoi.ayuilos.me/#film">
    <img src="docs/assets/myaoi-teaser-zh.webp" alt="Myaoi（喵译）v0.3.1 7 秒品牌短片 — 划词双栏秒译、时停识字、AI 语音朗读声波、发送前本地隐私脱敏与 AI 主题工坊" width="760">
  </a>
  <br/>
  <sub><b>7 秒品牌短片</b> — 前往 <a href="https://myaoi.ayuilos.me/#film">myaoi.ayuilos.me</a> 观看带原创卡点音效的 60fps 完整版。</sub>
</p>

<p align="center">
  <img src="design/marketing/myaoi-v030-bento-zh.png" alt="Myaoi（喵译）v0.3.0 核心功能总览 — 6 套明暗主题与液态毛玻璃工坊、划词即译、时停识字、原地替换、发送前隐私脱敏、灵动岛后台进度、小于 10MB 原生安装包、自选 AI 与模块化工作流" width="760">
</p>

## 实机界面演示

<p align="center">
  <img src="docs/assets/app-panel-spotlight.png" alt="喵译 v0.3.0 148px 极简聚焦初始面板" width="760">
  <br/>
  <sub><b>极简聚焦条</b> — 全新单线猫耳书卷标识，空态仅 148px 高，顶边锚定于屏幕上方居中；有结果时向下平滑展开。</sub>
</p>

<p align="center">
  <img src="docs/assets/app-settings-appearance.png" alt="喵译 v0.3.0 外观与语言：主题色预置、液态毛玻璃与 AI 主题工坊" width="760">
  <br/>
  <sub><b>外观与液态玻璃工坊</b> — 6 套明暗双色预置、自定义 #RRGGBB 主色、清透液态玻璃/毛玻璃/实底实时热切换与 AI 一句话配主题（支持 CLI &amp; MCP 调优）。</sub>
</p>

<p align="center">
  <img src="docs/assets/app-panel-parallel.png" alt="喵译 v0.3.0 串并联流水线左右双栏对比结果" width="760">
  <br/>
  <sub><b>串并联模块化流水线</b> — 支持多步串联与多路并联（如「译文 // 核心要点」），双分支默认左右分栏对比并可一键切标签视图。</sub>
</p>

<p align="center">
  <img src="docs/assets/app-settings-slots.png" alt="喵译 v0.3.0 设置页：面板功能区可视化配置台" width="760">
  <br/>
  <sub><b>1–9 个完全自定义功能区</b> — 拖拽排序顶栏预览、独立会话隔离与 7 种输入来源（支持跨区引用输出或原文）。</sub>
</p>

<p align="center">
  <img src="docs/assets/app-panel-dark.png" alt="喵译 v0.3.0 深色模式翻译结果" width="760">
  <br/>
  <sub><b>明暗双色自适应</b> — 全部 6 套预置与自定义主题均配对深色模式，按住 ⌘ 或 ⌥ 实时显示上下文快捷键提示。</sub>
</p>

## 核心亮点

- **聚焦级原生响应与灵动岛**：纯 Go + MyGo 原生渲染（`<10 MB`，零 WebView 负担）；按 `⌥M` 抓取选区即时翻译，按 `⌘↵` 原地替换回原应用并自动恢复剪贴板；支持 macOS 刘海融合/自动避让与 Windows 顶部悬浮灵动岛后台进度追踪。
- **外观、液态玻璃与 AI 主题工坊**：内置 6 套明暗双色预置（柿染 / 晴空 / 竹青 / 水墨 / 冷岩 / 暮樱）、自定义 `#RRGGBB` 自动 WCAG AA 配色推导、原生液态玻璃 / 毛玻璃 / 纯色实底热切换、书卷衬线与等宽阅读字体，以及 AI 一句话配主题（同步支持 `myaoi cli theme` 与 MCP）。
- **1–9 个自定义顶栏功能区**：自由钉选内置或自定义流水线；截图识别会话完全隔离不串台、切走再切回保留结果；支持跨区接力（例如把「翻译」输出自动喂给「精修译文」）。
- **模块化 Stage-Branch 流水线**：将零延迟本机变换（去 PDF 硬换行、正则替换、术语表）与串并联 AI 步骤自由组合，支持自然语言 AI 编排与按前台应用自动推荐。
- **本地优先与默认开启的发送前可逆脱敏**：所有 API Key 与 OAuth 令牌加密存于本机单个 AES-256-GCM 保险箱（`vault.enc`）。文本发往 AI 服务商前（不含直传 AI 视觉识图的原始截图），自动在本地将已检测到的密钥（API Key、私钥块、Bearer/JWT、密码）与个人敏感信息（邮箱、手机号、身份证、银行卡、内网 IP、中文详细地址、自定义词）替换为可逆占位符，流式返回时自动还原并在阅读区以浅青底纹与虚线下划线轻标注；结果栏提供克制的 `🛡 已脱敏 N 项` 折叠抽屉与非密钥项一键放行，本地历史日志保留脱敏文本。请求直连服务商，无云端中转与遥测。
- **时停交互截图与本地执行历史日志**：macOS 支持覆盖顶栏的全屏时停暗色蒙层截图、8 控点微调与 Retina 像素裁切；内置面板快捷历史（`⌘Y`）与独立历史与日志工作台（`⌘⇧Y`），支持 7 日统计、行内脱敏标签、多步瀑布流追踪与 Markdown 导出。
- **AI 动态多语言 + CLI / MCP**：内置简/繁/英界面并支持用 AI 动态生成任意语言包；可选开启仅限本人的本机 Unix Socket（`myaoi.sock`），对外提供 `myaoi cli` 与 `myaoi mcp`。

## 下载与安装

前往 **[GitHub Releases](https://github.com/ayuilos/myaoi/releases)** 下载对应安装包（应用内自带 Ed25519 签名验证的增量自动更新）。

| 平台 | 支持状态 | 说明 |
|---|---|---|
| **macOS**（Apple Silicon / Intel） | **正式支持** | 完整支持全局快捷键、辅助功能划词抓取与原地替换、悬浮球、全屏时停交互截图、本机 Vision OCR、AI 识图、发送前隐私脱敏与本地历史日志 |
| **Windows**（`amd64` / `arm64`） | **正式支持** | 完整支持全局快捷键（`Alt+M` / `Alt+Shift+M`）、UI Automation 划词抓取与悬浮触发、原地替换、全屏时停交互截图、本机 Windows OCR 与 AI 识图、应用黑名单可视化选择 |
| **Linux**（`amd64` / `arm64`） | **正式支持** | 完整支持 X11 / Wayland 全局快捷键、选区抓取、全屏时停交互截图（KDE KWin / wlroots / X11；GNOME Wayland 走交互式 Portal 回退）、本机 Tesseract OCR 与 AI 识图、X11 划词悬浮与桌面应用黑名单选择 |

> **macOS 首次打开提示**：当前版本暂未做 Apple 公证，如拖入 `/Applications` 后提示「无法验证开发者」或「已损坏」，在终端执行一次即可：
> ```bash
> xattr -cr /Applications/Myaoi.app
> ```

## 使用文档：直接问你的 AI

喵译不维护冗长的传统网页 Wiki，而是提供一份完整、准确的面向 AI 的权威参考文档：**[`llms.txt`](llms.txt)**。

- 将 [`llms.txt`](llms.txt) 链接或内容发给任意 AI（或在应用内点击 **设置 › 关于喵译 › 复制给 AI** 一键复制），即可直接询问快捷键、跨区联动、流水线编排、CLI / MCP 接入或 macOS 权限排障方法。
- Agent / CLI 专项说明另见 [`skills/myaoi/SKILL.md`](skills/myaoi/SKILL.md)。

## 许可协议与版权声明

本项目源码采用 **[PolyForm Noncommercial 1.0.0](LICENSE)** 协议发布：

- **个人与职场免费使用**：任何人（含企业员工日常办公自用）均可免费下载和使用由 `ayuilos` 发布的官方安装包。
- **严禁商业套壳与收费分发**：严禁将本仓库代码 fork、改名或二次打包后用于任何商业用途或收费产品。
- **品牌与吉祥物保护**：**Myaoi** / **喵译** 名称与 **书猫（Book-Cat）** 吉祥物图标版权归 `ayuilos` 所有，任何修改分发版本不得沿用原名与原图标。
