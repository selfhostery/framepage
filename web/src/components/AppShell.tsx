import { useTranslation } from 'react-i18next'
import { Link, Outlet } from 'react-router'
import type { User } from '../api/auth'
import { LANGUAGE_NAMES, LANGUAGES, currentLanguage, type Language } from '../i18n'
import { THEMES, useTheme, type Theme } from '../lib/theme'
import { Logo } from './Logo'
import { UserMenu } from './UserMenu'

/** Layout for signed-in pages: header (language, theme, account menu) and the page. */
export function AppShell({ user }: { user: User }) {
  const { t, i18n } = useTranslation()
  const [theme, setTheme] = useTheme()
  return (
    <div className="flex min-h-dvh flex-col">
      <header className="sticky top-0 z-20 border-b border-line bg-bg/90 backdrop-blur">
        <div className="mx-auto flex max-w-6xl flex-wrap items-center gap-x-4 gap-y-2 px-4 py-2.5">
          <Link to="/" className="flex items-center gap-2.5 text-lg font-extrabold tracking-tight">
            <Logo size={30} />
            <span>Framepage</span>
          </Link>
          {/* For now in the header; these move to the account settings later. */}
          <div className="ml-auto flex flex-wrap items-center gap-3 text-sm">
            <label className="flex items-center gap-2">
              <span className="text-muted">{t('settings.language')}</span>
              <select
                className="rounded-lg border border-line bg-surface px-2 py-1"
                value={currentLanguage()}
                onChange={(e) => void i18n.changeLanguage(e.target.value as Language)}
              >
                {LANGUAGES.map((l) => (
                  <option key={l} value={l}>
                    {LANGUAGE_NAMES[l]}
                  </option>
                ))}
              </select>
            </label>
            <label className="flex items-center gap-2">
              <span className="text-muted">{t('settings.theme')}</span>
              <select
                className="rounded-lg border border-line bg-surface px-2 py-1"
                value={theme}
                onChange={(e) => setTheme(e.target.value as Theme)}
              >
                {THEMES.map((th) => (
                  <option key={th} value={th}>
                    {t(`theme.${th}`)}
                  </option>
                ))}
              </select>
            </label>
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
