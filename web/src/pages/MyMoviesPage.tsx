import { useEffect, useRef } from 'react'
import { useTranslation } from 'react-i18next'
import { Link, Navigate, useLocation, useNavigationType, useSearchParams } from 'react-router'
import { LIST_SORTS, MOVIE_STATUSES, useLibraryMovies, type ListSort, type ListStatusFilter, type ServerFilter } from '../api/catalog'
import { CategoryFilterControl } from '../components/CategoryBits'
import { Poster } from '../components/Poster'
import { OnServerMark, ServerFilterControl } from '../components/ServerBits'
import { StatusChip } from '../components/StatusChip'
import { errorMessage } from '../lib/errors'
import { categoryFilterOf, searchWithoutKind, type CategoryFilter } from '../lib/categories'
import { serverFilterOf } from '../lib/serverFilter'
import { formatRating } from '../lib/rating'
import { SORT_TEXT, STATUS_TEXT } from '../lib/status'
import { useLocale } from '../lib/useLocale'

const FILTERS: ListStatusFilter[] = ['all', ...MOVIE_STATUSES]

/** An old link with ?kind=… (categories were called kinds) opens the same list with ?category=…. */
export function MyMoviesPage() {
  const { pathname, search } = useLocation()
  const renamed = searchWithoutKind(search)
  if (renamed !== null) return <Navigate to={{ pathname, search: renamed }} replace />
  return <LibraryMovies />
}

/** /movies — "My movies": every movie the user added, with a category, a status and a server filter and sorting kept in the URL (?category=…&status=…&sort=…&server=…). */
function LibraryMovies() {
  const { t } = useTranslation()
  const locale = useLocale()
  const [params, setParams] = useSearchParams()
  const statusParam = params.get('status')
  const sortParam = params.get('sort')
  const status = FILTERS.find((f) => f === statusParam) ?? 'all'
  const sort = LIST_SORTS.find((s) => s === sortParam) ?? 'added'
  const category = categoryFilterOf(params.get('category'))
  const server = serverFilterOf(params.get('server'))
  const list = useLibraryMovies(locale, status, sort, category, server)
  const items = list.data?.items ?? []
  const counts = list.data?.counts
  const categoryCounts = list.data?.categoryCounts
  // The whole list, whatever the filters: an empty filter is not an empty list.
  const total = list.data?.total ?? 0

  // Defaults stay out of the URL; every change is a new history entry (Back returns to the previous choice).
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
  function update(next: { status?: ListStatusFilter; sort?: ListSort; category?: CategoryFilter; server?: ServerFilter }) {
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
        <h1 className="text-3xl font-extrabold tracking-tight">{t('library.myMovies')}</h1>
        {total > 0 && <span className="text-muted">{t('library.count', { n: total })}</span>}
      </div>
      {list.isError ? (
        <p role="alert" className="text-status-drop">
          {errorMessage(t, list.error)}
        </p>
      ) : list.isPending ? (
        <p className="text-muted">{t('common.loading')}</p>
      ) : total === 0 ? (
        <div className="flex flex-col items-center gap-2 rounded-2xl border border-line bg-surface px-4 py-16 text-center">
          <h2 className="text-lg font-bold">{t('library.emptyTitle')}</h2>
          <p className="max-w-prose text-muted">{t('library.emptyText')}</p>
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
              <label htmlFor="list-sort" className="text-sm text-muted">
                {t('library.sort')}
              </label>
              <select
                id="list-sort"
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
            // A new filter or sort is on its way: don't show the old selection under it.
            <p className="py-10 text-center text-muted">{t('common.loading')}</p>
          ) : items.length === 0 ? (
            <p className="py-10 text-center text-muted">
              {t(server !== 'any' && counts?.all === 0 ? 'server.nothing' : category !== 'all' && counts?.all === 0 ? 'library.categoryEmpty' : 'library.nothing')}
            </p>
          ) : (
            <ul aria-label={t('library.myMovies')} className="grid grid-cols-[repeat(auto-fill,minmax(150px,1fr))] gap-5">
              {items.map((m) => (
                <li key={m.id}>
                  <Link to={`/movies/${m.id}`} className="group flex w-full flex-col gap-2 text-left">
                    <Poster path={m.posterPath} title={m.title} className="transition group-hover:ring-3 group-hover:ring-amber/60">
                      {m.onServer && <OnServerMark />}
                    </Poster>
                    <span className="line-clamp-2 font-bold leading-snug">{m.title}</span>
                    <span className="flex flex-wrap items-center gap-2 text-sm text-muted">
                      {m.year}
                      <StatusChip status={m.entry.status} />
                      {m.entry.rating !== null && (
                        <span className="font-semibold text-text">
                          <span className="text-star">★</span> {formatRating(locale, m.entry.rating)}
                        </span>
                      )}
                    </span>
                  </Link>
                </li>
              ))}
            </ul>
          )}
        </>
      )}
    </div>
  )
}
