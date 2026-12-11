import { createContext, useContext } from 'react'

/** A button inside a message, e.g. "Undo". */
export interface ToastAction {
  label: string
  onClick: () => void
  /** A second button next to it ("Undo" beside "Mark watched"). */
  extra?: { label: string; onClick: () => void }
}

interface ToastContextValue {
  /** Shows one short message at the bottom of the screen, optionally with an action. */
  show: (text: string, action?: ToastAction) => void
}

export const ToastContext = createContext<ToastContextValue>({ show: () => {} })

export const useToast = () => useContext(ToastContext)
