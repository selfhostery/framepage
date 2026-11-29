import { useState } from 'react'
import { imageUrl } from '../api/catalog'

const SIZES = { xs: 'w92', sm: 'w185', md: 'w342' } as const

/** Movie poster from our server; a calm placeholder with the title when there is none. */
export function Poster({
  path,
  title,
  size = 'md',
  className = '',
}: {
  path: string | undefined | null
  title: string
  size?: keyof typeof SIZES
  className?: string
}) {
  const [failed, setFailed] = useState(false)
  const src = imageUrl(path, SIZES[size])
  return (
    <div className={`relative aspect-[2/3] overflow-hidden rounded-lg bg-line ${className}`}>
      {src && !failed ? (
        <img src={src} alt="" loading="lazy" decoding="async" onError={() => setFailed(true)} className="size-full object-cover" />
      ) : (
        <div aria-hidden="true" className="flex size-full items-end bg-gradient-to-br from-brand to-muted p-2">
          {size !== 'xs' && <span className="line-clamp-3 text-xs font-bold text-white/90">{title}</span>}
        </div>
      )}
    </div>
  )
}
