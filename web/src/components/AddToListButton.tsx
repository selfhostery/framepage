import { useEffect, useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { MOVIE_STATUSES, type Status } from '../api/catalog'
import { STATUS_TEXT } from '../lib/status'

const DEFAULT_STATUS: Status = 'planning'

/**
 * Split button "Add to my list ▾": the main part adds with the default status
 * (Plan to watch); ▾ opens a menu to pick another status. The menu can be
 * controlled by the parent (the preview dialog does, so Escape closes the
 * menu before the dialog); otherwise it handles Escape itself.
 */
export function AddToListButton({
  onAdd,
  menuOpen: controlledOpen,
  setMenuOpen: setControlledOpen,
  menuBelow = false,
}: {
  onAdd: (status: Status) => void
  /** Open the menu downwards (default: upwards, for the bottom of the preview). */
  menuBelow?: boolean
  menuOpen?: boolean
  setMenuOpen?: (open: boolean) => void
}) {
  const { t } = useTranslation()
  const ref = useRef<HTMLDivElement>(null)
  const [ownOpen, setOwnOpen] = useState(false)
  const controlled = controlledOpen !== undefined && setControlledOpen !== undefined
  const open = controlled ? controlledOpen : ownOpen
  const setOpen = controlled ? setControlledOpen : setOwnOpen

  useEffect(() => {
    if (!open) return
    const onDown = (e: MouseEvent) => {
      if (!ref.current?.contains(e.target as Node)) setOpen(false)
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

  const add = (s: Status) => {
    setOpen(false)
    onAdd(s)
  }

  return (
    <div ref={ref} className="relative inline-flex">
      <button
        type="button"
        onClick={() => add(DEFAULT_STATUS)}
        className="rounded-l-xl bg-primary px-4 py-2.5 text-sm font-bold text-primary-fg hover:opacity-90"
      >
        {t('preview.addToList')}
      </button>
      <button
        type="button"
        aria-label={t('preview.chooseStatus')}
        aria-haspopup="menu"
        aria-expanded={open}
        onClick={() => setOpen(!open)}
        className="rounded-r-xl border-l border-primary-fg/25 bg-primary px-2.5 py-2.5 text-sm font-bold text-primary-fg hover:opacity-90"
      >
        ▾
      </button>
      {open && (
        <div
          role="menu"
          aria-label={t('preview.chooseStatus')}
          className={`absolute left-0 z-10 min-w-full ${menuBelow ? 'top-full mt-1.5' : 'bottom-full mb-1.5'} rounded-xl border border-line bg-surface p-1.5 shadow-xl`}
        >
          {MOVIE_STATUSES.map((s) => (
            <button
              key={s}
              type="button"
              role="menuitem"
              onClick={() => add(s)}
              className="block w-full rounded-lg px-3 py-2 text-left text-sm whitespace-nowrap hover:bg-bg"
            >
              {t(STATUS_TEXT[s])}
              {s === DEFAULT_STATUS && <span className="ml-2 text-xs text-muted">{t('preview.default')}</span>}
            </button>
          ))}
        </div>
      )}
    </div>
  )
}
