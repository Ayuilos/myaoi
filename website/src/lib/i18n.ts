import type { DownloadTargetId } from "./downloads"
import { RELEASE_TAG, SHOWCASE_TAG } from "./downloads"
import type { DesktopOs } from "./platform"
import { shortcutsForOs } from "./platform"
import type { MaskKind } from "./privacyMask"

export type Locale = "zh" | "en"

export type MobileFeatureId = "select" | "split" | "privacy" | "ocr" | "studio" | "cli"

export interface MobileFeatureItem {
  id: MobileFeatureId
  title: string
  desc: string
}

export interface Copy {
  brandName: string
  navTryPanel: string
  navLangLabel: string
  navThemeLight: string
  navThemeDark: string
  navGithub: string
  navDownloadForOs: (os: DesktopOs) => string
  heroTitle: string
  heroSubtitle: string
  heroCtaForOs: (os: DesktopOs) => string
  heroGithubFallback: string
  heroAppleSiliconMac: string
  heroIntelMac: string
  heroWinX64: string
  heroWinArm: string
  heroLinuxDeb: string
  heroLinuxRpm: string
  heroOtherPlatforms: (os: DesktopOs) => string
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
  footerMac: string
  footerWin: string
  footerLinux: string
  footerGithubFallback: string
  footerMacHelpTrigger: string
  footerMacHelpTitle: string
  footerMacHelpDesc: string
  footerMacHelpStep1: string
  footerMacHelpStep2: string
  footerMacHelpCopy: string
  footerMacHelpClose: string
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
  mobileCopySiteUrl: string
  mobileCopiedSiteUrl: string
  mobileDirectDownload: string
  miffanBadge: string
  miffanTitle: string
  miffanDesc: string
  miffanCta: string
  mobileFeatures: MobileFeatureItem[]
  dlPageTitle: string
  dlFreeNoticeBadge: string
  dlFreeNoticeBody: string
  dlPlatformTabsLabel: string
  dlOsTabLabel: (os: DesktopOs) => string
  dlTargetLabel: (id: DownloadTargetId) => string
  dlManualPrefix: string
  dlManualLink: string
  dlStep1Title: string
  dlStep1Desc: string
  dlStep2Badge: string
  dlStep2Title: string
  dlStep2Desc: string
  dlStep3Title: string
  dlStep3Desc: string
  dlWinStep1Title: string
  dlWinStep1Desc: string
  dlWinStep2Title: string
  dlWinStep2Desc: string
  dlWinStep3Badge: string
  dlWinStep3Title: string
  dlWinStep3Desc: string
  dlLinuxStep1Title: string
  dlLinuxStep1Desc: string
  dlLinuxScriptNote: string
  dlLinuxCopyScript: string
  dlLinuxStep2Badge: string
  dlLinuxStep2Title: string
  dlLinuxStep2Desc: string
  dlLinuxStep3Title: string
  dlLinuxStep3Desc: string
  dlBackHome: string
  bentoSizeTitle: string
  bentoSizeDesc: string
  bentoAiTitle: string
  bentoAiDesc: string
  bentoReplaceTitle: string
  bentoReplaceDesc: string
  bentoReplaceKeyLabel: string
  bentoReplaceAfter: string
  bentoFlowOcr: string
  bentoFlowTranslate: string
  bentoFlowPoints: string
  bentoFlowPolish: string
  bentoFlowNote: string
  bentoPrivacyDemoNote: string
  footerTagline: string
  navChapTry: string
  navChapStudio: string
  navChapPipelines: string
  navChapOcr: string
  navChapPrivacy: string
  navChapPrivacyAndCli: string
  navChapAgents: string
  navOverview: string
  navDownloadShort: string
  navMiffanMobile: string
  navOpenSource: string
  navAiManual: string
  footerMacSub: string
  footerWinSub: string
  footerLinuxSub: string
  heroEyebrow: string
  heroExploreStudio: string
  studioKicker: string
  studioTitle: string
  studioDesc: string
  studioCtrlPreset: string
  studioCtrlGlass: string
  studioCtrlFont: string
  studioCtrlAI: string
  studioGlassClear: string
  studioGlassFrosted: string
  studioGlassSolid: string
  studioFontSans: string
  studioFontSerif: string
  studioFontMono: string
  studioBgSky: string
  studioBgDarkCode: string
  studioBgPaper: string
  studioAiForest: string
  studioAiEink: string
  studioAiMint: string
  studioSampleLabel: string
  studioSampleText: string
  studioWcagNotice: string
  studioCopyCli: string
  posterFootSummary: string
  colophonKicker: string
  colophonTitle: string
  colophonDesc: string
  filmKicker: string
  filmTitle: string
  filmDesc: string
  filmUnmute: string
  filmMute: string
  filmPause: string
  filmPlay: string
  filmReplay: string
  dlAllPackagesTitle: string
  notFoundBadge: string
  notFoundTitle: string
  notFoundDesc: string
  notFoundDownloadCta: string
  switchLangLinkLabel: string
}

