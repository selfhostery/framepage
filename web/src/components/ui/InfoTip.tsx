import { useId, useRef, useState, type PointerEvent, type ReactNode } from 'react'
import { Popover } from 'radix-ui'
import { Info } from 'lucide-react'
import { cn } from '@/lib/utils'

/** How long the pointer may be away from the trigger and the note before a note opened by hover closes. */
const LEAVE_MS = 150

/**
 * "ⓘ with a note" (DESIGN.md): a small button with an info icon and, when
 * given, a short text of its own; the note opens beside it. With a mouse it
 * opens on hover, with the keyboard on focus, and anywhere a press opens it
 * and keeps it open (another press, a press elsewhere or Escape closes it).
 * The focus stays on the button and the note describes it while open.
 * Built on Radix Popover: it places the note, keeps it on screen and closes it.
 */
export function InfoTip({
  label,
  children,
  text,
  className,
}: {
  /** The button's name when it shows no text of its own. */
  label?: string
  /** The note. */
  children: ReactNode
  /** Text shown beside the icon, also the button's name. */
  text?: ReactNode
  className?: string
}) {
  const [open, setOpen] = useState(false)
  // What opened it: a note opened by a press or the keyboard stays when the
  // pointer goes away; one opened by the keyboard closes when the focus leaves.
  const [by, setBy] = useState<'hover' | 'press' | 'focus' | null>(null)
  const pinned = by === 'press' || by === 'focus'
  const leaving = useRef<number | undefined>(undefined)
  const noteId = useId()

  const show = (how: 'hover' | 'press' | 'focus') => {
    window.clearTimeout(leaving.current)
    setOpen(true)
    if (how !== 'hover' || by === null) setBy(how)
  }
  const hideSoon = () => {
    if (pinned) return
    window.clearTimeout(leaving.current)
    leaving.current = window.setTimeout(close, LEAVE_MS)
  }
  const close = () => {
    window.clearTimeout(leaving.current)
    setOpen(false)
    setBy(null)
  }
  const mouse = (e: PointerEvent) => e.pointerType === 'mouse'

  return (
    <Popover.Root
      open={open}
      onOpenChange={(next) => {
        if (!next) close()
      }}
    >
      <Popover.Trigger
        aria-label={text ? undefined : label}
        aria-describedby={open ? noteId : undefined}
        className={cn(
          'inline-flex cursor-pointer items-center gap-1.5 rounded-md text-left text-sm font-semibold text-accent-text hover:underline focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-accent [@media(any-pointer:coarse)]:min-h-11',
          className,
        )}
        onClick={(e) => {
          // The press decides, not Radix's toggle: it pins an open note, or closes a pinned one.
          e.preventDefault()
          if (pinned) close()
          else show('press')
        }}
        onPointerEnter={(e) => mouse(e) && show('hover')}
        onPointerLeave={(e) => mouse(e) && hideSoon()}
        // Only the keyboard's focus opens it: a press focuses the button too.
        onFocus={(e) => e.currentTarget.matches(':focus-visible') && show('focus')}
        onBlur={() => by === 'focus' && close()}
      >
        <Info aria-hidden="true" className="size-4 shrink-0" />
        {text}
      </Popover.Trigger>
      <Popover.Portal>
        <Popover.Content
          id={noteId}
          role="tooltip"
          side="bottom"
          align="start"
          sideOffset={6}
          collisionPadding={8}
          // The focus stays on the button.
          onOpenAutoFocus={(e) => e.preventDefault()}
          onCloseAutoFocus={(e) => e.preventDefault()}
          onPointerEnter={(e) => mouse(e) && show('hover')}
          onPointerLeave={(e) => mouse(e) && hideSoon()}
          className="z-50 flex w-[min(22rem,calc(100vw-1rem))] flex-col gap-2 rounded-xl border border-line bg-overlay px-4 py-3 text-sm text-text shadow-xl"
        >
          {children}
        </Popover.Content>
      </Popover.Portal>
    </Popover.Root>
  )
}
