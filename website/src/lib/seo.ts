import { GITHUB_URL, LICENSE_URL } from "./demoData"
import { RELEASE_TAG, RELEASE_VERSION, SITE_URL } from "./downloads"
import type { Locale } from "./i18n"
import type { PageRoute } from "./router"

export interface SeoAlternateLink {
  hreflang: "zh-CN" | "en" | "x-default"
  href: string
}

export interface SeoMetadata {
  lang: "zh-CN" | "en"
  title: string
  description: string
  robots: string
  canonical: string | null
  alternates: SeoAlternateLink[]
  ogSiteName: string
  ogLocale: "zh_CN" | "en_US"
  ogLocaleAlternate: "zh_CN" | "en_US"
  ogUrl: string
  ogTitle: string
  ogDescription: string
  ogImage: string
  ogImageAlt: string
  jsonLd: Record<string, unknown> | null
}

const OG_IMAGE_URL = `${SITE_URL}/og-image.jpg`
const INDEX_ROBOTS =
  "index, follow, max-image-preview:large, max-snippet:-1, max-video-preview:-1"

function buildJsonLd(locale: Locale): Record<string, unknown> {
  const isZh = locale === "zh"
  const downloadUrl = isZh ? `${SITE_URL}/download` : `${SITE_URL}/en/download`
  return {
    "@context": "https://schema.org",
    "@graph": [
      {
        "@type": "WebSite",
        "@id": `${SITE_URL}/#website`,
        name: isZh ? "Myaoi 喵译" : "Myaoi",
        alternateName: ["喵译", "Myaoi"],
        url: `${SITE_URL}/`,
        inLanguage: ["zh-CN", "en"],
      },
      {
        "@type": "SoftwareApplication",
        "@id": `${SITE_URL}/#software`,
        name: isZh ? "Myaoi 喵译" : "Myaoi",
        alternateName: isZh ? "Myaoi" : "Myaoi 喵译",
        description: isZh
          ? "支持 macOS、Windows 与 Linux 的原生桌面 AI 翻译、定格截屏 OCR（含离线二维码识别）与模块化流水线聚焦面板，本地优先、默认发送前可逆隐私脱敏，支持 CLI 与 MCP。"
          : "Native desktop AI translator, freeze-screen OCR & offline QR reader, and modular pipeline Spotlight panel for macOS, Windows, and Linux. Local-first BYOK with reversible pre-send privacy masking, Liquid Glass themes, CLI & MCP.",
        url: isZh ? `${SITE_URL}/` : `${SITE_URL}/en`,
        downloadUrl,
        applicationCategory: "UtilitiesApplication",
        operatingSystem: "macOS, Windows, Linux",
        softwareVersion: RELEASE_VERSION,
        image: OG_IMAGE_URL,
        screenshot: OG_IMAGE_URL,
        license: LICENSE_URL,
        isAccessibleForFree: true,
        inLanguage: isZh ? "zh-CN" : "en",
        author: {
          "@type": "Person",
          name: "Ayuilos",
          url: GITHUB_URL,
        },
        offers: {
          "@type": "Offer",
          price: "0",
          priceCurrency: "USD",
        },
        featureList: isZh
          ? [
              "全局快捷键划词翻译与原地替换",
              "全屏定格截屏 OCR 与离线二维码/条码识别",
              "模块化多路并行流水线与自定义顶部标签",
              "发送前本地可逆隐私脱敏（邮箱、手机号、证件号、密钥）",
              "外观工坊：6 套 WCAG AA 明暗主题与液态毛玻璃",
              "本地优先 BYOK（OpenAI / Claude / Gemini / DeepSeek / Ollama / LM Studio）",
              "内置 myaoi cli 命令行与 myaoi mcp Agent 协议",
            ]
          : [
              "Global shortcut selection translation and in-place replacement",
              "Freeze-screen OCR capture with offline QR & 2D barcode recognition",
              "Modular parallel pipelines with customizable top-bar tabs",
              "Local reversible pre-send privacy masking for PII and secret keys",
              "Appearance Studio with 6 WCAG AA themes and Liquid Glass materials",
              "Local-first BYOK support (OpenAI, Claude, Gemini, DeepSeek, Ollama, LM Studio)",
              "Built-in myaoi cli and myaoi mcp agent integration",
            ],
      },
    ],
  }
}

