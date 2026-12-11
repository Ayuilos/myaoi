import { For } from "solid-js"
import { visitorShortcuts } from "../lib/platform"
import { copy } from "../lib/store"
import { BookCatMark } from "./BookCatMark"

const PROVIDERS = ["OpenAI", "Claude", "Gemini", "Ollama", "LM Studio", "DeepSeek"]

export function BentoHighlightsRow() {
  const shortcuts = visitorShortcuts()
  return (
    <>
      <article class="bento-tile bento-tile-accent bento-span-4 bento-size-tile">
        <div class="bento-size-copy">
          <div class="bento-metric">
            &lt;10<span class="bento-metric-unit">MB</span>
          </div>
          <h2 class="bento-tile-title">{copy().bentoSizeTitle}</h2>
          <p class="bento-tile-desc">{copy().bentoSizeDesc}</p>
        </div>
        <div class="bento-app-icon" aria-hidden="true">
          <BookCatMark />
        </div>
      </article>

      <article class="bento-tile bento-tile-wine bento-span-4 bento-byok-tile">
        <h2 class="bento-tile-title">{copy().bentoAiTitle}</h2>
        <p class="bento-tile-desc">{copy().bentoAiDesc}</p>
        <div class="bento-provider-pills">
          <For each={PROVIDERS}>
            {(name) => <span class="bento-provider-pill">{name}</span>}
          </For>
        </div>
      </article>

      <article class="bento-tile bento-tile-paper bento-span-4 bento-replace-tile">
        <h2 class="bento-tile-title">{copy().bentoReplaceTitle}</h2>
        <p class="bento-tile-desc">{copy().bentoReplaceDesc}</p>
        <div class="bento-replace-bottom">
          <div class="bento-keys">
            <For each={shortcuts.replaceKeys}>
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
            <span class="bento-key-label">{copy().bentoReplaceKeyLabel}</span>
          </div>
          <div class="bento-replace-demo" aria-hidden="true">
            <span class="bento-replace-old">Draft</span>
            <span class="bento-replace-arrow">→</span>
            <span class="bento-replace-new">
              {copy().bentoReplaceAfter}
              <i class="bento-caret" />
            </span>
          </div>
        </div>
      </article>
    </>
  )
}
