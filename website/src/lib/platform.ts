export type DesktopOs = "macos" | "windows" | "linux"

export interface PlatformShortcuts {
  isMac: boolean
  panel: string
  panelKeys: string[]
  ocr: string
  ocrKeys: string[]
  copy: string
  replace: string
  replaceKeys: string[]
  replaceSpokenEn: string
  replaceSpokenZh: string
  history: string
  historyKeys: string[]
  tabs14: string
}

export function detectVisitorOs(): DesktopOs {
  if (typeof window !== "undefined") {
    const forced = new URLSearchParams(window.location.search).get("os")
    if (forced === "macos" || forced === "windows" || forced === "linux") {
      return forced
    }
  }
  if (typeof navigator === "undefined") return "macos"
  const ua = navigator.userAgent || ""
  const platform =
    (navigator as Navigator & { userAgentData?: { platform?: string } }).userAgentData
      ?.platform ||
    navigator.platform ||
    ""
  const combined = `${platform} ${ua}`

  if (/(?:windows|win32|win64)/i.test(combined)) return "windows"
  if (/linux/i.test(combined) && !/android/i.test(combined)) return "linux"
  return "macos"
}

export function shortcutsForOs(os: DesktopOs): PlatformShortcuts {
  if (os === "macos") {
    return {
      isMac: true,
      panel: "⌥M",
      panelKeys: ["⌥", "M"],
      ocr: "⌥⇧M",
      ocrKeys: ["⌥", "⇧", "M"],
      copy: "⌘C",
      replace: "⌘↵",
      replaceKeys: ["⌘", "↵"],
      replaceSpokenEn: "Command and Enter",
      replaceSpokenZh: "Command + 回车",
      history: "⌘Y",
      historyKeys: ["⌘", "Y"],
      tabs14: "⌘1–4",
    }
  }
  return {
    isMac: false,
    panel: "Alt+M",
    panelKeys: ["Alt", "M"],
    ocr: "Alt+Shift+M",
    ocrKeys: ["Alt", "Shift", "M"],
    copy: "Ctrl+C",
    replace: "Ctrl+Enter",
    replaceKeys: ["Ctrl", "Enter"],
    replaceSpokenEn: "Ctrl and Enter",
    replaceSpokenZh: "Ctrl + 回车",
    history: "Ctrl+Y",
    historyKeys: ["Ctrl", "Y"],
    tabs14: "Ctrl+1–4",
  }
}

export function visitorShortcuts(): PlatformShortcuts {
  return shortcutsForOs(detectVisitorOs())
}
