import { useEffect, useRef, useState, type KeyboardEvent, type MouseEvent as ReactMouseEvent, type ReactNode } from 'react'
import { useTranslation } from 'react-i18next'
import { Link, useLocation, useNavigate } from 'react-router'
import { hasLibraryType, onlyType, useAdminView, type Account } from '../api/auth'
import { useAddToLibrary, useBookSearch, useMangaSearch, useSearch, type PersonHit, type SearchItem, type SearchSection, type SearchType } from '../api/catalog'
import { movieErrorMessage, readErrorMessage } from '../lib/errors'
import { personRoleName } from '../lib/jobs'
import { SEARCH_INPUT_ID } from '../lib/search'
import { hitPath, mergeSearchView, searchRows, type SearchRow } from '../lib/searchView'
import { STATUS_TEXT, statusKindOf, statusText } from '../lib/status'
import { useToast } from '../lib/toast'
import { useDebounced } from '../lib/useDebounced'
import { useLocale } from '../lib/useLocale'
import { useMediaQuery } from '../lib/useMediaQuery'
import { PersonPhoto } from './PeopleBits'
import { Poster } from './Poster'
import { StatusChip } from './StatusChip'
import { Search } from 'lucide-react'

/**
 * Search in the header, over titles and people. Results open right under the field. Above them All · Movies · Series ·
 * Books · Manga · People narrows the search (every tab always: search finds every type; kept while the app is open). The server ranks: on All the best result is on top, then a section per type (up to four rows and
 * "All movies →", which opens that tab), the best-matching section first. The catalog and TMDB come in one answer when
 * the typing pauses; books from Open Library and manga from AniList come later (on All, their own tab and People, after
 * a longer pause: Open Library asks for a request a second) and fill their sections where they are, below what is shown,
 * so nothing moves. A result opens its
 * page (a click or Enter; the arrows walk the rows); opening one puts it in the catalog. A title of a type turned off
 * has no "+ Add" here, its page asks first. Without a TMDB key only the catalog is searched (the administrator is told).
 */
