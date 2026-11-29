import { useTranslation } from 'react-i18next'
import { useHealth } from '../api/health'
import { Logo } from '../components/Logo'

// Start page: proves the whole chain works (browser → /api → database).
// Real screens replace it as features land.
export function HomePage() {
  const { t } = useTranslation()
  const health = useHealth()
  const state = health.isPending ? 'pending' : health.isSuccess ? 'ok' : 'down'

  return (
    <div className="flex flex-col gap-4">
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
    </div>
  )
}
