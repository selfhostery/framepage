import { useEffect, useId, useRef } from 'react'
import { useTranslation } from 'react-i18next'
import { Link, useLocation, useNavigationType, useSearchParams } from 'react-router'
import { Check } from 'lucide-react'
import { LIST_SORTS, SERIES_STATUSES, type ListSort, type ServerFilter, type Status } from '../api/catalog'
import { useMySeries, type SeriesLibraryItem } from '../api/series'
import { CategoryFilterControl } from '../components/CategoryBits'
import { Poster } from '../components/Poster'
import { OnServerMark, ServerFilterControl } from '../components/ServerBits'
import { StatusChip } from '../components/StatusChip'
import { errorMessage } from '../lib/errors'
import { episodePath } from '../lib/episodes'
import { useMarkNext } from '../lib/markNext'
import { categoryFilterOf, type CategoryFilter } from '../lib/categories'
import { serverFilterOf } from '../lib/serverFilter'
import { SORT_TEXT, STATUS_TEXT } from '../lib/status'
import { useLocale } from '../lib/useLocale'

type Filter = 'all' | Status
const FILTERS: Filter[] = ['all', ...SERIES_STATUSES]

/** /series — the user's series: a category and a status filter, sorting, and each one's progress with a tick for the next episode. */
export function SeriesListPage() {
  const { t } = useTranslation()
  const locale = useLocale()
  const [params, setParams] = useSearchParams()
  const status = FILTERS.find((f) => f === params.get('status')) ?? 'all'
  const sort = LIST_SORTS.find((s) => s === params.get('sort')) ?? 'added'
  const category = categoryFilterOf(params.get('category'))
  const server = serverFilterOf(params.get('server'))
  const list = useMySeries(locale, status, sort, category, server)
  const items = list.data?.items ?? []
  const counts = list.data?.counts
  const categoryCounts = list.data?.categoryCounts
  // The whole list, whatever the filters: an empty filter is not an empty list.
  const total = list.data?.total ?? 0

  // React Router hands every update the URL of the last render, so a second
  // quick choice (a filter, then a sort, before the first is drawn) would
  // drop the first: build on the URL that is on its way instead.
  const pending = useRef<URLSearchParams | null>(null)
  // Kept until the URL it was made for is drawn (router updates are transitions,
  // so a render in between doesn't mean it has arrived); Back or Forward drops it.
  const location = useLocation()
  const navigation = useNavigationType()
  useEffect(() => {
    if (pending.current && (navigation === 'POP' || pending.current.toString() === params.toString())) pending.current = null
  }, [params, location.key, navigation])
  function update(next: { status?: Filter; sort?: ListSort; category?: CategoryFilter; server?: ServerFilter }) {
    const prev = pending.current ?? params
    const k = next.category ?? categoryFilterOf(prev.get('category'))
    const v = next.server ?? serverFilterOf(prev.get('server'))
    const s = next.status ?? FILTERS.find((f) => f === prev.get('status')) ?? 'all'
    const o = next.sort ?? LIST_SORTS.find((x) => x === prev.get('sort')) ?? 'added'
    const q = new URLSearchParams()
    if (k !== 'all') q.set('category', k)
    if (v !== 'any') q.set('server', v)
    if (s !== 'all') q.set('status', s)
    if (o !== 'added') q.set('sort', o)
    pending.current = q
    setParams(q)
  }

  return (
    <div className="flex flex-col gap-6">
      <div className="flex items-baseline gap-3">
        <h1 className="text-3xl font-extrabold tracking-tight">{t('library.mySeries')}</h1>
        {total > 0 && <span className="text-muted tabular-nums">{total}</span>}
      </div>
      {list.isError ? (
        <p role="alert" className="text-status-drop">
          {errorMessage(t, list.error)}
        </p>
      ) : list.isPending ? (
        <p className="text-muted">{t('common.loading')}</p>
      ) : total === 0 ? (
        <div className="flex flex-col items-center gap-2 rounded-2xl border border-line bg-surface px-4 py-16 text-center">
          <h2 className="text-lg font-bold">{t('series.listEmptyTitle')}</h2>
          <p className="max-w-prose text-muted">{t('series.listEmptyText')}</p>
        </div>
      ) : (
        <>
          <CategoryFilterControl value={category} counts={categoryCounts} onChange={(k) => update({ category: k, status: 'all' })} />
          <div className="-mt-3 flex flex-wrap items-end justify-between gap-x-6 gap-y-3">
            <div role="group" aria-label={t('library.filter')} className="flex flex-wrap gap-2">
              {FILTERS.map((f) => (
                <button
                  key={f}
                  type="button"
                  aria-pressed={status === f}
                  onClick={() => update({ status: f })}
                  className={`inline-flex cursor-pointer items-center gap-2 rounded-xl border px-3.5 py-2 text-sm font-semibold transition ${
                    status === f ? 'border-primary bg-primary text-primary-fg' : 'border-line bg-surface hover:border-muted'
                  }`}
                >
                  {f === 'all' ? t('library.filterAll') : t(STATUS_TEXT[f])}
                  <span className={`text-xs font-medium ${status === f ? 'opacity-80' : 'text-muted'}`}>{counts?.[f] ?? 0}</span>
                </button>
              ))}
            </div>
            {/* Only for someone who can open a server's library (or while a server filter is set, so it can be switched off). */}
            {(list.data?.hasServers || server !== 'any') && <ServerFilterControl value={server} onChange={(v) => update({ server: v })} />}
            <div className="flex items-center gap-2">
              <label htmlFor="series-sort" className="text-sm text-muted">
                {t('library.sort')}
              </label>
              <select
                id="series-sort"
                className="rounded-xl border border-line bg-surface px-3 py-2 text-sm"
                value={sort}
                onChange={(e) => update({ sort: LIST_SORTS.find((s) => s === e.target.value) ?? 'added' })}
              >
                {LIST_SORTS.map((s) => (
                  <option key={s} value={s}>
                    {t(SORT_TEXT[s])}
                  </option>
                ))}
              </select>
            </div>
          </div>
          {list.isPlaceholderData ? (
            <p className="py-10 text-center text-muted">{t('common.loading')}</p>
          ) : items.length === 0 ? (
            <p className="py-10 text-center text-muted">
              {t(server !== 'any' && counts?.all === 0 ? 'server.nothing' : category !== 'all' && counts?.all === 0 ? 'library.categoryEmpty' : 'library.nothing')}
            </p>
          ) : (
            <ul aria-label={t('library.mySeries')} className="grid grid-cols-[repeat(auto-fill,minmax(150px,1fr))] gap-5">
              {items.map((s) => (
                <li key={s.id}>
                  <SeriesCard item={s} />
                </li>
              ))}
            </ul>
          )}
        </>
      )}
    </div>
  )
}

