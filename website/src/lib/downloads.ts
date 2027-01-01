import {
  detectLinuxPkgFormat,
  detectVisitorArch,
  detectVisitorOs,
  forcedUrlArch,
  type CpuArch,
  type DesktopOs,
  type LinuxPkgFormat,
} from "./platform"

export const RELEASE_VERSION = "0.3.8"
export const RELEASE_TAG = `v${RELEASE_VERSION}`
export const SHOWCASE_VERSION = RELEASE_VERSION
export const SHOWCASE_TAG = `/${RELEASE_TAG}`

export const SITE_URL = "https://myaoi.ayuilos.me"
export const MIFFAN_SITE_URL = "https://miffan.ayuilos.me"
export const MIFFAN_GITHUB_URL = "https://github.com/Ayuilos/Miffan/releases/latest"

const DEFAULT_CF_BASE = "https://myaoi-dl.ayuilos.me"

export const CF_DOWNLOAD_BASE =
  (import.meta.env.VITE_CF_DOWNLOAD_BASE as string | undefined)?.replace(/\/+$/, "") ||
  DEFAULT_CF_BASE

export const GITHUB_RELEASE_BASE = "https://github.com/ayuilos/myaoi/releases"
export const LINUX_INSTALL_SH_CMD =
  "curl -fsSL https://github.com/ayuilos/myaoi/releases/latest/download/install.sh | sh"

function cfAssetUrl(filename: string) {
  return `${CF_DOWNLOAD_BASE}/${RELEASE_TAG}/${filename}`
}

function githubAssetUrl(filename: string) {
  return `${GITHUB_RELEASE_BASE}/download/${RELEASE_TAG}/${filename}`
}

export type DownloadTargetId =
  | "mac-arm64"
  | "mac-amd64"
  | "win-amd64"
  | "win-arm64"
  | "linux-deb-amd64"
  | "linux-deb-arm64"
  | "linux-rpm-amd64"
  | "linux-rpm-arm64"
  | "linux-tar-amd64"
  | "linux-tar-arm64"

export interface DownloadTarget {
  id: DownloadTargetId
  os: DesktopOs
  arch: CpuArch
  filename: string
  cf: string
  github: string
  installCmd?: string
}

function makeTarget(
  id: DownloadTargetId,
  os: DesktopOs,
  arch: CpuArch,
  filename: string,
  installCmd?: string
): DownloadTarget {
  return {
    id,
    os,
    arch,
    filename,
    cf: cfAssetUrl(filename),
    github: githubAssetUrl(filename),
    installCmd,
  }
}

export const DOWNLOAD_TARGETS: Record<DownloadTargetId, DownloadTarget> = {
  "mac-arm64": makeTarget("mac-arm64", "macos", "arm64", `myaoi-${RELEASE_VERSION}-arm64.dmg`),
  "mac-amd64": makeTarget("mac-amd64", "macos", "amd64", `myaoi-${RELEASE_VERSION}-amd64.dmg`),
  "win-amd64": makeTarget(
    "win-amd64",
    "windows",
    "amd64",
    `myaoi-setup-${RELEASE_VERSION}-amd64.exe`
  ),
  "win-arm64": makeTarget(
    "win-arm64",
    "windows",
    "arm64",
    `myaoi-setup-${RELEASE_VERSION}-arm64.exe`
  ),
  "linux-deb-amd64": makeTarget(
    "linux-deb-amd64",
    "linux",
    "amd64",
    `myaoi_${RELEASE_VERSION}_amd64.deb`,
    `sudo apt install ./myaoi_${RELEASE_VERSION}_amd64.deb`
  ),
  "linux-deb-arm64": makeTarget(
    "linux-deb-arm64",
    "linux",
    "arm64",
    `myaoi_${RELEASE_VERSION}_arm64.deb`,
    `sudo apt install ./myaoi_${RELEASE_VERSION}_arm64.deb`
  ),
  "linux-rpm-amd64": makeTarget(
    "linux-rpm-amd64",
    "linux",
    "amd64",
    `myaoi-${RELEASE_VERSION}-1.x86_64.rpm`,
    `sudo dnf install ./myaoi-${RELEASE_VERSION}-1.x86_64.rpm`
  ),
  "linux-rpm-arm64": makeTarget(
    "linux-rpm-arm64",
    "linux",
    "arm64",
    `myaoi-${RELEASE_VERSION}-1.aarch64.rpm`,
    `sudo dnf install ./myaoi-${RELEASE_VERSION}-1.aarch64.rpm`
  ),
  "linux-tar-amd64": makeTarget(
    "linux-tar-amd64",
    "linux",
    "amd64",
    `myaoi-${RELEASE_VERSION}-linux-amd64.tar.gz`,
    `tar -xzf myaoi-${RELEASE_VERSION}-linux-amd64.tar.gz`
  ),
  "linux-tar-arm64": makeTarget(
    "linux-tar-arm64",
    "linux",
    "arm64",
    `myaoi-${RELEASE_VERSION}-linux-arm64.tar.gz`,
    `tar -xzf myaoi-${RELEASE_VERSION}-linux-arm64.tar.gz`
  ),
}

