import { useCallback, useMemo, useState, type ReactNode } from 'react'
import type { SearchItem } from '../api/catalog'
import { PreviewContext } from '../lib/preview'
import { MoviePreview } from './MoviePreview'
import { SeriesPreview } from './SeriesPreview'

/** Hosts the preview card; any component can open it with usePreview().open(id, type). */
export function PreviewProvider({ children }: { children: ReactNode }) {
  const [shown, setShown] = useState<{ id: string; type: SearchItem['type'] } | null>(null)
  const open = useCallback((id: string, type: SearchItem['type'] = 'movie') => setShown({ id, type }), [])
  const value = useMemo(() => ({ open }), [open])
  const close = () => setShown(null)
  return (
    <PreviewContext.Provider value={value}>
      {children}
      {shown?.type === 'series' && <SeriesPreview id={shown.id} onClose={close} />}
      {shown?.type === 'movie' && <MoviePreview id={shown.id} onClose={close} />}
    </PreviewContext.Provider>
  )
}
