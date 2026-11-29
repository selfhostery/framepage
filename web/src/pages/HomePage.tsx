import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'
import { useMyList } from '../api/catalog'
import { Poster } from '../components/Poster'
import { StatusChip } from '../components/StatusChip'
import { errorMessage } from '../lib/errors'
import { formatRating } from '../lib/rating'
import { useLocale } from '../lib/useLocale'

/** "My list": everything the user added, newest first. Filters and sorting come later. */
export function HomePage() {
  const { t } = useTranslation()
  const locale = useLocale()
  const list = useMyList(locale)
  const items = list.data?.items ?? []

  return (
    <div className="flex flex-col gap-6">
      <div className="flex items-baseline gap-3">
        <h1 className="text-3xl font-extrabold tracking-tight">{t('list.title')}</h1>
        {items.length > 0 && <span className="text-muted">{t('list.count', { n: items.length })}</span>}
      </div>
      {list.isError ? (
        <p role="alert" className="text-status-drop">
          {errorMessage(t, list.error)}
        </p>
      ) : list.isPending ? (
        <p className="text-muted">{t('common.loading')}</p>
      ) : items.length === 0 ? (
        <div className="flex flex-col items-center gap-2 rounded-2xl border border-line bg-surface px-4 py-16 text-center">
          <h2 className="text-lg font-bold">{t('list.emptyTitle')}</h2>
          <p className="max-w-prose text-muted">{t('list.emptyText')}</p>
        </div>
      ) : (
        <ul aria-label={t('list.title')} className="grid grid-cols-[repeat(auto-fill,minmax(150px,1fr))] gap-5">
          {items.map((m) => (
            <li key={m.titleId}>
              <Link to={`/movies/${m.tmdbId}`} className="group flex w-full flex-col gap-2 text-left">
                <Poster path={m.posterPath} title={m.title} className="transition group-hover:ring-3 group-hover:ring-amber/60" />
                <span className="line-clamp-2 font-bold leading-snug">{m.title}</span>
                <span className="flex flex-wrap items-center gap-2 text-sm text-muted">
                  {m.year}
                  <StatusChip status={m.status} />
                  {m.rating !== null && (
                    <span className="font-semibold text-text">
                      <span className="text-star">★</span> {formatRating(locale, m.rating)}
                    </span>
                  )}
                </span>
              </Link>
            </li>
          ))}
        </ul>
      )}
    </div>
  )
}
