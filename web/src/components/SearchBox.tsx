import { useEffect, useMemo, useRef, useState, type KeyboardEvent, type ReactNode } from 'react'
import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'
import type { User } from '../api/auth'
import { useAddToList, useCatalogSearch, useTMDBSearch, type MovieSummary } from '../api/catalog'
import { movieErrorMessage } from '../lib/errors'
import { SEARCH_INPUT_ID, useMoviePreview } from '../lib/moviePreview'
import { STATUS_TEXT } from '../lib/status'
import { useToast } from '../lib/toast'
import { useDebounced } from '../lib/useDebounced'
import { useLocale } from '../lib/useLocale'
import { Poster } from './Poster'
import { StatusChip } from './StatusChip'
import { Search } from 'lucide-react'

/**
 * Search in the header. Results open right under the field as one list: the
 * catalog's matches at once (my list first), then movies found elsewhere a
 * moment later, added below so nothing already shown moves. People don't see
 * where a movie comes from; opening one puts it in the catalog. Without a
 * TMDB key only the catalog is searched (the administrator is told).
 */
export function SearchBox({ user }: { user: User }) {
  const { t } = useTranslation()
  const locale = useLocale()
  const [q, setQ] = useState('')
  const [open, setOpen] = useState(false)
  const [active, setActive] = useState(-1)
  const boxRef = useRef<HTMLDivElement>(null)
  const inputRef = useRef<HTMLInputElement>(null)
  const preview = useMoviePreview()

  // The catalog answers at once, so it follows the typing closely; TMDB is
  // asked only when the typing pauses (every request to it is on purpose).
  const localQ = useDebounced(q.trim(), 120)
  const tmdbQ = useDebounced(q.trim(), 400)
  const local = useCatalogSearch(localQ, locale)
  const tmdb = useTMDBSearch(tmdbQ, locale)

  const localResults = useMemo(() => (localQ ? (local.data?.results ?? []) : []), [localQ, local.data])
  const shownIds = new Set(localResults.map((m) => m.id))
  const tmdbPending = !!q.trim() && (tmdbQ !== q.trim() || (tmdb.isFetching && !tmdb.data))
  const localPending = localQ !== q.trim() || (local.isFetching && !local.data)
  // TMDB's rows wait for the catalog's (unless that search failed): they go
  // below it, and rows on screen must never move.
  const localDone = localQ === q.trim() && !local.isPlaceholderData && (local.isSuccess || local.isError)
  const tmdbReady = localDone && !!tmdbQ && !!tmdb.data?.available && !tmdb.isError && !tmdbPending
  const moreResults = tmdbReady ? tmdb.data!.results.filter((m) => !shownIds.has(m.id)) : []
  // The keyboard walks exactly the rows on screen.
  const rows = [...localResults, ...moreResults]
  const searching = tmdbPending || localPending
  const noKey = tmdb.data && !tmdb.data.available
  // The highlighted row must still exist; otherwise nothing is highlighted.
  const activeIndex = active < rows.length ? active : -1
  const activeRow = rows[activeIndex]

  // "/" focuses the search from anywhere (except while typing elsewhere).
  useEffect(() => {
    const onKey = (e: globalThis.KeyboardEvent) => {
      const el = document.activeElement
      // Not behind an open preview dialog.
      if (document.querySelector('dialog[open]')) return
      if (e.key === '/' && !(el instanceof HTMLInputElement || el instanceof HTMLTextAreaElement || el instanceof HTMLSelectElement)) {
        e.preventDefault()
        inputRef.current?.focus()
      }
    }
    document.addEventListener('keydown', onKey)
    return () => document.removeEventListener('keydown', onKey)
  }, [])

  useEffect(() => {
    if (!open) return
    const onDown = (e: MouseEvent) => {
      if (!boxRef.current?.contains(e.target as Node)) setOpen(false)
    }
    document.addEventListener('mousedown', onDown)
    return () => document.removeEventListener('mousedown', onDown)
  }, [open])

  const openPreview = (m: MovieSummary) => {
    setOpen(false)
    preview.open(m.id)
  }

  const onKeyDown = (e: KeyboardEvent<HTMLInputElement>) => {
    if (e.key === 'Escape') {
      setOpen(false)
      inputRef.current?.blur()
    } else if (e.key === 'ArrowDown' && rows.length) {
      e.preventDefault()
      setOpen(true)
      setActive(Math.min(activeIndex + 1, rows.length - 1))
    } else if (e.key === 'ArrowUp' && rows.length) {
      e.preventDefault()
      setActive(Math.max(activeIndex - 1, 0))
    } else if (e.key === 'Enter' && activeRow) {
      e.preventDefault()
      openPreview(activeRow)
    }
  }

  // "/" (or Ctrl/⌘ K) anywhere jumps to the search, as on most sites with one.
  useEffect(() => {
    const onKey = (e: globalThis.KeyboardEvent) => {
      const el = e.target as HTMLElement | null
      const typing = el && (el.isContentEditable || ['INPUT', 'TEXTAREA', 'SELECT'].includes(el.tagName))
      const slash = e.key === '/' && !e.ctrlKey && !e.metaKey && !e.altKey && !typing
      const k = (e.key === 'k' || e.key === 'K') && (e.ctrlKey || e.metaKey)
      if (slash || k) {
        e.preventDefault()
        inputRef.current?.focus()
      }
    }
    window.addEventListener('keydown', onKey)
    return () => window.removeEventListener('keydown', onKey)
  }, [])

  return (
    <div ref={boxRef} className="group/search relative w-full min-w-0">
      <Search aria-hidden="true" strokeWidth={1.75} className="pointer-events-none absolute top-1/2 left-3.5 size-[18px] -translate-y-1/2 text-muted" />
      <input
        ref={inputRef}
        id={SEARCH_INPUT_ID}
        type="search"
        role="combobox"
        aria-expanded={open && q.trim().length > 0}
        aria-controls="search-results"
        aria-activedescendant={activeIndex >= 0 ? `search-row-${activeIndex}` : undefined}
        aria-label={t('search.label')}
        placeholder={t('search.placeholder')}
        autoComplete="off"
        value={q}
        onChange={(e) => {
          setQ(e.target.value)
          setOpen(true)
          setActive(-1)
        }}
        onFocus={() => setOpen(true)}
        onKeyDown={onKeyDown}
        className="h-10 w-full rounded-full border border-transparent bg-text/[0.07] pr-10 pl-10 text-[15px] text-text outline-none placeholder:text-muted hover:bg-text/10 focus:border-amber/60 focus:bg-surface focus:ring-3 focus:ring-amber/20 [&::-webkit-search-cancel-button]:hidden"
      />
      {!q && (
        <kbd
          aria-hidden="true"
          className="pointer-events-none absolute top-1/2 right-3 grid h-6 min-w-6 -translate-y-1/2 place-items-center rounded-md border border-line px-1.5 font-sans text-xs font-semibold text-muted group-focus-within/search:hidden max-[599px]:hidden"
        >
          /
        </kbd>
      )}
      {open && q.trim() && (
        <div
          id="search-results"
          role="listbox"
          aria-label={t('search.results')}
          className="absolute inset-x-0 top-full z-30 mt-1.5 max-h-[70vh] overflow-auto rounded-2xl border border-line bg-surface p-1.5 shadow-2xl"
        >
          {rows.map((m, i) => (
            <ResultRow key={m.id} movie={m} active={i === activeIndex} id={`search-row-${i}`} onOpen={() => openPreview(m)} />
          ))}
          {searching ? (
            <Note>{t('search.searching')}</Note>
          ) : tmdb.isError && tmdbQ ? (
            <Note>{t('search.partial')}</Note>
          ) : rows.length === 0 ? (
            <Note>{t('search.nothing')}</Note>
          ) : null}
          {noKey && user.role === 'admin' && !searching && (
            <Note>
              {t('search.noKeyAdmin')}{' '}
              <Link to="/server" onClick={() => setOpen(false)} className="font-semibold text-accent-text hover:underline">
                {t('search.addKey')}
              </Link>
            </Note>
          )}
        </div>
      )}
    </div>
  )
}