export function getSeoMetadata(page: PageRoute, locale: Locale): SeoMetadata {
  const isZh = locale === "zh"
  const lang: "zh-CN" | "en" = isZh ? "zh-CN" : "en"
  const ogSiteName = isZh ? "Myaoi 喵译" : "Myaoi"
  const ogLocale: "zh_CN" | "en_US" = isZh ? "zh_CN" : "en_US"
  const ogLocaleAlternate: "zh_CN" | "en_US" = isZh ? "en_US" : "zh_CN"
  const ogImageAlt = isZh
    ? "Myaoi 喵译 — 原生桌面 AI 翻译、定格截屏 OCR 与流水线面板"
    : "Myaoi — Native Desktop AI Translation, Freeze-Screen OCR & Modular Pipelines"

  if (page === "notFound") {
    const title = isZh ? "404 页面未找到 — Myaoi 喵译" : "404 Page Not Found — Myaoi"
    const description = isZh
      ? "你访问的页面不存在或已移动。返回 Myaoi 喵译官网首页或前往下载页获取 macOS、Windows 与 Linux 安装包。"
      : "The page you requested does not exist or has moved. Return to the Myaoi homepage or browse macOS, Windows, and Linux downloads."
    return {
      lang,
      title,
      description,
      robots: "noindex, nofollow",
      canonical: null,
      alternates: [],
      ogSiteName,
      ogLocale,
      ogLocaleAlternate,
      ogUrl: isZh ? `${SITE_URL}/` : `${SITE_URL}/en`,
      ogTitle: title,
      ogDescription: description,
      ogImage: OG_IMAGE_URL,
      ogImageAlt,
      jsonLd: null,
    }
  }

  if (page === "download") {
    const zhUrl = `${SITE_URL}/download`
    const enUrl = `${SITE_URL}/en/download`
    const canonical = isZh ? zhUrl : enUrl
    const title = isZh
      ? `下载 Myaoi 喵译 ${RELEASE_TAG} — macOS / Windows / Linux 官方免费安装包`
      : `Download Myaoi ${RELEASE_TAG} — Free Installers for macOS, Windows & Linux`
    const description = isZh
      ? `免费下载 Myaoi（喵译）${RELEASE_TAG} 官方安装包：支持 macOS（Apple Silicon / Intel .dmg）、Windows（x64 / ARM64 .exe）与 Linux（.deb / .rpm / .tar.gz 及一键安装脚本），附首次安装与权限配置指南。`
      : `Download Myaoi ${RELEASE_TAG} for free on macOS (Apple Silicon & Intel .dmg), Windows (x64 & ARM64 .exe), and Linux (.deb, .rpm, .tar.gz & one-line install script), with first-launch setup guides.`
    return {
      lang,
      title,
      description,
      robots: INDEX_ROBOTS,
      canonical,
      alternates: [
        { hreflang: "zh-CN", href: zhUrl },
        { hreflang: "en", href: enUrl },
        { hreflang: "x-default", href: zhUrl },
      ],
      ogSiteName,
      ogLocale,
      ogLocaleAlternate,
      ogUrl: canonical,
      ogTitle: title,
      ogDescription: description,
      ogImage: OG_IMAGE_URL,
      ogImageAlt,
      jsonLd: buildJsonLd(locale),
    }
  }

  const zhUrl = `${SITE_URL}/`
  const enUrl = `${SITE_URL}/en`
  const canonical = isZh ? zhUrl : enUrl
  const title = isZh
    ? "Myaoi 喵译 — 划词即译，一呼即达 | 原生桌面 AI 翻译与定格截屏 OCR"
    : "Myaoi — Native Desktop AI Translator, Freeze-Screen OCR & Modular Pipelines"
  const description = isZh
    ? "Myaoi（喵译）是支持 macOS、Windows 与 Linux 的免费原生桌面 AI 翻译、时停截屏 OCR（含离线二维码识别）与模块化流水线聚焦面板。本地优先，直连自有 AI，默认发送前可逆隐私脱敏，支持 CLI 与 MCP。"
    : "Myaoi is a fast, free native desktop AI translator, freeze-screen OCR & offline QR reader, and modular pipeline panel for macOS, Windows, and Linux. Local-first BYOK with reversible pre-send privacy masking, Liquid Glass themes, CLI & MCP."
  const ogTitle = isZh
    ? "Myaoi 喵译 — 划词即译，一呼即达"
    : "Myaoi — Native Spotlight AI Translation, OCR & Pipelines"
  const ogDescription = isZh
    ? "支持 macOS / Windows / Linux 的原生桌面 AI 翻译、时停截屏 OCR 与模块化流水线面板，本地优先、发送前可逆隐私脱敏、支持液态毛玻璃主题与 CLI / MCP。"
    : "Native desktop AI translation, freeze-frame OCR, Liquid Glass themes & modular pipelines built with Go + MyGo for macOS, Windows, and Linux."

  return {
    lang,
    title,
    description,
    robots: INDEX_ROBOTS,
    canonical,
    alternates: [
      { hreflang: "zh-CN", href: zhUrl },
      { hreflang: "en", href: enUrl },
      { hreflang: "x-default", href: zhUrl },
    ],
    ogSiteName,
    ogLocale,
    ogLocaleAlternate,
    ogUrl: canonical,
    ogTitle,
    ogDescription,
    ogImage: OG_IMAGE_URL,
    ogImageAlt,
    jsonLd: buildJsonLd(locale),
  }
}

