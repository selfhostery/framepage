import { useEffect, useRef, useState, type ReactNode } from 'react'
import { imageUrl, tmdbImageUrl, useMoviePosters } from '../api/catalog'
import { useTranslation } from 'react-i18next'
import { errorMessage } from '../lib/errors'
import { useLocale } from '../lib/useLocale'
import { Poster } from './Poster'
import { FormError } from './ui/FormError'

/** Puts focus back where it was when the dialog opened (if that element is still there). */
function useRestoreFocus() {
  const from = useRef<Element | null>(document.activeElement)
  useEffect(() => {
    const el = from.current
    return () => {
      if (el instanceof HTMLElement && el.isConnected) el.focus()
    }
  }, [])
}

const ZoomIcon = () => (
  <svg
    viewBox="0 0 24 24"
    fill="none"
    stroke="currentColor"
    strokeWidth={2.4}
    strokeLinecap="round"
    strokeLinejoin="round"
    aria-hidden="true"
    className="size-4"
  >
    <path d="M15 3h6v6M9 21H3v-6M21 3l-7 7M3 21l7-7" />
  </svg>
)

/**
 * A poster at full size over everything else. With several posters it has
 * ←/→ (buttons and keys) and a counter; `action` is the button next to them.
 * Escape or a click on the dark background closes only the viewer.
 */
export function PosterViewer({
  paths,
  index,
  onIndex,
  onClose,
  action,
  tmdbBase,
}: {
  paths: string[]
  index: number
  onIndex: (i: number) => void
  onClose: () => void
  action?: ReactNode
  /** Load straight from TMDB (picker: just looking, nothing saved) instead of our cache. */
  tmdbBase?: string
}) {
  const { t } = useTranslation()
  const many = paths.length > 1
  const n = paths.length
  const step = (d: number) => onIndex((index + d + n) % n)
  const innerRef = useRef<HTMLDivElement>(null)
  useRestoreFocus()

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape') onClose()
      else if (n > 1 && e.key === 'ArrowLeft') onIndex((index - 1 + n) % n)
      else if (n > 1 && e.key === 'ArrowRight') onIndex((index + 1) % n)
    }
    document.addEventListener('keydown', onKey)
    return () => document.removeEventListener('keydown', onKey)
  }, [n, index, onIndex, onClose])

  useEffect(() => {
    // The main button first (choose / change), else the close button.
    const root = innerRef.current
    ;(root?.querySelector<HTMLElement>('[data-autofocus]') ?? root?.querySelector<HTMLElement>('button'))?.focus()
  }, [])

  const btn = 'grid size-10 place-items-center rounded-xl bg-white/15 text-lg font-extrabold text-white hover:bg-white/25'
  return (
    <div
      className="fixed inset-0 z-[45] grid place-items-center bg-black/85 p-4"
      onMouseDown={(e) => e.target === e.currentTarget && onClose()}
    >
      <div
        ref={innerRef}
        role="dialog"
        aria-modal="true"
        aria-label={t('poster.viewer')}
        className="relative flex max-w-full flex-col items-center gap-3.5"
      >
        <button
          type="button"
          aria-label={t('preview.close')}
          onClick={onClose}
          className="absolute -top-1.5 -right-1.5 z-10 grid size-9 place-items-center rounded-full bg-white/20 text-lg text-white hover:bg-white/30"
        >
          ×
        </button>
        <img
          src={tmdbBase ? tmdbImageUrl(tmdbBase, paths[index] ?? '', 'w780') : imageUrl(paths[index], 'w780')!}
          referrerPolicy={tmdbBase ? 'no-referrer' : undefined}
          alt={t('poster.title')}
          className="aspect-[2/3] h-[min(78vh,860px)] max-w-[calc(100vw-2rem)] rounded-2xl bg-white/10 object-contain"
        />
        <div className="flex w-full items-center gap-2.5 text-white">
          {many && (
            <>
              <button type="button" aria-label={t('poster.prev')} onClick={() => step(-1)} className={btn}>
                ←
              </button>
              <span className="text-sm font-semibold text-white/80 tabular-nums">
                {t('poster.counter', { n: index + 1, total: paths.length })}
              </span>
              <button type="button" aria-label={t('poster.next')} onClick={() => step(1)} className={btn}>
                →
              </button>
            </>
          )}
          <span className="flex-1" />
          {action}
        </div>
      </div>
    </div>
  )
}

/**
 * Picker of the user's own poster: the posters TMDB has in the interface
 * language (fetched only now, when the dialog opens). A click on a tile picks
 * it; onChoose(next, previous) gets the new choice (null = default poster).
 */
