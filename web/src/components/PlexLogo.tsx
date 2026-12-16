import { cn } from '../lib/utils'

/**
 * Plex's own chevron, unchanged (the path is Simple Icons' "plex", version 7.0.0),
 * in Plex's yellow. Plex is a trademark of Plex, Inc.; the mark only says that
 * something is about the Plex integration. It is decorative: the word "Plex"
 * stands beside it. Used only on the dark tile of the Plex card (DESIGN.md).
 */
export function PlexLogo({ className }: { className?: string }) {
  return (
    <svg aria-hidden="true" focusable="false" viewBox="0 0 24 24" fill="#EBAF00" className={cn('size-4.5 shrink-0', className)}>
      <path d="M11.643 0H4.68l7.679 12L4.68 24h6.963l7.677-12-7.677-12" />
    </svg>
  )
}
