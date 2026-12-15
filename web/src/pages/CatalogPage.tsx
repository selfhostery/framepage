import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'
import { RefreshCw } from 'lucide-react'
import { useAdminCatalog, useRefreshTitle, type CatalogItem, type CatalogSeriesItem, type CatalogType } from '../api/admin-catalog'
import { seriesYears } from '../api/series'
import { CategoryFilterControl, CategoryLabels } from '../components/CategoryBits'
import { Poster } from '../components/Poster'
import { RefreshPanel } from '../components/RefreshPanel'
import { Button } from '../components/ui/Button'
import { errorMessage, refreshErrorMessage } from '../lib/errors'
import type { CategoryFilter } from '../lib/categories'
import { nextRefreshWhen } from '../lib/refreshTime'
import { useToast } from '../lib/toast'
import { useDebounced } from '../lib/useDebounced'
import { useLocale } from '../lib/useLocale'
import { PeopleTab } from './CatalogPeopleTab'

type Tab = 'movies' | 'people' | 'series' | 'books' | 'manga'

/** Administrator only: everything in the shared catalog, and how it fills up. Five sections (chosen in the navigation, not on the page): movies, people, series, books and manga, at /catalog, /catalog/people, /catalog/series, /catalog/books and /catalog/manga. */
export function CatalogPage({ tab }: { tab: Tab }) {
  const { t } = useTranslation()
  const section = t(tab === 'series' ? 'nav.series' : tab === 'people' ? 'nav.people' : tab === 'books' ? 'nav.books' : tab === 'manga' ? 'nav.manga' : 'nav.movies')

  return (
    <div className="mx-auto flex max-w-3xl flex-col gap-6">
      <h1 className="text-3xl font-extrabold tracking-tight">{t('catalog.titleIn', { section })}</h1>

      <section className="flex flex-col gap-2 rounded-2xl border border-line bg-surface p-6 text-sm leading-relaxed" aria-labelledby="catalog-how">
        <h2 id="catalog-how" className="text-base font-bold">
          {t('catalog.howTitle')}
        </h2>
        {tab === 'books' ? (
          // Books need no key: their own text, from Open Library.
          <>
            <p>{t('catalog.how1Books')}</p>
            <p>{t('catalog.how2Books')}</p>
            <p>{t('catalog.howAuthors')}</p>
          </>
        ) : tab === 'manga' ? (
          // Manga need no key either: from AniList.
          <>
            <p>{t('catalog.how1Manga')}</p>
            <p>{t('catalog.how2Manga')}</p>
            <p>{t('catalog.howMakers')}</p>
          </>
        ) : (
          <>
            <p>{t('catalog.how1')}</p>
            <p>{t('catalog.how2')}</p>
            <p>{t('catalog.howPeople')}</p>
            <p className="text-muted">
              {t('catalog.how3')}{' '}
              <Link to="/server" className="font-semibold text-accent-text hover:underline">
                {t('catalog.keyLink')}
              </Link>
            </p>
          </>
        )}
      </section>

      <RefreshPanel />

      {tab === 'people' ? <PeopleTab /> : <TitlesTab key={tab} type={tab === 'series' ? 'series' : tab === 'books' ? 'book' : tab === 'manga' ? 'manga' : 'movie'} />}
    </div>
  )
}

/** TMDB's status of a series as a chip: colored while it still airs or is coming, outlined once it is over. */
function SeriesStateChip({ status }: { status: string | null }) {
  const { t } = useTranslation()
  if (!status) return null
  const over = status === 'Ended' || status === 'Canceled'
  return (
    <span className={`mb-0.5 w-fit rounded-full px-2.5 py-px font-bold ${over ? 'ring-1 ring-line ring-inset' : 'bg-status-watch/12 text-status-watch'}`}>
      {t(`series.state.${status}` as 'series.state.Ended', { defaultValue: status })}
    </span>
  )
}

