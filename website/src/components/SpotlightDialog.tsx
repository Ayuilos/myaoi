import { Button } from "@ui-sdk/solid/button"
import {
  Dialog,
  DialogBackdrop,
  DialogClose,
  DialogContent,
  DialogDescription,
  DialogTitle,
} from "@ui-sdk/solid/dialog"
import { Field, FieldLabel } from "@ui-sdk/solid/field"
import { Tabs, TabsList, TabsPanel, TabsTab } from "@ui-sdk/solid/tabs"
import { Textarea } from "@ui-sdk/solid/textarea"
import { For, Show } from "solid-js"
import type { SlotId } from "../lib/demoData"
import { visitorShortcuts } from "../lib/platform"
import {
  activeSentenceId,
  appendTrace,
  copy,
  currentSpotlightOutput,
  replaceActiveHeroSentence,
  replacedSentenceIds,
  restoreActiveHeroSentence,
  setSpotlightOpen,
  setSpotlightSource,
  setSpotlightTab,
  slotLabel,
  slotOrder,
  spotlightOpen,
  spotlightSource,
  spotlightTab,
  toaster,
} from "../lib/store"

export function SpotlightDialog() {
  const shortcuts = visitorShortcuts()
  const isReplaced = () => Boolean(replacedSentenceIds()[activeSentenceId()])

  const copyModalResult = async () => {
    const out = currentSpotlightOutput()
    try {
      await navigator.clipboard?.writeText(out.primary)
    } catch {
      // Clipboard may be unavailable in jsdom or non-secure origins
    }
    toaster.success(copy().toastCopiedResult)
  }

  return (
    <Dialog
      open={spotlightOpen()}
      onOpenChange={(next) => setSpotlightOpen(next)}
    >
      <DialogBackdrop />
      <DialogContent class="spotlight-dialog-content" keepMounted>
        <DialogTitle class="sr-only">{copy().spotlightTitle}</DialogTitle>
        <DialogDescription class="sr-only">{copy().heroHint}</DialogDescription>

        <Tabs
          value={spotlightTab()}
          onValueChange={(next) => {
            if (next) {
              setSpotlightTab(next as SlotId)
              appendTrace(`${shortcuts.panel} · ${slotLabel(next as SlotId)}`, 0, 96)
            }
          }}
        >
          <div class="spotlight-topbar">
            <TabsList
              class="spotlight-tabs-list"
              aria-label={`${copy().spotlightTitle} Tabs`}
            >
              <For each={slotOrder()}>
                {(slot, idx) => (
                  <TabsTab value={slot} class="tab-pill">
                    <span>
                      {idx() + 1} {slotLabel(slot)}
                    </span>
                  </TabsTab>
                )}
              </For>
            </TabsList>
            <DialogClose class="btn btn-ghost btn-sm" aria-label={copy().spotlightClose}>
              <kbd class="kbd">Esc</kbd>
            </DialogClose>
          </div>

          <div class="privacy-textarea-wrap">
            <Field>
              <FieldLabel class="sr-only">{copy().spotlightInputLabel}</FieldLabel>
              <Textarea
                class="privacy-textarea"
                rows={2}
                value={spotlightSource()}
                onValueChange={(val) => setSpotlightSource(val)}
                placeholder={copy().spotlightInputPlaceholder}
              />
            </Field>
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
            <Button class="btn btn-ghost btn-sm" onClick={copyModalResult}>
              <kbd class="kbd">{shortcuts.copy}</kbd>
              <span>{copy().spotlightCopyResult}</span>
            </Button>
            <Button
              class="btn btn-primary btn-sm"
              onClick={() => {
                if (isReplaced()) {
                  restoreActiveHeroSentence()
                } else {
                  replaceActiveHeroSentence()
                }
                setSpotlightOpen(false)
              }}
            >
              <kbd class="kbd">{shortcuts.replace}</kbd>
              <span>
                {isReplaced()
                  ? copy().spotlightRestoreInPage
                  : copy().spotlightReplaceInPage}
              </span>
            </Button>
          </div>
          <DialogClose class="btn btn-ghost btn-sm">
            <span>{copy().spotlightClose}</span>
          </DialogClose>
        </div>
      </DialogContent>
    </Dialog>
  )
}
