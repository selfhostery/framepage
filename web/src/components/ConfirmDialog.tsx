import { useEffect, useRef } from 'react'
import { useTranslation } from 'react-i18next'
import { useReturnFocusOnUnmount } from '../lib/focusReturn'
import { Button } from './ui/Button'

/**
 * A small modal question: the action happens only after "confirm". A native
 * modal dialog keeps focus inside; Escape, a click outside and Cancel all say no.
 * Focus starts on Cancel (the safe answer) and goes back where it was on close
 * (if the answer removed that control, to the nearest one still there).
 */
export function ConfirmDialog({
  title,
  text,
  confirmLabel,
  onConfirm,
  onCancel,
}: {
  title: string
  text: string
  confirmLabel: string
  onConfirm: () => void
  onCancel: () => void
}) {
  const { t } = useTranslation()
  const ref = useRef<HTMLDialogElement>(null)
  useReturnFocusOnUnmount()

  useEffect(() => {
    const dialog = ref.current
    if (!dialog) return
    if (!dialog.open) dialog.showModal()
    dialog.querySelector<HTMLButtonElement>('[data-cancel]')?.focus()
    return () => {
      // While the modal is open the rest of the page is inert and can't take
      // the focus back (React's Strict Mode runs this cleanup with it open).
      if (dialog.open) dialog.close()
    }
  }, [])

  return (
    <dialog
      ref={ref}
      aria-labelledby="confirm-title"
      aria-describedby="confirm-text"
      onCancel={(e) => {
        e.preventDefault()
        onCancel()
      }}
      onMouseDown={(e) => {
        const r = e.currentTarget.getBoundingClientRect()
        if (e.clientX < r.left || e.clientX > r.right || e.clientY < r.top || e.clientY > r.bottom) onCancel()
      }}
      className="m-auto w-[calc(100%-2rem)] max-w-md rounded-2xl bg-surface p-6 text-text shadow-2xl backdrop:bg-black/55"
    >
      <h2 id="confirm-title" className="text-lg font-bold">
        {title}
      </h2>
      <p id="confirm-text" className="mt-2 text-sm text-muted">
        {text}
      </p>
      <div className="mt-5 flex flex-wrap justify-end gap-2">
        <Button data-cancel variant="ghost" onClick={onCancel}>
          {t('common.cancel')}
        </Button>
        <Button onClick={onConfirm}>{confirmLabel}</Button>
      </div>
    </dialog>
  )
}
