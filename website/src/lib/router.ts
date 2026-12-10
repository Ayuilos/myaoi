import { createSignal } from "solid-js"
import {
  defaultTargetForOs,
  isDownloadTargetId,
  type DownloadTargetId,
} from "./downloads"
import { detectVisitorOs } from "./platform"

export type PageRoute = "home" | "download"

function parseLocation(): { page: PageRoute; target: DownloadTargetId } {
  const fallbackTarget = defaultTargetForOs(detectVisitorOs())
  if (typeof window === "undefined") {
    return { page: "home", target: fallbackTarget }
  }
  const path = window.location.pathname.replace(/\/+$/, "") || "/"
  if (path === "/download") {
    const params = new URLSearchParams(window.location.search)
    const targetParam = params.get("target")
    if (isDownloadTargetId(targetParam)) {
      return { page: "download", target: targetParam }
    }
    const osParam = params.get("os")
    if (osParam === "windows" || osParam === "linux" || osParam === "macos") {
      return { page: "download", target: defaultTargetForOs(osParam) }
    }
    const archParam = params.get("arch")
    if (archParam === "amd64") {
      return { page: "download", target: "mac-amd64" }
    }
    if (archParam === "arm64") {
      return { page: "download", target: "mac-arm64" }
    }
    return { page: "download", target: fallbackTarget }
  }
  return { page: "home", target: fallbackTarget }
}

const initial = parseLocation()
const [page, setPage] = createSignal<PageRoute>(initial.page)
const [downloadTarget, setDownloadTarget] = createSignal<DownloadTargetId>(initial.target)

if (typeof window !== "undefined") {
  window.addEventListener("popstate", () => {
    const next = parseLocation()
    setPage(next.page)
    setDownloadTarget(next.target)
  })
}

export function downloadHref(target: DownloadTargetId = "mac-arm64"): string {
  return `/download?target=${target}`
}

export function navigateToDownload(target?: DownloadTargetId) {
  const resolved = target ?? defaultTargetForOs(detectVisitorOs())
  setDownloadTarget(resolved)
  setPage("download")
  if (typeof window !== "undefined") {
    window.history.pushState({}, "", downloadHref(resolved))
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

export { downloadTarget, page }
