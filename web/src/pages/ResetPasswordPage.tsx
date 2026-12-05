import { useState, type ChangeEvent, type FormEvent } from 'react'
import { flushSync } from 'react-dom'
import { useTranslation } from 'react-i18next'
import { Link, useLocation } from 'react-router'
import { useQueryClient } from '@tanstack/react-query'
import { useCheckPasswordReset, useResetPassword } from '../api/admin-users'
import { meKey } from '../api/auth'
import { ApiError } from '../api/client'
import { AuthLayout } from '../components/AuthLayout'
import { PasswordRules } from '../components/PasswordRules'
import { Button } from '../components/ui/Button'
import { FormError } from '../components/ui/FormError'
import { TextField } from '../components/ui/TextField'
import { errorMessage, fieldMessage } from '../lib/errors'
import { checkPassword, collect } from '../lib/validation'
import { Splash } from './Splash'

const invalid = (err: unknown) => err instanceof ApiError && err.code === 'reset_link_invalid'

/**
 * /reset-password#<token>: the link an administrator made. The user sets a new
 * password by the usual rules, is signed out everywhere and signs in again.
 * Open to everyone, signed in or not: the token is the proof.
 */
export function ResetPasswordPage() {
  const token = useLocation().hash.replace(/^#/, '')
  // Keyed by the token: another link pasted into the same tab starts afresh.
  return <ResetForm key={token} token={token} />
}

function ResetForm({ token }: { token: string }) {
  const { t } = useTranslation()
  const qc = useQueryClient()
  const check = useCheckPasswordReset(token)
  const reset = useResetPassword()
  const [form, setForm] = useState({ password: '', password2: '' })
  const [problems, setProblems] = useState<Record<string, string>>({})

  const toLogin = (
    <Link to="/login" className="font-semibold text-accent-text hover:underline">
      {t('reset.toLogin')}
    </Link>
  )

  if (reset.isSuccess) {
    return (
      <AuthLayout title={t('reset.doneTitle')}>
        <p className="text-muted">{t('reset.doneText')}</p>
        <p>{toLogin}</p>
      </AuthLayout>
    )
  }
  if (!token || invalid(check.error) || invalid(reset.error)) {
    return (
      <AuthLayout title={t('reset.invalidTitle')}>
        <p className="text-muted">{t('reset.invalidText')}</p>
        <p>{toLogin}</p>
      </AuthLayout>
    )
  }
  if (check.isPending) return <Splash />
  if (check.isError) {
    return (
      <AuthLayout title={t('reset.title')}>
        <FormError>{errorMessage(t, check.error)}</FormError>
        <Button variant="ghost" onClick={() => void check.refetch()}>
          {t('splash.retry')}
        </Button>
      </AuthLayout>
    )
  }

  const set = (k: keyof typeof form) => (e: ChangeEvent<HTMLInputElement>) => {
    setForm((f) => ({ ...f, [k]: e.target.value }))
    setProblems((p) => {
      const rest = { ...p }
      delete rest[k]
      return rest
    })
    if (!reset.isPending) reset.reset()
  }

  const submit = (e: FormEvent) => {
    e.preventDefault()
    const found = collect({
      password: checkPassword(form.password),
      password2: form.password2 !== form.password ? 'mismatch' : null,
    })
    // flushSync: the error must be in the page before focus moves to the field.
    flushSync(() => setProblems(found))
    const first = (['password', 'password2'] as const).find((f) => f in found)
    if (first) {
      const input = (e.currentTarget as HTMLFormElement).elements.namedItem(first)
      if (input instanceof HTMLInputElement) input.focus()
      return
    }
    reset.mutate(
      { token, password: form.password },
      // Every session of the account has ended, perhaps this browser's too.
      { onSuccess: () => void qc.invalidateQueries({ queryKey: meKey }) },
    )
  }

  const serverFields = reset.error instanceof ApiError && reset.error.code === 'validation_failed' ? reset.error.fields : {}
  const all: Record<string, string> = { ...serverFields, ...problems }
  const err = (field: string) => (all[field] ? fieldMessage(t, field, all[field]) : null)
  const formError = reset.error && !(reset.error instanceof ApiError && reset.error.code === 'validation_failed') ? errorMessage(t, reset.error) : null

  return (
    <AuthLayout title={t('reset.title')}>
      <p className="text-sm text-muted">{t('reset.for', { email: check.data.email })}</p>
      <form className="flex flex-col gap-4" onSubmit={submit} noValidate>
        <FormError>{formError}</FormError>
        {/* Password managers save the new password under this e-mail. */}
        <input type="email" name="username" autoComplete="username" value={check.data.email} readOnly hidden />
        <TextField
          label={t('reset.newPassword')}
          name="password"
          type="password"
          autoComplete="new-password"
          value={form.password}
          onChange={set('password')}
          error={err('password')}
          below={(id) => <PasswordRules id={id} password={form.password} />}
        />
        <TextField
          label={t('field.password2')}
          name="password2"
          type="password"
          autoComplete="new-password"
          value={form.password2}
          onChange={set('password2')}
          error={err('password2')}
        />
        <Button type="submit" disabled={reset.isPending}>
          {reset.isPending ? t('reset.submitting') : t('reset.submit')}
        </Button>
      </form>
    </AuthLayout>
  )
}
