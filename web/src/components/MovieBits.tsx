import { useTranslation } from 'react-i18next'
import { directorNames, type Movie } from '../api/catalog'
import { useLocale } from '../lib/useLocale'

/** "2001 · 2h 5m · Hayao Miyazaki" */
export function MovieMeta({ movie: m, className = 'text-sm text-muted' }: { movie: Movie; className?: string }) {
  const { t } = useTranslation()
  const runtime = m.runtime ? t('preview.runtime', { h: Math.floor(m.runtime / 60), m: m.runtime % 60 }) : null
  return <p className={className}>{[m.year, runtime, directorNames(m).join(', ')].filter(Boolean).join(' · ')}</p>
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
export function TMDBRating({ movie: m, className = 'text-sm' }: { movie: Movie; className?: string }) {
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
