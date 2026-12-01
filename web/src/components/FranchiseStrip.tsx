import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'
import { franchisePath, type MovieFranchise } from '../api/franchises'
import { Poster } from './Poster'
import { StatusChip } from './StatusChip'

/** How many posters the strip shows at most. */
const MAX_POSTERS = 7

/** At most MAX_POSTERS parts, a window around the current movie (the start or the end of the list when it is near one). */
function windowAround<T extends { id: string }>(parts: T[], currentId: string): T[] {
  if (parts.length <= MAX_POSTERS) return parts
  const at = Math.max(0, parts.findIndex((p) => p.id === currentId))
  const start = Math.min(Math.max(0, at - Math.floor(MAX_POSTERS / 2)), parts.length - MAX_POSTERS)
  return parts.slice(start, start + MAX_POSTERS)
}

/**
 * The movie page's franchise section: the name (a link to the franchise's
 * page), how many movies it has and how many are on the user's list, and a row
 * of its movies with titles, years and the user's status. Every other movie is a link to its own
 * page; the current one is marked and is not a link.
 */
export function FranchiseStrip({ franchise, currentId }: { franchise: MovieFranchise; currentId: string }) {
  const { t } = useTranslation()
  const onList = franchise.parts.filter((p) => p.entry !== null).length
  const shown = windowAround(franchise.parts, currentId)
  const summary = [t('franchise.movies', { count: franchise.partsCount }), onList > 0 ? t('franchise.onYourList', { count: onList }) : null].filter(Boolean).join(' · ')
  const to = franchisePath(franchise)

  return (
    <section
      data-testid="franchise-strip"
      aria-labelledby="movie-franchise"
      className="flex flex-col gap-4 rounded-2xl border border-line bg-gradient-to-br from-primary/10 via-surface to-surface p-6"
    >
      <div className="flex flex-wrap items-end justify-between gap-x-6 gap-y-1">
        <div className="flex min-w-0 flex-col gap-1">
          <span className="text-xs font-bold tracking-wider text-muted uppercase">{t('franchise.label')}</span>
          <h2 id="movie-franchise" className="text-2xl leading-tight font-extrabold tracking-tight text-balance">
            <Link to={to} className="hover:underline">
              {franchise.name}
            </Link>
          </h2>
          <span className="text-sm text-muted">{summary}</span>
        </div>
        <Link to={to} className="text-sm font-bold text-accent-text hover:underline">
          {t('franchise.seeAll')}
        </Link>
      </div>
      {/* Focusable, so the keyboard can scroll the row when it is wider than the card. */}
      <ul aria-label={t('franchise.partsLabel')} tabIndex={0} className="flex gap-3 overflow-x-auto p-1 pb-2">
        {shown.map((p) => {
          const current = p.id === currentId
          const body = (
            <>
              <Poster path={p.posterPath} title={p.title} size="xs" className={`w-full rounded-lg ${current ? 'ring-2 ring-accent-text ring-offset-2 ring-offset-surface' : ''}`} />
              <span className={`line-clamp-2 text-[13px] leading-snug font-bold ${current ? 'text-accent-text' : 'group-hover:underline'}`}>{p.title}</span>
              <span className={`text-xs tabular-nums ${current ? 'text-accent-text' : 'text-muted'}`}>
                {current ? t('franchise.thisMovieYear', { year: p.year ?? t('franchise.noYear') }) : (p.year ?? t('franchise.noYear'))}
              </span>
              {/* Where the movie stands on the user's list, when it is there. */}
              {p.entry && (
                <span className="self-start">
                  <StatusChip status={p.entry.status} />
                </span>
              )}
            </>
          )
          return (
            <li key={p.id} className="w-28 shrink-0" data-current={current ? 'true' : undefined}>
              {current ? (
                <div aria-current="page" className="flex flex-col gap-1.5">
                  {body}
                </div>
              ) : (
                <Link to={`/movies/${p.id}`} className="group flex flex-col gap-1.5 rounded-lg">
                  {body}
                </Link>
              )}
            </li>
          )
        })}
      </ul>
    </section>
  )
}
