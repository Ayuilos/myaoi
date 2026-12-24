export function BookCatMark(props: {
  class?: string
  label?: string
  style?: Record<string, string> | string
  ref?: (el: SVGSVGElement) => void
}) {
  return (
    <svg
      ref={props.ref}
      xmlns="http://www.w3.org/2000/svg"
      viewBox="0 0 1024 1024"
      class={props.class}
      style={props.style}
      role={props.label ? "img" : undefined}
      aria-label={props.label}
      aria-hidden={props.label ? undefined : "true"}
    >
      <path
        fill="none"
        stroke="currentColor"
        stroke-width="86"
        stroke-linecap="round"
        stroke-linejoin="round"
        d="M 228 228 C 336 272 428 348 512 444 C 596 348 688 272 796 228 C 858 386 864 562 828 718 C 728 672 606 688 512 796 C 418 688 296 672 196 718 C 160 562 166 386 228 228 Z"
      />
    </svg>
  )
}
