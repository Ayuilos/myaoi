import type { MaskKind } from "./privacyMask"

export type Locale = "zh" | "en"

export interface Copy {
  brandName: string
  navTryPanel: string
  navLangLabel: string
  navThemeLight: string
  navThemeDark: string
  navGithub: string
  navDownload: string
  heroTitle: string
  heroSubtitle: string
  heroCta: string
  heroChannelNote: string
  heroGithubFallback: string
  heroIntelMac: string
  heroMeta: string
  mobileDesktopNotice: string
  heroHint: string
  docTitle: string
  docTapHint: string
  spotlightBadge: string
  floatingTriggerLabel: string
  spotlightTitle: string
  spotlightCopyResult: string
  spotlightReplaceInPage: string
  spotlightRestoreInPage: string
  spotlightClose: string
  spotlightInputLabel: string
  spotlightInputPlaceholder: string
  tabTranslate: string
  tabParallel: string
  tabRewrite: string
  tabOcr: string
  s1Title: string
  s1Desc: string
  s1Chip1: string
  s1Chip2: string
  s1MoveLeft: string
  s1MoveRight: string
  s1Step1: string
  s1Step2: string
  s1Step3: string
  s1ViewSplit: string
  s1ViewTabs: string
  s1BranchA: string
  s1BranchB: string
  s2Title: string
  s2Desc: string
  s2TabMasked: string
  s2TabRestored: string
  s2MaskedChip: (n: number) => string
  s2TooltipPrefix: string
  s2Allow: string
  s2ReMask: string
  s2SecretLocked: string
  s2EditSample: string
  s2DoneEditing: string
  s2EditorLabel: string
  s2ResetSample: string
  kindLabel: (kind: MaskKind) => string
  s3Title: string
  s3Desc: string
  s3SpecimenTitle: string
  s3SpecimenReady: string
  s3TriggerBtn: string
  s4Title: string
  s4Desc: string
  s4CardTitle: string
  s4CardMeta: string
  s4MaskedBadge: (n: number) => string
  s5Title: string
  s5Desc: string
  s5CopyLlms: string
  s5AdvancedHint: string
  s5CopyCmd: string
  footerBrand: string
  footerLegal: string
  footerMacArm: string
  footerMacIntel: string
  footerGithubFallback: string
  footerCopyXattr: string
  freezeModeTranslate: string
  freezeModeExtract: string
  freezeHints: string
  freezeReselect: string
  freezeCancel: string
  freezeConfirmTranslate: string
  freezeConfirmExtract: string
  toastCopiedLlms: string
  toastCopiedResult: string
  toastCopiedCmd: string
  toastCopiedXattr: string
  toastReplaced: string
  toastRestored: string
  toastOcrDone: string
}

