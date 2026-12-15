import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'
import { useAdminPeople } from '../api/admin-catalog'
import { personPath } from '../api/people'
import { PersonPhoto } from '../components/PeopleBits'
import { Button } from '../components/ui/Button'
import { errorMessage } from '../lib/errors'
import { knownForName } from '../lib/jobs'
import { useDebounced } from '../lib/useDebounced'
import { useLocale } from '../lib/useLocale'

/** The "People" tab of the administrator's catalog: everyone in the shared people catalog, newest first. */
export function PeopleTab() {
  const { t, i18n } = useTranslation()
  const locale = useLocale()
  const [q, setQ] = useState('')
  const query = useDebounced(q.trim(), 250)
  const people = useAdminPeople(query, locale)
  const items = people.data?.pages.flatMap((p) => p.people) ?? []
  const first = people.data?.pages[0]
  const date = new Intl.DateTimeFormat(i18n.resolvedLanguage, { dateStyle: 'medium' })
  const number = new Intl.NumberFormat(i18n.resolvedLanguage)

  return (
    <section aria-label={t('catalog.peopleList')} className="flex flex-col gap-4">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <input
          type="search"
          aria-label={t('catalog.searchPeople')}
          placeholder={t('catalog.searchPeoplePlaceholder')}
          autoComplete="off"
          value={q}
          onChange={(e) => setQ(e.target.value)}
          className="min-h-11 w-full max-w-md flex-1 rounded-xl border border-line bg-surface px-3 py-2 text-[15px] outline-none focus:border-focus focus:ring-3 focus:ring-focus/50"
        />
        {first && (
          <span className="text-sm text-muted">
            {t('catalog.peopleSummary', { count: first.total, n: number.format(first.total), loaded: number.format(first.pagesLoaded) })}
          </span>
        )}
      </div>

      {people.isError && !people.data ? (
        <div className="flex flex-wrap items-center gap-3">
          <p role="alert" className="text-sm font-semibold text-status-drop">
            {errorMessage(t, people.error)}
          </p>
          <Button variant="ghost" className="px-3 py-1.5" onClick={() => void people.refetch()}>
            {t('splash.retry')}
          </Button>
        </div>
      ) : people.isPending ? (
        <p className="text-muted">{t('common.loading')}</p>
      ) : items.length === 0 ? (
        <p className="rounded-2xl border border-line bg-surface p-6 text-muted">{query ? t('catalog.peopleNobody') : t('catalog.peopleEmpty')}</p>
      ) : (
        <ul aria-label={t('catalog.peopleList')} className="flex flex-col divide-y divide-line overflow-hidden rounded-2xl border border-line bg-surface">
          {items.map((p) => (
            <li key={p.id}>
              <Link
                to={personPath(p)}
                className="group grid grid-cols-[2.75rem_1fr] items-center gap-x-3.5 gap-y-1 px-4 py-2.5 hover:bg-line/40 sm:grid-cols-[2.75rem_1fr_auto]"
              >
                <PersonPhoto person={p} round className="w-11" />
                <div className="min-w-0">
                  <div className="truncate font-bold group-hover:underline">{p.name}</div>
                  <div className="truncate text-xs text-muted">
                    {[p.originalName, p.knownFor ? knownForName(t, p.knownFor, p.movies === 0 && p.manga === 0 && p.books > 0, p.movies === 0 && p.books === 0 && p.manga > 0) : null].filter(Boolean).join(' · ')}
                  </div>
                </div>
                <div className="col-start-2 flex flex-col gap-0.5 text-xs text-muted tabular-nums sm:col-start-auto sm:items-end sm:text-right">
                  <span>{t('catalog.personMovies', { count: p.movies })}</span>
                  {p.books > 0 && <span>{t('catalog.personBooks', { count: p.books })}</span>}
                  {p.manga > 0 && <span>{t('catalog.personManga', { count: p.manga })}</span>}
                  <span
                    className={`w-fit rounded-full px-2.5 py-px font-bold ${p.pageLoaded ? 'bg-status-done/12 text-status-done' : 'ring-1 ring-line ring-inset'}`}
                  >
                    {p.pageLoaded ? t('catalog.pageLoaded') : p.movies === 0 && p.books === 0 && p.manga > 0 ? t('catalog.fromManga') : p.movies === 0 && p.books > 0 ? t('catalog.fromBooks') : t('catalog.fromCredits')}
                  </span>
                  <span>{t('catalog.added', { date: date.format(new Date(p.addedAt)) })}</span>
                </div>
              </Link>
            </li>
          ))}
        </ul>
      )}

      {people.hasNextPage && (
        <Button variant="ghost" className="self-center px-4 py-2" disabled={people.isFetchingNextPage} onClick={() => void people.fetchNextPage()}>
          {people.isFetchingNextPage ? t('common.loading') : t('catalog.more')}
        </Button>
      )}

      <p className="text-sm text-muted">{t('catalog.peopleNote')}</p>
    </section>
  )
}
