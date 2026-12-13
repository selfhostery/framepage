import { useEffect, useRef } from 'react'
import { useTranslation } from 'react-i18next'
import { Link, useParams } from 'react-router'
import { Check, ChevronLeft, ChevronRight } from 'lucide-react'
import { imageUrl, isPublicId } from '../api/catalog'
import { ApiError } from '../api/client'
import { seasonLabel, useEpisodeCredits, useSeason, useSeries, useWatch, type Episode, type EpisodeCredits as EpisodePeopleData, type Season, type Series, type WatchTarget } from '../api/series'
import { hasLibraryType, useAccount } from '../api/auth'
import { personPath } from '../api/people'
import { EpisodeCredits } from '../components/TitleCredits'
import { TypeOffMine } from '../components/TypeOffAdd'
import { PlexProgress } from '../components/WatchBits'
import { Button } from '../components/ui/Button'
import { FormError } from '../components/ui/FormError'
import { adjacentSeason, episodePath, useEpisodeText } from '../lib/episodes'
import { seriesErrorMessage } from '../lib/errors'
import { longDay } from '../lib/format'
import { useOfferWatched, useOfferWatching } from '../lib/markNext'
import { useLocale } from '../lib/useLocale'

/** /series/:id/seasons/:n/episodes/:e — one episode: its still and texts, the user's mark, its people, and the way to the episodes around it. */
export function EpisodePage() {
  const { t } = useTranslation()
  const locale = useLocale()
  const { id = '', number = '', episode = '' } = useParams()
  const n = /^\d+$/.test(number) ? Number(number) : -1
  const en = /^\d+$/.test(episode) ? Number(episode) : -1
  const valid = isPublicId(id) && n >= 0
  const series = useSeries(valid ? id : null, locale)
  const season = useSeason(valid ? id : null, n, locale)

  if (!valid) return <FormError>{t('error.season_not_found')}</FormError>
  const err = series.error ?? season.error
  if (err) {
    if (err instanceof ApiError && (err.code === 'series_not_found' || err.code === 'season_not_found')) return <FormError>{t(`error.${err.code}`)}</FormError>
    return <FormError>{seriesErrorMessage(t, err)}</FormError>
  }
  // Another season's episodes kept on screen while this one loads are not this episode's.
  if (!series.data || !season.data || season.data.number !== n || season.data.series.id !== series.data.id) {
    return (
      <p role="status" className="py-10 text-center text-muted">
        {t('series.loading')}
      </p>
    )
  }
  const e = season.data.episodes.find((x) => x.number === en)
  if (!e) return <FormError>{t('error.episode_not_found')}</FormError>
  return <EpisodeView key={`${series.data.id}/${n}/${en}`} series={series.data} season={season.data} episode={e} />
}

function EpisodeView({ series: s, season, episode: e }: { series: Series; season: Season; episode: Episode }) {
  const { t } = useTranslation()
  const locale = useLocale()
  const x = useEpisodeText(season.number, e)
  const credits = useEpisodeCredits(s.id, season.number, e.number, locale)
  const still = imageUrl(e.stillPath, 'w780')
  const seasonName = seasonLabel(t, season)
  return (
    <div className="flex flex-col gap-6">
      <nav aria-label={t('episode.breadcrumbs')} className="flex flex-wrap items-center gap-x-1 text-sm text-muted">
        <Link to={`/series/${s.id}`} className="inline-flex min-h-11 items-center hover:text-text">
          {s.title}
        </Link>
        <ChevronRight aria-hidden="true" strokeWidth={1.75} className="size-4" />
        <Link to={`/series/${s.id}/seasons/${season.number}`} className="inline-flex min-h-11 items-center hover:text-text">
          {seasonName}
        </Link>
      </nav>

      <div className="grid items-start gap-5 min-[840px]:grid-cols-[minmax(0,3fr)_minmax(0,2fr)] min-[840px]:gap-8">
        <div className={'aspect-video overflow-hidden rounded-2xl bg-line'}>{still && <img src={still} alt="" className="size-full object-cover" />}</div>
        <div className="flex min-w-0 flex-col gap-3">
          <p className="text-sm font-semibold text-muted tabular-nums">
            <span>{season.number === 0 ? t('episode.codeSpecials', { e: e.number }) : t('episode.code', { s: season.number, e: e.number })}</span>
            {x.kind && <span className="ml-2 text-[11px] font-bold tracking-wide text-accent-text uppercase">{x.kind}</span>}
          </p>
          <h1 className="text-fluid-xl font-extrabold tracking-tight text-balance">
            {x.name}
            <span className="sr-only">
              {' '}
              · {s.title} · {seasonName}
            </span>
          </h1>
          <p className="flex flex-wrap gap-x-3.5 gap-y-1 text-sm text-muted tabular-nums">
            <span>{x.when}</span>
            {e.runtime && <span>{t('series.minutes', { n: e.runtime })}</span>}
            {e.voteAverage !== null && e.voteAverage > 0 && <span>TMDB {e.voteAverage.toFixed(1)}</span>}
          </p>
          {credits.data && <Makers credits={credits.data} />}
        </div>
      </div>

      <div className="grid items-start gap-6 min-[1024px]:grid-cols-[260px_minmax(0,1fr)] min-[1024px]:gap-10">
        <EpisodeMine series={s} season={season} episode={e} />
        <div className="flex min-w-0 flex-col gap-8">
          {e.overview && <p className="max-w-prose">{e.overview}</p>}
          <People seriesId={s.id} season={season.number} episode={e.number} credits={credits} />
        </div>
      </div>

      <Neighbours series={s} season={season} episode={e} />
    </div>
  )
}

