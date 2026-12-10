import { Button } from "@ui-sdk/solid/button"
import { Tabs, TabsList, TabsPanel, TabsTab } from "@ui-sdk/solid/tabs"
import { For, Show } from "solid-js"
import { HERO_SENTENCES, type SlotId } from "../lib/demoData"
import {
  defaultTargetForOs,
  DOWNLOAD_TARGETS,
  type DownloadTargetId,
} from "../lib/downloads"
import { detectVisitorOs } from "../lib/platform"
import { downloadHref, handleSpaNav, navigateToDownload } from "../lib/router"
import {
  activeSentenceId,
  copy,
  currentSpotlightOutput,
  openSpotlightWith,
  replaceActiveHeroSentence,
  replacedSentenceIds,
  restoreActiveHeroSentence,
  selectHeroSentence,
  setSpotlightTab,
  slotLabel,
  slotOrder,
  spotlightSource,
  spotlightTab,
  toaster,
} from "../lib/store"
import { BookCatMark } from "./BookCatMark"

export function HeroPlayground() {
  const visitorOs = detectVisitorOs()
  const primaryTarget = defaultTargetForOs(visitorOs)
  const altTarget: DownloadTargetId =
    visitorOs === "windows"
      ? "win-arm64"
      : visitorOs === "linux"
        ? "linux-rpm-amd64"
        : "mac-amd64"
  const otherOsTarget: DownloadTargetId =
    visitorOs === "macos" ? "win-amd64" : "mac-arm64"
  const altLabel = () =>
    visitorOs === "windows"
      ? copy().heroWinArm
      : visitorOs === "linux"
        ? copy().heroLinuxRpm
        : copy().heroIntelMac

  const isReplaced = () => Boolean(replacedSentenceIds()[activeSentenceId()])

  const copyResult = async () => {
    const out = currentSpotlightOutput()
    const text =
      spotlightTab() === "parallel"
        ? `${out.primary}\n\n${out.points.map((p) => `- ${p}`).join("\n")}`
        : out.primary
    try {
      await navigator.clipboard?.writeText(text)
    } catch {
      // Clipboard may be unavailable in non-secure contexts
    }
    toaster.success(copy().toastCopiedResult)
  }

  return (
    <section id="top" class="hero-section">
      <div class="container hero-grid">
        <div class="hero-copy">
          <h1 class="hero-title">{copy().heroTitle}</h1>
          <p class="hero-subtitle">{copy().heroSubtitle}</p>
          <div class="hero-cta-wrap">
            <Button
              class="btn btn-primary hero-cta"
              render={(props) => (
                <a
                  {...props}
                  href={downloadHref(primaryTarget)}
                  onClick={(e) => handleSpaNav(e, () => navigateToDownload(primaryTarget))}
                />
              )}
            >
              <span>{copy().heroCtaForOs(visitorOs)}</span>
            </Button>
            <div class="download-fallback-row">
              <a
                class="download-alt-link"
                href={downloadHref(altTarget)}
                onClick={(e) => handleSpaNav(e, () => navigateToDownload(altTarget))}
              >
                {altLabel()}
              </a>
              <span aria-hidden="true">·</span>
              <a
                class="download-alt-link"
                href={downloadHref(otherOsTarget)}
                onClick={(e) => handleSpaNav(e, () => navigateToDownload(otherOsTarget))}
              >
                {copy().heroOtherPlatforms(visitorOs)}
              </a>
              <span aria-hidden="true">·</span>
              <a
                class="download-alt-link"
                href={DOWNLOAD_TARGETS[primaryTarget].github}
                target="_blank"
                rel="noreferrer"
              >
                {copy().heroGithubFallback}
              </a>
            </div>
            <p class="hero-meta">{copy().heroMeta}</p>
            <span class="mobile-desktop-pill">
              <span class="mobile-desktop-dot" aria-hidden="true" />
              <span>{copy().mobileDesktopNotice}</span>
            </span>
          </div>
        </div>

        <div class="hero-playground">
          <div class="spotlight-card">
            <Tabs
              value={spotlightTab()}
              onValueChange={(next) => {
                if (next) setSpotlightTab(next as SlotId)
              }}
            >
              <div class="spotlight-topbar">
                <TabsList class="spotlight-tabs-list" aria-label={copy().spotlightTitle}>
                  <For each={slotOrder()}>
                    {(slot) => (
                      <TabsTab value={slot} class="tab-pill">
                        {slotLabel(slot)}
                      </TabsTab>
                    )}
                  </For>
                </TabsList>
                <span class="spotlight-engine-tag">{copy().spotlightBadge}</span>
              </div>

              <div class="spotlight-source-row">
                <span class="spotlight-source-text">{spotlightSource()}</span>
                <span class="kbd">⌥M</span>
              </div>

              <For each={slotOrder()}>
                {(slot) => (
                  <TabsPanel value={slot} class="spotlight-result">
                    <Show
                      when={slot === "parallel"}
                      fallback={<div>{currentSpotlightOutput().primary}</div>}
                    >
                      <div class="spotlight-split-mini">
                        <div class="spotlight-split-col">
                          <span class="spotlight-split-label">{copy().s1BranchA}</span>
                          <div>{currentSpotlightOutput().primary}</div>
                        </div>
                        <div class="spotlight-split-col">
                          <span class="spotlight-split-label">{copy().s1BranchB}</span>
                          <ul class="spotlight-bullets">
                            <For each={currentSpotlightOutput().points}>
                              {(point) => <li>{point}</li>}
                            </For>
                          </ul>
                        </div>
                      </div>
                    </Show>
                  </TabsPanel>
                )}
              </For>
            </Tabs>

            <div class="spotlight-footer">
              <div class="spotlight-footer-group">
                <Button class="btn btn-ghost btn-sm" onClick={copyResult}>
                  <kbd class="kbd">⌘C</kbd>
                  <span>{copy().spotlightCopyResult}</span>
                </Button>
                <Button
                  class="btn btn-ghost btn-sm"
                  onClick={() =>
                    isReplaced() ? restoreActiveHeroSentence() : replaceActiveHeroSentence()
                  }
                >
                  <kbd class="kbd">⌘↵</kbd>
                  <span>
                    {isReplaced()
                      ? copy().spotlightRestoreInPage
                      : copy().spotlightReplaceInPage}
                  </span>
                </Button>
              </div>
              <Button
                class="btn btn-ghost btn-sm"
                onClick={() => openSpotlightWith(spotlightSource(), spotlightTab())}
              >
                <kbd class="kbd">⌥M</kbd>
                <span>{copy().navTryPanel}</span>
              </Button>
            </div>
          </div>

          <article class="doc-specimen" aria-label={copy().docTitle}>
            <div class="doc-specimen-header">
              <span>{copy().docTitle}</span>
              <span>{copy().docTapHint}</span>
            </div>
            <div class="doc-specimen-body">
              <p class="doc-paragraph">
                <For each={HERO_SENTENCES.slice(0, 2)}>
                  {(sentence) => {
                    const active = () => activeSentenceId() === sentence.id
                    const replaced = () => Boolean(replacedSentenceIds()[sentence.id])
                    return (
                      <>
                        <span
                          class="specimen-sentence"
                          data-active={active() ? "true" : "false"}
                          data-replaced={replaced() ? "true" : "false"}
                          onClick={() => selectHeroSentence(sentence.id)}
                        >
                          {replaced() ? sentence.zh : sentence.en}
                        </span>
                        <Show when={active()}>
                          <Button
                            class="inline-cat-trigger"
                            aria-label={copy().floatingTriggerLabel}
                            onClick={() => openSpotlightWith(sentence.en, spotlightTab())}
                          >
                            <BookCatMark />
                          </Button>
                        </Show>{" "}
                      </>
                    )
                  }}
                </For>
              </p>
              <p class="doc-paragraph">
                <For each={HERO_SENTENCES.slice(2)}>
                  {(sentence) => {
                    const active = () => activeSentenceId() === sentence.id
                    const replaced = () => Boolean(replacedSentenceIds()[sentence.id])
                    return (
                      <>
                        <span
                          class="specimen-sentence"
                          data-active={active() ? "true" : "false"}
                          data-replaced={replaced() ? "true" : "false"}
                          onClick={() => selectHeroSentence(sentence.id)}
                        >
                          {replaced() ? sentence.zh : sentence.en}
                        </span>
                        <Show when={active()}>
                          <Button
                            class="inline-cat-trigger"
                            aria-label={copy().floatingTriggerLabel}
                            onClick={() => openSpotlightWith(sentence.en, spotlightTab())}
                          >
                            <BookCatMark />
                          </Button>
                        </Show>{" "}
                      </>
                    )
                  }}
                </For>
              </p>
            </div>
          </article>

          <p class="hero-hint-caption">{copy().heroHint}</p>
        </div>
      </div>
    </section>
  )
}
