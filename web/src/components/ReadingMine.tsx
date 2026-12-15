import { useEffect, useRef } from 'react'
import { useTranslation } from 'react-i18next'
import { Trash2 } from 'lucide-react'
import { BOOK_STATUSES } from '../api/books'
import { useRemoveEntry, useRestoreEntry, type LibraryEntry, type MovieSummary } from '../api/catalog'
import { ApiError } from '../api/client'
import { readErrorMessage } from '../lib/errors'
import { useAddReadEntry, useEntryEditing } from '../lib/entryEditing'
import { returnFocus } from '../lib/focusReturn'
import { formatRating } from '../lib/rating'
import { useToast } from '../lib/toast'
import { useLocale } from '../lib/useLocale'
import { AddToLibraryButton } from './AddToLibraryButton'
import { ConfirmDialog } from './ConfirmDialog'
import { StarRating } from './StarRating'
import { StatusSelect } from './StatusSelect'
import { FormError } from './ui/FormError'

/** A title that is read: the part of a book or a manga that Mine and the phone bar need. */
export type ReadTitle = Pick<MovieSummary, 'id' | 'title' | 'entry'>

/** The two types that are read; their pages and texts are alike ("book.…" and "manga.…"). */
export type ReadType = 'book' | 'manga'

/** "Mine": the card in the book's or manga's rail — status, rating, added date and removal; or "Add" when not in the library. */
export function ReadingMine({ title: b, type }: { title: ReadTitle; type: ReadType }) {
  const { t } = useTranslation()
  const adding = useAddReadEntry(b, type)
  return (
    <section className="flex flex-col gap-4 rounded-2xl border border-line bg-surface p-5" aria-labelledby="reading-mine">
      <h2 id="reading-mine" className="text-fluid-lg font-bold">
        {t('movie.mine')}
      </h2>
      {b.entry ? (
        <EntryEditor key={b.id} entry={b.entry} title={b} type={type} />
      ) : (
        <div className="flex flex-col items-start gap-3">
          <p className="text-sm text-muted">{t(`${type}.notInLibrary`)}</p>
          <FormError>{adding.error}</FormError>
          {adding.pending ? (
            <p role="status" className="text-sm font-semibold text-muted">
              {t('addToLibrary.adding')}
            </p>
          ) : (
            <AddToLibraryButton menuBelow type={type} statuses={BOOK_STATUSES} onAdd={adding.add} />
          )}
        </div>
      )}
    </section>
  )
}

function EntryEditor({ entry, title: b, type }: { entry: LibraryEntry; title: ReadTitle; type: ReadType }) {
  const { t } = useTranslation()
  const locale = useLocale()
  const editing = useEntryEditing(entry, b, type)
  const remove = useRemoveEntry(b.id)
  const restore = useRestoreEntry(b.id)
  const toast = useToast()
  const failure = editing.error ?? remove.error ?? restore.error
  // The restore runs from the toast, after this editor is gone: a failure is shown in a new toast that keeps "Undo".
  const undo = (removed: LibraryEntry) => {
    restore.mutateAsync(removed).catch((err: unknown) => {
      if (err instanceof ApiError && err.code === 'already_in_library') toast.show(t('toast.alreadyInLibrary', { title: b.title }))
      else toast.show(t('toast.undoFailed', { title: b.title, reason: readErrorMessage(t, type, err) }), { label: t('toast.undo'), onClick: () => undo(removed) })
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
      {editing.confirmPlanning && entry.rating !== null && (
        <ConfirmDialog
          title={t('movie.planningQuestion')}
          text={t(`${type}.planningExplain`, { title: b.title, rating: formatRating(locale, entry.rating) })}
          confirmLabel={t('movie.planningConfirm')}
          onConfirm={() => {
            editing.setConfirmPlanning(false)
            editing.patch({ status: 'planning' })
          }}
          onCancel={() => editing.setConfirmPlanning(false)}
        />
      )}
      <FormError>{failure ? readErrorMessage(t, type, failure) : null}</FormError>
      <div className="flex flex-col gap-2">
        <span id="mine-status" className="text-sm font-semibold">
          {t('movie.status')}
        </span>
        <StatusSelect type={type} value={entry.status} options={BOOK_STATUSES} labelId="mine-status" onChange={editing.changeStatus} />
      </div>

      <div className="flex flex-col gap-2">
        <span id="mine-rating" className="text-sm font-semibold">
          {t('movie.myRating')}
        </span>
        {entry.status === 'planning' ? (
          <p className="text-sm text-muted">{t(`${type}.rateAfterReading`)}</p>
        ) : (
          <StarRating value={entry.rating} labelId="mine-rating" saving={editing.saving} onChange={(v) => editing.patch({ rating: v })} />
        )}
      </div>

      <div className="flex flex-col items-start gap-2 border-t border-line pt-4 text-[13px]">
        <span className="text-muted">
          {t('movie.addedOn', { date: new Intl.DateTimeFormat(locale, { dateStyle: 'long' }).format(new Date(entry.addedAt)) })}
        </span>
        <button
          type="button"
          disabled={remove.isPending}
          onClick={(e) => {
            // The button goes away with the entry: the focus moves to "Add to library" in its place.
            const card = e.currentTarget.closest('section')
            returnFocus(e.currentTarget, () => Array.from(card?.querySelectorAll('button') ?? []).find((x) => x.textContent === t('addToLibrary.addToLibrary')) ?? null)
            remove
              .mutateAsync()
              .then((removed) => toast.show(t('toast.removed', { title: b.title }), { label: t('toast.undo'), onClick: () => undo(removed) }))
              .catch((err: unknown) => {
                if (!open.current) toast.show(t('toast.removeFailed', { title: b.title, reason: readErrorMessage(t, type, err) }))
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