function Note({ children }: { children: ReactNode }) {
  return <p className="mx-1.5 my-1 rounded-xl bg-bg px-3 py-2.5 text-sm text-muted">{children}</p>
}

function ResultRow({ movie: m, active, id, onOpen }: { movie: MovieSummary; active: boolean; id: string; onOpen: () => void }) {
  const { t } = useTranslation()
  const locale = useLocale()
  const add = useAddToList(locale)
  const toast = useToast()
  const sub = [m.originalTitle !== m.title ? m.originalTitle : null, m.year].filter(Boolean).join(' · ')
  return (
    <div
      id={id}
      role="option"
      aria-selected={active}
      onClick={onOpen}
      className={`flex cursor-pointer items-center gap-3 rounded-xl px-2 py-1.5 ${active ? 'bg-bg' : 'hover:bg-bg'}`}
    >
      <Poster path={m.posterPath} title={m.title} size="xs" className="w-9 shrink-0 rounded-md" />
      <div className="min-w-0 flex-1">
        <div className="truncate font-bold">{m.title}</div>
        {sub && <div className="truncate text-xs text-muted">{sub}</div>}
      </div>
      <div className="flex shrink-0 items-center gap-2" onClick={(e) => e.stopPropagation()}>
        {m.entry ? (
          <StatusChip status={m.entry.status} />
        ) : (
          <button
              type="button"
              disabled={add.isPending || add.isSuccess}
              onClick={() =>
                add.mutate(
                  { id: m.id, status: 'planning' },
                  {
                    onSuccess: (item) => toast.show(t('toast.added', { title: item.title, status: t(STATUS_TEXT[item.entry.status]) })),
                    onError: (err) => toast.show(movieErrorMessage(t, err)),
                  },
                )
              }
              className="rounded-lg bg-primary px-2.5 py-1 text-xs font-bold text-primary-fg disabled:opacity-60"
            >
            {add.isPending ? '…' : `+ ${t('search.add')}`}
          </button>
        )}
      </div>
    </div>
  )
}
