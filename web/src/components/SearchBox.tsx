import { useEffect, useMemo, useRef, useState, type KeyboardEvent, type MouseEvent as ReactMouseEvent, type ReactNode } from 'react'
import { useTranslation } from 'react-i18next'
import { Link, useLocation, useNavigate } from 'react-router'
import { onlyType, type Account } from '../api/auth'
import { useAddToLibrary, useCatalogSearch, useTMDBSearch, type SearchItem, type SearchType } from '../api/catalog'
import { movieErrorMessage } from '../lib/errors'
import { SEARCH_INPUT_ID } from '../lib/search'
import { STATUS_TEXT } from '../lib/status'
import { useToast } from '../lib/toast'
import { useDebounced } from '../lib/useDebounced'
import { useLocale } from '../lib/useLocale'
import { useMediaQuery } from '../lib/useMediaQuery'
import { Poster } from './Poster'
import { StatusChip } from './StatusChip'
import { Search } from 'lucide-react'

/**
 * Search in the header, over movies and series. Results open right under the
 * field as one list: the catalog's matches at once (my library first), then
 * titles found elsewhere a moment later, added below so nothing already shown
 * moves. Above them, All · Movies · Series narrows the search to one type
 * (kept while the app is open); a user who tracks one type has no choice to make
 * (Settings → Tracking). People don't see where a title comes from;
 * opening one's page puts it in the catalog. A result opens its page (a click or Enter). Without a TMDB key only the catalog is searched (the administrator is told).
 */
