import { Button } from "@ui-sdk/solid/button"
import { Toggle } from "@ui-sdk/solid/toggle"
import { createEffect, createSignal, Show } from "solid-js"
import { preferredTargetForOs } from "../lib/downloads"
import { detectVisitorOs } from "../lib/platform"
import {
  downloadHref,
  handleSpaNav,
  navigateHome,
  navigateToDownloadForOs,
  page,
} from "../lib/router"
import {
  copy,
  locale,
  setTheme,
  theme,
  toggleLocale,
} from "../lib/store"
import { BookCatMark } from "./BookCatMark"

const DOCKED_TRANSFORM = "translate3d(0px, 0px, 0) scale(0.25)"
const DOCK_RANGE = 165
const REVEAL_START = 95
const REVEAL_SPAN = 70

export function Header() {
  const visitorOs = detectVisitorOs()
  const primaryTarget = () => preferredTargetForOs(visitorOs)
  const [chromeOpacity, setChromeOpacity] = createSignal(1)
  const [markTransform, setMarkTransform] = createSignal(DOCKED_TRANSFORM)
  let slotRef: HTMLSpanElement | undefined

  const syncHeaderMotion = (currentPage: string) => {
    if (typeof window === "undefined") return
    const anchor = document.getElementById("hero-logo-anchor")
    if (!anchor || !slotRef || currentPage === "download") {
      setChromeOpacity(1)
      setMarkTransform(DOCKED_TRANSFORM)
      return
    }

    const slotRect = slotRef.getBoundingClientRect()
    const heroRect = anchor.getBoundingClientRect()
    if (slotRect.width === 0 || heroRect.width === 0) {
      setChromeOpacity(window.scrollY > REVEAL_START ? 1 : 0)
      setMarkTransform(DOCKED_TRANSFORM)
      return
    }

    const y = Math.max(0, window.scrollY)
    const t = Math.min(1, y / DOCK_RANGE)
    const e = t * t * (3 - 2 * t)
    const reveal = Math.min(1, Math.max(0, (y - REVEAL_START) / REVEAL_SPAN))
    setChromeOpacity(reveal)

    if (t >= 1) {
      setMarkTransform(DOCKED_TRANSFORM)
      return
    }

    const targetX = heroRect.left + (slotRect.left - heroRect.left) * e
    const startY = Math.max(slotRect.top, heroRect.top)
    const targetY = startY + (slotRect.top - startY) * e
    const dx = targetX - slotRect.left
    const dy = targetY - slotRect.top
    const targetW = heroRect.width + (slotRect.width - heroRect.width) * e
    const s = targetW / 84
    setMarkTransform(`translate3d(${dx.toFixed(2)}px, ${dy.toFixed(2)}px, 0) scale(${s.toFixed(4)})`)
  }

  createEffect(
    () => [page(), locale()] as const,
    ([currentPage]) => {
      if (typeof window === "undefined") return
      const run = () => syncHeaderMotion(currentPage)
      run()
      let rafId = window.requestAnimationFrame(run)
      const onUpdate = () => {
        window.cancelAnimationFrame(rafId)
        rafId = window.requestAnimationFrame(run)
      }
      window.addEventListener("scroll", onUpdate, { passive: true })
      window.addEventListener("resize", onUpdate, { passive: true })
      return () => {
        window.cancelAnimationFrame(rafId)
        window.removeEventListener("scroll", onUpdate)
        window.removeEventListener("resize", onUpdate)
      }
    }
  )

  return (
    <header
      class="site-header"
      data-docked={chromeOpacity() > 0.4 ? "true" : "false"}
      style={{ "--header-reveal": chromeOpacity().toFixed(3) }}
    >
      <div class="container site-header-inner">
        <a
          href="/"
          class="site-brand"
          style={{
            "pointer-events": chromeOpacity() > 0.4 || page() === "download" ? "auto" : "none",
          }}
          onClick={(e) => handleSpaNav(e, () => navigateHome())}
        >
          <span class="site-brand-mark-slot" ref={slotRef}>
            <BookCatMark class="site-brand-mark" style={{ transform: markTransform() }} />
          </span>
          <span class="site-brand-text">{copy().brandName}</span>
        </a>

        <div class="site-header-right">
          <div class="site-header-docked-items">
            <Show
              when={page() !== "download"}
              fallback={
                <nav class="site-nav-links" aria-label="Page sections">
                  <a
                    href="/"
                    class="site-nav-link"
                    onClick={(e) => handleSpaNav(e, () => navigateHome())}
                  >
                    {copy().navOverview}
                  </a>
                </nav>
              }
            >
              <nav class="site-nav-links" aria-label="Page sections">
                <a href="#studio" class="site-nav-link">
                  {copy().navChapStudio}
                </a>
                <a href="#pipelines" class="site-nav-link">
                  {copy().navChapPipelines}
                </a>
                <a href="#ocr-trace" class="site-nav-link">
                  {copy().navChapOcr}
                </a>
                <a href="#privacy" class="site-nav-link">
                  {copy().navChapPrivacyAndCli}
                </a>
              </nav>
            </Show>

            <Button
              class="site-download-pill"
              render={(props) => (
                <a
                  {...props}
                  href={downloadHref(primaryTarget())}
                  onClick={(e) => handleSpaNav(e, () => navigateToDownloadForOs(visitorOs))}
                />
              )}
            >
              <span>{copy().navDownloadShort}</span>
            </Button>
          </div>

          <div class="site-header-utils">
            <Button
              class="site-util-btn"
              aria-label={copy().navLangLabel}
              onClick={() => toggleLocale()}
            >
              <span>{locale() === "zh" ? "EN" : "中文"}</span>
            </Button>

            <Toggle
              class="site-util-btn site-util-icon"
              pressed={theme() === "dark"}
              onPressedChange={(pressed) => setTheme(pressed ? "dark" : "light")}
              aria-label={theme() === "dark" ? copy().navThemeLight : copy().navThemeDark}
            >
              {() =>
                theme() === "dark" ? (
                  <svg
                    width="15"
                    height="15"
                    viewBox="0 0 24 24"
                    fill="none"
                    stroke="currentColor"
                    stroke-width="2"
                    stroke-linecap="round"
                    stroke-linejoin="round"
                    aria-hidden="true"
                  >
                    <circle cx="12" cy="12" r="4" />
                    <path d="M12 2v2" />
                    <path d="M12 20v2" />
                    <path d="m4.93 4.93 1.41 1.41" />
                    <path d="m17.66 17.66 1.41 1.41" />
                    <path d="M2 12h2" />
                    <path d="M20 12h2" />
                    <path d="m6.34 17.66-1.41 1.41" />
                    <path d="m19.07 4.93-1.41 1.41" />
                  </svg>
                ) : (
                  <svg
                    width="15"
                    height="15"
                    viewBox="0 0 24 24"
                    fill="none"
                    stroke="currentColor"
                    stroke-width="2"
                    stroke-linecap="round"
                    stroke-linejoin="round"
                    aria-hidden="true"
                  >
                    <path d="M12 3a6 6 0 0 0 9 9 9 9 0 1 1-9-9Z" />
                  </svg>
                )
              }
            </Toggle>
          </div>
        </div>
      </div>
    </header>
  )
}
