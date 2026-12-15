import { useEffect, useMemo, useRef, useState, type KeyboardEvent, type MouseEvent as ReactMouseEvent, type ReactNode } from 'react'
import { useTranslation } from 'react-i18next'
import { Link, useLocation, useNavigate } from 'react-router'
import { hasLibraryType, onlyType, useAdminView, type Account } from '../api/auth'
import { useOpenLibrarySearch } from '../api/books'
import { useAddToLibrary, useCatalogSearch, useTMDBSearch, type SearchItem, type SearchType } from '../api/catalog'
import { bookErrorMessage, movieErrorMessage } from '../lib/errors'
import { SEARCH_INPUT_ID } from '../lib/search'
import { STATUS_TEXT, statusText } from '../lib/status'
import { useToast } from '../lib/toast'
import { useDebounced } from '../lib/useDebounced'
import { useLocale } from '../lib/useLocale'
import { useMediaQuery } from '../lib/useMediaQuery'
import { Poster } from './Poster'
import { StatusChip } from './StatusChip'
import { Search } from 'lucide-react'

/**
 * Search in the header, over movies, series and books. Results open right under the
 * field as one list: the catalog's matches at once (my library first), then
 * titles found elsewhere a moment later, added below so nothing already shown
 * moves. Above them, All · Movies · Series (· Books, when the library holds books) narrows the search to one type
 * (kept while the app is open). The Books tab alone also asks Open Library, when the typing pauses
 * (the catalog's books come on every tab, never Open Library). The search is of the catalog: every type,
 * whatever the user's library holds (Settings → Library); a title of a type
 * turned off has no "+ Add" here, its page asks first. People don't see where a title comes from;
 * opening one's page puts it in the catalog. A result opens its page (a click or Enter). Without a TMDB key only the catalog is searched (the administrator is told).
 */