function buildZhCopy(os: DesktopOs): Copy {
  const sc = shortcutsForOs(os)
  return {
  brandName: "Myaoi 喵译",
  navTryPanel: "试用面板",
  navLangLabel: "切换界面语言",
  navThemeLight: "切换到浅色主题",
  navThemeDark: "切换到深色主题",
  navGithub: "访问 GitHub 仓库",
  navDownloadForOs: (os) =>
    os === "windows"
      ? "下载 Windows 版"
      : os === "linux"
        ? "下载 Linux 版"
        : "下载 macOS 版",
  heroTitle: "划词即译，一呼即达。",
  heroSubtitle:
    "轻快顺手的桌面 AI 翻译与截屏助手。随时呼出、原地替换文字，内容直连你自己的 AI，不经过第三方服务器。",
  heroCtaForOs: (os) =>
    os === "windows"
      ? `下载 Windows 版 · ${RELEASE_TAG}`
      : os === "linux"
        ? `下载 Linux 版 · ${RELEASE_TAG}`
        : `下载 macOS 版 · ${RELEASE_TAG}`,
  heroGithubFallback: "GitHub 备用下载",
  heroAppleSiliconMac: "Apple 芯片版",
  heroIntelMac: "Intel 芯片版",
  heroWinX64: "64 位 (x64) 版",
  heroWinArm: "ARM64 版",
  heroLinuxDeb: "DEB / 压缩包",
  heroLinuxRpm: "RPM / 压缩包",
  heroOtherPlatforms: (os) =>
    os === "macos"
      ? "Windows / Linux 版"
      : os === "windows"
        ? "macOS / Linux 版"
        : "macOS / Windows 版",
  heroMeta: "macOS · Windows · Linux 全面支持 · 个人与职场免费使用",
  mobileDesktopNotice: "仅支持桌面端 · macOS / Windows / Linux 全平台支持",
  heroHint: `试试直接划选本页任意文字，或按下 ${sc.panel} 随时唤出面板体验。`,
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
  s1Chip1: `${sc.tabs14} 快速切换`,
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
  s3Title: `按一下 ${sc.ocr}，把整个屏幕定住再框选翻译`,
  s3Desc:
    "视频字幕、网页图片、PDF 图表或选不中的弹窗文字，按下快捷键把画面定格，框选一下就能识别并翻译。",
  s3SpecimenTitle: "不可选中的图片卡片",
  s3SpecimenReady: "试试框选",
  s3TriggerBtn: `体验定格截屏 ${sc.ocr}`,
  s4Title: "翻过的每一条，本地都能随时找回",
  s4Desc:
    `刚才查过什么、哪些隐私被自动藏起来了，都会安静保存在你自己的电脑里。按 ${sc.history} 随时翻看本次页面的体验记录。`,
  s4CardTitle: `本次页面体验记录 (${sc.history})`,
  s4CardMeta: "仅存本机",
  s4MaskedBadge: (n) => `已保护 ${n} 项`,
  s5Title: "不会配？直接问你常用的 AI",
  s5Desc:
    "不用翻冗长的说明书。点一下把使用指南复制给 ChatGPT、Claude 或任意 AI 助手，直接问它怎么设置快捷键、接模型或处理权限。",
  s5CopyLlms: "复制使用指南给 AI",
  s5AdvancedHint: "进阶 · 命令行与 AI 工具接入",
  s5CopyCmd: "复制命令",
  footerBrand: "Crafted by Ayuilos",
  footerLegal: "个人与职场免费使用 · PolyForm Noncommercial 1.0.0 · macOS / Windows / Linux",
  footerMac: "macOS",
  footerWin: "Windows",
  footerLinux: "Linux",
  footerGithubFallback: "GitHub 备用下载",
  footerMacHelpTrigger: "macOS 打不开？",
  footerMacHelpTitle: "macOS 首次打开提示",
  footerMacHelpDesc: "如系统提示「无法验证开发者」或「已损坏」，可用下面任一方式放行：",
  footerMacHelpStep1: "方式一：点下方复制命令，按 ⌘Space 搜「终端」打开后粘贴回车",
  footerMacHelpStep2: "方式二：打开「系统设置 › 隐私与安全性」，拉到底部点「仍要打开」",
  footerMacHelpCopy: "一键复制命令",
  footerMacHelpClose: "知道了",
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
  mobileCopySiteUrl: "复制网址，在电脑打开",
  mobileCopiedSiteUrl: "已复制网址 myaoi.ayuilos.me，发送到电脑浏览器即可打开",
  mobileDirectDownload: `查看全部安装包 (${RELEASE_TAG})`,
  miffanBadge: "Android",
  miffanTitle: "Miffan（米饭）",
  miffanDesc: "手机上的 AI 助手，同样轻快顺手。",
  miffanCta: "去试试",
  mobileFeatures: [
    {
      id: "select",
      title: "划词即译，原地替换",
      desc: `在电脑任意网页或文档选中文字，按 ${sc.panel} 立刻浮出译文；按 ${sc.replace} 直接替换原文，不打断阅读与写作。`,
    },
    {
      id: "split",
      title: "拖一拖排序，一次同时看译文和要点",
      desc: "常用功能自由置顶、拖动排序；长段落自动整理换行，一次操作即可同时查看译文与重点摘要。",
    },
    {
      id: "privacy",
      title: "发给 AI 之前，先在本地把隐私藏起来",
      desc: "账号钥匙只锁在自己电脑里。发送前自动隐藏邮箱、手机号、证件号与密钥，返回时自动还原。",
    },
    {
      id: "ocr",
      title: "定格屏幕框选翻译，记录本地随时找回",
      desc: `视频字幕、图片文字、离线二维码或选不中的界面，按 ${sc.ocr} 定格框选即刻识别翻译；查过的每一条都安静保存在本机。`,
    },
    {
      id: "studio",
      title: "外观工坊：6 套明暗主题与原生液态毛玻璃",
      desc: "内置 6 套 WCAG AA 对比度校验明暗主题，支持清透玻璃、毛玻璃与实底实时切换，还能用一句话让 AI 定制主题。",
    },
    {
      id: "cli",
      title: "轻量原生（<10 MB），支持 CLI、MCP 与自由选模型",
      desc: "纯 Go + MyGo 原生构建，无 Electron 臃肿；直连 OpenAI、Claude、Gemini、DeepSeek、Ollama 与 LM Studio，内置 myaoi cli 与 myaoi mcp 供 AI 工具调用。",
    },
  ],
  dlPageTitle: `正在下载 Myaoi 喵译 · ${RELEASE_TAG}`,
  dlFreeNoticeBadge: "免费与防倒卖声明",
  dlFreeNoticeBody:
    "本软件面向用户永久免费开放下载（唯一官网 myaoi.ayuilos.me），严禁任何第三方收费售卖或付费代装。如果你是花钱购买获得，说明遭遇了违规倒卖，请立即向卖家申请全额退款并投诉。",
  dlPlatformTabsLabel: "选择操作系统",
  dlOsTabLabel: (os) =>
    os === "macos" ? "macOS" : os === "windows" ? "Windows" : "Linux",
  dlTargetLabel: (id) => {
    switch (id) {
      case "mac-arm64":
        return "Apple 芯片 (.dmg)"
      case "mac-amd64":
        return "Intel 芯片 (.dmg)"
      case "win-amd64":
        return "64 位安装包 (.exe)"
      case "win-arm64":
        return "ARM64 安装包 (.exe)"
      case "linux-deb-amd64":
        return "Ubuntu / Debian x64 (.deb)"
      case "linux-deb-arm64":
        return "Ubuntu / Debian ARM64 (.deb)"
      case "linux-rpm-amd64":
        return "Fedora / RHEL x64 (.rpm)"
      case "linux-rpm-arm64":
        return "Fedora / RHEL ARM64 (.rpm)"
      case "linux-tar-amd64":
        return "通用压缩包 x64 (.tar.gz)"
      case "linux-tar-arm64":
        return "通用压缩包 ARM64 (.tar.gz)"
    }
  },
  dlManualPrefix: "如果没有自动开始，",
  dlManualLink: "点此手动下载",
  dlStep1Title: "拖进「应用程序」",
  dlStep1Desc:
    "双击刚下载的 .dmg 安装包，把 Myaoi 拖进右侧的 Applications（应用程序）文件夹即可完成安装。",
  dlStep2Badge: "重要提示",
  dlStep2Title: "首次打开若提示「无法验证开发者」或「已损坏」",
  dlStep2Desc:
    "因为应用暂未做苹果官方公证，macOS 首次打开可能会拦截，用下面任一办法即可立刻放行：",
  dlStep3Title: "首次启动后开启两项权限",
  dlStep3Desc:
    "打开应用后会引导你开启「辅助功能」（用于划词抓取与原地替换）和「屏幕录制」（用于定格截屏翻译），完成后按 ⌥M 随时可用。",
  dlWinStep1Title: "运行安装向导",
  dlWinStep1Desc: "双击刚下载的 .exe 安装文件，按向导提示几秒即可完成安装。",
  dlWinStep2Title: "若弹出「Windows 已保护你的电脑」",
  dlWinStep2Desc:
    "因为独立开源安装包尚未购买商业代码签名，Windows SmartScreen 首次运行可能会提示。点击弹窗左侧的「更多信息」，再点「仍要运行」即可正常安装。",
  dlWinStep3Badge: "快速上手",
  dlWinStep3Title: "全功能就绪（按 Alt+M 呼出）",
  dlWinStep3Desc:
    "支持全局快捷键划词翻译、原地替换、划词悬浮球、全屏定格截屏翻译、本机与 AI 双模式识图以及隐私保护，打开填好模型密钥即可使用。",
  dlLinuxStep1Title: "安装软件包",
  dlLinuxStep1Desc: "下载完成后，在下载目录打开终端运行下面一行命令即可安装或解压：",
  dlLinuxScriptNote: "Arch Linux 或其他发行版（无原生安装包）可直接运行一键安装脚本：",
  dlLinuxCopyScript: "复制安装脚本",
  dlLinuxStep2Badge: "快速上手",
  dlLinuxStep2Title: "全功能就绪（按 Alt+M 呼出）",
  dlLinuxStep2Desc:
    "支持 X11 / Wayland 全局快捷键、全屏定格截屏翻译、多 AI 服务商与隐私保护；安装 tesseract 后还可直接使用本机离线识图。",
  dlLinuxStep3Title: "首次启动接入你的 AI",
  dlLinuxStep3Desc:
    "打开 Myaoi 后按引导填入你的 AI 服务商密钥即可开始使用，隐私保护默认自动开启。",
  dlBackHome: "返回官网首页",
  bentoSizeTitle: "安装包，就这么小。",
  bentoSizeDesc: "没有臃肿框架。下载快，启动更快。",
  bentoAiTitle: "你的 AI，你来选。",
  bentoAiDesc: "自带 API Key 或接本机模型，直连无云端中转。",
  bentoReplaceTitle: "译完，直接替换。",
  bentoReplaceDesc: "从阅读到写作，无需复制粘贴。",
  bentoReplaceKeyLabel: "替换原文",
  bentoReplaceAfter: "已润色",
  bentoFlowOcr: "识别",
  bentoFlowTranslate: "翻译",
  bentoFlowPoints: "提炼",
  bentoFlowPolish: "精修",
  bentoFlowNote: "自由串联 · 多路并行 · 按应用触发",
  bentoPrivacyDemoNote: "发送前自动遮盖，返回即还原",
  footerTagline: "免费使用 · 本地优先 · 零云端中转",
  navChapTry: "体验",
  navChapStudio: "外观工坊",
  navChapPipelines: "流水线",
  navChapOcr: "时停识图",
  navChapPrivacy: "隐私",
  navChapPrivacyAndCli: "隐私与 CLI",
  navChapAgents: "CLI / MCP",
  navOverview: "概览",
  navDownloadShort: "下载",
  navMiffanMobile: "Miffan 移动端",
  navOpenSource: "GitHub",
  navAiManual: "llms.txt",
  footerMacSub: "Apple Silicon 与 Intel · .dmg",
  footerWinSub: "x64 与 ARM64 · 安装包",
  footerLinuxSub: "x64 与 ARM64 · .deb / .rpm / tar.gz",
  heroEyebrow: `Myaoi ${SHOWCASE_TAG} · 单线新标识与液态外观工坊`,
  heroExploreStudio: "探索外观工坊 ›",
  studioKicker: "外观工坊 · 摆脱单一主题色绑定",
  studioTitle: "自由定制你的桌面气息。",
  studioDesc:
    "内置 6 套经过 WCAG AA 对比度校验的明暗双色预置、原生液态毛玻璃与纯色实底实时热切换、书卷衬线与等宽阅读字体；更支持用一句话让 AI 为你配出一整套主题。",
  studioCtrlPreset: "预置主题色板",
  studioCtrlGlass: "窗口材质",
  studioCtrlFont: "阅读字体",
  studioCtrlAI: "AI 主题工坊 · 一句话直配",
  studioGlassClear: "清透液态玻璃",
  studioGlassFrosted: "标准毛玻璃",
  studioGlassSolid: "纯色实底",
  studioFontSans: "无衬线",
  studioFontSerif: "书卷衬线",
  studioFontMono: "等宽代码",
  studioBgSky: "晴空原画底",
  studioBgDarkCode: "深黑代码屏（对比度测试）",
  studioBgPaper: "极简浅白纸",
  studioAiForest: "深夜森林护眼绿 · 衬线",
  studioAiEink: "极简墨水屏 · 实底",
  studioAiMint: "晴空清透玻璃 · 等宽",
  studioSampleLabel: "原文 · Design Systems",
  studioSampleText:
    "好的桌面工具不该强迫用户迁就某一种情绪色。无论是清晨的晴空玻璃、午夜的代码黑屏，还是安静的纸页衬线，界面都应如原生系统般自然融入。",
  studioWcagNotice: "WCAG AA 对比度护航已生效",
  studioCopyCli: "复制命令",
  posterFootSummary: "单线新标 · 液态外观工坊 · CLI/MCP",
  colophonKicker: `${SHOWCASE_TAG} · 全平台正式支持`,
  colophonTitle: "现在就装进你的桌面。",
  colophonDesc:
    "个人与企业日常办公免费使用，自带 Ed25519 签名验证增量更新。零账号强迫，支持 BYOK 与本机 Ollama / LM Studio。",
  filmKicker: "7 秒品牌短片",
  filmTitle: "一呼即达，声画同频。",
  filmDesc: `从 ${sc.panel} 划词双栏秒译、冻屏识字、发送前本地脱敏，到 60fps 灵动语音朗读与 AI 主题工坊。`,
  filmUnmute: "开启声音",
  filmMute: "静音",
  filmPause: "暂停",
  filmPlay: "播放",
  filmReplay: "重播",
  dlAllPackagesTitle: "全部平台与架构安装包直链",
  notFoundBadge: "404",
  notFoundTitle: "页面未找到",
  notFoundDesc: "你访问的地址不存在或已移动。可返回官网首页了解功能，或前往下载页获取安装包。",
  notFoundDownloadCta: "前往下载页",
  switchLangLinkLabel: "English",
  }
}

