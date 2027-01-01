import { render, screen, waitFor } from "@solidjs/testing-library"
import userEvent from "@testing-library/user-event"
import { beforeEach, describe, expect, it, vi } from "vitest"
import { App } from "../App"
import { DOWNLOAD_TARGETS, RELEASE_TAG, RELEASE_VERSION } from "../lib/downloads"
import { navigateHome } from "../lib/router"
import {
  setFreezeOpen,
  setLocale,
  setPrivacyAllowed,
  setSpotlightOpen,
  setTheme,
} from "../lib/store"

function goTo(url: string) {
  window.history.pushState({}, "", url)
  window.dispatchEvent(new PopStateEvent("popstate"))
}

describe("Myaoi website SEO, bilingual routing, and 404 handling", () => {
  beforeEach(() => {
    navigateHome()
    setLocale("zh")
    setTheme("light")
    setSpotlightOpen(false)
    setFreezeOpen(false)
    setPrivacyAllowed(new Set<string>())
  })

  it("sets Chinese SEO metadata, hreflang links, and SoftwareApplication JSON-LD on /", () => {
    render(() => <App />)

    expect(document.documentElement.lang).toBe("zh-CN")
    expect(document.title).toContain("Myaoi 喵译")
    expect(
      document.head.querySelector('link[rel="canonical"]')?.getAttribute("href")
    ).toBe("https://myaoi.ayuilos.me/")

    const alternates = Array.from(
      document.head.querySelectorAll('link[rel="alternate"][hreflang]')
    ).map((el) => [el.getAttribute("hreflang"), el.getAttribute("href")])
    expect(alternates).toEqual([
      ["zh-CN", "https://myaoi.ayuilos.me/"],
      ["en", "https://myaoi.ayuilos.me/en"],
      ["x-default", "https://myaoi.ayuilos.me/"],
    ])

    const jsonLdEl = document.head.querySelector("script#myaoi-jsonld")
    expect(jsonLdEl).toBeTruthy()
    const parsed = JSON.parse(jsonLdEl!.textContent || "{}") as {
      "@graph": Array<{
        "@type": string
        softwareVersion?: string
        operatingSystem?: string
        offers?: { price?: string }
      }>
    }
    const appNode = parsed["@graph"].find((n) => n["@type"] === "SoftwareApplication")
    expect(appNode?.softwareVersion).toBe(RELEASE_VERSION)
    expect(appNode?.operatingSystem).toBe("macOS, Windows, Linux")
    expect(appNode?.offers?.price).toBe("0")
  })

  it("syncs /en route and English metadata on language toggle and direct /en navigation", async () => {
    const user = userEvent.setup()
    render(() => <App />)

    await user.click(screen.getByRole("button", { name: "切换界面语言" }))
    expect(window.location.pathname).toBe("/en")
    expect(document.documentElement.lang).toBe("en")
    expect(document.title).toContain("Native Desktop AI Translator")
    expect(
      document.head.querySelector('link[rel="canonical"]')?.getAttribute("href")
    ).toBe("https://myaoi.ayuilos.me/en")
    expect(screen.getByRole("heading", { level: 1 }).textContent).toContain(
      "Select, summon, translated."
    )

    goTo("/en")
    await waitFor(() => {
      expect(document.documentElement.lang).toBe("en")
      expect(
        document.head.querySelector('link[rel="canonical"]')?.getAttribute("href")
      ).toBe("https://myaoi.ayuilos.me/en")
    })
  })

  it("canonicalizes /download?target=* and /en/download?target=*, exposes direct package links, and skips auto-download for bots", async () => {
    const origUa = navigator.userAgent
    const clickedDownloads: string[] = []
    const clickSpy = vi
      .spyOn(HTMLAnchorElement.prototype, "click")
      .mockImplementation(function (this: HTMLAnchorElement) {
        if (this.hasAttribute("download")) {
          clickedDownloads.push(this.getAttribute("href") || "")
        }
      })

    try {
      Object.defineProperty(navigator, "userAgent", {
        configurable: true,
        value:
          "Mozilla/5.0 (compatible; Googlebot/2.1; +http://www.google.com/bot.html)",
      })

      goTo("/download?target=win-amd64")
      const view = render(() => <App />)

      expect(document.documentElement.lang).toBe("zh-CN")
      expect(document.title).toContain(RELEASE_TAG)
      expect(
        document.head.querySelector('link[rel="canonical"]')?.getAttribute("href")
      ).toBe("https://myaoi.ayuilos.me/download")
      expect(clickedDownloads).toEqual([])

      // All 3 OS families expose direct crawlable installer links
      expect(
        screen.getByRole("link", { name: DOWNLOAD_TARGETS["mac-arm64"].filename }).getAttribute("href")
      ).toBe(DOWNLOAD_TARGETS["mac-arm64"].cf)
      expect(
        screen.getByRole("link", { name: DOWNLOAD_TARGETS["win-amd64"].filename }).getAttribute("href")
      ).toBe(DOWNLOAD_TARGETS["win-amd64"].cf)
      expect(
        screen
          .getByRole("link", { name: DOWNLOAD_TARGETS["linux-deb-amd64"].filename })
          .getAttribute("href")
      ).toBe(DOWNLOAD_TARGETS["linux-deb-amd64"].cf)

      Object.defineProperty(navigator, "userAgent", {
        configurable: true,
        value: "Mozilla/5.0 (compatible; Baiduspider/2.0; +http://www.baidu.com/search/spider.html)",
      })
      goTo("/en/download?target=mac-arm64")
      await waitFor(() => {
        expect(document.documentElement.lang).toBe("en")
        expect(
          document.head.querySelector('link[rel="canonical"]')?.getAttribute("href")
        ).toBe("https://myaoi.ayuilos.me/en/download")
      })
      expect(clickedDownloads).toEqual([])

      view.unmount()
    } finally {
      clickSpy.mockRestore()
      Object.defineProperty(navigator, "userAgent", {
        configurable: true,
        value: origUa,
      })
    }
  })

  it("renders NotFoundPage with noindex, nofollow and no canonical on unknown routes", async () => {
    goTo("/this-page-does-not-exist")
    render(() => <App />)

    expect(screen.getByRole("heading", { level: 1 }).textContent).toBe("页面未找到")
    expect(
      document.head.querySelector('meta[name="robots"]')?.getAttribute("content")
    ).toBe("noindex, nofollow")
    expect(document.head.querySelector('link[rel="canonical"]')).toBeNull()
    expect(document.head.querySelector("script#myaoi-jsonld")).toBeNull()
  })
})
