import { useHealth } from './api/health'
import { Logo } from './components/Logo'
import { LOCALE_NAMES, LOCALES, useI18n, type Locale } from './i18n/i18n'
import { THEMES, useTheme } from './theme/theme'

// Skeleton screen: proves the whole chain works (UI → /api → database).
// Replaced by real screens as features land.
export function App() {
  const { t, locale, setLocale } = useI18n()
  const { theme, setTheme } = useTheme()
  const health = useHealth()

  return (
    <div className="min-h-dvh">
      <header className="border-b border-line">
        <div className="mx-auto flex max-w-6xl flex-wrap items-center gap-4 px-4 py-3">
          <div className="flex items-center gap-2.5">
            <Logo size={30} />
            <span className="text-lg font-extrabold tracking-tight">Framepage</span>
          </div>
          <div className="ml-auto flex flex-wrap items-center gap-3 text-sm">
            <label className="flex items-center gap-2">
              <span className="text-muted">{t('settings.language')}</span>
              <select
                data-testid="locale-select"
                className="rounded-lg border border-line bg-surface px-2 py-1"
                value={locale}
                onChange={(e) => setLocale(e.target.value as Locale)}
              >
                {(Object.keys(LOCALES) as Locale[]).map((l) => (
                  <option key={l} value={l}>
                    {LOCALE_NAMES[l]}
                  </option>
                ))}
              </select>
            </label>
            <label className="flex items-center gap-2">
              <span className="text-muted">{t('settings.theme')}</span>
              <select
                data-testid="theme-select"
                className="rounded-lg border border-line bg-surface px-2 py-1"
                value={theme}
                onChange={(e) => setTheme(e.target.value as (typeof THEMES)[number])}
              >
                {THEMES.map((th) => (
                  <option key={th} value={th}>
                    {t(`theme.${th}`)}
                  </option>
                ))}
              </select>
            </label>
          </div>
        </div>
      </header>

      <main className="mx-auto flex max-w-6xl flex-col gap-4 px-4 py-10">
        <div className="flex items-center gap-4">
          <Logo size={64} />
          <div>
            <h1 className="text-4xl font-extrabold tracking-tight">Framepage</h1>
            <p className="text-muted">{t('app.tagline')}</p>
          </div>
        </div>
        <p className="max-w-prose">{t('app.skeleton')}</p>
        <p data-testid="server-status" data-state={health.isPending ? 'pending' : health.isSuccess ? 'ok' : 'down'} className="flex items-center gap-2 text-sm font-semibold">
          <span
            aria-hidden="true"
            className={`inline-block size-2.5 rounded-full ${health.isSuccess ? 'bg-status-done' : health.isError ? 'bg-status-drop' : 'bg-muted'}`}
          />
          {health.isPending && t('health.checking')}
          {health.isSuccess && (
            <>
              {t('health.ok')} <span className="font-normal text-muted">· {t('health.version', { version: health.data.version })}</span>
            </>
          )}
          {health.isError && t('health.down')}
        </p>
      </main>
    </div>
  )
}
