import { Link, Outlet } from 'react-router'
import { useShownPreferences, type User } from '../api/auth'
import { Logo } from './Logo'
import { PreferencesSync } from './PreferencesSync'
import { UserMenu } from './UserMenu'

/** Layout for signed-in pages: header (logo, account menu) and the page. */
export function AppShell({ user }: { user: User }) {
  const preferences = useShownPreferences(user)
  return (
    <div className="flex min-h-dvh flex-col">
      <PreferencesSync preferences={preferences} />
      <header className="sticky top-0 z-20 border-b border-line bg-bg/90 backdrop-blur">
        <div className="mx-auto flex max-w-6xl flex-wrap items-center gap-x-4 gap-y-2 px-4 py-2.5">
          <Link to="/" className="flex items-center gap-2.5 text-lg font-extrabold tracking-tight">
            <Logo size={30} />
            <span>Framepage</span>
          </Link>
          <div className="ml-auto">
            <UserMenu user={user} />
          </div>
        </div>
      </header>
      <main className="mx-auto w-full max-w-6xl flex-1 px-4 py-10">
        <Outlet />
      </main>
    </div>
  )
}
