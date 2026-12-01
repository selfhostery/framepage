import { useCallback, useEffect, useMemo, useRef, useState, type ReactNode } from 'react'
import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'
import { imageUrl, tmdbMovieUrl, useAddToList, useMovie, type Movie, type MovieStatus } from '../api/catalog'
import { movieErrorMessage } from '../lib/errors'
import { MoviePreviewContext, SEARCH_INPUT_ID } from '../lib/moviePreview'
import { STATUS_TEXT } from '../lib/status'
import { useLocale } from '../lib/useLocale'
import { useToast } from '../lib/toast'
import { AddToListButton } from './AddToListButton'
import { Genres, MovieMeta, TMDBRating } from './MovieBits'
import { Poster } from './Poster'
import { StatusChip } from './StatusChip'
import { FormError } from './ui/FormError'

/** Hosts the preview card; any component can open it with useMoviePreview().open(id). */
export function MoviePreviewProvider({ children }: { children: ReactNode }) {
  const [movieId, setMovieId] = useState<string | null>(null)
  const open = useCallback((id: string) => setMovieId(id), [])
  const value = useMemo(() => ({ open }), [open])
  return (
    <MoviePreviewContext.Provider value={value}>
      {children}
      {movieId !== null && <PreviewDialog id={movieId} onClose={() => setMovieId(null)} />}
    </MoviePreviewContext.Provider>
  )
}

function PreviewDialog({ id, onClose }: { id: string; onClose: () => void }) {
  const { t } = useTranslation()
  const locale = useLocale()
  const preview = useMovie(id, locale)
  const add = useAddToList(locale)
  const toast = useToast()
  const dialogRef = useRef<HTMLDialogElement>(null)
  const closeRef = useRef<HTMLButtonElement>(null)
  // Status menu of the "Add to my list ▾" button; Escape closes it first, then the dialog.
  const [menuOpen, setMenuOpen] = useState(false)

  // A native modal dialog keeps Tab inside and makes the page behind inert.
  // When it closes, focus goes back to where it was; if that element is gone
  // (a search result row, say), to the search field.
  useEffect(() => {
    const dialog = dialogRef.current
    if (!dialog) return
    const before = document.activeElement
    if (!dialog.open) dialog.showModal()
    closeRef.current?.focus()
    return () => {
      const back =
        before instanceof HTMLElement && before !== document.body && before.isConnected ? before : document.getElementById(SEARCH_INPUT_ID)
      back?.focus()
    }
  }, [])

  const m: Movie | undefined = preview.data
  const addAs = (status: MovieStatus) =>
    add.mutate(
      { id, status },
      { onSuccess: (item) => toast.show(t('toast.added', { title: item.title, status: t(STATUS_TEXT[item.entry.status]) })) },
    )

  return (
    <dialog
      ref={dialogRef}
      aria-label={m?.title ?? t('common.loading')}
      // Escape: an open status menu closes first, then the dialog.
      onCancel={(e) => {
        e.preventDefault()
        if (menuOpen) setMenuOpen(false)
        else onClose()
      }}
      onClose={onClose}
      // A press on the backdrop (not on the scrollbar) closes it.
      onMouseDown={(e) => {
        const r = e.currentTarget.getBoundingClientRect()
        if (e.clientX < r.left || e.clientX > r.right || e.clientY < r.top || e.clientY > r.bottom) onClose()
      }}
      className="m-auto max-h-[90vh] w-full max-w-2xl overflow-auto rounded-2xl bg-surface p-0 text-text shadow-2xl backdrop:bg-black/60"
    >
      <div>
        <button
          ref={closeRef}
          type="button"
          aria-label={t('preview.close')}
          onClick={onClose}
          className="absolute top-3 right-3 z-10 grid size-9 place-items-center rounded-full bg-black/50 text-lg text-white"
        >
          ×
        </button>
        <div className="relative h-40 bg-gradient-to-br from-brand to-muted">
          {m?.backdropPath && <img src={imageUrl(m.backdropPath, 'w780') ?? ''} alt="" className="size-full object-cover opacity-80" />}
          <div className="absolute inset-0 bg-gradient-to-b from-transparent to-surface" />
        </div>
        {preview.isPending ? (
          <p className="px-6 pb-6 text-muted">{t('common.loading')}</p>
        ) : preview.isError ? (
          <div className="px-6 pb-6">
            <FormError>{movieErrorMessage(t, preview.error)}</FormError>
          </div>
        ) : m ? (
          <div className="relative -mt-20 flex flex-wrap gap-5 px-6 pb-6">
            {/* self-start: in a flex row the poster would otherwise stretch to the text column's height and lose its 2:3 shape. */}
            <Poster path={m.posterPath} title={m.title} size="md" className="w-32 shrink-0 self-start shadow-lg" />
            <div className="flex min-w-60 flex-1 flex-col gap-2 pt-16">
              <h2 className="text-2xl font-extrabold tracking-tight text-balance">{m.title}</h2>
              {m.originalTitle !== m.title && <p className="text-muted">{m.originalTitle}</p>}
              <MovieMeta movie={m} />
              <Genres genres={m.genres} />
              <TMDBRating movie={m} />
              {m.overview && <p className="leading-relaxed">{m.overview}</p>}

              <FormError>{add.error ? movieErrorMessage(t, add.error) : null}</FormError>
              <div className="mt-2 flex flex-wrap items-center gap-2">
                {m.entry ? (
                  <p className="flex items-center gap-2 text-sm font-semibold">
                    {t('preview.inList')} <StatusChip status={m.entry.status} />
                  </p>
                ) : add.isPending ? (
                  <p role="status" className="text-sm font-semibold text-muted">
                    {t('preview.adding')}
                  </p>
                ) : (
                  <AddToListButton menuOpen={menuOpen} setMenuOpen={setMenuOpen} onAdd={addAs} />
                )}
              </div>
              <div className="mt-1 flex flex-wrap items-center gap-x-4 gap-y-1 text-sm font-semibold">
                <Link to={`/movies/${m.id}`} onClick={onClose} className="text-accent-text hover:underline">
                  {t('preview.openPage')}
                </Link>
                <a href={tmdbMovieUrl(m.tmdbId, locale)} target="_blank" rel="noopener noreferrer" className="ml-auto text-accent-text hover:underline">
                  {t('preview.openTmdb')}
                </a>
              </div>
            </div>
          </div>
        ) : null}
      </div>
    </dialog>
  )
}
