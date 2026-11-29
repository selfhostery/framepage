import { MutationObserver, keepPreviousData, useMutation, useQuery, useQueryClient, type QueryClient } from '@tanstack/react-query'
import type { Language } from '../i18n'
import { meKey, type User } from './auth'
import { ApiError, api, post } from './client'

export type Status = 'planning' | 'in_progress' | 'completed' | 'paused' | 'dropped'

/** Statuses offered for movies (the data model has all five; the others are for series and books). */
export const MOVIE_STATUSES: Status[] = ['planning', 'completed', 'dropped']

/** A movie as the API returns it; the details are present in previews only. */
export interface Movie {
  /** Public id, used in the movie page's address; missing = not in the catalog yet (TMDB only). */
  id?: string
  titleId?: number // missing = not in the catalog yet (TMDB only)
  tmdbId: number
  title: string
  originalTitle: string
  year: number | null
  posterPath: string
  status: Status | null // the signed-in user's status
  releaseDate?: string
  runtime?: number
  directors?: string[]
  genres?: string[]
  countries?: string[]
  overview?: string
  backdropPath?: string
  /** True when posterPath is the user's own choice (details only). */
  posterCustom?: boolean
  voteAverage?: number
  voteCount?: number
  /** The user's own data; present in details when the movie is in their list. */
  entry?: Entry
}

/** The user's own data about a movie in their list. */
export interface Entry {
  titleId: number
  status: Status
  rating: number | null // 0.5 … 10 in steps of 0.5
  note: string
  addedAt: string
  updatedAt: string
}

export interface EntryPatch {
  status?: Status
  rating?: number | null // null removes the rating
  note?: string
}

export interface ListItem extends Movie {
  id: string
  titleId: number
  status: Status
  rating: number | null
  addedAt: string
}

const params = (q: string, lang: Language) => `q=${encodeURIComponent(q)}&lang=${lang}`

/** Search in the shared catalog (instant, no TMDB). */
export function useCatalogSearch(q: string, lang: Language) {
  return useQuery({
    queryKey: ['search', 'local', lang, q],
    queryFn: () => api<{ results: Movie[] }>(`/search?${params(q, lang)}`),
    enabled: q.trim().length > 0,
    placeholderData: keepPreviousData,
    staleTime: 10_000,
  })
}

/** Search in TMDB; available=false when the server has no TMDB key. */
export function useTMDBSearch(q: string, lang: Language) {
  return useQuery({
    queryKey: ['search', 'tmdb', lang, q],
    queryFn: () => api<{ available: boolean; results: Movie[] }>(`/search/tmdb?${params(q, lang)}`),
    enabled: q.trim().length > 0,
    staleTime: 60_000,
    retry: false,
  })
}

/** A movie for the preview card and the movie page; the server imports it into the catalog the first time anyone opens it. */
export function usePreview(tmdbId: number | null, lang: Language) {
  return useQuery({
    queryKey: ['preview', lang, tmdbId],
    queryFn: () => api<Movie>(`/movies/tmdb/${tmdbId}?lang=${lang}`),
    enabled: tmdbId !== null,
    retry: false,
    // Changes invalidate it explicitly; this keeps a movie that useMovie just
    // loaded from being asked for again right away.
    staleTime: 30_000,
  })
}

/** Looks like a public movie id (the movie page's address). */
export const isMovieId = (s: string) => /^[0-9a-hjkmnp-tv-z]{10}$/.test(s)

/**
 * A movie of the catalog by its public id, for the movie page. The answer also
 * fills usePreview's cache for its TMDB id, which the rest of the page (and the
 * changes to the user's entry) work with.
 */
export function useMovie(id: string | null, lang: Language) {
  const qc = useQueryClient()
  return useQuery({
    queryKey: ['movie', lang, id],
    queryFn: async () => {
      const m = await api<Movie>(`/movies/${id}?lang=${lang}`)
      // Only fill an empty entry: one that is already there may be newer (a change
      // made while this request was on its way), and must not be overwritten.
      const key = ['preview', lang, m.tmdbId]
      if (qc.getQueryData(key) === undefined) qc.setQueryData(key, m)
      return m
    },
    enabled: id !== null,
    retry: false,
  })
}