export function SearchBox({ account }: { account: Account }) {
  const { t } = useTranslation()
  const locale = useLocale()
  const [q, setQ] = useState('')
  const [open, setOpen] = useState(false)
  const [activeKey, setActiveKey] = useState<string | null>(null)
  const [chosen, setChosen] = useState<SearchType>('all')
  const boxRef = useRef<HTMLDivElement>(null)
  const inputRef = useRef<HTMLInputElement>(null)
  // On a phone the field is narrow (the logo and the avatar share the bar): a short hint fits whole.
  const phone = useMediaQuery('(width < 600px)')
  const navigate = useNavigate()
  const location = useLocation()
  const admin = useAdminView(account)

  const withBooks = hasLibraryType(account, 'book')
  const withManga = hasLibraryType(account, 'manga')
  // Every tab, whatever the library holds: search finds every type.
  const tab = chosen
  const trimmed = q.trim()
  // The server asks TMDB with the catalog, so the search waits for a short pause in the typing; Open Library asks
  // clients to keep to a request a second: a longer pause before it is asked, once per phrase.
  const mainQ = useDebounced(trimmed, 250)
  const lateQ = useDebounced(trimmed, 700)
  const wantsBooks = tab === 'all' || tab === 'book' || tab === 'person'
  const wantsManga = tab === 'all' || tab === 'manga' || tab === 'person'
  const main = useSearch(mainQ, locale, tab)
  const books = useBookSearch(lateQ, locale, wantsBooks)
  const manga = useMangaSearch(lateQ, locale, wantsManga)

  // The hint names what can be found: everything, and books alone on the Books tab, in My books and with books the
  // library's only type.
  const onBooks = tab === 'book' || (withBooks && (onlyType(account) === 'book' || location.pathname === '/books' || location.pathname.startsWith('/books/')))
  const onManga = tab === 'manga' || (withManga && (onlyType(account) === 'manga' || location.pathname === '/manga' || location.pathname.startsWith('/manga/')))
  // With manga in the library, the general hint and the field's name name them too.
  const placeholderKey = onBooks ? 'search.placeholderBooks' : onManga ? 'search.placeholderManga' : withManga ? 'search.placeholderWithManga' : 'search.placeholder'

  const mainPending = mainQ !== trimmed || (main.isFetching && !main.data)
  const booksPending = wantsBooks && !!trimmed && (lateQ !== trimmed || (books.isFetching && !books.data))
  const mangaPending = wantsManga && !!trimmed && (lateQ !== trimmed || (manga.isFetching && !manga.data))
  // The late answers are merged into this phrase's answer only.
  const booksFit = wantsBooks && lateQ === mainQ && books.data !== undefined
  const mangaFit = wantsManga && lateQ === mainQ && manga.data !== undefined
  // When the main search fails, the books (if they came) are still shown.
  const answer = main.data ?? (main.isError ? { top: null, sections: [], tmdb: null } : undefined)
  const view = answer && mainQ === trimmed ? mergeSearchView(answer, { books: booksFit ? books.data : undefined, manga: mangaFit ? manga.data : undefined }, tab) : null
  // The keyboard walks exactly the rows on screen; the highlighted one is kept by what it is, so rows added below
  // never move the highlight.
  const rows = view ? searchRows(view, tab) : []
  const activeIndex = rows.findIndex((r) => r.key === activeKey)
  const activeRow = rows[activeIndex]
  const searching = mainPending || booksPending || mangaPending
  const failed = main.isError || main.data?.tmdb === 'failed' || (wantsBooks && (books.isError || (booksFit && books.data?.openLibrary === 'failed'))) || (wantsManga && (manga.isError || (mangaFit && manga.data?.anilist === 'failed')))
  // Open Library asked to slow down: its own words, as on the book page.
  const busy = wantsBooks && booksFit && books.data?.openLibrary === 'busy'
  const mangaBusy = wantsManga && mangaFit && manga.data?.anilist === 'busy'
  const noKey = main.data?.tmdb === 'no_key'
  const hits = rows.filter((r) => r.kind === 'hit').length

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
    setActiveKey(null)
  }

  const chooseTab = (v: SearchType) => {
    setChosen(v)
    setActiveKey(null)
    inputRef.current?.focus()
  }

  // A result's page; a title or a person not in the catalog yet is imported by the page itself. The field lets go of
  // the focus so the page is not covered by the list again.
  const openRow = (r: SearchRow) => {
    if (r.kind === 'more') {
      chooseTab(r.type)
      return
    }
    setOpen(false)
    inputRef.current?.blur()
    void navigate(hitPath(r.hit))
  }

  const onKeyDown = (e: KeyboardEvent<HTMLInputElement>) => {
    if (e.key === 'Escape') {
      setOpen(false)
      inputRef.current?.blur()
    } else if (e.key === 'ArrowDown' && rows.length) {
      e.preventDefault()
      setOpen(true)
      setActiveKey(rows[Math.min(activeIndex + 1, rows.length - 1)]?.key ?? null)
    } else if (e.key === 'ArrowUp' && rows.length) {
      e.preventDefault()
      setActiveKey(rows[Math.max(activeIndex - 1, 0)]?.key ?? null)
    } else if (e.key === 'Enter' && activeRow) {
      e.preventDefault()
      openRow(activeRow)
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

  // A row as an option of the list: its id for aria-activedescendant, highlighted when the keyboard is on it.
  const option = (r: SearchRow) => ({ id: `search-row-${rows.indexOf(r)}`, active: r.key === activeKey })
  const onRowClick = (e: ReactMouseEvent<HTMLAnchorElement>) => {
    // Ctrl/⌘/Shift-click opens a new tab or window: the list stays.
    if (e.ctrlKey || e.metaKey || e.shiftKey || e.altKey) return
    setOpen(false)
    inputRef.current?.blur()
  }
  const hitRow = (r: SearchRow) =>
    r.kind !== 'hit' ? null : r.hit.type === 'person' ? (
      <PersonResult key={r.key} person={r.hit} {...option(r)} onOpen={onRowClick} />
    ) : (
      <ResultRow key={r.key} movie={r.hit} typeOn={hasLibraryType(account, r.hit.type)} {...option(r)} onOpen={onRowClick} />
    )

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
        aria-expanded={open && trimmed.length > 0}
        aria-controls="search-results"
        aria-activedescendant={activeIndex >= 0 ? `search-row-${activeIndex}` : undefined}
        aria-label={t(withManga ? 'search.labelWithManga' : 'search.label')}
        placeholder={t(phone ? 'search.placeholderShort' : placeholderKey)}
        autoComplete="off"
        value={q}
        onChange={(e) => {
          setQ(e.target.value)
          setOpen(true)
          setActiveKey(null)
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
      {open && trimmed && (
        <div className="absolute inset-x-0 top-full z-30 mt-1.5 max-h-[70vh] max-[600px]:inset-x-2 overflow-auto rounded-2xl border border-line bg-surface p-1.5 shadow-2xl">
          {/* Beside the listbox, not in it: a listbox holds only options. */}
          <TypeSwitch tabs={TABS} value={tab} onChange={chooseTab} />
          <div id="search-results" role="listbox" aria-label={t('search.results')}>
            {view?.top && (
              <Group id="search-top" label={t('search.top')}>
                {hitRow(rows[0]!)}
              </Group>
            )}
            {view?.sections.map((s) => (
              <Group key={s.type} id={`search-section-${s.type}`} label={tab === 'all' ? t(SECTION_TEXT[s.type].heading) : null}>
                {rows.filter((r) => r.kind === 'hit' && r.key.startsWith(`${s.type}:`)).map(hitRow)}
                {tab === 'all' &&
                  rows
                    .filter((r) => r.key === `more:${s.type}`)
                    .map((r) => <MoreRow key={r.key} section={s} {...option(r)} onChoose={() => chooseTab(s.type)} />)}
              </Group>
            ))}
            {searching ? (
              <Note>{t('search.searching')}</Note>
            ) : failed ? (
              <Note>{t('search.partial')}</Note>
            ) : busy ? (
              <Note>{t('search.booksBusy')}</Note>
            ) : mangaBusy ? (
              <Note>{t('search.mangaBusy')}</Note>
            ) : hits === 0 ? (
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

function Note({ children }: { children: ReactNode }) {
  return <p className="mx-1.5 my-1 rounded-xl bg-bg px-3 py-2.5 text-sm text-muted">{children}</p>
}

/** A group of options with its heading (none on a type's tab: the tab says it). */
function Group({ id, label, children }: { id: string; label: string | null; children: ReactNode }) {
  return (
    <div role="group" aria-labelledby={label ? id : undefined} className="mb-1">
      {label && (
        <div id={id} role="presentation" className="mx-2 mt-2 mb-0.5 text-[11px] font-bold tracking-wide text-muted uppercase">
          {label}
        </div>
      )}
      {children}
    </div>
  )
}

type TypeLabel = 'search.typeAll' | 'search.typeMovies' | 'search.typeSeries' | 'search.typeBooks' | 'search.typeManga' | 'search.typePeople'
type MoreLabel = 'search.allMovies' | 'search.allSeries' | 'search.allBooks' | 'search.allManga' | 'search.allPeople'

const TABS: { value: SearchType; label: TypeLabel }[] = [
  { value: 'all', label: 'search.typeAll' },
  { value: 'movie', label: 'search.typeMovies' },
  { value: 'series', label: 'search.typeSeries' },
  { value: 'book', label: 'search.typeBooks' },
  { value: 'manga', label: 'search.typeManga' },
  { value: 'person', label: 'search.typePeople' },
]

const SECTION_TEXT: Record<SearchSection['type'], { heading: TypeLabel; more: MoreLabel }> = {
  movie: { heading: 'search.typeMovies', more: 'search.allMovies' },
  series: { heading: 'search.typeSeries', more: 'search.allSeries' },
  book: { heading: 'search.typeBooks', more: 'search.allBooks' },
  manga: { heading: 'search.typeManga', more: 'search.allManga' },
  person: { heading: 'search.typePeople', more: 'search.allPeople' },
}

/** All · Movies · Series · Books · Manga · People (the types of the library, and people): a segmented control (DESIGN.md) over the results. */
function TypeSwitch({ tabs, value, onChange }: { tabs: typeof TABS; value: SearchType; onChange: (v: SearchType) => void }) {
  const { t } = useTranslation()
  return (
    // preventDefault on mousedown: the field keeps the focus, so the list stays open.
    <div role="group" aria-label={t('search.type')} className="mx-1.5 mt-1 mb-1.5 inline-flex max-w-[calc(100%-0.75rem)] overflow-x-auto rounded-xl bg-bg p-1" onMouseDown={(e) => e.preventDefault()}>
      {tabs.map((o) => (
        <button
          key={o.value}
          type="button"
          aria-pressed={value === o.value}
          onClick={() => onChange(o.value)}
          className={`min-h-8 shrink-0 rounded-lg px-3 text-xs font-semibold [@media(pointer:coarse)]:min-h-10 ${value === o.value ? 'bg-surface text-text shadow-sm' : 'text-muted hover:text-text'}`}
        >
          {t(o.label)}
        </button>
      ))}
    </div>
  )
}

/** A section's "All movies →": opens the type's tab (a click or Enter). */
function MoreRow({ section, id, active, onChoose }: { section: SearchSection; id: string; active: boolean; onChoose: () => void }) {
  const { t } = useTranslation()
  return (
    <div
      id={id}
      role="option"
      aria-selected={active}
      onMouseDown={(e) => e.preventDefault()}
      onClick={onChoose}
      className={`mx-0 cursor-pointer rounded-xl px-2 py-1.5 text-xs font-semibold text-accent-text ${active ? 'bg-bg ring-2 ring-focus ring-inset' : 'hover:bg-bg'}`}
    >
      {t(SECTION_TEXT[section.type].more)}
    </div>
  )
}

function PersonResult({ person: p, id, active, onOpen }: { person: PersonHit; id: string; active: boolean; onOpen: (e: ReactMouseEvent<HTMLAnchorElement>) => void }) {
  const { t } = useTranslation()
  const role = p.knownFor ? personRoleName(t, p.knownFor, p.onlyBooks, p.onlyManga) : null
  const sub = [role, p.knownWorks.join(', ')].filter(Boolean).join(' · ')
  return (
    // Like a title's row: the option is the row, the name a real link inside it kept out of the Tab order.
    <div id={id} role="option" aria-selected={active} className={`flex items-center gap-1 rounded-xl ${active ? 'bg-bg ring-2 ring-focus ring-inset' : 'hover:bg-bg'}`}>
      <Link to={hitPath(p)} tabIndex={-1} onClick={onOpen} className="flex min-w-0 flex-1 items-center gap-3 rounded-xl py-1.5 pl-2 pr-2">
        <PersonPhoto person={{ id: p.id, name: p.name, profilePath: p.photoPath || null }} round className="w-9 shrink-0" />
        <div className="min-w-0 flex-1">
          <div className="flex min-w-0 items-center gap-2">
            <span className="truncate font-bold">{p.name}</span>
            <span className="shrink-0 rounded-md bg-raised px-1.5 py-px text-[11px] font-semibold text-muted">{t('search.personBadge')}</span>
          </div>
          {sub && <div className="truncate text-xs text-muted">{sub}</div>}
        </div>
      </Link>
    </div>
  )
}

function ResultRow({ movie: m, typeOn, active, id, onOpen }: { movie: SearchItem; typeOn: boolean; active: boolean; id: string; onOpen: (e: ReactMouseEvent<HTMLAnchorElement>) => void }) {
  const { t } = useTranslation()
  const locale = useLocale()
  const add = useAddToLibrary(locale)
  const toast = useToast()
  const reads = m.type === 'book' || m.type === 'manga'
  // A book's or a manga's second line: its authors or makers, then the year (it has no other title shown here).
  const sub = (reads ? [m.authors?.join(', '), m.year] : [m.originalTitle !== m.title ? m.originalTitle : null, m.year]).filter(Boolean).join(' · ')
  return (
    // The option is the row; the title is a real link inside it (a new tab, a copied address), kept out of the Tab order:
    // the keyboard stays in the field (arrows and Enter). "+ Add" is beside the link, not inside it.
    <div id={id} role="option" aria-selected={active} className={`flex items-center gap-1 rounded-xl ${active ? 'bg-bg ring-2 ring-focus ring-inset' : 'hover:bg-bg'}`}>
      <Link to={hitPath(m)} tabIndex={-1} onClick={onOpen} className="flex min-w-0 flex-1 items-center gap-3 rounded-xl py-1.5 pl-2">
        <Poster path={m.posterPath} title={m.title} size="xs" className="w-9 shrink-0 rounded-md" />
        <div className="min-w-0 flex-1">
          <div className="flex min-w-0 items-center gap-2">
            <span className="truncate font-bold">{m.title}</span>
            <span className="shrink-0 rounded-md bg-raised px-1.5 py-px text-[11px] font-semibold text-muted">
              {t(m.type === 'series' ? 'search.seriesBadge' : m.type === 'book' ? 'search.bookBadge' : m.type === 'manga' ? 'search.mangaBadge' : 'search.movieBadge')}
            </span>
          </div>
          {sub && <div className="truncate text-xs text-muted">{sub}</div>}
        </div>
      </Link>
      <div className="flex shrink-0 items-center pr-2">
        {!typeOn ? null : m.entry ? (
          <StatusChip status={m.entry.status} type={statusKindOf(m.type)} />
        ) : (
          <button
            type="button"
            disabled={add.isPending || add.isSuccess}
            onClick={() =>
              add.mutate(
                { id: m.id, status: 'planning' },
                {
                  onSuccess: (item) => toast.show(t('toast.added', { title: item.title, status: t(reads ? statusText(item.entry.status, statusKindOf(m.type)) : STATUS_TEXT[item.entry.status]) })),
                  onError: (err) => toast.show(m.type === 'book' || m.type === 'manga' ? readErrorMessage(t, m.type, err) : movieErrorMessage(t, err)),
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
