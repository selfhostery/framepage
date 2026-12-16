import { useEffect, useRef, useState, type KeyboardEvent as ReactKeyboardEvent } from 'react'
import { useTranslation } from 'react-i18next'
import { MOVIE_STATUSES, type Status } from '../api/catalog'
import { returnFocus } from '../lib/focusReturn'
import { statusText, type StatusKind } from '../lib/status'
import { Button } from './ui/Button'

/**
 * Split button "Add to library ▾": the main part adds with the default status
 * (Plan to watch); ▾ opens a menu to pick another status. The menu can be
 * controlled by the parent; otherwise it handles Escape itself. The menu follows
 * the menu-button keyboard pattern: Enter, Space or ↓ on ▾ open it with the first
 * item focused (↑: the last), ↑ ↓ move (wrapping), Home/End jump, Tab closes, and
 * when the menu closes with the focus inside it, the focus goes back to ▾.
 */
export function AddToLibraryButton<S extends Status>({
  onAdd,
  statuses = MOVIE_STATUSES as S[],
  menuOpen: controlledOpen,
  setMenuOpen: setControlledOpen,
  menuBelow = false,
  type,
}: {
  onAdd: (status: S) => void
  /** The statuses in the menu (default: a movie's); the first is the default. */
  statuses?: S[]
  /** Open the menu downwards (default: upwards, for the bottom of a bar). */
  menuBelow?: boolean
  menuOpen?: boolean
  setMenuOpen?: (open: boolean) => void
  /** 'book' or 'manga': the statuses are named for reading. */
  type?: StatusKind
}) {
  const { t } = useTranslation()
  const ref = useRef<HTMLDivElement>(null)
  const [ownOpen, setOwnOpen] = useState(false)
  const controlled = controlledOpen !== undefined && setControlledOpen !== undefined
  const open = controlled ? controlledOpen : ownOpen
  const setOpen = controlled ? setControlledOpen : setOwnOpen
  const toggle = useRef<HTMLButtonElement>(null)
  const menu = useRef<HTMLDivElement>(null)
  // Where the focus goes when the menu opens by keyboard; whether it is inside the menu now.
  const focusOnOpen = useRef<'first' | 'last' | null>(null)
  const focusInside = useRef(false)

  const items = () => Array.from(menu.current?.querySelectorAll<HTMLElement>('[role="menuitem"]') ?? [])

  useEffect(() => {
    if (open) {
      const list = items()
      const target = focusOnOpen.current === 'last' ? list[list.length - 1] : focusOnOpen.current === 'first' ? list[0] : undefined
      target?.focus()
      focusOnOpen.current = null
    } else if (focusInside.current) {
      focusInside.current = false
      toggle.current?.focus()
    }
  }, [open])

  useEffect(() => {
    if (!open) return
    const onDown = (e: MouseEvent) => {
      if (!ref.current?.contains(e.target as Node)) {
        focusInside.current = false
        setOpen(false)
      }
    }
    const onKey = (e: KeyboardEvent) => {
      if (!controlled && e.key === 'Escape') setOpen(false)
    }
    document.addEventListener('mousedown', onDown)
    document.addEventListener('keydown', onKey)
    return () => {
      document.removeEventListener('mousedown', onDown)
      document.removeEventListener('keydown', onKey)
    }
  }, [open, setOpen, controlled])

  const add = (s: S) => {
    // Adding replaces this button with the status control: the focus moves on to it.
    // Whichever way it was added (the button, ▾ and its menu), the focus lands on the status control that takes the button's place.
    const part = ref.current?.closest<HTMLElement>('section, [role="toolbar"]')
    returnFocus(focusInside.current ? toggle.current : document.activeElement, () => part?.querySelector<HTMLElement>('button[aria-haspopup="listbox"]') ?? null)
    setOpen(false)
    onAdd(s)
  }

  const onToggleKey = (e: ReactKeyboardEvent) => {
    if (e.key !== 'ArrowDown' && e.key !== 'ArrowUp') return
    e.preventDefault()
    if (open) {
      const list = items()
      list[e.key === 'ArrowDown' ? 0 : list.length - 1]?.focus()
    } else {
      focusOnOpen.current = e.key === 'ArrowDown' ? 'first' : 'last'
      setOpen(true)
    }
  }
  const onMenuKey = (e: ReactKeyboardEvent) => {
    const list = items()
    const i = list.indexOf(document.activeElement as HTMLElement)
    let next: number | null = null
    if (e.key === 'ArrowDown') next = (i + 1) % list.length
    else if (e.key === 'ArrowUp') next = (i - 1 + list.length) % list.length
    else if (e.key === 'Home') next = 0
    else if (e.key === 'End') next = list.length - 1
    else if (e.key === 'Tab') {
      // Close and let Tab go on from the button.
      focusInside.current = false
      toggle.current?.focus()
      setOpen(false)
      return
    }
    if (next === null) return
    e.preventDefault()
    list[next]?.focus()
  }

  return (
    // A long label (German) wraps onto a second line instead of pushing the arrow out of a narrow card.
    <div ref={ref} className="relative inline-flex max-w-full">
      <Button type="button" onClick={() => add(statuses[0]!)} className="min-w-0 shrink rounded-r-none whitespace-normal">
        {t('addToLibrary.addToLibrary')}
      </Button>
      <Button
        ref={toggle}
        type="button"
        aria-label={t('addToLibrary.chooseStatus')}
        aria-haspopup="menu"
        aria-expanded={open}
        onFocus={() => (focusInside.current = false)}
        onKeyDown={onToggleKey}
        onClick={(e) => {
          // detail 0: pressed with Enter or Space, so the first item gets the focus.
          if (!open && e.detail === 0) focusOnOpen.current = 'first'
          setOpen(!open)
        }}
        className="rounded-l-none border-l border-primary-fg/25 px-2.5"
      >
        ▾
      </Button>
      {open && (
        <div
          ref={menu}
          role="menu"
          onFocus={() => (focusInside.current = true)}
          onKeyDown={onMenuKey}
          aria-label={t('addToLibrary.chooseStatus')}
          className={`absolute left-0 z-10 min-w-full ${menuBelow ? 'top-full mt-1.5' : 'bottom-full mb-1.5'} rounded-xl border border-line bg-surface p-1.5 shadow-xl`}
        >
          {statuses.map((s) => (
            <button
              key={s}
              type="button"
              role="menuitem"
              tabIndex={-1}
              onClick={() => add(s)}
              className="block w-full rounded-lg px-3 py-2 text-left text-sm whitespace-nowrap hover:bg-text/5 active:bg-text/[0.07]"
            >
              {t(statusText(s as Status, type))}
              {s === statuses[0] && <span className="ml-2 text-xs text-muted">{t('addToLibrary.default')}</span>}
            </button>
          ))}
        </div>
      )}
    </div>
  )
}
