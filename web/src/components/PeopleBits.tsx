import { useState } from 'react'
import { Link } from 'react-router'
import { imageUrl, type Person } from '../api/catalog'
import { personPath } from '../api/people'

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
export function PersonPhoto({
  person,
  round = false,
  size = 'w185',
  className = '',
}: {
  person: Person
  round?: boolean
  /** h632 for the person's own page; the cards and lists use the small one. */
  size?: 'w185' | 'h632'
  className?: string
}) {
  const [failedSrc, setFailedSrc] = useState<string | null>(null)
  const src = imageUrl(person.profilePath, size)
  const failed = src !== null && failedSrc === src
  return (
    <div className={`relative overflow-hidden bg-line ${round ? 'aspect-square rounded-full' : 'aspect-2/3 rounded-xl'} ${className}`}>
      {src && !failed ? (
        <img src={src} alt="" loading="lazy" decoding="async" onError={() => setFailedSrc(src)} className="size-full object-cover" />
      ) : (
        <div
          aria-hidden="true"
          className={`flex size-full items-center justify-center bg-gradient-to-br from-brand to-muted font-extrabold text-white/90 ${round ? 'text-sm' : size === 'h632' ? 'text-5xl' : 'text-3xl'}`}
        >
          {initials(person.name)}
        </div>
      )}
    </div>
  )
}

/** One person in a row of cards: photo, name, and a line under it (a character, jobs). The whole card links to the person's page. */
export function PersonCard({ person, line, accent = false }: { person: Person; line: string | null; accent?: boolean }) {
  return (
    <Link to={personPath(person)} className="group flex flex-col gap-2 rounded-xl">
      <PersonPhoto person={person} />
      <span className="text-sm leading-snug font-bold group-hover:underline">{person.name}</span>
      {line && <span className={`text-[13px] leading-snug ${accent ? 'font-semibold text-accent-text' : 'text-muted'}`}>{line}</span>}
    </Link>
  )
}

/** One person in a list: a round photo, the name and a line under it (a character, jobs). Links to the person's page, like PersonCard. */
export function PersonRow({ person, line }: { person: Person; line: string | null }) {
  return (
    <Link to={personPath(person)} className="group grid grid-cols-[44px_1fr] items-center gap-3 rounded-lg py-2">
      <PersonPhoto person={person} round />
      <span className="flex flex-col">
        <span className="text-sm leading-snug font-bold group-hover:underline">{person.name}</span>
        {line && <span className="text-[13px] leading-snug text-muted">{line}</span>}
      </span>
    </Link>
  )
}
