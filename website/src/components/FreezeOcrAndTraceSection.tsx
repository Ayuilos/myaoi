import { Button } from "@ui-sdk/solid/button"
import {
  Waterfall,
  WaterfallBar,
  WaterfallCell,
  WaterfallRow,
  WaterfallRowHeader,
} from "@ui-sdk/solid/waterfall"
import { For, Show } from "solid-js"
import { visitorShortcuts } from "../lib/platform"
import { copy, sessionTraces, setFreezeOpen } from "../lib/store"

export function FreezeOcrAndTraceSection() {
  const shortcuts = visitorShortcuts()
  return (
    <>
      <section id="ocr-trace" class="bento-tile bento-tile-paper bento-span-7 bento-ocr-tile">
        <div class="bento-tile-head">
          <h2 class="section-title">{copy().s3Title}</h2>
          <span class="bento-keys" aria-hidden="true">
            <For each={shortcuts.ocrKeys}>
              {(key) => (
                <span
                  class={
                    key.length > 1
                      ? "bento-keycap bento-keycap-dark bento-keycap-word"
                      : "bento-keycap bento-keycap-dark"
                  }
                >
                  {key}
                </span>
              )}
            </For>
          </span>
        </div>
        <p class="section-desc">{copy().s3Desc}</p>

        <div class="specimen-diagram-card">
          <div class="bento-viewfinder">
            <i class="bento-corner c1" aria-hidden="true" />
            <i class="bento-corner c2" aria-hidden="true" />
            <i class="bento-corner c3" aria-hidden="true" />
            <i class="bento-corner c4" aria-hidden="true" />
            <div class="diagram-unselectable" data-ocr-target="true">
              <div class="diagram-meta">
                <span>KYOTO AUTUMN NOTE</span>
                <span>{copy().s3SpecimenReady}</span>
              </div>
              <div class="diagram-nodes">
                <div class="diagram-node">
                  <span class="diagram-node-title">09:00 · Morning</span>
                  <span>Philosopher&apos;s Path</span>
                </div>
                <div class="diagram-node">
                  <span class="diagram-node-title">12:30 · Noon</span>
                  <span>Nanzen-ji Garden</span>
                </div>
                <div class="diagram-node">
                  <span class="diagram-node-title">18:00 · Evening</span>
                  <span>Kamogawa Riverside</span>
                </div>
              </div>
            </div>
          </div>

          <div>
            <Button class="btn btn-primary" onClick={() => setFreezeOpen(true)}>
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
                <path d="M6 13.87A4 4 0 0 1 7.41 6a5.11 5.11 0 0 1 1.05-1.54 5 5 0 0 1 7.08 0A5.11 5.11 0 0 1 16.59 6 4 4 0 0 1 18 13.87V21H6Z" />
                <line x1="6" x2="18" y1="17" y2="17" />
              </svg>
              <span>{copy().s3TriggerBtn}</span>
            </Button>
          </div>
        </div>
      </section>

      <section id="session-trace" class="bento-tile bento-tile-tinted bento-span-5 bento-trace-tile">
        <div class="bento-tile-head">
          <h2 class="section-title">{copy().s4Title}</h2>
          <span class="bento-keys" aria-hidden="true">
            <For each={shortcuts.historyKeys}>
              {(key) => (
                <span
                  class={
                    key.length > 1
                      ? "bento-keycap bento-keycap-dark bento-keycap-word"
                      : "bento-keycap bento-keycap-dark"
                  }
                >
                  {key}
                </span>
              )}
            </For>
          </span>
        </div>
        <p class="section-desc">{copy().s4Desc}</p>

        <div class="trace-card bento-inset-card">
          <div class="trace-header">
            <span>{copy().s4CardTitle}</span>
            <span class="meta-chip">{copy().s4CardMeta}</span>
          </div>

          <Waterfall
            class="trace-waterfall"
            aria-label={copy().s4CardTitle}
            items={sessionTraces()}
          >
            <For each={sessionTraces()}>
              {(item) => (
                <WaterfallRow value={item.value}>
                  <WaterfallRowHeader>
                    <span>{item.label}</span>
                  </WaterfallRowHeader>
                  <WaterfallCell>
                    <Show
                      when={item.maskedCount > 0}
                      fallback={<span class="meta-chip">{`${item.duration} ms`}</span>}
                    >
                      <span class="trace-shield-pill">
                        {copy().s4MaskedBadge(item.maskedCount)}
                      </span>
                    </Show>
                  </WaterfallCell>
                  <WaterfallBar />
                </WaterfallRow>
              )}
            </For>
          </Waterfall>
        </div>
      </section>
    </>
  )
}
