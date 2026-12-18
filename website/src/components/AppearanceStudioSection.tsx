import { Button } from "@ui-sdk/solid/button"
import { Tabs, TabsList, TabsTab } from "@ui-sdk/solid/tabs"
import { createSignal, For } from "solid-js"
import { appendTrace, copy, theme, toaster } from "../lib/store"
import { BookCatMark } from "./BookCatMark"

type PresetId = "cerulean" | "obsidian" | "kaki" | "matcha" | "nord" | "rose"
type GlassId = "clear" | "frosted" | "solid"
type FontId = "sans" | "serif" | "mono"
type BackdropId = "sky" | "darkcode" | "paper"

interface StudioPreset {
  id: PresetId
  zh: string
  en: string
  accent: string
  accentDark: string
  dot: string
  lightBg: string
  darkBg: string
  inkLight: string
  inkDark: string
  rail: string
}

const PRESETS: StudioPreset[] = [
  {
    id: "cerulean",
    zh: "晴空 Cerulean",
    en: "Cerulean",
    accent: "#2E77B8",
    accentDark: "#6CB4EE",
    dot: "linear-gradient(135deg, #6cb4ee, #2e77b8)",
    lightBg: "255, 255, 255",
    darkBg: "18, 28, 42",
    inkLight: "#14181F",
    inkDark: "#EEF4FB",
    rail: "linear-gradient(90deg, #2e77b8, #6cb4ee, #2e77b8)",
  },
  {
    id: "obsidian",
    zh: "水墨 Obsidian",
    en: "Obsidian",
    accent: "#1F1E1C",
    accentDark: "#E8E6E1",
    dot: "linear-gradient(135deg, #48484a, #141210)",
    lightBg: "252, 252, 250",
    darkBg: "20, 20, 22",
    inkLight: "#141210",
    inkDark: "#F4F3F0",
    rail: "linear-gradient(90deg, #5a5a5e, #d1d1d6, #5a5a5e)",
  },
  {
    id: "kaki",
    zh: "柿染 Kaki",
    en: "Kaki",
    accent: "#BC5638",
    accentDark: "#F18F50",
    dot: "linear-gradient(135deg, #f18f50, #bc5638)",
    lightBg: "255, 252, 247",
    darkBg: "32, 23, 21",
    inkLight: "#2A1815",
    inkDark: "#F8EFE6",
    rail: "linear-gradient(90deg, #bc5638, #f18f50, #bc5638)",
  },
  {
    id: "matcha",
    zh: "竹青 Matcha",
    en: "Matcha",
    accent: "#3B7A57",
    accentDark: "#79C298",
    dot: "linear-gradient(135deg, #79c298, #3b7a57)",
    lightBg: "250, 253, 250",
    darkBg: "19, 30, 24",
    inkLight: "#16241C",
    inkDark: "#EAF4EE",
    rail: "linear-gradient(90deg, #3b7a57, #79c298, #3b7a57)",
  },
  {
    id: "nord",
    zh: "冷岩 Nord",
    en: "Nord",
    accent: "#4A6B8A",
    accentDark: "#88C0D0",
    dot: "linear-gradient(135deg, #88c0d0, #4a6b8a)",
    lightBg: "248, 251, 254",
    darkBg: "22, 29, 38",
    inkLight: "#1B2633",
    inkDark: "#ECEFF4",
    rail: "linear-gradient(90deg, #4a6b8a, #88c0d0, #4a6b8a)",
  },
  {
    id: "rose",
    zh: "暮樱 Rose",
    en: "Rose",
    accent: "#A84E68",
    accentDark: "#E593AA",
    dot: "linear-gradient(135deg, #e593aa, #a84e68)",
    lightBg: "255, 251, 252",
    darkBg: "34, 22, 28",
    inkLight: "#2B171E",
    inkDark: "#F9EEF2",
    rail: "linear-gradient(90deg, #a84e68, #e593aa, #a84e68)",
  },
]

