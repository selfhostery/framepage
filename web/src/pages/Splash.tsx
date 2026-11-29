import { Logo } from '../components/Logo'
import { Button } from '../components/ui/Button'
import { useTranslation } from 'react-i18next'

/** Full-screen state while the app finds out who you are, or when the server is down. */
export function Splash({ error, onRetry }: { error?: boolean; onRetry?: () => void }) {
  const { t } = useTranslation()
  return (
    <div className="flex min-h-dvh flex-col items-center justify-center gap-4 px-4 text-center" aria-busy={!error}>
      <Logo size={56} />
      {error ? (
        <>
          <h1 className="text-xl font-bold">{t('splash.errorTitle')}</h1>
          <p className="max-w-sm text-muted">{t('error.network')}</p>
          <Button onClick={onRetry}>{t('splash.retry')}</Button>
        </>
      ) : (
        <span className="sr-only">{t('common.loading')}</span>
      )}
    </div>
  )
}
