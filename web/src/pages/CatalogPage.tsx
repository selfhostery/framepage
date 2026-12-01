import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'
import { useAdminCatalog, useCatalogTotals } from '../api/admin-catalog'
import { Poster } from '../components/Poster'
import { Button } from '../components/ui/Button'
import { errorMessage } from '../lib/errors'
import { useDebounced } from '../lib/useDebounced'
import { useLocale } from '../lib/useLocale'
import { PeopleTab } from './CatalogPeopleTab'

/** Administrator only: everything in the shared catalog, and how it fills up. Two tabs, movies and people, at /catalog and /catalog/people. */
export function CatalogPage({ tab }: { tab: 'movies' | 'people' }) {
  const { t, i18n } = useTranslation()
  const totals = useCatalogTotals()
  const number = new Intl.NumberFormat(i18n.resolvedLanguage)
  const tabClass = (on: boolean) =>
    `inline-flex min-h-10 items-center gap-2 rounded-full border px-4 py-1.5 font-bold ${on ? 'border-primary bg-primary text-primary-fg' : 'border-line text-muted hover:text-text'}`

  return (
    <div className="mx-auto flex max-w-3xl flex-col gap-6">
      <h1 className="text-3xl font-extrabold tracking-tight">{t('catalog.title')}</h1>

      <section className="flex flex-col gap-2 rounded-2xl border border-line bg-surface p-6 text-sm leading-relaxed" aria-labelledby="catalog-how">
        <h2 id="catalog-how" className="text-base font-bold">
          {t('catalog.howTitle')}
        </h2>
        <p>{t('catalog.how1')}</p>
        <p>{t('catalog.how2')}</p>
        <p>{t('catalog.howPeople')}</p>
        <p className="text-muted">
          {t('catalog.how3')}{' '}
          <Link to="/server" className="font-semibold text-accent-text hover:underline">
            {t('catalog.keyLink')}
          </Link>
        </p>
      </section>

      <nav aria-label={t('catalog.tabs')} className="flex flex-wrap gap-2">
        <Link to="/catalog" aria-current={tab === 'movies' ? 'page' : undefined} className={tabClass(tab === 'movies')}>
          {t('catalog.tabMovies')}
          {totals.movies !== undefined && <span className="font-semibold tabular-nums opacity-80">{number.format(totals.movies)}</span>}
        </Link>
        <Link to="/catalog/people" aria-current={tab === 'people' ? 'page' : undefined} className={tabClass(tab === 'people')}>
          {t('catalog.tabPeople')}
          {totals.people !== undefined && <span className="font-semibold tabular-nums opacity-80">{number.format(totals.people)}</span>}
        </Link>
      </nav>

      {tab === 'movies' ? <MoviesTab /> : <PeopleTab />}
    </div>
  )
}

function MoviesTab() {
  const { t, i18n } = useTranslation()
  const locale = useLocale()
  const [q, setQ] = useState('')
  const query = useDebounced(q.trim(), 250)
  const catalog = useAdminCatalog(query, locale)
  const items = catalog.data?.pages.flatMap((p) => p.items) ?? []
  const total = catalog.data?.pages[0]?.total
  const date = new Intl.DateTimeFormat(i18n.resolvedLanguage, { dateStyle: 'medium' })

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
          className="min-h-11 w-full max-w-md flex-1 rounded-xl border border-line bg-surface px-3 py-2 text-[15px] outline-none focus:border-amber focus:ring-3 focus:ring-amber/25"
        />
        {total !== undefined && <span className="text-sm text-muted">{t('catalog.count', { n: total })}</span>}
      </div>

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
        <p className="rounded-2xl border border-line bg-surface p-6 text-muted">{query ? t('search.nothing') : t('catalog.empty')}</p>
      ) : (
        <ul aria-label={t('catalog.title')} className="flex flex-col divide-y divide-line rounded-2xl border border-line bg-surface">
          {items.map((m) => (
            <li key={m.id} className="flex items-center gap-3 px-4 py-2.5">
              <Poster path={m.posterPath} title={m.title} size="xs" className="w-9 shrink-0 rounded-md" />
              <div className="min-w-0 flex-1">
                <Link to={`/movies/${m.id}`} className="block truncate font-bold hover:underline">
                  {m.title}
                </Link>
                <div className="truncate text-xs text-muted">
                  {[m.originalTitle !== m.title ? m.originalTitle : null, m.year].filter(Boolean).join(' · ')}
                </div>
              </div>
              <div className="shrink-0 text-right text-xs text-muted">
                <div>{t('catalog.added', { date: date.format(new Date(m.addedAt)) })}</div>
                <div>{t('catalog.refreshed', { date: date.format(new Date(m.refreshedAt)) })}</div>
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
