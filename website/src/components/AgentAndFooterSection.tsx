import { Button } from "@ui-sdk/solid/button"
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
import { appendTrace, copy, toaster } from "../lib/store"
import { BookCatMark } from "./BookCatMark"

export function AgentAndFooterSection() {
  const [cliTab, setCliTab] = createSignal<"cli" | "mcp">("cli")

  const copyText = async (text: string, message: string, traceLabel?: string) => {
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

  return (
    <>
      <section id="agents" class="feature-band">
        <div class="container band-grid">
          <div>
            <h2 class="section-title">{copy().s5Title}</h2>
            <p class="section-desc">{copy().s5Desc}</p>
            <Button
              class="btn btn-outline-accent"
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

          <div class="terminal-card">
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
      </section>

      <footer class="site-footer">
        <div class="container footer-inner">
          <div class="footer-brand">
            <div class="brand-lockup">
              <BookCatMark class="brand-mark" />
              <span>{copy().footerBrand}</span>
            </div>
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
                <a {...props} href={DOWNLOADS.macArm64.cf} />
              )}
            >
              <span>{copy().footerMacArm}</span>
            </Button>
            <Button
              class="btn btn-sm"
              render={(props) => (
                <a {...props} href={DOWNLOADS.macAmd64.cf} />
              )}
            >
              <span>{copy().footerMacIntel}</span>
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
            <Button
              class="btn btn-sm xattr-btn"
              aria-label={copy().footerCopyXattr}
              onClick={() => copyText(XATTR_CMD, copy().toastCopiedXattr)}
            >
              <code>{XATTR_CMD}</code>
            </Button>
          </div>
        </div>
      </footer>
    </>
  )
}
