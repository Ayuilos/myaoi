import { Button } from "@ui-sdk/solid/button"
import { Tabs, TabsList, TabsTab } from "@ui-sdk/solid/tabs"
import { createEffect, createSignal, For, Show } from "solid-js"
import { OCR_SPECIMEN_TEXT } from "../lib/demoData"
import {
  appendTrace,
  copy,
  freezeMode,
  freezeOpen,
  openSpotlightWith,
  setFreezeMode,
  setFreezeOpen,
  toaster,
} from "../lib/store"
import { BookCatMark } from "./BookCatMark"

interface Rect {
  x: number
  y: number
  w: number
  h: number
}

const HANDLES = ["nw", "n", "ne", "e", "se", "s", "sw", "w"] as const
type HandleDir = (typeof HANDLES)[number]

function defaultCutoutRect(): Rect {
  if (typeof window === "undefined") {
    return { x: 480, y: 220, w: 460, h: 210 }
  }
  const target = document.querySelector<HTMLElement>("[data-ocr-target='true']")
  if (target) {
    const r = target.getBoundingClientRect()
    if (r.width > 80 && r.height > 60 && r.top >= 60 && r.bottom <= window.innerHeight - 60) {
      return {
        x: Math.round(r.left - 8),
        y: Math.round(r.top - 8),
        w: Math.round(r.width + 16),
        h: Math.round(r.height + 16),
      }
    }
  }
  const w = Math.min(460, Math.max(240, window.innerWidth - 64))
  const h = 210
  return {
    x: Math.round((window.innerWidth - w) / 2),
    y: Math.round((window.innerHeight - h) / 2),
    w,
    h,
  }
}

