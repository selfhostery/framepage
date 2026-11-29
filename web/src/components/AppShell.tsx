import { Link, NavLink, Outlet } from 'react-router'
import { useTranslation } from 'react-i18next'
import { useShownPreferences, type User } from '../api/auth'
import { Logo } from './Logo'
import { MoviePreviewProvider } from './MoviePreview'
import { PreferencesSync } from './PreferencesSync'
import { SearchBox } from './SearchBox'
import { ToastProvider } from './Toast'
import { UserMenu } from './UserMenu'

/** Layout for signed-in pages: header (logo, search, my list, account menu) and the page. */
export function AppShell({ user }: { user: User }) {
  const { t } = useTranslation()
  const preferences = useShownPreferences(user)
  return (
    <ToastProvider>
      <MoviePreviewProvider>
        <div className="flex min-h-dvh flex-col">
          <PreferencesSync preferences={preferences} />
          <header className="sticky top-0 z-20 border-b border-line bg-bg/90 backdrop-blur">
            <div className="mx-auto flex max-w-6xl flex-wrap items-center gap-x-4 gap-y-2 px-4 py-2.5">
              <Link to="/" className="flex items-center gap-2.5 text-lg font-extrabold tracking-tight">
                <Logo size={30} />
                <span>Framepage</span>
              </Link>
              <SearchBox user={user} />
              <nav className="ml-auto flex items-center gap-2">
                <NavLink
                  to="/"
                  end
                  className={({ isActive }) =>
                    `rounded-lg px-3 py-1.5 text-sm font-semibold ${isActive ? 'bg-surface text-text ring-1 ring-line' : 'text-muted hover:text-text'}`
                  }
                >
                  {t('nav.myList')}
                </NavLink>
                <UserMenu user={user} />
              </nav>
            </div>
          </header>
          <main className="mx-auto w-full max-w-6xl flex-1 px-4 py-10">
            <Outlet />
          </main>
        </div>
      </MoviePreviewProvider>
    </ToastProvider>
  )
}
