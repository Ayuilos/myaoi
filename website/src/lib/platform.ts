import { createSignal } from "solid-js"

export type DesktopOs = "macos" | "windows" | "linux"
export type CpuArch = "arm64" | "amd64"
export type LinuxPkgFormat = "deb" | "rpm"

export interface WebGlProbeInfo {
  renderer: string
  hasEtcOrAstc: boolean
  hasS3tc: boolean
}

interface UserAgentHighEntropyValues {
  architecture?: string
  bitness?: string
}

interface UserAgentDataLike {
  platform?: string
  getHighEntropyValues?: (hints: string[]) => Promise<UserAgentHighEntropyValues>
}

type HighEntropyFn = (hints: string[]) => Promise<UserAgentHighEntropyValues>

// Captured before unit tests override navigator.userAgent so jsdom never calls canvas.getContext.
const IS_JSDOM_ENV =
  typeof navigator !== "undefined" && /jsdom/i.test(navigator.userAgent || "")

const [highEntropyArch, setHighEntropyArch] = createSignal<CpuArch | null>(null)
const [highEntropyVersion, setHighEntropyVersion] = createSignal(0)

let activeProbeFn: HighEntropyFn | undefined
let settledProbeFn: HighEntropyFn | undefined
let cachedWebGlInfo: WebGlProbeInfo | null | undefined

function currentUaData(): UserAgentDataLike | undefined {
  if (typeof navigator === "undefined") return undefined
  return (navigator as Navigator & { userAgentData?: UserAgentDataLike }).userAgentData
}

function ensureHighEntropyProbe(
  uaData: UserAgentDataLike | undefined
): HighEntropyFn | undefined {
  const fn =
    uaData && typeof uaData.getHighEntropyValues === "function"
      ? uaData.getHighEntropyValues
      : undefined
  if (!uaData || !fn) {
    activeProbeFn = undefined
    settledProbeFn = undefined
    return undefined
  }
  // Key by the getHighEntropyValues function reference (NavigatorUAData.prototype method in real
  // Chromium, distinct closures in unit-test mocks) so fresh NavigatorUAData wrappers never re-probe.
  if (activeProbeFn === fn) return fn
  activeProbeFn = fn
  settledProbeFn = undefined

  let done = false
  const finish = (arch: CpuArch | null) => {
    if (done) return
    done = true
    if (activeProbeFn === fn) {
      settledProbeFn = fn
      setHighEntropyArch(arch)
      setHighEntropyVersion((v) => v + 1)
    }
  }

  const timer = setTimeout(() => finish(null), 150)

  // Chromium UA Reduction freezes Linux/Windows/macOS UAs to x86_64; Client Hints exposes real arch.
  Promise.resolve(fn.call(uaData, ["architecture", "bitness"]))
    .then((hints) => {
      clearTimeout(timer)
      const rawArch = (hints?.architecture || "").trim().toLowerCase()
      if (rawArch.includes("arm") || rawArch.includes("aarch")) {
        finish("arm64")
      } else if (rawArch.includes("x86") || rawArch.includes("amd")) {
        finish("amd64")
      } else {
        finish(null)
      }
    })
    .catch(() => {
      clearTimeout(timer)
      finish(null)
    })

  return fn
}

ensureHighEntropyProbe(currentUaData())

export function parseArchToken(raw: string | null | undefined): CpuArch | null {
  if (!raw) return null
  switch (raw.trim().toLowerCase()) {
    case "arm64":
    case "aarch64":
    case "arm":
    case "armv8":
    case "armv8l":
      return "arm64"
    case "amd64":
    case "x86_64":
    case "x86-64":
    case "x64":
    case "x86":
      return "amd64"
    default:
      return null
  }
}

export function forcedUrlArch(): CpuArch | null {
  if (typeof window === "undefined") return null
  return parseArchToken(new URLSearchParams(window.location.search).get("arch"))
}

export function isVisitorArchReady(): boolean {
  highEntropyVersion()
  if (forcedUrlArch() !== null) return true
  const uaData = currentUaData()
  const fn = ensureHighEntropyProbe(uaData)
  if (!fn) return true
  return settledProbeFn === fn
}

