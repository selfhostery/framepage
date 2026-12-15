import { useEffect, useRef } from 'react'
import { useTranslation } from 'react-i18next'
import { Link, useLocation, useNavigationType, useSearchParams } from 'react-router'
import { BOOK_STATUSES, useMyBooks } from '../api/books'
import { useMyManga } from '../api/manga'
import { LIST_SORTS, type ListSort, type Status } from '../api/catalog'
import { CategoryFilterControl } from '../components/CategoryBits'
import { Poster } from '../components/Poster'
import { StatusChip } from '../components/StatusChip'
import { errorMessage } from '../lib/errors'
import { categoryFilterOf, type CategoryFilter } from '../lib/categories'
import { formatRating } from '../lib/rating'
import { SORT_TEXT, statusText } from '../lib/status'
import { useLocale } from '../lib/useLocale'

type Filter = 'all' | Status
const FILTERS: Filter[] = ['all', ...BOOK_STATUSES]

/** What a library page of each type says and where it leads (the texts are "library.myBooks" and "library.myManga", "book.…" and "manga.…"). */
const OF = {
  book: { title: 'library.myBooks', path: 'books' },
  manga: { title: 'library.myManga', path: 'manga' },
} as const

/**
 * /books and /manga — "My books" and "My manga": every book or manga the user added, with a category and a status filter
 * and sorting kept in the URL (?category=…&status=…&sort=…).
 */
export function MyReadingPage({ type }: { type: 'book' | 'manga' }) {
  const { t } = useTranslation()
  const locale = useLocale()
  const [params, setParams] = useSearchParams()
  const status = FILTERS.find((f) => f === params.get('status')) ?? 'all'
  const sort = LIST_SORTS.find((s) => s === params.get('sort')) ?? 'added'
  const category = categoryFilterOf(params.get('category'), type)
  // Both are asked the same way; the one of the other type stays off.
  const bookList = useMyBooks(locale, status, sort, category, type === 'book')
  const mangaList = useMyManga(locale, status, sort, category, type === 'manga')
  const list = type === 'manga' ? mangaList : bookList
  const items = list.data?.items ?? []
  const counts = list.data?.counts
  const categoryCounts = list.data?.categoryCounts
  // The whole list, whatever the filters: an empty filter is not an empty list.
  const total = list.data?.total ?? 0

  // Defaults stay out of the URL; every change is a new history entry. A second quick choice builds on the URL
  // that is on its way (see MyMoviesPage), so it doesn't drop the first.
  const pending = useRef<URLSearchParams | null>(null)
  const location = useLocation()
  const navigation = useNavigationType()
  useEffect(() => {
    if (pending.current && (navigation === 'POP' || pending.current.toString() === params.toString())) pending.current = null
  }, [params, location.key, navigation])
  function update(next: { status?: Filter; sort?: ListSort; category?: CategoryFilter }) {
    const prev = pending.current ?? params
    const k = next.category ?? categoryFilterOf(prev.get('category'), type)
    const s = next.status ?? FILTERS.find((f) => f === prev.get('status')) ?? 'all'
    const o = next.sort ?? LIST_SORTS.find((x) => x === prev.get('sort')) ?? 'added'
    const q = new URLSearchParams()
    if (k !== 'all') q.set('category', k)
    if (s !== 'all') q.set('status', s)
    if (o !== 'added') q.set('sort', o)
    pending.current = q
    setParams(q)
  }

  return (
    <div className="flex flex-col gap-6">
      <div className="flex items-baseline gap-3">
        <h1 className="text-3xl font-extrabold tracking-tight">{t(OF[type].title)}</h1>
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
          <h2 className="text-lg font-bold">{t(`${type}.listEmptyTitle`)}</h2>
          <p className="max-w-prose text-muted">{t(`${type}.listEmptyText`)}</p>
        </div>
      ) : (
        <>
          <CategoryFilterControl kind={type} value={category} counts={categoryCounts} onChange={(k) => update({ category: k, status: 'all' })} />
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
                  {f === 'all' ? t('library.filterAll') : t(statusText(f, type))}
                  <span className={`text-xs font-medium ${status === f ? 'opacity-80' : 'text-muted'}`}>{counts?.[f] ?? 0}</span>
                </button>
              ))}
            </div>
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
            <p className="py-10 text-center text-muted">{t(category !== 'all' && counts?.all === 0 ? 'library.categoryEmpty' : 'library.nothing')}</p>
          ) : (
            <ul aria-label={t(OF[type].title)} className="grid grid-cols-[repeat(auto-fill,minmax(150px,1fr))] gap-5">
              {items.map((b) => (
                <li key={b.id}>
                  <Link to={`/${OF[type].path}/${b.id}`} className="group flex w-full flex-col gap-2 text-left">
                    <Poster path={b.posterPath} title={b.title} className="transition group-hover:ring-3 group-hover:ring-amber/60" />
                    <span className="line-clamp-2 font-bold leading-snug">{b.title}</span>
                    {b.authors.length > 0 && <span className="line-clamp-2 text-sm leading-snug text-muted">{b.authors.join(', ')}</span>}
                    <span className="flex flex-wrap items-center gap-2 text-sm text-muted">
                      {b.year}
                      <StatusChip status={b.entry.status} type={type} />
                      {b.entry.rating !== null && (
                        <span className="font-semibold text-text">
                          <span className="text-star">★</span> {formatRating(locale, b.entry.rating)}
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
