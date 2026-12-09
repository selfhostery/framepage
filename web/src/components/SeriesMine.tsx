import { useEffect, useRef, useState } from 'react'
import { createPortal } from 'react-dom'
import { useTranslation } from 'react-i18next'
import { useIsMutating } from '@tanstack/react-query'
import { Check, Play, Trash2 } from 'lucide-react'
import { SERIES_STATUSES, imageUrl, useRemoveEntry, useRestoreEntry, type Entry, type Status } from '../api/catalog'
import { ApiError } from '../api/client'
import { useUpdateSeriesEntry, useWatch, type Series, type UpNext } from '../api/series'
import { seriesErrorMessage } from '../lib/errors'
import { formatRating } from '../lib/rating'
import { useAddSeriesEntry } from '../lib/entryEditing'
import { useToast } from '../lib/toast'
import { returnFocus } from '../lib/focusReturn'
import { useLocale } from '../lib/useLocale'
import { AddToListButton } from './AddToListButton'
import { ConfirmDialog } from './ConfirmDialog'
import { OnYourServer } from './ServerBits'
import { StarRating } from './StarRating'
import { StatusSelect } from './StatusSelect'
import { PlexProgress, PlexRating, WatchHistory } from './WatchBits'
import { Button } from './ui/Button'
import { FormError } from './ui/FormError'

/** "S2 E5" in the interface language. */
function useCode() {
  const { t } = useTranslation()
  return (n: { season: number; episode: number }) => t('series.code', { s: n.season, e: n.episode })
}

/** Marking the next episode, with a toast that offers to take it back. */
function useMarkNext(s: Series) {
  const { t } = useTranslation()
  const locale = useLocale()
  const watch = useWatch(s.id, locale)
  const toast = useToast()
  const code = useCode()
  return {
    pending: watch.isPending,
    error: watch.error,
    mark: (n: UpNext) => {
      const target = { kind: 'episode' as const, season: n.season, episode: n.episode }
      watch.mutate(
        { target, watched: true },
        {
          onSuccess: () =>
            toast.show(t('series.markNext', { code: code(n) }), { label: t('toast.undo'), onClick: () => watch.mutate({ target, watched: false }) }),
          // The phone's bar has no error line; the Mine card shows it as well.
          onError: (err) => toast.show(seriesErrorMessage(t, err)),
        },
      )
    },
  }
}

/** The progress bar: "4 of 19 episodes", with the share of the aired ones watched. */
function ProgressBar({ series: s }: { series: Series }) {
  const { t } = useTranslation()
  const p = s.progress
  if (p.aired === 0) return null
  const share = Math.round((p.watched / p.aired) * 100)
  return (
    <div className="flex flex-col gap-1.5">
      <div className="flex items-baseline justify-between text-sm">
        <span>{t('series.progress', { watched: p.watched, aired: p.aired })}</span>
        <span className="text-xs text-muted tabular-nums">{share}%</span>
      </div>
      <div role="progressbar" aria-label={t('series.progress', { watched: p.watched, aired: p.aired })} aria-valuemin={0} aria-valuemax={p.aired} aria-valuenow={p.watched} className="h-1.5 overflow-hidden rounded-full bg-raised">
        <div className="h-full rounded-full bg-status-watch transition-[width] motion-reduce:transition-none" style={{ width: `${share}%` }} />
      </div>
    </div>
  )
}

