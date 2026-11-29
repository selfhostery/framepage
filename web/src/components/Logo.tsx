// Framepage mark: an open book with a clapperboard above it and a check on the
// right page — books and manga, films and series, "done" (source files in
// docs/assets/). Colours are the fixed brand tokens from index.css (the same in
// both themes). Below 40 px the simplified mark is drawn: no hinge dot, two
// stripes, no page edges, so it stays readable.
const NAVY = 'var(--color-brand)'
const GOLD = 'var(--color-amber)'

export function Logo({ size = 32 }: { size?: number }) {
  return size < 40 ? <SmallMark size={size} /> : <Mark size={size} />
}

function Mark({ size }: { size: number }) {
  return (
    <svg width={size} height={size} viewBox="0 0 1160 1160" aria-hidden="true">
      <g transform="translate(-47 -47)">
        <rect x="47" y="47" width="1160" height="1160" rx="290" fill={NAVY} />
        <g transform="translate(605 332) rotate(-14)">
          <rect x="-382" y="-53" width="764" height="106" rx="42" fill={GOLD} />
          <circle cx="-330" cy="0" r="24" fill={NAVY} />
          <g fill={NAVY} stroke={NAVY} strokeWidth="10" strokeLinejoin="round">
            <path d="M -270 -42 L -175 -42 L -120 42 L -215 42 Z" />
            <path d="M -63 -42 L 32 -42 L 87 42 L -8 42 Z" />
            <path d="M 144 -42 L 239 -42 L 294 42 L 199 42 Z" />
          </g>
        </g>
        <path
          fill={GOLD}
          d="M 620 560 C 590 505 505 470 420 470 C 330 470 262 498 254 540 Q 252 548 252 560 L 252 860 C 252 893 278 918 312 914 C 420 900 530 908 596 958 Q 620 980 644 958 C 710 908 820 900 928 914 C 962 918 988 893 988 860 L 988 560 Q 988 548 986 540 C 978 498 910 470 820 470 C 735 470 650 505 620 560 Z"
        />
        <rect x="606" y="530" width="27" height="330" rx="13.5" fill={NAVY} />
        <g fill="none" stroke={NAVY} strokeLinecap="round" strokeLinejoin="round">
          <path strokeWidth="34" d="M 312 834 C 410 800 530 808 606 856" />
          <path strokeWidth="34" d="M 928 834 C 830 800 710 808 634 856" />
          <path strokeWidth="52" d="M 722 650 L 785 712 L 900 582" />
        </g>
      </g>
    </svg>
  )
}

function SmallMark({ size }: { size: number }) {
  return (
    <svg width={size} height={size} viewBox="0 0 32 32" aria-hidden="true">
      <rect width="32" height="32" rx="7.5" fill={NAVY} />
      <g transform="translate(16 7.4) rotate(-14)">
        <rect x="-12.6" y="-2.15" width="25.2" height="4.3" rx="1.9" fill={GOLD} />
        <path d="M -5.6 -2.15 L -2.4 -2.15 L -0.9 2.15 L -4.1 2.15 Z M 2.6 -2.15 L 5.8 -2.15 L 7.3 2.15 L 4.1 2.15 Z" fill={NAVY} />
      </g>
      <path
        fill={GOLD}
        d="M16 15.6 C 14.7 14.3 12.1 13.5 9.7 13.5 C 7.6 13.5 5.4 14.1 5.2 15.3 L 5.2 25.4 C 5.2 26.4 5.9 27.1 6.9 27 C 10.2 26.6 13.4 27 15.2 28.3 Q 16 28.9 16.8 28.3 C 18.6 27 21.8 26.6 25.1 27 C 26.1 27.1 26.8 26.4 26.8 25.4 L 26.8 15.3 C 26.6 14.1 24.4 13.5 22.3 13.5 C 19.9 13.5 17.3 14.3 16 15.6 Z"
      />
      <rect x="15.3" y="15" width="1.4" height="11.4" rx="0.7" fill={NAVY} />
      <path d="M 18.7 20.6 L 20.5 22.4 L 23.9 18.6" fill="none" stroke={NAVY} strokeWidth="1.9" strokeLinecap="round" strokeLinejoin="round" />
    </svg>
  )
}