export function classifyWebGlArch(os: DesktopOs, info: WebGlProbeInfo): CpuArch | null {
  if (/\bApple M\d/i.test(info.renderer)) return "arm64"
  if (os === "macos") {
    if (/\b(?:Intel|AMD|Radeon|NVIDIA|GeForce)\b/i.test(info.renderer)) return "amd64"
    // Safari masks WebGL renderer to "Apple GPU" on all Macs; only Apple Silicon exposes ETC/ASTC.
    if (/Apple GPU/i.test(info.renderer)) {
      if (info.hasEtcOrAstc) return "arm64"
      if (info.hasS3tc) return "amd64"
    }
    return null
  }
  if (/\b(?:Adreno|Qualcomm|Mali-G|Panfrost|Panthor|VideoCore|V3D|Tegra)\b/i.test(info.renderer)) {
    return "arm64"
  }
  return null
}

function readWebGlInfo(): WebGlProbeInfo | null {
  if (cachedWebGlInfo !== undefined) return cachedWebGlInfo
  if (IS_JSDOM_ENV || typeof document === "undefined") {
    cachedWebGlInfo = null
    return null
  }
  try {
    const canvas = document.createElement("canvas")
    const gl = (canvas.getContext("webgl") ||
      canvas.getContext("experimental-webgl")) as WebGLRenderingContext | null
    if (!gl) {
      cachedWebGlInfo = null
      return null
    }
    try {
      const dbg = gl.getExtension("WEBGL_debug_renderer_info")
      const unmasked = dbg ? String(gl.getParameter(dbg.UNMASKED_RENDERER_WEBGL) || "") : ""
      const basic = String(gl.getParameter(gl.RENDERER) || "")
      const renderer = `${unmasked} ${basic}`.trim()
      const supported = gl.getSupportedExtensions?.() || []
      const hasEtcOrAstc =
        supported.includes("WEBGL_compressed_texture_etc") ||
        supported.includes("WEBGL_compressed_texture_astc")
      const hasS3tc =
        supported.includes("WEBGL_compressed_texture_s3tc") ||
        supported.includes("WEBGL_compressed_texture_s3tc_srgb")
      cachedWebGlInfo = { renderer, hasEtcOrAstc, hasS3tc }
      return cachedWebGlInfo
    } finally {
      gl.getExtension("WEBGL_lose_context")?.loseContext()
    }
  } catch {
    cachedWebGlInfo = null
    return null
  }
}

function probeWebGlArch(os: DesktopOs): CpuArch | null {
  const info = readWebGlInfo()
  return info ? classifyWebGlArch(os, info) : null
}

export function detectVisitorArch(os: DesktopOs = detectVisitorOs()): CpuArch {
  highEntropyVersion()
  const resolvedHighEntropy = highEntropyArch()
  const forced = forcedUrlArch()
  if (forced) return forced
  if (typeof navigator === "undefined") return os === "macos" ? "arm64" : "amd64"

  const uaData = currentUaData()
  const fn = ensureHighEntropyProbe(uaData)
  if (fn && settledProbeFn === fn && resolvedHighEntropy !== null) {
    return resolvedHighEntropy
  }

  const ua = navigator.userAgent || ""
  const rawPlatform = navigator.platform || ""
  const uaDataPlatform = uaData?.platform || ""
  const oscpu = (navigator as Navigator & { oscpu?: string }).oscpu || ""
  const combined = `${rawPlatform} ${uaDataPlatform} ${oscpu} ${ua}`

  if (/\b(?:aarch64|arm64|armv8[a-z]*)\b/i.test(combined) || /(?:;\s*arm\b|\barm\s*;)/i.test(ua)) {
    return "arm64"
  }
  if (!uaData && os === "linux" && /\b(?:x86_64|x86-64|amd64|i[3-6]86)\b/i.test(combined)) {
    return "amd64"
  }
  if (!uaData) {
    const webglArch = probeWebGlArch(os)
    if (webglArch) return webglArch
  }

  return os === "macos" ? "arm64" : "amd64"
}

export function detectLinuxPkgFormat(): LinuxPkgFormat {
  if (typeof navigator === "undefined") return "deb"
  const ua = navigator.userAgent || ""
  if (/\b(?:fedora|rhel|centos|red hat|rocky|almalinux|opensuse|suse)\b/i.test(ua)) {
    return "rpm"
  }
  return "deb"
}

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
