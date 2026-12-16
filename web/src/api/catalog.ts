import { MutationObserver, keepPreviousData, useMutation, useQuery, useQueryClient, type QueryClient } from '@tanstack/react-query'
import type { Language } from '../i18n'
import type { Category, CategoryFilter } from '../lib/categories'
import { meKey, type Account } from './auth'
import { ApiError, api, post } from './client'
import type { MovieFranchise } from './franchises'
import { bellKey, type Suggestion } from './media'

export type MovieStatus = 'planning' | 'watching' | 'completed' | 'dropped'

/** Any status in a library: a series also has paused. */
export type Status = MovieStatus | 'paused'

/** A movie's statuses, in the order they are offered. */
export const MOVIE_STATUSES: MovieStatus[] = ['planning', 'watching', 'completed', 'dropped']

/** A series' statuses, in the order they are offered. */
export const SERIES_STATUSES: Status[] = ['planning', 'watching', 'paused', 'completed', 'dropped']

/** A movie in search results and in the library: the short form. */
export interface MovieSummary {
  /** Public id: the one id of a movie, also in the movie page's address. Known for any TMDB movie, in the catalog or not. */
  id: string
  title: string
  originalTitle: string
  year: number | null
  posterPath: string
  /** The signed-in user's own data; null when the movie is not in their library. */
  entry: LibraryEntry | null
}

/** What a search looks for: everything, one title type, or people. */
export type SearchType = 'all' | 'movie' | 'series' | 'book' | 'manga' | 'person'

/** A search result: a movie, a series (its id is a series' id then), a book or a manga. */
export interface SearchItem extends MovieSummary {
  type: 'movie' | 'series' | 'book' | 'manga'
  /** A book's authors' or a manga's makers' names (Open Library's and AniList's search and a person's titles give them); absent for movies and series. */
  authors?: string[]
}

/** A person in the search results. */
export interface PersonHit {
  type: 'person'
  /** The person's public id: their page is /people/{id}. */
  id: string
  name: string
  /** The English name when `name` is another one. */
  originalName: string | null
  photoPath: string
  /** TMDB's department ("Acting", "Directing", …); "" when unknown. */
  knownFor: string
  /** Known only from books: "Writing" reads "Author". */
  onlyBooks: boolean
  /** Known only from manga: "Writing" reads "Mangaka". */
  onlyManga: boolean
  /** One or two titles they are known by. */
  knownWorks: string[]
}

/** A result of the search: a title or a person. */
export type SearchHit = SearchItem | PersonHit

/** A section of the search's results: one type, best first. */
export interface SearchSection {
  type: Exclude<SearchType, 'all'>
  items: SearchHit[]
  /** More were found than `items` shows: All's "All movies →" leads to them. */
  more: boolean
}

/** `GET /search/sections`: the best result on top (All only) and the sections in their order. */
export interface SearchAnswer {
  top: SearchHit | null
  sections: SearchSection[]
  /** What became of TMDB's part; null when it wasn't asked. */
  tmdb: 'ok' | 'no_key' | 'failed' | null
}

/** `GET /search/books`: the books with Open Library's, and the authors whose name matched. */
export interface BookSearchAnswer {
  openLibrary: 'ok' | 'busy' | 'failed' | 'unavailable'
  books: SearchItem[]
  authors: PersonHit[]
}

/** `GET /search/manga`: the manga with AniList's, and the makers whose name matched. */
export interface MangaSearchAnswer {
  anilist: 'ok' | 'busy' | 'failed' | 'unavailable'
  manga: SearchItem[]
  people: PersonHit[]
}