/** Up next with "Mark … watched", or "up to date" (with the next air date when TMDB knows one). */
function UpNextBlock({ series: s }: { series: Series }) {
  const { t } = useTranslation()
  const locale = useLocale()
  const code = useCode()
  const next = useMarkNext(s)
  const n = s.progress.upNext
  if (!n) {
    if (s.progress.watched === 0) return null
    return (
      <p className="rounded-xl bg-raised p-3 text-sm">
        <b>{t('series.upToDate')}</b>
        {s.nextAirDate && <> {t('series.nextAirs', { date: new Intl.DateTimeFormat(locale, { dateStyle: 'long' }).format(new Date(s.nextAirDate + 'T12:00:00')) })}</>}
      </p>
    )
  }
  const still = imageUrl(n.stillPath, 'w342')
  return (
    <div className="flex flex-col gap-2">
      <span className="text-xs font-bold tracking-wider text-muted uppercase">{t('series.upNext')}</span>
      <div className="grid grid-cols-[96px_1fr] items-center gap-3 rounded-xl bg-raised p-2.5">
        <div className="aspect-video overflow-hidden rounded-md bg-line">{still && <img src={still} alt="" className="size-full object-cover" />}</div>
        <div className="min-w-0">
          <div className="text-xs text-muted tabular-nums">{code(n)}</div>
          <div className="truncate text-sm font-semibold">{n.name ?? t('series.episode', { n: n.episode })}</div>
        </div>
      </div>
      <FormError>{next.error ? seriesErrorMessage(t, next.error) : null}</FormError>
      <Button disabled={next.pending} onClick={() => next.mark(n)}>
        <Check aria-hidden="true" strokeWidth={2.5} className="size-4.5" />
        {t('series.markWatched', { code: code(n) })}
      </Button>
    </div>
  )
}

/** "Mine" for a series: status, rating, progress, up next, the added date and removal; or "Add" when not in the list. */
export function SeriesMine({ series: s }: { series: Series }) {
  const { t } = useTranslation()
  const adding = useAddSeriesEntry(s)
  return (
    <section className="flex flex-col gap-4 rounded-2xl border border-line bg-surface p-5" aria-labelledby="series-mine">
      <h2 id="series-mine" className="text-fluid-lg font-bold">
        {t('movie.mine')}
      </h2>
      <OnYourServer servers={s.onServers} />
      {s.entry ? (
        <EntryEditor key={s.id} series={s} entry={s.entry} />
      ) : (
        <div className="flex flex-col items-start gap-3">
          <p className="text-sm text-muted">{t('series.notInList')}</p>
          <PlexRating rating={s.serverRating} />
          <div className="w-full empty:hidden">
            <PlexProgress progress={s.serverProgress} />
          </div>
          <div className="w-full empty:hidden">
            <WatchHistory watches={s.watches} series />
          </div>
          <FormError>{adding.error}</FormError>
          {adding.pending ? (
            <p role="status" className="text-sm font-semibold text-muted">
              {t('addToList.adding')}
            </p>
          ) : (
            <AddToListButton menuBelow statuses={SERIES_STATUSES} onAdd={adding.add} />
          )}
        </div>
      )}
      {(s.entry || s.progress.watched > 0) && <ProgressBar series={s} />}
      <UpNextBlock series={s} />
    </section>
  )
}

/** Status and rating of a series in my list, shared by the Mine card and the phone's bar. */
function useSeriesEditing(s: Series, entry: Entry, toastErrors = false) {
  const { t } = useTranslation()
  const locale = useLocale()
  const toast = useToast()
  const update = useUpdateSeriesEntry(s.id, locale)
  const saving = useIsMutating({ mutationKey: ['entry', s.id] }) > 0
  const [confirmPlanning, setConfirmPlanning] = useState(false)
  const patch = (p: { status?: Status; rating?: number | null }) =>
    update.mutate(
      { patch: p },
      {
        // Not in the list any more: the editor and its error line go away, so a toast says it.
        // The phone's bar has no error line at all.
        onError: (err) => {
          if (err instanceof ApiError && err.code === 'not_in_list') toast.show(seriesErrorMessage(t, err))
          else if (toastErrors) toast.show(seriesErrorMessage(t, err))
        },
      },
    )
  const changeStatus = (st: Status) => {
    if (st === 'planning' && entry.status !== 'planning' && entry.rating !== null) setConfirmPlanning(true)
    else patch({ status: st })
  }
  return { patch, changeStatus, saving, error: update.error, confirmPlanning, setConfirmPlanning }
}

