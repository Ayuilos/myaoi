# Round 19 — 外观主题自定义、毛玻璃质感与设置页重组规格

> 交互原型稿：[preview-appearance-studio.html](round-19/preview-appearance-studio.html)（单文件离线自包含，支持全部 6 套预置主题、自定义取色与保存、AI 一句话配主题演示、毛玻璃/透度/圆角/紧凑度/字体/丝光动效/宽度/托盘样式实时联动，以及 CLI/MCP 等价命令实时预览）。本阶段先确认交互与信息架构，确认后再进入 Go / MyGo / CLI / MCP 实现。

---

## 1. 设置面板重组方案（不增加侧栏高度，消除长滚屏）

当前设置窗口尺寸固定为 `800 × 540`，左侧边栏已有 8 个一级 Tab（通用 / 面板栏位 / 服务商与模型 / 流水线与模板 / 外观与语言 / 快捷键 / 高级 / 关于），在显示后台任务卡与 `⌘W` 提示时侧栏纵向空间已接近饱和，**不宜再增加一级侧栏项**。

同时，现状 `tabAppearance`（外观与语言）把「界面语言包列表 + AI 界面语言生成器」堆在页面最上方，占据 70% 滚动高度，把真正的视觉设置挤到最底部。新增 10 项外观与材质自定义能力后，采用 **页内顶部 3 段式二级导航（Segmented Sub-Tabs）** 重组 `外观与语言`：

| 二级子页 | 定位 | 包含模块 |
| --- | --- | --- |
| **1. 主题与材质**（默认首屏） | 高频视觉切换与 AI 主题创作 | ① 明暗模式（浅色 / 深色 / 跟随系统）<br>② 6 套精选预置主题画廊 + 已保存自定义主题 + 自定义主色拾取/Hex 输入与保存<br>③ ✨ **AI 主题工坊**（自然语言生成亮/暗双色板 + 材质/圆角/字体建议，支持预览、保存与撤回）<br>④ **毛玻璃与通透度**（材质风格：标准毛玻璃 / 清透液态玻璃 / 纯色实底，Win11 支持亚克力/云母；卡片磨砂浓度：高透 / 均衡 / 厚重；整体窗口不透明度 `75%–100%`） |
| **2. 排版与动效** | 空间、字体、动效与桌面细节 | ① **阅读字体与字号**（系统无衬线 / 书卷衬线体 / 等宽代码体 / 自定义本机字体名；字号 小 14 / 中 16 / 大 18）<br>② **几何与空间**（圆角：硬朗 `4px` / 温润 `8px` / 柔和 `12px`；界面密度：紧凑 / 标准 / 舒展；主面板宽度：标准 `440` / 中宽 `520` / 宽屏 `600`）<br>③ **动效与桌面标识**（生成丝光流光：灵动丝光 / 极简静谧 / 关闭动效，流光色自动跟随当前主题强调色；macOS 托盘图标：系统单色模板 / 彩色主题图标；灵动岛设置） |
| **3. 界面语言** | 低频语言管理 | 原有跟随系统、内置语言（简中 / 繁中 / English）、AI 语言包管理与 AI 界面语言生成器完整迁移至此，与视觉设置彻底解耦。 |

---

## 2. 6 套精选预置主题色板（均配对亮/暗双模式）

