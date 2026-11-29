import { keepPreviousData, useInfiniteQuery } from '@tanstack/react-query'
import type { Language } from '../i18n'
import { api } from './client'

/** A movie in the shared catalog, as the administrator's catalog lists it. */
export interface CatalogItem {
  id: string
  titleId: number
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
