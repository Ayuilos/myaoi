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
  const handle = (rawReq: unknown, rawRes: unknown, next: () => void) => {
    const req = rawReq as HttpReqLike
    const res = rawRes as HttpResLike
    const pathname = req.url?.split("?")[0]
    if (pathname === "/llms.txt" && (req.method === "GET" || req.method === "HEAD")) {
      res.setHeader("Content-Type", "text/plain; charset=utf-8")
      res.end(req.method === "HEAD" ? undefined : readLlmsTxt())
      return
    }
    next()
  }

  return {
    name: "serve-root-llms-txt",
    configureServer(server) {
      server.middlewares.use((req, res, next) => handle(req, res, next))
    },
    configurePreviewServer(server) {
      server.middlewares.use((req, res, next) => handle(req, res, next))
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