export type ListStatusFilter = 'all' | Status
export type ListSort = 'added' | 'title' | 'year' | 'rating'
export const LIST_SORTS: ListSort[] = ['added', 'title', 'year', 'rating']

/** The user's list; counts are over the whole list, whatever the filter. */
export interface MyList {
  items: ListItem[]
  counts: Record<ListStatusFilter, number>
}

/** The user's list filtered by status and sorted (the server does both). */
export function useMyList(lang: Language, status: ListStatusFilter = 'all', sort: ListSort = 'added') {
  return useQuery({
    queryKey: ['list', lang, status, sort],
    queryFn: () => api<MyList>(`/list?lang=${lang}&status=${status}&sort=${sort}`),
    placeholderData: keepPreviousData,
  })
}

/** Adds a movie to the list (the server saves it to the catalog first if needed). */
export function useAddToList(lang: Language) {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (v: { tmdbId: number; status: Status }) => api<ListItem>('/list', post({ ...v, lang })),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ['list'] })
      void qc.invalidateQueries({ queryKey: ['search'] })
      void qc.invalidateQueries({ queryKey: ['preview'] })
    },
  })
}

/** Changes and the removal of one movie's entry share a scope, so they reach the server in the order they were made. */
const entryScope = (tmdbId: number) => ({ id: `entry-${tmdbId}` })

/**
 * Changes status, rating or note. The movie page updates at once (optimistic)
 * and rolls back if the server refuses; then the page is fetched again, so
 * what is shown matches the server. Changes of one movie go to the server
 * one after another (a mutation scope): with quick clicks or arrow keys,
 * parallel requests could arrive out of order and the last one wouldn't win.
 */
export function useUpdateEntry(tmdbId: number, lang: Language) {
  const qc = useQueryClient()
  const key = ['preview', lang, tmdbId]
  const mutationKey = ['entry', tmdbId]
  return useMutation({
    mutationKey,
    scope: entryScope(tmdbId),
    mutationFn: (v: { titleId: number; patch: EntryPatch }) => api<Entry>(`/list/${v.titleId}`, { method: 'PATCH', body: JSON.stringify(v.patch) }),
    onMutate: async ({ patch }) => {
      await qc.cancelQueries({ queryKey: key })
      const before = qc.getQueryData<Movie>(key)
      if (before?.entry) {
        const entry = { ...before.entry, ...patch }
        // The server removes the rating of a movie moved to "Plan to watch".
        if (patch.status === 'planning') entry.rating = null
        qc.setQueryData<Movie>(key, { ...before, entry, status: entry.status })
      }
      return { before }
    },
    onError: (e, _v, ctx) => {
      // The entry is gone (removed elsewhere): the old snapshot would bring it back on screen.
      // Otherwise take the change back, and once nothing else is queued, ask the server
      // what is really there.
      const gone = e instanceof ApiError && e.code === 'not_in_list'
      if (!gone && ctx?.before) qc.setQueryData(key, ctx.before)
      if (gone || qc.isMutating({ mutationKey }) <= 1) void qc.invalidateQueries({ queryKey: key })
    },
    onSuccess: async (entry) => {
      // A refetch still in flight would overwrite the saved value with older data.
      await qc.cancelQueries({ queryKey: key })
      // While newer changes are still queued, keep their optimistic values on screen.
      // A page without an entry isn't given this one blindly.
      const cur = qc.getQueryData<Movie>(key)
      const last = qc.isMutating({ mutationKey }) <= 1
      if (cur?.entry && last) qc.setQueryData<Movie>(key, { ...cur, entry, status: entry.status })
      // Saved, but the page shows no entry (it was removed and added back
      // elsewhere meanwhile): ask the server what is really there.
      else if (!cur?.entry && last) void qc.invalidateQueries({ queryKey: key })
      void qc.invalidateQueries({ queryKey: ['list'] })
      void qc.invalidateQueries({ queryKey: ['search'] })
    },
  })
}

function invalidateMovie(qc: ReturnType<typeof useQueryClient>) {
  void qc.invalidateQueries({ queryKey: ['preview'] })
  void qc.invalidateQueries({ queryKey: ['list'] })
  void qc.invalidateQueries({ queryKey: ['search'] })
}