function PlanningQuestion({ series: s, entry, editing }: { series: Series; entry: Entry; editing: ReturnType<typeof useSeriesEditing> }) {
  const { t } = useTranslation()
  const locale = useLocale()
  if (!editing.confirmPlanning || entry.rating === null) return null
  return (
    <ConfirmDialog
      title={t('movie.planningQuestion')}
      text={t('movie.planningExplain', { title: s.title, rating: formatRating(locale, entry.rating) })}
      confirmLabel={t('movie.planningConfirm')}
      onConfirm={() => {
        editing.setConfirmPlanning(false)
        editing.patch({ status: 'planning' })
      }}
      onCancel={() => editing.setConfirmPlanning(false)}
    />
  )
}

function EntryEditor({ series: s, entry }: { series: Series; entry: Entry }) {
  const { t } = useTranslation()
  const locale = useLocale()
  const editing = useSeriesEditing(s, entry)
  const remove = useRemoveEntry(s.id)
  const restore = useRestoreEntry(s.id)
  const toast = useToast()
  const failure = editing.error ?? remove.error ?? restore.error
  const undo = (removed: Entry) => {
    restore.mutateAsync(removed).catch((err: unknown) => {
      if (err instanceof ApiError && err.code === 'already_in_list') toast.show(t('toast.alreadyInList', { title: s.title }))
      else toast.show(t('toast.undoFailed', { title: s.title, reason: seriesErrorMessage(t, err) }), { label: t('toast.undo'), onClick: () => undo(removed) })
    })
  }
  const open = useRef(true)
  useEffect(() => {
    open.current = true
    return () => {
      open.current = false
    }
  }, [])
  return (
    <>
      <PlanningQuestion series={s} entry={entry} editing={editing} />
      <FormError>{failure ? seriesErrorMessage(t, failure) : null}</FormError>
      <div className="flex flex-col gap-2">
        <span id="mine-status" className="text-sm font-semibold">
          {t('movie.status')}
        </span>
        <StatusSelect value={entry.status} options={SERIES_STATUSES} labelId="mine-status" onChange={editing.changeStatus} />
      </div>
      <PlexProgress progress={s.serverProgress} />
      <div className="flex flex-col gap-2">
        <span id="mine-rating" className="text-sm font-semibold">
          {t('movie.myRating')}
        </span>
        {entry.status === 'planning' ? (
          <p className="text-sm text-muted">{t('movie.rateAfterWatching')}</p>
        ) : (
          <div className="flex flex-wrap items-center gap-x-3 gap-y-2">
            <StarRating value={entry.rating} labelId="mine-rating" saving={editing.saving} onChange={(v) => editing.patch({ rating: v })} />
            <PlexRating rating={s.serverRating} />
          </div>
        )}
        {entry.status === 'planning' && (
          <div className="empty:hidden">
            <PlexRating rating={s.serverRating} />
          </div>
        )}
      </div>
      <WatchHistory watches={s.watches} series />
      <div className="flex flex-col items-start gap-2 border-t border-line pt-4 text-[13px]">
        <span className="text-muted">{t('movie.addedOn', { date: new Intl.DateTimeFormat(locale, { dateStyle: 'long' }).format(new Date(entry.addedAt)) })}</span>
        <button
          type="button"
          disabled={remove.isPending}
          onClick={(e) => {
            // The button goes away with the entry: the focus moves to "Add to my list" in its place.
            // (not to the first control of the card: that may be the "On your server" link.)
            const card = e.currentTarget.closest('section')
            returnFocus(e.currentTarget, () => Array.from(card?.querySelectorAll('button') ?? []).find((b) => b.textContent === t('addToList.addToList')) ?? null)
            remove
              .mutateAsync()
              .then((removed) => toast.show(t('toast.removed', { title: s.title }), { label: t('toast.undo'), onClick: () => undo(removed) }))
              .catch((err: unknown) => {
                if (!open.current) toast.show(t('toast.removeFailed', { title: s.title, reason: seriesErrorMessage(t, err) }))
              })
          }}
          className="inline-flex min-h-8 items-center gap-1.5 font-semibold text-status-drop hover:underline [@media(pointer:coarse)]:min-h-11"
        >
          <Trash2 aria-hidden="true" strokeWidth={1.75} className="size-4" />
          {t('movie.remove')}
        </button>
      </div>
    </>
  )
}

