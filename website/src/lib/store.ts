import { createToaster } from "@ui-sdk/solid/toast"
import { createSignal } from "solid-js"
import {
  DEFAULT_PRIVACY_SAMPLE,
  HERO_SENTENCES,
  heroSentencesForOs,
  resolveDemoOutput,
  type SlotId,
} from "./demoData"
import { getCopy, type Locale } from "./i18n"
import { detectVisitorOs } from "./platform"

export type ThemeMode = "light" | "dark"

export interface SessionTraceItem {
  value: string
  label: string
  maskedCount: number
  start: number
  duration: number
}

const INITIAL_TRACES: SessionTraceItem[] = [
  {
    value: "trace-init-1",
    label: "译文与要点（同步生成）",
    maskedCount: 4,
    start: 0,
    duration: 192,
  },
  {
    value: "trace-init-2",
    label: "邮件隐私自动保护",
    maskedCount: 1,
    start: 18,
    duration: 42,
  },
]

function detectInitialTheme(): ThemeMode {
  if (typeof window !== "undefined") {
    const forced = new URLSearchParams(window.location.search).get("theme")
    if (forced === "light" || forced === "dark") return forced
  }
  if (typeof window !== "undefined" && window.matchMedia?.("(prefers-color-scheme: dark)").matches) {
    return "dark"
  }
  return "light"
}

export const toaster = createToaster()

const [locale, setLocale] = createSignal<Locale>("zh")
const [theme, setThemeSignal] = createSignal<ThemeMode>(detectInitialTheme())
const [slotOrder, setSlotOrder] = createSignal<SlotId[]>([
  "translate",
  "parallel",
  "rewrite",
  "ocr",
])

const [activeSentenceId, setActiveSentenceId] = createSignal<string>("s3")
const [replacedSentenceIds, setReplacedSentenceIds] = createSignal<Record<string, boolean>>({})

const [spotlightOpen, setSpotlightOpen] = createSignal(false)
const [spotlightTab, setSpotlightTab] = createSignal<SlotId>("translate")
const [spotlightSource, setSpotlightSource] = createSignal(HERO_SENTENCES[2].en)

const [freezeOpen, setFreezeOpen] = createSignal(false)
const [freezeMode, setFreezeMode] = createSignal<"translate" | "extract">("translate")

const [privacyText, setPrivacyText] = createSignal(DEFAULT_PRIVACY_SAMPLE)
const [privacyAllowed, setPrivacyAllowed] = createSignal<Set<string>>(new Set())

const [sessionTraces, setSessionTraces] = createSignal<SessionTraceItem[]>(INITIAL_TRACES)

let traceSeq = 3

export function applyThemeToDom(next: ThemeMode) {
  if (typeof document !== "undefined") {
    document.documentElement.setAttribute("data-theme", next)
  }
}

export function setTheme(next: ThemeMode) {
  setThemeSignal(next)
  applyThemeToDom(next)
}

export function toggleTheme() {
  setTheme(theme() === "light" ? "dark" : "light")
}

export function toggleLocale() {
  const next: Locale = locale() === "zh" ? "en" : "zh"
  setLocale(next)
  if (typeof document !== "undefined") {
    document.documentElement.lang = next === "zh" ? "zh-CN" : "en"
  }
}

export function copy() {
  return getCopy(locale(), detectVisitorOs())
}

export function slotLabel(id: SlotId): string {
  const c = copy()
  switch (id) {
    case "translate":
      return c.tabTranslate
    case "parallel":
      return c.tabParallel
    case "rewrite":
      return c.tabRewrite
    case "ocr":
      return c.tabOcr
  }
}

export function appendTrace(label: string, maskedCount: number, duration: number) {
  const id = `trace-${traceSeq++}`
  setSessionTraces((prev) => [
    {
      value: id,
      label,
      maskedCount,
      start: (traceSeq * 11) % 35,
      duration,
    },
    ...prev.slice(0, 5),
  ])
}

export function reorderSlots(fromIndex: number, toIndex: number) {
  if (fromIndex === toIndex || fromIndex < 0 || toIndex < 0) return
  setSlotOrder((prev) => {
    if (fromIndex >= prev.length || toIndex >= prev.length) return prev
    const next = [...prev]
    const [moved] = next.splice(fromIndex, 1)
    next.splice(toIndex, 0, moved)
    return next
  })
}

export function selectHeroSentence(id: string) {
  const found = heroSentencesForOs(detectVisitorOs()).find((s) => s.id === id)
  if (!found) return
  setActiveSentenceId(id)
  setSpotlightSource(found.en)
  appendTrace(`${slotLabel(spotlightTab())} · ${id.toUpperCase()}`, 0, 128)
}

export function openSpotlightWith(source?: string, tab?: SlotId) {
  if (source !== undefined && source.trim() !== "") {
    setSpotlightSource(source.trim())
  }
  if (tab) {
    setSpotlightTab(tab)
  }
  setSpotlightOpen(true)
}

export function replaceActiveHeroSentence() {
  const id = activeSentenceId()
  setReplacedSentenceIds((prev) => ({ ...prev, [id]: true }))
  appendTrace(`${copy().spotlightReplaceInPage} (${id.toUpperCase()})`, 0, 24)
  toaster.success(copy().toastReplaced)
}

export function restoreActiveHeroSentence() {
  const id = activeSentenceId()
  setReplacedSentenceIds((prev) => {
    const next = { ...prev }
    delete next[id]
    return next
  })
  toaster.info(copy().toastRestored)
}

export function togglePrivacyAllow(value: string) {
  setPrivacyAllowed((prev) => {
    const next = new Set(prev)
    if (next.has(value)) {
      next.delete(value)
    } else {
      next.add(value)
    }
    return next
  })
}

export function currentSpotlightOutput() {
  return resolveDemoOutput(spotlightSource(), spotlightTab(), detectVisitorOs())
}

export {
  activeSentenceId,
  freezeMode,
  freezeOpen,
  locale,
  privacyAllowed,
  privacyText,
  replacedSentenceIds,
  sessionTraces,
  setFreezeMode,
  setFreezeOpen,
  setLocale,
  setPrivacyAllowed,
  setPrivacyText,
  setSpotlightOpen,
  setSpotlightSource,
  setSpotlightTab,
  slotOrder,
  spotlightOpen,
  spotlightSource,
  spotlightTab,
  theme,
}
