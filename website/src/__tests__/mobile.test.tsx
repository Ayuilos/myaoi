import { render, screen } from "@solidjs/testing-library"
import userEvent from "@testing-library/user-event"
import { createAgent } from "@ui-sdk/solid/agent"
import { afterEach, beforeEach, describe, expect, it } from "vitest"
import { App } from "../App"
import { MIFFAN_SITE_URL } from "../lib/downloads"
import { navigateHome } from "../lib/router"
import { setLocale, setTheme } from "../lib/store"

const agent = createAgent({ allow: () => true })
const originalMatchMedia = window.matchMedia

describe("Myaoi mobile non-interactive view & Miffan Android recommendation", () => {
  beforeEach(() => {
    navigateHome()
    setLocale("zh")
    setTheme("light")
    Object.defineProperty(window, "matchMedia", {
      configurable: true,
      writable: true,
      value: (query: string) => ({
        matches: query.includes("max-width: 767px"),
        media: query,
        onchange: null,
        addListener: () => {},
        removeListener: () => {},
        addEventListener: () => {},
        removeEventListener: () => {},
        dispatchEvent: () => false,
      }),
    })
  })

  afterEach(() => {
    Object.defineProperty(window, "matchMedia", {
      configurable: true,
      writable: true,
      value: originalMatchMedia,
    })
  })

  it("shows pure feature overview and Miffan Android card without desktop interactive sandboxes", () => {
    render(() => <App />)

    expect(screen.getByRole("button", { name: "复制网址，在电脑打开" })).toBeTruthy()
    expect(screen.getByText("Android")).toBeTruthy()
    expect(screen.getByText("Miffan（米饭）")).toBeTruthy()

    const miffanCta = screen.getByRole("link", { name: "去试试" })
    expect(miffanCta.getAttribute("href")).toBe(MIFFAN_SITE_URL)
    expect(screen.queryByText("miffan.ayuilos.me")).toBeNull()

    expect(screen.getByText("划词即译，原地替换")).toBeTruthy()
    expect(screen.getByText("拖一拖排序，一次同时看译文和要点")).toBeTruthy()
    expect(screen.getByText("发给 AI 之前，先在本地把隐私藏起来")).toBeTruthy()
    expect(screen.getByText("定格屏幕框选翻译，记录本地随时找回")).toBeTruthy()

    expect(screen.queryByRole("tablist", { name: "Pipeline Studio Tabs" })).toBeNull()
    expect(screen.queryByRole("tablist", { name: "Privacy Masking View" })).toBeNull()
    expect(screen.queryByRole("button", { name: /体验定格截屏/ })).toBeNull()
    expect(screen.queryByText(/Cloudflare/i)).toBeNull()
  })

  it("switches to English and passes ui-sdk agent naming checks on mobile", async () => {
    const user = userEvent.setup()
    render(() => <App />)

    const components = agent
      .snapshot()
      .filter(
        (entry) =>
          !entry.offPage &&
          entry.component !== "more" &&
          entry.component !== "closed"
      )

    for (const entry of components) {
      expect(
        entry.label,
        `${entry.component} ${entry.ref} has no name`
      ).toBeTruthy()
    }

    await user.click(screen.getByRole("button", { name: "切换界面语言" }))
    expect(screen.getByText("Miffan")).toBeTruthy()
    expect(screen.getByRole("link", { name: "Try it" })).toBeTruthy()
    expect(screen.getByRole("button", { name: "Copy link to open on desktop" })).toBeTruthy()
  })
})
