import type { ReactNode } from 'react'
import { Logo } from './Logo'

/** Centered card for first-run setup and sign-in. */
export function AuthLayout({ title, children }: { title: string; children: ReactNode }) {
  return (
    <main className="flex min-h-dvh items-center justify-center px-4 py-10">
      <div className="flex w-full max-w-md flex-col gap-5">
        <div className="flex items-center gap-2.5 text-2xl font-extrabold tracking-tight">
          <Logo size={40} />
          <span>Framepage</span>
        </div>
        <section className="flex flex-col gap-4 rounded-2xl border border-line bg-surface p-6">
          <h1 className="text-2xl font-extrabold tracking-tight text-balance">{title}</h1>
          {children}
        </section>
      </div>
    </main>
  )
}