export const OS_TARGETS: Record<DesktopOs, DownloadTargetId[]> = {
  macos: ["mac-arm64", "mac-amd64"],
  windows: ["win-amd64", "win-arm64"],
  linux: [
    "linux-deb-amd64",
    "linux-deb-arm64",
    "linux-rpm-amd64",
    "linux-rpm-arm64",
    "linux-tar-amd64",
    "linux-tar-arm64",
  ],
}

export function defaultTargetForOs(
  os: DesktopOs,
  arch?: CpuArch,
  linuxFormat: LinuxPkgFormat = "deb"
): DownloadTargetId {
  const effectiveArch: CpuArch = arch ?? (os === "macos" ? "arm64" : "amd64")
  if (os === "macos") {
    return effectiveArch === "arm64" ? "mac-arm64" : "mac-amd64"
  }
  if (os === "windows") {
    return effectiveArch === "arm64" ? "win-arm64" : "win-amd64"
  }
  if (linuxFormat === "rpm") {
    return effectiveArch === "arm64" ? "linux-rpm-arm64" : "linux-rpm-amd64"
  }
  return effectiveArch === "arm64" ? "linux-deb-arm64" : "linux-deb-amd64"
}

export function preferredTargetForOs(os: DesktopOs): DownloadTargetId {
  const visitorOs = detectVisitorOs()
  const forcedArch = forcedUrlArch()
  const visitorArch = detectVisitorArch(visitorOs)
  if (forcedArch !== null) {
    return defaultTargetForOs(os, forcedArch, os === "linux" ? detectLinuxPkgFormat() : "deb")
  }
  if (os === visitorOs) {
    return defaultTargetForOs(os, visitorArch, os === "linux" ? detectLinuxPkgFormat() : "deb")
  }
  return defaultTargetForOs(os)
}

export function isDownloadTargetId(value: string | null): value is DownloadTargetId {
  return value !== null && value in DOWNLOAD_TARGETS
}

export const DOWNLOADS = {
  macArm64: DOWNLOAD_TARGETS["mac-arm64"],
  macAmd64: DOWNLOAD_TARGETS["mac-amd64"],
  winAmd64: DOWNLOAD_TARGETS["win-amd64"],
  winArm64: DOWNLOAD_TARGETS["win-arm64"],
  linuxDeb: DOWNLOAD_TARGETS["linux-deb-amd64"],
  linuxDebArm64: DOWNLOAD_TARGETS["linux-deb-arm64"],
  linuxRpm: DOWNLOAD_TARGETS["linux-rpm-amd64"],
  linuxRpmArm64: DOWNLOAD_TARGETS["linux-rpm-arm64"],
  linuxTarAmd64: DOWNLOAD_TARGETS["linux-tar-amd64"],
  linuxTarArm64: DOWNLOAD_TARGETS["linux-tar-arm64"],
  githubReleasesPage: `${GITHUB_RELEASE_BASE}/tag/${RELEASE_TAG}`,
} as const

const AUTOMATED_CRAWLER_UA_RE =
  /(?:googlebot|bingbot|baiduspider|yandexbot|duckduckbot|slurp|applebot|petalbot|bytespider|gptbot|oai-searchbot|chatgpt-user|claudebot|anthropic-ai|perplexitybot|ccbot|facebookexternalhit|twitterbot|linkedinbot|discordbot|telegrambot|whatsapp)/i

export function isAutomatedCrawler(): boolean {
  if ((globalThis as { __MYAOI_PRERENDER__?: boolean }).__MYAOI_PRERENDER__ === true) {
    return true
  }
  if (typeof navigator === "undefined") return false
  return AUTOMATED_CRAWLER_UA_RE.test(navigator.userAgent || "")
}

export function triggerFileDownload(url: string) {
  if (typeof document === "undefined") return
  if (isAutomatedCrawler()) return
  // Avoid jsdom's unimplemented navigation warning during unit tests.
  if (typeof navigator !== "undefined" && /jsdom/i.test(navigator.userAgent)) return
  const link = document.createElement("a")
  link.href = url
  link.download = ""
  link.style.display = "none"
  document.body.appendChild(link)
  link.click()
  link.remove()
}
