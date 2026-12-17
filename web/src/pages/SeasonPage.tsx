import { useRef } from 'react'
import { useTranslation } from 'react-i18next'
import { Link, useNavigate, useParams } from 'react-router'
import { DropdownMenu } from 'radix-ui'
import { Check, ChevronLeft, MoreVertical } from 'lucide-react'
import { imageUrl, isPublicId } from '../api/catalog'
import { ApiError } from '../api/client'
import { browseOrder, hasAired, seasonLabel, useSeason, useSeries, useWatch, type Episode, type Season, type Series, type WatchTarget } from '../api/series'
import { hasLibraryType, useAccount } from '../api/auth'
import { SeasonCredits } from '../components/TitleCredits'
import { TypeOffMine } from '../components/TypeOffAdd'
import { Poster } from '../components/Poster'
import { Button } from '../components/ui/Button'
import { ShortPlexProgress } from '../components/WatchBits'
import { FormError } from '../components/ui/FormError'
import { cn } from '@/lib/utils'
import { episodePath, useEpisodeText } from '../lib/episodes'
import { seriesErrorMessage } from '../lib/errors'
import { useOfferWatched, useOfferWatching } from '../lib/markNext'
import { returnFocus } from '../lib/focusReturn'
import { useLocale } from '../lib/useLocale'

/** /series/:id/seasons/:n — a season's episodes with the user's ticks. */
export function SeasonPage() {
  const { t } = useTranslation()
  const locale = useLocale()
  const { id = '', number = '' } = useParams()
  const n = /^\d+$/.test(number) ? Number(number) : -1
  const valid = isPublicId(id) && n >= 0
  const series = useSeries(valid ? id : null, locale)
  const season = useSeason(valid ? id : null, n, locale)

  if (!valid) return <FormError>{t('error.season_not_found')}</FormError>
  const err = series.error ?? season.error
  if (err) {
    if (err instanceof ApiError && (err.code === 'series_not_found' || err.code === 'season_not_found')) return <FormError>{t(`error.${err.code}`)}</FormError>
    return <FormError>{seriesErrorMessage(t, err)}</FormError>
  }
  if (!series.data || !season.data) {
    return (
      <p role="status" className="py-10 text-center text-muted">
        {t('series.loading')}
      </p>
    )
  }
  // The previous season stays on screen while the next one loads: no actions on it then
  // (they would change the old season), and a new view per season.
  const stale = season.isPlaceholderData || season.data.number !== n || season.data.series.id !== series.data.id
  return <SeasonView key={`${series.data.id}/${season.data.number}`} series={series.data} season={season.data} stale={stale} />
}