/** A movie with its details (`GET /movies/{id}`): every field is there, null or [] when unknown. */
export interface Movie extends MovieSummary {
  /** Its id on TMDB, for the link to the movie there; not an id to use with the API. */
  tmdbId: number
  releaseDate: string | null
  runtime: number | null
  genres: string[]
  /** Its categories (live action, animation, anime, documentary), in their fixed order. */
  categories: Category[]
  /** An administrator set the categories by hand; imports from TMDB keep them. */
  categoriesManual: boolean
  countries: string[]
  /** ISO 639-1 code of the original language. */
  originalLanguage: string | null
  /** US dollars; null when unknown. */
  budget: number | null
  revenue: number | null
  /** The studios, in TMDB's order. */
  companies: string[]
  /** The release in the country of the answer's language (Russia for ru, Germany for de, the United States for en); null when TMDB has none. */
  release: MovieRelease | null
  overview: string | null
  backdropPath: string | null
  voteAverage: number | null
  voteCount: number | null
  /** Its IMDb id ("tt…"), for the link to the movie on IMDb; null when not known. */
  imdbId: string | null
  /** Ratings from outside TMDB, read from the catalog's own data (a background job fills them). */
  ratings: Ratings
  /** True when posterPath is the user's own choice. */
  posterCustom: boolean
  /** The first actors in billing order; the full list is `GET /movies/{id}/credits`. */
  cast: CastCredit[]
  /** The key crew, one entry per person with their key jobs. */
  makers: Maker[]
  castCount: number
  crewCount: number
  /** The franchise the movie belongs to, with all its movies; null when it has none. */
  franchise: MovieFranchise | null
  /** The main trailer (in the answer's language, else the original one); null when there is none. */
  trailer: Video | null
  /** The videos in the answer's language and the original one, the trailer included. */
  videoCount: number
  /** The media servers the user can open where it is; empty when none, and when access can't be known for sure. */
  onServers: OnServer[]
  /** The user's own rating in Plex (never copied into theirs here); null when none. */
  serverRating: ServerRating | null
  /** A play in progress in Plex; null when none. */
  serverProgress: ServerProgress | null
  /** The plays their media servers reported. */
  watches: Watches
  /** Open suggestions from the user's media servers for it. */
  suggestions: Suggestion[]
}

/** The user's rating on a media server: 0 to 10, halves kept; with several servers, the one rated last. */
export interface ServerRating {
  value: number
  server: string
  ratedAt: string | null
}

/** A play started on a media server and not finished. For a series: its newest episode in progress (season and episode set). */
export interface ServerProgress {
  percent: number
  /** Seconds. */
  position: number
  /** Seconds. */
  duration: number
  server: string
  at: string | null
  season: number | null
  episode: number | null
  /** It was watched before. */
  rewatch: boolean
}

/** The plays of a title the user's media servers reported: how many, the newest, and the newest 20 plays, newest first. */
export interface Watches {
  count: number
  lastAt: string | null
  lastServer: string | null
  plays: WatchPlay[]
}

export interface WatchPlay {
  at: string
  server: string
  /** An episode's season and number; null for a movie. */
  season: number | null
  episode: number | null
}

/** A media server that has a title: its name, its kind and the address that opens the title there. */
export interface OnServer {
  name: string
  kind: 'plex'
  url: string
}

/** The library's server filter: everything, only what is on a server the user can open, or only what is not. */
export type ServerFilter = 'any' | 'yes' | 'no'
export const SERVER_FILTERS: ServerFilter[] = ['any', 'yes', 'no']

/** One YouTube video of a movie. */
export interface Video {
  /** The YouTube video id. */
  key: string
  name: string
  /** TMDB's English kind: Trailer, Teaser, Clip, Featurette, Behind the Scenes, Bloopers, ... */
  type: string
  /** ISO 639-1 code of the video's language. */
  lang: string
  publishedAt: string | null
}

/** A video of the full list. */
export interface ListedVideo extends Video {
  official: boolean
}

/** `GET /movies/{id}/videos`: by type, newest first within a type, in the answer's language and the original one. */
export interface MovieVideos {
  /** The answer's language first, then the original one; a language with no videos is not listed. */
  languages: { lang: string; count: number }[]
  videos: ListedVideo[]
}

