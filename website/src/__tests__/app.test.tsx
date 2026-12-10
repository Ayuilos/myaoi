import { render, screen } from "@solidjs/testing-library"
import userEvent from "@testing-library/user-event"
import { beforeEach, describe, expect, it } from "vitest"
import { App } from "../App"
import { DOWNLOADS } from "../lib/downloads"
import {
  setFreezeOpen,
  setLocale,
  setPrivacyAllowed,
  setSpotlightOpen,
  setTheme,
} from "../lib/store"

describe("Myaoi website interactive flows", () => {
  beforeEach(() => {
    setLocale("zh")
    setTheme("light")
    setSpotlightOpen(false)
    setFreezeOpen(false)
    setPrivacyAllowed(new Set<string>())
  })

  it("toggles language and theme cleanly", async () => {
    const user = userEvent.setup()
    render(() => <App />)

    expect(screen.getByRole("heading", { level: 1 }).textContent).toContain("划词即译")

    await user.click(screen.getByRole("button", { name: "切换界面语言" }))
    expect(screen.getByRole("heading", { level: 1 }).textContent).toContain("Select, summon")

    await user.click(screen.getByRole("button", { name: "Switch to dark theme" }))
    expect(document.documentElement.getAttribute("data-theme")).toBe("dark")
  })

  it("replaces and restores a Hero sentence in place", async () => {
    const user = userEvent.setup()
    render(() => <App />)

    const replaceBtns = screen.getAllByRole("button", { name: /原地替换网页文字/ })
    await user.click(replaceBtns[0])

    expect(screen.getByRole("button", { name: /恢复英文原文/ })).toBeTruthy()
  })

  it("allows PII in privacy X-Ray while keeping API key locked", async () => {
    const user = userEvent.setup()
    render(() => <App />)

    expect(screen.getByText("已自动保护 4 项")).toBeTruthy()
    expect(screen.getByText("密钥不可放行")).toBeTruthy()

    const allowEmail = screen.getByRole("button", { name: /放行 邮箱 alice@corp.com/ })
    await user.click(allowEmail)

    expect(screen.getByText("已自动保护 3 项")).toBeTruthy()
  })

  it("opens Freeze OCR overlay and confirms into Spotlight OCR", async () => {
    const user = userEvent.setup()
    render(() => <App />)

    await user.click(screen.getByRole("button", { name: /体验定格截屏/ }))
    expect(screen.getByRole("dialog", { name: /体验定格截屏/ })).toBeTruthy()

    await user.click(screen.getByRole("button", { name: /识别并翻译 ↵/ }))
    expect(screen.queryByRole("dialog", { name: /体验定格截屏/ })).toBeNull()
  })

  it("uses Cloudflare as default download with GitHub fallback and omits numbered eyebrows", () => {
    render(() => <App />)

    const primaryCta = screen.getByRole("link", { name: /下载 macOS 版 · v0\.2\.4/ })
    expect(primaryCta.getAttribute("href")).toBe(DOWNLOADS.macArm64.cf)
    expect(DOWNLOADS.macArm64.cf).toContain("myaoi-dl.ayuilos.me/v0.2.4/")

    const githubFallbacks = screen.getAllByRole("link", { name: "GitHub 备用下载" })
    expect(githubFallbacks.length).toBeGreaterThanOrEqual(2)
    expect(githubFallbacks[0].getAttribute("href")).toBe(DOWNLOADS.macArm64.github)

    expect(screen.queryByText(/^0[1-4]\s*\//)).toBeNull()
  })
})
