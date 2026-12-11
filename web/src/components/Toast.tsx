import { useCallback, useEffect, useMemo, useRef, useState, type ReactNode } from 'react'
import { useTranslation } from 'react-i18next'
import { ToastContext, type ToastAction } from '../lib/toast'

/** One short message at the bottom of the screen ("added to your library"), optionally with an action ("Undo"); a plain message goes away by itself, one with an action stays until the action is used or it is dismissed. */
export function ToastProvider({ children }: { children: ReactNode }) {
  const { t } = useTranslation()
  const [toast, setToast] = useState<{ text: string; action?: ToastAction } | null>(null)
  const timer = useRef<number | undefined>(undefined)
  const show = useCallback((text: string, action?: ToastAction) => {
    setToast({ text, action })
    window.clearTimeout(timer.current)
    // A message with an action ("Undo") must not vanish before it is pressed.
    if (!action) timer.current = window.setTimeout(() => setToast(null), 4000)
  }, [])
  useEffect(() => () => window.clearTimeout(timer.current), [])
  const value = useMemo(() => ({ show }), [show])
  return (
    <ToastContext.Provider value={value}>
      {children}
      <div className="pointer-events-none fixed inset-x-0 bottom-[var(--toast-bottom,calc(4.75rem+env(safe-area-inset-bottom,0px)))] z-[60] min-[600px]:bottom-5 flex justify-center px-4">
        {toast && (
          <div role="status" className="pointer-events-auto flex items-center gap-4 rounded-xl bg-text px-4 py-2.5 text-sm font-semibold text-bg shadow-xl [--focus:var(--focus-inverse)]">
            <span>{toast.text}</span>
            {toast.action && (
              <>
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
                {toast.action.extra && (
                  <button
                    type="button"
                    className="font-bold text-amber hover:underline"
                    onClick={() => {
                      toast.action?.extra?.onClick()
                      setToast(null)
                    }}
                  >
                    {toast.action.extra.label}
                  </button>
                )}
                <button type="button" aria-label={t('toast.dismiss')} className="-mr-1 text-lg leading-none opacity-70 hover:opacity-100" onClick={() => setToast(null)}>
                  ×
                </button>
              </>
            )}
          </div>
        )}
      </div>
    </ToastContext.Provider>
  )
}
