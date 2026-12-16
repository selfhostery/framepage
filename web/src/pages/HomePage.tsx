import { useEffect, useId, useRef, type ReactNode } from 'react'
import { useTranslation } from 'react-i18next'
import { Link, Navigate, useLocation } from 'react-router'
import { Check, Search, Server } from 'lucide-react'
import { useLibraryMovies, type LibraryMovie } from '../api/catalog'
import { onlyType, hasLibraryType, useAccount } from '../api/auth'
import { useMedia } from '../api/media'
import { useMyBooks, type BookLibraryItem } from '../api/books'
import { useMyManga, type MangaLibraryItem } from '../api/manga'
import { useMySeries, type SeriesLibraryItem } from '../api/series'
import { Poster } from '../components/Poster'
import { StatusChip } from '../components/StatusChip'
import { OnServerMark } from '../components/ServerBits'
import { PlexLogo } from '../components/PlexLogo'
import { ShortPlexProgress } from '../components/WatchBits'
import { Button } from '../components/ui/Button'
import { errorMessage } from '../lib/errors'
import { episodePath } from '../lib/episodes'
import { useEpisodeCode, useMarkNext } from '../lib/markNext'
import { focusSearch } from '../lib/search'
import { useLocale } from '../lib/useLocale'

/** The filters My movies kept in the address when it lived at /: such an old link opens /movies with them. */
const OLD_LIST_PARAMS = ['status', 'sort', 'category', 'kind', 'server']

/** / — Home: what the user is in the middle of. An old My movies link (/?status=…) goes on to /movies. */
export function HomePage() {
  const { search } = useLocation()
  const params = new URLSearchParams(search)
  if (OLD_LIST_PARAMS.some((p) => params.has(p))) return <Navigate to={{ pathname: '/movies', search }} replace />
  return <Home />
}

const GRID = 'grid grid-cols-[repeat(auto-fill,minmax(150px,1fr))] gap-5'

/**
 * Continue watching: the movies and the series with the status Watching and the
 * books and manga with the status Reading, each from its own library request (the last action
 * first, `sort=activity`), shown as soon as it arrives. Another type joins
 * as one more block here. A new user gets the first steps instead; a user with a
 * library but nothing in progress, a short note.
 */
/** A type the user turned off: an empty library that is never asked for. */
const OFF = { data: { items: [] as never[], total: 0 }, isSuccess: true, isPending: false, isError: false, error: null }

function Home() {
  const { t } = useTranslation()
  const locale = useLocale()
  const account = useAccount()
  const showMovies = hasLibraryType(account, 'movie')
  const showSeries = hasLibraryType(account, 'series')
  const movieList = useLibraryMovies(locale, 'watching', 'activity', 'all', 'any', showMovies)
  const showBooks = hasLibraryType(account, 'book')
  const seriesList = useMySeries(locale, 'watching', 'activity', 'all', 'any', showSeries)
  const bookList = useMyBooks(locale, 'watching', 'activity', 'all', showBooks)
  const showManga = hasLibraryType(account, 'manga')
  const mangaList = useMyManga(locale, 'watching', 'activity', 'all', showManga)
  // Only the types the user's library holds (Settings → Library).
  const movies = showMovies ? movieList : OFF
  const series = showSeries ? seriesList : OFF
  const books = showBooks ? bookList : OFF
  const manga = showManga ? mangaList : OFF

  // Only answers that are current: a failed refresh keeps the old data, and its block must show the error.
  const loaded = movies.isSuccess && series.isSuccess && books.isSuccess && manga.isSuccess && movies.data && series.data && books.data && manga.data
  const noList = loaded && movies.data.total === 0 && series.data.total === 0 && books.data.total === 0 && manga.data.total === 0
  const nothingStarted = loaded && movies.data.items.length === 0 && series.data.items.length === 0 && books.data.items.length === 0 && manga.data.items.length === 0

  return (
    <div className="flex flex-col gap-6">
      <h1 id="home-title" tabIndex={-1} className="sr-only">
        {t('home.title')}
      </h1>
      {noList ? (
        <Welcome />
      ) : nothingStarted ? (
        <NothingStarted movies={showMovies} series={showSeries} books={showBooks} manga={showManga} />
      ) : (
        <section aria-labelledby="home-watching" className="flex flex-col gap-6">
          <h2 id="home-watching" tabIndex={-1} className="text-fluid-xl font-extrabold tracking-tight focus:outline-none">
            {t('home.continueWatching')}
          </h2>
          <Block id="home-movies" title={t('nav.movies')} query={movies}>
            {(items: LibraryMovie[]) => items.map((m) => <MovieCard key={m.id} item={m} />)}
          </Block>
          <Block id="home-series" title={t('nav.series')} query={series}>
            {(items: SeriesLibraryItem[]) => items.map((s) => <SeriesCard key={s.id} item={s} />)}
          </Block>
          <Block id="home-books" title={t('nav.books')} query={books}>
            {(items: BookLibraryItem[]) => items.map((b) => <ReadingCard key={b.id} item={b} type="book" />)}
          </Block>
          <Block id="home-manga" title={t('nav.manga')} query={manga}>
            {(items: MangaLibraryItem[]) => items.map((m) => <ReadingCard key={m.id} item={m} type="manga" />)}
          </Block>
        </section>
      )}
    </div>
  )
}

