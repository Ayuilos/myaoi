import solid from "@solidjs/vite-plugin"
import { defineConfig } from "vite"

export default defineConfig({
  plugins: [solid()],
  optimizeDeps: {
    exclude: ["@ui-sdk/core"],
  },
  server: {
    fs: {
      allow: [".."],
    },
  },
})
