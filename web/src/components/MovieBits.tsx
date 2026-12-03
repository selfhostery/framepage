import { useTranslation } from 'react-i18next'
import { directorNames, type Movie } from '../api/catalog'
import { useLocale } from '../lib/useLocale'

/** "2001 · 2h 5m · Hayao Miyazaki"; with `ageRating`, the age rating comes after the year as a small badge: "2001 · 16+ · 2h 5m · …". */
export function MovieMeta({ movie: m, className = 'text-sm text-muted', ageRating = false }: { movie: Movie; className?: string; ageRating?: boolean }) {
  const { t } = useTranslation()
  const runtime = m.runtime ? t('preview.runtime', { h: Math.floor(m.runtime / 60), m: m.runtime % 60 }) : null
  const cert = ageRating && m.release?.certification ? { text: m.release.certification, country: m.release.country } : null
  const rest = [runtime, directorNames(m).join(', ')].filter(Boolean).join(' · ')
  if (!cert) return <p className={className}>{[m.year, rest].filter(Boolean).join(' · ')}</p>
  const label = t(`movie.ageRating.${cert.country}`)
  return (
    <p className={className}>
      {m.year && <>{m.year} · </>}
      <span role="img" aria-label={`${label}: ${cert.text}`} title={label} className="rounded border border-current px-1 py-px align-middle text-xs font-semibold">
        {cert.text}
      </span>
      {rest && <> · {rest}</>}
    </p>
  )
}

export function Genres({ genres, className = 'ring-line' }: { genres: string[]; className?: string }) {
  if (!genres.length) return null
  return (
    <ul className="flex flex-wrap gap-1.5">
      {genres.map((g) => (
        <li key={g} className={`rounded-full px-2.5 py-0.5 text-xs font-semibold ring-1 ${className}`}>
          {g}
        </li>
      ))}
    </ul>
  )
}

/** "★ 8.5 TMDB · votes: 17,300" */
export function TMDBRating({ movie: m, className = 'text-sm' }: { movie: Pick<Movie, 'voteAverage' | 'voteCount'>; className?: string }) {
  const { t } = useTranslation()
  const locale = useLocale()
  if (m.voteAverage === null) return null
  return (
    <p className={className}>
      <b className="text-star">★ {m.voteAverage.toFixed(1)}</b>{' '}
      <span className="opacity-75">TMDB · {t('preview.votes', { n: new Intl.NumberFormat(locale).format(m.voteCount ?? 0) })}</span>
    </p>
  )
}
