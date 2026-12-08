import { useEffect, useLayoutEffect, useRef } from 'react'
import { useLocation, useNavigationType } from 'react-router'

const STORAGE_KEY = 'framepage.scroll'

function load(): Record<string, number> {
  try {
    return JSON.parse(sessionStorage.getItem(STORAGE_KEY) ?? '{}') as Record<string, number>
  } catch {
    return {}
  }
}

function save(positions: Record<string, number>) {
  try {
    sessionStorage.setItem(STORAGE_KEY, JSON.stringify(positions))
  } catch {
    // Storage is blocked: positions are simply not restored after a reload.
  }
}

/**
 * Scroll of the window on navigation (BrowserRouter has no ScrollRestoration, which needs a data router):
 * - a link to another page opens it at the top;
 * - Back and Forward bring the earlier position back (waiting while the page's data loads and it grows tall enough);
 * - a change of the address's query alone (a filter, a sort, a search text) keeps the position.
 * The browser's own restoration is switched off, so it doesn't fight this.
 */
export function ScrollManager() {
  const location = useLocation()
  const type = useNavigationType()
  const positions = useRef<Record<string, number>>(load())
  const current = useRef({ key: location.key, path: location.pathname, y: 0 })

  useEffect(() => {
    const previous = history.scrollRestoration
    history.scrollRestoration = 'manual'
    let timer = 0
    const onScroll = () => {
      current.current.y = window.scrollY
      window.clearTimeout(timer)
      timer = window.setTimeout(() => {
        positions.current[current.current.key] = current.current.y
        save(positions.current)
      }, 150)
    }
    window.addEventListener('scroll', onScroll, { passive: true })
    return () => {
      window.clearTimeout(timer)
      window.removeEventListener('scroll', onScroll)
      history.scrollRestoration = previous
    }
  }, [])

  useLayoutEffect(() => {
    const was = current.current
    const samePage = was.path === location.pathname
    if (was.key !== location.key) {
      // Remember where the page we leave was.
      positions.current[was.key] = was.y
      save(positions.current)
    }
    current.current = { key: location.key, path: location.pathname, y: 0 }

    if (type === 'POP') {
      const target = positions.current[location.key] ?? 0
      if (target === 0) {
        window.scrollTo(0, 0)
        return
      }
      const deadline = performance.now() + 3000
      let frame = 0
      const cancel = () => window.cancelAnimationFrame(frame)
      const attempt = () => {
        window.scrollTo(0, target)
        // No scroll event comes when the position doesn't change, so note it here.
        current.current.y = window.scrollY
        // The page may still be loading: try again until it is tall enough (3 s at most).
        if (Math.abs(window.scrollY - target) > 1 && performance.now() < deadline) frame = window.requestAnimationFrame(attempt)
      }
      attempt()
      // A person scrolling by hand wins.
      window.addEventListener('wheel', cancel, { once: true, passive: true })
      window.addEventListener('touchmove', cancel, { once: true, passive: true })
      return () => {
        cancel()
        window.removeEventListener('wheel', cancel)
        window.removeEventListener('touchmove', cancel)
      }
    }
    if (samePage) current.current.y = window.scrollY
    else window.scrollTo(0, 0)
  }, [location.key, location.pathname, type])

  return null
}