function SeasonView({ series: s, season, stale }: { series: Series; season: Season; stale: boolean }) {
  const { t } = useTranslation()
  const locale = useLocale()
  const watch = useWatch(s.id, locale)
  const offer = useOfferWatched(s.id, s.title)
  const offerWatching = useOfferWatching(s.id, s.title)
  // Series turned off (Settings → Library): the episodes without their ticks, and the kept entry with a button that turns series on, or an offer to add the series.
  const typeOn = hasLibraryType(useAccount(), 'series')
  const aired = season.episodes.filter((e) => hasAired(e.airDate))
  const allWatched = aired.length > 0 && aired.every((e) => e.watchedAt)
  const name = seasonLabel(t, season)
  const toAir = season.episodes.length - aired.length
  const mark = (target: WatchTarget, watched: boolean) => {
    // A promise, so the offer comes also when the user has left the page meanwhile; a failure shows in the error line.
    if (!stale)
      watch
        .mutateAsync({ target, watched })
        .then((res) => (watched ? offer(res) : offerWatching(res)))
        .catch(() => {})
  }

  return (
    <div className="flex flex-col gap-5">
      <Link to={`/series/${s.id}`} className="inline-flex min-h-11 items-center gap-1 self-start text-sm text-muted hover:text-text">
        <ChevronLeft aria-hidden="true" strokeWidth={1.75} className="size-4.5" />
        {s.title}
      </Link>
      <div className="grid grid-cols-[92px_minmax(0,1fr)] items-end gap-4 min-[600px]:grid-cols-[132px_minmax(0,1fr)] min-[600px]:gap-6">
        <Poster path={season.posterPath ?? s.posterPath} title={name} size="sm" />
        <div className="flex min-w-0 flex-col gap-2">
          <h1 className="text-fluid-xl font-extrabold tracking-tight text-balance">
            {name}
            <span className="sr-only"> · {s.title}</span>
          </h1>
          <p className="text-sm text-muted tabular-nums">
            {[season.airDate?.slice(0, 4), t('series.episodesCount', { count: season.episodes.length }), toAir > 0 ? t('series.stillToAir', { count: toAir }) : null]
              .filter(Boolean)
              .join(' · ')}
          </p>
          {season.episodes.length > 0 && (
            <div className="flex max-w-90 flex-col gap-1.5">
              <span className="text-sm">{t('series.seasonProgress', { watched: season.watchedCount, total: season.episodes.length })}</span>
              <div className="h-1.5 overflow-hidden rounded-full bg-raised" aria-hidden="true">
                <div className="h-full rounded-full bg-status-watch" style={{ width: `${(season.watchedCount / season.episodes.length) * 100}%` }} />
              </div>
            </div>
          )}
          {typeOn && aired.length > 0 && (
            <Button
              variant={allWatched ? 'secondary' : 'primary'}
              disabled={watch.isPending || stale}
              // A long label (German) wraps instead of widening the page on a phone.
              className="mt-1 max-w-full self-start whitespace-normal text-left"
              onClick={() => mark({ kind: 'season', season: season.number }, !allWatched)}
            >
              <Check aria-hidden="true" strokeWidth={2.5} className="size-4.5" />
              {allWatched ? t('series.unmarkSeason') : t('series.markSeason')}
            </Button>
          )}
        </div>
      </div>

      <nav aria-label={t('series.seasons')} className="-mx-1 flex gap-1 overflow-x-auto overflow-y-hidden border-b border-line px-1">
        {browseOrder(s.seasons).map((se) => (
          <Link
            key={se.number}
            to={`/series/${s.id}/seasons/${se.number}`}
            aria-current={se.number === season.number ? 'page' : undefined}
            className={cn(
              'relative inline-flex min-h-11 shrink-0 items-center px-3.5 focus-visible:-outline-offset-2 text-sm font-semibold whitespace-nowrap',
              se.number === season.number ? 'text-text after:absolute after:inset-x-2.5 after:-bottom-px after:h-[3px] after:rounded-t after:bg-amber' : 'text-muted hover:text-text',
            )}
          >
            {seasonLabel(t, se)}
          </Link>
        ))}
      </nav>

      {!typeOn && <TypeOffMine title={{ id: s.id, type: 'series', title: s.title, hasEntry: !!s.entry }} entry={s.entry} heading={false} />}
      <FormError>{watch.error ? seriesErrorMessage(t, watch.error) : null}</FormError>
      {season.overview && <p className="max-w-prose text-sm text-muted">{season.overview}</p>}
      {season.episodes.length === 0 ? (
        <p className="rounded-2xl border border-dashed border-line p-8 text-center text-muted">{t('series.noEpisodes')}</p>
      ) : (
        <ol aria-label={name} className={cn('flex flex-col', stale && 'opacity-60')}>
          {season.episodes.map((e) => (
            <EpisodeRow key={e.number} season={season} episode={e} busy={watch.isPending || stale} onMark={typeOn ? mark : undefined} />
          ))}
        </ol>
      )}
      <SeasonCredits season={season} />
    </div>
  )
}

type Mark = (target: WatchTarget, watched: boolean) => void

