import { useQuery } from '@tanstack/react-query'
import type { Language } from '../i18n'
import { api } from './client'
import type { LibraryEntry } from './catalog'

/** A movie of a franchise on the movie page: the short form. */
export interface MovieFranchisePart {
  /** The movie's public id (a movie's page address). */
  id: string
  title: string
  year: number | null
  posterPath: string | null
  /** The user's own data; null when the movie is not in their library. */
  entry: LibraryEntry | null
}

/** A movie's franchise (`franchise` of `GET /movies/{id}`): the parts in release order, undated last. */
export interface MovieFranchise {
  id: string
  name: string
  partsCount: number
  parts: MovieFranchisePart[]
}

/** A movie on a franchise's page. */
export interface FranchisePart {
  /** The movie's public id: opening it imports the movie when the catalog doesn't have it yet. */
  id: string
  title: string
  originalTitle: string
  year: number | null
  /** YYYY-MM-DD */
  releaseDate: string | null
  posterPath: string | null
  inCatalog: boolean
  entry: LibraryEntry | null
}

/** A franchise's page (`GET /franchises/{id}`): every field is there, null when unknown. */
export interface Franchise {
  id: string
  /** For the link to TMDB; not an id to use with the API. */
  tmdbId: number
  name: string
  overview: string | null
  posterPath: string | null
  backdropPath: string | null
  /** In release order, undated last. */
  parts: FranchisePart[]
  counts: { parts: number; inLibrary: number; completed: number }
}

/**
 * A franchise by public id. The server reads only its own data (it never calls
 * TMDB here). Always asked again on opening: the user's statuses change elsewhere.
 */
export function useFranchise(id: string | null, lang: Language) {
  return useQuery({
    queryKey: ['franchise', lang, id],
    queryFn: () => api<Franchise>(`/franchises/${id}?lang=${lang}`),
    enabled: id !== null,
    retry: false,
    staleTime: 0,
  })
}

/** The address of a franchise's page. */
export const franchisePath = (franchise: { id: string }) => `/franchises/${franchise.id}`