const zh: Copy = {
  brandName: "Myaoi 喵译",
  navTryPanel: "试用面板",
  navLangLabel: "切换界面语言",
  navThemeLight: "切换到浅色主题",
  navThemeDark: "切换到深色主题",
  navGithub: "访问 GitHub 仓库",
  navDownload: "下载 macOS 版",
  heroTitle: "划词即译，一呼即达。",
  heroSubtitle:
    "轻快顺手的桌面 AI 翻译与截屏助手。随时呼出、原地替换文字，内容直连你自己的 AI，不经过第三方服务器。",
  heroCta: "下载 macOS 版 · v0.2.4",
  heroChannelNote: "默认 Cloudflare 加速下载",
  heroGithubFallback: "GitHub 备用下载",
  heroIntelMac: "Intel 芯片版",
  heroMeta: "macOS 正式支持 · Windows / Linux 预览 · 个人与职场免费使用",
  mobileDesktopNotice: "仅支持桌面端 · macOS 正式版 / Win & Linux 预览",
  heroHint: "试试直接划选本页任意文字，或按下 ⌥M 随时唤出面板体验。",
  docTitle: "阅读试样",
  docTapHint: "划词或点击句子",
  spotlightBadge: "英 → 中",
  floatingTriggerLabel: "用喵译翻译所选文字",
  spotlightTitle: "Myaoi 聚焦面板",
  spotlightCopyResult: "复制译文",
  spotlightReplaceInPage: "原地替换网页文字",
  spotlightRestoreInPage: "恢复英文原文",
  spotlightClose: "关闭面板",
  spotlightInputLabel: "输入或粘贴任意文本",
  spotlightInputPlaceholder: "输入英文或中文文本，实时体验翻译与改写效果…",
  tabTranslate: "翻译",
  tabParallel: "译文 // 要点",
  tabRewrite: "润色",
  tabOcr: "截图识别",
  s1Title: "拖一拖调整顺序，一次同时看译文和要点",
  s1Desc:
    "把最常用的功能固定在顶部并随意拖动排序；长段落自动整理换行，一次操作就能同时得到译文和重点摘要，还能一键切换并排或标签查看。",
  s1Chip1: "⌘1–4 快速切换",
  s1Chip2: "自由组合常用操作",
  s1MoveLeft: "左移当前功能区",
  s1MoveRight: "右移当前功能区",
  s1Step1: "整理段落 ✓",
  s1Step2: "核对常用词 ✓",
  s1Step3: "同步生成",
  s1ViewSplit: "并排查看",
  s1ViewTabs: "标签查看",
  s1BranchA: "中文译文",
  s1BranchB: "核心要点",
  s2Title: "发给 AI 之前，先在本地把隐私藏起来",
  s2Desc:
    "你的账号钥匙只锁在自己电脑里。每次翻译前，会自动把邮箱、手机号、证件号、密码和密钥替换成代号再发送，结果回来后自动还原，不让隐私外泄。",
  s2TabMasked: "发给 AI 的内容",
  s2TabRestored: "你看到的还原结果",
  s2MaskedChip: (n) => `已自动保护 ${n} 项`,
  s2TooltipPrefix: "发送给 AI 时已替换为",
  s2Allow: "放行",
  s2ReMask: "恢复保护",
  s2SecretLocked: "密钥不可放行",
  s2EditSample: "编辑试样文字",
  s2DoneEditing: "完成编辑",
  s2EditorLabel: "隐私保护试样文本（可输入任意邮箱、手机号、内网地址或密钥测试）",
  s2ResetSample: "重置试样",
  kindLabel: (kind) => {
    switch (kind) {
      case "EMAIL":
        return "邮箱"
      case "PHONE":
        return "手机号"
      case "IP":
        return "内网地址"
      case "API_KEY":
        return "密钥"
      case "PASSWORD":
        return "密码"
      case "ID_CARD":
        return "身份证"
      case "BANK_CARD":
        return "银行卡"
    }
  },
  s3Title: "按一下 ⌥⇧M，把整个屏幕定住再框选翻译",
  s3Desc:
    "视频字幕、网页图片、PDF 图表或选不中的弹窗文字，按下快捷键把画面定格，框选一下就能识别并翻译。",
  s3SpecimenTitle: "不可选中的图片卡片",
  s3SpecimenReady: "试试框选",
  s3TriggerBtn: "体验定格截屏 ⌥⇧M",
  s4Title: "翻过的每一条，本地都能随时找回",
  s4Desc:
    "刚才查过什么、哪些隐私被自动藏起来了，都会安静保存在你自己的电脑里。按 ⌘Y 随时翻看本次页面的体验记录。",
  s4CardTitle: "本次页面体验记录 (⌘Y)",
  s4CardMeta: "仅存本机",
  s4MaskedBadge: (n) => `已保护 ${n} 项`,
  s5Title: "不会配？直接问你常用的 AI",
  s5Desc:
    "不用翻冗长的说明书。点一下把使用指南复制给 ChatGPT、Claude 或任意 AI 助手，直接问它怎么设置快捷键、接模型或处理权限。",
  s5CopyLlms: "复制使用指南给 AI",
  s5AdvancedHint: "进阶 · 命令行与 AI 工具接入",
  s5CopyCmd: "复制命令",
  footerBrand: "Myaoi by Miffan",
  footerLegal: "个人与职场免费使用 · PolyForm Noncommercial 1.0.0 · Windows / Linux 预览版",
  footerMacArm: "macOS Apple 芯片（Cloudflare）",
  footerMacIntel: "macOS Intel（Cloudflare）",
  footerGithubFallback: "GitHub 备用下载",
  footerCopyXattr: "复制 macOS 首次打开解锁命令",
  freezeModeTranslate: "截屏并翻译",
  freezeModeExtract: "只提取文字",
  freezeHints: "方向键微调 · Shift 10px · Esc 退出",
  freezeReselect: "重置框选",
  freezeCancel: "取消",
  freezeConfirmTranslate: "识别并翻译",
  freezeConfirmExtract: "提取文字",
  toastCopiedLlms: "已复制使用指南，直接粘贴给你的 AI 助手即可提问",
  toastCopiedResult: "已复制译文到剪贴板",
  toastCopiedCmd: "已复制命令到剪贴板",
  toastCopiedXattr: "已复制首次打开解锁命令",
  toastReplaced: "已原地替换网页中的选中句子",
  toastRestored: "已恢复英文原文",
  toastOcrDone: "定格截屏识别完成，已在面板中打开",
}

