import { useEffect, useRef, type ReactNode } from 'react'
import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'
import { imageUrl } from '../api/catalog'
import { movieErrorMessage } from '../lib/errors'
import { returnFocus } from '../lib/focusReturn'
import { SEARCH_INPUT_ID } from '../lib/preview'
import { Poster } from './Poster'
import { FormError } from './ui/FormError'

/** What a movie's and a series' card share; the card fills in the meta and the "Add" part. */
export interface PreviewTitle {
  title: string
  originalTitle: string
  posterPath: string | null
  backdropPath: string | null
  overview: string | null
}

/**
 * The preview card of a movie or a series: a modal dialog with the backdrop,
 * poster, titles and overview; Escape (an open status menu first), a press on
 * the backdrop and × close it. While the title loads (a new one is imported
 * first) it says so; a failure is shown in its place.
 */
export function PreviewDialog({
  query,
  onClose,
  menuOpen,
  setMenuOpen,
  meta,
  actions,
  pageLink,
  tmdbLink,
  errorText = movieErrorMessage,
}: {
  query: { data?: PreviewTitle; isPending: boolean; isError: boolean; error: unknown }
  onClose: () => void
  menuOpen: boolean
  setMenuOpen: (open: boolean) => void
  /** Under the titles: meta line, genres, rating. */
  meta: ReactNode
  /** Under the overview: the list status or "Add to my list ▾", with its error. */
  actions: ReactNode
  pageLink: { to: string; text: string }
  tmdbLink: { href: string; text: string }
  /** The text of a failure (a series' differs from a movie's). */
  errorText?: typeof movieErrorMessage
}) {
  const { t } = useTranslation()
  const dialogRef = useRef<HTMLDialogElement>(null)
  const closeRef = useRef<HTMLButtonElement>(null)
  // Closed by its page link: the focus stays with the new page.
  const leaving = useRef(false)

  // A native modal dialog keeps Tab inside and makes the page behind inert.
  // When it closes, focus goes back to where it was; if that element is gone
  // (a search result row, say), to the search field. Not after the page link:
  // the search field would take the focus on the new page and open its list.
  useEffect(() => {
    const dialog = dialogRef.current
    if (!dialog) return
    const before = document.activeElement
    if (!dialog.open) dialog.showModal()
    closeRef.current?.focus()
    return () => {
      if (!leaving.current) returnFocus(before, () => document.getElementById(SEARCH_INPUT_ID))
    }
  }, [])

  const m = query.data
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
          className="absolute top-3 right-3 z-10 grid size-9 place-items-center rounded-full bg-black/50 text-lg text-white focus-visible:shadow-[0_0_0_6px_var(--brand)] [--focus:var(--amber)]"
        >
          ×
        </button>
        <div className="relative h-40 bg-gradient-to-br from-brand to-muted">
          {m?.backdropPath && <img src={imageUrl(m.backdropPath, 'w780') ?? ''} alt="" className="size-full object-cover opacity-80" />}
          <div className="absolute inset-0 bg-gradient-to-b from-transparent to-surface" />
        </div>
        {query.isPending ? (
          <p className="px-6 pb-6 text-muted">{t('common.loading')}</p>
        ) : query.isError ? (
          <div className="px-6 pb-6">
            <FormError>{errorText(t, query.error)}</FormError>
          </div>
        ) : m ? (
          <div className="relative -mt-20 flex flex-wrap gap-5 px-6 pb-6">
            {/* self-start: in a flex row the poster would otherwise stretch to the text column's height and lose its 2:3 shape. */}
            <Poster path={m.posterPath} title={m.title} size="md" className="w-32 shrink-0 self-start shadow-lg" />
            <div className="flex min-w-60 flex-1 flex-col gap-2 pt-16">
              <h2 className="text-2xl font-extrabold tracking-tight text-balance">{m.title}</h2>
              {m.originalTitle !== m.title && <p className="text-muted">{m.originalTitle}</p>}
              {meta}
              {m.overview && <p className="leading-relaxed">{m.overview}</p>}
              {actions}
              <div className="mt-1 flex flex-wrap items-center gap-x-4 gap-y-1 text-sm font-semibold">
                <Link
                  to={pageLink.to}
                  onClick={(e) => {
                    // Only a plain click goes to the page here; Ctrl/⌘/Shift opens another tab and this page stays.
                    leaving.current = e.button === 0 && !e.metaKey && !e.ctrlKey && !e.shiftKey && !e.altKey
                    onClose()
                  }}
                  className="text-accent-text hover:underline">
                  {pageLink.text}
                </Link>
                <a href={tmdbLink.href} target="_blank" rel="noopener noreferrer" className="ml-auto text-accent-text hover:underline">
                  {tmdbLink.text}
                </a>
              </div>
            </div>
          </div>
        ) : null}
      </div>
    </dialog>
  )
}

/** "In your list: <status>", "Adding…" or the add button, with the add error above. */
export function PreviewActions({
  error,
  inList,
  adding,
  button,
  errorText = movieErrorMessage,
}: {
  error: unknown
  inList: ReactNode
  adding: boolean
  button: ReactNode
  errorText?: typeof movieErrorMessage
}) {
  const { t } = useTranslation()
  return (
    <>
      <FormError>{error ? errorText(t, error) : null}</FormError>
      <div className="mt-2 flex flex-wrap items-center gap-2">
        {inList ? (
          // tabIndex -1: the focus lands here when adding replaces the "Add" button with it.
          <p tabIndex={-1} className="flex items-center gap-2 text-sm font-semibold">
            {t('preview.inList')} {inList}
          </p>
        ) : adding ? (
          <p role="status" className="text-sm font-semibold text-muted">
            {t('preview.adding')}
          </p>
        ) : (
          button
        )}
      </div>
    </>
  )
}
