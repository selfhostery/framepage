import { createContext, useContext } from 'react'

interface ToastContextValue {
  /** Shows one short message at the bottom of the screen. */
  show: (text: string) => void
}

export const ToastContext = createContext<ToastContextValue>({ show: () => {} })

export const useToast = () => useContext(ToastContext)
