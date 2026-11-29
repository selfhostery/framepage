/** Error for the whole form (wrong password, no connection…). */
export function FormError({ children }: { children: string | null | undefined }) {
  if (!children) return null
  return (
    <div
      role="alert"
      className="rounded-xl border border-status-drop/40 bg-status-drop/10 px-3 py-2.5 text-sm font-semibold text-status-drop"
    >
      {children}
    </div>
  )
}
