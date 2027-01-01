import { Button } from "@ui-sdk/solid/button"
import {
  Popover,
  PopoverClose,
  PopoverContent,
  PopoverDescription,
  PopoverTitle,
  PopoverTrigger,
} from "@ui-sdk/solid/popover"
import { Tabs, TabsList, TabsPanel, TabsTab } from "@ui-sdk/solid/tabs"
import { createSignal } from "solid-js"
import {
  CLI_SNIPPET,
  GITHUB_URL,
  LICENSE_URL,
  LLMS_TXT,
  MCP_SNIPPET,
  XATTR_CMD,
} from "../lib/demoData"
import {
  DOWNLOADS,
  MIFFAN_SITE_URL,
  preferredTargetForOs,
  SHOWCASE_TAG,
} from "../lib/downloads"
import {
  alternateLocaleHref,
  downloadHref,
  handleSpaNav,
  navigateToDownloadForOs,
} from "../lib/router"
import { appendTrace, copy, locale, toaster, toggleLocale } from "../lib/store"
import { BookCatMark } from "./BookCatMark"

async function copyText(text: string, message: string, traceLabel?: string) {
  try {
    await navigator.clipboard?.writeText(text)
  } catch {
    // Clipboard may be unavailable in non-secure contexts
  }
  if (traceLabel) {
    appendTrace(traceLabel, 0, 12)
  }
  toaster.success(message)
}

export function AgentBentoSection() {
  const [cliTab, setCliTab] = createSignal<"cli" | "mcp">("cli")

  return (
    <div class="bento-grid">
      <section id="agents" class="bento-tile bento-tile-dark bento-span-5 bento-agent-tile">
        <div class="chapter-kicker">llms.txt · CLI &amp; MCP</div>
        <h2 class="section-title">{copy().s5Title}</h2>
        <p class="section-desc">{copy().s5Desc}</p>
        <div>
          <Button
            class="btn btn-light-solid"
            onClick={() => copyText(LLMS_TXT, copy().toastCopiedLlms, "复制 llms.txt")}
          >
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
              <rect width="14" height="14" x="8" y="8" rx="2" ry="2" />
              <path d="M4 16c-1.1 0-2-.9-2-2V4c0-1.1.9-2 2-2h10c1.1 0 2 .9 2 2" />
            </svg>
            <span>{copy().s5CopyLlms}</span>
          </Button>
        </div>
      </section>

      <div class="bento-tile bento-tile-paper bento-span-7 bento-terminal-tile">
        <div class="terminal-card bento-inset-card">
          <Tabs
            value={cliTab()}
            onValueChange={(next) => {
              if (next === "cli" || next === "mcp") setCliTab(next)
            }}
          >
            <div class="terminal-tabs">
              <TabsList class="segment-list" aria-label={copy().s5AdvancedHint}>
                <TabsTab value="cli" class="segment-tab">
                  myaoi cli
                </TabsTab>
                <TabsTab value="mcp" class="segment-tab">
                  myaoi mcp
                </TabsTab>
              </TabsList>

              <span class="meta-chip">{copy().s5AdvancedHint}</span>

              <Button
                class="btn btn-ghost btn-sm"
                aria-label={copy().s5CopyCmd}
                onClick={() =>
                  copyText(
                    cliTab() === "cli" ? CLI_SNIPPET : MCP_SNIPPET,
                    copy().toastCopiedCmd
                  )
                }
              >
                <span>{copy().s5CopyCmd}</span>
              </Button>
            </div>

            <TabsPanel value="cli">
              <pre class="terminal-code">{CLI_SNIPPET}</pre>
            </TabsPanel>
            <TabsPanel value="mcp">
              <pre class="terminal-code">{MCP_SNIPPET}</pre>
            </TabsPanel>
          </Tabs>
        </div>
      </div>
    </div>
  )
}