/**
 * The series page's action bar on a phone: the status, the next episode's
 * tick and the trailer, fixed above the bottom navigation bar (like the movie's).
 */
export function SeriesBar({ series: s, onPlayTrailer }: { series: Series; onPlayTrailer: () => void }) {
  const { t } = useTranslation()
  const bar = useRef<HTMLDivElement>(null)
  const code = useCode()
  const next = useMarkNext(s)
  useEffect(() => {
    const el = bar.current
    if (!el) return
    const root = document.documentElement.style
    const place = () => root.setProperty('--toast-bottom', `${Math.ceil(window.innerHeight - el.getBoundingClientRect().top + 12)}px`)
    place()
    const watch = new ResizeObserver(place)
    watch.observe(el)
    window.addEventListener('resize', place)
    return () => {
      watch.disconnect()
      window.removeEventListener('resize', place)
      root.removeProperty('--toast-bottom')
    }
  }, [])
  const n = s.progress.upNext
  return createPortal(
    <div
      ref={bar}
      role="toolbar"
      aria-label={t('series.mySeries')}
      className="fixed inset-x-0 bottom-[calc(3.5rem+1px+env(safe-area-inset-bottom,0px))] z-30 flex items-center gap-2 border-t border-line bg-surface/95 px-4 py-2 backdrop-blur"
    >
      {s.entry ? <BarStatus series={s} entry={s.entry} /> : <BarAdd series={s} />}
      {n && s.entry && (
        <Button disabled={next.pending} onClick={() => next.mark(n)} className="min-h-11 shrink-0 gap-1.5">
          <Check aria-hidden="true" strokeWidth={2.5} className="size-4.5" />
          {t('series.markNext', { code: code(n) })}
        </Button>
      )}
      {s.trailer && (
        <Button variant="secondary" size="icon" aria-label={t('videos.trailerShort')} onClick={onPlayTrailer} className="min-h-11 shrink-0">
          <Play aria-hidden="true" fill="currentColor" strokeWidth={0} className="size-4.5" />
        </Button>
      )}
    </div>,
    document.body,
  )
}

function BarAdd({ series: s }: { series: Series }) {
  const { t } = useTranslation()
  const adding = useAddSeriesEntry(s)
  return (
    <div className="flex min-w-0 flex-1 flex-col gap-2">
      <FormError>{adding.error}</FormError>
      {/* The hint is for screen readers only: the bar has no room for it next to the button. */}
      <span className="sr-only">{t('series.notInListShort')}</span>
      {adding.pending ? (
        <span className="text-sm font-semibold text-muted">{t('addToList.adding')}</span>
      ) : (
        <AddToListButton statuses={SERIES_STATUSES} onAdd={adding.add} />
      )}
    </div>
  )
}

function BarStatus({ series: s, entry }: { series: Series; entry: Entry }) {
  const { t } = useTranslation()
  const editing = useSeriesEditing(s, entry, true)
  return (
    <>
      <PlanningQuestion series={s} entry={entry} editing={editing} />
      <span id="bar-status" className="sr-only">
        {t('movie.status')}
      </span>
      <div className="min-w-0 flex-1">
        <StatusSelect compact value={entry.status} options={SERIES_STATUSES} labelId="bar-status" onChange={editing.changeStatus} />
      </div>
    </>
  )
}
