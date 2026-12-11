import { useId, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { ChevronDown, History } from 'lucide-react'
import type { ServerProgress, ServerRating, Watches } from '../api/catalog'
import { clockTime, longDay } from '../lib/format'
import { formatRating } from '../lib/rating'
import { useLocale } from '../lib/useLocale'
import { cn } from '../lib/utils'

// What the user did on their media server (Plex), shown in a title's Mine card
// beside their own data and never mixed into it (docs/media-servers.md).

/** "Plex ★ 8": the user's own rating in Plex, beside their rating here. Nothing when there is none. */
export function PlexRating({ rating }: { rating: ServerRating | null }) {
  const { t } = useTranslation()
  const locale = useLocale()
  if (!rating) return null
  const value = formatRating(locale, rating.value)
  const when = rating.ratedAt ? t('watch.plexRatingWhen', { server: rating.server, date: longDay(locale, rating.ratedAt) }) : undefined
  return (
    <span title={when} className="inline-flex min-h-7 items-center gap-1 rounded-full border border-line px-2.5 py-0.5 text-[13px] font-bold whitespace-nowrap">
      <span aria-hidden="true">
        Plex <span className="text-accent-text">★</span> <span className="tabular-nums">{value}</span>
      </span>
      <span className="sr-only">{t('watch.plexRating', { value, server: rating.server })}</span>
    </span>
  )
}

/** How far a play in progress got in Plex: a line and a bar. Nothing when nothing is in progress. */
export function PlexProgress({ progress: p }: { progress: ServerProgress | null }) {
  const { t } = useTranslation()
  if (!p) return null
  const long = p.duration >= 3600
  const text =
    p.episode !== null && p.season !== null
      ? t('watch.progressEpisode', { code: t('series.code', { s: p.season, e: p.episode }), percent: p.percent })
      : t(p.rewatch ? 'watch.rewatching' : 'watch.progress', { percent: p.percent, position: clockTime(p.position, long), duration: clockTime(p.duration, long) })
  return (
    <div className="flex flex-col gap-1.5">
      <span className="text-sm tabular-nums">{text}</span>
      <ProgressLine percent={p.percent} />
    </div>
  )
}

function ProgressLine({ percent, className }: { percent: number; className?: string }) {
  const { t } = useTranslation()
  return (
    <span
      role="progressbar"
      aria-label={t('watch.progressLabel')}
      aria-valuemin={0}
      aria-valuemax={100}
      aria-valuenow={percent}
      className={cn('block h-1.5 overflow-hidden rounded-full bg-raised', className)}
    >
      <span className="block h-full rounded-full bg-status-watch" style={{ width: `${percent}%` }} />
    </span>
  )
}

/** A short progress in Plex: an episode's in a season's list (inside the episode's button, so only phrasing content), a movie's on Home. */
export function ShortPlexProgress({ progress: p }: { progress: ServerProgress | null }) {
  const { t } = useTranslation()
  if (!p) return null
  return (
    <span className="mt-1.5 flex w-full max-w-60 flex-col gap-1">
      <span className="text-xs text-muted tabular-nums">{t('watch.episodeProgress', { percent: p.percent })}</span>
      <ProgressLine percent={p.percent} className="h-1" />
    </span>
  )
}

/**
 * The history line: "Watched 12 March 2025 on Example Home · 3 times" (for a
 * series, its last episode and the plays); it unfolds the plays. Nothing when
 * there are none.
 */
export function WatchHistory({ watches: w, series = false }: { watches: Watches; series?: boolean }) {
  const { t } = useTranslation()
  const locale = useLocale()
  const [open, setOpen] = useState(false)
  const listId = useId()
  if (w.count === 0 || !w.lastAt || w.lastServer === null) return null
  const where = { date: longDay(locale, w.lastAt), server: w.lastServer }
  const line = series
    ? `${t('watch.lastEpisodeOn', where)} · ${t('watch.plays', { count: w.count })}`
    : t('watch.watchedOn', where) + (w.count > 1 ? ` · ${t('watch.times', { count: w.count })}` : '')
  const earlier = w.count - w.plays.length
  return (
    <div className="flex flex-col gap-1.5 text-[13px]">
      <button
        type="button"
        aria-expanded={open}
        aria-controls={listId}
        onClick={() => setOpen(!open)}
        className="-mx-1 flex min-h-8 cursor-pointer items-start gap-2 rounded-lg px-1 py-1 text-left transition-colors duration-150 hover:bg-text/10 active:bg-text/20 motion-reduce:transition-none [@media(pointer:coarse)]:min-h-11"
      >
        <History aria-hidden="true" strokeWidth={1.75} className="mt-px size-4 shrink-0 text-muted" />
        <span className="min-w-0 flex-1">{line}</span>
        <ChevronDown aria-hidden="true" strokeWidth={2} className={cn('mt-px size-4 shrink-0 text-muted transition-transform motion-reduce:transition-none', open && 'rotate-180')} />
      </button>
      {open && (
        <ol id={listId} aria-label={t('watch.history')} className="flex flex-col gap-0.5 pl-7 text-muted">
          {w.plays.map((p, i) => {
            const date = longDay(locale, p.at)
            return (
              <li key={`${p.at}-${i}`}>
                {p.season !== null && p.episode !== null
                  ? t('watch.episodePlay', { date, code: t('series.code', { s: p.season, e: p.episode }), server: p.server })
                  : t('watch.play', { date, server: p.server })}
              </li>
            )
          })}
          {earlier > 0 && <li>{t('watch.earlier', { count: earlier })}</li>}
        </ol>
      )}
    </div>
  )
}
