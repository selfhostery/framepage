import { cn } from '../lib/utils'

/**
 * Plex's own chevron, unchanged (the path is Simple Icons' "plex", version 7.0.0).
 * Plex is a trademark of Plex, Inc.; the mark only says that something is about
 * the Plex integration. It is always decorative: the word "Plex" stands beside it.
 *
 * In Plex's yellow (#EBAF00) on the dark tile; `mono` takes the text colour, for
 * buttons and chips whose ground is not ours to choose.
 */
export function PlexLogo({ mono = false, className }: { mono?: boolean; className?: string }) {
  return (
    <svg aria-hidden="true" focusable="false" viewBox="0 0 24 24" fill={mono ? 'currentColor' : '#EBAF00'} className={cn('size-4.5 shrink-0', className)}>
      <path d="M11.643 0H4.68l7.679 12L4.68 24h6.963l7.677-12-7.677-12" />
    </svg>
  )
}
