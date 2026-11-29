import { useCallback, useEffect, useMemo, useRef, useState, type ReactNode } from 'react'
import { ToastContext } from '../lib/toast'

/** One short message at the bottom of the screen ("added to your list"); it goes away by itself. */
export function ToastProvider({ children }: { children: ReactNode }) {
  const [text, setText] = useState<string | null>(null)
  const timer = useRef<number | undefined>(undefined)
  const show = useCallback((message: string) => {
    setText(message)
    window.clearTimeout(timer.current)
    timer.current = window.setTimeout(() => setText(null), 4000)
  }, [])
  useEffect(() => () => window.clearTimeout(timer.current), [])
  const value = useMemo(() => ({ show }), [show])
  return (
    <ToastContext.Provider value={value}>
      {children}
      <div className="pointer-events-none fixed inset-x-0 bottom-5 z-50 flex justify-center px-4">
        {text && (
          <div role="status" className="pointer-events-auto rounded-xl bg-text px-4 py-2.5 text-sm font-semibold text-bg shadow-xl">
            {text}
          </div>
        )}
      </div>
    </ToastContext.Provider>
  )
}
