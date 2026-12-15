import { useState, type ReactNode } from 'react'
import { useEffect, useRef } from 'react'
import { createPortal } from 'react-dom'
import { useTranslation } from 'react-i18next'
import { Dialog } from 'radix-ui'
import { Play, Star, X } from 'lucide-react'
import { MOVIE_STATUSES, type LibraryEntry, type Movie } from '../api/catalog'
import { movieErrorMessage } from '../lib/errors'
import { useAddMovie, useEntryEditing } from '../lib/entryEditing'
import { formatRating } from '../lib/rating'
import { useLocale } from '../lib/useLocale'
import { AddToLibraryButton } from './AddToLibraryButton'
import { TypeOffBar } from './TypeOffAdd'
import { PlanningConfirm } from './MineCard'
import { StarRating } from './StarRating'
import { StatusSelect } from './StatusSelect'
import { Button } from './ui/Button'
import { FormError } from './ui/FormError'

/**
 * The movie page's action bar on a phone (DESIGN.md): fixed above the bottom
 * navigation bar, so my own controls are always one tap away. A movie in my library:
 * the status picker and "Rate", which opens a bottom sheet with the stars. A movie
 * that is not: "Add to library". It sits in the document's body (a portal), outside
 * the page's layout.
 */
// With `typeOn` false (movies turned off in Settings → Library) it shows a kept entry's status with "Turn movies on", or offers to add, turning movies on.
export function MyMovieBar({ movie: m, onPlayTrailer, typeOn = true }: { movie: Movie; onPlayTrailer: () => void; typeOn?: boolean }) {
  const { t } = useTranslation()
  return (
    <ActionBar label={t('movie.myMovie')}>
      {!typeOn ? <TypeOffBar title={{ id: m.id, type: 'movie', title: m.title, hasEntry: !!m.entry }} entry={m.entry} /> : m.entry ? <EntryControls key={m.id} entry={m.entry} movie={m} /> : <AddControls movie={m} />}
      {m.trailer && <TrailerButton onClick={onPlayTrailer} />}
    </ActionBar>
  )
}

/**
 * A title page's action bar on a phone: fixed above the bottom navigation bar,
 * in the document's body (a portal). The movie's, the book's and the manga's.
 */
export function ActionBar({ label, children }: { label: string; children: ReactNode }) {
  // While the bar is on screen, notifications (Toast) rise above it, by its real
  // height (it grows when it shows an error).
  const bar = useRef<HTMLDivElement>(null)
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
  return createPortal(
    <div
      ref={bar}
      role="toolbar"
      aria-label={label}
      className="fixed inset-x-0 bottom-[calc(3.5rem+1px+env(safe-area-inset-bottom,0px))] z-30 flex items-center gap-2 border-t border-line bg-surface/95 px-4 py-2 backdrop-blur"
    >
      {children}
    </div>,
    document.body,
  )
}

/** The trailer, as an icon button at the bar's end (the hero's button is hidden on a phone). */
function TrailerButton({ onClick }: { onClick: () => void }) {
  const { t } = useTranslation()
  return (
    <Button variant="secondary" size="icon" aria-label={t('videos.trailerShort')} onClick={onClick} className="min-h-11 shrink-0">
      <Play aria-hidden="true" fill="currentColor" strokeWidth={0} className="size-4.5" />
    </Button>
  )
}

function AddControls({ movie: m }: { movie: Movie }) {
  const { t } = useTranslation()
  const adding = useAddMovie(m)
  return (
    <div className="flex min-w-0 flex-1 flex-col gap-2">
      <FormError>{adding.error}</FormError>
      {/* The hint is for screen readers only: the bar has no room for it next to the button. */}
      <span className="sr-only">{t('movie.notInLibrary')}</span>
      {adding.pending ? (
        <span className="text-sm font-semibold text-muted">{t('addToLibrary.adding')}</span>
      ) : (
        <AddToLibraryButton onAdd={adding.add} />
      )}
    </div>
  )
}

function EntryControls({ entry, movie: m }: { entry: LibraryEntry; movie: Movie }) {
  const { t } = useTranslation()
  const locale = useLocale()
  const editing = useEntryEditing(entry, m)
  const [sheet, setSheet] = useState(false)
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
      {!sheet && editing.error && (
        <div className="absolute inset-x-4 bottom-full mb-2">
          <FormError>{movieErrorMessage(t, editing.error)}</FormError>
        </div>
      )}
      <span id="bar-status" className="sr-only">
        {t('movie.status')}
      </span>
      <div className="min-w-0 flex-1">
        <StatusSelect compact value={entry.status} options={MOVIE_STATUSES} labelId="bar-status" onChange={editing.changeStatus} />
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
              <Dialog.Title className="text-fluid-lg font-bold">
                {t('movie.myRating')}
              </Dialog.Title>
              <Dialog.Close aria-label={t('movie.closeSheet')} className="grid size-11 place-items-center rounded-lg text-muted hover:bg-raised hover:text-text">
                <X strokeWidth={1.75} aria-hidden="true" className="size-5" />
              </Dialog.Close>
            </div>
            <span id="sheet-rating" className="sr-only">
              {t('movie.myRating')}
            </span>
            <FormError>{editing.error ? movieErrorMessage(t, editing.error) : null}</FormError>
            {entry.status === 'planning' ? (
              <p className="text-sm text-muted">{t('movie.rateAfterWatching')}</p>
            ) : (
              <StarRating value={entry.rating} labelId="sheet-rating" saving={editing.saving} onChange={(v) => editing.patch({ rating: v })} />
            )}
          </Dialog.Content>
        </Dialog.Portal>
      </Dialog.Root>
    </>
  )
}
