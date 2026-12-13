import { Button } from '../components/ui/Button'
import { useRef, useState, type KeyboardEvent } from 'react'
import { useTranslation } from 'react-i18next'
import { Link, useParams } from 'react-router'
import { isPublicId, useMovie, useMovieCredits, type CastCredit, type Maker } from '../api/catalog'
import { episodeCast, seasonLabel, useEpisodeCredits, useSeason, useSeasonCredits, useSeries, useSeriesCredits } from '../api/series'
import { episodePath } from '../lib/episodes'
import { ApiError } from '../api/client'
import { PersonRow } from '../components/PeopleBits'
import { FormError } from '../components/ui/FormError'
import { movieErrorMessage, seriesErrorMessage } from '../lib/errors'
import { castLine, departmentName, jobsText } from '../lib/jobs'
import { useLocale } from '../lib/useLocale'
import { useMediaQuery } from '../lib/useMediaQuery'

/** Below this width the cast and the crew are two tabs instead of two columns (the same as Tailwind's `md`, 768px, but a bit narrower). */
const NARROW = '(max-width: 719px)'

/**
 * /movies/:id/credits and /series/:id/credits — the whole cast and crew of a movie or of a
 * series (over all its seasons); the id is the title's public id.
 */
export function CreditsPage({ kind }: { kind: 'movie' | 'series' }) {
  const { t } = useTranslation()
  const locale = useLocale()
  const { id = '', number, episode } = useParams()
  // /series/:id/seasons/:number/credits: the people of one season; …/episodes/:episode/credits of one episode.
  const seasonNo = number === undefined ? null : /^\d+$/.test(number) ? Number(number) : -1
  const episodeNo = episode === undefined ? null : /^\d+$/.test(episode) ? Number(episode) : -1
  const valid = isPublicId(id) && (seasonNo === null || seasonNo >= 0) && (episodeNo === null || episodeNo >= 1)
  const series = kind === 'series'
  // Both hooks always run (the rules of hooks); the one of the other kind is never enabled.
  const movie = useMovie(valid && !series ? id : null, locale)
  const show = useSeries(valid && series ? id : null, locale)
  const title = series ? show : movie
  // The credits are read from the catalog only: the title's own request imports one it doesn't have yet.
  const movieCredits = useMovieCredits(valid && !series ? id : null, locale, movie.isSuccess)
  const seriesCredits = useSeriesCredits(valid && series ? id : null, locale, show.isSuccess)
  const season = useSeason(valid && series && seasonNo !== null ? id : null, seasonNo ?? 0, locale)
  const seasonCredits = useSeasonCredits(valid && series ? id : null, seasonNo ?? 0, locale, seasonNo !== null && episodeNo === null && show.isSuccess)
  const episodePeople = useEpisodeCredits(valid && series && episodeNo !== null && show.isSuccess ? id : null, seasonNo ?? 0, episodeNo ?? 0, locale)
  // An episode's actors: its guest stars, then the season's regular cast.
  const episodeCredits = { ...episodePeople, data: episodePeople.data ? { cast: episodeCast(episodePeople.data), departments: episodePeople.data.departments } : undefined }
  const credits = episodeNo !== null ? episodeCredits : seasonNo !== null ? seasonCredits : series ? seriesCredits : movieCredits
  const errorText = series ? seriesErrorMessage : movieErrorMessage
  const notFound = series ? 'series_not_found' : 'movie_not_found'

  if (!valid) return <FormError>{t(episodeNo !== null ? 'error.episode_not_found' : seasonNo !== null ? 'error.season_not_found' : series ? 'error.series_not_found' : 'error.movie_not_found')}</FormError>
  if (season.error instanceof ApiError && season.error.code === 'season_not_found') return <FormError>{t('error.season_not_found')}</FormError>
  if (episodePeople.error instanceof ApiError && episodePeople.error.code === 'episode_not_found') return <FormError>{t('error.episode_not_found')}</FormError>
  if (title.isError && !title.isFetching) {
    if (title.error instanceof ApiError && title.error.code === notFound) return <FormError>{t(series ? 'error.series_not_found' : 'error.movie_not_found')}</FormError>
    return <Problem message={errorText(t, title.error)} onRetry={() => void title.refetch()} />
  }
  if (credits.isError && !credits.isFetching) return <Problem message={errorText(t, credits.error)} onRetry={() => void credits.refetch()} />
  if (season.isError && !season.isFetching) return <Problem message={errorText(t, season.error)} onRetry={() => void season.refetch()} />
  if (!title.data || !credits.data || (seasonNo !== null && !season.data)) {
    return (
      <p role="status" className="text-muted">
        {t('credits.loading')}
      </p>
    )
  }

  const m = title.data
  const label = m.year ? `${m.title} (${m.year})` : m.title
  const heading =
    episodeNo !== null && seasonNo !== null ? `${m.title} · ${t('series.code', { s: seasonNo, e: episodeNo })}` : season.data ? `${m.title} · ${seasonLabel(t, season.data)}` : label
  const backTo =
    episodeNo !== null && seasonNo !== null ? episodePath(m.id, seasonNo, episodeNo) : seasonNo !== null ? `/series/${m.id}/seasons/${seasonNo}` : `/${series ? 'series' : 'movies'}/${m.id}`
  const empty = credits.data.cast.length === 0 && credits.data.departments.length === 0
  const emptyText = episodeNo !== null ? 'credits.emptyEpisode' : seasonNo !== null ? 'credits.emptySeason' : series ? 'credits.emptySeries' : 'credits.empty'

  return (
    <div className="flex flex-col gap-6">
      <Link to={backTo} className="self-start text-sm font-semibold text-accent-text hover:underline">
        {t('credits.back', { movie: heading })}
      </Link>
      <div>
        <h1 className="text-3xl font-extrabold tracking-tight text-balance">{t('credits.title')}</h1>
        <p className="text-muted">{heading}</p>
      </div>
      {empty ? <p className="text-muted">{t(emptyText)}</p> : <Lists credits={credits.data} />}
    </div>
  )
}

