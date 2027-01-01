import { render } from "@solidjs/web"
import { App } from "./App"
import { initWebsiteAgent } from "./lib/agent"
import "./styles/global.css"

initWebsiteAgent()

const root = document.getElementById("root")
if (root) {
  root.replaceChildren()
  render(() => <App />, root)
}
