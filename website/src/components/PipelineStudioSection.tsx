import { Button } from "@ui-sdk/solid/button"
import {
  Resizable,
  ResizableHandle,
  ResizablePanel,
} from "@ui-sdk/solid/resizable"
import { Tabs, TabsList, TabsPanel, TabsTab } from "@ui-sdk/solid/tabs"
import { Toggle } from "@ui-sdk/solid/toggle"
import { createSignal, For, Show } from "solid-js"
import { HERO_SENTENCES, resolveDemoOutput, type SlotId } from "../lib/demoData"
import {
  appendTrace,
  copy,
  reorderSlots,
  slotLabel,
  slotOrder,
} from "../lib/store"

export function PipelineStudioSection() {
  const [activeSlot, setActiveSlot] = createSignal<SlotId>("parallel")
  const [tabbedLayout, setTabbedLayout] = createSignal(false)
  const [dragFrom, setDragFrom] = createSignal<number | null>(null)
  const [dragOver, setDragOver] = createSignal<number | null>(null)

  const sample = HERO_SENTENCES[2]
  const output = () => resolveDemoOutput(sample.en, activeSlot())
  const activeIndex = () => slotOrder().indexOf(activeSlot())

  const moveActive = (delta: number) => {
    const idx = activeIndex()
    const target = idx + delta
    if (idx < 0 || target < 0 || target >= slotOrder().length) return
    reorderSlots(idx, target)
    appendTrace(`${slotLabel(activeSlot())} → #${target + 1}`, 0, 18)
  }

  return (
    <section id="pipelines" class="feature-band">
      <div class="container band-grid">
        <div>
          <h2 class="section-title">{copy().s1Title}</h2>
          <p class="section-desc">{copy().s1Desc}</p>
          <div class="meta-chips">
            <span class="meta-chip">{copy().s1Chip1}</span>
            <span class="meta-chip">{copy().s1Chip2}</span>
          </div>
        </div>

        <div class="studio-card">
          <Tabs
            value={activeSlot()}
            onValueChange={(next) => {
              if (next) {
                setActiveSlot(next as SlotId)
                appendTrace(`Studio · ${slotLabel(next as SlotId)}`, 0, 146)
              }
            }}
          >
            <div class="studio-tabs-header">
              <TabsList class="spotlight-tabs-list" aria-label="Pipeline Studio Tabs">
                <For each={slotOrder()}>
                  {(slot, idx) => (
                    <TabsTab
                      value={slot}
                      class="tab-pill draggable-tab"
                      draggable="true"
                      data-dragging={dragFrom() === idx() ? "true" : undefined}
                      data-drag-over={
                        dragOver() === idx() && dragFrom() !== idx()
                          ? "true"
                          : undefined
                      }
                      onDragStart={(event) => {
                        setDragFrom(idx())
                        event.dataTransfer?.setData("text/plain", String(idx()))
                      }}
                      onDragOver={(event) => {
                        event.preventDefault()
                        setDragOver(idx())
                      }}
                      onDrop={(event) => {
                        event.preventDefault()
                        const from = dragFrom()
                        if (from !== null && from !== idx()) {
                          reorderSlots(from, idx())
                          appendTrace(
                            `${slotLabel(slotOrder()[idx()])} 排序 #${idx() + 1}`,
                            0,
                            16
                          )
                        }
                        setDragFrom(null)
                        setDragOver(null)
                      }}
                      onDragEnd={() => {
                        setDragFrom(null)
                        setDragOver(null)
                      }}
                    >
                      <span class="drag-grip" aria-hidden="true">
                        ⋮⋮
                      </span>
                      <span>
                        {idx() + 1} {slotLabel(slot)}
                      </span>
                    </TabsTab>
                  )}
                </For>
              </TabsList>

              <div class="studio-reorder-controls">
                <Button
                  class="btn btn-ghost btn-sm"
                  aria-label={copy().s1MoveLeft}
                  disabled={activeIndex() <= 0}
                  onClick={() => moveActive(-1)}
                >
                  <span aria-hidden="true">←</span>
                </Button>
                <Button
                  class="btn btn-ghost btn-sm"
                  aria-label={copy().s1MoveRight}
                  disabled={activeIndex() >= slotOrder().length - 1}
                  onClick={() => moveActive(1)}
                >
                  <span aria-hidden="true">→</span>
                </Button>
              </div>
            </div>

            <div class="studio-step-strip">
              <div class="step-chain">
                <span class="step-done">{copy().s1Step1}</span>
                <span aria-hidden="true">→</span>
                <span class="step-done">{copy().s1Step2}</span>
                <span aria-hidden="true">→</span>
                <span class="step-active">● {copy().s1Step3}</span>
              </div>

              <Show when={activeSlot() === "parallel"}>
                <Toggle
                  class="btn btn-sm"
                  pressed={tabbedLayout()}
                  onPressedChange={setTabbedLayout}
                  aria-label={tabbedLayout() ? copy().s1ViewSplit : copy().s1ViewTabs}
                >
                  {() => (tabbedLayout() ? copy().s1ViewTabs : copy().s1ViewSplit)}
                </Toggle>
              </Show>
            </div>

            <For each={slotOrder()}>
              {(slot) => (
                <TabsPanel value={slot} class="studio-body">
                  <Show
                    when={slot === "parallel"}
                    fallback={<p class="branch-text">{output().primary}</p>}
                  >
                    <Show
                      when={!tabbedLayout()}
                      fallback={
                        <Tabs defaultValue="branch-a">
                          <TabsList class="segment-list" aria-label="Parallel Branches">
                            <TabsTab value="branch-a" class="segment-tab">
                              {copy().s1BranchA}
                            </TabsTab>
                            <TabsTab value="branch-b" class="segment-tab">
                              {copy().s1BranchB}
                            </TabsTab>
                          </TabsList>
                          <TabsPanel value="branch-a" class="spotlight-result">
                            <p class="branch-text">{output().primary}</p>
                          </TabsPanel>
                          <TabsPanel value="branch-b" class="spotlight-result">
                            <ul class="branch-list">
                              <For each={output().points}>
                                {(point) => <li>{point}</li>}
                              </For>
                            </ul>
                          </TabsPanel>
                        </Tabs>
                      }
                    >
                      <Resizable class="pipeline-resizable">
                        <ResizablePanel defaultSize={54} minSize={30}>
                          <div class="branch-head">
                            <span>{copy().s1BranchA}</span>
                          </div>
                          <p class="branch-text">{output().primary}</p>
                        </ResizablePanel>
                        <ResizableHandle aria-label="Resize parallel pipeline branches" />
                        <ResizablePanel defaultSize={46} minSize={30}>
                          <div class="branch-head">
                            <span>{copy().s1BranchB}</span>
                          </div>
                          <ul class="branch-list">
                            <For each={output().points}>
                              {(point) => <li>{point}</li>}
                            </For>
                          </ul>
                        </ResizablePanel>
                      </Resizable>
                    </Show>
                  </Show>
                </TabsPanel>
              )}
            </For>
          </Tabs>
        </div>
      </div>
    </section>
  )
}
