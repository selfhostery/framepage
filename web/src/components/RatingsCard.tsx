import { useTranslation } from 'react-i18next'
import { tmdbMovieUrl, type Movie, type RatingValue } from '../api/catalog'
import { useLocale } from '../lib/useLocale'
import type { Language } from '../i18n'

type TFunction = ReturnType<typeof useTranslation>['t']

/** One line of the card: a colored source badge, then a big value with a small muted line under it (two values for Rotten Tomatoes and Metacritic). */
interface Line {
  key: string
  badge: string
  badgeClass: string
  /** The source's full name, for the accessible name. */
  name: string
  /** One column per value: a big number and a small line under it. */
  parts: { value: string; note: string }[]
  /** The accessible name's text after the source's name ("8.8, 2.5M votes"). */
  spoken: string
  href: string | null
}

/**
 * The movie page's Ratings card: one line per source: TMDB, IMDb, Rotten
 * Tomatoes (critics and audience) and Metacritic (critics and users). A source
 * with no value has no line; a line with an address is a link that opens in a
 * new tab. The ratings come from the catalog's own data. When TMDB has no vote
 * the card (if any) is followed by a plain link to the movie on TMDB.
 */
export function RatingsCard({ movie: m }: { movie: Movie }) {
  const { t } = useTranslation()
  const locale = useLocale()
  const lines = buildLines(m, t, locale)
  return (
    <div className="flex flex-col gap-2">
      {lines.length > 0 && (
        <ul
          aria-label={t('ratings.label')}
          className="grid grid-cols-1 overflow-hidden rounded-2xl border border-line bg-surface min-[600px]:max-[1023px]:grid-cols-2"
        >
          {lines.map((line) => (
            <li key={line.key} className="border-t border-line first:border-t-0 min-[600px]:max-[1023px]:nth-2:border-t-0 min-[600px]:max-[1023px]:even:border-l">
              <LineBox line={line} />
            </li>
          ))}
        </ul>
      )}
      {/* The TMDB line is itself the link to TMDB; without it the text link stays. */}
      {m.voteAverage === null && (
        <a href={tmdbMovieUrl(m.tmdbId, locale)} target="_blank" rel="noopener noreferrer" className="w-fit text-sm font-bold text-accent-text hover:underline">
          {t('movie.openTmdb')}
        </a>
      )}
    </div>
  )
}

function LineBox({ line }: { line: Line }) {
  const className = 'flex min-h-14 items-center gap-3 px-4 py-3'
  const inner = (
    <>
      <span aria-hidden="true" className={`flex h-8 min-w-11 shrink-0 items-center justify-center rounded-md px-1.5 text-xs font-extrabold ${line.badgeClass}`}>
        {line.badge}
      </span>
      <span aria-hidden="true" className="flex min-w-0 flex-wrap gap-x-5 gap-y-1">
        {line.parts.map((p, i) => (
          <span key={i} className="flex flex-col leading-tight">
            <span className="text-fluid-num font-extrabold tabular-nums">{p.value}</span>
            <span className="text-fluid-xs text-muted">{p.note}</span>
          </span>
        ))}
      </span>
      <span className="sr-only">{`${line.name} ${line.spoken}`}</span>
    </>
  )
  if (!line.href) return <div className={className}>{inner}</div>
  return (
    <a href={line.href} target="_blank" rel="noopener noreferrer" className={`${className} hover:bg-raised focus-visible:-outline-offset-2`}>
      {inner}
    </a>
  )
}

function buildLines(m: Movie, t: TFunction, locale: Language): Line[] {
  const decimal = new Intl.NumberFormat(locale, { minimumFractionDigits: 1, maximumFractionDigits: 1 })
  const whole = new Intl.NumberFormat(locale, { maximumFractionDigits: 0 })
  // Grouping always, so German writes "4.000" next to "37.200" (by default it groups only from five digits).
  const compact = new Intl.NumberFormat(locale, { notation: 'compact', maximumFractionDigits: 1, useGrouping: 'always' })
  const votes = (n: number | null) => (n === null ? null : t('ratings.votes', { count: n, n: compact.format(n) }))
  const out: Line[] = []

  if (m.voteAverage !== null) {
    const v = votes(m.voteCount)
    out.push({
      key: 'tmdb', badge: 'TMDB', badgeClass: 'bg-[#0d253f] text-[#90cea1]', name: 'TMDB',
      parts: [{ value: decimal.format(m.voteAverage), note: v ?? '' }], spoken: [decimal.format(m.voteAverage), v].filter(Boolean).join(', '),
      href: tmdbMovieUrl(m.tmdbId, locale),
    })
  }

  const r = m.ratings
  if (r.imdb) {
    const v = votes(r.imdb.votes)
    out.push({
      key: 'imdb', badge: 'IMDb', badgeClass: 'bg-[#f5c518] text-black', name: 'IMDb',
      parts: [{ value: decimal.format(r.imdb.value), note: v ?? '' }], spoken: [decimal.format(r.imdb.value), v].filter(Boolean).join(', '),
      href: m.imdbId ? `https://www.imdb.com/title/${m.imdbId}/` : null,
    })
  }

  // Two values in one line, each with who gave it: "309 critics", "10K viewers"
  // (or just "critics" when the count is unknown).
  type Who = 'critics' | 'audience' | 'users'
  const who = (kind: Who, n: number | null) => (n === null ? t(`ratings.${kind}`) : t(`ratings.${kind}Count`, { count: n, n: compact.format(n) }))
  const pair = (items: [RatingValue | null | undefined, Who, (n: number) => string][]) => {
    const parts = items
      .filter(([v]) => v)
      .map(([v, kind, fmt]) => ({ value: fmt(v!.value), note: who(kind, v!.votes) }))
    return { parts, spoken: parts.map((p) => `${p.value}, ${p.note}`).join('; ') }
  }
  const share = new Intl.NumberFormat(locale, { style: 'percent', maximumFractionDigits: 0 })
  const percent = (n: number) => share.format(n / 100)

  if (r.rottenTomatoes) {
    const { critics, audience } = r.rottenTomatoes
    out.push({
      key: 'rt', badge: 'RT', badgeClass: 'bg-[#fa320a] text-white', name: 'Rotten Tomatoes',
      ...pair([[critics, 'critics', percent], [audience, 'audience', percent]]),
      href: r.urls.rottenTomatoes,
    })
  }
  if (r.metacritic) {
    const { critics, users } = r.metacritic
    out.push({
      key: 'mc', badge: 'MC', badgeClass: 'bg-[#333] text-white', name: 'Metacritic',
      ...pair([[critics, 'critics', (n) => whole.format(n)], [users, 'users', (n) => decimal.format(n)]]),
      href: r.urls.metacritic,
    })
  }
  return out
}
