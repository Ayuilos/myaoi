# Myaoi（喵译）

**一款原生、轻快、本地优先的桌面 AI 文本与截图翻译聚焦面板。**
基于 Go + MyGo 原生 UI 构建（无 Electron / WebView 内存负担），像 macOS 聚焦（Spotlight）一样随呼随用。

![Myaoi Spotlight Panel](design/stitch/round-6/18b-panel-spotlight-compact-light.png)
![Myaoi Panel Functional Tabs Settings](design/stitch/round-5/17a-settings-panel-tab-light.png)

## 核心特性

- **聚焦式极简面板**：空态仅 `148px` 高，按 `⌥M` 随呼随用，划词自动翻译、`⌘↵` 原地替换，有结果时向下平滑展开；按住 `⌘` / `⌥` 实时显示上下文快捷键提示。
- **1–9 个完全自定义顶栏功能区**：内置「面板功能区」可视化配置台，支持横向滚动、独立会话隔离与 7 种输入来源（共享文本池、独立手动、截图独立、剪贴板、独立划词，以及**跨区联动**——引用其他功能区的输出或原文）。
- **模块化串并联 AI 流水线**：自由编排多步串联与多路并联分支（如「截图识图 → 去 PDF 硬换行 → 学术译文 // 核心要点」），支持自然语言 AI 编排与按前台应用智能推荐。
- **多语言与开放扩展**：内置简/繁/英界面并支持用 AI 动态生成任意界面语言包；支持自定义翻译目标语言；提供可选的本机 Unix Socket CLI（`myaoi cli`）与 MCP Server（`myaoi mcp`）。
- **本地优先与隐私保护**：所有密钥与会话令牌加密保存在本机单个 AES-256-GCM 保险箱（`vault.enc`）中，请求直连你自己的 AI 服务商，无云端中转与历史上传。

## 下载与安装

前往 [GitHub Releases](https://github.com/ayuilos/myaoi/releases) 下载对应平台安装包：

| 平台 | 支持状态 | 说明 |
|---|---|---|
| **macOS**（Apple Silicon / Intel） | **正式支持** | 完整支持全局快捷键、划词抓取与原地替换、悬浮球、本机 Vision OCR 与 AI 识图 |
| **Windows / Linux** | **实验性预览** | 原生面板、多服务商、流水线与 AI 识图可用；系统级划词抓取与本机 OCR 仍在完善中 |

> **macOS 首次打开提示**：当前版本暂未做 Apple 公证，如拖入 `/Applications` 后提示「无法验证开发者」或「已损坏」，在终端执行一次即可：
> ```bash
> xattr -cr /Applications/Myaoi.app
> ```

## 使用文档：直接问你的 AI

喵译不维护冗长的传统网页手册，而是提供一份完整、准确的面向 AI 的权威参考文档 **[`llms.txt`](llms.txt)**：

- 将 [`llms.txt`](llms.txt) 链接或内容发给任意 AI（也可以在应用内 **设置 › 关于喵译 › 复制给 AI** 一键复制），即可直接询问快捷键、跨区联动配置、流水线编排、CLI / MCP 接入或权限排障方法。
- Agent / CLI 专项说明另见 [`skills/myaoi/SKILL.md`](skills/myaoi/SKILL.md)。
- 版本变更记录见 [`CHANGELOG.md`](CHANGELOG.md)（应用内支持 Ed25519 签名验证的增量自动更新）。

## 许可协议与版权声明

本项目源码采用 **[PolyForm Noncommercial 1.0.0](LICENSE)** 协议发布：

- **个人与职场免费使用**：任何人（含企业员工日常办公自用）均可免费下载和使用由 `ayuilos` 发布的官方安装包。
- **禁止商业套壳与收费分发**：严禁将本仓库代码 fork、改名或二次打包后用于任何商业用途或收费产品。
- **品牌与吉祥物保护**：`Myaoi` / `喵译` 名称与「书猫（Book-Cat）」吉祥物图标版权归 `ayuilos` 所有，任何修改分发版本不得沿用原名与原图标。
