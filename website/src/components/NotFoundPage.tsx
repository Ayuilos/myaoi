import { detectVisitorOs } from "../lib/platform"
import {
  downloadPath,
  handleSpaNav,
  homeHref,
  navigateHome,
  navigateToDownloadForOs,
} from "../lib/router"
import { copy } from "../lib/store"

export function NotFoundPage() {
  const visitorOs = detectVisitorOs()

  return (
    <main class="download-page">
      <div class="container download-page-inner">
        <div class="download-hero bento-tile bento-tile-hero download-hero-bento">
          <div class="download-hero-mark">
            <span class="mobile-hero-pill">{copy().notFoundBadge}</span>
          </div>
          <h1 class="download-title">{copy().notFoundTitle}</h1>
          <p class="download-free-body">{copy().notFoundDesc}</p>
        </div>

        <div class="download-page-actions">
          <a
            class="btn btn-primary"
            href={homeHref()}
            onClick={(e) => handleSpaNav(e, () => navigateHome())}
          >
            <span aria-hidden="true">←</span>
            <span>{copy().dlBackHome}</span>
          </a>
          <a
            class="btn"
            href={downloadPath()}
            onClick={(e) => handleSpaNav(e, () => navigateToDownloadForOs(visitorOs))}
          >
            <span>{copy().notFoundDownloadCta}</span>
          </a>
        </div>
      </div>
    </main>
  )
}
