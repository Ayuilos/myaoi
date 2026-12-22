import { Button } from "@ui-sdk/solid/button"
import { Tabs, TabsList, TabsPanel, TabsTab } from "@ui-sdk/solid/tabs"
import { For, Show } from "solid-js"
import { heroSentencesForOs, type SlotId } from "../lib/demoData"
import {
  DOWNLOAD_TARGETS,
  preferredTargetForOs,
  type DownloadTargetId,
} from "../lib/downloads"
import { detectVisitorArch, detectVisitorOs, shortcutsForOs } from "../lib/platform"
import {
  downloadHref,
  handleSpaNav,
  navigateToDownload,
  navigateToDownloadForOs,
} from "../lib/router"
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
  const shortcuts = shortcutsForOs(visitorOs)
  const sentences = heroSentencesForOs(visitorOs)
  const primaryTarget = () => preferredTargetForOs(visitorOs)
  const visitorArch = () => detectVisitorArch(visitorOs)
  const altTarget = (): DownloadTargetId => {
    if (visitorOs === "windows") {
      return visitorArch() === "arm64" ? "win-amd64" : "win-arm64"
    }
    if (visitorOs === "linux") {
      if (primaryTarget().startsWith("linux-rpm-")) {
        return visitorArch() === "arm64" ? "linux-deb-arm64" : "linux-deb-amd64"
      }
      return visitorArch() === "arm64" ? "linux-rpm-arm64" : "linux-rpm-amd64"
    }
    return visitorArch() === "amd64" ? "mac-arm64" : "mac-amd64"
  }
  const otherOsTarget = (): DownloadTargetId =>
    visitorOs === "macos" ? preferredTargetForOs("windows") : preferredTargetForOs("macos")
  const altLabel = () => {
    if (visitorOs === "windows") {
      return visitorArch() === "arm64" ? copy().heroWinX64 : copy().heroWinArm
    }
    if (visitorOs === "linux") {
      return primaryTarget().startsWith("linux-rpm-") ? copy().heroLinuxDeb : copy().heroLinuxRpm
    }
    return visitorArch() === "amd64" ? copy().heroAppleSiliconMac : copy().heroIntelMac
  }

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
    <section id="top" class="apple-band apple-band-neutral hero-band">
      <div class="container">
        <div class="hero-centered-intro">
          <div id="hero-logo-anchor" class="hero-logo-anchor" aria-hidden="true" />

          <div class="hero-eyebrow">
            <span>{copy().heroEyebrow}</span>
            <span class="swatch-tri" aria-hidden="true">
              <span class="sw-ink" />
              <span class="sw-sky" />
              <span class="sw-kaki" />
            </span>
          </div>

          <h1 class="hero-title">{copy().heroTitle}</h1>
          <p class="hero-subtitle">{copy().heroSubtitle}</p>

          <div class="hero-cta-row">
            <Button
              class="btn btn-primary hero-cta"
              render={(props) => (
                <a
                  {...props}
                  href={downloadHref(primaryTarget())}
                  onClick={(e) => handleSpaNav(e, () => navigateToDownloadForOs(visitorOs))}
                />
              )}
            >
              <span>{copy().heroCtaForOs(visitorOs)}</span>
            </Button>
            <a class="hero-explore-link" href="#studio">
              {copy().heroExploreStudio}
            </a>
          </div>

          <div class="download-fallback-row">
            <a
              class="download-alt-link"
              href={downloadHref(altTarget())}
              onClick={(e) => handleSpaNav(e, () => navigateToDownload(altTarget()))}
            >
              {altLabel()}
            </a>
            <span aria-hidden="true">·</span>
            <a
              class="download-alt-link"
              href={downloadHref(otherOsTarget())}
              onClick={(e) => handleSpaNav(e, () => navigateToDownload(otherOsTarget()))}
            >
              {copy().heroOtherPlatforms(visitorOs)}
            </a>
            <span aria-hidden="true">·</span>
            <a
              class="download-alt-link"
              href={DOWNLOAD_TARGETS[primaryTarget()].github}
              target="_blank"
              rel="noreferrer"
            >
              {copy().heroGithubFallback}
            </a>
          </div>

          <p class="hero-meta">{copy().heroMeta}</p>
        </div>

        <div class="hero-cerulean-stage">
          <img
            class="hero-stage-bg"
            src="/art/cerulean-sky.jpg"
            alt=""
            aria-hidden="true"
          />

          <div class="hero-stage-col">
            <div class="spotlight-card hero-glass-panel">
              <Tabs
                value={spotlightTab()}
                onValueChange={(next) => {
                  if (next) setSpotlightTab(next as SlotId)
                }}
              >
                <div class="spotlight-topbar">
                  <div class="spotlight-tabs-wrap">
                    <BookCatMark class="panel-inline-mark" />
                    <TabsList class="spotlight-tabs-list" aria-label={copy().spotlightTitle}>
                      <For each={slotOrder()}>
                        {(slot) => (
                          <TabsTab value={slot} class="tab-pill">
                            {slotLabel(slot)}
                          </TabsTab>
                        )}
                      </For>
                    </TabsList>
                  </div>
                  <span class="spotlight-engine-tag">{copy().spotlightBadge}</span>
                </div>

                <div class="spotlight-source-row">
                  <span class="spotlight-source-text">{spotlightSource()}</span>
                  <kbd class="kbd">{shortcuts.panel}</kbd>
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
                    <kbd class="kbd">{shortcuts.copy}</kbd>
                    <span>{copy().spotlightCopyResult}</span>
                  </Button>
                  <Button
                    class="btn btn-cerulean btn-sm"
                    onClick={() =>
                      isReplaced() ? restoreActiveHeroSentence() : replaceActiveHeroSentence()
                    }
                  >
                    <kbd class="kbd">{shortcuts.replace}</kbd>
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
                  <kbd class="kbd">{shortcuts.panel}</kbd>
                  <span>{copy().navTryPanel}</span>
                </Button>
              </div>
            </div>
          </div>

          <div class="hero-stage-col">
            <article class="doc-specimen" aria-label={copy().docTitle}>
              <div class="doc-specimen-header">
                <span class="doc-dots" aria-hidden="true">
                  <span />
                  <span />
                  <span />
                </span>
                <span>{copy().docTapHint}</span>
              </div>
              <div class="doc-specimen-body">
                <p class="doc-paragraph">
                  <For each={sentences.slice(0, 2)}>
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
                  <For each={sentences.slice(2)}>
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
              <p class="hero-hint-caption">{copy().heroHint}</p>
            </article>
          </div>
        </div>
      </div>
    </section>
  )
}
