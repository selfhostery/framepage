import { createContext, useContext } from 'react'

interface MoviePreviewContextValue {
  /** Opens the preview card of a movie, by its TMDB id. */
  open: (tmdbId: number) => void
}

export const MoviePreviewContext = createContext<MoviePreviewContextValue>({ open: () => {} })

export const useMoviePreview = () => useContext(MoviePreviewContext)