function Problem({ message, onRetry }: { message: string; onRetry: () => void }) {
  const { t } = useTranslation()
  return (
    <div className="flex flex-col items-start gap-3">
      <FormError>{message}</FormError>
      <Button onClick={onRetry}>
        {t('movie.retry')}
      </Button>
    </div>
  )
}

/** The full lists of a movie or a series (a series' actors also carry their episodes). */
type Credits = { cast: (CastCredit & { episodes?: number | null })[]; departments: { department: string; people: Maker[] }[] }

const crewCount = (c: Credits) => new Set(c.departments.flatMap((d) => d.people.map((p) => p.person.id))).size

function Lists({ credits }: { credits: Credits }) {
  const narrow = useMediaQuery(NARROW)
  return narrow ? <Tabs credits={credits} /> : <Columns credits={credits} />
}

function Columns({ credits }: { credits: Credits }) {
  const { t } = useTranslation()
  return (
    <div className="grid grid-cols-2 items-start gap-10">
      <section aria-labelledby="credits-cast">
        <h2 id="credits-cast" className="text-xl font-bold">
          {t('credits.cast')} <span className="text-sm font-medium text-muted">{credits.cast.length}</span>
        </h2>
        <CastList credits={credits} />
      </section>
      <section aria-labelledby="credits-crew">
        <h2 id="credits-crew" className="text-xl font-bold">
          {t('credits.crew')} <span className="text-sm font-medium text-muted">{crewCount(credits)}</span>
        </h2>
        <CrewList credits={credits} />
      </section>
    </div>
  )
}

function CastList({ credits }: { credits: Credits }) {
  const { t } = useTranslation()
  if (credits.cast.length === 0) return <p className="py-3 text-muted">{t('credits.noCast')}</p>
  return (
    <ul className="divide-y divide-line">
      {credits.cast.map((c, i) => (
        <li key={`${c.person.id}-${i}`}>
          <PersonRow person={c.person} line={castLine(t, c)} />
        </li>
      ))}
    </ul>
  )
}

function CrewList({ credits }: { credits: Credits }) {
  const { t } = useTranslation()
  if (credits.departments.length === 0) return <p className="py-3 text-muted">{t('credits.noCrew')}</p>
  return (
    <div className="flex flex-col">
      {credits.departments.map((d) => (
        <div key={d.department}>
          <h3 className="mt-4 mb-1 text-xs font-extrabold tracking-wider text-muted uppercase">{departmentName(t, d.department)}</h3>
          <ul className="divide-y divide-line">
            {d.people.map((p) => (
              <li key={p.person.id}>
                <PersonRow person={p.person} line={jobsText(t, p.jobs)} />
              </li>
            ))}
          </ul>
        </div>
      ))}
    </div>
  )
}

type Tab = 'cast' | 'crew'
const TABS: Tab[] = ['cast', 'crew']

/** The narrow layout: the two lists as tabs (arrows, Home and End move between them). */
function Tabs({ credits }: { credits: Credits }) {
  const { t } = useTranslation()
  const [tab, setTab] = useState<Tab>('cast')
  const refs = useRef<Record<Tab, HTMLButtonElement | null>>({ cast: null, crew: null })
  const counts = { cast: credits.cast.length, crew: crewCount(credits) }
  const names = { cast: t('credits.cast'), crew: t('credits.crew') }

  const onKeyDown = (e: KeyboardEvent) => {
    // From the tab that has the focus (it can differ from the selected one after a click elsewhere).
    const focused = TABS.findIndex((k) => refs.current[k] === document.activeElement)
    const at = focused >= 0 ? focused : TABS.indexOf(tab)
    const to = e.key === 'ArrowRight' ? TABS[(at + 1) % TABS.length] : e.key === 'ArrowLeft' ? TABS[(at + TABS.length - 1) % TABS.length] : e.key === 'Home' ? TABS[0] : e.key === 'End' ? TABS[TABS.length - 1] : undefined
    if (!to) return
    e.preventDefault()
    setTab(to)
    refs.current[to]?.focus()
  }

  return (
    <div className="flex flex-col gap-4">
      <div role="tablist" aria-label={t('credits.lists')} onKeyDown={onKeyDown} className="flex gap-2">
        {TABS.map((k) => (
          <button
            key={k}
            ref={(el) => {
              refs.current[k] = el
            }}
            type="button"
            role="tab"
            id={`credits-tab-${k}`}
            aria-selected={tab === k}
            aria-controls={`credits-panel-${k}`}
            tabIndex={tab === k ? 0 : -1}
            onClick={() => setTab(k)}
            className={`min-h-10 rounded-full border px-4 py-1.5 text-sm font-bold ${tab === k ? 'border-primary bg-primary text-primary-fg' : 'border-line text-muted hover:text-text'}`}
          >
            {names[k]} <span className="font-medium opacity-80">{counts[k]}</span>
          </button>
        ))}
      </div>
      <div role="tabpanel" id={`credits-panel-${tab}`} aria-labelledby={`credits-tab-${tab}`} tabIndex={0}>
        {tab === 'cast' ? <CastList credits={credits} /> : <CrewList credits={credits} />}
      </div>
    </div>
  )
}