export function SearchBox({ account }: { account: Account }) {
  const { t } = useTranslation()
  const locale = useLocale()
  const [q, setQ] = useState('')
  const [open, setOpen] = useState(false)
  const [active, setActive] = useState(-1)
  const [type, setType] = useState<SearchType>('all')
  const boxRef = useRef<HTMLDivElement>(null)
  const inputRef = useRef<HTMLInputElement>(null)
  // On a phone the field is narrow (the logo and the avatar share the bar): a short hint fits whole.
  const phone = useMediaQuery('(width < 600px)')
  const navigate = useNavigate()
  const location = useLocation()
  const admin = useAdminView(account)

  // The catalog answers at once, so it follows the typing closely; TMDB is
  // asked only when the typing pauses (every request to it is on purpose).
  const localQ = useDebounced(q.trim(), 120)
  const tmdbQ = useDebounced(q.trim(), 400)
  // Open Library asks clients to keep to a request a second: a longer pause before the Books tab asks it.
  const olQ = useDebounced(q.trim(), 700)
  const books = type === 'book'
  // The hint names what can be found. The search is of the whole catalog, so movies and series are always named;
  // books too while the library holds them, and books alone on the Books tab, in My books and with books the only type.
  const withBooks = hasLibraryType(account, 'book')
  const onBooks = withBooks && (books || onlyType(account) === 'book' || location.pathname === '/books' || location.pathname.startsWith('/books/'))
  const placeholderKey = onBooks ? 'search.placeholderBooks' : withBooks ? 'search.placeholderWithBooks' : 'search.placeholder'
  const local = useCatalogSearch(localQ, locale, type)
  const tmdb = useTMDBSearch(tmdbQ, locale, books ? 'all' : type, !books)
  const ol = useOpenLibrarySearch(olQ, locale, books)

  // While a new type's answer is on its way the previous one is kept on screen:
  // only its titles of the chosen type are shown.
  const ofType = (m: SearchItem) => type === 'all' || m.type === type
  const localResults = useMemo(
    () => (localQ ? (local.data?.results ?? []).filter((m) => type === 'all' || m.type === type) : []),
    [localQ, local.data, type],
  )
  const shownIds = new Set(localResults.map((m) => m.id))
  const tmdbPending = !books && !!q.trim() && (tmdbQ !== q.trim() || (tmdb.isFetching && !tmdb.data))
  const olPending = books && !!q.trim() && (olQ !== q.trim() || (ol.isFetching && !ol.data))
  // Kept results of another type (placeholder data) are not this search's answer: it is still on its way.
  const localPending = localQ !== q.trim() || (local.isFetching && (!local.data || local.isPlaceholderData))
  // TMDB's rows wait for the catalog's (unless that search failed): they go
  // below it, and rows on screen must never move.
  const localDone = localQ === q.trim() && !local.isPlaceholderData && (local.isSuccess || local.isError)
  const tmdbReady = !books && localDone && !!tmdbQ && !!tmdb.data?.available && !tmdb.isError && !tmdbPending
  const olReady = books && localDone && !!olQ && !!ol.data?.available && !ol.isError && !olPending
  const moreResults: SearchItem[] = tmdbReady
    ? tmdb.data!.results.filter((m) => ofType(m) && !shownIds.has(m.id))
    : olReady
      ? ol.data!.results.filter((m) => !shownIds.has(m.id))
      : []
  // The keyboard walks exactly the rows on screen.
  const rows = [...localResults, ...moreResults]
  const searching = tmdbPending || olPending || localPending
  const noKey = !books && tmdb.data && !tmdb.data.available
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
    void navigate(titlePath(m))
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
        aria-label={t(withBooks ? 'search.labelWithBooks' : 'search.label')}
        placeholder={t(phone ? 'search.placeholderShort' : placeholderKey)}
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
          <TypeSwitch
            books={hasLibraryType(account, 'book')}
            value={type}
            onChange={(v) => {
              setType(v)
              setActive(-1)
              inputRef.current?.focus()
            }}
          />
          <div id="search-results" role="listbox" aria-label={t('search.results')}>
            {rows.map((m, i) => (
              <ResultRow key={m.id} movie={m} typeOn={hasLibraryType(account, m.type)} active={i === activeIndex} id={`search-row-${i}`} onOpen={(e) => {
                  // Ctrl/⌘/Shift-click opens a new tab or window: the list stays.
                  if (e.ctrlKey || e.metaKey || e.shiftKey || e.altKey) return
                  setOpen(false)
                  inputRef.current?.blur()
                }} />
            ))}
            {searching ? (
              <Note>{t('search.searching')}</Note>
            ) : (tmdb.isError && tmdbQ && !books) || (ol.isError && olQ && books) ? (
              <Note>{t('search.partial')}</Note>
            ) : rows.length === 0 ? (
              <Note>{t('search.nothing')}</Note>
            ) : null}
            {noKey && admin && !searching && (
              <Note>
                {t('search.noKeyAdmin')}{' '}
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

/** The address of a result's page. */
const titlePath = (m: SearchItem) => `/${m.type === 'series' ? 'series' : m.type === 'book' ? 'books' : 'movies'}/${m.id}`

function Note({ children }: { children: ReactNode }) {
  return <p className="mx-1.5 my-1 rounded-xl bg-bg px-3 py-2.5 text-sm text-muted">{children}</p>
}

const TYPES: { value: SearchType; label: 'search.typeAll' | 'search.typeMovies' | 'search.typeSeries' | 'search.typeBooks' }[] = [
  { value: 'all', label: 'search.typeAll' },
  { value: 'movie', label: 'search.typeMovies' },
  { value: 'series', label: 'search.typeSeries' },
  { value: 'book', label: 'search.typeBooks' },
]

/** All · Movies · Series (· Books while the library holds books): a segmented control (DESIGN.md) over the results. */
function TypeSwitch({ value, onChange, books }: { value: SearchType; onChange: (v: SearchType) => void; books: boolean }) {
  const { t } = useTranslation()
  const shown = TYPES.filter((o) => books || o.value !== 'book')
  return (
    // preventDefault on mousedown: the field keeps the focus, so the list stays open.
    <div role="group" aria-label={t('search.type')} className={`mx-1.5 mt-1 mb-1.5 inline-grid rounded-xl bg-bg p-1 ${shown.length === 4 ? 'grid-cols-4' : 'grid-cols-3'}`} onMouseDown={(e) => e.preventDefault()}>
      {shown.map((o) => (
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

function ResultRow({ movie: m, typeOn, active, id, onOpen }: { movie: SearchItem; typeOn: boolean; active: boolean; id: string; onOpen: (e: ReactMouseEvent<HTMLAnchorElement>) => void }) {
  const { t } = useTranslation()
  const locale = useLocale()
  const add = useAddToLibrary(locale)
  const toast = useToast()
  const book = m.type === 'book'
  // A book's second line: its authors, then the year (a book has no other title).
  const sub = (book ? [m.authors?.join(', '), m.year] : [m.originalTitle !== m.title ? m.originalTitle : null, m.year]).filter(Boolean).join(' · ')
  return (
    // The option is the row; the title is a real link inside it (a new tab, a copied address), kept out of the Tab order:
    // the keyboard stays in the field (arrows and Enter). "+ Add" is beside the link, not inside it.
    <div id={id} role="option" aria-selected={active} className={`flex items-center gap-1 rounded-xl ${active ? 'bg-bg ring-2 ring-focus ring-inset' : 'hover:bg-bg'}`}>
      <Link to={titlePath(m)} tabIndex={-1} onClick={onOpen} className="flex min-w-0 flex-1 items-center gap-3 rounded-xl py-1.5 pl-2">
        <Poster path={m.posterPath} title={m.title} size="xs" className="w-9 shrink-0 rounded-md" />
        <div className="min-w-0 flex-1">
          <div className="flex min-w-0 items-center gap-2">
            <span className="truncate font-bold">{m.title}</span>
            <span className="shrink-0 rounded-md bg-raised px-1.5 py-px text-[11px] font-semibold text-muted">
              {t(m.type === 'series' ? 'search.seriesBadge' : book ? 'search.bookBadge' : 'search.movieBadge')}
            </span>
          </div>
          {sub && <div className="truncate text-xs text-muted">{sub}</div>}
        </div>
      </Link>
      <div className="flex shrink-0 items-center pr-2">
        {!typeOn ? null : m.entry ? (
          <StatusChip status={m.entry.status} type={book ? 'book' : undefined} />
        ) : (
          <button
            type="button"
            disabled={add.isPending || add.isSuccess}
            onClick={() =>
              add.mutate(
                { id: m.id, status: 'planning' },
                {
                  onSuccess: (item) => toast.show(t('toast.added', { title: item.title, status: t(book ? statusText(item.entry.status, 'book') : STATUS_TEXT[item.entry.status]) })),
                  onError: (err) => toast.show(book ? bookErrorMessage(t, err) : movieErrorMessage(t, err)),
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
