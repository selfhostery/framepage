import { keepPreviousData, useInfiniteQuery, useQuery } from '@tanstack/react-query'
import type { Language } from '../i18n'
import { api } from './client'

/** A movie in the shared catalog, as the administrator's catalog lists it. */
export interface CatalogItem {
  id: string
  tmdbId: number
  title: string
  originalTitle: string
  year: number | null
  posterPath: string
  addedAt: string
  refreshedAt: string
}

export interface CatalogPage {
  total: number
  items: CatalogItem[]
}

export const CATALOG_PAGE_SIZE = 50

/** Administrator: the whole catalog, newest first, a page at a time ("Show more"). */
export function useAdminCatalog(q: string, lang: Language) {
  return useInfiniteQuery({
    queryKey: ['admin', 'catalog', lang, q],
    queryFn: ({ pageParam }) => {
      const p = new URLSearchParams({ lang, offset: String(pageParam), limit: String(CATALOG_PAGE_SIZE) })
      if (q) p.set('q', q)
      return api<CatalogPage>(`/admin/catalog?${p}`)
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

/** How many movies and people the catalog holds, for the numbers on the tabs (not narrowed by any search). */
export function useCatalogTotals() {
  const one = new URLSearchParams({ offset: '0', limit: '1' })
  const movies = useQuery({ queryKey: ['admin', 'catalog-total'], queryFn: () => api<CatalogPage>(`/admin/catalog?${one}`) })
  const people = useQuery({ queryKey: ['admin', 'people-total'], queryFn: () => api<CatalogPeoplePage>(`/admin/people?${one}`) })
  return { movies: movies.data?.total, people: people.data?.total }
}