/** Removes a movie from the list; resolves to the removed entry (for "Undo"). Runs after the movie's earlier changes. */
export function useRemoveEntry(tmdbId: number) {
  const qc = useQueryClient()
  return useMutation({
    scope: entryScope(tmdbId),
    mutationFn: (titleId: number) => api<Entry>(`/list/${titleId}`, { method: 'DELETE' }),
    onSuccess: () => invalidateMovie(qc),
  })
}

/**
 * Puts a removed entry back exactly as it was. Never replaces: if the movie is in
 * the list again, the server answers `already_in_list` and we just refetch.
 * Same scope as the movie's other changes, so it doesn't overtake them.
 */
export function useRestoreEntry(tmdbId: number) {
  const qc = useQueryClient()
  return useMutation({
    scope: entryScope(tmdbId),
    mutationFn: (e: Entry) => api<Entry>(`/list/${e.titleId}`, { method: 'PUT', body: JSON.stringify(e) }),
    onSuccess: () => invalidateMovie(qc),
    onError: (e) => {
      if (e instanceof ApiError && e.code === 'already_in_list') invalidateMovie(qc)
    },
  })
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
export function useMoviePosters(titleId: number, lang: Language, enabled: boolean) {
  return useQuery({
    queryKey: ['posters', lang, titleId],
    queryFn: () => api<PosterChoices>(`/list/${titleId}/posters?lang=${lang}`),
    enabled,
    retry: false,
    gcTime: 0, // not kept after the picker closes: "current" must be fresh next time
  })
}

/** userId: the account that made the choice; the save is not sent for another one. */
type PosterSave = { titleId: number; lang: Language; path: string | null; userId: number }
type PosterSaved = { posterPath: string; posterCustom: boolean; previous: string | null }

/** Key shared by all poster saves of one movie (choose and Undo), to tell whether any is running. */
export const posterMutationKey = (titleId: number) => ['poster', titleId] as const

/**
 * The options of a poster save for one movie. The scope makes saves for one
 * movie run one after another, like its other changes. After a save the movie
 * everywhere, and a picker that is open for it (its "current"), are refetched.
 */
function posterMutation(qc: QueryClient, scopeTitleId: number) {
  return {
    mutationKey: posterMutationKey(scopeTitleId),
    scope: { id: `poster-${scopeTitleId}` },
    mutationFn: async (v: PosterSave) => {
      // A save can wait in line behind another one for the movie. If its account has signed
      // out meanwhile (or another one signed in), it must not be sent with that session.
      if (qc.getQueryData<User | null>(meKey)?.id !== v.userId) {
        throw new ApiError(401, 'unauthenticated', 'the account that chose this poster is no longer signed in')
      }
      return api<PosterSaved>(`/list/${v.titleId}/poster`, { method: 'PUT', body: JSON.stringify({ lang: v.lang, path: v.path }) })
    },
    // Returned, so the save stays pending until an open picker has its new "current":
    // until then it must not act on the old one.
    onSuccess: (_: PosterSaved, v: PosterSave) => {
      invalidateMovie(qc)
      return qc.invalidateQueries({ queryKey: ['posters', v.lang, v.titleId] })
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
export function useSetPoster(titleId: number | undefined) {
  const qc = useQueryClient()
  return useMutation(posterMutation(qc, titleId ?? 0))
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
    const observer = new MutationObserver(qc, posterMutation(qc, v.titleId))
    // Released once settled, so finished Undos don't pile up in the mutation cache.
    return observer.mutate(v).finally(() => observer.reset())
  }
}

/** Address of a TMDB image on OUR server (it keeps a copy); null when there is none. */
export function imageUrl(path: string | undefined | null, size: 'w92' | 'w185' | 'w342' | 'w780' | 'w1280'): string | null {
  return path ? `/api/images/${size}${path}` : null
}

/** The movie's page on themoviedb.org, a link the user opens on purpose. */
export function tmdbMovieUrl(tmdbId: number, lang: Language): string {
  return `https://www.themoviedb.org/movie/${tmdbId}${lang === 'ru' ? '?language=ru-RU' : ''}`
}
