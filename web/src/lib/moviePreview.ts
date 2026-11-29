import { createContext, useContext } from 'react'

interface MoviePreviewContextValue {
  /** Opens the preview card of a movie, by its TMDB id. */
  open: (tmdbId: number) => void
}

/** id of the header search field: focus returns there when the preview closes and the opener is gone. */
export const SEARCH_INPUT_ID = 'header-search'

export const MoviePreviewContext = createContext<MoviePreviewContextValue>({ open: () => {} })

export const useMoviePreview = () => useContext(MoviePreviewContext)
