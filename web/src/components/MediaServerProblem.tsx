import type { ReactNode } from 'react'
import { TriangleAlert } from 'lucide-react'

/** A problem of a media server or account: a red box with its title, text and actions. */
export function Problem({ title, text, children }: { title: string; text: string; children?: ReactNode }) {
  return (
    <div className="flex gap-3 rounded-xl border border-danger/45 bg-danger/7 px-3.5 py-3">
      <TriangleAlert aria-hidden="true" className="mt-0.5 size-5 shrink-0 text-danger" />
      <div className="flex flex-col gap-1">
        <p className="font-bold">{title}</p>
        <p className="text-sm">{text}</p>
        {children && <div className="mt-1.5">{children}</div>}
      </div>
    </div>
  )
}
