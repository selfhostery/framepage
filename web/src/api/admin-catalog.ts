import { keepPreviousData, useInfiniteQuery, useMutation, useQuery, useQueryClient, type InfiniteData } from '@tanstack/react-query'
import type { Language } from '../i18n'
import type { Category, CategoryFilter } from '../lib/categories'
import { useLocale } from '../lib/useLocale'
import { api, post } from './client'

/** A movie in the shared catalog, as the administrator's catalog lists it. */
export interface CatalogItem {
  id: string
  tmdbId: number
  title: string
  originalTitle: string
  year: number | null
  posterPath: string
  /** Its categories, in their fixed order. */
  categories: Category[]
  addedAt: string
  refreshedAt: string
  /** When the catalog refresh brings it up to date next; a time in the past means it is due now. */
  nextRefreshAt: string
  /** Why its last refresh failed; null when it worked. */
  refreshError: { code: 'not_found' | 'wrong_answer'; at: string } | null
}

/** A series in the shared catalog: the movie row's fields with the years it aired and its size. */
export interface CatalogSeriesItem extends CatalogItem {
  firstAirDate: string | null
  lastAirDate: string | null
  /** TMDB's status: Returning Series, Ended, Canceled, … */
  status: string | null
  seasonCount: number
  episodeCount: number
}

export type CatalogType = 'movie' | 'series' | 'book' | 'manga'

export interface CatalogPage<T extends CatalogItem = CatalogItem> {
  total: number
  items: T[]
}

type CatalogItemOf<K extends CatalogType> = K extends 'series' ? CatalogSeriesItem : CatalogItem

export const CATALOG_PAGE_SIZE = 50

/** Administrator: the whole catalog of one type (of one category, or every category), newest first, a page at a time ("Show more"). */
export function useAdminCatalog<K extends CatalogType>(type: K, q: string, lang: Language, category: CategoryFilter = 'all') {
  return useInfiniteQuery({
    queryKey: ['admin', 'catalog', type, lang, q, category],
    queryFn: ({ pageParam }) => {
      const p = new URLSearchParams({ type, lang, offset: String(pageParam), limit: String(CATALOG_PAGE_SIZE) })
      if (q) p.set('q', q)
      if (category !== 'all') p.set('category', category)
      return api<CatalogPage<CatalogItemOf<K>>>(`/admin/catalog?${p}`)
    },
    initialPageParam: 0,
    getNextPageParam: (last, pages) => {
      const loaded = pages.reduce((n, p) => n + p.items.length, 0)
      return loaded < last.total && last.items.length > 0 ? loaded : undefined
    },
    // While a new search loads, the old rows stay instead of flashing empty.
    placeholderData: keepPreviousData,
  })
}

/** A person in the shared catalog, as the administrator's people list shows them. */
export interface CatalogPerson {
  /** The person's public id: /people/{id} opens their page. */
  id: string
  name: string
  /** The English spelling when the name shown is in another language and differs. */
  originalName: string | null
  /** TMDB's department: Acting, Directing, … */
  knownFor: string | null
  profilePath: string | null
  /** How many catalog movies and series have a credit of theirs. */
  movies: number
  /** How many catalog books they wrote. */
  books: number
  /** How many catalog manga they made. */
  manga: number
  /** Someone opened the person's page: details and filmography are stored. */
  pageLoaded: boolean
  addedAt: string
}

export interface CatalogPeoplePage {
  /** Every match of the search, not only this page. */
  total: number
  /** People overall whose page was loaded, whatever the search. */
  pagesLoaded: number
  people: CatalogPerson[]
}

/** Administrator: the people catalog, newest first, a page at a time ("Show more"). */
export function useAdminPeople(q: string, lang: Language) {
  return useInfiniteQuery({
    queryKey: ['admin', 'people', lang, q],
    // Asked again on every return: opening a person changes their row (page loaded).
    staleTime: 0,
    queryFn: ({ pageParam }) => {
      const p = new URLSearchParams({ lang, offset: String(pageParam), limit: String(CATALOG_PAGE_SIZE) })
      if (q) p.set('q', q)
      return api<CatalogPeoplePage>(`/admin/people?${p}`)
    },
    initialPageParam: 0,
    getNextPageParam: (last, pages) => {
      const loaded = pages.reduce((n, p) => n + p.people.length, 0)
      return loaded < last.total && last.people.length > 0 ? loaded : undefined
    },
    placeholderData: keepPreviousData,
  })
}