function upsertMeta(attr: "name" | "property", key: string, content: string) {
  const selector = `meta[${attr}="${key}"]`
  let el = document.head.querySelector<HTMLMetaElement>(selector)
  if (!el) {
    el = document.createElement("meta")
    el.setAttribute(attr, key)
    document.head.appendChild(el)
  }
  el.setAttribute("content", content)
}

function syncCanonical(href: string | null) {
  const existing = document.head.querySelector<HTMLLinkElement>('link[rel="canonical"]')
  if (!href) {
    existing?.remove()
    return
  }
  if (existing) {
    existing.setAttribute("href", href)
    return
  }
  const el = document.createElement("link")
  el.setAttribute("rel", "canonical")
  el.setAttribute("href", href)
  document.head.appendChild(el)
}

function syncAlternates(alternates: SeoAlternateLink[]) {
  const existing = Array.from(
    document.head.querySelectorAll<HTMLLinkElement>('link[rel="alternate"][hreflang]')
  )
  const byLang = new Map<string, HTMLLinkElement>()
  for (const el of existing) {
    const lang = el.getAttribute("hreflang") || ""
    if (!lang || byLang.has(lang)) {
      el.remove()
    } else {
      byLang.set(lang, el)
    }
  }
  const desired = new Set(alternates.map((a) => a.hreflang))
  for (const [lang, el] of byLang.entries()) {
    if (!desired.has(lang as SeoAlternateLink["hreflang"])) {
      el.remove()
    }
  }
  for (const alt of alternates) {
    let el = byLang.get(alt.hreflang)
    if (!el) {
      el = document.createElement("link")
      el.setAttribute("rel", "alternate")
      el.setAttribute("hreflang", alt.hreflang)
      document.head.appendChild(el)
    }
    el.setAttribute("href", alt.href)
  }
}

function syncJsonLd(payload: Record<string, unknown> | null) {
  const existing = document.head.querySelector<HTMLScriptElement>("script#myaoi-jsonld")
  if (!payload) {
    existing?.remove()
    return
  }
  let el = existing
  if (!el) {
    el = document.createElement("script")
    el.type = "application/ld+json"
    el.id = "myaoi-jsonld"
    document.head.appendChild(el)
  }
  el.textContent = JSON.stringify(payload)
}

export function syncDocumentSeo(page: PageRoute, locale: Locale) {
  if (typeof document === "undefined") return
  const meta = getSeoMetadata(page, locale)
  document.documentElement.lang = meta.lang
  document.title = meta.title

  upsertMeta("name", "description", meta.description)
  upsertMeta("name", "robots", meta.robots)
  syncCanonical(meta.canonical)
  syncAlternates(meta.alternates)

  upsertMeta("property", "og:type", "website")
  upsertMeta("property", "og:site_name", meta.ogSiteName)
  upsertMeta("property", "og:locale", meta.ogLocale)
  upsertMeta("property", "og:locale:alternate", meta.ogLocaleAlternate)
  upsertMeta("property", "og:url", meta.ogUrl)
  upsertMeta("property", "og:title", meta.ogTitle)
  upsertMeta("property", "og:description", meta.ogDescription)
  upsertMeta("property", "og:image", meta.ogImage)
  upsertMeta("property", "og:image:width", "1280")
  upsertMeta("property", "og:image:height", "640")
  upsertMeta("property", "og:image:alt", meta.ogImageAlt)

  upsertMeta("name", "twitter:card", "summary_large_image")
  upsertMeta("name", "twitter:title", meta.ogTitle)
  upsertMeta("name", "twitter:description", meta.ogDescription)
  upsertMeta("name", "twitter:image", meta.ogImage)

  syncJsonLd(meta.jsonLd)
}