/** One type's part of Continue watching: its heading and cards, its own loading and error; nothing when it has none. */
function Block<T>({ id, title, query, children }: {
  id: string
  title: string
  query: { data?: { items: T[] }; isPending: boolean; isError: boolean; error: unknown }
  children: (items: T[]) => ReactNode
}) {
  const { t } = useTranslation()
  const items = query.data?.items ?? []
  if (!query.isPending && !query.isError && items.length === 0) return null
  return (
    <section aria-labelledby={id} className="flex flex-col gap-3">
      <h3 id={id} className="text-fluid-lg font-bold">
        {title}
      </h3>
      {query.isError ? (
        <p role="alert" className="text-status-drop">
          {errorMessage(t, query.error)}
        </p>
      ) : query.isPending ? (
        <p className="text-muted">{t('common.loading')}</p>
      ) : (
        <ul aria-labelledby={id} className={GRID}>
          {children(items)}
        </ul>
      )}
    </section>
  )
}

/** A movie in progress: its poster and title, and how far Plex got when it knows. */
function MovieCard({ item: m }: { item: LibraryMovie }) {
  return (
    <li>
      <Link to={`/movies/${m.id}`} className="group flex flex-col gap-2">
        <Poster path={m.posterPath} title={m.title} className="transition group-hover:ring-3 group-hover:ring-amber/60">
          {m.onServer && <OnServerMark />}
        </Poster>
        <span className="line-clamp-2 font-bold leading-snug">{m.title}</span>
        {m.year && <span className="text-sm text-muted">{m.year}</span>}
        <ShortPlexProgress progress={m.serverProgress} />
      </Link>
    </li>
  )
}

/** A book or a manga being read: its cover, title and authors or makers, with the status in words (Reading). */
function ReadingCard({ item: b, type }: { item: BookLibraryItem | MangaLibraryItem; type: 'book' | 'manga' }) {
  return (
    <li>
      <Link to={type === 'manga' ? `/manga/${b.id}` : `/books/${b.id}`} className="group flex flex-col gap-2">
        <Poster path={b.posterPath} title={b.title} className="transition group-hover:ring-3 group-hover:ring-amber/60" />
        <span className="line-clamp-2 font-bold leading-snug">{b.title}</span>
        {b.authors.length > 0 && <span className="line-clamp-2 text-sm leading-snug text-muted">{b.authors.join(', ')}</span>}
        <span>
          <StatusChip status={b.entry.status} type={type} />
        </span>
      </Link>
    </li>
  )
}

/** Whether the keyboard has nowhere to be (what had it was taken out of the page). */
const focusLost = () => !document.activeElement || document.activeElement === document.body

/** Where the keyboard goes when the card it was on leaves Home: the section's heading, else the page's. */
function focusHome() {
  ;(document.getElementById('home-watching') ?? document.getElementById('home-title'))?.focus({ preventScroll: true })
}

/**
 * A series in progress: its poster and title, the next episode with its name,
 * and the tick for it (with Undo). The keyboard stays on the card as it
 * changes: on the next episode's button, on "up to date", or, when the card
 * leaves Home, on the section's heading.
 */
