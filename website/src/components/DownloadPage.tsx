import { Button } from "@ui-sdk/solid/button"
import { Tabs, TabsList, TabsPanel, TabsTab } from "@ui-sdk/solid/tabs"
import { createEffect, For, Show } from "solid-js"
import { LLMS_TXT, XATTR_CMD } from "../lib/demoData"
import {
  DOWNLOAD_TARGETS,
  isAutomatedCrawler,
  LINUX_INSTALL_SH_CMD,
  OS_TARGETS,
  preferredTargetForOs,
  triggerFileDownload,
} from "../lib/downloads"
import { isVisitorArchReady, type DesktopOs } from "../lib/platform"
import {
  downloadHref,
  downloadTarget,
  hasExplicitDownloadTarget,
  navigateHome,
  navigateToDownload,
} from "../lib/router"
import { copy, toaster } from "../lib/store"

const OS_LIST: DesktopOs[] = ["macos", "windows", "linux"]

export function DownloadPage() {
  const activeTarget = () => DOWNLOAD_TARGETS[downloadTarget()]
  const activeOs = () => activeTarget().os

  createEffect(
    () => (hasExplicitDownloadTarget() || isVisitorArchReady() ? downloadTarget() : null),
    (targetId) => {
      if (!targetId || isAutomatedCrawler()) return
      if (!hasExplicitDownloadTarget() && typeof window !== "undefined") {
        window.history.replaceState({}, "", downloadHref(targetId))
      }
      triggerFileDownload(DOWNLOAD_TARGETS[targetId].cf)
    }
  )

  const copyText = async (text: string, message: string) => {
    try {
      await navigator.clipboard?.writeText(text)
    } catch {
      // Clipboard may be unavailable in non-secure origins
    }
    toaster.success(message)
  }

  return (
    <main class="download-page">
      <div class="container download-page-inner">
        <div class="download-hero bento-tile bento-tile-hero download-hero-bento">
          <div class="download-hero-mark">
            <span class="mobile-hero-pill">{copy().dlTargetLabel(downloadTarget())}</span>
          </div>

          <h1 class="download-title">{copy().dlPageTitle}</h1>

          <div class="download-retry-row">
            <span>{copy().dlManualPrefix}</span>
            <a
              class="download-alt-link"
              href={activeTarget().cf}
              download={activeTarget().filename}
            >
              {copy().dlManualLink}
            </a>
            <span aria-hidden="true">·</span>
            <a
              class="download-alt-link"
              href={activeTarget().github}
              target="_blank"
              rel="noreferrer"
            >
              {copy().heroGithubFallback}
            </a>
          </div>
        </div>

        <aside class="download-free-notice" aria-label={copy().dlFreeNoticeBadge}>
          <strong class="download-free-title">{copy().dlFreeNoticeBadge}</strong>
          <p class="download-free-body">{copy().dlFreeNoticeBody}</p>
        </aside>

        <Tabs
          value={activeOs()}
          onValueChange={(next) => {
            if (next === "macos" || next === "windows" || next === "linux") {
              if (next !== activeOs()) {
                navigateToDownload(preferredTargetForOs(next))
              }
            }
          }}
        >
          <div class="download-platform-bar download-selector-bento">
            <TabsList class="segment-list" aria-label={copy().dlPlatformTabsLabel}>
              <For each={OS_LIST}>
                {(os) => (
                  <TabsTab value={os} class="segment-tab">
                    {copy().dlOsTabLabel(os)}
                  </TabsTab>
                )}
              </For>
            </TabsList>

            <div class="download-variant-row">
              <For each={OS_TARGETS[activeOs()]}>
                {(id) => (
                  <Button
                    class={
                      downloadTarget() === id
                        ? "btn btn-primary btn-sm"
                        : "btn btn-sm"
                    }
                    onClick={() => navigateToDownload(id)}
                  >
                    <span>{copy().dlTargetLabel(id)}</span>
                  </Button>
                )}
              </For>
            </div>
          </div>

          <TabsPanel value="macos">
            <ol class="download-step-list">
              <li class="download-step-card">
                <span class="download-step-num" aria-hidden="true">
                  1
                </span>
                <div class="download-step-body">
                  <h2 class="download-step-title">{copy().dlStep1Title}</h2>
                  <p class="download-step-desc">{copy().dlStep1Desc}</p>
                </div>
              </li>

              <li class="download-step-card download-step-card-highlight">
                <span class="download-step-num download-step-num-accent" aria-hidden="true">
                  2
                </span>
                <div class="download-step-body">
                  <div class="download-step-head">
                    <span class="miffan-badge">{copy().dlStep2Badge}</span>
                    <h2 class="download-step-title">{copy().dlStep2Title}</h2>
                  </div>
                  <p class="download-step-desc">{copy().dlStep2Desc}</p>

                  <ul class="download-fix-methods">
                    <li>{copy().footerMacHelpStep1}</li>
                    <li>{copy().footerMacHelpStep2}</li>
                  </ul>

                  <div class="download-cmd-box">
                    <code class="download-cmd-code">{XATTR_CMD}</code>
                    <Button
                      class="btn btn-primary btn-sm"
                      onClick={() => copyText(XATTR_CMD, copy().toastCopiedXattr)}
                    >
                      <span>{copy().footerMacHelpCopy}</span>
                    </Button>
                  </div>
                </div>
              </li>

              <li class="download-step-card">
                <span class="download-step-num" aria-hidden="true">
                  3
                </span>
                <div class="download-step-body">
                  <h2 class="download-step-title">{copy().dlStep3Title}</h2>
                  <p class="download-step-desc">{copy().dlStep3Desc}</p>
                </div>
              </li>
            </ol>
          </TabsPanel>

          <TabsPanel value="windows">
            <ol class="download-step-list">
              <li class="download-step-card">
                <span class="download-step-num" aria-hidden="true">
                  1
                </span>
                <div class="download-step-body">
                  <h2 class="download-step-title">{copy().dlWinStep1Title}</h2>
                  <p class="download-step-desc">{copy().dlWinStep1Desc}</p>
                </div>
              </li>

              <li class="download-step-card download-step-card-highlight">
                <span class="download-step-num download-step-num-accent" aria-hidden="true">
                  2
                </span>
                <div class="download-step-body">
                  <div class="download-step-head">
                    <span class="miffan-badge">{copy().dlStep2Badge}</span>
                    <h2 class="download-step-title">{copy().dlWinStep2Title}</h2>
                  </div>
                  <p class="download-step-desc">{copy().dlWinStep2Desc}</p>
                </div>
              </li>

              <li class="download-step-card">
                <span class="download-step-num" aria-hidden="true">
                  3
                </span>
                <div class="download-step-body">
                  <div class="download-step-head">
                    <span class="miffan-badge">{copy().dlWinStep3Badge}</span>
                    <h2 class="download-step-title">{copy().dlWinStep3Title}</h2>
                  </div>
                  <p class="download-step-desc">{copy().dlWinStep3Desc}</p>
                </div>
              </li>
            </ol>
          </TabsPanel>

          <TabsPanel value="linux">
            <ol class="download-step-list">
              <li class="download-step-card download-step-card-highlight">
                <span class="download-step-num download-step-num-accent" aria-hidden="true">
                  1
                </span>
                <div class="download-step-body">
                  <h2 class="download-step-title">{copy().dlLinuxStep1Title}</h2>
                  <p class="download-step-desc">{copy().dlLinuxStep1Desc}</p>
                  <Show when={activeTarget().installCmd}>
                    {(cmd) => (
                      <div class="download-cmd-box">
                        <code class="download-cmd-code">{cmd()}</code>
                        <Button
                          class="btn btn-primary btn-sm"
                          onClick={() => copyText(cmd(), copy().toastCopiedCmd)}
                        >
                          <span>{copy().footerMacHelpCopy}</span>
                        </Button>
                      </div>
                    )}
                  </Show>
                  <p class="download-step-desc" style="margin-top: 12px;">
                    {copy().dlLinuxScriptNote}
                  </p>
                  <div class="download-cmd-box">
                    <code class="download-cmd-code">{LINUX_INSTALL_SH_CMD}</code>
                    <Button
                      class="btn btn-sm"
                      onClick={() => copyText(LINUX_INSTALL_SH_CMD, copy().toastCopiedCmd)}
                    >
                      <span>{copy().dlLinuxCopyScript}</span>
                    </Button>
                  </div>
                </div>
              </li>

              <li class="download-step-card">
                <span class="download-step-num" aria-hidden="true">
                  2
                </span>
                <div class="download-step-body">
                  <div class="download-step-head">
                    <span class="miffan-badge">{copy().dlLinuxStep2Badge}</span>
                    <h2 class="download-step-title">{copy().dlLinuxStep2Title}</h2>
                  </div>
                  <p class="download-step-desc">{copy().dlLinuxStep2Desc}</p>
                </div>
              </li>

              <li class="download-step-card">
                <span class="download-step-num" aria-hidden="true">
                  3
                </span>
                <div class="download-step-body">
                  <h2 class="download-step-title">{copy().dlLinuxStep3Title}</h2>
                  <p class="download-step-desc">{copy().dlLinuxStep3Desc}</p>
                </div>
              </li>
            </ol>
          </TabsPanel>
        </Tabs>

        <section class="download-all-packages" aria-label={copy().dlAllPackagesTitle}>
          <h2 class="download-all-packages-title">{copy().dlAllPackagesTitle}</h2>
          <div class="download-pkg-grid">
            <For each={OS_LIST}>
              {(os) => (
                <div class="download-pkg-group">
                  <h3 class="download-pkg-group-title">{copy().dlOsTabLabel(os)}</h3>
                  <ul class="download-pkg-list">
                    <For each={OS_TARGETS[os]}>
                      {(id) => (
                        <li>
                          <a
                            class="download-pkg-link"
                            href={DOWNLOAD_TARGETS[id].cf}
                            download={DOWNLOAD_TARGETS[id].filename}
                          >
                            {DOWNLOAD_TARGETS[id].filename}
                          </a>
                        </li>
                      )}
                    </For>
                  </ul>
                </div>
              )}
            </For>
          </div>
        </section>

        <div class="download-page-actions">
          <Button class="btn" onClick={() => navigateHome()}>
            <span aria-hidden="true">←</span>
            <span>{copy().dlBackHome}</span>
          </Button>
          <Button
            class="btn btn-ghost"
            onClick={() => copyText(LLMS_TXT, copy().toastCopiedLlms)}
          >
            <span>{copy().s5CopyLlms}</span>
          </Button>
        </div>
      </div>
    </main>
  )
}
