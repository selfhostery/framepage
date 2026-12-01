import { useTranslation } from 'react-i18next'
import { tmdbMovieUrl, type Movie, type RatingValue } from '../api/catalog'
import { useLocale } from '../lib/useLocale'

type TFunction = ReturnType<typeof useTranslation>['t']

/** One tile: a colored source badge, a big value and a small muted line under it. */
interface Tile {
  key: string
  badge: string
  badgeClass: string
  /** The source's full name, for the accessible name. */
  name: string
  /** The big line. */
  value: string
  /** The small line under it. */
  note: string
  /** The accessible name's text after the source's name ("8.8, 2.5M votes"). */
  spoken: string
  href: string | null
}

/**
 * The movie page hero's row of ratings: TMDB, IMDb, Rotten Tomatoes (critics
 * and audience in one tile) and Metacritic (critics and users in one tile). A
 * source with no value has no tile; a tile with an address is a link that
 * opens in a new tab. The ratings come from the catalog's own data.
 */
export function RatingTiles({ movie: m }: { movie: Movie }) {
  const { t } = useTranslation()
  const locale = useLocale()
  const tiles = buildTiles(m, t, locale)
  if (tiles.length === 0) return null
  return (
    <ul aria-label={t('ratings.label')} className="flex flex-wrap gap-2">
      {tiles.map((tile) => (
        <li key={tile.key}>
          <TileBox tile={tile} />
        </li>
      ))}
    </ul>
  )
}

function TileBox({ tile }: { tile: Tile }) {
  const className =
    'flex min-h-11 items-stretch gap-2.5 rounded-xl bg-[rgba(255,255,255,.08)] p-1.5 pr-3 text-white shadow-[inset_0_0_0_1px_rgba(255,255,255,.14)]'
  const inner = (
    <>
      <span
        aria-hidden="true"
        className={`flex min-w-10 items-center justify-center rounded-lg px-1.5 text-xs font-extrabold ${tile.badgeClass}`}
      >
        {tile.badge}
      </span>
      <span aria-hidden="true" className="flex flex-col justify-center leading-tight">
        <span className="text-base font-extrabold">{tile.value}</span>
        <span className="text-xs text-white/70">{tile.note}</span>
      </span>
      <span className="sr-only">{`${tile.name} ${tile.spoken}`}</span>
    </>
  )
  if (!tile.href) return <div className={className}>{inner}</div>
  return (
    <a href={tile.href} target="_blank" rel="noopener noreferrer" className={`${className} hover:bg-[rgba(255,255,255,.16)]`}>
      {inner}
    </a>
  )
}

function buildTiles(m: Movie, t: TFunction, locale: string): Tile[] {
  const decimal = new Intl.NumberFormat(locale, { minimumFractionDigits: 1, maximumFractionDigits: 1 })
  const whole = new Intl.NumberFormat(locale, { maximumFractionDigits: 0 })
  const compact = new Intl.NumberFormat(locale, { notation: 'compact', maximumFractionDigits: 1 })
  const votes = (n: number | null) => (n === null ? null : t('ratings.votes', { count: n, n: compact.format(n) }))
  const out: Tile[] = []

  if (m.voteAverage !== null) {
    const v = votes(m.voteCount)
    out.push({
      key: 'tmdb', badge: 'TMDB', badgeClass: 'bg-[#0d253f] text-[#90cea1]', name: 'TMDB',
      value: decimal.format(m.voteAverage), note: v ?? '', spoken: [decimal.format(m.voteAverage), v].filter(Boolean).join(', '),
      href: tmdbMovieUrl(m.tmdbId, locale === 'ru' ? 'ru' : 'en'),
    })
  }

  const r = m.ratings
  if (r.imdb) {
    const v = votes(r.imdb.votes)
    out.push({
      key: 'imdb', badge: 'IMDb', badgeClass: 'bg-[#f5c518] text-black', name: 'IMDb',
      value: decimal.format(r.imdb.value), note: v ?? '', spoken: [decimal.format(r.imdb.value), v].filter(Boolean).join(', '),
      href: m.imdbId ? `https://www.imdb.com/title/${m.imdbId}/` : null,
    })
  }

  // Two values in one tile: those present, with their labels under them.
  const pair = (a: RatingValue | null | undefined, aLabel: string, b: RatingValue | null | undefined, bLabel: string, fmtA: (n: number) => string, fmtB: (n: number) => string) => {
    const parts = [
      a ? { value: fmtA(a.value), label: aLabel } : null,
      b ? { value: fmtB(b.value), label: bLabel } : null,
    ].filter((p) => p !== null)
    return {
      value: parts.map((p) => p.value).join(' · '),
      note: parts.map((p) => p.label).join(' · '),
      spoken: parts.map((p) => `${p.value} ${p.label}`).join(', '),
    }
  }
  const percent = (n: number) => `${whole.format(n)}%`

  if (r.rottenTomatoes) {
    const { critics, audience } = r.rottenTomatoes
    out.push({
      key: 'rt', badge: 'RT', badgeClass: 'bg-[#fa320a] text-white', name: 'Rotten Tomatoes',
      ...pair(critics, t('ratings.critics'), audience, t('ratings.audience'), percent, percent),
      href: r.urls.rottenTomatoes,
    })
  }
  if (r.metacritic) {
    const { critics, users } = r.metacritic
    out.push({
      key: 'mc', badge: 'MC', badgeClass: 'bg-[#333] text-white', name: 'Metacritic',
      ...pair(critics, t('ratings.critics'), users, t('ratings.users'), (n) => whole.format(n), (n) => decimal.format(n)),
      href: r.urls.metacritic,
    })
  }
  return out
}
