export function BookCatMark(props: { class?: string; label?: string }) {
  return (
    <svg
      xmlns="http://www.w3.org/2000/svg"
      viewBox="0 0 1024 1024"
      class={props.class}
      role={props.label ? "img" : undefined}
      aria-label={props.label}
      aria-hidden={props.label ? undefined : "true"}
    >
      <defs>
        <path
          id="myaoi-pages"
          d="M512 272 C430 236 300 226 186 242 Q160 246 160 272 L160 748 Q160 776 188 776 C300 770 430 780 512 812 C594 780 724 770 836 776 Q864 776 864 748 L864 272 Q864 246 838 242 C724 226 594 236 512 272 Z"
        />
      </defs>
      <path
        d="M840 620 C900 640 936 700 930 790"
        fill="none"
        stroke="#C76644"
        stroke-width="80"
        stroke-linecap="round"
      />
      <g fill="#C76644" stroke="#C76644" stroke-linejoin="round">
        <path
          d="M246 258 C252 204 278 152 310 146 C342 142 364 196 376 252 Z"
          stroke-width="28"
        />
        <path
          d="M778 258 C772 204 746 152 714 146 C682 142 660 196 648 252 Z"
          stroke-width="28"
        />
        <use href="#myaoi-pages" transform="translate(0 16)" stroke-width="52" />
      </g>
      <use href="#myaoi-pages" fill="#F6DE9C" />
      <path
        d="M512 282 L512 798"
        stroke="#E6C47F"
        stroke-width="6"
        stroke-linecap="round"
        opacity="0.7"
      />
      <path
        d="M930 790 C924 858 864 900 790 904 C700 908 628 876 604 822 C592 794 596 770 608 752"
        fill="none"
        stroke="#C76644"
        stroke-width="80"
        stroke-linecap="round"
      />
      <g fill="#C76644">
        <rect x="401" y="426" width="36" height="86" rx="18" />
        <rect x="587" y="426" width="36" height="86" rx="18" />
        <circle cx="512" cy="530" r="17" />
      </g>
    </svg>
  )
}
