import { useEffect, useReducer, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { useLocation, useNavigationType } from 'react-router'
import { ArrowLeft, ArrowRight } from 'lucide-react'

/** The Navigation API, where the web view has it (WebView2 does). */
interface NavigationHistory extends EventTarget {
  canGoBack: boolean
  canGoForward: boolean
}

/**
 * Whether the window's history has a page of this app to go back or forward
 * to. The Navigation API tells it (only this origin's pages count, not the
 * desktop app's address screen before them); without it, React Router's own
 * index in the history's state: back from any but the first, forward up to
 * the furthest page reached since the last new one.
 */
function useHistoryEdges() {
  const location = useLocation()
  const type = useNavigationType()
  const [, rerender] = useReducer((n: number) => n + 1, 0)
  const nav = (window as { navigation?: NavigationHistory }).navigation
  useEffect(() => {
    if (!nav) return
    nav.addEventListener('currententrychange', rerender)
    return () => nav.removeEventListener('currententrychange', rerender)
  }, [nav])
  const index = (window.history.state as { idx?: number } | null)?.idx ?? 0
  // The furthest page, kept up with each move (a state set while rendering, as React documents).
  const [reach, setReach] = useState({ key: location.key, furthest: index })
  let furthest = reach.furthest
  if (reach.key !== location.key) {
    furthest = type === 'PUSH' ? index : Math.max(reach.furthest, index)
    setReach({ key: location.key, furthest })
  }
  if (nav) return { back: nav.canGoBack, forward: nav.canGoForward }
  return { back: index > 0, forward: index < furthest }
}

/**
 * Back and forward in the top bar, left of the search: only in the desktop
 * app, whose window has no browser's buttons (Alt+← and Alt+→ work there as
 * in a browser), and only from the tablet width up (a phone-sized window
 * keeps its room for the search). An arrow with nowhere to go is dimmed and
 * does nothing; it stays focusable (aria-disabled, not disabled), so the
 * keyboard focus stays on it when the history's end is reached.
 */
export function HistoryArrows() {
  const { t } = useTranslation()
  const { back, forward } = useHistoryEdges()
  const button =
    'grid size-11 shrink-0 place-items-center rounded-full cursor-pointer hover:bg-text/10 active:bg-text/20 aria-disabled:cursor-default aria-disabled:opacity-40 aria-disabled:hover:bg-transparent aria-disabled:active:bg-transparent'
  return (
    <div className="flex items-center">
      <button type="button" aria-label={t('nav.back')} title={t('nav.back')} aria-disabled={!back} onClick={() => back && window.history.back()} className={button}>
        <ArrowLeft aria-hidden="true" strokeWidth={1.75} className="size-5" />
      </button>
      <button type="button" aria-label={t('nav.forward')} title={t('nav.forward')} aria-disabled={!forward} onClick={() => forward && window.history.forward()} className={button}>
        <ArrowRight aria-hidden="true" strokeWidth={1.75} className="size-5" />
      </button>
    </div>
  )
}
