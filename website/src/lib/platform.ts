export type DesktopOs = "macos" | "windows" | "linux"

export function detectVisitorOs(): DesktopOs {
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