/** How many movies, series, books, manga and people the catalog holds, for the numbers on the tabs (not narrowed by any search). */
export function useCatalogTotals() {
  const one = new URLSearchParams({ offset: '0', limit: '1' })
  const movies = useQuery({ queryKey: ['admin', 'catalog-total'], queryFn: () => api<CatalogPage>(`/admin/catalog?${one}`) })
  const series = useQuery({ queryKey: ['admin', 'catalog-total', 'series'], queryFn: () => api<CatalogPage>(`/admin/catalog?type=series&${one}`) })
  const books = useQuery({ queryKey: ['admin', 'catalog-total', 'book'], queryFn: () => api<CatalogPage>(`/admin/catalog?type=book&${one}`) })
  const manga = useQuery({ queryKey: ['admin', 'catalog-total', 'manga'], queryFn: () => api<CatalogPage>(`/admin/catalog?type=manga&${one}`) })
  const people = useQuery({ queryKey: ['admin', 'people-total'], queryFn: () => api<CatalogPeoplePage>(`/admin/people?${one}`) })
  return { movies: movies.data?.total, series: series.data?.total, books: books.data?.total, manga: manga.data?.total, people: people.data?.total }
}

/** One round of the catalog refresh. */
export interface RefreshRound {
  startedAt: string
  /** Null while the round runs. */
  finishedAt: string | null
  refreshed: number
  failed: number
  stoppedBy: 'tmdb_key_rejected' | 'tmdb_rate_limited' | 'tmdb_unavailable' | 'openlibrary_rate_limited' | 'openlibrary_unavailable' | 'anilist_rate_limited' | 'anilist_unavailable' | 'internal' | null
}

/** The catalog refresh at a glance: what is due, whether a round runs, what the last one did. */
export interface RefreshStatus {
  keySet: boolean
  running: boolean
  dueNow: number
  dueIn24Hours: number
  dueIn7Days: number
  failed: number
  lastRound: RefreshRound | null
}

const REFRESH_KEY = ['admin', 'refresh']

/** Administrator: the refresh panel's data. Asked again every few seconds while `poll` is true or a round runs, else only when the page opens. */
export function useRefreshStatus(poll: boolean) {
  return useQuery({
    queryKey: REFRESH_KEY,
    staleTime: 0,
    queryFn: () => api<RefreshStatus>('/admin/refresh'),
    refetchInterval: (q) => (poll || q.state.data?.running ? 3000 : false),
  })
}

/** Administrator: starts a round now (it doesn't wait for the round). */
export function useRunRefresh() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: () => api<RefreshStatus>('/admin/refresh/run', post()),
    onSuccess: (status) => qc.setQueryData(REFRESH_KEY, status),
  })
}

/** Administrator: fetches one title from TMDB (a book: from Open Library, a manga: from AniList) now; its row in every loaded list is replaced with the answer and the panel's counts are asked for again. */
export function useRefreshTitle(type: CatalogType) {
  const qc = useQueryClient()
  const lang = useLocale()
  return useMutation({
    // The row comes back in the language the lists are shown in.
    mutationFn: (id: string) => api<CatalogItem>(`/admin/catalog/${id}/refresh?lang=${lang}`, post()),
    onSuccess: async (row) => {
      // A "Show more" still in flight would otherwise bring back the old row.
      // Searches still loading for the first time have nothing to restore, so they go on.
      await qc.cancelQueries({ queryKey: ['admin', 'catalog', type], predicate: (q) => q.state.data !== undefined })
      qc.setQueriesData<InfiniteData<CatalogPage>>({ queryKey: ['admin', 'catalog', type] }, (data) =>
        data && { ...data, pages: data.pages.map((p) => ({ ...p, items: p.items.map((m) => (m.id === row.id ? row : m)) })) },
      )
      void qc.invalidateQueries({ queryKey: REFRESH_KEY })
    },
  })
}
