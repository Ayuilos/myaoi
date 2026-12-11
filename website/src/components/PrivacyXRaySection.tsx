import { Button } from "@ui-sdk/solid/button"
import {
  Collapsible,
  CollapsiblePanel,
  CollapsibleTrigger,
} from "@ui-sdk/solid/collapsible"
import { Field, FieldLabel } from "@ui-sdk/solid/field"
import { Tabs, TabsList, TabsPanel, TabsTab } from "@ui-sdk/solid/tabs"
import { Textarea } from "@ui-sdk/solid/textarea"
import { Tooltip, TooltipContent, TooltipTrigger } from "@ui-sdk/solid/tooltip"
import { createMemo, createSignal, For, Show } from "solid-js"
import { DEFAULT_PRIVACY_SAMPLE } from "../lib/demoData"
import { maskText } from "../lib/privacyMask"
import {
  appendTrace,
  copy,
  privacyAllowed,
  privacyText,
  setPrivacyAllowed,
  setPrivacyText,
  togglePrivacyAllow,
} from "../lib/store"

export function PrivacyXRaySection() {
  const [viewMode, setViewMode] = createSignal<"masked" | "restored">("restored")
  const [drawerOpen, setDrawerOpen] = createSignal(true)
  const [editing, setEditing] = createSignal(false)

  const masked = createMemo(() => maskText(privacyText(), privacyAllowed()))

  return (
    <section
      id="privacy"
      class="bento-tile bento-tile-wine bento-tile-privacy bento-span-12 bento-split-tile bento-split-tile-reverse"
    >
      <div class="privacy-card bento-inset-card">
          <Tabs
            value={viewMode()}
            onValueChange={(next) => {
              if (next === "masked" || next === "restored") {
                setViewMode(next)
                appendTrace(
                  next === "masked" ? copy().s2TabMasked : copy().s2TabRestored,
                  masked().activeCount,
                  14
                )
              }
            }}
          >
            <Collapsible open={drawerOpen()} onOpenChange={setDrawerOpen}>
              <div class="privacy-topbar">
                <TabsList class="segment-list" aria-label="Privacy Masking View">
                  <TabsTab value="masked" class="segment-tab">
                    {copy().s2TabMasked}
                  </TabsTab>
                  <TabsTab value="restored" class="segment-tab">
                    {copy().s2TabRestored}
                  </TabsTab>
                </TabsList>

                <CollapsibleTrigger class="privacy-chip-trigger">
                  <svg
                    width="14"
                    height="14"
                    viewBox="0 0 24 24"
                    fill="none"
                    stroke="currentColor"
                    stroke-width="2"
                    stroke-linecap="round"
                    stroke-linejoin="round"
                    aria-hidden="true"
                  >
                    <path d="M20 13c0 5-3.5 7.5-7.66 8.95a1 1 0 0 1-.67-.01C7.5 20.5 4 18 4 13V6a1 1 0 0 1 1-1c2 0 4.5-1.2 6.24-2.72a1.17 1.17 0 0 1 1.52 0C14.51 3.81 17 5 19 5a1 1 0 0 1 1 1z" />
                  </svg>
                  <span>{copy().s2MaskedChip(masked().activeCount)}</span>
                  <span aria-hidden="true">{drawerOpen() ? "▾" : "▸"}</span>
                </CollapsibleTrigger>
              </div>

              <TabsPanel value="restored" class="privacy-surface">
                <For each={masked().segments}>
                  {(seg) => (
                    <Show when={seg.item && !seg.item.allowed} fallback={<span>{seg.text}</span>}>
                      <Tooltip>
                        <TooltipTrigger
                          aria-label={seg.text}
                          render={(props) => (
                            <span
                              {...props}
                              class="privacy-token"
                              tabindex={0}
                            >
                              {seg.text}
                            </span>
                          )}
                        />
                        <TooltipContent class="privacy-tooltip" side="top">
                          {`${copy().s2TooltipPrefix} ${seg.item!.placeholder}`}
                        </TooltipContent>
                      </Tooltip>
                    </Show>
                  )}
                </For>
              </TabsPanel>

              <TabsPanel value="masked" class="privacy-surface">
                <For each={masked().segments}>
                  {(seg) => (
                    <Show when={seg.item && !seg.item.allowed} fallback={<span>{seg.text}</span>}>
                      <span class="privacy-placeholder">{seg.item!.placeholder}</span>
                    </Show>
                  )}
                </For>
              </TabsPanel>

              <CollapsiblePanel class="privacy-drawer">
                <For each={masked().items}>
                  {(item) => (
                    <div class="privacy-row">
                      <span class="privacy-kind">{copy().kindLabel(item.kind)}</span>
                      <span class="privacy-mapping" title={`${item.original} -> ${item.placeholder}`}>
                        <span>{item.original}</span>
                        <span class="privacy-mapping-arrow" aria-hidden="true">
                          →
                        </span>
                        <span>{item.allowed ? item.original : item.placeholder}</span>
                      </span>
                      <Show
                        when={!item.isSecret}
                        fallback={
                          <span class="privacy-locked">
                            <svg
                              width="13"
                              height="13"
                              viewBox="0 0 24 24"
                              fill="none"
                              stroke="currentColor"
                              stroke-width="2"
                              stroke-linecap="round"
                              stroke-linejoin="round"
                              aria-hidden="true"
                            >
                              <rect width="18" height="11" x="3" y="11" rx="2" ry="2" />
                              <path d="M7 11V7a5 5 0 0 1 10 0v4" />
                            </svg>
                            <span>{copy().s2SecretLocked}</span>
                          </span>
                        }
                      >
                        <Button
                          class="btn btn-sm"
                          aria-label={`${item.allowed ? copy().s2ReMask : copy().s2Allow} ${copy().kindLabel(item.kind)} ${item.original}`}
                          onClick={() => {
                            togglePrivacyAllow(item.original)
                            appendTrace(
                              `${item.allowed ? copy().s2ReMask : copy().s2Allow} ${copy().kindLabel(item.kind)}`,
                              masked().activeCount,
                              8
                            )
                          }}
                        >
                          <span>{item.allowed ? copy().s2ReMask : copy().s2Allow}</span>
                        </Button>
                      </Show>
                    </div>
                  )}
                </For>
              </CollapsiblePanel>
            </Collapsible>
          </Tabs>

          <div class="privacy-editor-bar">
            <Button
              class="btn btn-ghost btn-sm"
              onClick={() => setEditing((v) => !v)}
            >
              <span>{editing() ? copy().s2DoneEditing : copy().s2EditSample}</span>
            </Button>
            <Show when={privacyText() !== DEFAULT_PRIVACY_SAMPLE || privacyAllowed().size > 0}>
              <Button
                class="btn btn-ghost btn-sm"
                onClick={() => {
                  setPrivacyText(DEFAULT_PRIVACY_SAMPLE)
                  setPrivacyAllowed(new Set<string>())
                }}
              >
                <span>{copy().s2ResetSample}</span>
              </Button>
            </Show>
          </div>

          <Show when={editing()}>
            <div class="privacy-textarea-wrap">
              <Field>
                <FieldLabel class="sr-only">{copy().s2EditorLabel}</FieldLabel>
                <Textarea
                  class="privacy-textarea"
                  rows={3}
                  value={privacyText()}
                  onValueChange={(val) => setPrivacyText(val)}
                />
              </Field>
            </div>
          </Show>
        </div>

      <div class="bento-split-copy">
        <h2 class="section-title">{copy().s2Title}</h2>
        <p class="section-desc">{copy().s2Desc}</p>
        <div class="bento-privacy-showcase" aria-hidden="true">
          <div class="bento-privacy-demo">
            <span>name@email.com</span>
            <span class="bento-privacy-arrow">→</span>
            <code class="bento-mask-pill">{"{{EMAIL_1}}"}</code>
          </div>
          <svg class="bento-shield" viewBox="0 0 64 72" fill="none">
            <path
              d="M32 3L58 13V33C58 50 47 62 32 69C17 62 6 50 6 33V13L32 3Z"
              stroke="#7CC2AE"
              stroke-width="2.2"
              opacity="0.7"
            />
            <path
              d="M22 34L29 41L44 25"
              stroke="#9ADBC8"
              stroke-width="3.2"
              stroke-linecap="round"
              stroke-linejoin="round"
            />
          </svg>
        </div>
        <p class="bento-privacy-note">{copy().bentoPrivacyDemoNote}</p>
      </div>
    </section>
  )
}