/**
 * Cast & crew of the episode, or a line while its people load, or the error with Retry. Retry takes the focus
 * with it: to the loading line, then to the section's selected tab (or to Retry again when it fails again).
 */
function People({ seriesId, season, episode, credits }: { seriesId: string; season: number; episode: number; credits: ReturnType<typeof useEpisodeCredits> }) {
  const { t } = useTranslation()
  const box = useRef<HTMLDivElement>(null)
  // Set by Retry until its answer has come: only then does the focus move with it.
  const retrying = useRef(false)
  const state = credits.data ? 'data' : credits.isError && !credits.isFetching ? 'error' : 'loading'
  useEffect(() => {
    if (!retrying.current || !box.current) return
    const target = box.current.querySelector<HTMLElement>(state === 'data' ? '[role="tab"][aria-selected="true"], a, button' : state === 'error' ? 'button' : '[role="status"]')
    target?.focus()
    if (state !== 'loading') retrying.current = false
  }, [state])
  return (
    <div ref={box}>
      {credits.data ? (
        <EpisodeCredits seriesId={seriesId} season={season} episode={episode} credits={credits.data} />
      ) : state === 'error' ? (
        <div className="flex flex-wrap items-center gap-3 text-sm">
          <span role="alert" className="text-status-drop">
            {seriesErrorMessage(t, credits.error)}
          </span>
          <button
            type="button"
            onClick={() => {
              retrying.current = true
              void credits.refetch()
            }}
            className="font-bold text-accent-text hover:underline"
          >
            {t('movie.retry')}
          </button>
        </div>
      ) : (
        <p role="status" tabIndex={-1} className="text-sm text-muted outline-none">
          {t('episode.peopleLoading')}
        </p>
      )}
    </div>
  )
}

/** Mine for an episode: the tick, Watched up to here, when it was watched, and its play in Plex. */
function EpisodeMine({ series: s, season, episode: e }: { series: Series; season: Season; episode: Episode }) {
  const { t } = useTranslation()
  const locale = useLocale()
  const watch = useWatch(s.id, locale)
  const offer = useOfferWatched(s.id, s.title)
  const offerWatching = useOfferWatching(s.id, s.title)
  const x = useEpisodeText(season.number, e)
  // Series turned off (Settings → Library): no tick; the kept entry with a button that turns series on, or an offer to add the series.
  const typeOn = hasLibraryType(useAccount(), 'series')
  if (!typeOn) return <TypeOffMine title={{ id: s.id, type: 'series', title: s.title, hasEntry: !!s.entry }} entry={s.entry} />
  // Not aired yet: nothing to mark (its date is under its name), so no Mine unless Plex has a play of it.
  if (!x.aired && !e.serverProgress) return null
  const watched = e.watchedAt !== null
  const mark = (target: WatchTarget, on: boolean) => {
    // A promise, so the offer comes also when the user has left the page meanwhile; a failure shows in the error line.
    watch
      .mutateAsync({ target, watched: on })
      .then((res) => (on ? offer(res) : offerWatching(res)))
      .catch(() => {})
  }
  return (
    <section aria-labelledby="episode-mine" className="flex flex-col items-start gap-3 rounded-2xl border border-line bg-surface p-5">
      <h2 id="episode-mine" className="text-fluid-lg font-bold">
        {t('movie.mine')}
      </h2>
      {x.aired && (
        <>
          <Button
            variant={watched ? 'secondary' : 'primary'}
            aria-pressed={watched}
            disabled={watch.isPending}
            className="self-stretch"
            onClick={() => mark({ kind: 'episode', season: season.number, episode: e.number }, !watched)}
          >
            <Check aria-hidden="true" strokeWidth={2.5} className="size-4.5" />
            {watched ? t('series.tick', { code: x.code }) : t('series.markWatched', { code: x.code })}
          </Button>
          {e.watchedAt && <p className="text-sm text-muted">{t('series.watchedOn', { date: longDay(locale, e.watchedAt) })}</p>}
          {season.number > 0 && (
            <Button variant="ghost" disabled={watch.isPending} onClick={() => mark({ kind: 'upTo', season: season.number, episode: e.number }, true)}>
              {t('series.watchedUpTo')}
            </Button>
          )}
        </>
      )}
      <PlexProgress progress={e.serverProgress} />
      <FormError>{watch.error ? seriesErrorMessage(t, watch.error) : null}</FormError>
    </section>
  )
}

