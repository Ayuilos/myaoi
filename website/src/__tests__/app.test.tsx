import { render, screen, waitFor } from "@solidjs/testing-library"
import userEvent from "@testing-library/user-event"
import { beforeEach, describe, expect, it, vi } from "vitest"
import { App } from "../App"
import { DOWNLOAD_TARGETS, DOWNLOADS, RELEASE_TAG, SHOWCASE_TAG } from "../lib/downloads"
import { classifyWebGlArch } from "../lib/platform"
import { downloadTarget, navigateHome } from "../lib/router"
import {
  setFreezeOpen,
  setLocale,
  setPrivacyAllowed,
  setSpotlightOpen,
  setTheme,
} from "../lib/store"

describe("Myaoi website interactive flows", () => {
  beforeEach(() => {
    navigateHome()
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

    const restoreBtn = screen.getByRole("button", { name: /恢复英文原文/ })
    expect(restoreBtn).toBeTruthy()
    await user.click(restoreBtn)
    expect(screen.getAllByRole("button", { name: /原地替换网页文字/ }).length).toBeGreaterThanOrEqual(1)
  })

  it("offers restore in Spotlight dialog after replacing the active sentence", async () => {
    const user = userEvent.setup()
    render(() => <App />)

    const tryBtns = screen.getAllByRole("button", { name: /试用面板/ })
    await user.click(tryBtns[0])

    const replaceBtns = screen.getAllByRole("button", { name: /原地替换网页文字/ })
    await user.click(replaceBtns[replaceBtns.length - 1])

    await user.click(tryBtns[0])
    const restoreBtns = screen.getAllByRole("button", { name: /恢复英文原文/ })
    expect(restoreBtns.length).toBeGreaterThanOrEqual(1)

    await user.click(restoreBtns[restoreBtns.length - 1])
    expect(screen.getAllByRole("button", { name: /原地替换网页文字/ }).length).toBeGreaterThanOrEqual(1)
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

  it("updates Appearance Studio preset, glass material, and AI mood CLI command live", async () => {
    const user = userEvent.setup()
    render(() => <App />)

    await user.click(screen.getByRole("button", { name: "竹青 Matcha" }))
    expect(
      screen.getByText("$ myaoi cli theme set --preset matcha --glass clear --font sans")
    ).toBeTruthy()

    await user.click(screen.getByRole("tab", { name: "标准毛玻璃" }))
    expect(
      screen.getByText("$ myaoi cli theme set --preset matcha --glass frosted --font sans")
    ).toBeTruthy()

    await user.click(screen.getByRole("button", { name: "极简墨水屏 · 实底" }))
    expect(
      screen.getByText("$ myaoi cli theme set --preset obsidian --glass solid --font serif")
    ).toBeTruthy()
  })

  it("opens Freeze OCR overlay and confirms into Spotlight OCR", async () => {
    const user = userEvent.setup()
    render(() => <App />)

    await user.click(screen.getByRole("button", { name: /体验定格截屏/ }))
    expect(screen.getByRole("dialog", { name: /体验定格截屏/ })).toBeTruthy()

    await user.click(screen.getByRole("button", { name: /识别并翻译 ↵/ }))
    expect(screen.queryByRole("dialog", { name: /体验定格截屏/ })).toBeNull()
  })

  it("navigates to /download guide page and switches across macOS, Windows, and Linux", async () => {
    const origUa = navigator.userAgent
    Object.defineProperty(navigator, "userAgent", {
      configurable: true,
      value: "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36",
    })
    try {
    const user = userEvent.setup()
    render(() => <App />)

    const primaryCta = screen.getByRole("link", {
      name: new RegExp(`下载 macOS 版 · ${RELEASE_TAG.replace(/\./g, "\\.")}`),
    })
    expect(primaryCta.getAttribute("href")).toBe("/download?target=mac-arm64")

    const githubFallbacks = screen.getAllByRole("link", { name: "GitHub 备用下载" })
    expect(githubFallbacks.length).toBeGreaterThanOrEqual(2)
    expect(githubFallbacks[0].getAttribute("href")).toBe(DOWNLOADS.macArm64.github)

    expect(screen.queryByText(/^0[1-4]\s*\//)).toBeNull()
    expect(screen.queryByText(/Cloudflare/i)).toBeNull()

    await user.click(primaryCta)
    expect(screen.getByRole("heading", { level: 1 }).textContent).toContain("正在下载 Myaoi 喵译")
    expect(screen.getByRole("link", { name: "点此手动下载" }).getAttribute("href")).toBe(
      DOWNLOADS.macArm64.cf
    )
    expect(screen.getByText("xattr -cr /Applications/Myaoi.app")).toBeTruthy()
    expect(screen.queryByText(/Cloudflare/i)).toBeNull()

    await user.click(screen.getByRole("button", { name: "Intel 芯片 (.dmg)" }))
    expect(screen.getByRole("link", { name: "点此手动下载" }).getAttribute("href")).toBe(
      DOWNLOADS.macAmd64.cf
    )

    await user.click(screen.getByRole("tab", { name: "Windows" }))
    expect(screen.getByRole("link", { name: "点此手动下载" }).getAttribute("href")).toBe(
      DOWNLOAD_TARGETS["win-amd64"].cf
    )
    expect(screen.getByText(/Windows 已保护你的电脑/)).toBeTruthy()
    expect(screen.queryByText(/Cloudflare/i)).toBeNull()

    await user.click(screen.getByRole("tab", { name: "Linux" }))
    expect(screen.getByRole("link", { name: "点此手动下载" }).getAttribute("href")).toBe(
      DOWNLOAD_TARGETS["linux-deb-amd64"].cf
    )
    expect(screen.getByText(/sudo apt install/)).toBeTruthy()
    expect(screen.getByText(/install\.sh/)).toBeTruthy()
    expect(screen.queryByText(/Cloudflare/i)).toBeNull()

    await user.click(screen.getByRole("button", { name: "Fedora / RHEL x64 (.rpm)" }))
    expect(screen.getByRole("link", { name: "点此手动下载" }).getAttribute("href")).toBe(
      DOWNLOAD_TARGETS["linux-rpm-amd64"].cf
    )
    expect(screen.getByText(/sudo dnf install/)).toBeTruthy()

    await user.click(screen.getByRole("button", { name: /返回官网首页/ }))
    expect(screen.getByRole("heading", { level: 1 }).textContent).toContain("划词即译")
    } finally {
      Object.defineProperty(navigator, "userAgent", {
        configurable: true,
        value: origUa,
      })
    }
  })

  it("auto-detects Windows visitor OS for primary Hero CTA", () => {
    const origUa = navigator.userAgent
    Object.defineProperty(navigator, "userAgent", {
      configurable: true,
      value: "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36",
    })
    try {
      render(() => <App />)
      const winCta = screen.getByRole("link", {
        name: new RegExp(`下载 Windows 版 · ${RELEASE_TAG.replace(/\./g, "\\.")}`),
      })
      expect(winCta.getAttribute("href")).toBe("/download?target=win-amd64")
    } finally {
      Object.defineProperty(navigator, "userAgent", {
        configurable: true,
        value: origUa,
      })
    }
  })

  it("opens the friendly macOS first-open help popover from footer", async () => {
    const user = userEvent.setup()
    render(() => <App />)

    await user.click(screen.getByRole("button", { name: "macOS 打不开？" }))
    expect(screen.getByText("macOS 首次打开提示")).toBeTruthy()
    expect(screen.getByRole("button", { name: "一键复制命令" })).toBeTruthy()
  })

  it("renders macOS shortcut symbols for macOS visitors", () => {
    const origUa = navigator.userAgent
    Object.defineProperty(navigator, "userAgent", {
      configurable: true,
      value: "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36",
    })
    try {
      render(() => <App />)
      expect(screen.getAllByText("⌥M").length).toBeGreaterThanOrEqual(2)
      expect(screen.getByText(/体验定格截屏 ⌥⇧M/)).toBeTruthy()
      expect(screen.getAllByText("⌘C").length).toBeGreaterThanOrEqual(1)
      expect(screen.getAllByText("⌘↵").length).toBeGreaterThanOrEqual(1)
      expect(screen.getByText("本次页面体验记录 (⌘Y)")).toBeTruthy()
      expect(screen.getByText("⌘1–4 快速切换")).toBeTruthy()
      expect(screen.queryByText("Alt+M")).toBeNull()
      expect(screen.queryByText("Ctrl+Enter")).toBeNull()
    } finally {
      Object.defineProperty(navigator, "userAgent", {
        configurable: true,
        value: origUa,
      })
    }
  })

  it("adapts all home-page shortcuts to Ctrl/Alt for Windows and Linux visitors", () => {
    const origUa = navigator.userAgent
    for (const ua of [
      "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36",
      "Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36",
    ]) {
      Object.defineProperty(navigator, "userAgent", {
        configurable: true,
        value: ua,
      })
      const view = render(() => <App />)
      try {
        expect(screen.getAllByText("Alt+M").length).toBeGreaterThanOrEqual(2)
        expect(screen.getByText(/体验定格截屏 Alt\+Shift\+M/)).toBeTruthy()
        expect(screen.getAllByText("Ctrl+C").length).toBeGreaterThanOrEqual(1)
        expect(screen.getAllByText("Ctrl+Enter").length).toBeGreaterThanOrEqual(1)
        expect(screen.getByText("本次页面体验记录 (Ctrl+Y)")).toBeTruthy()
        expect(screen.getByText("Ctrl+1–4 快速切换")).toBeTruthy()
        expect(screen.getByText(/Press Ctrl and Enter to replace/)).toBeTruthy()

        expect(screen.queryByText("⌥M")).toBeNull()
        expect(screen.queryByText(/⌥⇧M/)).toBeNull()
        expect(screen.queryByText("⌘C")).toBeNull()
        expect(screen.queryByText("⌘↵")).toBeNull()
        expect(screen.queryByText(/⌘Y/)).toBeNull()
        expect(screen.queryByText(/⌘1–4/)).toBeNull()
      } finally {
        view.unmount()
      }
    }
    Object.defineProperty(navigator, "userAgent", {
      configurable: true,
      value: origUa,
    })
  })

  it("renders locale-aware teaser film and supports pause, resume, and sound controls", async () => {
    const user = userEvent.setup()
    render(() => <App />)

    const video = document.querySelector("video.teaser-film-video") as HTMLVideoElement | null
    expect(video).toBeTruthy()
    expect(video?.getAttribute("src")).toBe("/video/myaoi-teaser-zh.mp4")

    const pauseBtn = screen.getByRole("button", { name: "暂停" })
    expect(pauseBtn.getAttribute("aria-pressed")).toBe("false")
    expect(document.querySelector(".teaser-film-paused-badge")).toBeNull()

    await user.click(pauseBtn)
    expect(screen.getByRole("button", { name: "播放" }).getAttribute("aria-pressed")).toBe("true")
    expect(document.querySelector(".teaser-film-paused-badge")).toBeTruthy()

    // Switching language while paused preserves paused state
    await user.click(screen.getByRole("button", { name: "切换界面语言" }))
    expect(video?.getAttribute("src")).toBe("/video/myaoi-teaser-en.mp4")
    expect(screen.getByRole("button", { name: "Play" }).getAttribute("aria-pressed")).toBe("true")

    // Clicking the video canvas resumes playback
    await user.click(video!)
    expect(screen.getByRole("button", { name: "Pause" }).getAttribute("aria-pressed")).toBe("false")
    expect(document.querySelector(".teaser-film-paused-badge")).toBeNull()

    // Sound toggle works cleanly
    const soundBtn = screen.getByRole("button", { name: "Sound On" })
    expect(soundBtn.getAttribute("aria-pressed")).toBe("false")
    await user.click(soundBtn)
    expect(screen.getByRole("button", { name: "Mute" }).getAttribute("aria-pressed")).toBe("true")
  })

  it("keeps footer and hero version labels synced with RELEASE_VERSION", async () => {
    const user = userEvent.setup()
    render(() => <App />)

    const checkFooterSync = () => {
      const footer = document.querySelector("footer.site-footer")
      expect(footer).toBeTruthy()
      const posterTag = footer?.querySelector(".mp-foot span")?.textContent
      const colophonKicker = footer?.querySelector(".footer-finale-copy .chapter-kicker")?.textContent
      expect(posterTag).toBe(SHOWCASE_TAG)
      expect(colophonKicker).toContain(SHOWCASE_TAG)
      expect(document.body.textContent).not.toContain("v0.3.0")
    }

    checkFooterSync()
    await user.click(screen.getByRole("button", { name: "切换界面语言" }))
    checkFooterSync()
  })

  it("auto-detects ARM64 Ubuntu via Firefox UA and exposes all 6 Linux targets", async () => {
    const origUa = navigator.userAgent
    Object.defineProperty(navigator, "userAgent", {
      configurable: true,
      value: "Mozilla/5.0 (X11; Ubuntu; Linux aarch64; rv:133.0) Gecko/20100101 Firefox/133.0",
    })
    const clickSpy = vi
      .spyOn(HTMLAnchorElement.prototype, "click")
      .mockImplementation(() => {})
    try {
      const user = userEvent.setup()
      render(() => <App />)

      const primaryCta = screen.getByRole("link", {
        name: new RegExp(`下载 Linux 版 · ${RELEASE_TAG.replace(/\./g, "\\.")}`),
      })
      expect(primaryCta.getAttribute("href")).toBe("/download?target=linux-deb-arm64")

      const headerDownload = document.querySelector("a.site-download-pill")
      expect(headerDownload?.getAttribute("href")).toBe("/download?target=linux-deb-arm64")

      const githubFallbacks = screen.getAllByRole("link", { name: "GitHub 备用下载" })
      expect(githubFallbacks[0].getAttribute("href")).toBe(DOWNLOAD_TARGETS["linux-deb-arm64"].github)

      const altRpm = screen.getByRole("link", { name: "RPM / 压缩包" })
      expect(altRpm.getAttribute("href")).toBe("/download?target=linux-rpm-arm64")

      const footerLinux = document.querySelector('footer a[href*="linux-"]')
      expect(footerLinux?.getAttribute("href")).toBe("/download?target=linux-deb-arm64")

      await user.click(primaryCta)
      expect(screen.getByRole("link", { name: "点此手动下载" }).getAttribute("href")).toBe(
        DOWNLOAD_TARGETS["linux-deb-arm64"].cf
      )
      expect(screen.getByText(/sudo apt install \.\/myaoi_.*_arm64\.deb/)).toBeTruthy()

      await user.click(screen.getByRole("button", { name: "Fedora / RHEL ARM64 (.rpm)" }))
      expect(screen.getByRole("link", { name: "点此手动下载" }).getAttribute("href")).toBe(
        DOWNLOAD_TARGETS["linux-rpm-arm64"].cf
      )
      expect(screen.getByText(/sudo dnf install \.\/myaoi-.*-1\.aarch64\.rpm/)).toBeTruthy()

      await user.click(screen.getByRole("button", { name: "通用压缩包 ARM64 (.tar.gz)" }))
      expect(screen.getByRole("link", { name: "点此手动下载" }).getAttribute("href")).toBe(
        DOWNLOAD_TARGETS["linux-tar-arm64"].cf
      )
      expect(screen.getByText(/tar -xzf myaoi-.*-linux-arm64\.tar\.gz/)).toBeTruthy()
    } finally {
      clickSpy.mockRestore()
      Object.defineProperty(navigator, "userAgent", {
        configurable: true,
        value: origUa,
      })
    }
  })

  it("upgrades reduced Chromium Linux x86_64 UA to ARM64 via Client Hints and avoids premature amd64 downloads", async () => {
    const origUa = navigator.userAgent
    const origUaDataDesc = Object.getOwnPropertyDescriptor(navigator, "userAgentData")
    const clickedHrefs: string[] = []
    const clickSpy = vi
      .spyOn(HTMLAnchorElement.prototype, "click")
      .mockImplementation(function (this: HTMLAnchorElement) {
        if (this.hasAttribute("download")) {
          clickedHrefs.push(this.getAttribute("href") || "")
        }
      })

    Object.defineProperty(navigator, "userAgent", {
      configurable: true,
      value:
        "Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36",
    })

    let resolveHomeHints!: (v: { architecture: string; bitness: string }) => void
    Object.defineProperty(navigator, "userAgentData", {
      configurable: true,
      value: {
        platform: "Linux",
        getHighEntropyValues: () =>
          new Promise<{ architecture: string; bitness: string }>((resolve) => {
            resolveHomeHints = resolve
          }),
      },
    })

    try {
      const homeView = render(() => <App />)
      resolveHomeHints({ architecture: "arm", bitness: "64" })

      await waitFor(() => {
        const primaryCta = screen.getByRole("link", {
          name: new RegExp(`下载 Linux 版 · ${RELEASE_TAG.replace(/\./g, "\\.")}`),
        })
        expect(primaryCta.getAttribute("href")).toBe("/download?target=linux-deb-arm64")
      })

      const headerDownload = document.querySelector("a.site-download-pill")
      expect(headerDownload?.getAttribute("href")).toBe("/download?target=linux-deb-arm64")
      const footerLinux = document.querySelector('footer a[href*="linux-"]')
      expect(footerLinux?.getAttribute("href")).toBe("/download?target=linux-deb-arm64")
      homeView.unmount()

      // Direct /download navigation while Client Hints is pending must not trigger an amd64 download first.
      let resolveDirectHints!: (v: { architecture: string; bitness: string }) => void
      Object.defineProperty(navigator, "userAgentData", {
        configurable: true,
        value: {
          platform: "Linux",
          getHighEntropyValues: () =>
            new Promise<{ architecture: string; bitness: string }>((resolve) => {
              resolveDirectHints = resolve
            }),
        },
      })

      window.history.pushState({}, "", "/download")
      window.dispatchEvent(new PopStateEvent("popstate"))
      const directView = render(() => <App />)

      expect(clickedHrefs).toEqual([])

      resolveDirectHints({ architecture: "arm", bitness: "64" })

      await waitFor(() => {
        expect(clickedHrefs).toEqual([DOWNLOAD_TARGETS["linux-deb-arm64"].cf])
      })
      expect(window.location.search).toBe("?target=linux-deb-arm64")
      expect(screen.getByRole("link", { name: "点此手动下载" }).getAttribute("href")).toBe(
        DOWNLOAD_TARGETS["linux-deb-arm64"].cf
      )
      directView.unmount()
    } finally {
      clickSpy.mockRestore()
      Object.defineProperty(navigator, "userAgent", {
        configurable: true,
        value: origUa,
      })
      if (origUaDataDesc) {
        Object.defineProperty(navigator, "userAgentData", origUaDataDesc)
      } else {
        delete (navigator as Navigator & { userAgentData?: unknown }).userAgentData
      }
      navigateHome()
    }
  })

  it("auto-detects Fedora ARM64, Windows ARM64, and Intel Mac with matching alternate links", async () => {
    const origUa = navigator.userAgent
    const origUaDataDesc = Object.getOwnPropertyDescriptor(navigator, "userAgentData")
    try {
      Object.defineProperty(navigator, "userAgent", {
        configurable: true,
        value: "Mozilla/5.0 (X11; Fedora; Linux aarch64; rv:133.0) Gecko/20100101 Firefox/133.0",
      })
      delete (navigator as Navigator & { userAgentData?: unknown }).userAgentData
      const fedoraView = render(() => <App />)
      expect(
        screen
          .getByRole("link", {
            name: new RegExp(`下载 Linux 版 · ${RELEASE_TAG.replace(/\./g, "\\.")}`),
          })
          .getAttribute("href")
      ).toBe("/download?target=linux-rpm-arm64")
      expect(screen.getByRole("link", { name: "DEB / 压缩包" }).getAttribute("href")).toBe(
        "/download?target=linux-deb-arm64"
      )
      fedoraView.unmount()

      Object.defineProperty(navigator, "userAgent", {
        configurable: true,
        value:
          "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 Chrome/131.0.0.0 Safari/537.36",
      })
      Object.defineProperty(navigator, "userAgentData", {
        configurable: true,
        value: {
          platform: "Windows",
          getHighEntropyValues: async () => ({ architecture: "arm", bitness: "64" }),
        },
      })
      const winArmView = render(() => <App />)
      await waitFor(() => {
        expect(
          screen
            .getByRole("link", {
              name: new RegExp(`下载 Windows 版 · ${RELEASE_TAG.replace(/\./g, "\\.")}`),
            })
            .getAttribute("href")
        ).toBe("/download?target=win-arm64")
      })
      expect(screen.getByRole("link", { name: "64 位 (x64) 版" }).getAttribute("href")).toBe(
        "/download?target=win-amd64"
      )
      winArmView.unmount()

      Object.defineProperty(navigator, "userAgent", {
        configurable: true,
        value:
          "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 Chrome/131.0.0.0 Safari/537.36",
      })
      Object.defineProperty(navigator, "userAgentData", {
        configurable: true,
        value: {
          platform: "macOS",
          getHighEntropyValues: async () => ({ architecture: "x86", bitness: "64" }),
        },
      })
      const intelMacView = render(() => <App />)
      await waitFor(() => {
        expect(
          screen
            .getByRole("link", {
              name: new RegExp(`下载 macOS 版 · ${RELEASE_TAG.replace(/\./g, "\\.")}`),
            })
            .getAttribute("href")
        ).toBe("/download?target=mac-amd64")
      })
      expect(screen.getByRole("link", { name: "Apple 芯片版" }).getAttribute("href")).toBe(
        "/download?target=mac-arm64"
      )
      intelMacView.unmount()
    } finally {
      Object.defineProperty(navigator, "userAgent", {
        configurable: true,
        value: origUa,
      })
      if (origUaDataDesc) {
        Object.defineProperty(navigator, "userAgentData", origUaDataDesc)
      } else {
        delete (navigator as Navigator & { userAgentData?: unknown }).userAgentData
      }
    }
  })

  it("classifies Safari and Firefox WebGL GPU info accurately for architecture fallback", () => {
    expect(
      classifyWebGlArch("macos", {
        renderer: "Apple GPU",
        hasEtcOrAstc: true,
        hasS3tc: true,
      })
    ).toBe("arm64")
    expect(
      classifyWebGlArch("macos", {
        renderer: "Apple GPU",
        hasEtcOrAstc: false,
        hasS3tc: true,
      })
    ).toBe("amd64")
    expect(
      classifyWebGlArch("macos", {
        renderer: "ANGLE (Intel, Intel(R) Iris(TM) Plus Graphics, OpenGL 4.1)",
        hasEtcOrAstc: false,
        hasS3tc: true,
      })
    ).toBe("amd64")
    expect(
      classifyWebGlArch("macos", {
        renderer: "Apple M3",
        hasEtcOrAstc: true,
        hasS3tc: true,
      })
    ).toBe("arm64")
    expect(
      classifyWebGlArch("windows", {
        renderer: "ANGLE (Qualcomm, Adreno (TM) X1-85, Direct3D11)",
        hasEtcOrAstc: false,
        hasS3tc: true,
      })
    ).toBe("arm64")
  })

  it("honors ?os=linux&arch=arm64 and ?arch=arm64 query params on /download", () => {
    const origUa = navigator.userAgent
    Object.defineProperty(navigator, "userAgent", {
      configurable: true,
      value: "Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36",
    })
    try {
      window.history.pushState({}, "", "/download?os=linux&arch=arm64")
      window.dispatchEvent(new PopStateEvent("popstate"))
      expect(downloadTarget()).toBe("linux-deb-arm64")

      window.history.pushState({}, "", "/download?arch=arm64")
      window.dispatchEvent(new PopStateEvent("popstate"))
      expect(downloadTarget()).toBe("linux-deb-arm64")
    } finally {
      Object.defineProperty(navigator, "userAgent", {
        configurable: true,
        value: origUa,
      })
      navigateHome()
    }
  })

  it("caches hero/header geometry with zero scroll-time layout reads and smoothly docks the brand mark", () => {
    let rafQueue: FrameRequestCallback[] = []
    let nextRafId = 1
    const rafSpy = vi.spyOn(window, "requestAnimationFrame").mockImplementation((cb) => {
      rafQueue.push(cb)
      return nextRafId++
    })
    const cancelRafSpy = vi.spyOn(window, "cancelAnimationFrame").mockImplementation(() => {})
    const flushRaf = () => {
      const pending = rafQueue
      rafQueue = []
      for (const cb of pending) cb(performance.now())
    }

    const setScrollY = (y: number) => {
      Object.defineProperty(window, "scrollY", {
        configurable: true,
        writable: true,
        value: y,
      })
    }

    setScrollY(0)
    const view = render(() => <App />)

    try {
      const header = document.querySelector("header.site-header") as HTMLElement
      const slot = document.querySelector(".site-brand-mark-slot") as HTMLElement
      const anchor = document.getElementById("hero-logo-anchor") as HTMLElement
      const mark = document.querySelector(".site-brand-mark") as SVGSVGElement
      const backdrop = document.querySelector(".site-header-backdrop") as HTMLElement

      expect(header).toBeTruthy()
      expect(slot).toBeTruthy()
      expect(anchor).toBeTruthy()
      expect(mark).toBeTruthy()
      expect(backdrop).toBeTruthy()

      const makeRect = (left: number, top: number, width: number, height: number): DOMRect =>
        ({
          left,
          top,
          width,
          height,
          right: left + width,
          bottom: top + height,
          x: left,
          y: top,
          toJSON: () => ({}),
        }) as DOMRect

      const headerRectSpy = vi
        .spyOn(header, "getBoundingClientRect")
        .mockImplementation(() => makeRect(0, 0, 1280, 52))
      const slotRectSpy = vi
        .spyOn(slot, "getBoundingClientRect")
        .mockImplementation(() => makeRect(40, 16.5, 21, 19))
      const anchorRectSpy = vi
        .spyOn(anchor, "getBoundingClientRect")
        .mockImplementation(() => makeRect(558, 96 - window.scrollY, 84, 76))

      // Trigger one resize-driven measurement pass to cache geometry.
      window.dispatchEvent(new Event("resize"))
      flushRaf()

      expect(mark.style.transform).toBe("translate3d(518.00px, 79.50px, 0) scale(1.0000)")
      expect(header.dataset.backdrop).toBe("hidden")
      expect(header.dataset.docked).toBe("false")
      expect(Number(backdrop.style.opacity)).toBe(0)

      // Clear spies before scrolling: scroll frames must perform ZERO layout reads.
      headerRectSpy.mockClear()
      slotRectSpy.mockClear()
      anchorRectSpy.mockClear()

      // Midpoint scroll (y = 82.5, t = 0.5, ease-out e = 1 - 0.5^1.65): immediate lift on BOTH X and Y.
      const midE = 1 - Math.pow(0.5, 1.65)
      setScrollY(82.5)
      window.dispatchEvent(new Event("scroll"))
      flushRaf()
      expect(mark.style.transform).toBe(
        `translate3d(${(518 * (1 - midE)).toFixed(2)}px, ${(79.5 * (1 - midE)).toFixed(2)}px, 0) scale(${(1 + (0.25 - 1) * midE).toFixed(4)})`
      )
      expect(header.dataset.backdrop).toBe("visible")
      expect(header.dataset.docked).toBe("false")

      // Docked at y = 165.
      setScrollY(165)
      window.dispatchEvent(new Event("scroll"))
      flushRaf()
      expect(mark.style.transform).toBe("translate3d(0px, 0px, 0) scale(0.25)")
      expect(header.dataset.backdrop).toBe("visible")
      expect(header.dataset.docked).toBe("true")
      expect(backdrop.style.opacity).toBe("1")

      // Further scrolling past DOCK_RANGE does not even schedule rAF or touch layout.
      rafSpy.mockClear()
      setScrollY(600)
      window.dispatchEvent(new Event("scroll"))
      expect(rafSpy).not.toHaveBeenCalled()

      expect(headerRectSpy).not.toHaveBeenCalled()
      expect(slotRectSpy).not.toHaveBeenCalled()
      expect(anchorRectSpy).not.toHaveBeenCalled()
    } finally {
      view.unmount()
      setScrollY(0)
      rafSpy.mockRestore()
      cancelRafSpy.mockRestore()
    }
  })

  it("deduplicates Client Hints probes even when navigator.userAgentData returns fresh wrapper instances", async () => {
    const origUaDataDesc = Object.getOwnPropertyDescriptor(navigator, "userAgentData")
    const sharedGetHighEntropy = vi.fn(() =>
      Promise.resolve({ architecture: "arm", bitness: "64" })
    )
    Object.defineProperty(navigator, "userAgentData", {
      configurable: true,
      get() {
        // Mirror real Chromium where Navigator.prototype.userAgentData can return fresh wrapper objects
        // sharing the same NavigatorUAData.prototype.getHighEntropyValues function reference.
        return {
          platform: "macOS",
          getHighEntropyValues: sharedGetHighEntropy,
        }
      },
    })

    const view = render(() => <App />)
    try {
      await Promise.resolve()
      await new Promise((resolve) => setTimeout(resolve, 25))
      expect(sharedGetHighEntropy).toHaveBeenCalledTimes(1)
    } finally {
      view.unmount()
      if (origUaDataDesc) {
        Object.defineProperty(navigator, "userAgentData", origUaDataDesc)
      } else {
        delete (navigator as unknown as Record<string, unknown>).userAgentData
      }
    }
  })
})