export interface MovieRelease {
  country: 'RU' | 'DE' | 'US'
  /** YYYY-MM-DD. */
  date: string | null
  /** The age rating: "16+", "PG-13". */
  certification: string | null
}

/** One source's rating; votes is null when unknown. */
export interface RatingValue {
  value: number
  votes: number | null
}

/** A source with no value at all is null, and so is each rating it lacks. TMDB's own vote is voteAverage. */
export interface Ratings {
  /** 0 to 10. */
  imdb: RatingValue | null
  rottenTomatoes: {
    /** Percent. */
    critics: RatingValue | null
    /** Percent. */
    audience: RatingValue | null
  } | null
  metacritic: {
    /** The Metascore, 0 to 100. */
    critics: RatingValue | null
    /** 0 to 10. */
    users: RatingValue | null
  } | null
  /** The movie's pages at the two sources; IMDb's address is made from imdbId. */
  urls: { rottenTomatoes: string | null; metacritic: string | null }
}

export interface Person {
  /** The person's public id. */
  id: string
  name: string
  profilePath: string | null
}

export interface CastCredit {
  person: Person
  character: string | null
}

export interface Maker {
  person: Person
  /** TMDB's English job names. */
  jobs: string[]
}

/** The names of a movie's directors: the makers with the job "Director". */
export function directorNames(m: Pick<Movie, 'makers'>): string[] {
  return m.makers.filter((mk) => mk.jobs.includes('Director')).map((mk) => mk.person.name)
}

/** A movie that is in the user's library: it has an entry. */
export type ListedMovie = MovieSummary & { entry: LibraryEntry }

/** The user's own data about a movie in their library. */
export interface LibraryEntry {
  status: Status
  rating: number | null // 0.5 … 10 in steps of 0.5
  addedAt: string
  updatedAt: string
}

export interface LibraryEntryPatch {
  status?: Status
  rating?: number | null // null removes the rating
}

/**
 * The search over the catalog and TMDB, ranked by the server: every type of the library and people on All, one type on
 * its tab. No answer of an earlier phrase is kept on screen: the keyboard only ever picks what the phrase found.
 */
export function useSearch(q: string, lang: Language, type: SearchType) {
  return useQuery({
    queryKey: ['search', 'sections', lang, type, q],
    queryFn: () => api<SearchAnswer>(`/search/sections?q=${encodeURIComponent(q)}&lang=${lang}&type=${type}`),
    enabled: q.trim().length > 0,
    staleTime: 30_000,
    retry: false,
  })
}

/**
 * The books with Open Library's and the authors it names: the same answer on every tab, so a phrase asks Open Library
 * once. Open Library asks for a request a second: callers ask after a pause in the typing.
 */
export function useBookSearch(q: string, lang: Language, enabled: boolean) {
  return useQuery({
    queryKey: ['search', 'books', lang, q],
    queryFn: () => api<BookSearchAnswer>(`/search/books?q=${encodeURIComponent(q)}&lang=${lang}`),
    enabled: enabled && q.trim().length > 0,
    staleTime: 5 * 60_000,
    retry: false,
  })
}

/** The manga with AniList's and the makers it names: asked like the books search, once per phrase after a pause. */
export function useMangaSearch(q: string, lang: Language, enabled: boolean) {
  return useQuery({
    queryKey: ['search', 'manga', lang, q],
    queryFn: () => api<MangaSearchAnswer>(`/search/manga?q=${encodeURIComponent(q)}&lang=${lang}`),
    enabled: enabled && q.trim().length > 0,
    staleTime: 5 * 60_000,
    retry: false,
  })
}

/** Looks like a public id of a title, a person or a franchise (the address of their page). */
export const isPublicId = (s: string) => /^[0-9a-hjkmnp-tv-z]{10}$/.test(s)

/**
 * A movie by its public id, for the movie page. The server imports it into the catalog the first time anyone opens it.
 */
