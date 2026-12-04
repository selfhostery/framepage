import { keepPreviousData, useInfiniteQuery, useQuery } from '@tanstack/react-query'
import type { Language } from '../i18n'
import type { Kind, KindFilter } from '../lib/kinds'
import { api } from './client'

/** A movie in the shared catalog, as the administrator's catalog lists it. */
export interface CatalogItem {
  id: string
  tmdbId: number
  title: string
  originalTitle: string
  year: number | null
  posterPath: string
  /** Its kinds, in their fixed order. */
  kinds: Kind[]
  addedAt: string
  refreshedAt: string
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

export type CatalogType = 'movie' | 'series'

export interface CatalogPage<T extends CatalogItem = CatalogItem> {
  total: number
  items: T[]
}

type CatalogItemOf<K extends CatalogType> = K extends 'series' ? CatalogSeriesItem : CatalogItem

export const CATALOG_PAGE_SIZE = 50

/** Administrator: the whole catalog of one type (of one kind, or every kind), newest first, a page at a time ("Show more"). */
export function useAdminCatalog<K extends CatalogType>(type: K, q: string, lang: Language, kind: KindFilter = 'all') {
  return useInfiniteQuery({
    queryKey: ['admin', 'catalog', type, lang, q, kind],
    queryFn: ({ pageParam }) => {
      const p = new URLSearchParams({ type, lang, offset: String(pageParam), limit: String(CATALOG_PAGE_SIZE) })
      if (q) p.set('q', q)
      if (kind !== 'all') p.set('kind', kind)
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
  /** How many catalog movies have a credit of theirs. */
  movies: number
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

/** How many movies, series and people the catalog holds, for the numbers on the tabs (not narrowed by any search). */
export function useCatalogTotals() {
  const one = new URLSearchParams({ offset: '0', limit: '1' })
  const movies = useQuery({ queryKey: ['admin', 'catalog-total'], queryFn: () => api<CatalogPage>(`/admin/catalog?${one}`) })
  const series = useQuery({ queryKey: ['admin', 'catalog-total', 'series'], queryFn: () => api<CatalogPage>(`/admin/catalog?type=series&${one}`) })
  const people = useQuery({ queryKey: ['admin', 'people-total'], queryFn: () => api<CatalogPeoplePage>(`/admin/people?${one}`) })
  return { movies: movies.data?.total, series: series.data?.total, people: people.data?.total }
}
