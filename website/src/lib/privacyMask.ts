export type MaskKind = "API_KEY" | "PASSWORD" | "EMAIL" | "PHONE" | "IP" | "ID_CARD" | "BANK_CARD"

export interface MaskedItem {
  id: string
  kind: MaskKind
  placeholder: string
  original: string
  isSecret: boolean
  allowed: boolean
}

export interface TextSegment {
  text: string
  item?: MaskedItem
}

export interface MaskResult {
  maskedText: string
  items: MaskedItem[]
  segments: TextSegment[]
  activeCount: number
}

interface RawSpan {
  start: number
  end: number
  kind: MaskKind
  isSecret: boolean
  priority: number
}

const RULES: Array<{ kind: MaskKind; isSecret: boolean; priority: number; regex: RegExp; group?: number }> = [
  {
    kind: "API_KEY",
    isSecret: true,
    priority: 100,
    regex: /\b(?:sk-(?:proj-|live-|test-)?[A-Za-z0-9_-]{12,}|gh[pousr]_[A-Za-z0-9]{16,}|AIza[0-9A-Za-z_-]{20,}|AKIA[0-9A-Z]{16}|Bearer\s+[A-Za-z0-9._-]{16,})/g,
  },
  {
    kind: "PASSWORD",
    isSecret: true,
    priority: 95,
    regex: /(?:password|passwd|pwd|密码(?:为|是|:|：)?)\s*[:=：]?\s*([^\s,，。;；"'`]{6,})/gi,
    group: 1,
  },
  {
    kind: "EMAIL",
    isSecret: false,
    priority: 60,
    regex: /\b[A-Za-z0-9._%+-]+@[A-Za-z0-9.-]+\.[A-Za-z]{2,}\b/g,
  },
  {
    kind: "ID_CARD",
    isSecret: false,
    priority: 55,
    regex: /\b[1-9]\d{5}(?:19|20)\d{2}(?:0[1-9]|1[0-2])(?:0[1-9]|[12]\d|3[01])\d{3}[\dXx]\b/g,
  },
  {
    kind: "BANK_CARD",
    isSecret: false,
    priority: 52,
    regex: /\b(?:62\d{14,17}|4\d{15}|5[1-5]\d{14})\b/g,
  },
  {
    kind: "PHONE",
    isSecret: false,
    priority: 50,
    regex: /(?<!\d)(?:\+?86[- ]?)?1[3-9]\d[- ]?\d{4}[- ]?\d{4}(?!\d)/g,
  },
  {
    kind: "IP",
    isSecret: false,
    priority: 45,
    regex: /\b(?:(?:10|192\.168|172\.(?:1[6-9]|2\d|3[01]))\.(?:\d{1,3}\.){1,2}\d{1,3})\b/g,
  },
]

export function maskText(input: string, allowedValues: ReadonlySet<string>): MaskResult {
  const candidates: RawSpan[] = []

  for (const rule of RULES) {
    rule.regex.lastIndex = 0
    let match: RegExpExecArray | null
    while ((match = rule.regex.exec(input)) !== null) {
      let start = match.index
      let end = start + match[0].length
      if (rule.group !== undefined && match[rule.group]) {
        const sub = match[rule.group]
        const offset = match[0].lastIndexOf(sub)
        start = match.index + offset
        end = start + sub.length
      }
      if (end > start) {
        candidates.push({
          start,
          end,
          kind: rule.kind,
          isSecret: rule.isSecret,
          priority: rule.priority,
        })
      }
    }
  }

  candidates.sort((a, b) => b.priority - a.priority || b.end - b.start - (a.end - a.start) || a.start - b.start)

  const accepted: RawSpan[] = []
  for (const c of candidates) {
    const overlaps = accepted.some((a) => c.start < a.end && c.end > a.start)
    if (!overlaps) {
      accepted.push(c)
    }
  }
  accepted.sort((a, b) => a.start - b.start)

  const counters = new Map<MaskKind, number>()
  const byValue = new Map<string, MaskedItem>()
  const items: MaskedItem[] = []
  const segments: TextSegment[] = []
  let maskedText = ""
  let cursor = 0

  for (const span of accepted) {
    if (span.start > cursor) {
      const plain = input.slice(cursor, span.start)
      segments.push({ text: plain })
      maskedText += plain
    }
    const original = input.slice(span.start, span.end)
    let item = byValue.get(original)
    if (!item) {
      const nextIdx = (counters.get(span.kind) ?? 0) + 1
      counters.set(span.kind, nextIdx)
      const allowed = !span.isSecret && allowedValues.has(original)
      item = {
        id: `${span.kind}_${nextIdx}`,
        kind: span.kind,
        placeholder: `{{${span.kind}_${nextIdx}}}`,
        original,
        isSecret: span.isSecret,
        allowed,
      }
      byValue.set(original, item)
      items.push(item)
    }
    segments.push({ text: original, item })
    maskedText += item.allowed ? original : item.placeholder
    cursor = span.end
  }

  if (cursor < input.length) {
    const tail = input.slice(cursor)
    segments.push({ text: tail })
    maskedText += tail
  }

  const activeCount = items.filter((item) => !item.allowed).length
  return { maskedText, items, segments, activeCount }
}