export function PosterPicker({
  titleId,
  pending,
  error,
  onChoose,
  onClose,
}: {
  titleId: number
  pending: boolean
  error: unknown
  onChoose: (next: string | null, previous: string | null) => void
  onClose: () => void
}) {
  const { t } = useTranslation()
  const locale = useLocale()
  const q = useMoviePosters(titleId, locale, true)
  const [viewing, setViewing] = useState<number | null>(null)
  const dialogRef = useRef<HTMLDivElement>(null)
  useRestoreFocus()

  // Escape closes the picker, unless the full-size viewer is open (it closes first).
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape' && viewing === null) onClose()
    }
    document.addEventListener('keydown', onKey)
    return () => document.removeEventListener('keydown', onKey)
  }, [viewing, onClose])

  const data = q.data
  // Focus the current poster once the tiles are there (before that: the close button).
  useEffect(() => {
    const root = dialogRef.current
    if (!root) return
    const target = data ? root.querySelector<HTMLElement>('[aria-checked="true"]') : null
    ;(target ?? root.querySelector<HTMLElement>('[data-close]'))?.focus()
  }, [data])

  const choose = (path: string) => {
    if (!data || pending || path === data.currentPath) {
      if (data && path === data.currentPath) onClose()
      return
    }
    const previous = data.currentPath === data.defaultPath ? null : data.currentPath
    onChoose(path === data.defaultPath ? null : path, previous)
  }

  const viewed = data && viewing !== null ? data.posters[viewing] : undefined

  return (
    <>
      <div
        className="fixed inset-0 z-40 grid place-items-center bg-black/55 p-4"
        onMouseDown={(e) => e.target === e.currentTarget && onClose()}
      >
        <div
          ref={dialogRef}
          role="dialog"
          aria-modal="true"
          aria-labelledby="poster-dialog-title"
          className="flex max-h-full w-full max-w-3xl flex-col overflow-auto rounded-2xl bg-surface text-text shadow-2xl"
        >
          <div className="sticky top-0 z-10 flex items-start gap-3 bg-surface px-5 pt-5 pb-3">
            <div>
              <h2 id="poster-dialog-title" className="text-xl font-bold">
                {t('poster.title')}
              </h2>
              <p className="mt-0.5 text-[13px] text-muted">{t('poster.subtitle')}</p>
            </div>
            <button
              type="button"
              data-close
              aria-label={t('preview.close')}
              onClick={onClose}
              className="ml-auto grid size-9 shrink-0 place-items-center rounded-xl bg-line/60 text-lg"
            >
              ×
            </button>
          </div>

          <div className="px-5 pb-5">
            <FormError>{q.isError ? errorMessage(t, q.error) : error ? errorMessage(t, error) : null}</FormError>
            {q.isPending ? (
              <>
                <p role="status" className="flex items-center gap-2.5 py-4 text-muted">
                  <span
                    aria-hidden="true"
                    className="size-[18px] animate-spin rounded-full border-[2.5px] border-line border-t-amber motion-reduce:animate-none"
                  />
                  {t('poster.loading')}
                </p>
                <div aria-hidden="true" className="grid grid-cols-[repeat(auto-fill,minmax(112px,1fr))] gap-3">
                  {Array.from({ length: 6 }, (_, i) => (
                    <div key={i} className="aspect-[2/3] rounded-xl bg-line/60" />
                  ))}
                </div>
              </>
            ) : data ? (
              <>
                <div
                  role="radiogroup"
                  aria-labelledby="poster-dialog-title"
                  className="grid grid-cols-[repeat(auto-fill,minmax(112px,1fr))] gap-3 pt-1"
                >
                  {data.posters.map((p, i) => {
                    const checked = p.path === data.currentPath
                    return (
                      <div key={p.path} className="relative flex flex-col gap-1">
                        <button
                          type="button"
                          role="radio"
                          aria-checked={checked}
                          aria-label={t('poster.option', { n: i + 1 })}
                          disabled={pending}
                          onClick={() => choose(p.path)}
                          className="flex flex-col gap-1 rounded-xl text-left"
                        >
                          <span
                            className={`relative block rounded-xl outline-offset-2 hover:outline-2 hover:outline-line ${checked ? 'outline-[3px] outline-amber hover:outline-amber' : ''}`}
                          >
                            <Poster path={p.path} title="" size="sm" className="rounded-xl" tmdbBase={data.imageBaseUrl} />
                            {checked && (
                              <span
                                aria-hidden="true"
                                className="absolute top-1.5 right-1.5 grid size-6 place-items-center rounded-full bg-amber text-sm font-black text-brand"
                              >
                                ✓
                              </span>
                            )}
                          </span>
                          <small className="flex min-h-[18px] items-center text-xs">
                            {p.path === data.defaultPath && (
                              <span className="rounded-md bg-status-plan/15 px-1.5 py-px text-[10px] font-extrabold text-status-plan">
                                {t('preview.default')}
                              </span>
                            )}
                          </small>
                        </button>
                        <button
                          type="button"
                          aria-label={t('poster.zoom')}
                          onClick={() => setViewing(i)}
                          className="absolute top-1.5 left-1.5 grid size-[30px] cursor-zoom-in place-items-center rounded-lg bg-black/70 text-white hover:bg-black/90"
                        >
                          <ZoomIcon />
                        </button>
                      </div>
                    )
                  })}
                </div>
                {data.posters.length < 2 && <p className="mt-3.5 text-sm text-muted">{t('poster.onlyOne')}</p>}
              </>
            ) : null}
          </div>
        </div>
      </div>
      {data && viewing !== null && viewed && (
        <PosterViewer
          paths={data.posters.map((p) => p.path)}
          tmdbBase={data.imageBaseUrl}
          index={viewing}
          onIndex={setViewing}
          onClose={() => setViewing(null)}
          action={
            viewed.path === data.currentPath ? (
              <span className="font-bold text-amber">✓ {t('poster.selected')}</span>
            ) : (
              <button
                type="button"
                data-autofocus
                disabled={pending}
                onClick={() => choose(viewed.path)}
                className="rounded-xl bg-amber px-4 py-2.5 text-sm font-bold text-brand disabled:opacity-60"
              >
                {t('poster.use')}
              </button>
            )
          }
        />
      )}
    </>
  )
}
