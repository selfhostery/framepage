import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'
import { franchisePath, type MovieFranchise } from '../api/franchises'
import { Poster } from './Poster'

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
 * The movie page's link to its franchise: the name, how many movies it has and
 * how many are on the user's list, and small posters with the years, the
 * current movie marked. The whole card is one link to the franchise's page.
 */
export function FranchiseStrip({ franchise, currentId }: { franchise: MovieFranchise; currentId: string }) {
  const { t } = useTranslation()
  const onList = franchise.parts.filter((p) => p.entry !== null).length
  const shown = windowAround(franchise.parts, currentId)
  const summary = [t('franchise.movies', { count: franchise.partsCount }), onList > 0 ? t('franchise.onYourList', { count: onList }) : null, t('franchise.seeAll')]
    .filter(Boolean)
    .join(' · ')

  return (
    <Link
      to={franchisePath(franchise)}
      data-testid="franchise-strip"
      className="group flex flex-col gap-5 rounded-2xl border border-line bg-gradient-to-br from-primary/10 via-surface to-surface p-6 sm:flex-row sm:items-center sm:justify-between"
    >
      <span className="flex min-w-0 flex-col gap-1.5">
        <span className="text-xs font-bold tracking-wider text-muted uppercase">{t('franchise.label')}</span>
        <span className="text-2xl leading-tight font-extrabold tracking-tight text-balance group-hover:underline">{franchise.name}</span>
        <span className="text-sm text-muted">{summary}</span>
      </span>
      <span className="flex gap-2.5 overflow-x-auto p-1" aria-label={t('franchise.partsLabel')} role="group">
        {shown.map((p) => {
          const current = p.id === currentId
          return (
            <span key={p.id} className="flex w-[54px] shrink-0 flex-col items-center gap-1" aria-current={current ? 'true' : undefined} data-current={current ? 'true' : undefined}>
              <Poster path={p.posterPath} title={p.title} size="xs" className={`w-[54px] rounded-md ${current ? 'ring-2 ring-accent-text ring-offset-2 ring-offset-surface' : ''}`} />
              <span className={`text-xs tabular-nums ${current ? 'font-bold text-accent-text' : 'text-muted'}`}>{p.year ?? t('franchise.noYear')}</span>
            </span>
          )
        })}
      </span>
    </Link>
  )
}
