import { createContext, useContext } from 'react'
import type { SearchItem } from '../api/catalog'

interface PreviewContextValue {
  /** Opens the preview card of a movie or a series, by its public id. */
  open: (id: string, type?: SearchItem['type']) => void
}

/** id of the header search field: focus returns there when the preview closes and the opener is gone. */
export const SEARCH_INPUT_ID = 'header-search'

export const PreviewContext = createContext<PreviewContextValue>({ open: () => {} })

export const usePreview = () => useContext(PreviewContext)
