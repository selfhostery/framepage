import { useQuery } from '@tanstack/react-query'
import type { Language } from '../i18n'
import { api } from './client'
import { tmdbLanguageQuery, type SearchItem } from './catalog'

/** One movie or series in a filmography group, with what the person did on it. */
export interface FilmographyItem {
  /** In the catalog or not: its id opens (and imports) it either way. `entry` is the user's own data when it is in their library. */
  title: SearchItem
  /** In an acting group: the character; null when unknown. */
  character: string | null
  /** In a crew group: the person's jobs on the movie in this group (TMDB's English names); [] when acting. */
  jobs: string[]
  /** A series: in how many episodes the person is (TMDB's count); null for a movie. */
  episodes: number | null
  /** An actor of a series that is in the catalog: in how many regular seasons; otherwise null. */
  seasons: number | null
}

export interface FilmographyGroup {
  /** "Actor" or a crew job (TMDB's English name); a key job stands for its whole group. */
  job: string
  department: string
  /** Newest first, undated last. */
  items: FilmographyItem[]
}

/** A manga on a maker's page, with what the person did on it: Story, Art, Story & Art or another AniList role. */
export interface PersonManga extends SearchItem {
  role: string
}

/** A person's page (`GET /people/{id}`): every field is there, null when unknown. */
export interface PersonPage {
  id: string
  name: string
  /** The English spelling when the name shown is in another language and differs. */
  originalName: string | null
  /** TMDB's department: Acting, Directing, … */
  knownFor: string | null
  profilePath: string | null
  /** YYYY-MM-DD */
  birthday: string | null
  deathday: string | null
  placeOfBirth: string | null
  biography: string | null
  /** For the links to TMDB and IMDb; not an id to use with the API. */
  tmdbId: number | null
  imdbId: string | null
  /** The author's page on openlibrary.org; null for a person who is no author there. */
  openLibraryUrl: string | null
  /** The maker's page on anilist.co; null for a person who is no maker there. */
  anilistUrl: string | null
  /** How many of the person's titles (movies, series, books and manga together) are in the user's library, and how many of those are completed. */
  /** In all, and by kind: movies and series (completed is watched) books and manga (completed is read). */
  inLibrary: { total: number; completed: number; moviesAndSeries: { total: number; completed: number }; books: { total: number; completed: number }; manga: { total: number; completed: number } }
  /** An author's books, newest first (books without a year last); [] for anyone else. */
  books: SearchItem[]
  /** A maker's manga, newest first (manga without a year last), each with the person's role; [] for anyone else. */
  manga: PersonManga[]
  filmography: FilmographyGroup[]
}

/**
 * A person by public id. The server imports them from TMDB the first time anyone
 * opens them (this request waits for it); after that it reads our own data.
 * Always asked again on opening: the user's statuses in it change elsewhere.
 */
export function usePerson(id: string | null, lang: Language) {
  return useQuery({
    queryKey: ['person', lang, id],
    queryFn: () => api<PersonPage>(`/people/${id}?lang=${lang}`),
    enabled: id !== null,
    retry: false,
    staleTime: 0, // the app's default would show a status that was changed on a movie page up to 30 seconds ago
  })
}

/** The person's page on themoviedb.org. */
export const tmdbPersonUrl = (tmdbId: number, lang: Language) =>
  `https://www.themoviedb.org/person/${tmdbId}${tmdbLanguageQuery(lang)}`

/** The person's page on IMDb. */
export const imdbPersonUrl = (imdbId: string) => `https://www.imdb.com/name/${imdbId}/`

/** The address of a person's page. */
export const personPath = (person: { id: string }) => `/people/${person.id}`
