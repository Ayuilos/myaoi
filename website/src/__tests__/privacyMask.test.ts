import { describe, expect, it } from "vitest"
import { DEFAULT_PRIVACY_SAMPLE } from "../lib/demoData"
import { maskText } from "../lib/privacyMask"

describe("privacyMask", () => {
  it("detects email, phone, internal IP, and API key with stable placeholders", () => {
    const res = maskText(DEFAULT_PRIVACY_SAMPLE, new Set())
    expect(res.activeCount).toBe(4)
    expect(res.items.map((i) => i.kind)).toEqual(["EMAIL", "PHONE", "IP", "API_KEY"])
    expect(res.maskedText).toContain("{{EMAIL_1}}")
    expect(res.maskedText).toContain("{{PHONE_1}}")
    expect(res.maskedText).toContain("{{IP_1}}")
    expect(res.maskedText).toContain("{{API_KEY_1}}")
    expect(res.maskedText).not.toContain("alice@corp.com")
    expect(res.maskedText).not.toContain("sk-proj-abc1234567890XYZ")
  })

  it("allows non-secret PII items while keeping secrets strictly locked", () => {
    const res = maskText(
      DEFAULT_PRIVACY_SAMPLE,
      new Set(["alice@corp.com", "sk-proj-abc1234567890XYZ"])
    )
    expect(res.activeCount).toBe(3)
    expect(res.maskedText).toContain("alice@corp.com")
    expect(res.maskedText).not.toContain("sk-proj-abc1234567890XYZ")
    const apiItem = res.items.find((i) => i.kind === "API_KEY")
    expect(apiItem?.isSecret).toBe(true)
    expect(apiItem?.allowed).toBe(false)
  })

  it("detects passwords, CN IDs, and bank cards", () => {
    const sample =
      "身份证 11010119900307882X，银行卡 6222020200123456789，password P@ssw0rd2026!"
    const res = maskText(sample, new Set())
    expect(res.items.map((i) => i.kind)).toEqual(["ID_CARD", "BANK_CARD", "PASSWORD"])
    expect(res.items[2].isSecret).toBe(true)
  })
})
