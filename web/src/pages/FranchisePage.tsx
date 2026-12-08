import { useTranslation } from 'react-i18next'
import { Link, useParams } from 'react-router'
import { imageUrl, isMovieId } from '../api/catalog'
import { ApiError } from '../api/client'
import { useFranchise, type Franchise, type FranchisePart } from '../api/franchises'
import { Poster } from '../components/Poster'
import { StatusChip } from '../components/StatusChip'
import { FormError } from '../components/ui/FormError'
import { errorMessage } from '../lib/errors'
import { useLocale } from '../lib/useLocale'

/** /franchises/:id — a franchise with all its movies and the user's statuses on them; the id is the franchise's public id (the same shape as a movie's). */
export function FranchisePage() {
  const { t } = useTranslation()
  const locale = useLocale()
  const { id = '' } = useParams()
  const valid = isMovieId(id)
  const franchise = useFranchise(valid ? id : null, locale)

  if (!valid) return <FormError>{t('error.franchise_not_found')}</FormError>
  if (franchise.isError && !franchise.isFetching) {
    if (franchise.error instanceof ApiError && franchise.error.code === 'franchise_not_found') return <FormError>{t('error.franchise_not_found')}</FormError>
    return (
      <div className="flex flex-col items-start gap-3">
        <FormError>{errorMessage(t, franchise.error)}</FormError>
        <button type="button" onClick={() => void franchise.refetch()} className="rounded-xl bg-primary px-4 py-2.5 text-sm font-bold text-primary-fg hover:opacity-90">
          {t('movie.retry')}
        </button>
      </div>
    )
  }
  if (!franchise.isSuccess) {
    return (
      <div className="flex flex-col gap-4">
        <p role="status" className="text-2xl font-extrabold tracking-tight">
          {t('franchise.loading')}
        </p>
        <div aria-hidden="true" className="h-4 w-1/2 animate-pulse rounded bg-line motion-reduce:animate-none" />
        <div aria-hidden="true" className="h-4 w-1/3 animate-pulse rounded bg-line motion-reduce:animate-none" />
      </div>
    )
  }
  return <FranchiseView f={franchise.data} />
}

/** "2014–2026", one year when they are the same, null when no movie has a year. */
function yearRange(parts: FranchisePart[]): string | null {
  const years = parts.map((p) => p.year).filter((y): y is number => y !== null)
  if (years.length === 0) return null
  const first = Math.min(...years)
  const last = Math.max(...years)
  return first === last ? String(first) : `${first}–${last}`
}

function FranchiseView({ f }: { f: Franchise }) {
  const { t } = useTranslation()
  const years = yearRange(f.parts)
  const meta = [
    t('franchise.movies', { count: f.counts.parts }),
    years,
    f.counts.inList > 0 ? t('franchise.myList', { inList: f.counts.inList, completed: f.counts.completed }) : null,
  ]
    .filter(Boolean)
    .join(' · ')

  return (
    <div className="flex flex-col gap-6">
      <section className="relative overflow-hidden rounded-3xl bg-brand text-white [--focus:var(--amber)]" aria-labelledby="franchise-title">
        {f.backdropPath && <img src={imageUrl(f.backdropPath, 'w1280') ?? ''} alt="" className="absolute inset-0 size-full object-cover" />}
        <div className="absolute inset-0 bg-gradient-to-r from-black/90 via-black/75 to-black/40" />
        <div className="relative flex flex-col gap-3 p-6 sm:p-8">
          <p className="text-xs font-bold tracking-wider text-white/75 uppercase">{t('franchise.label')}</p>
          <h1 id="franchise-title" className="text-3xl font-extrabold tracking-tight text-balance sm:text-4xl">
            {f.name}
          </h1>
          <p className="text-white/80" data-testid="franchise-meta">
            {meta}
          </p>
          {f.overview && <p className="max-w-prose leading-relaxed text-white/90">{f.overview}</p>}
        </div>
      </section>

      <ul aria-label={t('franchise.partsLabel')} className="divide-y divide-line">
        {f.parts.map((p) => (
          <li key={p.id}>
            <Part part={p} />
          </li>
        ))}
      </ul>
    </div>
  )
}

function Part({ part: p }: { part: FranchisePart }) {
  const { t } = useTranslation()
  return (
    <Link to={`/movies/${p.id}`} className="group grid grid-cols-[52px_1fr] items-center gap-x-4 gap-y-1 rounded-lg py-3 sm:grid-cols-[52px_1fr_auto]">
      <Poster path={p.posterPath} title={p.title} size="xs" className="w-[52px] rounded-md" />
      <span className="flex min-w-0 flex-col">
        <span className="font-bold group-hover:underline">
          {p.title} <span className="font-medium text-muted tabular-nums">({p.year ?? t('franchise.noYear')})</span>
        </span>
        {p.originalTitle !== p.title && <span className="text-[13px] leading-snug text-muted">{p.originalTitle}</span>}
      </span>
      <span className="col-start-2 justify-self-start sm:col-start-auto">
        {p.entry ? <StatusChip status={p.entry.status} /> : <span className="text-[13px] text-muted">{t('franchise.notOnList')}</span>}
      </span>
    </Link>
  )
}
