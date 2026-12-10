import { createAgent, registerTools } from "@ui-sdk/solid/agent"

let unregisterWebMcp: (() => void) | undefined

export function initWebsiteAgent() {
  if (typeof document === "undefined" || unregisterWebMcp) return
  const agent = createAgent({ allow: () => true })
  unregisterWebMcp = registerTools(agent, { allow: () => true })
}