export function AppearanceStudioSection() {
  const [presetId, setPresetId] = createSignal<PresetId>("cerulean")
  const [glass, setGlass] = createSignal<GlassId>("clear")
  const [font, setFont] = createSignal<FontId>("sans")
  const [backdrop, setBackdrop] = createSignal<BackdropId>("sky")
  const [activeAi, setActiveAi] = createSignal<string>("")

  const current = () => PRESETS.find((p) => p.id === presetId()) ?? PRESETS[0]
  const isDark = () => theme() === "dark"
  const activeAccent = () => (isDark() ? current().accentDark : current().accent)
  const activeAccentFg = () =>
    isDark() && current().id === "obsidian" ? "#141210" : "#ffffff"

  const cliCommand = () =>
    `myaoi cli theme set --preset ${presetId()} --glass ${glass()} --font ${font()}`

  const panelStyle = () => {
    const p = current()
    const g = glass()
    const alpha = g === "solid" ? 1 : g === "frosted" ? 0.88 : 0.74
    const rgb = isDark() ? p.darkBg : p.lightBg
    const ink = isDark() ? p.inkDark : p.inkLight
    const fontVar =
      font() === "serif"
        ? "var(--font-serif)"
        : font() === "mono"
          ? "var(--font-mono)"
          : "var(--font-sans)"
    return {
      background: `rgba(${rgb}, ${alpha})`,
      "backdrop-filter":
        g === "solid"
          ? "none"
          : g === "clear"
            ? "saturate(200%) blur(28px)"
            : "saturate(150%) blur(20px)",
      color: ink,
      "border-color":
        g === "solid"
          ? "var(--border-strong)"
          : isDark()
            ? "rgba(255,255,255,0.18)"
            : "rgba(255,255,255,0.74)",
      "font-family": fontVar,
    }
  }

  const applyMood = (mood: "forest" | "eink" | "mint") => {
    setActiveAi(mood)
    if (mood === "forest") {
      setPresetId("matcha")
      setGlass("frosted")
      setFont("serif")
    } else if (mood === "eink") {
      setPresetId("obsidian")
      setGlass("solid")
      setFont("serif")
    } else {
      setPresetId("cerulean")
      setGlass("clear")
      setFont("mono")
    }
    appendTrace(`AI Theme · ${mood}`, 0, 18)
  }

  const copyCli = async () => {
    try {
      await navigator.clipboard?.writeText(cliCommand())
    } catch {
      // Clipboard may be unavailable in jsdom or non-secure origins
    }
    toaster.success(copy().toastCopiedCmd)
  }

  const presetLabel = (p: StudioPreset) =>
    copy().brandName.includes("喵译") ? p.zh : p.en

  return (
    <section id="studio" class="apple-band apple-band-white">
      <div class="container">
        <div class="chapter-head">
          <div class="chapter-kicker">{copy().studioKicker}</div>
          <h2 class="chapter-title">{copy().studioTitle}</h2>
          <p class="chapter-desc">{copy().studioDesc}</p>
        </div>

        <div class="appearance-studio-grid">
          <div class="appearance-controls">
            <div>
              <div class="ctrl-label">
                <span>{copy().studioCtrlPreset}</span>
                <span class="ctrl-hex">{activeAccent()}</span>
              </div>
              <div class="preset-grid">
                <For each={PRESETS}>
                  {(p) => (
                    <Button
                      class="preset-btn"
                      data-active={presetId() === p.id ? "true" : "false"}
                      onClick={() => {
                        setPresetId(p.id)
                        setActiveAi("")
                      }}
                    >
                      <span class="preset-dot" style={{ background: p.dot }} aria-hidden="true" />
                      <span>{presetLabel(p)}</span>
                    </Button>
                  )}
                </For>
              </div>
            </div>

            <div>
              <div class="ctrl-label">{copy().studioCtrlGlass}</div>
              <Tabs
                value={glass()}
                onValueChange={(next) => {
                  if (next === "clear" || next === "frosted" || next === "solid") {
                    setGlass(next)
                    setActiveAi("")
                  }
                }}
              >
                <TabsList class="segment-list studio-seg" aria-label={copy().studioCtrlGlass}>
                  <TabsTab value="clear" class="segment-tab">
                    {copy().studioGlassClear}
                  </TabsTab>
                  <TabsTab value="frosted" class="segment-tab">
                    {copy().studioGlassFrosted}
                  </TabsTab>
                  <TabsTab value="solid" class="segment-tab">
                    {copy().studioGlassSolid}
                  </TabsTab>
                </TabsList>
              </Tabs>
            </div>

            <div>
              <div class="ctrl-label">{copy().studioCtrlFont}</div>
              <Tabs
                value={font()}
                onValueChange={(next) => {
                  if (next === "sans" || next === "serif" || next === "mono") {
                    setFont(next)
                    setActiveAi("")
                  }
                }}
              >
                <TabsList class="segment-list studio-seg" aria-label={copy().studioCtrlFont}>
                  <TabsTab value="sans" class="segment-tab">
                    {copy().studioFontSans}
                  </TabsTab>
                  <TabsTab value="serif" class="segment-tab">
                    {copy().studioFontSerif}
                  </TabsTab>
                  <TabsTab value="mono" class="segment-tab">
                    {copy().studioFontMono}
                  </TabsTab>
                </TabsList>
              </Tabs>
            </div>

            <div>
              <div class="ctrl-label">{copy().studioCtrlAI}</div>
              <div class="ai-chips">
                <Button
                  class="ai-chip"
                  data-active={activeAi() === "forest" ? "true" : "false"}
                  onClick={() => applyMood("forest")}
                >
                  <span>{copy().studioAiForest}</span>
                </Button>
                <Button
                  class="ai-chip"
                  data-active={activeAi() === "eink" ? "true" : "false"}
                  onClick={() => applyMood("eink")}
                >
                  <span>{copy().studioAiEink}</span>
                </Button>
                <Button
                  class="ai-chip"
                  data-active={activeAi() === "mint" ? "true" : "false"}
                  onClick={() => applyMood("mint")}
                >
                  <span>{copy().studioAiMint}</span>
                </Button>
              </div>
            </div>

            <div class="studio-cli-bar">
              <code class="studio-cli-code">{`$ ${cliCommand()}`}</code>
              <Button class="btn btn-ghost btn-sm" onClick={copyCli}>
                <span>{copy().studioCopyCli}</span>
              </Button>
            </div>
          </div>

          <div class={`appearance-stage bg-${backdrop()}`}>
            <img
              class="appearance-bg-img"
              src="/art/cerulean-sky.jpg"
              alt=""
              aria-hidden="true"
            />
            <pre class="appearance-code-bg" aria-hidden="true">
{`func ResolveActiveTheme(cfg Config) CustomTheme {
  if cfg.CustomPalette != nil { return *cfg.CustomPalette }
  return DeriveThemeFromAccent(cfg.CustomAccent)
}
// Clear Liquid Glass WCAG AA contrast veil active over dark pages.`}
            </pre>

            <div class="studio-island-pill">
              <span
                class="studio-island-dot"
                style={{ background: current().accentDark }}
                aria-hidden="true"
              />
              <span>{`Myaoi · ${presetLabel(current())}`}</span>
              <span class="studio-island-meta">60fps Silk</span>
            </div>

            <div class="studio-panel-preview" style={panelStyle()}>
              <div class="studio-silk-rail" style={{ background: current().rail }} />
              <div class="studio-preview-top">
                <div class="studio-preview-tabs">
                  <span style={{ color: activeAccent(), display: "inline-flex" }}>
                    <BookCatMark class="studio-preview-mark" />
                  </span>
                  <span
                    class="studio-preview-tab active"
                    style={{ background: activeAccent(), color: activeAccentFg() }}
                  >
                    {copy().tabTranslate}
                  </span>
                  <span class="studio-preview-tab">{copy().tabRewrite}</span>
                  <span class="studio-preview-tab">{copy().tabOcr}</span>
                </div>
                <span class="studio-preview-badge">{`${glass()} · ${font()}`}</span>
              </div>
              <div class="studio-preview-body">
                <div class="studio-preview-source">{copy().studioSampleLabel}</div>
                <p>{copy().studioSampleText}</p>
              </div>
              <div class="studio-preview-foot">
                <span>{copy().studioWcagNotice}</span>
                <span
                  class="studio-preview-cta"
                  style={{ background: activeAccent(), color: activeAccentFg() }}
                >
                  {copy().bentoReplaceKeyLabel}
                </span>
              </div>
            </div>

            <Tabs
              value={backdrop()}
              onValueChange={(next) => {
                if (next === "sky" || next === "darkcode" || next === "paper") {
                  setBackdrop(next)
                }
              }}
            >
              <TabsList class="studio-bg-switcher" aria-label="Preview Desktop Backdrop">
                <TabsTab value="sky" class="studio-bg-pill">
                  {copy().studioBgSky}
                </TabsTab>
                <TabsTab value="darkcode" class="studio-bg-pill">
                  {copy().studioBgDarkCode}
                </TabsTab>
                <TabsTab value="paper" class="studio-bg-pill">
                  {copy().studioBgPaper}
                </TabsTab>
              </TabsList>
            </Tabs>
          </div>
        </div>
      </div>
    </section>
  )
}
