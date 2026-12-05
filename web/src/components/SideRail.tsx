import { useRef, type ReactNode } from 'react'
import { cn } from '@/lib/utils'
import { useFitsWindow } from '../lib/useFitsWindow'

/**
 * The left rail of the movie and series pages (expanded, DESIGN.md). It stays
 * under the slim top bar while the page scrolls, but only while it fits the
 * window: a taller rail scrolls with the page, so all of it is reached the
 * natural way, never through a scroll area of its own.
 */
export function SideRail({ children }: { children: ReactNode }) {
  const ref = useRef<HTMLDivElement>(null)
  // top-20 (5rem) above it, 1rem below.
  const fits = useFitsWindow(ref, 6)
  return (
    <div ref={ref} className={cn('flex flex-col gap-4', fits && 'sticky top-20')}>
      {children}
    </div>
  )
}
