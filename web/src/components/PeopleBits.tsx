import { useState } from 'react'
import { imageUrl, type Person } from '../api/catalog'

/** "Christopher Nolan" → "CN": the capitals of the first two words (any script), else the first letters. */
function initials(name: string): string {
  const words = name.split(/\s+/).filter(Boolean)
  const caps = words.filter((w) => /^\p{Lu}/u.test(w))
  return (caps.length > 0 ? caps : words)
    .slice(0, 2)
    .map((w) => [...w][0] ?? '')
    .join('')
}

/** A person's photo from our server's cache; the initials on a calm background when there is none. */
export function PersonPhoto({ person, round = false, className = '' }: { person: Person; round?: boolean; className?: string }) {
  const [failedSrc, setFailedSrc] = useState<string | null>(null)
  const src = imageUrl(person.profilePath, 'w185')
  const failed = src !== null && failedSrc === src
  return (
    <div className={`relative overflow-hidden bg-line ${round ? 'aspect-square rounded-full' : 'aspect-2/3 rounded-xl'} ${className}`}>
      {src && !failed ? (
        <img src={src} alt="" loading="lazy" decoding="async" onError={() => setFailedSrc(src)} className="size-full object-cover" />
      ) : (
        <div
          aria-hidden="true"
          className={`flex size-full items-center justify-center bg-gradient-to-br from-brand to-muted font-extrabold text-white/90 ${round ? 'text-sm' : 'text-3xl'}`}
        >
          {initials(person.name)}
        </div>
      )}
    </div>
  )
}

/**
 * One person in a row of cards: photo, name, and a line under it (a character, jobs).
 * The card is a plain element until a person's page exists; then this is the one place
 * that wraps it in a link.
 */
export function PersonCard({ person, line }: { person: Person; line: string | null }) {
  return (
    <div className="flex flex-col gap-2">
      <PersonPhoto person={person} />
      <span className="text-sm leading-snug font-bold">{person.name}</span>
      {line && <span className="text-[13px] leading-snug text-muted">{line}</span>}
    </div>
  )
}

/** One person in a list: a round photo, the name and a line under it (a character, jobs). A plain element, like PersonCard. */
export function PersonRow({ person, line }: { person: Person; line: string | null }) {
  return (
    <div className="grid grid-cols-[44px_1fr] items-center gap-3 py-2">
      <PersonPhoto person={person} round />
      <span className="flex flex-col">
        <span className="text-sm leading-snug font-bold">{person.name}</span>
        {line && <span className="text-[13px] leading-snug text-muted">{line}</span>}
      </span>
    </div>
  )
}
