import { createEffect, createSignal } from "solid-js"

export function createIsMobile(query = "(max-width: 767px)") {
  const initial =
    typeof window !== "undefined" && typeof window.matchMedia === "function"
      ? window.matchMedia(query).matches
      : false

  const [isMobile, setIsMobile] = createSignal(initial)

  createEffect(
    () => query,
    (q) => {
      if (typeof window === "undefined" || typeof window.matchMedia !== "function") {
        return
      }
      const mql = window.matchMedia(q)
      setIsMobile(mql.matches)
      const onChange = (event: MediaQueryListEvent) => setIsMobile(event.matches)
      mql.addEventListener("change", onChange)
      return () => mql.removeEventListener("change", onChange)
    }
  )

  return isMobile
}
