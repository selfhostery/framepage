import { useEffect, useId, useRef, useState, type KeyboardEvent } from 'react'
import { useTranslation } from 'react-i18next'
import type { Status } from '../api/catalog'
import { statusHint, statusText, type StatusKind } from '../lib/status'
import { Bookmark, ChevronDown, CircleCheck, CircleMinus, CirclePause, CirclePlay } from 'lucide-react'

const LOOK: Record<Status, string> = {
  planning: 'text-status-plan border-status-plan/55 bg-status-plan/10',
  watching: 'text-status-watch border-status-watch/55 bg-status-watch/10',
  paused: 'text-status-pause border-status-pause/55 bg-status-pause/10',
  completed: 'text-status-done border-status-done/55 bg-status-done/10',
  dropped: 'text-status-drop border-status-drop/55 bg-status-drop/10',
}
const TEXT: Record<Status, string> = {
  planning: 'text-status-plan',
  watching: 'text-status-watch',
  paused: 'text-status-pause',
  completed: 'text-status-done',
  dropped: 'text-status-drop',
}

function StatusIcon({ status, className = 'size-5.5' }: { status: Status; className?: string }) {
  const Icon = status === 'completed' ? CircleCheck : status === 'dropped' ? CircleMinus : status === 'watching' ? CirclePlay : status === 'paused' ? CirclePause : Bookmark
  return <Icon aria-hidden="true" strokeWidth={1.75} className={className} />
}

/** Status as a big colored button with a dropdown list (listbox). */
export function StatusSelect({
  value,
  options,
  onChange,
  labelId,
  compact = false,
  type,
}: {
  value: Status
  options: Status[]
  onChange: (s: Status) => void
  labelId: string
  /** A smaller button without the hint, and the list opens upwards: for the phone's action bar. */
  compact?: boolean
  /** 'book' or 'manga': the statuses are named for reading. */
  type?: StatusKind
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
        className={`flex w-full items-center rounded-2xl border-[1.5px] text-left font-extrabold transition-[border-color,transform] duration-150 hover:border-current active:scale-[0.98] active:ring-2 active:ring-current motion-reduce:transition-none motion-reduce:active:scale-100 ${compact ? 'min-h-11 gap-2 px-3 py-2 text-sm' : 'gap-3 px-3.5 py-3 text-base'} ${LOOK[value]}`}
      >
        <StatusIcon status={value} className={compact ? 'size-5' : undefined} />
        <span id={currentId}>
          {t(statusText(value, type))}
          {!compact && <span className="block text-xs font-semibold opacity-75">{t(statusHint(value, type))}</span>}
        </span>
        <ChevronDown aria-hidden="true" strokeWidth={1.75} className={`ml-auto ${compact ? 'size-5' : 'size-5.5'} transition-transform motion-reduce:transition-none ${open ? 'rotate-180' : ''}`} />
      </button>
      {open && (
        <div id={listId} role="listbox" aria-labelledby={labelId} className={`absolute right-0 left-0 z-20 ${compact ? 'bottom-full mb-1.5' : 'top-full mt-1.5'} rounded-2xl border border-line bg-surface p-1.5 shadow-xl`}>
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
              className={`flex w-full items-center gap-3 rounded-xl p-2.5 text-left ${i === active ? 'bg-bg ring-2 ring-focus ring-inset active:bg-text/[0.07]' : 'hover:bg-text/5 active:bg-text/[0.07]'}`}
            >
              <span className={TEXT[s]}>
                <StatusIcon status={s} className="size-5" />
              </span>
              <span>
                <b className="block text-sm">{t(statusText(s, type))}</b>
                <small className="block text-xs text-muted">{t(statusHint(s, type))}</small>
              </span>
              {s === value && <span className="ml-auto font-extrabold text-accent-text">✓</span>}
            </button>
          ))}
        </div>
      )}
    </div>
  )
}
