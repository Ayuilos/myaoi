import { Button } from "@ui-sdk/solid/button"
import { Toast, ToastDescription, ToastRegion, ToastTitle } from "@ui-sdk/solid/toast"
import { createEffect, createSignal, Show } from "solid-js"
import { AgentBentoSection, SiteFooter } from "./components/AgentAndFooterSection"
import { AppearanceStudioSection } from "./components/AppearanceStudioSection"
import { BentoHighlightsRow } from "./components/BentoHighlightsRow"
import { BookCatMark } from "./components/BookCatMark"
import { DownloadPage } from "./components/DownloadPage"
import { FreezeOcrAndTraceSection } from "./components/FreezeOcrAndTraceSection"
import { FreezeOcrOverlay } from "./components/FreezeOcrOverlay"
import { Header } from "./components/Header"
import { HeroPlayground } from "./components/HeroPlayground"
import { MobileView } from "./components/MobileView"
import { NotFoundPage } from "./components/NotFoundPage"
import { PipelineStudioSection } from "./components/PipelineStudioSection"
import { PrivacyXRaySection } from "./components/PrivacyXRaySection"
import { SpotlightDialog } from "./components/SpotlightDialog"
import { TeaserFilmSection } from "./components/TeaserFilmSection"
import {
  activeSentenceId,
  applyThemeToDom,
  copy,
  freezeOpen,
  locale,
  openSpotlightWith,
  replaceActiveHeroSentence,
  replacedSentenceIds,
  restoreActiveHeroSentence,
  setFreezeOpen,
  setSpotlightOpen,
  setSpotlightTab,
  slotOrder,
  spotlightOpen,
  theme,
  toaster,
} from "./lib/store"
import { page } from "./lib/router"
import { syncDocumentSeo } from "./lib/seo"
import { createIsMobile } from "./lib/viewport"

export function App() {
  const isMobile = createIsMobile()
  const [selectionPopup, setSelectionPopup] = createSignal<{
    text: string
    x: number
    y: number
  } | null>(null)

  createEffect(
    () => theme(),
    (currentTheme) => {
      applyThemeToDom(currentTheme)
    }
  )

  createEffect(
    () => [page(), locale()] as const,
    ([currentPage, currentLocale]) => {
      syncDocumentSeo(currentPage, currentLocale)
    }
  )

  createEffect(
    () => isMobile(),
    (mobile) => {
      if (mobile) {
        setSelectionPopup(null)
        return
      }

      const onKeyDown = (event: KeyboardEvent) => {
        const target = event.target as HTMLElement | null
        const inEditable =
          target?.tagName === "TEXTAREA" ||
          target?.tagName === "INPUT" ||
          target?.isContentEditable

        if (event.altKey && event.shiftKey && event.code === "KeyM") {
          event.preventDefault()
          setSpotlightOpen(false)
          setFreezeOpen((open) => !open)
          return
        }

        if (event.altKey && !event.shiftKey && event.code === "KeyM") {
          event.preventDefault()
          if (freezeOpen()) setFreezeOpen(false)
          const selected = window.getSelection?.()?.toString().trim() ?? ""
          if (spotlightOpen() && !selected) {
            setSpotlightOpen(false)
          } else {
            openSpotlightWith(selected || undefined)
          }
          return
        }

        if ((event.metaKey || event.ctrlKey) && event.key === "Enter" && spotlightOpen()) {
          event.preventDefault()
          if (replacedSentenceIds()[activeSentenceId()]) {
            restoreActiveHeroSentence()
          } else {
            replaceActiveHeroSentence()
          }
          setSpotlightOpen(false)
          return
        }

        if ((event.metaKey || event.ctrlKey) && !inEditable && ["1", "2", "3", "4"].includes(event.key)) {
          const idx = Number(event.key) - 1
          const slot = slotOrder()[idx]
          if (slot && spotlightOpen()) {
            event.preventDefault()
            setSpotlightTab(slot)
          }
          return
        }

        if ((event.metaKey || event.ctrlKey) && event.key.toLowerCase() === "y" && !inEditable) {
          event.preventDefault()
          document.getElementById("session-trace")?.scrollIntoView({ behavior: "smooth" })
        }
      }

      const onMouseUp = () => {
        const sel = window.getSelection?.()
        const text = sel?.toString().trim() ?? ""
        if (!sel || text.length < 4 || sel.rangeCount === 0) {
          setSelectionPopup(null)
          return
        }
        const rect = sel.getRangeAt(0).getBoundingClientRect()
        if (rect.width === 0 && rect.height === 0) {
          setSelectionPopup(null)
          return
        }
        setSelectionPopup({
          text: text.slice(0, 280),
          x: Math.max(80, Math.min(window.innerWidth - 80, rect.left + rect.width / 2)),
          y: Math.max(64, rect.top),
        })
      }

      window.addEventListener("keydown", onKeyDown)
      document.addEventListener("mouseup", onMouseUp)
      return () => {
        window.removeEventListener("keydown", onKeyDown)
        document.removeEventListener("mouseup", onMouseUp)
      }
    }
  )

  createEffect(
    () => true,
    () => () => toaster.dismiss()
  )

  return (
    <div class="site-shell">
      <Header />

      <Show
        when={page() === "home"}
        fallback={
          <Show when={page() === "download"} fallback={<NotFoundPage />}>
            <DownloadPage />
          </Show>
        }
      >
        <Show when={!isMobile()} fallback={<MobileView />}>
          <main class="apple-main">
            <HeroPlayground />
            <TeaserFilmSection />
            <AppearanceStudioSection />
            <div class="apple-band apple-band-neutral">
              <div class="container bento-grid">
                <BentoHighlightsRow />
                <PipelineStudioSection />
                <PrivacyXRaySection />
                <FreezeOcrAndTraceSection />
              </div>
            </div>
            <div class="apple-band apple-band-white">
              <div class="container">
                <AgentBentoSection />
              </div>
            </div>
          </main>
          <SiteFooter />

          <Show when={selectionPopup()}>
            {(popup) => (
              <Button
                class="selection-floater"
                style={{ left: `${popup().x}px`, top: `${popup().y}px` }}
                aria-label={copy().floatingTriggerLabel}
                onClick={() => {
                  const text = popup().text
                  setSelectionPopup(null)
                  openSpotlightWith(text, "translate")
                }}
              >
                <BookCatMark />
                <span>{copy().tabTranslate}</span>
              </Button>
            )}
          </Show>

          <SpotlightDialog />
          <FreezeOcrOverlay />
        </Show>
      </Show>

      <ToastRegion toaster={toaster}>
        {() => (
          <Toast class="site-toast">
            <div>
              <ToastTitle />
              <ToastDescription />
            </div>
          </Toast>
        )}
      </ToastRegion>
    </div>
  )
}
