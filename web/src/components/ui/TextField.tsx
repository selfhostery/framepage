import { useId, type InputHTMLAttributes, type ReactNode } from 'react'

interface Props extends InputHTMLAttributes<HTMLInputElement> {
  label: string
  hint?: string
  error?: string | null
  /** Extra content under the field (e.g. password rules), linked for screen readers. */
  below?: (describedById: string) => ReactNode
}

/** Labelled input with hint and error text wired up for screen readers. */
export function TextField({ label, hint, error, below, className = '', ...input }: Props) {
  const id = useId()
  const hintId = hint ? `${id}-hint` : undefined
  const errorId = error ? `${id}-error` : undefined
  const belowId = below ? `${id}-below` : undefined
  return (
    <div className={`flex flex-col gap-1.5 ${className}`}>
      <label htmlFor={id} className="text-sm font-semibold">
        {label}
      </label>
      <input
        id={id}
        aria-invalid={error ? true : undefined}
        aria-describedby={[errorId, hintId, belowId].filter(Boolean).join(' ') || undefined}
        className={`rounded-xl border bg-bg px-3 py-2.5 text-[15px] outline-none focus:border-amber focus:ring-3 focus:ring-amber/25 ${
          error ? 'border-status-drop' : 'border-line'
        }`}
        {...input}
      />
      {error && (
        <p id={errorId} className="text-sm font-semibold text-status-drop">
          {error}
        </p>
      )}
      {hint && !error && (
        <p id={hintId} className="text-xs text-muted">
          {hint}
        </p>
      )}
      {belowId && below?.(belowId)}
    </div>
  )
}
