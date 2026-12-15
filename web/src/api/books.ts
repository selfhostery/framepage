import { keepPreviousData, useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import type { Language } from '../i18n'
import type { Category, CategoryFilter } from '../lib/categories'
import { type LibraryEntry, type MovieSummary, type Person, type Status, type SearchItem } from './catalog'
import { api, post } from './client'

/** A book's statuses (the series' five codes; the clients name them for reading), in the order they are offered. */
export const BOOK_STATUSES: Status[] = ['planning', 'watching', 'paused', 'completed', 'dropped']

/** A book with its details (`GET /books/{id}`): a work on Open Library, without its editions. */
export interface Book extends MovieSummary {
  /** The work's number on Open Library, for the link; not an id to use with the API. */
  openLibraryId: number
  openLibraryUrl: string
  /** In Open Library's order; each opens with `GET /people/{id}`. */
  authors: Person[]
  overview: string | null
  /** At most ten, in English. */
  subjects: string[]
  /** fiction, non_fiction or light_novel. */
  categories: Category[]
  categoriesManual: boolean
}

/** A book of Open Library's search: a search result with its authors' names. */
export type BookSearchItem = SearchItem & { type: 'book'; authors: string[] }

/** A book in the user's library, with its authors' names. */
export interface BookLibraryItem extends MovieSummary {
  entry: LibraryEntry
  categories: Category[]
  authors: string[]
}

/** counts (per status) cover the chosen category; categoryCounts (per category) the whole library of books. */
export interface MyBooksList {
  items: BookLibraryItem[]
  counts: Partial<Record<'all' | Status, number>>
  categoryCounts: Record<CategoryFilter, number>
  total: number
}

/** Search in Open Library (the best 20 works); only asked on the Books tab; available=false when the server has no Open Library to ask. */
export function useOpenLibrarySearch(q: string, lang: Language, enabled: boolean) {
  return useQuery({
    queryKey: ['search', 'openlibrary', lang, q],
    queryFn: () => api<{ available: boolean; results: BookSearchItem[] }>(`/search/openlibrary?q=${encodeURIComponent(q)}&lang=${lang}`),
    enabled: enabled && q.trim().length > 0,
    staleTime: 60_000,
    retry: false,
  })
}

/** A book by its public id, for its page. The server imports it into the catalog the first time anyone opens it. */
export function useBook(id: string | null, lang: Language) {
  return useQuery({
    queryKey: ['book', lang, id],
    queryFn: () => api<Book>(`/books/${id}?lang=${lang}`),
    enabled: id !== null,
    retry: false,
    staleTime: 30_000,
  })
}

/** The user's books, filtered by status and category and sorted by the server. */
export function useMyBooks(lang: Language, status: 'all' | Status, sort: string, category: CategoryFilter = 'all', enabled = true) {
  return useQuery({
    queryKey: ['library', 'book', lang, status, sort, category],
    // Not asked while the user has books turned off (the server would refuse).
    enabled,
    queryFn: () => api<MyBooksList>(`/library?type=book&lang=${lang}&status=${status}&sort=${sort}&category=${category}`),
    placeholderData: keepPreviousData,
  })
}

/** Adds a book to the library with a status (the server imports it first if the catalog lacks it). */
export function useAddBook(lang: Language) {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (v: { id: string; status: Status }) => api<MovieSummary & { entry: LibraryEntry }>(`/library?lang=${lang}`, post(v)),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ['library'] })
      void qc.invalidateQueries({ queryKey: ['search'] })
      void qc.invalidateQueries({ queryKey: ['book'] })
      void qc.invalidateQueries({ queryKey: ['person'] })
    },
  })
}