/** A series in the grid: the poster and title link to it; under them the status, progress and the next episode's tick. */
function SeriesCard({ item: s }: { item: SeriesLibraryItem }) {
  const { t } = useTranslation()
  const next = useMarkNext(s.id, s.title)
  const n = s.progress.upNext
  const code = n ? t('series.code', { s: n.season, e: n.episode }) : ''
  const left = s.progress.aired - s.progress.watched
  const leftId = useId()
  return (
    <div className="flex flex-col gap-2">
      <Link to={`/series/${s.id}`} className="group flex flex-col gap-2">
        <Poster path={s.posterPath} title={s.title} className="transition group-hover:ring-3 group-hover:ring-amber/60">
          {s.onServer && <OnServerMark />}
        </Poster>
        <span className="line-clamp-2 font-bold leading-snug">{s.title}</span>
      </Link>
      <span className="flex flex-wrap items-center gap-2 text-sm text-muted">
        {s.year}
        <StatusChip status={s.entry.status} />
      </span>
      {s.progress.aired > 0 &&
        (n ? (
          <Link to={episodePath(s.id, n.season, n.episode)} aria-label={t('series.episodeLink', { code, name: n.name ?? t('series.episode', { n: n.episode }) })} aria-describedby={leftId} className="group flex flex-col text-sm">
            <span id={leftId} className="text-xs text-muted tabular-nums">{`${t('series.nextShort', { code })} · ${t('series.left', { count: left })}`}</span>
            <span className="line-clamp-2 group-hover:underline">{n.name ?? t('series.episode', { n: n.episode })}</span>
          </Link>
        ) : (
          <span className="text-xs text-muted tabular-nums">{t('series.upToDate')}</span>
        ))}
      {n && (
        <button
          type="button"
          disabled={next.pending}
          onClick={() => next.mark(n)}
          className="inline-flex min-h-9 items-center gap-1.5 self-start rounded-lg border border-line px-2.5 text-xs font-semibold hover:border-status-watch hover:text-status-watch [@media(pointer:coarse)]:min-h-11"
        >
          <Check aria-hidden="true" strokeWidth={2.5} className="size-4" />
          {t('series.markWatched', { code })}
        </button>
      )}
    </div>
  )
}