export function useMovie(id: string | null, lang: Language) {
  return useQuery({
    queryKey: ['movie', lang, id],
    queryFn: () => api<Movie>(`/movies/${id}?lang=${lang}`),
    enabled: id !== null,
    retry: false,
    // Changes invalidate it explicitly; this keeps a movie that was just
    // loaded from being asked for again right away.
    staleTime: 30_000,
  })
}

export type ListStatusFilter = 'all' | MovieStatus
export type ListSort = 'added' | 'title' | 'year' | 'rating'
/** The orders the server knows: My movies' choices, and the last action first (Home). */
export type ListOrder = ListSort | 'activity'
export const LIST_SORTS: ListSort[] = ['added', 'title', 'year', 'rating']

/** A movie in the user's library, with its categories and its play in progress on their media servers (null when none). */
export type LibraryMovie = ListedMovie & { categories: Category[]; onServer: boolean; serverProgress: ServerProgress | null }

/**
 * The user's library. counts (per status) cover the chosen category and server filter,
 * whatever the status filter; categoryCounts (per category) cover the library narrowed by the server filter, whatever
 * the category and status filters. hasServers: the user can open a media server's library, so the
 * server filter is worth showing.
 */
export interface LibraryMovies {
  items: LibraryMovie[]
  counts: Record<ListStatusFilter, number>
  categoryCounts: Record<CategoryFilter, number>
  /** The whole library, whatever the filters (an empty library is not an empty filter). */
  total: number
  hasServers: boolean
}

/** The user's library filtered by category, server and status and sorted (the server does all of it). */
export function useLibraryMovies(lang: Language, status: ListStatusFilter = 'all', sort: ListOrder = 'added', category: CategoryFilter = 'all', server: ServerFilter = 'any', enabled = true) {
  return useQuery({
    queryKey: ['library', lang, status, sort, category, server],
    // Not asked while the user has movies turned off (the server would refuse).
    enabled,
    queryFn: () => api<LibraryMovies>(`/library?lang=${lang}&status=${status}&sort=${sort}&category=${category}&onServer=${server}`),
    placeholderData: keepPreviousData,
  })
}

/** Adds a movie to the library (the server saves it to the catalog first if needed). */
export function useAddToLibrary(lang: Language) {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (v: { id: string; status: MovieStatus }) => api<ListedMovie>(`/library?lang=${lang}`, post(v)),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ['library'] })
      void qc.invalidateQueries({ queryKey: ['search'] })
      void qc.invalidateQueries({ queryKey: bellKey })
      void qc.invalidateQueries({ queryKey: ['movie'] })
      void qc.invalidateQueries({ queryKey: ['series'] })
      void qc.invalidateQueries({ queryKey: ['book'] })
      void qc.invalidateQueries({ queryKey: ['manga'] })
      void qc.invalidateQueries({ queryKey: ['person'] })
    },
  })
}

/** The signed-in account now: a change that settles after a sign-out (or another sign-in) must not touch what is on screen. */
export const accountOf = (qc: ReturnType<typeof useQueryClient>) => qc.getQueryData<Account | null>(meKey)?.id ?? null

/** The account a change was made by; it is checked again when the change is sent. */
export type Fenced = { account: number | null }

/**
 * A change waits in its series' queue behind the ones before it; if another
 * account has signed in meanwhile, it must not be sent with that session.
 */
export function fence(qc: ReturnType<typeof useQueryClient>, v: Fenced) {
  if (v.account !== accountOf(qc)) throw new ApiError(401, 'account_changed', 'the account that made this change is no longer signed in')
}

/** Changes and the removal of one title's entry share a scope, so they reach the server in the order they were made. */
export const entryScope = (id: string) => ({ id: `entry-${id}` })

/**
 * Changes status or rating. The movie page updates at once (optimistic)
 * and rolls back if the server refuses; then the page is fetched again, so
 * what is shown matches the server. Changes of one movie go to the server
 * one after another (a mutation scope): with quick clicks or arrow keys,
 * parallel requests could arrive out of order and the last one wouldn't win.
 */