/** The movies, the series, the books or the manga of the catalog: a search, the rows newest first, and "Show more". */
function TitlesTab({ type }: { type: CatalogType }) {
  const { t, i18n } = useTranslation()
  const locale = useLocale()
  const [q, setQ] = useState('')
  const [category, setCategory] = useState<CategoryFilter>('all')
  const query = useDebounced(q.trim(), 250)
  const catalog = useAdminCatalog(type, query, locale, category)
  const items: CatalogItem[] = catalog.data?.pages.flatMap((p) => p.items) ?? []
  const total = catalog.data?.pages[0]?.total
  const date = new Intl.DateTimeFormat(i18n.resolvedLanguage, { dateStyle: 'medium' })
  const series = type === 'series'
  const book = type === 'book'
  const manga = type === 'manga'
  // The suffix of the texts that differ by source: _book (Open Library), _manga (AniList).
  const source = book ? '_book' : manga ? '_manga' : ''
  const toast = useToast()
  const refresh = useRefreshTitle(type)

  /** "today 18:30", "tomorrow", the date, or "due now". */
  const nextText = (iso: string) => {
    const n = nextRefreshWhen(iso, i18n.resolvedLanguage ?? 'en')
    if (n.when === 'due') return t('catalog.nextDueNow')
    if (n.when === 'tomorrow') return t('catalog.nextTomorrow')
    return n.when === 'today' ? t('catalog.nextToday', { time: n.text }) : t('catalog.nextDate', { date: n.text })
  }

  /** Under the title: the original title, then the year (a movie) or the years, seasons and episodes (a series). */
  const meta = (m: CatalogItem) => {
    const original = m.originalTitle !== m.title ? m.originalTitle : null
    if (!series) return [original, m.year]
    const s = m as CatalogSeriesItem
    return [
      original,
      seriesYears(s),
      s.seasonCount > 0 ? t('series.seasonsCount', { count: s.seasonCount }) : null,
      s.episodeCount > 0 ? t('series.episodesCount', { count: s.episodeCount }) : null,
    ]
  }

  return (
    <>
      <div className="flex flex-wrap items-center justify-between gap-3">
        <input
          type="search"
          aria-label={t('catalog.search')}
          placeholder={t('catalog.search')}
          autoComplete="off"
          value={q}
          onChange={(e) => setQ(e.target.value)}
          className="min-h-11 w-full max-w-md flex-1 rounded-xl border border-line bg-surface px-3 py-2 text-[15px] outline-none focus:border-focus focus:ring-3 focus:ring-focus/50"
        />
        {total !== undefined && <span className="text-sm text-muted">{t(series ? 'catalog.countSeries' : book ? 'catalog.countBooks' : manga ? 'catalog.countManga' : 'catalog.count', { n: total })}</span>}
      </div>
      <CategoryFilterControl kind={book ? 'book' : manga ? 'manga' : 'title'} value={category} onChange={setCategory} />

      {catalog.isError && !catalog.data ? (
        <div className="flex flex-wrap items-center gap-3">
          <p role="alert" className="text-sm font-semibold text-status-drop">
            {errorMessage(t, catalog.error)}
          </p>
          <Button variant="ghost" className="px-3 py-1.5" onClick={() => void catalog.refetch()}>
            {t('splash.retry')}
          </Button>
        </div>
      ) : catalog.isPending ? (
        <p className="text-muted">{t('common.loading')}</p>
      ) : items.length === 0 ? (
        <p className="rounded-2xl border border-line bg-surface p-6 text-muted">{query ? t('search.nothing') : category !== 'all' ? t('catalog.categoryEmpty') : t(series ? 'catalog.emptySeries' : book ? 'catalog.emptyBooks' : manga ? 'catalog.emptyManga' : 'catalog.empty')}</p>
      ) : (
        <ul aria-label={t('catalog.title')} className="flex flex-col divide-y divide-line rounded-2xl border border-line bg-surface">
          {items.map((m) => (
            <li key={m.id} className="flex flex-wrap items-center gap-x-3 gap-y-1.5 px-4 py-2.5 sm:flex-nowrap">
              <Poster path={m.posterPath} title={m.title} size="xs" className="w-9 shrink-0 rounded-md" />
              <div className="min-w-0 flex-1">
                <Link to={`/${series ? 'series' : book ? 'books' : manga ? 'manga' : 'movies'}/${m.id}`} className="block truncate font-bold hover:underline">
                  {m.title}
                </Link>
                <div className="truncate text-xs text-muted">{meta(m).filter(Boolean).join(' · ')}</div>
                <div className="mt-1 empty:hidden">
                  <CategoryLabels categories={m.categories} inline />
                </div>
              </div>
              <Button
                variant="ghost"
                size="icon"
                className="shrink-0 sm:order-last"
                aria-label={t(book ? 'catalog.refreshNowBook' : manga ? 'catalog.refreshNowManga' : 'catalog.refreshNow')}
                title={t(book ? 'catalog.refreshNowBook' : manga ? 'catalog.refreshNowManga' : 'catalog.refreshNow')}
                disabled={refresh.isPending}
                aria-busy={refresh.isPending && refresh.variables === m.id}
                onClick={() => refresh.mutate(m.id, { onError: (e) => toast.show(refreshErrorMessage(t, e)) })}
              >
                <RefreshCw className={refresh.isPending && refresh.variables === m.id ? 'motion-safe:animate-spin' : undefined} aria-hidden />
              </Button>
              <div className="order-last flex basis-full flex-wrap items-center gap-x-3 text-xs text-muted sm:order-none sm:basis-auto sm:shrink-0 sm:flex-col sm:items-end sm:gap-x-0 sm:text-right">
                {series && <SeriesStateChip status={(m as CatalogSeriesItem).status} />}
                <div>{t('catalog.added', { date: date.format(new Date(m.addedAt)) })}</div>
                {m.refreshError ? (
                  <div className="font-semibold text-accent-text">⚠ {t('catalog.errorLine', { error: t(`catalog.refreshError.${m.refreshError.code}${source}` as 'catalog.refreshError.not_found'), date: date.format(new Date(m.refreshError.at)) })}</div>
                ) : (
                  <div>{t('catalog.refreshed', { date: date.format(new Date(m.refreshedAt)) })}</div>
                )}
                <div>{t('catalog.next', { when: nextText(m.nextRefreshAt) })}</div>
              </div>
            </li>
          ))}
        </ul>
      )}

      {catalog.hasNextPage && (
        <Button variant="ghost" className="self-center px-4 py-2" disabled={catalog.isFetchingNextPage} onClick={() => void catalog.fetchNextPage()}>
          {catalog.isFetchingNextPage ? t('common.loading') : t('catalog.more')}
        </Button>
      )}
    </>
  )
}
