import { useCallback, useEffect, useMemo, useRef, useState, type ReactNode } from 'react'
import { ToastContext, type ToastAction } from '../lib/toast'

/** One short message at the bottom of the screen ("added to your list"), optionally with an action ("Undo"); it goes away by itself. */
export function ToastProvider({ children }: { children: ReactNode }) {
  const [toast, setToast] = useState<{ text: string; action?: ToastAction } | null>(null)
  const timer = useRef<number | undefined>(undefined)
  const show = useCallback((text: string, action?: ToastAction) => {
    setToast({ text, action })
    window.clearTimeout(timer.current)
    // A message with an action stays longer, so there is time to press it.
    timer.current = window.setTimeout(() => setToast(null), action ? 8000 : 4000)
  }, [])
  useEffect(() => () => window.clearTimeout(timer.current), [])
  const value = useMemo(() => ({ show }), [show])
  return (
    <ToastContext.Provider value={value}>
      {children}
      <div className="pointer-events-none fixed inset-x-0 bottom-5 z-50 flex justify-center px-4">
        {toast && (
          <div role="status" className="pointer-events-auto flex items-center gap-4 rounded-xl bg-text px-4 py-2.5 text-sm font-semibold text-bg shadow-xl">
            <span>{toast.text}</span>
            {toast.action && (
              <button
                type="button"
                className="font-bold text-amber hover:underline"
                onClick={() => {
                  toast.action?.onClick()
                  setToast(null)
                }}
              >
                {toast.action.label}
              </button>
            )}
          </div>
        )}
      </div>
    </ToastContext.Provider>
  )
}
