import { useEffect, useId, useRef, useState, type KeyboardEvent } from 'react'
import { useTranslation } from 'react-i18next'
import type { Status } from '../api/catalog'
import { STATUS_HINT, STATUS_TEXT } from '../lib/status'

const LOOK: Record<Status, string> = {
  planning: 'text-status-plan border-status-plan/55 bg-status-plan/10',
  in_progress: 'text-status-plan border-status-plan/55 bg-status-plan/10',
  completed: 'text-status-done border-status-done/55 bg-status-done/10',
  paused: 'text-muted border-muted/55 bg-muted/10',
  dropped: 'text-status-drop border-status-drop/55 bg-status-drop/10',
}
const TEXT: Record<Status, string> = {
  planning: 'text-status-plan',
  in_progress: 'text-status-plan',
  completed: 'text-status-done',
  paused: 'text-muted',
  dropped: 'text-status-drop',
}

function StatusIcon({ status, className = 'size-5.5' }: { status: Status; className?: string }) {
  const common = { viewBox: '0 0 24 24', fill: 'none', stroke: 'currentColor', strokeLinecap: 'round' as const, strokeLinejoin: 'round' as const, className, 'aria-hidden': true }
  switch (status) {
    case 'completed':
      return (
        <svg {...common} strokeWidth={2.4}>
          <circle cx="12" cy="12" r="9" />
          <path d="m8 12.5 2.7 2.7L16.5 9.5" />
        </svg>
      )
    case 'dropped':
      return (
        <svg {...common} strokeWidth={2.2}>
          <circle cx="12" cy="12" r="9" />
          <path d="M8 12h8" />
        </svg>
      )
    case 'paused':
      return (
        <svg {...common} strokeWidth={2.2}>
          <circle cx="12" cy="12" r="9" />
          <path d="M10 9v6M14 9v6" />
        </svg>
      )
    default:
      return (
        <svg {...common} strokeWidth={2.2}>
          <path d="M6 3h12v18l-6-4.5L6 21z" />
        </svg>
      )
  }
}

/** Status as a big colored button with a dropdown list (listbox). */
export function StatusSelect({
  value,
  options,
  onChange,
  labelId,
}: {
  value: Status
  options: Status[]
  onChange: (s: Status) => void
  labelId: string
}) {
  const { t } = useTranslation()
  const currentId = useId()
  const listId = useId()
  const [open, setOpen] = useState(false)
  const [active, setActive] = useState(0)
  const ref = useRef<HTMLDivElement>(null)
  const button = useRef<HTMLButtonElement>(null)

  useEffect(() => {
    if (!open) return
    const onDown = (e: MouseEvent) => {
      if (!ref.current?.contains(e.target as Node)) setOpen(false)
    }
    document.addEventListener('mousedown', onDown)
    return () => document.removeEventListener('mousedown', onDown)
  }, [open])

  const toggle = () => {
    setActive(Math.max(0, options.indexOf(value)))
    setOpen(!open)
  }
  const pick = (s: Status) => {
    setOpen(false)
    button.current?.focus()
    if (s !== value) onChange(s)
  }
  const onKey = (e: KeyboardEvent) => {
    if (!open) {
      if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
        e.preventDefault()
        toggle()
      }
      return
    }
    if (e.key === 'Tab') {
      // Let the focus move on, and close the list behind it.
      setOpen(false)
    } else if (e.key === 'Escape') {
      e.preventDefault()
      setOpen(false)
    } else if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
      e.preventDefault()
      setActive((a) => (a + (e.key === 'ArrowDown' ? 1 : options.length - 1)) % options.length)
    } else if (e.key === 'Enter' || e.key === ' ') {
      e.preventDefault()
      const s = options[active]
      if (s) pick(s)
    }
  }

  return (
    <div
      ref={ref}
      className="relative"
      onKeyDown={onKey}
      onBlur={(e) => {
        // Focus left the whole component (not just moved between its parts).
        if (!e.currentTarget.contains(e.relatedTarget)) setOpen(false)
      }}
    >
      <button
        ref={button}
        type="button"
        aria-haspopup="listbox"
        aria-expanded={open}
        aria-controls={open ? listId : undefined}
        // The focus stays on the button; this tells assistive technology which option is highlighted.
        aria-activedescendant={open ? `${listId}-${active}` : undefined}
        aria-labelledby={`${labelId} ${currentId}`}
        onClick={toggle}
        className={`flex w-full items-center gap-3 rounded-2xl border-[1.5px] px-3.5 py-3 text-left text-base font-extrabold ${LOOK[value]}`}
      >
        <StatusIcon status={value} />
        <span id={currentId}>
          {t(STATUS_TEXT[value])}
          <span className="block text-xs font-semibold opacity-75">{t(STATUS_HINT[value])}</span>
        </span>
        <svg
          viewBox="0 0 24 24"
          fill="none"
          stroke="currentColor"
          strokeWidth={2.4}
          strokeLinecap="round"
          strokeLinejoin="round"
          aria-hidden="true"
          className={`ml-auto size-5.5 transition-transform motion-reduce:transition-none ${open ? 'rotate-180' : ''}`}
        >
          <path d="m6 9 6 6 6-6" />
        </svg>
      </button>
      {open && (
        <div id={listId} role="listbox" aria-labelledby={labelId} className="absolute top-full right-0 left-0 z-20 mt-1.5 rounded-2xl border border-line bg-surface p-1.5 shadow-xl">
          {options.map((s, i) => (
            <button
              key={s}
              id={`${listId}-${i}`}
              type="button"
              role="option"
              aria-selected={s === value}
              tabIndex={-1}
              onMouseEnter={() => setActive(i)}
              onClick={() => pick(s)}
              className={`flex w-full items-center gap-3 rounded-xl p-2.5 text-left ${i === active ? 'bg-bg' : ''}`}
            >
              <span className={TEXT[s]}>
                <StatusIcon status={s} className="size-5" />
              </span>
              <span>
                <b className="block text-sm">{t(STATUS_TEXT[s])}</b>
                <small className="block text-xs text-muted">{t(STATUS_HINT[s])}</small>
              </span>
              {s === value && <span className="ml-auto font-extrabold text-accent-text">✓</span>}
            </button>
          ))}
        </div>
      )}
    </div>
  )
}