function SeriesCard({ item: s }: { item: SeriesLibraryItem }) {
  const { t } = useTranslation()
  const code = useEpisodeCode()
  const markRef = useRef<HTMLButtonElement>(null)
  const doneRef = useRef<HTMLSpanElement>(null)
  // The user acted from this card and hasn't moved on: keep the keyboard here.
  const keep = useRef(false)
  const refocus = () => {
    keep.current = true
    const el = markRef.current ?? doneRef.current
    if (el) el.focus({ preventScroll: true })
    else focusHome()
  }
  const next = useMarkNext(s.id, s.title, { onUndo: refocus, onAccept: () => (keep.current = true) })
  const n = s.progress.upNext
  const left = s.progress.aired - s.progress.watched
  const leftId = useId()

  // The next episode came (or there is none): back to the card if the keyboard went with the old button.
  useEffect(() => {
    if (keep.current && focusLost()) (markRef.current ?? doneRef.current)?.focus({ preventScroll: true })
  }, [n?.season, n?.episode])
  // The card left Home (the series got finished).
  useEffect(
    () => () => {
      if (keep.current) requestAnimationFrame(() => focusLost() && focusHome())
    },
    [],
  )

  return (
    <li
      className="flex flex-col gap-2"
      onBlur={(e) => {
        // Moved on to something else (a removed button blurs with nowhere to go: that isn't moving on).
        if (e.relatedTarget && !e.currentTarget.contains(e.relatedTarget)) keep.current = false
      }}
    >
      <Link to={`/series/${s.id}`} className="group flex flex-col gap-2">
        <Poster path={s.posterPath} title={s.title} className="transition group-hover:ring-3 group-hover:ring-amber/60">
          {s.onServer && <OnServerMark />}
        </Poster>
        <span className="line-clamp-2 font-bold leading-snug">{s.title}</span>
      </Link>
      {n ? (
        <>
          <Link to={episodePath(s.id, n.season, n.episode)} aria-label={t('series.episodeLink', { code: code(n), name: n.name ?? t('series.episode', { n: n.episode }) })} aria-describedby={leftId} className="group flex flex-col text-sm">
            <span id={leftId} className="text-xs text-muted tabular-nums">
              {t('series.nextShort', { code: code(n) })} · {t('series.left', { count: left })}
            </span>
            <span className="line-clamp-2 group-hover:underline">{n.name ?? t('series.episode', { n: n.episode })}</span>
          </Link>
          {/* aria-disabled, not disabled: a disabled button loses the keyboard. */}
          <button
            ref={markRef}
            type="button"
            aria-disabled={next.pending}
            onClick={() => {
              if (next.pending) return
              keep.current = true
              next.mark(n)
            }}
            className="inline-flex min-h-9 cursor-pointer items-center gap-1.5 self-start rounded-lg border border-line px-2.5 text-xs font-semibold hover:border-status-watch hover:text-status-watch aria-disabled:cursor-default aria-disabled:opacity-60 [@media(pointer:coarse)]:min-h-11"
          >
            <Check aria-hidden="true" strokeWidth={2.5} className="size-4" />
            {t('series.markWatched', { code: code(n) })}
          </button>
        </>
      ) : (
        <span ref={doneRef} tabIndex={-1} className="self-start text-xs text-muted">
          {t('series.upToDate')}
        </span>
      )}
    </li>
  )
}

const linkButton =
  'inline-flex min-h-10 items-center justify-center gap-2 rounded-xl bg-raised px-4 text-sm font-bold transition-[background-color] duration-150 hover:bg-[color-mix(in_srgb,var(--text)_12%,var(--raised))] active:bg-[color-mix(in_srgb,var(--text)_22%,var(--raised))] motion-reduce:transition-none [@media(any-pointer:coarse)]:min-h-11'

