import { render } from "@solidjs/testing-library"
import { createAgent, registerTools } from "@ui-sdk/solid/agent"
import { beforeEach, describe, expect, it } from "vitest"
import { App } from "../App"
import { navigateHome, navigateToDownload } from "../lib/router"
import {
  setFreezeOpen,
  setLocale,
  setPrivacyAllowed,
  setSpotlightOpen,
  setTheme,
} from "../lib/store"

const agent = createAgent({ allow: () => true })

describe("ui-sdk agent & WebMCP readiness", () => {
  beforeEach(() => {
    navigateHome()
    setLocale("zh")
    setTheme("light")
    setSpotlightOpen(false)
    setFreezeOpen(false)
    setPrivacyAllowed(new Set<string>())
  })

  it("names every visible ui-sdk control and lets an agent operate key sections", async () => {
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

    const labels = components.map((entry) => entry.label)
    for (const expected of [
      "切换界面语言",
      "切换到深色主题",
      "Pipeline Studio Tabs",
      "Privacy Masking View",
      "复制使用指南给 AI",
    ]) {
      expect(labels, `${expected} missing from snapshot`).toContain(expected)
    }

    const result = await agent.act({
      steps: [
        { ref: "Privacy Masking View", action: "select", args: ["发给 AI 的内容"] },
        { ref: "切换到深色主题", action: "toggle" },
      ],
    })
    expect(result.ok, result.error?.message).toBe(true)
    expect(document.documentElement.getAttribute("data-theme")).toBe("dark")
  })

  it("registers WebMCP tools cleanly", async () => {
    render(() => <App />)
    const tools = new Map<string, { execute: (input: object) => unknown }>()
    Object.assign(document, {
      modelContext: {
        registerTool: async (tool: {
          name: string
          execute: (input: object) => unknown
        }) => {
          tools.set(tool.name, tool)
        },
      },
    })

    const unregister = registerTools(agent, { allow: () => true })
    expect(tools.has("snapshot")).toBe(true)
    expect(await tools.get("snapshot")!.execute({})).toBeInstanceOf(Array)
    unregister()
  })

  it("names every control cleanly on the /download page", () => {
    navigateToDownload("win-amd64")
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
    expect(components.map((c) => c.label)).toContain("选择操作系统")
  })
})