const en: Copy = {
  brandName: "Myaoi",
  navTryPanel: "Try Panel",
  navLangLabel: "Switch website language",
  navThemeLight: "Switch to light theme",
  navThemeDark: "Switch to dark theme",
  navGithub: "Open GitHub repository",
  navDownload: "Download for macOS",
  heroTitle: "Select, summon, translated.",
  heroSubtitle:
    "A fast, quiet desktop AI translator and screen reader. Summon it anywhere, replace text in place, and talk straight to your own AI.",
  heroCta: "Download for macOS · v0.2.4",
  heroChannelNote: "Fast download via Cloudflare",
  heroGithubFallback: "GitHub Mirror",
  heroIntelMac: "Intel Mac",
  heroMeta: "Full macOS support · Windows / Linux preview · Free for personal & work use",
  mobileDesktopNotice: "Desktop only · macOS release / Win & Linux preview",
  heroHint: "Highlight any text on this page, or press ⌥M anytime to summon the live panel.",
  docTitle: "Reading Sample",
  docTapHint: "Select or click a sentence",
  spotlightBadge: "EN → ZH",
  floatingTriggerLabel: "Translate selection with Myaoi",
  spotlightTitle: "Myaoi Spotlight Panel",
  spotlightCopyResult: "Copy translation",
  spotlightReplaceInPage: "Replace in page",
  spotlightRestoreInPage: "Restore original",
  spotlightClose: "Close panel",
  spotlightInputLabel: "Type or paste text to translate",
  spotlightInputPlaceholder: "Type any sentence to preview live translation or polish…",
  tabTranslate: "Translate",
  tabParallel: "Translate // Points",
  tabRewrite: "Polish",
  tabOcr: "Screen OCR",
  s1Title: "Drag tabs to reorder. See translation and key points together.",
  s1Desc:
    "Pin your favorite actions to the top bar and drag them into order. Clean up messy line breaks automatically and view translations alongside summaries in one step.",
  s1Chip1: "⌘1–4 quick switch",
  s1Chip2: "Custom action bar",
  s1MoveLeft: "Move active tab left",
  s1MoveRight: "Move active tab right",
  s1Step1: "Clean breaks ✓",
  s1Step2: "Check glossary ✓",
  s1Step3: "Generate together",
  s1ViewSplit: "Side by side",
  s1ViewTabs: "Tabs",
  s1BranchA: "Translation",
  s1BranchB: "Key Points",
  s2Title: "Hide private details locally before anything reaches AI.",
  s2Desc:
    "Your keys stay locked on your own computer. Before sending text, Myaoi swaps emails, phone numbers, IDs, passwords, and keys for safe placeholders, then restores them automatically as answers arrive.",
  s2TabMasked: "What AI sees",
  s2TabRestored: "What you read",
  s2MaskedChip: (n) => `Protected ${n} items`,
  s2TooltipPrefix: "Sent to AI as",
  s2Allow: "Allow",
  s2ReMask: "Protect again",
  s2SecretLocked: "Key stays locked",
  s2EditSample: "Edit sample text",
  s2DoneEditing: "Done editing",
  s2EditorLabel: "Privacy sample text (try your own email, phone, address, or key)",
  s2ResetSample: "Reset sample",
  kindLabel: (kind) => {
    switch (kind) {
      case "EMAIL":
        return "Email"
      case "PHONE":
        return "Phone"
      case "IP":
        return "Local IP"
      case "API_KEY":
        return "Secret Key"
      case "PASSWORD":
        return "Password"
      case "ID_CARD":
        return "ID"
      case "BANK_CARD":
        return "Card"
    }
  },
  s3Title: "Press ⌥⇧M to freeze the screen and translate any image.",
  s3Desc:
    "Capture video subtitles, images, PDF charts, or unselectable menus. Freeze the screen, drag a box, and read the translation immediately.",
  s3SpecimenTitle: "Unselectable image card",
  s3SpecimenReady: "Try capturing",
  s3TriggerBtn: "Try Freeze Capture ⌥⇧M",
  s4Title: "Every lookup stays saved privately on your computer.",
  s4Desc:
    "Revisit past translations and see which private items were protected. Press ⌘Y to check the live history of actions you tried on this page.",
  s4CardTitle: "This Session's History (⌘Y)",
  s4CardMeta: "Local only",
  s4MaskedBadge: (n) => `${n} protected`,
  s5Title: "Need help setting up? Just ask your AI.",
  s5Desc:
    "Skip long manuals. Copy Myaoi's built-in guide to ChatGPT, Claude, or any AI assistant and ask how to set shortcuts, connect models, or fix permissions.",
  s5CopyLlms: "Copy Guide for AI",
  s5AdvancedHint: "Advanced · CLI & AI Tool Integration",
  s5CopyCmd: "Copy command",
  footerBrand: "Myaoi by Miffan",
  footerLegal: "Free for personal & work use · PolyForm Noncommercial 1.0.0 · Win / Linux preview",
  footerMacArm: "macOS Apple Silicon (Cloudflare)",
  footerMacIntel: "macOS Intel (Cloudflare)",
  footerGithubFallback: "GitHub Mirror",
  footerCopyXattr: "Copy macOS first-open unlock command",
  freezeModeTranslate: "Capture & Translate",
  freezeModeExtract: "Extract Text Only",
  freezeHints: "Arrows nudge · Shift 10px · Esc exit",
  freezeReselect: "Reset box",
  freezeCancel: "Cancel",
  freezeConfirmTranslate: "Capture & Translate",
  freezeConfirmExtract: "Extract Text",
  toastCopiedLlms: "Copied the guide — paste it directly into your AI assistant",
  toastCopiedResult: "Copied translation to clipboard",
  toastCopiedCmd: "Copied command to clipboard",
  toastCopiedXattr: "Copied macOS unlock command",
  toastReplaced: "Replaced selected sentence directly in page",
  toastRestored: "Restored original English sentence",
  toastOcrDone: "Screen capture complete — opened in panel",
}

export const COPY: Record<Locale, Copy> = { zh, en }
