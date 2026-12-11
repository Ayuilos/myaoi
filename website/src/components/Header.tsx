import { Button } from "@ui-sdk/solid/button"
import { Toggle } from "@ui-sdk/solid/toggle"
import { GITHUB_URL } from "../lib/demoData"
import { defaultTargetForOs } from "../lib/downloads"
import { detectVisitorOs, shortcutsForOs } from "../lib/platform"
import {
  downloadHref,
  handleSpaNav,
  navigateHome,
  navigateToDownload,
} from "../lib/router"
import {
  copy,
  locale,
  openSpotlightWith,
  setTheme,
  theme,
  toggleLocale,
} from "../lib/store"
import { BookCatMark } from "./BookCatMark"

export function Header() {
  const visitorOs = detectVisitorOs()
  const primaryTarget = defaultTargetForOs(visitorOs)
  const shortcuts = shortcutsForOs(visitorOs)

  return (
    <header class="site-header">
      <div class="container header-inner">
        <a
          href="/"
          class="brand-lockup"
          onClick={(e) => handleSpaNav(e, () => navigateHome())}
        >
          <span class="brand-icon-badge">
            <BookCatMark class="brand-mark" />
          </span>
          <span>{copy().brandName}</span>
        </a>

        <div class="header-actions">
          <Button
            class="btn header-trigger-pill"
            onClick={() => openSpotlightWith()}
          >
            <kbd class="kbd">{shortcuts.panel}</kbd>
            <span>{copy().navTryPanel}</span>
          </Button>

          <Button
            class="btn btn-ghost btn-sm"
            aria-label={copy().navLangLabel}
            onClick={() => toggleLocale()}
          >
            <span>{locale() === "zh" ? "中 / EN" : "EN / 中"}</span>
          </Button>

          <Toggle
            class="btn btn-ghost btn-icon"
            pressed={theme() === "dark"}
            onPressedChange={(pressed) => setTheme(pressed ? "dark" : "light")}
            aria-label={theme() === "dark" ? copy().navThemeLight : copy().navThemeDark}
          >
            {() =>
              theme() === "dark" ? (
                <svg
                  width="17"
                  height="17"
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
                  width="17"
                  height="17"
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

          <Button
            class="btn btn-ghost btn-icon"
            aria-label={copy().navGithub}
            render={(props) => (
              <a {...props} href={GITHUB_URL} target="_blank" rel="noreferrer" />
            )}
          >
            <svg
              width="17"
              height="17"
              viewBox="0 0 24 24"
              fill="currentColor"
              aria-hidden="true"
            >
              <path d="M12 2C6.48 2 2 6.58 2 12.26c0 4.53 2.87 8.37 6.84 9.73.5.09.68-.22.68-.49 0-.24-.01-.88-.01-1.72-2.78.62-3.37-1.37-3.37-1.37-.45-1.18-1.11-1.49-1.11-1.49-.91-.64.07-.63.07-.63 1 .07 1.53 1.06 1.53 1.06.89 1.56 2.34 1.11 2.91.85.09-.66.35-1.11.63-1.37-2.22-.26-4.56-1.14-4.56-5.08 0-1.12.39-2.04 1.03-2.76-.1-.26-.45-1.3.1-2.71 0 0 .84-.28 2.75 1.05a9.35 9.35 0 0 1 5 0c1.91-1.33 2.75-1.05 2.75-1.05.55 1.41.2 2.45.1 2.71.64.72 1.03 1.64 1.03 2.76 0 3.95-2.34 4.82-4.57 5.07.36.32.68.94.68 1.9 0 1.37-.01 2.48-.01 2.82 0 .27.18.59.69.49A10.26 10.26 0 0 0 22 12.26C22 6.58 17.52 2 12 2Z" />
            </svg>
          </Button>

          <Button
            class="btn btn-primary header-download-cta"
            render={(props) => (
              <a
                {...props}
                href={downloadHref(primaryTarget)}
                onClick={(e) => handleSpaNav(e, () => navigateToDownload(primaryTarget))}
              />
            )}
          >
            <span>{copy().navDownloadForOs(visitorOs)}</span>
          </Button>
        </div>
      </div>
    </header>
  )
}
