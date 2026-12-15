import { keepPreviousData, useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import type { Language } from '../i18n'
import type { Category, CategoryFilter } from '../lib/categories'
import { type LibraryEntry, type MovieSummary, type Person, type Status } from './catalog'
import { api, post } from './client'

/** A manga's statuses (the series' five codes; the clients name them for reading), in the order they are offered. */
export const MANGA_STATUSES: Status[] = ['planning', 'watching', 'paused', 'completed', 'dropped']

/** What a maker did: AniList's roles come down to these three jobs. */
export type MangaJob = 'Story' | 'Art' | 'Story & Art'

/** A maker of a manga with their job. */
export interface MangaCreator {
  person: Person
  job: MangaJob
}

/** A manga with its details (`GET /manga/{id}`): a manga or a one-shot on AniList. */
export interface Manga extends MovieSummary {
  /** The manga's number on AniList, for the link; not an id to use with the API. */
  anilistId: number
  anilistUrl: string
  /** The three titles AniList has; any may be absent. */
  titleEnglish: string | null
  titleRomaji: string | null
  titleNative: string | null
  /** The makers; each opens with `GET /people/{id}`. */
  creators: MangaCreator[]
  format: 'manga' | 'one_shot'
  publication: 'finished' | 'releasing' | 'not_yet_released' | 'cancelled' | 'hiatus' | null
  /** YYYY-MM-DD, or less when AniList has only a part. */
  startDate: string | null
  endYear: number | null
  chapters: number | null
  volumes: number | null
  /** ISO code of the country of origin. */
  country: string | null
  genres: string[]
  /** Without spoilers, the best fitting first. */
  tags: string[]
  overview: string | null
  /** manga, manhwa, manhua, manfra or oel_manga. */
  categories: Category[]
  categoriesManual: boolean
}

/** A manga in the user's library, with its makers' names. */
export interface MangaLibraryItem extends MovieSummary {
  entry: LibraryEntry
  categories: Category[]
  authors: string[]
}

/** counts (per status) cover the chosen category; categoryCounts (per category) the whole library of manga. */
export interface MyMangaList {
  items: MangaLibraryItem[]
  counts: Partial<Record<'all' | Status, number>>
  categoryCounts: Record<CategoryFilter, number>
  total: number
}

/** A manga by its public id, for its page. The server imports it into the catalog the first time anyone opens it. */
export function useManga(id: string | null, lang: Language) {
  return useQuery({
    queryKey: ['manga', lang, id],
    queryFn: () => api<Manga>(`/manga/${id}?lang=${lang}`),
    enabled: id !== null,
    retry: false,
    staleTime: 30_000,
  })
}

/** The user's manga, filtered by status and category and sorted by the server. */
export function useMyManga(lang: Language, status: 'all' | Status, sort: string, category: CategoryFilter = 'all', enabled = true) {
  return useQuery({
    queryKey: ['library', 'manga', lang, status, sort, category],
    // Not asked while the user has manga turned off (the server would refuse).
    enabled,
    queryFn: () => api<MyMangaList>(`/library?type=manga&lang=${lang}&status=${status}&sort=${sort}&category=${category}`),
    placeholderData: keepPreviousData,
  })
}

/** Adds a manga to the library with a status (the server imports it first if the catalog lacks it). */
export function useAddManga(lang: Language) {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (v: { id: string; status: Status }) => api<MovieSummary & { entry: LibraryEntry }>(`/library?lang=${lang}`, post(v)),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ['library'] })
      void qc.invalidateQueries({ queryKey: ['search'] })
      void qc.invalidateQueries({ queryKey: ['manga'] })
      void qc.invalidateQueries({ queryKey: ['person'] })
    },
  })
}
