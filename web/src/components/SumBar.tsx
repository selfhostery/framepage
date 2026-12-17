import { useEffect, useRef, type ReactNode } from 'react'

/** The bottom line: sticky at the bottom of the window, above a phone's navigation bar; toasts rise above it. */
export function SumBar({ children, label }: { children: ReactNode; label?: string }) {
  const bar = useRef<HTMLDivElement>(null)
  useEffect(() => {
    const el = bar.current
    if (!el) return
    const root = document.documentElement.style
    const place = () => root.setProperty('--toast-bottom', `${Math.ceil(window.innerHeight - el.getBoundingClientRect().top + 12)}px`)
    place()
    const watch = new ResizeObserver(place)
    watch.observe(el)
    window.addEventListener('resize', place)
    window.addEventListener('scroll', place, { passive: true })
    return () => {
      watch.disconnect()
      window.removeEventListener('resize', place)
      window.removeEventListener('scroll', place)
      root.removeProperty('--toast-bottom')
    }
  }, [])
  return (
    <div
      ref={bar}
      role={label ? 'region' : undefined}
      aria-label={label}
      className="sticky bottom-[calc(3.5rem+1px+env(safe-area-inset-bottom,0px))] z-20 -mx-4 border-t border-line bg-surface/95 backdrop-blur min-[600px]:bottom-0"
    >
      <div className="flex flex-wrap items-center gap-2 px-4 py-3">{children}</div>
    </div>
  )
}
