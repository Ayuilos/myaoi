import { createSignal } from "solid-js"
import {
  defaultTargetForOs,
  DOWNLOAD_TARGETS,
  isDownloadTargetId,
  preferredTargetForOs,
  type DownloadTargetId,
} from "./downloads"
import {
  detectLinuxPkgFormat,
  detectVisitorOs,
  isVisitorArchReady,
  parseArchToken,
  type DesktopOs,
} from "./platform"

export type PageRoute = "home" | "download"

interface ParsedRoute {
  page: PageRoute
  explicitTarget: DownloadTargetId | null
  autoOs: DesktopOs
}

function parseLocation(): ParsedRoute {
  const visitorOs = detectVisitorOs()
  if (typeof window === "undefined") {
    return { page: "home", explicitTarget: null, autoOs: visitorOs }
  }
  const path = window.location.pathname.replace(/\/+$/, "") || "/"
  if (path === "/download") {
    const params = new URLSearchParams(window.location.search)
    const targetParam = params.get("target")
    if (isDownloadTargetId(targetParam)) {
      return {
        page: "download",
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
        return { page: "download", explicitTarget: null, autoOs: osParam }
      }
      return {
        page: "download",
        explicitTarget: defaultTargetForOs(osParam),
        autoOs: osParam,
      }
    }
    return { page: "download", explicitTarget: null, autoOs: visitorOs }
  }
  return { page: "home", explicitTarget: null, autoOs: visitorOs }
}

const initial = parseLocation()
const [page, setPage] = createSignal<PageRoute>(initial.page)
const [explicitTarget, setExplicitTarget] = createSignal<DownloadTargetId | null>(
  initial.explicitTarget
)
const [autoOs, setAutoOs] = createSignal<DesktopOs>(initial.autoOs)

if (typeof window !== "undefined") {
  window.addEventListener("popstate", () => {
    const next = parseLocation()
    setPage(next.page)
    setExplicitTarget(next.explicitTarget)
    setAutoOs(next.autoOs)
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

export function downloadHref(target: DownloadTargetId = "mac-arm64"): string {
  return `/download?target=${target}`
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
    window.history.pushState({}, "", downloadHref(target))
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
    window.history.pushState({}, "", "/download")
    window.scrollTo?.({ top: 0 })
  }
}

export function navigateHome() {
  setPage("home")
  if (typeof window !== "undefined") {
    window.history.pushState({}, "", "/")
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

export { page }
