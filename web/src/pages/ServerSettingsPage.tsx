import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { useRegistrationStatus, useSetRegistration } from '../api/registration'
import { SecuritySection } from '../components/SecuritySection'
import { MDBListKeySection } from '../components/MDBListKeySection'
import { TMDBKeySection } from '../components/TMDBKeySection'
import { Button } from '../components/ui/Button'
import { FormError } from '../components/ui/FormError'
import { errorMessage } from '../lib/errors'

/** Administrator only: server-wide settings: who may register, sign-in protection. */
export function ServerSettingsPage() {
  const { t } = useTranslation()
  const status = useRegistrationStatus()
  const setReg = useSetRegistration()
  const [copied, setCopied] = useState(false)
  const open = status.data?.open ?? false
  const link = `${window.location.origin}/register`

  const copy = async () => {
    try {
      await navigator.clipboard.writeText(link)
      setCopied(true)
      window.setTimeout(() => setCopied(false), 2000)
    } catch {
      // Clipboard unavailable: say nothing was copied; the link is selectable text anyway.
    }
  }
  // Until the server has answered, the state is unknown, not "closed".
  const known = status.data !== undefined

  return (
    <div className="mx-auto flex max-w-3xl flex-col gap-6">
      <h1 className="text-3xl font-extrabold tracking-tight">{t('server.title')}</h1>

      <section className="flex flex-col gap-4 rounded-2xl border border-line bg-surface p-6" aria-labelledby="server-registration">
        <h2 id="server-registration" className="text-lg font-bold">
          {t('server.registration')}
        </h2>
        <FormError>{setReg.error ? errorMessage(t, setReg.error) : null}</FormError>
        {status.isError && !known && (
          <div className="flex flex-wrap items-center gap-3">
            <p role="alert" className="text-sm font-semibold text-status-drop">
              {errorMessage(t, status.error)}
            </p>
            <Button variant="ghost" className="px-3 py-1.5" onClick={() => void status.refetch()}>
              {t('splash.retry')}
            </Button>
          </div>
        )}
        <div className="flex items-center gap-3">
          <button
            type="button"
            role="switch"
            aria-checked={open}
            aria-labelledby="server-registration"
            disabled={!known || setReg.isPending}
            onClick={() => setReg.mutate(!open)}
            className={`relative h-[26px] w-[46px] shrink-0 rounded-full transition-colors disabled:opacity-60 ${open ? 'bg-status-done' : 'bg-line'}`}
          >
            <span
              aria-hidden="true"
              className={`absolute top-[3px] size-5 rounded-full bg-white shadow transition-[left] ${open ? 'left-[23px]' : 'left-[3px]'}`}
            />
          </button>
          {known && (
            <span className="font-bold">{open ? t('server.registrationOpen') : t('server.registrationClosed')}</span>
          )}
        </div>
        {known && <p className="text-sm text-muted">{open ? t('server.registrationOpenHint') : t('server.registrationClosedHint')}</p>}
        {open && (
          <div className="flex flex-wrap items-center gap-2 rounded-xl border border-line bg-bg px-3 py-2">
            <code className="min-w-0 flex-1 overflow-x-auto font-mono text-sm">
              {link}
            </code>
            <Button variant="ghost" className="px-3 py-1.5" onClick={copy}>
              {copied ? t('server.copied') : t('server.copy')}
            </Button>
          </div>
        )}
      </section>

      <SecuritySection />

      <TMDBKeySection />

      <MDBListKeySection />
    </div>
  )
}
