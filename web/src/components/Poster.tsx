import { useState, type ReactNode } from 'react'
import { imageUrl, tmdbImageUrl } from '../api/catalog'

const SIZES = { xs: 'w92', sm: 'w185', md: 'w342' } as const

/**
 * Movie poster from our server (cached copy); a calm placeholder with the
 * title when there is none. With tmdbBase it loads straight from TMDB instead —
 * for posters that are only looked at (the poster picker), so they aren't saved.
 */
export function Poster({
  path,
  title,
  size = 'md',
  className = '',
  tmdbBase,
  children,
}: {
  path: string | undefined | null
  title: string
  size?: keyof typeof SIZES
  className?: string
  tmdbBase?: string
  /** Laid over the poster (a mark in a corner). */
  children?: ReactNode
}) {
  // The source that failed, not a flag: a new path gets its own try.
  const [failedSrc, setFailedSrc] = useState<string | null>(null)
  const src = tmdbBase && path ? tmdbImageUrl(tmdbBase, path, SIZES[size]) : imageUrl(path, SIZES[size])
  const failed = src !== null && failedSrc === src
  return (
    <div className={`relative aspect-[2/3] overflow-hidden rounded-lg bg-line ${className}`}>
      {src && !failed ? (
        <img
          src={src}
          alt=""
          loading="lazy"
          decoding="async"
          referrerPolicy={tmdbBase ? 'no-referrer' : undefined}
          onError={() => setFailedSrc(src)}
          className="size-full object-cover"
        />
      ) : (
        <div aria-hidden="true" className="flex size-full items-end bg-gradient-to-br from-brand to-muted p-2">
          {size !== 'xs' && <span className="line-clamp-3 text-xs font-bold text-white/90">{title}</span>}
        </div>
      )}
      {children}
    </div>
  )
}
