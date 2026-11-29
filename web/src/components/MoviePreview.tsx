import { useCallback, useEffect, useMemo, useRef, useState, type ReactNode } from 'react'
import { useTranslation } from 'react-i18next'
import { MOVIE_STATUSES, imageUrl, tmdbMovieUrl, useAddToList, usePreview, type Movie, type Status } from '../api/catalog'
import { movieErrorMessage } from '../lib/errors'
import { MoviePreviewContext, SEARCH_INPUT_ID } from '../lib/moviePreview'
import { STATUS_TEXT } from '../lib/status'
import { useLocale } from '../lib/useLocale'
import { useToast } from '../lib/toast'
import { Poster } from './Poster'
import { StatusChip } from './StatusChip'
import { FormError } from './ui/FormError'

const DEFAULT_STATUS: Status = 'planning'

/** Hosts the preview card; any component can open it with useMoviePreview().open(tmdbId). */
export function MoviePreviewProvider({ children }: { children: ReactNode }) {
  const [tmdbId, setTmdbId] = useState<number | null>(null)
  const open = useCallback((id: number) => setTmdbId(id), [])
  const value = useMemo(() => ({ open }), [open])
  return (
    <MoviePreviewContext.Provider value={value}>
      {children}
      {tmdbId !== null && <PreviewDialog tmdbId={tmdbId} onClose={() => setTmdbId(null)} />}
    </MoviePreviewContext.Provider>
  )
}

/**
 * Split button: the main part adds with the default status ("Plan to watch");
 * the ▾ part opens a menu to pick another status.
 */
function AddToListButton({
  menuOpen,
  setMenuOpen,
  onAdd,
}: {
  menuOpen: boolean
  setMenuOpen: (open: boolean) => void
  onAdd: (status: Status) => void
}) {
  const { t } = useTranslation()
  const ref = useRef<HTMLDivElement>(null)

  useEffect(() => {
    if (!menuOpen) return
    const onDown = (e: MouseEvent) => {
      if (!ref.current?.contains(e.target as Node)) setMenuOpen(false)
    }
    document.addEventListener('mousedown', onDown)
    return () => document.removeEventListener('mousedown', onDown)
  }, [menuOpen, setMenuOpen])

  return (
    <div ref={ref} className="relative inline-flex">
      <button
        type="button"
        onClick={() => onAdd(DEFAULT_STATUS)}
        className="rounded-l-xl bg-primary px-4 py-2.5 text-sm font-bold text-primary-fg hover:opacity-90"
      >
        {t('preview.addToList')}
      </button>
      <button
        type="button"
        aria-label={t('preview.chooseStatus')}
        aria-haspopup="menu"
        aria-expanded={menuOpen}
        onClick={() => setMenuOpen(!menuOpen)}
        className="rounded-r-xl border-l border-primary-fg/25 bg-primary px-2.5 py-2.5 text-sm font-bold text-primary-fg hover:opacity-90"
      >
        ▾
      </button>
      {menuOpen && (
        <div
          role="menu"
          aria-label={t('preview.chooseStatus')}
          className="absolute bottom-full left-0 z-10 mb-1.5 min-w-full rounded-xl border border-line bg-surface p-1.5 shadow-xl"
        >
          {MOVIE_STATUSES.map((s) => (
            <button
              key={s}
              type="button"
              role="menuitem"
              onClick={() => onAdd(s)}
              className="block w-full rounded-lg px-3 py-2 text-left text-sm whitespace-nowrap hover:bg-bg"
            >
              {t(STATUS_TEXT[s])}
              {s === DEFAULT_STATUS && <span className="ml-2 text-xs text-muted">{t('preview.default')}</span>}
            </button>
          ))}
        </div>
      )}
    </div>
  )
}

function PreviewDialog({ tmdbId, onClose }: { tmdbId: number; onClose: () => void }) {
  const { t } = useTranslation()
  const locale = useLocale()
  const preview = usePreview(tmdbId, locale)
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
  const runtime = m?.runtime ? t('preview.runtime', { h: Math.floor(m.runtime / 60), m: m.runtime % 60 }) : null
  const addAs = (status: Status) =>
    add.mutate(
      { tmdbId, status },
      { onSuccess: (item) => toast.show(t('toast.added', { title: item.title, status: t(STATUS_TEXT[item.status]) })) },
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
            <Poster path={m.posterPath} title={m.title} size="md" className="w-32 shrink-0 shadow-lg" />
            <div className="flex min-w-60 flex-1 flex-col gap-2 pt-16">
              <h2 className="text-2xl font-extrabold tracking-tight text-balance">{m.title}</h2>
              {m.originalTitle !== m.title && <p className="text-muted">{m.originalTitle}</p>}
              <p className="text-sm text-muted">{[m.year, runtime, m.directors?.join(', ')].filter(Boolean).join(' · ')}</p>
              {!!m.genres?.length && (
                <ul className="flex flex-wrap gap-1.5">
                  {m.genres.map((g) => (
                    <li key={g} className="rounded-full px-2.5 py-0.5 text-xs font-semibold ring-1 ring-line">
                      {g}
                    </li>
                  ))}
                </ul>
              )}
              {m.voteAverage !== undefined && (
                <p className="text-sm">
                  <b className="text-star">★ {m.voteAverage.toFixed(1)}</b>{' '}
                  <span className="text-muted">
                    TMDB · {t('preview.votes', { n: new Intl.NumberFormat(locale).format(m.voteCount ?? 0) })}
                  </span>
                </p>
              )}
              {m.overview && <p className="leading-relaxed">{m.overview}</p>}

              <FormError>{add.error ? movieErrorMessage(t, add.error) : null}</FormError>
              <div className="mt-2 flex flex-wrap items-center gap-2">
                {m.status ? (
                  <p className="flex items-center gap-2 text-sm font-semibold">
                    {t('preview.inList')} <StatusChip status={m.status} />
                  </p>
                ) : add.isPending ? (
                  <p role="status" className="text-sm font-semibold text-muted">
                    {m.titleId ? t('preview.adding') : t('preview.saving')}
                  </p>
                ) : (
                  <AddToListButton
                    menuOpen={menuOpen}
                    setMenuOpen={setMenuOpen}
                    onAdd={(s) => {
                      setMenuOpen(false)
                      addAs(s)
                    }}
                  />
                )}
                <a
                  href={tmdbMovieUrl(tmdbId, locale)}
                  target="_blank"
                  rel="noopener noreferrer"
                  className="ml-auto text-sm font-semibold text-accent-text hover:underline"
                >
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
