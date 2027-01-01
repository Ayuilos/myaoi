import { copyFileSync, mkdirSync, readFileSync, writeFileSync } from "node:fs"
import path from "node:path"
import { fileURLToPath, pathToFileURL } from "node:url"
import { JSDOM } from "jsdom"

const SITE_URL = "https://myaoi.ayuilos.me"
const scriptDir = path.dirname(fileURLToPath(import.meta.url))
const websiteDir = path.resolve(scriptDir, "..")
const distDir = path.join(websiteDir, "dist")
const rootLlmsPath = path.resolve(websiteDir, "..", "llms.txt")

const ROUTES = [
  { urlPath: "/", outFile: "index.html", expectedLang: "zh-CN", expectCanonical: `${SITE_URL}/` },
  { urlPath: "/en", outFile: "en.html", expectedLang: "en", expectCanonical: `${SITE_URL}/en` },
  {
    urlPath: "/download",
    outFile: "download.html",
    expectedLang: "zh-CN",
    expectCanonical: `${SITE_URL}/download`,
  },
  {
    urlPath: "/en/download",
    outFile: "en/download.html",
    expectedLang: "en",
    expectCanonical: `${SITE_URL}/en/download`,
  },
  { urlPath: "/404", outFile: "404.html", expectedLang: "zh-CN", expectCanonical: null },
]

function buildSitemapXml() {
  const lastmod = new Date().toISOString().slice(0, 10)
  const entries = [
    {
      loc: `${SITE_URL}/`,
      zh: `${SITE_URL}/`,
      en: `${SITE_URL}/en`,
      changefreq: "weekly",
      priority: "1.0",
    },
    {
      loc: `${SITE_URL}/en`,
      zh: `${SITE_URL}/`,
      en: `${SITE_URL}/en`,
      changefreq: "weekly",
      priority: "0.9",
    },
    {
      loc: `${SITE_URL}/download`,
      zh: `${SITE_URL}/download`,
      en: `${SITE_URL}/en/download`,
      changefreq: "weekly",
      priority: "0.8",
    },
    {
      loc: `${SITE_URL}/en/download`,
      zh: `${SITE_URL}/download`,
      en: `${SITE_URL}/en/download`,
      changefreq: "weekly",
      priority: "0.8",
    },
  ]

  const urlNodes = entries
    .map(
      (e) => `  <url>
    <loc>${e.loc}</loc>
    <lastmod>${lastmod}</lastmod>
    <changefreq>${e.changefreq}</changefreq>
    <priority>${e.priority}</priority>
    <xhtml:link rel="alternate" hreflang="zh-CN" href="${e.zh}" />
    <xhtml:link rel="alternate" hreflang="en" href="${e.en}" />
    <xhtml:link rel="alternate" hreflang="x-default" href="${e.zh}" />
  </url>`
    )
    .join("\n")

  return `<?xml version="1.0" encoding="UTF-8"?>
<urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9"
        xmlns:xhtml="http://www.w3.org/1999/xhtml">
${urlNodes}
</urlset>
`
}

function installDomGlobals(dom) {
  const win = dom.window
  const doc = win.document

  // Mark prerender mode so crawler/prerender guards disable auto-downloads.
  globalThis.__MYAOI_PRERENDER__ = true
  win.__MYAOI_PRERENDER__ = true

  // Stub browser APIs used by @ui-sdk/solid and Header motion.
  win.HTMLElement.prototype.showPopover = function () {}
  win.HTMLElement.prototype.hidePopover = function () {}
  win.Element.prototype.getAnimations = () => []
  win.Element.prototype.scrollIntoView = function () {}
  win.scrollTo = () => {}
  win.Element.prototype.checkVisibility = () => true
  win.Element.prototype.getClientRects = () => []
  doc.elementFromPoint = () => null
  doc.elementsFromPoint = () => []
  win.requestAnimationFrame = () => 0
  win.cancelAnimationFrame = () => {}

  class NoopResizeObserver {
    observe() {}
    unobserve() {}
    disconnect() {}
  }
  win.ResizeObserver = NoopResizeObserver

  // Report prefers-reduced-motion: reduce (so Header docks visibly at opacity: 1)
  // and desktop viewport (so full semantic content is pre-rendered).
  win.matchMedia = (query) => ({
    matches: query.includes("prefers-reduced-motion"),
    media: query,
    onchange: null,
    addListener: () => {},
    removeListener: () => {},
    addEventListener: () => {},
    removeEventListener: () => {},
    dispatchEvent: () => false,
  })

  const skipKeys = new Set([
    "globalThis",
    "self",
    "top",
    "parent",
    "frames",
    "length",
    "console",
    "process",
    "Buffer",
    "setTimeout",
    "clearTimeout",
    "setInterval",
    "clearInterval",
    "queueMicrotask",
    "structuredClone",
    "crypto",
    "performance",
    "fetch",
    "Headers",
    "Request",
    "Response",
    "URL",
    "URLSearchParams",
    "AbortController",
    "AbortSignal",
    "TextEncoder",
    "TextDecoder",
  ])

  for (const key of Object.getOwnPropertyNames(win)) {
    if (skipKeys.has(key) || key in globalThis) continue
    try {
      const desc = Object.getOwnPropertyDescriptor(win, key)
      if (!desc) continue
      Object.defineProperty(globalThis, key, {
        configurable: true,
        enumerable: desc.enumerable,
        get: () => win[key],
      })
    } catch {
      // Ignore non-configurable built-ins
    }
  }

  for (const key of [
    "window",
    "document",
    "navigator",
    "location",
    "history",
    "ResizeObserver",
    "requestAnimationFrame",
    "cancelAnimationFrame",
    "getComputedStyle",
    "matchMedia",
  ]) {
    Object.defineProperty(globalThis, key, {
      configurable: true,
      writable: true,
      value: key === "window" ? win : win[key],
    })
  }
}

