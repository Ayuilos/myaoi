import { Button } from "@ui-sdk/solid/button"
import { Toggle } from "@ui-sdk/solid/toggle"
import { createEffect, Show } from "solid-js"
import { preferredTargetForOs } from "../lib/downloads"
import { detectVisitorOs } from "../lib/platform"
import {
  downloadHref,
  handleSpaNav,
  homeHref,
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
const IDENTITY_TRANSFORM = "translate3d(0px, 0px, 0)"
const DOCK_RANGE = 165
const REVEAL_START = 95
const REVEAL_SPAN = 70
const BACKDROP_SHOW_AT = 80
const DOCKED_INTERACTIVE_AT = REVEAL_START + REVEAL_SPAN * 0.4

interface CachedGeometry {
  valid: boolean
  dx0: number
  dy0: number
  s0: number
  s1: number
}

interface ScrollTimelineInit {
  source?: Element | null
  axis?: "block" | "inline" | "x" | "y"
}

type ScrollTimelineCtor = new (options?: ScrollTimelineInit) => AnimationTimeline

type ScrollKeyframeAnimationOptions = KeyframeAnimationOptions & {
  timeline?: AnimationTimeline
  rangeStart?: string
  rangeEnd?: string
}

function getScrollTimelineCtor(): ScrollTimelineCtor | undefined {
  if (typeof window === "undefined") return undefined
  const ctor = (window as unknown as { ScrollTimeline?: unknown }).ScrollTimeline
  return typeof ctor === "function" ? (ctor as ScrollTimelineCtor) : undefined
}

function prefersReducedMotion(): boolean {
  return Boolean(window.matchMedia?.("(prefers-reduced-motion: reduce)")?.matches)
}

function canUseScrollTimeline(): boolean {
  if (typeof window === "undefined" || prefersReducedMotion()) return false
  if (!getScrollTimelineCtor()) return false
  if (typeof Animation === "undefined" || !("rangeStart" in Animation.prototype)) return false
  if (typeof CSS === "undefined" || !CSS.supports?.("animation-range", `0px ${DOCK_RANGE}px`)) {
    return false
  }
  return true
}

export function Header() {
  const visitorOs = detectVisitorOs()
  const primaryTarget = () => preferredTargetForOs(visitorOs)

  let headerRef: HTMLElement | undefined
  let backdropRef: HTMLDivElement | undefined
  let brandRef: HTMLAnchorElement | undefined
  let slotRef: HTMLSpanElement | undefined
  let markRef: SVGSVGElement | undefined
  let brandTextRef: HTMLSpanElement | undefined
  let dockedItemsRef: HTMLDivElement | undefined

  createEffect(
    () => [page(), locale()] as const,
    ([currentPage]) => {
      if (typeof window === "undefined") return

      let geom: CachedGeometry = { valid: false, dx0: 0, dy0: 0, s0: 1, s1: 0.25 }
      let activeAnimations: Animation[] = []
      let usingScrollTimeline = false
      let phase: "unknown" | "moving" | "docked" = "unknown"
      let lastDockedAttr: string | null = null
      let lastBackdropAttr: string | null = null
      let scrollRafId = 0
      let measureRafId = 0

      const cancelAnimations = () => {
        for (const anim of activeAnimations) {
          anim.cancel()
        }
        activeAnimations = []
        usingScrollTimeline = false
      }

      const applyThresholds = (y: number, forceDocked: boolean) => {
        const nextBackdrop = !forceDocked && y < BACKDROP_SHOW_AT ? "hidden" : "visible"
        if (nextBackdrop !== lastBackdropAttr) {
          lastBackdropAttr = nextBackdrop
          if (headerRef) headerRef.dataset.backdrop = nextBackdrop
        }
        const isDocked = forceDocked || y >= DOCKED_INTERACTIVE_AT
        const nextDocked = isDocked ? "true" : "false"
        if (nextDocked !== lastDockedAttr) {
          lastDockedAttr = nextDocked
          if (headerRef) headerRef.dataset.docked = nextDocked
          if (brandRef) brandRef.style.pointerEvents = isDocked ? "auto" : "none"
        }
      }

      const applyDockedStyles = () => {
        if (markRef) markRef.style.transform = DOCKED_TRANSFORM
        if (backdropRef) backdropRef.style.opacity = "1"
        if (brandTextRef) {
          brandTextRef.style.opacity = "1"
          brandTextRef.style.transform = IDENTITY_TRANSFORM
        }
        if (dockedItemsRef) {
          dockedItemsRef.style.opacity = "1"
          dockedItemsRef.style.transform = IDENTITY_TRANSFORM
        }
      }

      const clearInlineMotionStyles = () => {
        if (markRef) markRef.style.transform = ""
        if (backdropRef) backdropRef.style.opacity = ""
        if (brandTextRef) {
          brandTextRef.style.opacity = ""
          brandTextRef.style.transform = ""
        }
        if (dockedItemsRef) {
          dockedItemsRef.style.opacity = ""
          dockedItemsRef.style.transform = ""
        }
      }

      const applyFrame = (y: number) => {
        if (currentPage === "download" || !geom.valid || prefersReducedMotion()) {
          applyThresholds(y, true)
          if (phase !== "docked") {
            phase = "docked"
            applyDockedStyles()
          }
          return
        }

        applyThresholds(y, false)

        if (y >= DOCK_RANGE) {
          if (phase !== "docked") {
            phase = "docked"
            applyDockedStyles()
          }
          return
        }

        phase = "moving"
        const t = y / DOCK_RANGE
        const e = 1 - Math.pow(1 - t, 1.65)
        const dx = geom.dx0 * (1 - e)
        const dy = geom.dy0 * (1 - e)
        const s = geom.s0 + (geom.s1 - geom.s0) * e
        const reveal = Math.min(1, Math.max(0, (y - REVEAL_START) / REVEAL_SPAN))
        const revealStr = reveal.toFixed(3)
        const inv = 1 - reveal

        if (markRef) {
          markRef.style.transform = `translate3d(${dx.toFixed(2)}px, ${dy.toFixed(2)}px, 0) scale(${s.toFixed(4)})`
        }
        if (backdropRef) {
          backdropRef.style.opacity = revealStr
        }
        if (brandTextRef) {
          brandTextRef.style.opacity = revealStr
          brandTextRef.style.transform = `translate3d(0px, ${(-3 * inv).toFixed(2)}px, 0)`
        }
        if (dockedItemsRef) {
          dockedItemsRef.style.opacity = revealStr
          dockedItemsRef.style.transform = `translate3d(0px, ${(-4 * inv).toFixed(2)}px, 0)`
        }
      }

      const setupMotion = () => {
        cancelAnimations()
        phase = "unknown"
        const y = Math.max(0, window.scrollY)
        const anchor = document.getElementById("hero-logo-anchor")

        if (
          currentPage === "download" ||
          !anchor ||
          !slotRef ||
          !headerRef ||
          prefersReducedMotion()
        ) {
          geom = { valid: false, dx0: 0, dy0: 0, s0: 1, s1: 0.25 }
          applyFrame(y)
          return
        }

        const headerRect = headerRef.getBoundingClientRect()
        const slotRect = slotRef.getBoundingClientRect()
        const heroRect = anchor.getBoundingClientRect()

        if (slotRect.width === 0 || heroRect.width === 0) {
          geom = { valid: false, dx0: 0, dy0: 0, s0: 1, s1: 0.25 }
          applyThresholds(y, y > REVEAL_START)
          if (markRef) markRef.style.transform = DOCKED_TRANSFORM
          const reveal = y > REVEAL_START ? "1" : "0"
          if (backdropRef) backdropRef.style.opacity = reveal
          if (brandTextRef) {
            brandTextRef.style.opacity = reveal
            brandTextRef.style.transform = IDENTITY_TRANSFORM
          }
          if (dockedItemsRef) {
            dockedItemsRef.style.opacity = reveal
            dockedItemsRef.style.transform = IDENTITY_TRANSFORM
          }
          return
        }

        const slotTop = slotRect.top - headerRect.top
        const heroDocTop = heroRect.top + y
        geom = {
          valid: true,
          dx0: heroRect.left - slotRect.left,
          dy0: heroDocTop - slotTop,
          s0: heroRect.width / 84,
          s1: slotRect.width / 84,
        }

        if (
          canUseScrollTimeline() &&
          markRef?.animate &&
          backdropRef?.animate &&
          brandTextRef?.animate &&
          dockedItemsRef?.animate
        ) {
          try {
            const ScrollTimelineImpl = getScrollTimelineCtor()!
            const timeline = new ScrollTimelineImpl({
              source: document.documentElement,
              axis: "block",
            })
            clearInlineMotionStyles()
            const startTransform = `translate3d(${geom.dx0.toFixed(2)}px, ${geom.dy0.toFixed(2)}px, 0) scale(${geom.s0.toFixed(4)})`
            const dockOpts: ScrollKeyframeAnimationOptions = {
              timeline,
              rangeStart: "0px",
              rangeEnd: `${DOCK_RANGE}px`,
              easing: "cubic-bezier(0.22, 0.61, 0.36, 1)",
              fill: "both",
            }
            const revealOpts: ScrollKeyframeAnimationOptions = {
              timeline,
              rangeStart: `${REVEAL_START}px`,
              rangeEnd: `${DOCK_RANGE}px`,
              easing: "linear",
              fill: "both",
            }
            activeAnimations = [
              markRef.animate(
                [{ transform: startTransform }, { transform: DOCKED_TRANSFORM }],
                dockOpts
              ),
              backdropRef.animate([{ opacity: 0 }, { opacity: 1 }], revealOpts),
              brandTextRef.animate(
                [
                  { opacity: 0, transform: "translate3d(0px, -3px, 0)" },
                  { opacity: 1, transform: IDENTITY_TRANSFORM },
                ],
                revealOpts
              ),
              dockedItemsRef.animate(
                [
                  { opacity: 0, transform: "translate3d(0px, -4px, 0)" },
                  { opacity: 1, transform: IDENTITY_TRANSFORM },
                ],
                revealOpts
              ),
            ]
            usingScrollTimeline = true
            applyThresholds(y, false)
            return
          } catch {
            cancelAnimations()
          }
        }

        applyFrame(y)
      }

      const scheduleMeasure = () => {
        if (measureRafId) return
        measureRafId = window.requestAnimationFrame(() => {
          measureRafId = 0
          setupMotion()
        })
      }

      const onScroll = () => {
        const y = Math.max(0, window.scrollY)
        if (usingScrollTimeline) {
          applyThresholds(y, false)
          return
        }
        if (y >= DOCK_RANGE && phase === "docked") {
          return
        }
        if (scrollRafId) return
        scrollRafId = window.requestAnimationFrame(() => {
          scrollRafId = 0
          applyFrame(Math.max(0, window.scrollY))
        })
      }

      setupMotion()
      measureRafId = window.requestAnimationFrame(() => {
        measureRafId = 0
        setupMotion()
      })

      let resizeObserver: ResizeObserver | undefined
      if (typeof ResizeObserver !== "undefined") {
        const anchor = document.getElementById("hero-logo-anchor")
        resizeObserver = new ResizeObserver(() => scheduleMeasure())
        if (headerRef) resizeObserver.observe(headerRef)
        if (anchor) resizeObserver.observe(anchor)
      }

      let disposed = false
      const fontsReady = (document as Document & { fonts?: { ready?: Promise<unknown> } }).fonts?.ready
      fontsReady?.then(() => {
        if (!disposed) scheduleMeasure()
      })

      window.addEventListener("scroll", onScroll, { passive: true })
      window.addEventListener("resize", scheduleMeasure, { passive: true })
      return () => {
        disposed = true
        if (scrollRafId) window.cancelAnimationFrame(scrollRafId)
        if (measureRafId) window.cancelAnimationFrame(measureRafId)
        resizeObserver?.disconnect()
        cancelAnimations()
        window.removeEventListener("scroll", onScroll)
        window.removeEventListener("resize", scheduleMeasure)
      }
    }
  )

  return (
    <header
      ref={headerRef}
      class="site-header"
      data-docked="true"
      data-backdrop="visible"
    >
      <div class="site-header-backdrop" aria-hidden="true" ref={backdropRef} />
      <div class="container site-header-inner">
        <a
          ref={brandRef}
          href={homeHref()}
          class="site-brand"
          onClick={(e) => handleSpaNav(e, () => navigateHome())}
        >
          <span class="site-brand-mark-slot" ref={slotRef}>
            <BookCatMark
              class="site-brand-mark"
              ref={(el) => {
                markRef = el
              }}
            />
          </span>
          <span class="site-brand-text" ref={brandTextRef}>
            {copy().brandName}
          </span>
        </a>

        <div class="site-header-right">
          <div class="site-header-docked-items" ref={dockedItemsRef}>
            <Show
              when={page() === "home"}
              fallback={
                <nav class="site-nav-links" aria-label="Page sections">
                  <a
                    href={homeHref()}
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