function buildEnCopy(os: DesktopOs): Copy {
  const sc = shortcutsForOs(os)
  return {
  brandName: "Myaoi",
  navTryPanel: "Try Panel",
  navLangLabel: "Switch website language",
  navThemeLight: "Switch to light theme",
  navThemeDark: "Switch to dark theme",
  navGithub: "Open GitHub repository",
  navDownloadForOs: (os) =>
    os === "windows"
      ? "Download for Windows"
      : os === "linux"
        ? "Download for Linux"
        : "Download for macOS",
  heroTitle: "Select, summon, translated.",
  heroSubtitle:
    "A fast, quiet desktop AI translator and screen reader. Summon it anywhere, replace text in place, and talk straight to your own AI.",
  heroCtaForOs: (os) =>
    os === "windows"
      ? `Download for Windows · ${RELEASE_TAG}`
      : os === "linux"
        ? `Download for Linux · ${RELEASE_TAG}`
        : `Download for macOS · ${RELEASE_TAG}`,
  heroGithubFallback: "GitHub Mirror",
  heroAppleSiliconMac: "Apple Silicon",
  heroIntelMac: "Intel Mac",
  heroWinX64: "64-bit (x64)",
  heroWinArm: "ARM64",
  heroLinuxDeb: "DEB / Tarball",
  heroLinuxRpm: "RPM / Tarball",
  heroOtherPlatforms: (os) =>
    os === "macos"
      ? "Windows / Linux"
      : os === "windows"
        ? "macOS / Linux"
        : "macOS / Windows",
  heroMeta: "Full macOS · Windows · Linux support · Free for personal & work use",
  mobileDesktopNotice: "Desktop only · macOS, Windows & Linux",
  heroHint: `Highlight any text on this page, or press ${sc.panel} anytime to summon the live panel.`,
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
  s1Chip1: `${sc.tabs14} quick switch`,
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
  s3Title: `Press ${sc.ocr} to freeze the screen and translate any image.`,
  s3Desc:
    "Capture video subtitles, images, PDF charts, or unselectable menus. Freeze the screen, drag a box, and read the translation immediately.",
  s3SpecimenTitle: "Unselectable image card",
  s3SpecimenReady: "Try capturing",
  s3TriggerBtn: `Try Freeze Capture ${sc.ocr}`,
  s4Title: "Every lookup stays saved privately on your computer.",
  s4Desc:
    `Revisit past translations and see which private items were protected. Press ${sc.history} to check the live history of actions you tried on this page.`,
  s4CardTitle: `This Session's History (${sc.history})`,
  s4CardMeta: "Local only",
  s4MaskedBadge: (n) => `${n} protected`,
  s5Title: "Need help setting up? Just ask your AI.",
  s5Desc:
    "Skip long manuals. Copy Myaoi's built-in guide to ChatGPT, Claude, or any AI assistant and ask how to set shortcuts, connect models, or fix permissions.",
  s5CopyLlms: "Copy Guide for AI",
  s5AdvancedHint: "Advanced · CLI & AI Tool Integration",
  s5CopyCmd: "Copy command",
  footerBrand: "Crafted by Ayuilos",
  footerLegal: "Free for personal & work use · PolyForm Noncommercial 1.0.0 · macOS / Windows / Linux",
  footerMac: "macOS",
  footerWin: "Windows",
  footerLinux: "Linux",
  footerGithubFallback: "GitHub Mirror",
  footerMacHelpTrigger: "Can't open on macOS?",
  footerMacHelpTitle: "Opening on macOS for the first time",
  footerMacHelpDesc:
    "If macOS warns that the app can't be verified or appears damaged, use either quick fix:",
  footerMacHelpStep1:
    "Option 1: Copy the command below, open Terminal via ⌘Space, paste and press Enter",
  footerMacHelpStep2:
    "Option 2: Open System Settings › Privacy & Security, scroll down and click Open Anyway",
  footerMacHelpCopy: "Copy command",
  footerMacHelpClose: "Done",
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
  mobileCopySiteUrl: "Copy link to open on desktop",
  mobileCopiedSiteUrl: "Copied myaoi.ayuilos.me — open it on your computer",
  mobileDirectDownload: `Browse all downloads (${RELEASE_TAG})`,
  miffanBadge: "Android",
  miffanTitle: "Miffan",
  miffanDesc: "A calm, fast AI workspace for Android.",
  miffanCta: "Try it",
  mobileFeatures: [
    {
      id: "select",
      title: "Select to translate, replace in place",
      desc: `Highlight text anywhere on desktop, press ${sc.panel} for instant translation, and press ${sc.replace} to replace it without breaking focus.`,
    },
    {
      id: "split",
      title: "Drag tabs to reorder, read summaries side by side",
      desc: "Pin your favorite actions to the top bar, clean messy line breaks automatically, and view translation alongside key points.",
    },
    {
      id: "privacy",
      title: "Hide private details locally before sending",
      desc: "Your keys stay locked on your computer. Emails, phones, IDs, and secret keys are swapped for placeholders before reaching AI.",
    },
    {
      id: "ocr",
      title: "Freeze the screen to translate images, keep local history",
      desc: `Press ${sc.ocr} to freeze videos, charts, offline QR codes, or unselectable menus and translate any region; every lookup stays saved privately on your machine.`,
    },
    {
      id: "studio",
      title: "Appearance Studio: 6 paired themes & native Liquid Glass",
      desc: "Switch live between Clear Liquid Glass, Frosted, and Solid surfaces across 6 WCAG AA Light & Dark presets, or describe a custom palette to the AI Theme Studio.",
    },
    {
      id: "cli",
      title: "Tiny native build (<10 MB) with BYOK, CLI & MCP",
      desc: "Built natively in Go + MyGo with zero Electron bloat. Connect directly to OpenAI, Claude, Gemini, DeepSeek, Ollama, or LM Studio, and automate with myaoi cli & myaoi mcp.",
    },
  ],
  dlPageTitle: `Downloading Myaoi · ${RELEASE_TAG}`,
  dlFreeNoticeBadge: "Free Software & Anti-Resale Notice",
  dlFreeNoticeBody:
    "This software is permanently free for users (official website: myaoi.ayuilos.me). Paid resale or paid installation by any third party is strictly prohibited — if you were charged for this app, request a full refund and report the seller immediately.",
  dlPlatformTabsLabel: "Choose operating system",
  dlOsTabLabel: (os) =>
    os === "macos" ? "macOS" : os === "windows" ? "Windows" : "Linux",
  dlTargetLabel: (id) => {
    switch (id) {
      case "mac-arm64":
        return "Apple Silicon (.dmg)"
      case "mac-amd64":
        return "Intel (.dmg)"
      case "win-amd64":
        return "64-bit Installer (.exe)"
      case "win-arm64":
        return "ARM64 Installer (.exe)"
      case "linux-deb-amd64":
        return "Ubuntu / Debian x64 (.deb)"
      case "linux-deb-arm64":
        return "Ubuntu / Debian ARM64 (.deb)"
      case "linux-rpm-amd64":
        return "Fedora / RHEL x64 (.rpm)"
      case "linux-rpm-arm64":
        return "Fedora / RHEL ARM64 (.rpm)"
      case "linux-tar-amd64":
        return "Portable x64 (.tar.gz)"
      case "linux-tar-arm64":
        return "Portable ARM64 (.tar.gz)"
    }
  },
  dlManualPrefix: "Download didn't start? ",
  dlManualLink: "Click to download manually",
  dlStep1Title: "Drag to Applications",
  dlStep1Desc:
    "Open the downloaded .dmg file and drag Myaoi into the Applications folder.",
  dlStep2Badge: "Important",
  dlStep2Title: "If macOS says the app can't be verified or is damaged",
  dlStep2Desc:
    "Myaoi isn't Apple-notarized yet, so macOS may block the first launch. Either quick fix unlocks it:",
  dlStep3Title: "Grant two permissions on first launch",
  dlStep3Desc:
    "Onboarding will guide you through Accessibility (selection & in-place replace) and Screen Recording (freeze capture). Then press ⌥M anywhere.",
  dlWinStep1Title: "Run the installer",
  dlWinStep1Desc:
    "Double-click the downloaded .exe installer and follow the quick setup wizard.",
  dlWinStep2Title: "If Windows SmartScreen warns you",
  dlWinStep2Desc:
    "Because this open-source build isn't signed with a commercial certificate yet, click \"More info\" on the blue dialog, then click \"Run anyway\".",
  dlWinStep3Badge: "Ready to go",
  dlWinStep3Title: "All features ready (press Alt+M)",
  dlWinStep3Desc:
    "Selection translation, in-place replace, floating trigger, freeze-screen OCR capture, offline Windows & AI recognition, and local privacy protection all work out of the box.",
  dlLinuxStep1Title: "Install the package",
  dlLinuxStep1Desc:
    "Open a terminal in your Downloads folder and run this command:",
  dlLinuxScriptNote:
    "On Arch Linux or other distros without native packages, run the one-line installer:",
  dlLinuxCopyScript: "Copy script",
  dlLinuxStep2Badge: "Ready to go",
  dlLinuxStep2Title: "All features ready (press Alt+M)",
  dlLinuxStep2Desc:
    "X11 & Wayland global shortcuts, freeze-screen OCR capture, custom actions, and local privacy protection are ready. Install tesseract if you also want offline local OCR.",
  dlLinuxStep3Title: "Connect your AI on first launch",
  dlLinuxStep3Desc:
    "Follow the quick first-run setup to add your AI provider key — local privacy protection is enabled by default.",
  dlBackHome: "Back to home",
  bentoSizeTitle: "Tiny native build.",
  bentoSizeDesc: "No Electron bloat. Fast download, instant launch.",
  bentoAiTitle: "Your AI, your choice.",
  bentoAiDesc: "Bring your own API key or local runtime — direct, zero relay.",
  bentoReplaceTitle: "Replace in place.",
  bentoReplaceDesc: "From reading to writing, no copy-paste detour.",
  bentoReplaceKeyLabel: "Replace",
  bentoReplaceAfter: "Polished",
  bentoFlowOcr: "Capture",
  bentoFlowTranslate: "Translate",
  bentoFlowPoints: "Key Points",
  bentoFlowPolish: "Polish",
  bentoFlowNote: "Chainable · Parallel · App-aware",
  bentoPrivacyDemoNote: "Masked before send, restored on return",
  footerTagline: "Free · Local-first · Zero cloud relay",
  navChapTry: "Playground",
  navChapStudio: "Themes & Glass",
  navChapPipelines: "Pipelines",
  navChapOcr: "Freeze OCR",
  navChapPrivacy: "Privacy",
  navChapPrivacyAndCli: "Privacy & CLI",
  navChapAgents: "CLI / MCP",
  navOverview: "Overview",
  navDownloadShort: "Download",
  navMiffanMobile: "Miffan Mobile",
  navOpenSource: "GitHub",
  navAiManual: "llms.txt",
  footerMacSub: "Apple Silicon & Intel · .dmg",
  footerWinSub: "x64 & ARM64 · Installer",
  footerLinuxSub: "x64 & ARM64 · .deb / .rpm / tar.gz",
  heroEyebrow: `Myaoi ${SHOWCASE_TAG} · Monoline Identity & Liquid Glass Studio`,
  heroExploreStudio: "Explore Theme Studio ›",
  studioKicker: "Theme Studio · Unbound from a single brand color",
  studioTitle: "Your desktop. Your atmosphere.",
  studioDesc:
    "6 WCAG AA paired Light & Dark presets, live native Liquid Glass / Frosted / Solid backdrops, Serif and Monospace reading fonts, and an AI Theme Studio that composes full palettes from plain language.",
  studioCtrlPreset: "Paired Theme Presets",
  studioCtrlGlass: "Window Material",
  studioCtrlFont: "Reading Font",
  studioCtrlAI: "AI Theme Studio · 1-Click Moods",
  studioGlassClear: "Clear Glass",
  studioGlassFrosted: "Frosted",
  studioGlassSolid: "Solid",
  studioFontSans: "Sans",
  studioFontSerif: "Serif",
  studioFontMono: "Mono",
  studioBgSky: "Cerulean Sky",
  studioBgDarkCode: "Dark Code (Contrast Check)",
  studioBgPaper: "Clean Paper",
  studioAiForest: "Night Forest · Serif",
  studioAiEink: "E-Ink Paper · Solid",
  studioAiMint: "Clear Sky Glass · Mono",
  studioSampleLabel: "Source · Design Systems",
  studioSampleText:
    "Great desktop tools never force one mood color on every workspace. From airy morning glass to midnight code screens and quiet serif paper, Myaoi adapts natively.",
  studioWcagNotice: "WCAG AA contrast guard active",
  studioCopyCli: "Copy CLI",
  posterFootSummary: "Monoline Mark · Liquid Glass · CLI/MCP",
  colophonKicker: `${SHOWCASE_TAG} · macOS, Windows & Linux`,
  colophonTitle: "Ready on your desktop.",
  colophonDesc:
    "Free for personal and workplace use with Ed25519-signed delta updates. Zero account lock-in — bring your own API key or local Ollama / LM Studio runtime.",
  filmKicker: "7-Second Brand Film",
  filmTitle: "One shortcut. Every workflow in motion.",
  filmDesc: `From ${sc.panel} parallel translation, frozen-screen OCR, and local pre-send masking to 60fps AI speech readout and AI Theme Studio.`,
  filmUnmute: "Sound On",
  filmMute: "Mute",
  filmPause: "Pause",
  filmPlay: "Play",
  filmReplay: "Replay",
  dlAllPackagesTitle: "All platform & architecture direct installers",
  notFoundBadge: "404",
  notFoundTitle: "Page not found",
  notFoundDesc:
    "The address you visited doesn't exist or has moved. Return to the overview or browse all desktop installers.",
  notFoundDownloadCta: "Go to Downloads",
  switchLangLinkLabel: "简体中文",
  }
}

const COPY_CACHE: Record<Locale, Record<DesktopOs, Copy>> = {
  zh: {
    macos: buildZhCopy("macos"),
    windows: buildZhCopy("windows"),
    linux: buildZhCopy("linux"),
  },
  en: {
    macos: buildEnCopy("macos"),
    windows: buildEnCopy("windows"),
    linux: buildEnCopy("linux"),
  },
}

export function getCopy(locale: Locale, os: DesktopOs = "macos"): Copy {
  return COPY_CACHE[locale]?.[os] ?? COPY_CACHE.zh.macos
}

export const COPY: Record<Locale, Copy> = {
  zh: COPY_CACHE.zh.macos,
  en: COPY_CACHE.en.macos,
}