export function useUpdateEntry(id: string, lang: Language, kind: 'movie' | 'book' | 'manga' = 'movie') {
  const qc = useQueryClient()
  const key = [kind, lang, id]
  const mutationKey = ['entry', id]
  const m = useMutation({
    mutationKey,
    scope: entryScope(id),
    mutationFn: (v: { patch: LibraryEntryPatch } & Fenced) => {
      fence(qc, v)
      return api<LibraryEntry>(`/library/${id}`, { method: 'PATCH', body: JSON.stringify(v.patch) })
    },
    onMutate: async ({ patch }) => {
      await qc.cancelQueries({ queryKey: key })
      const before = qc.getQueryData<Movie>(key)
      if (before?.entry) {
        const entry = { ...before.entry, ...patch }
        // The server removes the rating of a movie moved to "Plan to watch".
        if (patch.status === 'planning') entry.rating = null
        qc.setQueryData<Movie>(key, { ...before, entry })
      }
      return { before, account: accountOf(qc) }
    },
    onError: (e, _v, ctx) => {
      // Another account has signed in meanwhile: what is on screen is theirs now.
      if (ctx && ctx.account !== accountOf(qc)) return
      // The entry is gone (removed elsewhere): the old snapshot would bring it back on screen.
      // Otherwise take the change back, and once nothing else is queued, ask the server
      // what is really there.
      const gone = e instanceof ApiError && e.code === 'not_in_library'
      if (!gone && ctx?.before) qc.setQueryData(key, ctx.before)
      if (gone || qc.isMutating({ mutationKey }) <= 1) void qc.invalidateQueries({ queryKey: key })
    },
    onSuccess: async (entry, _v, ctx) => {
      if (ctx.account !== accountOf(qc)) return
      // A refetch still in flight would overwrite the saved value with older data.
      await qc.cancelQueries({ queryKey: key })
      // While newer changes are still queued, keep their optimistic values on screen.
      // A page without an entry isn't given this one blindly.
      const cur = qc.getQueryData<Movie>(key)
      const last = qc.isMutating({ mutationKey }) <= 1
      if (cur?.entry && last) qc.setQueryData<Movie>(key, { ...cur, entry })
      // Saved, but the page shows no entry (it was removed and added back
      // elsewhere meanwhile), or a change by hand may have changed the
      // suggestions from Plex: ask the server what is really there.
      if (last) void qc.invalidateQueries({ queryKey: key })
      void qc.invalidateQueries({ queryKey: bellKey })
      // Movies of the same franchise show this one's status in their franchise row.
      qc.setQueriesData<Movie>({ queryKey: ['movie'] }, (m) =>
        m?.franchise?.parts.some((p) => p.id === id)
          ? { ...m, franchise: { ...m.franchise, parts: m.franchise.parts.map((p) => (p.id === id && p.entry ? { ...p, entry } : p)) } }
          : m,
      )
      void qc.invalidateQueries({ queryKey: ['library'] })
      void qc.invalidateQueries({ queryKey: ['search'] })
    },
  })
  // The account is taken when the change is made, not when it is sent (see fence).
  return { ...m, mutate: (v: { patch: LibraryEntryPatch }, o?: Parameters<typeof m.mutate>[1]) => m.mutate({ ...v, account: accountOf(qc) }, o) }
}

function invalidateMovie(qc: ReturnType<typeof useQueryClient>) {
  void qc.invalidateQueries({ queryKey: ['movie'] })
  void qc.invalidateQueries({ queryKey: ['book'] })
  void qc.invalidateQueries({ queryKey: ['manga'] })
  void qc.invalidateQueries({ queryKey: ['series'] })
  void qc.invalidateQueries({ queryKey: ['season'] })
  void qc.invalidateQueries({ queryKey: ['library'] })
  void qc.invalidateQueries({ queryKey: ['search'] })
  // Adding, removing or restoring may change the suggestions from Plex.
  void qc.invalidateQueries({ queryKey: bellKey })
}

