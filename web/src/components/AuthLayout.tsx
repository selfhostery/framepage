import type { ReactNode } from 'react'
import { AppFooter } from './AppFooter'
import { Logo } from './Logo'

/** Centered card for first-run setup and sign-in, with the compact footer under it. */
export function AuthLayout({ title, children }: { title: string; children: ReactNode }) {
  return (
    <div className="flex min-h-dvh flex-col px-4">
      <main className="flex flex-1 items-center justify-center py-10">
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
      <AppFooter compact className="mx-auto w-full max-w-md pt-2 pb-[calc(1.5rem+env(safe-area-inset-bottom,0px))]" />
    </div>
  )
}
