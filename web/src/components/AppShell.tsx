import { Outlet } from 'react-router'
import { useShownPreferences, type User } from '../api/auth'
import { AppFooter } from './AppFooter'
import { Brand, Rail, Sidebar } from './AppNav'
import { BottomBar } from './MobileNav'
import { PreviewProvider } from './Preview'
import { PreferencesSync } from './PreferencesSync'
import { SearchBox } from './SearchBox'
import { ToastProvider } from './Toast'
import { UserMenu } from './UserMenu'

/**
 * Layout for signed-in pages (DESIGN.md, Navigation): a sidebar on a wide
 * screen, an icon rail on a medium one and a bottom bar with a drawer on a
 * phone; the search sits in a slim bar over the page, with the account's avatar menu in its right corner.
 */
export function AppShell({ user }: { user: User }) {
  const preferences = useShownPreferences(user)
  return (
    <ToastProvider>
      <PreviewProvider>
        {/* A column on a phone, a row beside the sidebar or rail: either way the content column fills the height, so the footer sits at the bottom of a short page. */}
        <div className="flex min-h-dvh flex-col min-[600px]:flex-row">
          <PreferencesSync preferences={preferences} />
          <Sidebar user={user} />
          <Rail user={user} />
          {/* A size container: the movie page's hero is as wide as this column (100cqw), beyond the page's own max width. */}
          <div className="flex min-w-0 flex-1 flex-col [container-type:inline-size]">
            <header className="sticky top-0 z-20 border-b border-line bg-bg/90 backdrop-blur">
              {/* The search is a pill in the middle of the bar, as in most media apps; the account sits in the right corner. */}
              <div className="flex items-center gap-3 px-4 py-2 min-[600px]:grid min-[600px]:grid-cols-[1fr_minmax(0,34rem)_1fr] min-[600px]:px-6">
                <div className="min-[600px]:hidden">
                  <Brand />
                </div>
                <div className="hidden min-[600px]:block" />
                <div className="min-w-0 flex-1">
                  <SearchBox user={user} />
                </div>
                <div className="flex justify-end">
                  <UserMenu user={user} />
                </div>
              </div>
            </header>
            <main className="mx-auto w-full max-w-6xl flex-1 px-4 pt-10 pb-10">
              <Outlet />
            </main>
            {/* Under the content, never fixed. On a phone it keeps clear of the bottom bar,
                and of a page's action bar above it (its height is --toast-bottom, set while it shows). */}
            <div className="border-t border-line">
              <AppFooter className="mx-auto w-full max-w-6xl px-4 py-3 max-[599px]:pb-[max(calc(6.5rem+env(safe-area-inset-bottom,0px)),calc(var(--toast-bottom,0px)+1rem))]" />
            </div>
          </div>
          <BottomBar user={user} />
        </div>
      </PreviewProvider>
    </ToastProvider>
  )
}
