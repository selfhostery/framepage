import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Dialog } from 'radix-ui'
import { Star, X } from 'lucide-react'
import { BOOK_STATUSES, type Book } from '../api/books'
import type { LibraryEntry } from '../api/catalog'
import { bookErrorMessage } from '../lib/errors'
import { useAddBookEntry, useEntryEditing } from '../lib/entryEditing'
import { formatRating } from '../lib/rating'
import { useLocale } from '../lib/useLocale'
import { AddToLibraryButton } from './AddToLibraryButton'
import { ConfirmDialog } from './ConfirmDialog'
import { ActionBar } from './MyMovieBar'
import { StarRating } from './StarRating'
import { StatusSelect } from './StatusSelect'
import { TypeOffBar } from './TypeOffAdd'
import { Button } from './ui/Button'
import { FormError } from './ui/FormError'

/**
 * The book page's action bar on a phone, as the movie's (MyMovieBar): a book in my
 * library has the status picker and "Rate", which opens a bottom sheet with the
 * stars; a book that is not has "Add to library". With books turned off it shows a
 * kept entry's status with "Turn books on", or offers to add, turning books on.
 */
export function MyBookBar({ book: b, typeOn = true }: { book: Book; typeOn?: boolean }) {
  const { t } = useTranslation()
  return (
    <ActionBar label={t('book.myBook')}>
      {!typeOn ? (
        <TypeOffBar title={{ id: b.id, type: 'book', title: b.title, hasEntry: !!b.entry }} entry={b.entry} />
      ) : b.entry ? (
        <EntryControls key={b.id} entry={b.entry} book={b} />
      ) : (
        <AddControls book={b} />
      )}
    </ActionBar>
  )
}

function AddControls({ book: b }: { book: Book }) {
  const { t } = useTranslation()
  const adding = useAddBookEntry(b)
  return (
    <div className="flex min-w-0 flex-1 flex-col gap-2">
      <FormError>{adding.error}</FormError>
      <span className="sr-only">{t('book.notInLibrary')}</span>
      {adding.pending ? (
        <span className="text-sm font-semibold text-muted">{t('addToLibrary.adding')}</span>
      ) : (
        <AddToLibraryButton type="book" statuses={BOOK_STATUSES} onAdd={adding.add} />
      )}
    </div>
  )
}

function EntryControls({ entry, book: b }: { entry: LibraryEntry; book: Book }) {
  const { t } = useTranslation()
  const locale = useLocale()
  const editing = useEntryEditing(entry, b, 'book')
  const [sheet, setSheet] = useState(false)
  return (
    <>
      {editing.confirmPlanning && entry.rating !== null && (
        <ConfirmDialog
          title={t('movie.planningQuestion')}
          text={t('book.planningExplain', { title: b.title, rating: formatRating(locale, entry.rating) })}
          confirmLabel={t('movie.planningConfirm')}
          onConfirm={() => {
            editing.setConfirmPlanning(false)
            editing.patch({ status: 'planning' })
          }}
          onCancel={() => editing.setConfirmPlanning(false)}
        />
      )}
      {!sheet && editing.error && (
        <div className="absolute inset-x-4 bottom-full mb-2">
          <FormError>{bookErrorMessage(t, editing.error)}</FormError>
        </div>
      )}
      <span id="bar-status" className="sr-only">
        {t('movie.status')}
      </span>
      <div className="min-w-0 flex-1">
        <StatusSelect compact type="book" value={entry.status} options={BOOK_STATUSES} labelId="bar-status" onChange={editing.changeStatus} />
      </div>
      <Dialog.Root open={sheet} onOpenChange={setSheet}>
        <Dialog.Trigger asChild>
          <Button variant="secondary" className="min-h-11 shrink-0 gap-1.5">
            <Star aria-hidden="true" strokeWidth={1.75} className="size-4.5 text-star" />
            {t('movie.rate')}
            {entry.rating !== null && (
              <span aria-hidden="true" className="tabular-nums">
                {formatRating(locale, entry.rating)}
              </span>
            )}
          </Button>
        </Dialog.Trigger>
        <Dialog.Portal>
          <Dialog.Overlay className="fixed inset-0 z-40 bg-bg/70 backdrop-blur-sm data-[state=open]:animate-in data-[state=open]:fade-in-0 motion-reduce:animate-none" />
          <Dialog.Content
            aria-describedby={undefined}
            className="fixed inset-x-0 bottom-0 z-50 flex flex-col gap-4 rounded-t-2xl border-t border-line bg-overlay px-5 pt-5 pb-[calc(1.25rem+env(safe-area-inset-bottom,0px))] shadow-2xl data-[state=open]:animate-in data-[state=open]:slide-in-from-bottom motion-reduce:animate-none"
          >
            <div className="flex items-center justify-between gap-3">
              <Dialog.Title className="text-fluid-lg font-bold">{t('movie.myRating')}</Dialog.Title>
              <Dialog.Close aria-label={t('movie.closeSheet')} className="grid size-11 place-items-center rounded-lg text-muted hover:bg-raised hover:text-text">
                <X strokeWidth={1.75} aria-hidden="true" className="size-5" />
              </Dialog.Close>
            </div>
            <span id="sheet-rating" className="sr-only">
              {t('movie.myRating')}
            </span>
            <FormError>{editing.error ? bookErrorMessage(t, editing.error) : null}</FormError>
            {entry.status === 'planning' ? (
              <p className="text-sm text-muted">{t('book.rateAfterReading')}</p>
            ) : (
              <StarRating value={entry.rating} labelId="sheet-rating" saving={editing.saving} onChange={(v) => editing.patch({ rating: v })} />
            )}
          </Dialog.Content>
        </Dialog.Portal>
      </Dialog.Root>
    </>
  )
}
