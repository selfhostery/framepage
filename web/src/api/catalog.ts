import { keepPreviousData, useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import type { Language } from '../i18n'
import { api, post } from './client'

export type Status = 'planning' | 'in_progress' | 'completed' | 'paused' | 'dropped'

/** Statuses offered for movies (the data model has all five; the others are for series and books). */
export const MOVIE_STATUSES: Status[] = ['planning', 'completed', 'dropped']

/** A movie as the API returns it; the details are present in previews only. */
export interface Movie {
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
  voteAverage?: number
  voteCount?: number
}

export interface ListItem extends Movie {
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

/** Details for the preview card (from the catalog, or from TMDB on demand). */
export function usePreview(tmdbId: number | null, lang: Language) {
  return useQuery({
    queryKey: ['preview', lang, tmdbId],
    queryFn: () => api<Movie>(`/movies/tmdb/${tmdbId}?lang=${lang}`),
    enabled: tmdbId !== null,
    retry: false,
  })
}

/** The user's list, newest first. */
export function useMyList(lang: Language) {
  return useQuery({
    queryKey: ['list', lang],
    queryFn: () => api<{ items: ListItem[] }>(`/list?lang=${lang}`),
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

/** Address of a TMDB image on OUR server (it keeps a copy); null when there is none. */
export function imageUrl(path: string | undefined | null, size: 'w92' | 'w185' | 'w342' | 'w780'): string | null {
  return path ? `/api/images/${size}${path}` : null
}

/** The movie's page on themoviedb.org, a link the user opens on purpose. */
export function tmdbMovieUrl(tmdbId: number, lang: Language): string {
  return `https://www.themoviedb.org/movie/${tmdbId}${lang === 'ru' ? '?language=ru-RU' : ''}`
}
