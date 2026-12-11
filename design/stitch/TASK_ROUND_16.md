# 喵译（Myaoi）Stitch Round 16 — 首启引导 Step 3「选择智能引擎」重设计

- **Stitch Project ID**: `17455114290053787054`（沿用 Round 15）
- **设计系统**: `Miffan Translator Light` + `Miffan Translator Dark`
- **背景**: Round 15 实现了 Apple Setup Assistant 风格的 5 步引导，用户随后给出 4 条具体反馈：
  1. 只有第一屏（欢迎）显示品牌 / hero 图标，后续屏幕只留标题文字；
  2. 从 Step 3 起内容没有垂直居中；
  3. Step 4 看上去像最后一步（只有 4 个进度点），其实后面还有 Step 5；
  4. Step 3 同时包含「服务商选择」与「模型选择」，现有 UI/UX 不好，需要认真设计原型。

## 本轮设计稿一览

| 编号 | 文件名 | 定位 | 结论 |
|---|---|---|---|
| 28a | `28a-onboarding-step3-intelligence-vertical-progressive` | 纵向渐进披露：① 选服务商 → ② 连接并选模型（一张卡） | **采用（基础方向）** |
| 28b | `28b-onboarding-step3-intelligence-two-column` | 左右双栏 | 未采用（备选） |
| 28c | `28c-onboarding-step3-intelligence-model-first` | 模型优先 | 未采用（备选） |
| 28d | `28d-onboarding-step3-intelligence-oauth-unconnected` | WorkBuddy / OpenRouter 浏览器登录（未连接） | **采用** |
| 28e | `28e-onboarding-step3-intelligence-api-key` | 直连服务商 API Key | **采用** |

## 对 Stitch 稿的产品化调整

- **保留真实的地区分组**：Stitch 稿简化成 3 个服务商；实现保留 中国大陆（WorkBuddy / DeepSeek / 通义千问）、海外（OpenRouter / OpenAI / Anthropic / Gemini）、自定义（Magpie / OpenAI 兼容）。每次只显示一个地区的卡片，地区切换收进「其他模型 / 高级选项」；卡片等宽铺满 540pt，2/3/4 张都与下方卡片左右齐平。
- **不做假的模型预览卡**：WorkBuddy 未登录时不模仿 Stitch 里的占位模型，只显示安静的「登录后可调整具体模型」；登录后再把真实模型渲染成卡片。拉取中显示「正在获取模型…」，不闪现裸输入框。
- **连接行随服务商变化**：WorkBuddy / OpenRouter 浏览器登录；直连服务商 API Key（输入 ≥20 字符后约 0.7s 自动拉取模型，自动拉取失败保持静默）；Magpie / 自定义为接口地址，检测到本机网关时顶部横幅一键接入并带入其模型。
- **模型卡**：最多 3 张（推荐模型在前，其后为已获取模型），标题美化（`deepseek-v4.1-flash` → `DeepSeek V4.1 Flash`，`claude-opus-5-5` → `Claude Opus 5.5`），无障碍标签仍是原始模型 ID；选中卡带对勾，边框加粗时内边距减 1pt 以免跳动。
- **进度点**：每个可见屏幕一个点（macOS 5 点，Windows/Linux 4 点），Shortcuts 与 Ready 不再共用一点。
- **品牌图标**：仅欢迎屏保留吉祥物；权限 / 智能引擎 / 快捷键 / 完成屏只有标题与说明。
- **垂直居中**：每屏主体放在 `ScrollView(Align/Justify Center)` 中——内容放得下时按真实视口精确居中且不出现滚动条，展开高级选项后内容从顶部开始滚动，顶部不被裁切（不再使用写死的 `MinHeight`）。

## 验证

- 隔离 e2e 构建（`MYAOI_DATA` 隔离目录）在浅色 / 深色模式下逐屏截图检查：欢迎、权限、智能引擎（全球 / 中国大陆 WorkBuddy 未登录 / DeepSeek / Magpie 一键接入 / 自定义 / 高级展开）、快捷键、完成。
- 无头测试覆盖：网关与 models.dev 提供商点击后状态不被重置、API Key 防抖自动拉取边界（短 Key、快速输入、OAuth 已拉取、离开步骤、返回步骤、静默失败、切换服务商）、居中与溢出滚动、WorkBuddy 登录后模型出卡。

## 后续迭代（实测反馈）

- **服务商分组切换外置**：`中国大陆 / 海外 / 本地 · 自定义` 小标签放在「1. 选择服务商」同一行右侧，重开引导时不再被锁在已配置服务商所在的分组里；高级选项里不再重复放地区切换。
- **本地 AI 一级接入**：「本地 / 自定义」分组为 Ollama（支持 `OLLAMA_HOST`）、LM Studio、Magpie、OpenAI 兼容（llama.cpp / vLLM / MLX 等）四张卡，免填 Key；正在运行的本地服务在卡片上显示绿色「运行中」，选中即带出已发现的模型（不会默认选中 embedding 模型）。已保存为服务商或刚连接过的本地服务不再重复弹「一键接入」横幅。
- **动态语言包**：欢迎页的界面语言列表包含之后由 AI 生成的语言（如日语），重开引导不再把语言重置为系统语言。
- **配好 AI 后询问是否翻译界面**：系统语言不是内置语言（例如日语）且尚无语言包时，保存智能引擎后弹出一屏询问，可立即翻译（完成后实时切换）、后台继续或暂时保持当前语言。