/** An episode in the season's list: its still and texts lead to its page. Without onMark (series turned off) the row has no tick and no menu. */
function EpisodeRow({ season, episode: e, busy, onMark }: { season: Season; episode: Episode; busy: boolean; onMark?: Mark }) {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const x = useEpisodeText(season.number, e)
  const still = imageUrl(e.stillPath, 'w342')
  const watched = e.watchedAt !== null
  const more = useRef<HTMLButtonElement>(null)
  const path = episodePath(season.series.id, season.number, e.number)
  return (
    <li className="grid grid-cols-[112px_minmax(0,1fr)_auto] items-start gap-3 border-t border-line py-3.5 first:border-t-0 min-[600px]:grid-cols-[176px_minmax(0,1fr)_auto] min-[600px]:gap-4.5">
      {/* The still is a second way to the same page: left out of the keyboard's and the screen reader's way. */}
      <Link to={path} tabIndex={-1} aria-hidden="true" className={cn('aspect-video overflow-hidden rounded-lg bg-line', !x.aired && 'opacity-55')}>
        {still && <img src={still} alt="" loading="lazy" className="size-full object-cover" />}
      </Link>
      <Link to={path} className="flex min-w-0 flex-col items-start text-left">
        <span className="text-xs font-semibold text-muted tabular-nums">
          {t('series.episode', { n: e.number })}
          {x.kind && <span className="ml-2 text-[10.5px] font-bold tracking-wide text-accent-text uppercase">{x.kind}</span>}
        </span>
        <span className={cn('mt-0.5 font-semibold leading-snug', !x.aired && 'opacity-60')}>{x.name}</span>
        <span className="mt-1 text-xs text-muted tabular-nums">{[x.when, e.runtime ? t('series.minutes', { n: e.runtime }) : null].filter(Boolean).join(' · ')}</span>
        {e.overview && <span className="mt-1.5 line-clamp-2 hidden max-w-prose text-[13px] text-muted min-[600px]:block">{e.overview}</span>}
        <ShortPlexProgress progress={e.serverProgress} />
      </Link>
      {onMark && (
        <div className="flex flex-col items-center gap-0.5">
          <button
            type="button"
            aria-pressed={watched}
            aria-label={t('series.tick', { code: x.code })}
            disabled={!x.aired || busy}
            onClick={() => onMark({ kind: 'episode', season: season.number, episode: e.number }, !watched)}
            className={cn(
              'grid size-11 place-items-center rounded-full border-2 transition-colors motion-reduce:transition-none',
              watched ? 'border-status-done bg-status-done text-brand' : 'border-line text-muted hover:border-status-watch hover:text-status-watch',
              !x.aired && 'border-dashed opacity-45',
            )}
          >
            <Check aria-hidden="true" strokeWidth={2.5} className="size-5" />
          </button>
          {x.aired && season.number > 0 && (
            <DropdownMenu.Root>
              <DropdownMenu.Trigger asChild disabled={busy}>
                <button ref={more} type="button" aria-label={t('series.moreFor', { code: x.code })} className="grid h-9 w-11 place-items-center rounded-lg text-muted hover:bg-raised">
                  <MoreVertical aria-hidden="true" strokeWidth={1.75} className="size-4.5" />
                </button>
              </DropdownMenu.Trigger>
              <DropdownMenu.Portal>
                <DropdownMenu.Content
                  align="end"
                  sideOffset={4}
                  // "Watched up to here" disables the button while it is saved, so Radix can't give the focus back to it.
                  onCloseAutoFocus={(ev) => {
                    ev.preventDefault()
                    returnFocus(more.current)
                  }}
                  className="z-50 min-w-52 rounded-xl border border-line bg-overlay p-1.5 text-text shadow-xl"
                >
                  <DropdownMenu.Item onSelect={() => void navigate(path)} className="flex min-h-10 cursor-pointer items-center rounded-lg px-2.5 text-sm outline-none data-highlighted:bg-raised data-highlighted:ring-2 data-highlighted:ring-focus data-highlighted:ring-inset">
                    {t('series.episodeDetails')}
                  </DropdownMenu.Item>
                  <DropdownMenu.Item
                    onSelect={() => onMark({ kind: 'upTo', season: season.number, episode: e.number }, true)}
                    className="flex min-h-10 cursor-pointer items-center rounded-lg px-2.5 text-sm outline-none data-highlighted:bg-raised data-highlighted:ring-2 data-highlighted:ring-focus data-highlighted:ring-inset"
                  >
                    {t('series.watchedUpTo')}
                  </DropdownMenu.Item>
                </DropdownMenu.Content>
              </DropdownMenu.Portal>
            </DropdownMenu.Root>
          )}
        </div>
      )}
    </li>
  )
}