/** Removes a movie from the library; resolves to the removed entry (for "Undo"). Runs after the movie's earlier changes. */
export function useRemoveEntry(id: string) {
  const qc = useQueryClient()
  const m = useMutation({
    scope: entryScope(id),
    mutationFn: (v: Fenced) => {
      fence(qc, v)
      return api<LibraryEntry>(`/library/${id}`, { method: 'DELETE' })
    },
    onSuccess: () => invalidateMovie(qc),
  })
  return { ...m, mutate: () => m.mutate({ account: accountOf(qc) }), mutateAsync: () => m.mutateAsync({ account: accountOf(qc) }) }
}

/**
 * Puts a removed entry back exactly as it was. Never replaces: if the movie is in
 * the library again, the server answers `already_in_library` and we just refetch.
 * Same scope as the movie's other changes, so it doesn't overtake them.
 */
export function useRestoreEntry(id: string) {
  const qc = useQueryClient()
  const m = useMutation({
    scope: entryScope(id),
    mutationFn: (v: { entry: LibraryEntry } & Fenced) => {
      fence(qc, v)
      return api<LibraryEntry>(`/library/${id}/restore`, post(v.entry))
    },
    onSuccess: () => invalidateMovie(qc),
    onError: (e) => {
      if (e instanceof ApiError && e.code === 'already_in_library') invalidateMovie(qc)
    },
  })
  return { ...m, mutateAsync: (entry: LibraryEntry) => m.mutateAsync({ entry, account: accountOf(qc) }) }
}

/** A TMDB image straight from TMDB's image server (no key needed; nothing saved on our side). */
export function tmdbImageUrl(baseUrl: string, path: string, size: string): string {
  return `${baseUrl}/${size}${path}`
}

/** Posters TMDB has in the interface language, and which one the user sees now. */
export interface PosterChoices {
  posters: { path: string; width: number; height: number }[]
  defaultPath: string
  currentPath: string
  /** TMDB's image server: the picker loads posters straight from it, so only the chosen one is saved by us. */
  imageBaseUrl: string
}

/** Asks TMDB (through our server) for the posters; call it only while the picker is open. */
export function useMoviePosters(id: string, lang: Language, enabled: boolean) {
  return useQuery({
    queryKey: ['posters', lang, id],
    queryFn: () => api<PosterChoices>(`/library/${id}/posters?lang=${lang}`),
    enabled,
    retry: false,
    gcTime: 0, // not kept after the picker closes: "current" must be fresh next time
  })
}

/** userId: the account that made the choice; the save is not sent for another one. */
type PosterSave = { id: string; lang: Language; path: string | null; accountId: number }
type PosterSaved = { posterPath: string; posterCustom: boolean; previous: string | null }

/** Key shared by all poster saves of one movie (choose and Undo), to tell whether any is running. */
export const posterMutationKey = (id: string) => ['poster', id] as const

/**
 * The options of a poster save for one movie. The scope makes saves for one
 * movie run one after another, like its other changes. After a save the movie
 * everywhere, and a picker that is open for it (its "current"), are refetched.
 */
function posterMutation(qc: QueryClient, scopeId: string) {
  return {
    mutationKey: posterMutationKey(scopeId),
    scope: { id: `poster-${scopeId}` },
    mutationFn: async (v: PosterSave) => {
      // A save can wait in line behind another one for the movie. If its account has signed
      // out meanwhile (or another one signed in), it must not be sent with that session.
      if (qc.getQueryData<Account | null>(meKey)?.id !== v.accountId) {
        throw new ApiError(401, 'account_changed', 'the account that chose this poster is no longer signed in')
      }
      return api<PosterSaved>(`/library/${v.id}/poster?lang=${v.lang}`, { method: 'PUT', body: JSON.stringify({ path: v.path }) })
    },
    // Returned, so the save stays pending until an open picker has its new "current":
    // until then it must not act on the old one.
    onSuccess: (_: PosterSaved, v: PosterSave) => {
      invalidateMovie(qc)
      return qc.invalidateQueries({ queryKey: ['posters', v.lang, v.id] })
    },
  }
}