export function SearchBox({ account }: { account: Account }) {
  const { t } = useTranslation()
  const locale = useLocale()
  const [q, setQ] = useState('')
  const [open, setOpen] = useState(false)
  const [active, setActive] = useState(-1)
  const [chosenType, setType] = useState<SearchType>('all')
  // Only the types the user tracks: with one, there is nothing to choose (the
  // search is of that type); a type turned off meanwhile falls back to All.
  const single = onlyType(account)
  const type: SearchType = single ?? (chosenType === 'all' || account.trackedTypes.includes(chosenType) ? chosenType : 'all')
  const boxRef = useRef<HTMLDivElement>(null)
  const inputRef = useRef<HTMLInputElement>(null)
  // On a phone the field is narrow (the logo and the avatar share the bar): a short hint fits whole.
  const phone = useMediaQuery('(width < 600px)')
  const navigate = useNavigate()
  const location = useLocation()

  // The catalog answers at once, so it follows the typing closely; TMDB is
  // asked only when the typing pauses (every request to it is on purpose).
  const localQ = useDebounced(q.trim(), 120)
  const tmdbQ = useDebounced(q.trim(), 400)
  const local = useCatalogSearch(localQ, locale, type)
  const tmdb = useTMDBSearch(tmdbQ, locale, type)

  // While a new type's answer is on its way the previous one is kept on screen:
  // only its titles of the chosen type are shown.
  // Results kept from before a type was turned off never show it either.
  const ofType = (m: SearchItem) => (type === 'all' ? account.trackedTypes.includes(m.type) : m.type === type)
  const localResults = useMemo(
    () => (localQ ? (local.data?.results ?? []).filter((m) => (type === 'all' ? account.trackedTypes.includes(m.type) : m.type === type)) : []),
    [localQ, local.data, type, account.trackedTypes],
  )
  const shownIds = new Set(localResults.map((m) => m.id))
  const tmdbPending = !!q.trim() && (tmdbQ !== q.trim() || (tmdb.isFetching && !tmdb.data))
  // Kept results of another type (placeholder data) are not this search's answer: it is still on its way.
  const localPending = localQ !== q.trim() || (local.isFetching && (!local.data || local.isPlaceholderData))
  // TMDB's rows wait for the catalog's (unless that search failed): they go
  // below it, and rows on screen must never move.
  const localDone = localQ === q.trim() && !local.isPlaceholderData && (local.isSuccess || local.isError)
  const tmdbReady = localDone && !!tmdbQ && !!tmdb.data?.available && !tmdb.isError && !tmdbPending
  const moreResults = tmdbReady ? tmdb.data!.results.filter((m) => ofType(m) && !shownIds.has(m.id)) : []
  // The keyboard walks exactly the rows on screen.
  const rows = [...localResults, ...moreResults]
  const searching = tmdbPending || localPending
  const noKey = tmdb.data && !tmdb.data.available
  // The highlighted row must still exist; otherwise nothing is highlighted.
  const activeIndex = active < rows.length ? active : -1
  const activeRow = rows[activeIndex]

  useEffect(() => {
    if (!open) return
    const onDown = (e: MouseEvent) => {
      if (!boxRef.current?.contains(e.target as Node)) setOpen(false)
    }
    document.addEventListener('mousedown', onDown)
    return () => document.removeEventListener('mousedown', onDown)
  }, [open])

  // Going to another page closes the list.
  const [page, setPage] = useState(location.key)
  if (page !== location.key) {
    setPage(location.key)
    setOpen(false)
    setActive(-1)
  }

  // The title's page; a title not in the catalog yet is imported by the page itself.
  // The field lets go of the focus so the page is not covered by the list again.
  const openPage = (m: SearchItem) => {
    setOpen(false)
    inputRef.current?.blur()
    void navigate(m.type === 'series' ? `/series/${m.id}` : `/movies/${m.id}`)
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
      openPage(activeRow)
    }
  }

  // "/" (or Ctrl/⌘ K) anywhere jumps to the search, as on most sites with one.
  useEffect(() => {
    const onKey = (e: globalThis.KeyboardEvent) => {
      const el = e.target as HTMLElement | null
      const typing = el && (el.isContentEditable || ['INPUT', 'TEXTAREA', 'SELECT'].includes(el.tagName))
      // Never from inside a field (typing goes on there) or behind an open dialog.
      if (typing || document.querySelector('dialog[open], [role="dialog"]')) return
      const slash = e.key === '/' && !e.ctrlKey && !e.metaKey && !e.altKey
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
    // On a phone the list is as wide as the top bar (its nearest positioned ancestor), not as the field beside the logo and the avatar.
    <div ref={boxRef} className="group/search relative w-full min-w-0 max-[600px]:static">
      <div className="relative">
      <Search aria-hidden="true" strokeWidth={1.75} className="pointer-events-none absolute top-1/2 left-3.5 size-[18px] -translate-y-1/2 text-muted" />
      <input
        ref={inputRef}
        id={SEARCH_INPUT_ID}
        type="search"
        role="combobox"
        aria-expanded={open && q.trim().length > 0}
        aria-controls="search-results"
        aria-activedescendant={activeIndex >= 0 ? `search-row-${activeIndex}` : undefined}
        aria-label={t(single === 'movie' ? 'search.labelMovies' : single === 'series' ? 'search.labelSeries' : 'search.label')}
        placeholder={t(phone ? 'search.placeholderShort' : single === 'movie' ? 'search.placeholderMovies' : single === 'series' ? 'search.placeholderSeries' : 'search.placeholder')}
        autoComplete="off"
        value={q}
        onChange={(e) => {
          setQ(e.target.value)
          setOpen(true)
          setActive(-1)
        }}
        onFocus={() => setOpen(true)}
        onKeyDown={onKeyDown}
        className="h-10 w-full rounded-full border border-transparent bg-text/[0.07] pr-10 pl-10 max-[600px]:pr-2 max-[600px]:pl-9 text-[15px] text-text outline-none placeholder:text-muted hover:bg-text/10 focus:border-focus focus:bg-surface focus:ring-3 focus:ring-focus/50 [&::-webkit-search-cancel-button]:hidden"
      />
      {!q && (
        <kbd
          aria-hidden="true"
          className="pointer-events-none absolute top-1/2 right-3 grid h-6 min-w-6 -translate-y-1/2 place-items-center rounded-md border border-line px-1.5 font-sans text-xs font-semibold text-muted group-focus-within/search:hidden max-[600px]:hidden"
        >
          /
        </kbd>
      )}
      </div>
      {open && q.trim() && (
        <div className="absolute inset-x-0 top-full z-30 mt-1.5 max-h-[70vh] max-[600px]:inset-x-2 overflow-auto rounded-2xl border border-line bg-surface p-1.5 shadow-2xl">
          {/* Beside the listbox, not in it: a listbox holds only options. */}
          {!single && (
            <TypeSwitch
              value={type}
              onChange={(v) => {
                setType(v)
                setActive(-1)
                inputRef.current?.focus()
              }}
            />
          )}
          <div id="search-results" role="listbox" aria-label={t('search.results')}>
            {rows.map((m, i) => (
              <ResultRow key={m.id} movie={m} active={i === activeIndex} id={`search-row-${i}`} onOpen={(e) => {
                  // Ctrl/⌘/Shift-click opens a new tab or window: the list stays.
                  if (e.ctrlKey || e.metaKey || e.shiftKey || e.altKey) return
                  setOpen(false)
                  inputRef.current?.blur()
                }} />
            ))}
            {searching ? (
              <Note>{t('search.searching')}</Note>
            ) : tmdb.isError && tmdbQ ? (
              <Note>{t('search.partial')}</Note>
            ) : rows.length === 0 ? (
              <Note>{t('search.nothing')}</Note>
            ) : null}
            {noKey && account.role === 'admin' && !searching && (
              <Note>
                {t(single === 'movie' ? 'search.noKeyAdminMovies' : single === 'series' ? 'search.noKeyAdminSeries' : 'search.noKeyAdmin')}{' '}
                <Link to="/server" onClick={() => setOpen(false)} className="font-semibold text-accent-text hover:underline">
                  {t('search.addKey')}
                </Link>
              </Note>
            )}
          </div>
        </div>
      )}
    </div>
  )
}

function Note({ children }: { children: ReactNode }) {
  return <p className="mx-1.5 my-1 rounded-xl bg-bg px-3 py-2.5 text-sm text-muted">{children}</p>
}

const TYPES: { value: SearchType; label: 'search.typeAll' | 'search.typeMovies' | 'search.typeSeries' }[] = [
  { value: 'all', label: 'search.typeAll' },
  { value: 'movie', label: 'search.typeMovies' },
  { value: 'series', label: 'search.typeSeries' },
]

/** All · Movies · Series: a segmented control (DESIGN.md) over the results. */
function TypeSwitch({ value, onChange }: { value: SearchType; onChange: (v: SearchType) => void }) {
  const { t } = useTranslation()
  return (
    // preventDefault on mousedown: the field keeps the focus, so the list stays open.
    <div role="group" aria-label={t('search.type')} className="mx-1.5 mt-1 mb-1.5 inline-grid grid-cols-3 rounded-xl bg-bg p-1" onMouseDown={(e) => e.preventDefault()}>
      {TYPES.map((o) => (
        <button
          key={o.value}
          type="button"
          aria-pressed={value === o.value}
          onClick={() => onChange(o.value)}
          className={`min-h-8 rounded-lg px-3 text-xs font-semibold [@media(pointer:coarse)]:min-h-10 ${value === o.value ? 'bg-surface text-text shadow-sm' : 'text-muted hover:text-text'}`}
        >
          {t(o.label)}
        </button>
      ))}
    </div>
  )
}

function ResultRow({ movie: m, active, id, onOpen }: { movie: SearchItem; active: boolean; id: string; onOpen: (e: ReactMouseEvent<HTMLAnchorElement>) => void }) {
  const { t } = useTranslation()
  const locale = useLocale()
  const add = useAddToLibrary(locale)
  const toast = useToast()
  const sub = [m.originalTitle !== m.title ? m.originalTitle : null, m.year].filter(Boolean).join(' · ')
  return (
    // The option is the row; the title is a real link inside it (a new tab, a copied address), kept out of the Tab order:
    // the keyboard stays in the field (arrows and Enter). "+ Add" is beside the link, not inside it.
    <div id={id} role="option" aria-selected={active} className={`flex items-center gap-1 rounded-xl ${active ? 'bg-bg ring-2 ring-focus ring-inset' : 'hover:bg-bg'}`}>
      <Link to={m.type === 'series' ? `/series/${m.id}` : `/movies/${m.id}`} tabIndex={-1} onClick={onOpen} className="flex min-w-0 flex-1 items-center gap-3 rounded-xl py-1.5 pl-2">
        <Poster path={m.posterPath} title={m.title} size="xs" className="w-9 shrink-0 rounded-md" />
        <div className="min-w-0 flex-1">
          <div className="flex min-w-0 items-center gap-2">
            <span className="truncate font-bold">{m.title}</span>
            <span className="shrink-0 rounded-md bg-raised px-1.5 py-px text-[11px] font-semibold text-muted">
              {t(m.type === 'series' ? 'search.seriesBadge' : 'search.movieBadge')}
            </span>
          </div>
          {sub && <div className="truncate text-xs text-muted">{sub}</div>}
        </div>
      </Link>
      <div className="flex shrink-0 items-center pr-2">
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
