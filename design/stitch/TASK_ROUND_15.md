# 喵译（Myaoi）Stitch Round 15 — Apple Setup Assistant 级首次启动引导

- **Stitch Project ID**: `17455114290053787054`
- **设计系统**: `Miffan Translator Light` (`assets/11455389204791396451`) + `Miffan Translator Dark` (`assets/14179132317376594880`)
- **产品目标**:
  1. 把 Round 9 的「功能完备但像设置表单」的 5 步向导，升级为接近 macOS/iOS 开机设置助理的高级、克制、沉浸式首启体验；
  2. 窗口骨架改为 `720×620` 的无复杂标题栏/无浏览器感单一舞台，内部使用暖纸白 ↔ 浅陶土或暖木炭深色渐变，而不是纯白表单卡片；
  3. 用居中大标题、短副标题、细线图标/吉祥物、4 个极小进度点替代拥挤的文字 Stepper；
  4. 每屏只聚焦一件事：欢迎与外观、隐私权限、连接 AI、快捷键与偏好、首次试译完成仪式；
  5. 高级选项全部渐进披露，不在首屏默认展示 API Key 表单、地区分段、长列表或 dense settings rows；
  6. 深色模式不是简单反色，而是暖木炭渐变 + 陶土 ambient glow 的独立视觉。

## 本轮设计稿一览

| 编号 | 文件名 | 界面定位 | 核心要点 |
|---|---|---|---|
| 27a | `27a-onboarding-step1-hello-light` | **Step 1：欢迎 / 语言与外观（浅色）** | 细线书猫、「你好，喵译」、4 点进度、语言胶囊 + 三个可视化外观卡（跟随系统选中）、无硬分割 footer |
| 27b | `27b-onboarding-step2-privacy-light` | **Step 2：隐私与权限** | Apple Data & Privacy 风格隐私盾、两条权限状态行（辅助功能必需 / 屏幕录制可选）、实时状态一句话 |
| 27c | `27c-onboarding-step3-intelligence-light` | **Step 3：连接 AI** | 三个服务选择卡（WorkBuddy 推荐 / OpenRouter / 本地自定义）、连接成功状态与模型胶囊、「更多服务商与高级选项」渐进披露 |
| 27d | `27d-onboarding-step4-shortcuts-light` | **Step 4：快捷键与偏好** | 实体键帽视觉、两行大快捷键状态、底部仅保留目标语言 / 划词悬浮猫 / 开机自启三项轻偏好 |
| 27e | `27e-onboarding-step5-ready-light` | **Step 5：准备好了 / 首次试译** | 成功 halo 吉祥物、悬浮迷你翻译面板（英文源文 → 中文流式结果）、配置摘要胶囊、「开始使用喵译」完成按钮 |
| 27f | `27f-onboarding-step1-hello-dark` | **Step 1 深色模式对照** | 深暖木炭渐变、陶土 ambient glow、深色玻璃控件，验证外观切换应有的真实深色质感 |

## 实现注解（给后续编码）

- **窗口**: 建议 `720×620`，macOS 使用 hidden/inset titlebar 或 frameless 视觉，顶部留白区域可拖拽窗口；不要恢复 Round 9 的文字步骤条。
- **背景**: 用线性渐变/径向 glow 实现，浅色约 `#FAF8F5 → #F4E7DE`，深色约 `#171513 → #241C18`；不要纯白背景。
- **导航**: 顶部只放极轻返回/跳过；底部无分割线，左次级动作、右 pill 主按钮。进度点位置可在 hero 副标题下方或顶部中心，但必须统一。
- **动效**: 步骤切换使用 160–220ms fade + slight rise（例如 Enter opacity 0 + translateY 8），不要复杂花哨动画；控件 hover/press 用 90–140ms 颜色/阴影过渡。
- **内容策略**: 默认屏只承载决定路径所需的最少控件；API Key、Base URL、models.dev 目录、本地网关发现等都收纳到「更多服务商与高级选项」或选中对应服务商后的 contextual section。
- **品牌**: Stitch 中的猫是细线概念稿；实现时优先使用真实 Myaoi mascot bitmap/SVG，外加柔和 halo，不要把 mascot 放进翻译结果内容区。
- **可访问性**: 进度点只做视觉辅助，窗口仍需可读 step title；所有色态必须有文本等价（已授权 / 可用 / 已连接）。
- **跨平台**: 非 macOS 仍隐藏权限屏，因此视觉进度保持 4 点但第 2 点跳过；不要在 Windows/Linux 显示不可用的系统权限文案。
