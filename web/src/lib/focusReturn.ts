import { useEffect, useRef, useState } from 'react'

/**
 * Giving the keyboard focus back when a dialog, a sheet or a menu closes.
 *
 * Radix gives it back only to its own Trigger, and a native <dialog> only to an
 * element that is still there. Neither helps when the opener is drawn anew by
 * the save the dialog made (a row that goes, a button replaced by another
 * control) or is disabled while the save runs. returnFocus covers those: it
 * focuses the opener once the dialog is gone; while the opener is disabled it
 * waits for it; when the opener is gone — now or a little later, when the
 * server has answered — it focuses the fallback, by default the first control
 * in the nearest part of the page that is still there.
 */

// With tabindex="-1": a text that took a control's place (the preview's "In your list") can hold the focus.
const FOCUSABLE = 'button, [href], input, select, textarea, summary, [tabindex]'
/** How long a closed dialog keeps looking after the focus it gave back. */
const WATCH_MS = 10_000

const nobody = () => document.activeElement === null || document.activeElement === document.body
const usable = (el: HTMLElement | null | undefined): el is HTMLElement => !!el && el.isConnected && !el.matches(':disabled')

/**
 * The first control in the nearest ancestor of the opener that is still in the
 * page (never the whole page). Only the nearest: while it has nothing to focus
 * (a "Saving…" in the opener's place) this waits for what comes next.
 */
function nearby(ancestors: HTMLElement[]): HTMLElement | null {
  const root = ancestors.find((a) => a.isConnected)
  if (!root || root === document.body) return null
  return Array.from(root.querySelectorAll<HTMLElement>(FOCUSABLE)).find((el) => usable(el) && el.checkVisibility()) ?? null
}

let stopPrevious: (() => void) | null = null
/** The opener of the call still waiting for its first frame, if any. */
let waitingFor: HTMLElement | null = null

export function returnFocus(opener: Element | null, fallback?: () => HTMLElement | null) {
  const from = opener instanceof HTMLElement && opener !== document.body ? opener : null
  // Two dialogs closing at once (the poster viewer over the picker): the outer
  // one, whose opener is still there, wins over the inner one, whose opener
  // went with the outer dialog. A call that names its fallback still wins.
  if (from && !from.isConnected && !fallback && waitingFor?.isConnected) return
  stopPrevious?.()
  const ancestors: HTMLElement[] = []
  for (let p = from?.parentElement; p; p = p.parentElement) ancestors.push(p)
  const target = () => (from?.isConnected ? from : (fallback?.() ?? nearby(ancestors)))

  let given: HTMLElement | null = null
  const place = () => {
    const el = target()
    // A disabled opener (a save running) gets the focus once it is enabled again.
    if (!usable(el)) return
    given = el // before focus(): its focusin must not read as the focus going elsewhere
    el.focus()
  }
  const check = () => {
    const now = document.activeElement
    if (given && now === given && usable(given)) return
    // The focus went somewhere on purpose (the user, another dialog): leave it there.
    if (!nobody() && now !== given) return stop()
    place()
  }

  const observer = new MutationObserver(check)
  const onFocusIn = (e: FocusEvent) => {
    if (e.target !== given) stop()
  }
  const timer = window.setTimeout(() => stop(), WATCH_MS)
  let frame = 0
  function stop() {
    cancelAnimationFrame(frame)
    observer.disconnect()
    document.removeEventListener('focusin', onFocusIn)
    document.removeEventListener('pointerdown', stop)
    window.clearTimeout(timer)
    if (stopPrevious === stop) {
      stopPrevious = null
      waitingFor = null
    }
  }
  stopPrevious = stop
  waitingFor = from

  // After the frame the dialog is gone from the page and React has drawn what the close changed.
  frame = requestAnimationFrame(() => {
    if (stopPrevious === stop) waitingFor = null
    // The focus already moved on (the user, another dialog): leave it there.
    if (!nobody() && document.activeElement !== from) return stop()
    place()
    observer.observe(document.body, { subtree: true, childList: true, attributes: true, attributeFilter: ['disabled'] })
    document.addEventListener('focusin', onFocusIn)
    document.addEventListener('pointerdown', stop)
  })
}

/** For a dialog that exists only while it is open: the focus goes back when it unmounts. */
export function useReturnFocusOnUnmount(fallback?: () => HTMLElement | null) {
  // Taken while rendering, before the dialog moves the focus inside it.
  const [opener] = useState(() => document.activeElement)
  const back = useRef(fallback)
  useEffect(() => {
    back.current = fallback
  })
  // The fallback as it is then; none given: the nearest control (and an outer dialog closing at once wins).
  useEffect(() => () => returnFocus(opener, back.current), [opener])
}
