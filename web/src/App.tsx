import { useTranslation } from 'react-i18next'
import { useHealth } from './api/health'
import { Logo } from './components/Logo'
import { LANGUAGE_NAMES, LANGUAGES, currentLanguage, type Language } from './i18n'
import { THEMES, useTheme, type Theme } from './lib/theme'

// Start screen: proves the whole chain works (browser → /api → database).
// Real screens replace it as features land.
export function App() {
  const { t, i18n } = useTranslation()
  const [theme, setTheme] = useTheme()
  const health = useHealth()
  const state = health.isPending ? 'pending' : health.isSuccess ? 'ok' : 'down'

  return (
    <div className="min-h-dvh">
      <header className="border-b border-line">
        <div className="mx-auto flex max-w-6xl flex-wrap items-center gap-x-4 gap-y-2 px-4 py-3">
          <div className="flex items-center gap-2.5">
            <Logo size={30} />
            <span className="text-lg font-extrabold tracking-tight">Framepage</span>
          </div>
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
        <p className="max-w-prose">{t('app.intro')}</p>
        <p data-testid="server-status" data-state={state} className="flex items-center gap-2 text-sm font-semibold">
          <span
            aria-hidden="true"
            className={`inline-block size-2.5 rounded-full ${state === 'ok' ? 'bg-status-done' : state === 'down' ? 'bg-status-drop' : 'bg-muted'}`}
          />
          {state === 'pending' && t('health.checking')}
          {state === 'ok' && (
            <>
              {t('health.ok')} <span className="font-normal text-muted">· {t('health.version', { version: health.data?.version ?? '' })}</span>
            </>
          )}
          {state === 'down' && t('health.down')}
        </p>
      </main>
    </div>
  )
}
