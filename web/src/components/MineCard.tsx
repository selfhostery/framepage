import { useEffect, useRef } from 'react'
import { useTranslation } from 'react-i18next'
import { Trash2 } from 'lucide-react'
import { MOVIE_STATUSES, useRemoveEntry, useRestoreEntry, type Entry, type Movie } from '../api/catalog'
import { ApiError } from '../api/client'
import { movieErrorMessage } from '../lib/errors'
import { useAddMovie, useEntryEditing } from '../lib/entryEditing'
import { formatRating } from '../lib/rating'
import { useToast } from '../lib/toast'
import { returnFocus } from '../lib/focusReturn'
import { useLocale } from '../lib/useLocale'
import { AddToListButton } from './AddToListButton'
import { ConfirmDialog } from './ConfirmDialog'
import { OnYourServer } from './ServerBits'
import { StarRating } from './StarRating'
import { StatusSelect } from './StatusSelect'
import { PlexProgress, PlexRating, WatchHistory } from './WatchBits'
import { FormError } from './ui/FormError'

/** The "Planning moves a rated movie back" question, shared by the Mine card and the phone's action bar. */
export function PlanningConfirm({ movie: m, entry, onConfirm, onCancel }: { movie: Movie; entry: Entry; onConfirm: () => void; onCancel: () => void }) {
  const { t } = useTranslation()
  const locale = useLocale()
  if (entry.rating === null) return null
  return (
    <ConfirmDialog
      title={t('movie.planningQuestion')}
      text={t('movie.planningExplain', { title: m.title, rating: formatRating(locale, entry.rating) })}
      confirmLabel={t('movie.planningConfirm')}
      onConfirm={onConfirm}
      onCancel={onCancel}
    />
  )
}

/** "Mine": the card in the movie page's rail — status, rating, added date and removal; or "Add" when not in the list. */
export function MineCard({ movie: m }: { movie: Movie }) {
  const { t } = useTranslation()
  const adding = useAddMovie(m)
  const entry = m.entry

  return (
    <section className="flex flex-col gap-4 rounded-2xl border border-line bg-surface p-5" aria-labelledby="movie-mine">
      <h2 id="movie-mine" className="text-fluid-lg font-bold">
        {t('movie.mine')}
      </h2>
      <OnYourServer servers={m.onServers} />
      {entry ? (
        <EntryEditor key={m.id} entry={entry} movie={m} />
      ) : (
        <div className="flex flex-col items-start gap-3">
          <p className="text-sm text-muted">{t('movie.notInList')}</p>
          <PlexRating rating={m.serverRating} />
          <div className="w-full empty:hidden">
            <PlexProgress progress={m.serverProgress} />
          </div>
          <div className="w-full empty:hidden">
            <WatchHistory watches={m.watches} />
          </div>
          <FormError>{adding.error}</FormError>
          {adding.pending ? (
            <p role="status" className="text-sm font-semibold text-muted">
              {t('addToList.adding')}
            </p>
          ) : (
            <AddToListButton menuBelow onAdd={adding.add} />
          )}
        </div>
      )}
    </section>
  )
}

function EntryEditor({ entry, movie: m }: { entry: Entry; movie: Movie }) {
  const { t } = useTranslation()
  const locale = useLocale()
  const editing = useEntryEditing(entry, m)
  const remove = useRemoveEntry(m.id)
  const restore = useRestoreEntry(m.id)
  const toast = useToast()
  const failure = editing.error ?? remove.error ?? restore.error
  // The restore runs from the toast, after this editor is gone: a failure is shown in
  // a new toast that keeps "Undo", so it can be tried again.
  // If the movie is already in the list again, Undo has nothing to do: say so, without offering it again.
  const undo = (removed: Entry) => {
    restore.mutateAsync(removed).catch((err: unknown) => {
      if (err instanceof ApiError && err.code === 'already_in_list') toast.show(t('toast.alreadyInList', { title: m.title }))
      else toast.show(t('toast.undoFailed', { title: m.title, reason: movieErrorMessage(t, err) }), { label: t('toast.undo'), onClick: () => undo(removed) })
    })
  }
  // While the page is open a failed removal shows in the line above; after the user left, only a toast can tell.
  const open = useRef(true)
  useEffect(() => {
    open.current = true
    return () => {
      open.current = false
    }
  }, [])

  return (
    <>
      {editing.confirmPlanning && (
        <PlanningConfirm
          movie={m}
          entry={entry}
          onConfirm={() => {
            editing.setConfirmPlanning(false)
            editing.patch({ status: 'planning' })
          }}
          onCancel={() => editing.setConfirmPlanning(false)}
        />
      )}
      <FormError>{failure ? movieErrorMessage(t, failure) : null}</FormError>
      <div className="flex flex-col gap-2">
        <span id="mine-status" className="text-sm font-semibold">
          {t('movie.status')}
        </span>
        <StatusSelect value={entry.status} options={MOVIE_STATUSES} labelId="mine-status" onChange={editing.changeStatus} />
      </div>
      <PlexProgress progress={m.serverProgress} />

      <div className="flex flex-col gap-2">
        <span id="mine-rating" className="text-sm font-semibold">
          {t('movie.myRating')}
        </span>
        {entry.status === 'planning' ? (
          <p className="text-sm text-muted">{t('movie.rateAfterWatching')}</p>
        ) : (
          <div className="flex flex-wrap items-center gap-x-3 gap-y-2">
            <StarRating value={entry.rating} labelId="mine-rating" saving={editing.saving} onChange={(v) => editing.patch({ rating: v })} />
            <PlexRating rating={m.serverRating} />
          </div>
        )}
        {entry.status === 'planning' && (
          <div className="empty:hidden">
            <PlexRating rating={m.serverRating} />
          </div>
        )}
      </div>
      <WatchHistory watches={m.watches} />

      <div className="flex flex-col items-start gap-2 border-t border-line pt-4 text-[13px]">
        <span className="text-muted">
          {t('movie.addedOn', { date: new Intl.DateTimeFormat(locale, { dateStyle: 'long' }).format(new Date(entry.addedAt)) })}
        </span>
        <button
          type="button"
          disabled={remove.isPending}
          onClick={(e) => {
            // The button goes away with the entry: the focus moves to "Add to my list" in its place.
            // (not to the first control of the card: that may be the "On your server" link.)
            const card = e.currentTarget.closest('section')
            returnFocus(e.currentTarget, () => Array.from(card?.querySelectorAll('button') ?? []).find((b) => b.textContent === t('addToList.addToList')) ?? null)
            // mutateAsync, not per-call callbacks: those don't run once the user has left the page,
            // and the Undo toast must appear anyway (a failure is shown by remove.error while the page is open).
            remove
              .mutateAsync()
              .then((removed) => toast.show(t('toast.removed', { title: m.title }), { label: t('toast.undo'), onClick: () => undo(removed) }))
              .catch((err: unknown) => {
                if (!open.current) toast.show(t('toast.removeFailed', { title: m.title, reason: movieErrorMessage(t, err) }))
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