export function FreezeOcrOverlay() {
  const [rect, setRect] = createSignal<Rect>(defaultCutoutRect())
  let dragKind: { type: "draw"; startX: number; startY: number } | { type: "move"; startX: number; startY: number; orig: Rect } | { type: "resize"; dir: HandleDir; startX: number; startY: number; orig: Rect } | null = null

  const confirmCapture = () => {
    setFreezeOpen(false)
    const mode = freezeMode()
    openSpotlightWith(OCR_SPECIMEN_TEXT, mode === "translate" ? "ocr" : "ocr")
    appendTrace(
      mode === "translate" ? copy().freezeModeTranslate : copy().freezeModeExtract,
      0,
      164
    )
    toaster.success(copy().toastOcrDone)
  }

  createEffect(
    () => freezeOpen(),
    (open) => {
      if (!open) return
      setRect(defaultCutoutRect())
      const prevOverflow = document.body.style.overflow
      document.body.style.overflow = "hidden"

    const onKeyDown = (event: KeyboardEvent) => {
      if (event.key === "Escape") {
        event.preventDefault()
        setFreezeOpen(false)
        return
      }
      if (event.key === "Enter") {
        event.preventDefault()
        confirmCapture()
        return
      }
      const step = event.shiftKey ? 10 : 1
      if (event.key === "ArrowUp") {
        event.preventDefault()
        setRect((r) => ({ ...r, y: Math.max(12, r.y - step) }))
      } else if (event.key === "ArrowDown") {
        event.preventDefault()
        setRect((r) => ({ ...r, y: Math.min(window.innerHeight - r.h - 12, r.y + step) }))
      } else if (event.key === "ArrowLeft") {
        event.preventDefault()
        setRect((r) => ({ ...r, x: Math.max(12, r.x - step) }))
      } else if (event.key === "ArrowRight") {
        event.preventDefault()
        setRect((r) => ({ ...r, x: Math.min(window.innerWidth - r.w - 12, r.x + step) }))
      }
    }

    const onPointerMove = (event: PointerEvent) => {
      if (!dragKind) return
      const dx = event.clientX - dragKind.startX
      const dy = event.clientY - dragKind.startY
      if (dragKind.type === "draw") {
        const x = Math.min(dragKind.startX, event.clientX)
        const y = Math.min(dragKind.startY, event.clientY)
        const w = Math.max(80, Math.abs(dx))
        const h = Math.max(60, Math.abs(dy))
        setRect({ x: Math.round(x), y: Math.round(y), w: Math.round(w), h: Math.round(h) })
      } else if (dragKind.type === "move") {
        const o = dragKind.orig
        setRect({
          x: Math.round(Math.max(8, Math.min(window.innerWidth - o.w - 8, o.x + dx))),
          y: Math.round(Math.max(8, Math.min(window.innerHeight - o.h - 8, o.y + dy))),
          w: o.w,
          h: o.h,
        })
      } else {
        const o = dragKind.orig
        let { x, y, w, h } = o
        const d = dragKind.dir
        if (d.includes("e")) w = Math.max(100, o.w + dx)
        if (d.includes("s")) h = Math.max(70, o.h + dy)
        if (d.includes("w")) {
          const nw = Math.max(100, o.w - dx)
          x = o.x + (o.w - nw)
          w = nw
        }
        if (d.includes("n")) {
          const nh = Math.max(70, o.h - dy)
          y = o.y + (o.h - nh)
          h = nh
        }
        setRect({ x: Math.round(x), y: Math.round(y), w: Math.round(w), h: Math.round(h) })
      }
    }

    const onPointerUp = () => {
      dragKind = null
    }

    window.addEventListener("keydown", onKeyDown)
    window.addEventListener("pointermove", onPointerMove)
    window.addEventListener("pointerup", onPointerUp)
    return () => {
      document.body.style.overflow = prevOverflow
      window.removeEventListener("keydown", onKeyDown)
      window.removeEventListener("pointermove", onPointerMove)
      window.removeEventListener("pointerup", onPointerUp)
    }
  }
  )

  return (
    <Show when={freezeOpen()}>
      <div
        class="freeze-overlay"
        role="dialog"
        aria-modal="true"
        aria-label={copy().s3TriggerBtn}
        onPointerDown={(event) => {
          if (event.target === event.currentTarget) {
            dragKind = { type: "draw", startX: event.clientX, startY: event.clientY }
          }
        }}
      >
        {/* 4-rect scrim around cutout so the selected region stays crystal-clear */}
        <div
          class="freeze-scrim-rect"
          style={{ top: "0px", left: "0px", right: "0px", height: `${Math.max(0, rect().y)}px` }}
        />
        <div
          class="freeze-scrim-rect"
          style={{
            top: `${rect().y + rect().h}px`,
            left: "0px",
            right: "0px",
            bottom: "0px",
          }}
        />
        <div
          class="freeze-scrim-rect"
          style={{
            top: `${rect().y}px`,
            left: "0px",
            width: `${Math.max(0, rect().x)}px`,
            height: `${rect().h}px`,
          }}
        />
        <div
          class="freeze-scrim-rect"
          style={{
            top: `${rect().y}px`,
            left: `${rect().x + rect().w}px`,
            right: "0px",
            height: `${rect().h}px`,
          }}
        />

        <div
          class="freeze-hud"
          onPointerDown={(event) => event.stopPropagation()}
        >
          <BookCatMark class="brand-mark" />
          <Tabs
            value={freezeMode()}
            onValueChange={(next) => {
              if (next === "translate" || next === "extract") {
                setFreezeMode(next)
              }
            }}
          >
            <TabsList class="segment-list" aria-label="Freeze OCR Mode">
              <TabsTab value="translate" class="segment-tab">
                {copy().freezeModeTranslate}
              </TabsTab>
              <TabsTab value="extract" class="segment-tab">
                {copy().freezeModeExtract}
              </TabsTab>
            </TabsList>
          </Tabs>
          <span class="freeze-hud-hints">{copy().freezeHints}</span>
        </div>

        <div
          class="freeze-cutout"
          style={{
            left: `${rect().x}px`,
            top: `${rect().y}px`,
            width: `${rect().w}px`,
            height: `${rect().h}px`,
          }}
          onPointerDown={(event) => {
            if ((event.target as HTMLElement).closest(".freeze-confirm-bar")) return
            event.stopPropagation()
            dragKind = {
              type: "move",
              startX: event.clientX,
              startY: event.clientY,
              orig: rect(),
            }
          }}
        >
          <span class="freeze-dim-badge">{`${rect().w} × ${rect().h} px`}</span>

          <For each={HANDLES}>
            {(dir) => (
              <span
                class="freeze-handle"
                data-dir={dir}
                onPointerDown={(event) => {
                  event.stopPropagation()
                  dragKind = {
                    type: "resize",
                    dir,
                    startX: event.clientX,
                    startY: event.clientY,
                    orig: rect(),
                  }
                }}
              />
            )}
          </For>

          <div
            class="freeze-confirm-bar"
            onPointerDown={(event) => event.stopPropagation()}
          >
            <Button
              class="btn btn-ghost btn-sm"
              onClick={() => setRect(defaultCutoutRect())}
            >
              <span>{copy().freezeReselect}</span>
            </Button>
            <Button
              class="btn btn-ghost btn-sm"
              onClick={() => setFreezeOpen(false)}
            >
              <span>{`${copy().freezeCancel} Esc`}</span>
            </Button>
            <Button
              class="btn btn-primary btn-sm"
              onClick={confirmCapture}
            >
              <span>
                {freezeMode() === "translate"
                  ? `${copy().freezeConfirmTranslate} ↵`
                  : `${copy().freezeConfirmExtract} ↵`}
              </span>
            </Button>
          </div>
        </div>
      </div>
    </Show>
  )
}