const WRITING = ['Writer', 'Teleplay', 'Screenplay']

/** Who directed and wrote the episode, each a link to the person; nothing when none is known. */
function Makers({ credits }: { credits: EpisodePeopleData }) {
  const { t } = useTranslation()
  const lines: { key: 'directedBy' | 'writtenBy' | 'storyBy'; jobs: string[] }[] = [
    { key: 'directedBy', jobs: ['Director'] },
    { key: 'writtenBy', jobs: WRITING },
    { key: 'storyBy', jobs: ['Story'] },
  ]
  const rows = lines.map((l) => ({ key: l.key, people: credits.makers.filter((m) => m.jobs.some((j) => l.jobs.includes(j))).map((m) => m.person) })).filter((r) => r.people.length > 0)
  if (rows.length === 0) return null
  return (
    <dl className="flex flex-col gap-1 text-sm">
      {rows.map((r) => (
        <div key={r.key}>
          <dt className="inline text-muted">{t(`episode.${r.key}`)}</dt>{' '}
          <dd className="inline">
            {r.people.map((p, i) => (
              <span key={p.id}>
                {i > 0 && ', '}
                <Link to={personPath(p)} className="font-bold hover:underline">
                  {p.name}
                </Link>
              </span>
            ))}
          </dd>
        </div>
      ))}
    </dl>
  )
}

interface Neighbour {
  season: number
  episode: Episode
}

/**
 * The previous and the next episode: inside the season, and past its first or last episode into the nearest
 * regular season (whose episodes are asked for only then). Specials keep to themselves.
 */
function Neighbours({ series: s, season, episode: e }: { series: Series; season: Season; episode: Episode }) {
  const { t } = useTranslation()
  const locale = useLocale()
  const at = season.episodes.findIndex((x) => x.number === e.number)
  const first = at === 0
  const last = at === season.episodes.length - 1
  const prevNo = first ? adjacentSeason(s.seasons, season.number, -1) : null
  const nextNo = last ? adjacentSeason(s.seasons, season.number, 1) : null
  const prevSeason = useSeason(prevNo !== null ? s.id : null, prevNo ?? 0, locale)
  const nextSeason = useSeason(nextNo !== null ? s.id : null, nextNo ?? 0, locale)
  const from = (q: typeof prevSeason, no: number | null, pick: (eps: Episode[]) => Episode | undefined): Neighbour | null => {
    if (no === null || q.data?.number !== no || q.data.series.id !== s.id) return null
    const ep = pick(q.data.episodes)
    return ep ? { season: no, episode: ep } : null
  }
  const prev: Neighbour | null = !first ? { season: season.number, episode: season.episodes[at - 1]! } : from(prevSeason, prevNo, (eps) => eps[eps.length - 1])
  const next: Neighbour | null = !last ? { season: season.number, episode: season.episodes[at + 1]! } : from(nextSeason, nextNo, (eps) => eps[0])
  if (!prev && !next) return null
  return (
    <nav aria-label={t('episode.around')} className="grid grid-cols-2 gap-3 border-t border-line pt-5">
      {prev ? <NeighbourLink seriesId={s.id} to={prev} dir="prev" /> : <span />}
      {next && <NeighbourLink seriesId={s.id} to={next} dir="next" />}
    </nav>
  )
}

function NeighbourLink({ seriesId, to, dir }: { seriesId: string; to: Neighbour; dir: 'prev' | 'next' }) {
  const { t } = useTranslation()
  const x = useEpisodeText(to.season, to.episode)
  const label = dir === 'prev' ? t('episode.previous') : t('episode.next')
  return (
    <Link
      to={episodePath(seriesId, to.season, to.episode.number)}
      rel={dir}
      aria-label={`${label}: ${x.code} ${x.name}`}
      className={`flex min-h-11 min-w-0 flex-col gap-0.5 rounded-xl p-2 hover:bg-raised ${dir === 'next' ? 'col-start-2 items-end text-right' : 'items-start'}`}
    >
      <span className="inline-flex items-center gap-1 text-xs font-semibold text-muted tabular-nums">
        {dir === 'prev' && <ChevronLeft aria-hidden="true" strokeWidth={1.75} className="size-4" />}
        {label} · {x.code}
        {dir === 'next' && <ChevronRight aria-hidden="true" strokeWidth={1.75} className="size-4" />}
      </span>
      <span className="max-w-full truncate font-semibold">{x.name}</span>
    </Link>
  )
}
