import llmsTxtRaw from "../../../llms.txt?raw"
import type { DesktopOs } from "./platform"
import { shortcutsForOs } from "./platform"

export type SlotId = "translate" | "parallel" | "rewrite" | "ocr"

export interface SpecimenSentence {
  id: string
  en: string
  zh: string
  rewrite: string
  points: string[]
}

export function heroSentencesForOs(os: DesktopOs): SpecimenSentence[] {
  const sc = shortcutsForOs(os)
  return [
    {
      id: "s1",
      en: "A good reading tool should stay invisible until the moment you pause on an unfamiliar phrase.",
      zh: "好的阅读工具平时应该悄无声息，只在你停在某个陌生词句时立刻出现。",
      rewrite: "称手的阅读工具平时不打扰你，只在遇到生词长句时随叫随到。",
      points: ["平时不打扰阅读专注度", "遇到陌生表达时随叫随到"],
    },
    {
      id: "s2",
      en: "Instead of copying text into a browser tab and losing your place, a single shortcut brings the answer right where you are reading.",
      zh: "不必反复复制到浏览器标签页里打断思路，按一下快捷键，译文就会直接浮现在眼前。",
      rewrite: "无需切去浏览器来回复制粘贴，一个快捷键就能在当前位置看懂原文。",
      points: ["省去切换窗口和复制粘贴", "译文直接浮现，不丢失阅读位置"],
    },
    {
      id: "s3",
      en: "When your notes stay on your own computer and private details are hidden before sending, you can translate work emails and drafts with peace of mind.",
      zh: "当记录都留在自己电脑上，敏感信息也在发送前自动藏好，你就能放心地翻译工作邮件与草稿。",
      rewrite: "记录全留本机、隐私发前自动藏好，工作邮件和日常草稿都能安心翻译。",
      points: ["翻译记录只保存在自己电脑里", "邮箱、手机号、密钥发前自动藏起", "结果返回后自动还原，阅读不受影响"],
    },
    {
      id: "s4",
      en: `Press ${sc.replaceSpokenEn} to replace the selected sentence in place, then carry on writing without touching the mouse.`,
      zh: `按下 ${sc.replaceSpokenZh}就能直接替换原句，双手不用离开键盘就能继续往下写。`,
      rewrite: `按 ${sc.replace} 原地替换选中的文字，全程不碰鼠标即可继续写作。`,
      points: [`${sc.replace} 一键原地替换回原应用`, "全程键盘操作，写作思路不中断"],
    },
  ]
}

export const HERO_SENTENCES: SpecimenSentence[] = heroSentencesForOs("macos")

export const DEFAULT_PRIVACY_SAMPLE =
  "请帮我把这封客户沟通邮件翻译成英文：联系负责人 alice@corp.com 或致电 138-0013-8000，公司内网地址为 10.24.18.92，临时访问密钥请使用 sk-proj-abc1234567890XYZ。"

export const OCR_SPECIMEN_TEXT =
  "KYOTO AUTUMN NOTE\n09:00 · Philosopher's Path — quiet canal walk\n12:30 · Nanzen-ji Garden — red maple courtyard\n18:00 · Kamogawa Riverside — dinner reservation\nTip: Please carry cash for temple admission."

export const OCR_SPECIMEN_TRANSLATION =
  "京都秋日行程便签\n09:00 · 哲学之道 — 安静的运河畔散步\n12:30 · 南禅寺庭园 — 红枫庭院\n18:00 · 鸭川河畔 — 晚餐预约\n提示：寺庙门票请准备现金。"

export const CLI_SNIPPET = `$ myaoi cli theme draft --apply "深夜森林护眼绿，书卷衬线"
$ myaoi cli translate --to "简体中文" < spec.md
$ myaoi cli flow run builtin.parallel_summary --stream`

export const MCP_SNIPPET = `{
  "mcpServers": {
    "myaoi": { "command": "myaoi", "args": ["mcp"] }
  }
}`

export const XATTR_CMD = "xattr -cr /Applications/Myaoi.app"

export const GITHUB_URL = "https://github.com/ayuilos/myaoi"
export const LICENSE_URL = "https://github.com/ayuilos/myaoi/blob/main/LICENSE"

export const LLMS_TXT = llmsTxtRaw

export function resolveDemoOutput(
  source: string,
  slot: SlotId,
  os: DesktopOs = "macos"
): {
  primary: string
  points: string[]
} {
  const sc = shortcutsForOs(os)
  const sentences = heroSentencesForOs(os)
  const trimmed = source.trim()
  const matched = sentences.find(
    (s) =>
      trimmed.includes(s.en.slice(0, 28)) ||
      s.en.includes(trimmed) ||
      (s.id === "s4" && trimmed.includes("to replace the selected sentence in place"))
  )
  if (matched) {
    if (slot === "rewrite") {
      return { primary: matched.rewrite, points: matched.points }
    }
    return { primary: matched.zh, points: matched.points }
  }

  if (trimmed === OCR_SPECIMEN_TEXT || trimmed.includes("KYOTO AUTUMN NOTE")) {
    return {
      primary: OCR_SPECIMEN_TRANSLATION,
      points: [
        "早上 9:00 哲学之道散步",
        "中午 12:30 南禅寺看红枫，晚上 18:00 鸭川晚餐",
        "提醒：寺庙门票需要准备现金",
      ],
    }
  }

  if (!trimmed) {
    return {
      primary: "在上方输入或划选任意文字，就能实时体验翻译、润色与双栏要点效果。",
      points: [`按 ${sc.panel} 随时唤出面板`, `按 ${sc.tabs14} 快速切换功能`],
    }
  }

  if (slot === "rewrite") {
    return {
      primary: `【润色预览】${trimmed.replace(/\s+/g, " ")}`,
      points: ["已保留原意并让表达更流畅自然", `在桌面端按 ${sc.replace} 可直接替换原文`],
    }
  }

  return {
    primary: `【实时预览】已获取「${trimmed.slice(0, 48)}${trimmed.length > 48 ? "…" : ""}」——在 Myaoi 桌面端会直连你配置的 AI 流式输出译文，并在发送前自动隐藏隐私信息。`,
    points: [
      "发送前在本地自动隐藏邮箱、手机号与密钥",
      "直连你自己的 AI，不经过第三方服务器",
      `按 ${sc.replace} 可直接替换原应用里的选中文字`,
    ],
  }
}
