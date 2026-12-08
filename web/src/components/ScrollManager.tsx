import { useEffect, useLayoutEffect, useRef } from 'react'
import { useLocation, useNavigationType } from 'react-router'

const STORAGE_KEY = 'framepage.scroll'

const SCROLL_KEYS = new Set(['PageUp', 'PageDown', 'Home', 'End', 'ArrowUp', 'ArrowDown', ' '])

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
      timer = window.setTimeout(flush, 150)
    }
    // A reload or a closing tab right after scrolling must not lose the last position.
    function flush() {
      window.clearTimeout(timer)
      positions.current[current.current.key] = current.current.y
      save(positions.current)
    }
    window.addEventListener('scroll', onScroll, { passive: true })
    window.addEventListener('pagehide', flush)
    return () => {
      window.clearTimeout(timer)
      window.removeEventListener('scroll', onScroll)
      window.removeEventListener('pagehide', flush)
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
      const root = document.documentElement
      const started = performance.now()
      let stableSince = started
      let height = root.scrollHeight
      let frame = 0
      // The browser's scroll anchoring would move the page when the data arrives and the page grows.
      root.style.overflowAnchor = 'none'
      const stop = () => {
        window.cancelAnimationFrame(frame)
        root.style.overflowAnchor = ''
      }
      const attempt = () => {
        const now = performance.now()
        window.scrollTo(0, target)
        // No scroll event comes when the position doesn't change, so note it here.
        current.current.y = window.scrollY
        if (root.scrollHeight !== height) {
          height = root.scrollHeight
          stableSince = now
        }
        // Keep holding the position while the page may still grow: until its height has been steady
        // for a while at the target, and 3 s at most.
        const done = Math.abs(window.scrollY - target) <= 1 && now - stableSince > 800
        if (done || now - started > 3000) root.style.overflowAnchor = ''
        else frame = window.requestAnimationFrame(attempt)
      }
      attempt()
      // A person scrolling by hand wins.
      const onKey = (e: KeyboardEvent) => {
        if (!SCROLL_KEYS.has(e.key) || e.altKey || e.ctrlKey || e.metaKey) return
        const el = e.target
        // Keys in a field move its caret, not the page.
        if (el instanceof HTMLElement && (el.isContentEditable || /^(INPUT|TEXTAREA|SELECT)$/.test(el.tagName))) return
        stop()
      }
      // A press on the page's own scrollbar lands on the root element.
      const onPointer = (e: PointerEvent) => {
        if (e.target === root) stop()
      }
      window.addEventListener('wheel', stop, { once: true, passive: true })
      window.addEventListener('touchmove', stop, { once: true, passive: true })
      window.addEventListener('keydown', onKey)
      window.addEventListener('pointerdown', onPointer)
      return () => {
        stop()
        window.removeEventListener('wheel', stop)
        window.removeEventListener('touchmove', stop)
        window.removeEventListener('keydown', onKey)
        window.removeEventListener('pointerdown', onPointer)
      }
    }
    if (samePage) current.current.y = window.scrollY
    else window.scrollTo(0, 0)
  }, [location.key, location.pathname, type])

  return null
}