async function main() {
  copyFileSync(rootLlmsPath, path.join(distDir, "llms.txt"))

  const templatePath = path.join(distDir, "index.html")
  const templateHtml = readFileSync(templatePath, "utf8")

  const dom = new JSDOM(templateHtml, {
    url: `${SITE_URL}/`,
    pretendToBeVisual: false,
  })
  installDomGlobals(dom)

  const entryScript = dom.window.document.querySelector('script[type="module"][src]')
  const entrySrc = entryScript?.getAttribute("src")
  if (!entrySrc) {
    throw new Error("Could not find built module entry script in dist/index.html")
  }
  const entryFile = path.join(distDir, entrySrc.replace(/^\/+/, ""))
  await import(pathToFileURL(entryFile).href)

  const doc = dom.window.document
  const root = doc.getElementById("root")
  if (!root) {
    throw new Error("Missing #root element in dist/index.html")
  }

  const seenTitles = new Set()

  for (const route of ROUTES) {
    dom.window.history.pushState({}, "", route.urlPath)
    dom.window.dispatchEvent(new dom.window.PopStateEvent("popstate"))
    await new Promise((resolve) => setTimeout(resolve, 0))

    if (doc.documentElement.lang !== route.expectedLang) {
      throw new Error(
        `Prerender ${route.urlPath}: expected lang="${route.expectedLang}", got "${doc.documentElement.lang}"`
      )
    }

    const h1 = root.querySelector("h1")?.textContent?.trim() ?? ""
    if (!h1) {
      throw new Error(`Prerender ${route.urlPath}: missing non-empty <h1> inside #root`)
    }
    if (root.innerHTML.length < 300) {
      throw new Error(
        `Prerender ${route.urlPath}: rendered #root HTML too short (${root.innerHTML.length} bytes)`
      )
    }

    const title = doc.title.trim()
    if (!title || seenTitles.has(title)) {
      throw new Error(`Prerender ${route.urlPath}: missing or duplicate <title>: "${title}"`)
    }
    seenTitles.add(title)

    const canonicalEl = doc.head.querySelector('link[rel="canonical"]')
    const canonicalHref = canonicalEl?.getAttribute("href") ?? null
    if (canonicalHref !== route.expectCanonical) {
      throw new Error(
        `Prerender ${route.urlPath}: expected canonical="${route.expectCanonical}", got "${canonicalHref}"`
      )
    }

    const headClone = doc.head.cloneNode(true)
    for (const styleEl of headClone.querySelectorAll("style")) {
      styleEl.remove()
    }

    const html = `<!doctype html>
<html lang="${doc.documentElement.lang}" data-theme="light">
  <head>${headClone.innerHTML}</head>
  <body>
    <div id="root">${root.innerHTML}</div>
  </body>
</html>
`

    const outPath = path.join(distDir, route.outFile)
    mkdirSync(path.dirname(outPath), { recursive: true })
    writeFileSync(outPath, html, "utf8")
    console.log(
      `[prerender] ${route.urlPath} -> dist/${route.outFile} (${html.length} bytes, h1="${h1}")`
    )
  }

  const sitemapXml = buildSitemapXml()
  writeFileSync(path.join(distDir, "sitemap.xml"), sitemapXml, "utf8")
  console.log(`[prerender] generated dist/sitemap.xml (${sitemapXml.length} bytes)`)

  dom.window.close()
  process.exit(0)
}

main().catch((err) => {
  console.error("[prerender] FAILED:", err)
  process.exit(1)
})