export function SiteFooter() {
  return (
    <footer class="site-footer">
      <div class="container site-footer-shell">
        <div class="footer-finale-stage">
          <div class="mini-poster footer-gallery-poster" aria-hidden="true">
            <div class="mp-top">
              <img class="mp-author" src="/art/author-ayuilos-mark.png" alt="" />
              <span class="swatch-tri">
                <span class="sw-ink" />
                <span class="sw-sky" />
                <span class="sw-kaki" />
              </span>
            </div>
            <div class="mp-title">
              <div class="mp-credit">
                an<br />
                Ayuilos<br />
                desktop<br />
                app
              </div>
              <div class="mp-lockup">
                <BookCatMark class="mp-mark" />
                <span>Myaoi</span>
              </div>
            </div>
            <img class="mp-art" src="/art/cerulean-sky.jpg" alt="" />
            <div class="mp-foot">
              <span>{SHOWCASE_TAG}</span>
              <small>{copy().posterFootSummary}</small>
            </div>
          </div>

          <div class="footer-finale-copy">
            <div class="chapter-kicker">{copy().colophonKicker}</div>
            <h2 class="footer-finale-title">{copy().colophonTitle}</h2>
            <p class="chapter-desc footer-finale-desc">{copy().colophonDesc}</p>

            <div class="footer-os-grid">
              <a
                class="footer-os-card"
                href={downloadHref(preferredTargetForOs("macos"))}
                onClick={(e) => handleSpaNav(e, () => navigateToDownloadForOs("macos"))}
              >
                <strong>{copy().footerMac}</strong>
                <span>{copy().footerMacSub}</span>
                <em class="footer-os-action">{copy().navDownloadShort} →</em>
              </a>

              <a
                class="footer-os-card"
                href={downloadHref(preferredTargetForOs("windows"))}
                onClick={(e) => handleSpaNav(e, () => navigateToDownloadForOs("windows"))}
              >
                <strong>{copy().footerWin}</strong>
                <span>{copy().footerWinSub}</span>
                <em class="footer-os-action">{copy().navDownloadShort} →</em>
              </a>

              <a
                class="footer-os-card"
                href={downloadHref(preferredTargetForOs("linux"))}
                onClick={(e) => handleSpaNav(e, () => navigateToDownloadForOs("linux"))}
              >
                <strong>{copy().footerLinux}</strong>
                <span>{copy().footerLinuxSub}</span>
                <em class="footer-os-action">{copy().navDownloadShort} →</em>
              </a>
            </div>

            <div class="footer-helper-row">
              <a
                class="footer-helper-link"
                href={DOWNLOADS.githubReleasesPage}
                target="_blank"
                rel="noreferrer"
              >
                {copy().footerGithubFallback}
              </a>
              <span aria-hidden="true">·</span>
              <Popover>
                <PopoverTrigger class="footer-helper-btn">
                  <span>{copy().footerMacHelpTrigger}</span>
                </PopoverTrigger>
                <PopoverContent
                  class="mac-help-popover"
                  side="top"
                  align="start"
                  sideOffset={8}
                >
                  <PopoverTitle class="mac-help-title">
                    {copy().footerMacHelpTitle}
                  </PopoverTitle>
                  <PopoverDescription class="mac-help-desc">
                    {copy().footerMacHelpDesc}
                  </PopoverDescription>
                  <ol class="mac-help-steps">
                    <li>{copy().footerMacHelpStep1}</li>
                    <li>{copy().footerMacHelpStep2}</li>
                  </ol>
                  <code class="mac-help-code">{XATTR_CMD}</code>
                  <div class="mac-help-actions">
                    <Button
                      class="btn btn-primary btn-sm"
                      onClick={() => copyText(XATTR_CMD, copy().toastCopiedXattr)}
                    >
                      <span>{copy().footerMacHelpCopy}</span>
                    </Button>
                    <PopoverClose class="btn btn-ghost btn-sm">
                      <span>{copy().footerMacHelpClose}</span>
                    </PopoverClose>
                  </div>
                </PopoverContent>
              </Popover>
            </div>
          </div>
        </div>

        <div class="footer-colophon-bar">
          <div class="footer-colophon-left">
            <img
              class="footer-author-mark"
              src="/art/author-ayuilos-mark.png"
              alt=""
              aria-hidden="true"
            />
            <span class="footer-brand-name">{copy().footerBrand}</span>
            <span class="footer-url-pill">myaoi.ayuilos.me</span>
            <span class="footer-tagline">{copy().footerTagline}</span>
          </div>

          <div class="footer-colophon-links">
            <a
              href={alternateLocaleHref()}
              lang={locale() === "zh" ? "en" : "zh-CN"}
              onClick={(e) => handleSpaNav(e, () => toggleLocale())}
            >
              {copy().switchLangLinkLabel}
            </a>
            <a href={GITHUB_URL} target="_blank" rel="noreferrer">
              GitHub
            </a>
            <a href="/llms.txt" target="_blank" rel="noreferrer">
              llms.txt
            </a>
            <a href={MIFFAN_SITE_URL} target="_blank" rel="noreferrer">
              {copy().navMiffanMobile}
            </a>
            <a href={LICENSE_URL} target="_blank" rel="noreferrer">
              {copy().footerLegal}
            </a>
          </div>
        </div>
      </div>
    </footer>
  )
}
