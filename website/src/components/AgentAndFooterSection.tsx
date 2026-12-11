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
  LICENSE_URL,
  LLMS_TXT,
  MCP_SNIPPET,
  XATTR_CMD,
} from "../lib/demoData"
import { DOWNLOADS } from "../lib/downloads"
import { downloadHref, handleSpaNav, navigateToDownload } from "../lib/router"
import { appendTrace, copy, toaster } from "../lib/store"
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
    <>
      <section id="agents" class="bento-tile bento-tile-wine bento-span-5 bento-agent-tile">
        <h2 class="section-title">{copy().s5Title}</h2>
        <p class="section-desc">{copy().s5Desc}</p>
        <div>
          <Button
            class="btn btn-apricot"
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
      </>
  )
}

export function SiteFooter() {
  return (
      <footer class="site-footer">
        <div class="container footer-inner footer-bento-bar">
          <div class="footer-brand">
            <div class="brand-lockup">
              <span class="brand-icon-badge">
                <BookCatMark class="brand-mark" />
              </span>
              <span>{copy().footerBrand}</span>
            </div>
            <p class="footer-legal">
              <span class="footer-url-pill">myaoi.ayuilos.me</span>
              <span class="footer-tagline">{copy().footerTagline}</span>
            </p>
            <p class="footer-legal">
              <a href={LICENSE_URL} target="_blank" rel="noreferrer">
                {copy().footerLegal}
              </a>
            </p>
          </div>

          <div class="footer-downloads">
            <Button
              class="btn btn-primary btn-sm"
              render={(props) => (
                <a
                  {...props}
                  href={downloadHref("mac-arm64")}
                  onClick={(e) => handleSpaNav(e, () => navigateToDownload("mac-arm64"))}
                />
              )}
            >
              <span>{copy().footerMac}</span>
            </Button>
            <Button
              class="btn btn-sm"
              render={(props) => (
                <a
                  {...props}
                  href={downloadHref("win-amd64")}
                  onClick={(e) => handleSpaNav(e, () => navigateToDownload("win-amd64"))}
                />
              )}
            >
              <span>{copy().footerWin}</span>
            </Button>
            <Button
              class="btn btn-sm"
              render={(props) => (
                <a
                  {...props}
                  href={downloadHref("linux-deb-amd64")}
                  onClick={(e) =>
                    handleSpaNav(e, () => navigateToDownload("linux-deb-amd64"))
                  }
                />
              )}
            >
              <span>{copy().footerLinux}</span>
            </Button>
            <Button
              class="btn btn-sm"
              render={(props) => (
                <a
                  {...props}
                  href={DOWNLOADS.githubReleasesPage}
                  target="_blank"
                  rel="noreferrer"
                />
              )}
            >
              <span>{copy().footerGithubFallback}</span>
            </Button>
            <Popover>
              <PopoverTrigger class="btn btn-ghost btn-sm">
                <span>{copy().footerMacHelpTrigger}</span>
              </PopoverTrigger>
              <PopoverContent
                class="mac-help-popover"
                side="top"
                align="end"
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
      </footer>
  )
}
