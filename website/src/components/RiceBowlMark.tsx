export function RiceBowlMark(props: { class?: string; label?: string }) {
  return (
    <svg
      xmlns="http://www.w3.org/2000/svg"
      viewBox="0 0 200 200"
      class={props.class}
      role={props.label ? "img" : undefined}
      aria-label={props.label}
      aria-hidden={props.label ? undefined : "true"}
    >
      <ellipse cx="100" cy="177" rx="54" ry="7" fill="rgba(28,26,23,0.12)" />
      <path
        d="M24 67C24 52 58 43 100 43s76 9 76 24l-3 45c-5 37-33 58-73 58s-68-21-73-58Z"
        fill="#C76644"
      />
      <path
        d="M31 91c16 8 40 12 69 12 32 0 57-5 71-14l-2 24c-5 31-29 51-69 51-34 0-58-16-66-42Z"
        fill="rgba(255,232,169,0.08)"
      />
      <path
        d="M24 67c0-15 34-24 76-24s76 9 76 24-34 26-76 26S24 82 24 67Z"
        fill="#A85234"
      />
      <path
        d="M38 69c4-7 15-11 28-11 7-8 20-10 32-7 12-8 30-7 39 1 13 0 23 6 25 14-6 10-31 16-61 17-29 1-54-4-63-11Z"
        fill="#F6DE9C"
      />
      <path
        d="M54 66c14-10 37-13 59-11-12 7-33 12-59 14Z"
        fill="rgba(255,255,255,0.22)"
      />
      <rect x="65.5" y="103" width="9" height="16" rx="4.5" fill="#F6DE9C" />
      <rect x="125.5" y="103" width="9" height="16" rx="4.5" fill="#F6DE9C" />
      <path
        d="M94 130c2.2 4 9.8 4 12 0"
        fill="none"
        stroke="#F6DE9C"
        stroke-width="4"
        stroke-linecap="round"
      />
    </svg>
  )
}
