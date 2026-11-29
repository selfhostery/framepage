import { useState, type FormEvent } from 'react'
import { useTranslation } from 'react-i18next'
import { ApiError } from '../api/client'
import { useSecurity, useSetSecurity } from '../api/security'
import { errorMessage, fieldMessage } from '../lib/errors'
import { Button } from './ui/Button'
import { FormError } from './ui/FormError'
import { TextField } from './ui/TextField'

/**
 * Administrator: how many failed sign-in attempts lock an e-mail. Saved only
 * by the button, never while typing.
 */
export function SecuritySection() {
  const { t } = useTranslation()
  const info = useSecurity()
  const save = useSetSecurity()
  // null = untouched: show the saved value
  const [draft, setDraft] = useState<string | null>(null)
  const [localProblem, setLocalProblem] = useState<string | null>(null)

  const shown = draft ?? (info.data ? String(info.data.maxLoginAttempts) : '')
  // The hint names real numbers: what is typed (when it is a valid limit), else the saved one.
  const typed = Number(shown)
  const limit = Number.isInteger(typed) && typed >= 3 && typed <= 20 ? typed : (info.data?.maxLoginAttempts ?? 5)
  const serverProblem = save.error instanceof ApiError && save.error.code === 'validation_failed' ? save.error.fields.maxLoginAttempts : null
  const problem = localProblem ?? serverProblem
  const formError = save.error && !serverProblem ? errorMessage(t, save.error) : null

  const onSubmit = (e: FormEvent) => {
    e.preventDefault()
    const n = shown.trim() === '' ? NaN : Number(shown)
    if (Number.isNaN(n)) {
      setLocalProblem('required')
      return
    }
    setLocalProblem(null)
    save.mutate({ maxLoginAttempts: n }, { onSuccess: () => setDraft(null) })
  }

  return (
    <section className="flex flex-col gap-4 rounded-2xl border border-line bg-surface p-6" aria-labelledby="server-security">
      <h2 id="server-security" className="text-lg font-bold">
        {t('security.title')}
      </h2>
      {info.isError && !info.data && (
        // Unknown is not "the default": say the server didn't answer and offer to retry.
        <div className="flex flex-wrap items-center gap-3">
          <p role="alert" className="text-sm font-semibold text-status-drop">
            {errorMessage(t, info.error)}
          </p>
          <Button variant="ghost" className="px-3 py-1.5" onClick={() => void info.refetch()}>
            {t('splash.retry')}
          </Button>
        </div>
      )}
      {info.isPending || (info.isError && !info.data) ? null : (
        <form className="flex flex-col gap-3" onSubmit={onSubmit} noValidate>
          <FormError>{formError}</FormError>
          <TextField
            label={t('security.attempts')}
            type="number"
            inputMode="numeric"
            min={3}
            max={20}
            step={1}
            className="max-w-xs"
            value={shown}
            onChange={(e) => {
              setDraft(e.target.value)
              setLocalProblem(null)
              save.reset()
            }}
            disabled={save.isPending}
            error={problem ? fieldMessage(t, 'maxLoginAttempts', problem) : null}
            hint={t('security.hint', { n: limit, ip: limit * 4 })}
          />
          <div className="flex items-center gap-3">
            <Button type="submit" disabled={save.isPending}>
              {t('security.save')}
            </Button>
            {save.isSuccess && (
              <p role="status" className="text-sm font-semibold text-status-done">
                ✓ {t('settings.saved')}
              </p>
            )}
          </div>
        </form>
      )}
    </section>
  )
}