| ID | 名称 | 浅色背景 / 卡片 / 强调色 | 深色背景 / 卡片 / 强调色 | 气质定位 |
| --- | --- | --- | --- | --- |
| `kaki` | **柿染 Kaki**（默认） | `#FBF6EE` / `#FFFDF9` / `#BC5638` | `#1A1413` / `#261D1B` / `#F18F50` | 品牌默认，温润暖纸与柿红 |
| `cerulean` | **晴空 Cerulean** | `#F2F7FC` / `#FFFFFF` / `#2E77B8` | `#101923` / `#182433` / `#6CB4EE` | 呼应 v0.2.12 晴空海报，清透呼吸感 |
| `matcha` | **竹青 Matcha** | `#F3F7F4` / `#FCFDFB` / `#3B7A57` | `#121A16` / `#1B2620` / `#79C298` | 低饱和松烟护眼绿，长文阅读友好 |
| `obsidian` | **水墨 Obsidian** | `#F6F5F2` / `#FFFFFF` / `#1F1E1C` | `#121211` / `#1D1D1B` / `#E8E6E1` | 纯粹黑白灰，瑞士极简工具风 |
| `nord` | **冷岩 Nord** | `#EFF3F7` / `#FAFBFD` / `#4A6B8A` | `#151B23` / `#1E2733` / `#88C0D0` | 北欧极客冷灰蓝，代码与技术文档搭档 |
| `rose` | **暮樱 Rose** | `#FCF5F7` / `#FFFDFE` / `#A84E68` | `#1C1317` / `#291C22` / `#E593AA` | 温润克制灰粉，柔和不甜腻 |

---

## 3. MyGo `v1.0.0-beta.13` 原生热切换映射

所有外观项均支持**运行时实时热切换**（无需重启 App）：

- **主题色板、圆角、紧凑度、字体**：通过 `ui.Theme`（`Background` / `Surface*` / `Border*` / `Text*` / `Accent*` / `Selection` / `Focus` / `Radius` / `Spacing` / `Font`）下发至 `panelWin`、`settingsWin`、`historyWin`、`triggerWin`、`hudWin`、`dynamicIsland`。
- **毛玻璃材质与透度**：通过 `Window.SetVibrancy(mygo.Vibrancy)`（`VibrancyGlass` / `VibrancyGlassClear` / `VibrancyNone` / `VibrancyAcrylic` / `VibrancyMica`）、`Window.SetVibrancyTint(...)`、`Window.SetOpacity(0.75..1.0)` 与动态卡片表面 Alpha（`clear` / `balanced` / `dense`）实时刷新。
- **丝光流光动效**：改造 `panel_motion.go` 移除硬编码 `kakiPersimmon` / `kakiApricot`，改为从当前 `pt.Theme().Accent` 实时推导流光渐变与首字骨架扫光；按 `motion` 模式切换 `silk`（全丝光）/ `minimal`（静态微光）/ `off`（零动效）。
- **AI 一句话配主题**：在 `internal/core` 新增 `ThemeComposer`（复用现有 `core.Engine` 流式/JSON 输出管道），严格校验合法 `#RRGGBB` 十六进制与 WCAG AA 最小文字对比度，自动补齐缺失的 hover/pressed/selection/focus 派生色。

---

## 4. CLI 与 MCP 统一接口草案（受外部集成权限控制）

复用 `Settings › Advanced › External CLI / Agent Integration › Workspace Layout & Language Tuning` 权限开关（或同一 `layout` 扩展能力组）：

### CLI
```bash
myaoi cli theme list [--json]
myaoi cli theme show [--json]
myaoi cli theme set [--mode light|dark|system] [--preset kaki|cerulean|matcha|obsidian|nord|rose|<custom-id>] \
  [--accent "#2E77B8"] [--glass frosted|clear|solid|acrylic|mica] [--frost clear|balanced|dense] \
  [--opacity 0.94] [--radius 4|8|12] [--density compact|standard|roomy] \
  [--font sans|serif|mono|<family>] [--font-size 14|16|18] \
  [--panel-width standard|wide|reading] [--motion silk|minimal|off] [--tray template|color] [--json]
myaoi cli theme draft [--apply] [--save "深夜森林"] [--json] "深夜森林护眼绿，微透毛玻璃，大圆角"
myaoi cli theme delete <custom-id> [--json]
```

### MCP
- **Resource**：`myaoi://theme` — 返回当前生效外观配置、全部内置预置与用户自定义主题列表。
- **Tool**：`myaoi_configure_theme` — 支持按字段局部更新外观参数（预置/主色/毛玻璃/圆角/密度/字体/宽屏/流光动效/托盘样式），或传入 `prompt` 触发 AI 主题工坊草拟并可选应用/保存。
