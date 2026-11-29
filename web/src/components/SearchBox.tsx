import { useEffect, useMemo, useRef, useState, type KeyboardEvent, type ReactNode } from 'react'
import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'
import type { User } from '../api/auth'
import { tmdbMovieUrl, useAddToList, useCatalogSearch, useTMDBSearch, type Movie } from '../api/catalog'
import { movieErrorMessage } from '../lib/errors'
import { SEARCH_INPUT_ID, useMoviePreview } from '../lib/moviePreview'
import { STATUS_TEXT } from '../lib/status'
import { useToast } from '../lib/toast'
import { useDebounced } from '../lib/useDebounced'
import { useLocale } from '../lib/useLocale'
import { Poster } from './Poster'
import { StatusChip } from './StatusChip'

type Kind = 'mine' | 'catalog' | 'tmdb'

/**
 * Search in the header. Results open right under the field, in three groups:
 * in my list → in the shared catalog → TMDB (loads a moment later).
 * Without a TMDB key only the catalog is searched.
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
  const mine = localResults.filter((m) => m.status)
  const catalog = localResults.filter((m) => !m.status)
  const shownIds = new Set(localResults.map((m) => m.tmdbId))
  const tmdbPending = tmdbQ !== q.trim() || (tmdb.isFetching && !tmdb.data)
  // TMDB rows exist only while the TMDB section actually lists them (not while
  // it says "loading", shows an error or the missing-key note).
  const tmdbResults =
    tmdbQ && tmdb.data?.available && !tmdb.isError && !tmdbPending ? tmdb.data.results.filter((m) => !shownIds.has(m.tmdbId)) : []
  // The keyboard walks exactly the rows on screen.
  const rows = [...mine, ...catalog, ...tmdbResults]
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

  const openPreview = (m: Movie) => {
    setOpen(false)
    preview.open(m.tmdbId)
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

  let index = 0
  const section = (title: string, items: Movie[], kind: Kind) =>
    items.length > 0 && (
      <div role="group" aria-label={title}>
        <GroupTitle title={title} count={items.length} />
        {items.map((m) => {
          const i = index++
          return <ResultRow key={`${kind}-${m.tmdbId}`} movie={m} kind={kind} active={i === activeIndex} id={`search-row-${i}`} onOpen={() => openPreview(m)} />
        })}
      </div>
    )

  return (
    <div ref={boxRef} className="relative min-w-0 flex-1 basis-60 sm:max-w-xl">
      <svg
        aria-hidden="true"
        className="pointer-events-none absolute top-1/2 left-3 size-4 -translate-y-1/2 text-muted"
        viewBox="0 0 24 24"
        fill="none"
        stroke="currentColor"
        strokeWidth="2"
        strokeLinecap="round"
      >
        <circle cx="11" cy="11" r="7" />
        <path d="m20 20-3.5-3.5" />
      </svg>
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
        className="w-full rounded-xl border border-line bg-surface py-2 pr-3 pl-9 text-[15px] outline-none focus:border-amber focus:ring-3 focus:ring-amber/25"
      />
      {open && q.trim() && (
        <div
          id="search-results"
          role="listbox"
          aria-label={t('search.results')}
          className="absolute inset-x-0 top-full z-30 mt-1.5 max-h-[70vh] overflow-auto rounded-2xl border border-line bg-surface p-1.5 shadow-2xl"
        >
          {section(t('search.mine'), mine, 'mine')}
          {section(t('search.catalog'), catalog, 'catalog')}
          <div role="group" aria-label="TMDB">
            <GroupTitle title="TMDB" count={tmdb.data?.available && !tmdbPending ? tmdbResults.length : null} />
            {tmdb.data && !tmdb.data.available ? (
              <Note>
                {user.role === 'admin' ? (
                  <>
                    {t('search.noKeyAdmin')}{' '}
                    <Link to="/server" onClick={() => setOpen(false)} className="font-semibold text-accent-text hover:underline">
                      {t('search.addKey')}
                    </Link>
                  </>
                ) : (
                  t('search.noKeyUser')
                )}
              </Note>
            ) : tmdb.isError ? (
              <Note>{movieErrorMessage(t, tmdb.error)}</Note>
            ) : tmdbPending ? (
              <Note>{t('search.tmdbLoading')}</Note>
            ) : tmdbResults.length === 0 ? (
              <Note>{localResults.length ? t('search.tmdbNoMore') : t('search.nothing')}</Note>
            ) : (
              tmdbResults.map((m) => {
                const i = index++
                return <ResultRow key={`tmdb-${m.tmdbId}`} movie={m} kind="tmdb" active={i === activeIndex} id={`search-row-${i}`} onOpen={() => openPreview(m)} />
              })
            )}
          </div>
        </div>
      )}
    </div>
  )
}

function GroupTitle({ title, count }: { title: string; count: number | null }) {
  return (
    <div aria-hidden="true" className="flex justify-between px-3 pt-2.5 pb-1 text-[11px] font-bold tracking-widest text-muted uppercase">
      <span>{title}</span>
      {count !== null && <span>{count}</span>}
    </div>
  )
}

function Note({ children }: { children: ReactNode }) {
  return <p className="mx-1.5 my-1 rounded-xl bg-bg px-3 py-2.5 text-sm text-muted">{children}</p>
}

function ResultRow({ movie: m, kind, active, id, onOpen }: { movie: Movie; kind: Kind; active: boolean; id: string; onOpen: () => void }) {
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
        {m.status ? (
          <StatusChip status={m.status} />
        ) : (
          <>
            {kind === 'tmdb' && (
              <a href={tmdbMovieUrl(m.tmdbId, locale)} target="_blank" rel="noopener noreferrer" className="text-xs font-semibold text-accent-text hover:underline">
                {t('search.openTmdb')}
              </a>
            )}
            <button
              type="button"
              disabled={add.isPending || add.isSuccess}
              onClick={() =>
                add.mutate(
                  { tmdbId: m.tmdbId, status: 'planning' },
                  {
                    onSuccess: (item) => toast.show(t('toast.added', { title: item.title, status: t(STATUS_TEXT[item.status]) })),
                    onError: (err) => toast.show(movieErrorMessage(t, err)),
                  },
                )
              }
              className="rounded-lg bg-primary px-2.5 py-1 text-xs font-bold text-primary-fg disabled:opacity-60"
            >
              {add.isPending ? '…' : `+ ${t('search.add')}`}
            </button>
          </>
        )}
      </div>
    </div>
  )
}
