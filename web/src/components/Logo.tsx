// Framepage mark: viewfinder corners + bookmark with a check cut-out
// (docs: Решения.md → Логотип). Colours are fixed brand colours.
export function Logo({ size = 32 }: { size?: number }) {
  return (
    <svg width={size} height={size} viewBox="0 0 64 64" aria-hidden="true">
      <rect width="64" height="64" rx="15" fill="#1F2A37" />
      <path
        fill="none"
        stroke="#FFFFFF"
        strokeWidth="4"
        strokeLinecap="round"
        strokeLinejoin="round"
        d="M13 22v-7a2 2 0 0 1 2-2h7M42 13h7a2 2 0 0 1 2 2v7M51 42v7a2 2 0 0 1-2 2h-7M22 51h-7a2 2 0 0 1-2-2v-7"
      />
      <path fill="#F2B134" d="M24 16h16v31l-8-6.5-8 6.5z" />
      <path
        fill="none"
        stroke="#1F2A37"
        strokeWidth="3.2"
        strokeLinecap="round"
        strokeLinejoin="round"
        d="M27.2 27.5l3.4 3.4 6.2-6.8"
      />
    </svg>
  )
}
