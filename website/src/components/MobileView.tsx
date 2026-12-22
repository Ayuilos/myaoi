import { Button } from "@ui-sdk/solid/button"
import { For } from "solid-js"
import { LICENSE_URL, LLMS_TXT } from "../lib/demoData"
import {
  DOWNLOADS,
  MIFFAN_SITE_URL,
  preferredTargetForOs,
  SITE_URL,
} from "../lib/downloads"
import { detectVisitorOs } from "../lib/platform"
import { downloadHref, handleSpaNav, navigateToDownloadForOs } from "../lib/router"
import type { MobileFeatureId } from "../lib/i18n"
import { copy, toaster } from "../lib/store"
import { BookCatMark } from "./BookCatMark"
import { RiceBowlMark } from "./RiceBowlMark"
import { TeaserFilmPlayer } from "./TeaserFilmSection"

function FeatureIcon(props: { id: MobileFeatureId }) {
  switch (props.id) {
    case "select":
      return (
        <svg
          width="20"
          height="20"
          viewBox="0 0 24 24"
          fill="none"
          stroke="currentColor"
          stroke-width="1.8"
          stroke-linecap="round"
          stroke-linejoin="round"
          aria-hidden="true"
        >
          <path d="M5 4h14" />
          <path d="M12 4v16" />
          <path d="M9 20h6" />
          <rect x="15" y="11" width="6" height="5" rx="1" stroke-dasharray="2 2" />
        </svg>
      )
    case "split":
      return (
        <svg
          width="20"
          height="20"
          viewBox="0 0 24 24"
          fill="none"
          stroke="currentColor"
          stroke-width="1.8"
          stroke-linecap="round"
          stroke-linejoin="round"
          aria-hidden="true"
        >
          <rect width="18" height="18" x="3" y="3" rx="2.5" />
          <path d="M12 3v18" />
        </svg>
      )
    case "privacy":
      return (
        <svg
          width="20"
          height="20"
          viewBox="0 0 24 24"
          fill="none"
          stroke="currentColor"
          stroke-width="1.8"
          stroke-linecap="round"
          stroke-linejoin="round"
          aria-hidden="true"
        >
          <path d="M20 13c0 5-3.5 7.5-7.66 8.95a1 1 0 0 1-.67-.01C7.5 20.5 4 18 4 13V6a1 1 0 0 1 1-1c2 0 4.5-1.2 6.24-2.72a1.17 1.17 0 0 1 1.52 0C14.51 3.81 17 5 19 5a1 1 0 0 1 1 1z" />
        </svg>
      )
    case "ocr":
      return (
        <svg
          width="20"
          height="20"
          viewBox="0 0 24 24"
          fill="none"
          stroke="currentColor"
          stroke-width="1.8"
          stroke-linecap="round"
          stroke-linejoin="round"
          aria-hidden="true"
        >
          <path d="M3 7V5a2 2 0 0 1 2-2h2" />
          <path d="M17 3h2a2 2 0 0 1 2 2v2" />
          <path d="M21 17v2a2 2 0 0 1-2 2h-2" />
          <path d="M7 21H5a2 2 0 0 1-2-2v-2" />
          <path d="M8 12h8" />
        </svg>
      )
  }
}

export function MobileView() {
  const copyText = async (text: string, message: string) => {
    try {
      await navigator.clipboard?.writeText(text)
    } catch {
      // Clipboard may be unavailable in non-secure origins
    }
    toaster.success(message)
  }

  return (
    <>
      <main class="mobile-main">
        <section class="container mobile-hero">
          <div class="bento-tile bento-tile-hero mobile-hero-bento mobile-hero-inner">
            <span class="mobile-hero-pill">{copy().mobileDesktopNotice}</span>
            <h1 class="mobile-hero-title">{copy().heroTitle}</h1>
            <p class="mobile-hero-subtitle">{copy().heroSubtitle}</p>

            <Button
              class="btn btn-apricot mobile-full-cta"
              onClick={() => copyText(SITE_URL, copy().mobileCopiedSiteUrl)}
            >
              <svg
                width="16"
                height="16"
                viewBox="0 0 24 24"
                fill="none"
                stroke="currentColor"
                stroke-width="2"
                stroke-linecap="round"
                stroke-linejoin="round"
                aria-hidden="true"
              >
                <rect width="14" height="14" x="8" y="8" rx="2" ry="2" />
                <path d="M4 16c-1.1 0-2-.9-2-2V4c0-1.1.9-2 2-2h10c1.1 0 2 .9 2 2" />
              </svg>
              <span>{copy().mobileCopySiteUrl}</span>
            </Button>

            <p class="mobile-packages-row">
              <a
                class="download-alt-link"
                href={downloadHref(preferredTargetForOs(detectVisitorOs()))}
                onClick={(e) =>
                  handleSpaNav(e, () => navigateToDownloadForOs(detectVisitorOs()))
                }
              >
                {copy().mobileDirectDownload}
              </a>
              <span aria-hidden="true"> · </span>
              <a
                class="download-alt-link"
                href={DOWNLOADS.githubReleasesPage}
                target="_blank"
                rel="noreferrer"
              >
                {copy().heroGithubFallback}
              </a>
            </p>
          </div>
        </section>

        <section class="container mobile-teaser-section" aria-label={copy().filmTitle}>
          <TeaserFilmPlayer compact />
        </section>

        <section class="mobile-miffan-section" aria-label={copy().miffanTitle}>
          <div class="container">
            <div class="miffan-card">
              <span class="miffan-badge">{copy().miffanBadge}</span>
              <div class="miffan-body">
                <div class="miffan-icon-box">
                  <RiceBowlMark class="miffan-rice-svg" />
                </div>
                <div class="miffan-copy">
                  <h2 class="miffan-title">{copy().miffanTitle}</h2>
                  <p class="miffan-desc">{copy().miffanDesc}</p>
                </div>
              </div>
              <Button
                class="btn miffan-cta"
                render={(props) => (
                  <a
                    {...props}
                    href={MIFFAN_SITE_URL}
                    target="_blank"
                    rel="noreferrer"
                  />
                )}
              >
                <span>{copy().miffanCta}</span>
              </Button>
            </div>
          </div>
        </section>

        <section class="mobile-features-section">
          <div class="container">
            <div class="mobile-feature-list">
              <For each={copy().mobileFeatures}>
                {(item) => (
                  <article class="mobile-feature-item">
                    <div class="mobile-feature-icon">
                      <FeatureIcon id={item.id} />
                    </div>
                    <div class="mobile-feature-copy">
                      <h2 class="mobile-feature-title">{item.title}</h2>
                      <p class="mobile-feature-desc">{item.desc}</p>
                    </div>
                  </article>
                )}
              </For>
            </div>
          </div>
        </section>

        <section class="container mobile-ai-section">
          <div class="bento-tile bento-tile-wine mobile-ai-row">
            <span class="mobile-ai-label">{copy().s5Title}</span>
            <Button
              class="btn btn-apricot btn-sm"
              onClick={() => copyText(LLMS_TXT, copy().toastCopiedLlms)}
            >
              <span>{copy().s5CopyLlms}</span>
            </Button>
          </div>
        </section>
      </main>

      <footer class="mobile-footer">
        <div class="container mobile-footer-inner">
          <div class="brand-lockup">
            <span class="brand-icon-badge">
              <BookCatMark class="brand-mark" />
            </span>
            <span>{copy().footerBrand}</span>
          </div>
          <p class="footer-legal">
            <a href={LICENSE_URL} target="_blank" rel="noreferrer">
              {copy().footerLegal}
            </a>
          </p>
        </div>
      </footer>
    </>
  )
}