/** A new user's Home: what Framepage is for and the first steps; connecting Plex only while no Plex account is linked. */
function Welcome() {
  const { t } = useTranslation()
  // With one library type the texts name only it; with books or manga and another type, they name them too.
  const account = useAccount()
  const only = onlyType(account)
  const books = hasLibraryType(account, 'book')
  const manga = hasLibraryType(account, 'manga')
  const watches = hasLibraryType(account, 'movie') || hasLibraryType(account, 'series')
  const reads = !only && (books || manga)
  // Books and manga alone (no movies or series): the texts are about reading.
  const readsOnly = reads && !watches
  const media = useMedia()
  // Shown once the answer says there is none (not while it loads, so it doesn't flash away); also when it can't be asked.
  const plexLinked = media.data ? media.data.accounts.length > 0 : !media.isError
  return (
    <section aria-labelledby="home-welcome" className="flex max-w-2xl flex-col gap-5">
      <div className="flex flex-col gap-2">
        <h2 id="home-welcome" className="text-fluid-xl font-extrabold tracking-tight text-balance">
          {t('home.welcomeTitle')}
        </h2>
        <p className="max-w-prose text-muted">{t(only === 'movie' ? 'home.welcomeTextMovies' : only === 'series' ? 'home.welcomeTextSeries' : only === 'book' ? 'home.welcomeTextBooks' : only === 'manga' ? 'home.welcomeTextManga' : readsOnly ? 'home.welcomeTextReads' : reads ? 'home.welcomeTextWithBooks' : 'home.welcomeText')}</p>
      </div>
      <ol className="flex flex-col gap-3">
        <Step n={1} title={t(only === 'movie' ? 'home.stepFindTitleMovies' : only === 'series' ? 'home.stepFindTitleSeries' : only === 'book' ? 'home.stepFindTitleBooks' : only === 'manga' ? 'home.stepFindTitleManga' : readsOnly ? 'home.stepFindTitleReads' : books && manga ? 'home.stepFindTitleWithBooksManga' : books ? 'home.stepFindTitleWithBooks' : reads ? 'home.stepFindTitleWithManga' : 'home.stepFindTitle')} text={t(only === 'book' || only === 'manga' || readsOnly ? 'home.stepFindTextBooks' : books && manga ? 'home.stepFindTextWithBooksManga' : books ? 'home.stepFindTextWithBooks' : reads ? 'home.stepFindTextWithManga' : 'home.stepFindText')}>
          <Button variant="primary" onClick={focusSearch}>
            <Search aria-hidden="true" strokeWidth={2} className="size-4.5" />
            {t('home.stepFindAction')}
          </Button>
        </Step>
        {!plexLinked && (
          <Step n={2} icon={<PlexLogo />} title={t('home.stepPlexTitle')} text={t('home.stepPlexText')}>
            <Link to="/settings/media" className={linkButton}>
              <Server aria-hidden="true" strokeWidth={1.75} className="size-4.5" />
              {t('home.stepPlexAction')}
            </Link>
          </Step>
        )}
      </ol>
    </section>
  )
}

function Step({ n, icon, title, text, children }: { n: number; icon?: ReactNode; title: string; text: string; children: ReactNode }) {
  return (
    <li className="flex gap-4 rounded-2xl border border-line bg-surface p-5">
      <span aria-hidden="true" className="grid size-8 shrink-0 place-items-center rounded-full bg-raised text-sm font-bold text-accent-text tabular-nums">
        {n}
      </span>
      <div className="flex min-w-0 flex-col items-start gap-3">
        <div className="flex flex-col gap-1">
          <h3 className="flex items-center gap-2 font-bold">
            {icon}
            {title}
          </h3>
          <p className="text-sm text-muted">{text}</p>
        </div>
        {children}
      </div>
    </li>
  )
}

/** Someone with a library but nothing they are watching right now; links to the library pages of the types their library holds. */
function NothingStarted({ movies, series, books, manga }: { movies: boolean; series: boolean; books: boolean; manga: boolean }) {
  const { t } = useTranslation()
  return (
    <section aria-labelledby="home-watching" className="flex flex-col gap-4">
      <h2 id="home-watching" tabIndex={-1} className="text-fluid-xl font-extrabold tracking-tight focus:outline-none">
        {t('home.continueWatching')}
      </h2>
      <div className="flex flex-col items-start gap-4 rounded-2xl border border-line bg-surface p-5">
        <p className="max-w-prose text-muted">{t((books || manga) && (movies || series) ? 'home.nothingStartedMixed' : books && manga ? 'home.nothingStartedReads' : manga ? 'home.nothingStartedManga' : books ? 'home.nothingStartedBooks' : movies && series ? 'home.nothingStarted' : movies ? 'home.nothingStartedMovies' : 'home.nothingStartedSeries')}</p>
        <div className="flex flex-wrap gap-2">
          {movies && (
            <Link to="/movies" className={linkButton}>
              {t('library.myMovies')}
            </Link>
          )}
          {series && (
            <Link to="/series" className={linkButton}>
              {t('library.mySeries')}
            </Link>
          )}
          {books && (
            <Link to="/books" className={linkButton}>
              {t('library.myBooks')}
            </Link>
          )}
          {manga && (
            <Link to="/manga" className={linkButton}>
              {t('library.myManga')}
            </Link>
          )}
        </div>
      </div>
    </section>
  )
}
