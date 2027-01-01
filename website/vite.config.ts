import solid from "@solidjs/vite-plugin"
import { defineConfig, type Plugin } from "vite"

const llmsUrl = new URL("../llms.txt", import.meta.url)

interface NodeFs {
  readFileSync(path: URL, encoding: "utf8"): string
}

interface HttpReqLike {
  url?: string
  method?: string
}

interface HttpResLike {
  setHeader(name: string, value: string): void
  end(chunk?: string): void
}

function readLlmsTxt(): string {
  const proc = (globalThis as { process?: { getBuiltinModule?: (id: string) => NodeFs } }).process
  const fs = proc?.getBuiltinModule?.("node:fs")
  return fs ? fs.readFileSync(llmsUrl, "utf8") : ""
}

function llmsTxtPlugin(): Plugin {
  const spaDevRoutes = new Set([
    "/en",
    "/en/",
    "/download",
    "/download/",
    "/en/download",
    "/en/download/",
  ])

  const handle = (rawReq: unknown, rawRes: unknown, next: () => void, isDevServer: boolean) => {
    const req = rawReq as HttpReqLike
    const res = rawRes as HttpResLike
    const rawUrl = req.url ?? ""
    const qIdx = rawUrl.indexOf("?")
    const pathname = qIdx >= 0 ? rawUrl.slice(0, qIdx) : rawUrl
    const search = qIdx >= 0 ? rawUrl.slice(qIdx) : ""

    if (pathname === "/llms.txt" && (req.method === "GET" || req.method === "HEAD")) {
      res.setHeader("Content-Type", "text/plain; charset=utf-8")
      res.end(req.method === "HEAD" ? undefined : readLlmsTxt())
      return
    }
    if (isDevServer && spaDevRoutes.has(pathname) && (req.method === "GET" || req.method === "HEAD")) {
      req.url = `/index.html${search}`
    }
    next()
  }

  return {
    name: "serve-root-llms-txt",
    configureServer(server) {
      server.middlewares.use((req, res, next) => handle(req, res, next, true))
    },
    configurePreviewServer(server) {
      server.middlewares.use((req, res, next) => handle(req, res, next, false))
    },
  }
}

export default defineConfig({
  plugins: [llmsTxtPlugin(), solid()],
  optimizeDeps: {
    exclude: ["@ui-sdk/core"],
  },
  server: {
    fs: {
      allow: [".."],
    },
  },
})
