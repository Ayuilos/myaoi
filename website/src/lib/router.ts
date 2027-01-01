import { createSignal } from "solid-js"
import {
  defaultTargetForOs,
  DOWNLOAD_TARGETS,
  isDownloadTargetId,
  preferredTargetForOs,
  type DownloadTargetId,
} from "./downloads"
import type { Locale } from "./i18n"
import {
  detectLinuxPkgFormat,
  detectVisitorOs,
  isVisitorArchReady,
  parseArchToken,
  type DesktopOs,
} from "./platform"

export type PageRoute = "home" | "download" | "notFound"

interface ParsedRoute {
  page: PageRoute
  locale: Locale
  explicitTarget: DownloadTargetId | null
  autoOs: DesktopOs
}

function parseLocation(): ParsedRoute {
  const visitorOs = detectVisitorOs()
  if (typeof window === "undefined") {
    return { page: "home", locale: "zh", explicitTarget: null, autoOs: visitorOs }
  }
  const rawPath = window.location.pathname.replace(/\/+$/, "") || "/"
  let parsedLocale: Locale = "zh"
  let subPath = rawPath

  if (rawPath === "/en") {
    parsedLocale = "en"
    subPath = "/"
  } else if (rawPath.startsWith("/en/")) {
    parsedLocale = "en"
    subPath = rawPath.slice(3)
  }

  if (subPath === "/") {
    return { page: "home", locale: parsedLocale, explicitTarget: null, autoOs: visitorOs }
  }

  if (subPath === "/download") {
    const params = new URLSearchParams(window.location.search)
    const targetParam = params.get("target")
    if (isDownloadTargetId(targetParam)) {
      return {
        page: "download",
        locale: parsedLocale,
        explicitTarget: targetParam,
        autoOs: DOWNLOAD_TARGETS[targetParam].os,
      }
    }
    const rawOs = params.get("os")
    const osParam: DesktopOs | null =
      rawOs === "windows" || rawOs === "linux" || rawOs === "macos" ? rawOs : null
    const archParam = parseArchToken(params.get("arch"))
    const resolvedOs = osParam ?? visitorOs

    if (archParam !== null) {
      return {
        page: "download",
        locale: parsedLocale,
        explicitTarget: defaultTargetForOs(
          resolvedOs,
          archParam,
          resolvedOs === "linux" ? detectLinuxPkgFormat() : "deb"
        ),
        autoOs: resolvedOs,
      }
    }
    if (osParam !== null) {
      if (osParam === visitorOs) {
        return { page: "download", locale: parsedLocale, explicitTarget: null, autoOs: osParam }
      }
      return {
        page: "download",
        locale: parsedLocale,
        explicitTarget: defaultTargetForOs(osParam),
        autoOs: osParam,
      }
    }
    return { page: "download", locale: parsedLocale, explicitTarget: null, autoOs: visitorOs }
  }

  return { page: "notFound", locale: parsedLocale, explicitTarget: null, autoOs: visitorOs }
}

const initial = parseLocation()
const [page, setPage] = createSignal<PageRoute>(initial.page)
const [locale, setLocaleSignal] = createSignal<Locale>(initial.locale)
const [explicitTarget, setExplicitTarget] = createSignal<DownloadTargetId | null>(
  initial.explicitTarget
)
const [autoOs, setAutoOs] = createSignal<DesktopOs>(initial.autoOs)

if (typeof document !== "undefined") {
  document.documentElement.lang = initial.locale === "zh" ? "zh-CN" : "en"
}

if (typeof window !== "undefined") {
  window.addEventListener("popstate", () => {
    const next = parseLocation()
    setLocaleSignal(next.locale)
    setPage(next.page)
    setExplicitTarget(next.explicitTarget)
    setAutoOs(next.autoOs)
    if (typeof document !== "undefined") {
      document.documentElement.lang = next.locale === "zh" ? "zh-CN" : "en"
    }
  })
}

export function downloadTarget(): DownloadTargetId {
  const pinned = explicitTarget()
  if (pinned !== null) return pinned
  return preferredTargetForOs(autoOs())
}

export function hasExplicitDownloadTarget(): boolean {
  return explicitTarget() !== null
}

export function homeHref(forLocale: Locale = locale()): string {
  return forLocale === "en" ? "/en" : "/"
}

export function downloadPath(forLocale: Locale = locale()): string {
  return forLocale === "en" ? "/en/download" : "/download"
}

export function downloadHref(
  target: DownloadTargetId = "mac-arm64",
  forLocale: Locale = locale()
): string {
  return `${downloadPath(forLocale)}?target=${target}`
}

export function alternateLocaleHref(): string {
  const alt: Locale = locale() === "zh" ? "en" : "zh"
  if (page() === "download") {
    return hasExplicitDownloadTarget()
      ? downloadHref(downloadTarget(), alt)
      : downloadPath(alt)
  }
  return homeHref(alt)
}

export function setLocale(next: Locale, opts?: { push?: boolean }) {
  setLocaleSignal(next)
  if (typeof document !== "undefined") {
    document.documentElement.lang = next === "zh" ? "zh-CN" : "en"
  }
  if (typeof window !== "undefined" && page() !== "notFound") {
    const targetUrl =
      page() === "download"
        ? `${downloadPath(next)}${window.location.search}`
        : homeHref(next)
    const currentUrl = `${window.location.pathname}${window.location.search}`
    if (currentUrl !== targetUrl) {
      if (opts?.push) {
        window.history.pushState({}, "", targetUrl)
      } else {
        window.history.replaceState({}, "", targetUrl)
      }
    }
  }
}

export function toggleLocale() {
  setLocale(locale() === "zh" ? "en" : "zh", { push: true })
}

export function navigateToDownload(target?: DownloadTargetId) {
  if (!target) {
    navigateToDownloadForOs(detectVisitorOs())
    return
  }
  setExplicitTarget(target)
  setAutoOs(DOWNLOAD_TARGETS[target].os)
  setPage("download")
  if (typeof window !== "undefined") {
    window.history.pushState({}, "", downloadHref(target, locale()))
    window.scrollTo?.({ top: 0 })
  }
}

export function navigateToDownloadForOs(os: DesktopOs) {
  const visitorOs = detectVisitorOs()
  if (os !== visitorOs || isVisitorArchReady()) {
    navigateToDownload(preferredTargetForOs(os))
    return
  }
  setExplicitTarget(null)
  setAutoOs(os)
  setPage("download")
  if (typeof window !== "undefined") {
    window.history.pushState({}, "", downloadPath(locale()))
    window.scrollTo?.({ top: 0 })
  }
}

export function navigateHome() {
  setPage("home")
  if (typeof window !== "undefined") {
    window.history.pushState({}, "", homeHref(locale()))
    window.scrollTo?.({ top: 0 })
  }
}

export function handleSpaNav(event: MouseEvent, fn: () => void) {
  if (event.metaKey || event.ctrlKey || event.shiftKey || event.altKey || event.button !== 0) {
    return
  }
  event.preventDefault()
  fn()
}

export { locale, page }