/**
 * Picks the user's own poster for a language; path null goes back to the
 * default. The language is part of the call (not of the hook), so it is saved in
 * the language it was chosen in. Saves for one movie run one after another (a
 * mutation scope). The answer says which own poster the save replaced (null: the
 * default), read by the server right before the write: that is what an Undo
 * restores. For the movie the page shows; an Undo, which can run on another
 * page, uses {@link useUndoPoster}.
 */
export function useSetPoster(id: string | undefined) {
  const qc = useQueryClient()
  return useMutation(posterMutation(qc, id ?? ''))
}

/**
 * Saves a poster for the movie in the call, in that movie's scope, wherever the
 * user is by now. A hook's scope is fixed by the movie of the page it was made
 * on, so an Undo made there would queue (or not queue) in the wrong place after
 * the user went to another movie; this makes one observer per call instead, with
 * the scope of the call's own movie. Nothing here belongs to a component, so it
 * works after the page is gone.
 */
export function useUndoPoster() {
  const qc = useQueryClient()
  return (v: PosterSave) => {
    const observer = new MutationObserver(qc, posterMutation(qc, v.id))
    // Released once settled, so finished Undos don't pile up in the mutation cache.
    return observer.mutate(v).finally(() => observer.reset())
  }
}

/** Address of a TMDB image on OUR server (it keeps a copy); null when there is none. */
export function imageUrl(path: string | undefined | null, size: 'w92' | 'w185' | 'w342' | 'w780' | 'w1280' | 'h632'): string | null {
  return path ? `/api/images/${size}${path}` : null
}

/** The query that opens a themoviedb.org page in the interface language (English is its default). */
const TMDB_LANGUAGE: Record<Language, string> = { en: '', ru: '?language=ru-RU', de: '?language=de-DE' }
export const tmdbLanguageQuery = (lang: Language) => TMDB_LANGUAGE[lang]

/** The movie's page on themoviedb.org, a link the user opens on purpose. */
export function tmdbMovieUrl(tmdbId: number, lang: Language): string {
  return `https://www.themoviedb.org/movie/${tmdbId}${tmdbLanguageQuery(lang)}`
}

/** A movie's full cast and crew (`GET /movies/{id}/credits`). */
export interface Credits {
  /** Everyone in billing order. */
  cast: CastCredit[]
  /** The crew by department in the server's fixed order; a person once per department with all their jobs there. */
  departments: { department: string; people: Maker[] }[]
}

/** The full cast and crew. The movie must be in the catalog (opening the movie imports it), so ask once `enabled`. */
export function useMovieCredits(id: string | null, lang: Language, enabled: boolean) {
  return useQuery({
    queryKey: ['credits', lang, id],
    queryFn: () => api<Credits>(`/movies/${id}/credits?lang=${lang}`),
    enabled: enabled && id !== null,
    retry: false,
    staleTime: 30_000,
  })
}

/** The movie's videos, read from the catalog only: the movie must be there (opening the movie imports it), so ask once `enabled`. */
export function useMovieVideos(id: string | null, lang: Language, enabled: boolean) {
  return useQuery({
    queryKey: ['videos', lang, id],
    queryFn: () => api<MovieVideos>(`/movies/${id}/videos?lang=${lang}`),
    enabled: enabled && id !== null,
    retry: false,
    staleTime: 30_000,
  })
}

/** A video's thumbnail from our server's cache; the browser never asks YouTube for it. */
export function videoThumbUrl(key: string): string {
  return `/api/videos/${key}/thumb`
}
