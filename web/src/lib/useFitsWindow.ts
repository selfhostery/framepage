import { useEffect, useState, type RefObject } from 'react'

/**
 * Whether an element, with `marginRem` of room around it, fits the window's
 * height; follows the element's size (content loading, a section opening) and
 * the window's.
 */
export function useFitsWindow(ref: RefObject<HTMLElement | null>, marginRem: number): boolean {
  const [fits, setFits] = useState(true)
  useEffect(() => {
    const el = ref.current
    if (!el) return
    const check = () => {
      const rem = parseFloat(getComputedStyle(document.documentElement).fontSize) || 16
      setFits(el.offsetHeight + marginRem * rem <= window.innerHeight)
    }
    check()
    const observer = new ResizeObserver(check)
    observer.observe(el)
    window.addEventListener('resize', check)
    return () => {
      observer.disconnect()
      window.removeEventListener('resize', check)
    }
  }, [ref, marginRem])
  return fits
}
