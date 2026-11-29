import { useState, type ChangeEvent, type FormEvent } from 'react'
import { flushSync } from 'react-dom'
import { ApiError } from '../api/client'
import type { Credentials } from '../api/auth'
import { useTranslation } from 'react-i18next'
import { errorMessage, fieldMessage } from '../lib/errors'
import { checkEmail, checkPassword, collect } from '../lib/validation'
import { PasswordRules } from './PasswordRules'
import { Button } from './ui/Button'
import { FormError } from './ui/FormError'
import { TextField } from './ui/TextField'

interface Props {
  submitLabel: string
  submittingLabel: string
  pending: boolean
  error: unknown
  onSubmit: (input: Credentials) => void
}

/**
 * E-mail, password (with live rules) and repeat — used by first-run setup and
 * sign-up. Checks fields locally first; field problems from the server (e.g.
 * an e-mail that is taken) are shown next to the field.
 */
export function AccountForm({ submitLabel, submittingLabel, pending, error, onSubmit }: Props) {
  const { t } = useTranslation()
  const [form, setForm] = useState({ email: '', password: '', password2: '' })
  const [local, setLocal] = useState<Record<string, string>>({})
  const [touchedSinceError, setTouched] = useState<Set<string>>(new Set())

  const serverFields = error instanceof ApiError && error.code === 'validation_failed' ? error.fields : {}
  const problems: Record<string, string> = { ...serverFields, ...local }
  for (const f of touchedSinceError) if (!(f in local)) delete problems[f]

  const set = (k: keyof typeof form) => (e: ChangeEvent<HTMLInputElement>) => {
    setForm((f) => ({ ...f, [k]: e.target.value }))
    setLocal((p) => {
      const rest = { ...p }
      delete rest[k]
      return rest
    })
    setTouched((s) => new Set(s).add(k))
  }

  const submit = (e: FormEvent) => {
    e.preventDefault()
    const found = collect({
      email: checkEmail(form.email),
      password: checkPassword(form.password),
      password2: form.password2 !== form.password ? 'mismatch' : null,
    })
    // flushSync: the error text and aria-describedby must be in the page
    // before focus moves to the field, so screen readers read the error.
    flushSync(() => {
      setLocal(found)
      setTouched(new Set())
    })
    const first = (['email', 'password', 'password2'] as const).find((f) => f in found)
    if (first) {
      // Move focus to the first wrong field, so screen readers announce its error.
      const input = (e.currentTarget as HTMLFormElement).elements.namedItem(first)
      if (input instanceof HTMLInputElement) input.focus()
      return
    }
    onSubmit({ email: form.email.trim(), password: form.password })
  }

  const err = (field: string) => (problems[field] ? fieldMessage(t, field, problems[field]) : null)
  const formError = error && !(error instanceof ApiError && error.code === 'validation_failed') ? errorMessage(t, error) : null

  return (
    <form className="flex flex-col gap-4" onSubmit={submit} noValidate>
      <FormError>{formError}</FormError>
      <TextField
        label={t('field.email')}
        name="email"
        type="email"
        inputMode="email"
        autoComplete="email"
        autoCapitalize="none"
        spellCheck={false}
        hint={t('hint.email')}
        value={form.email}
        onChange={set('email')}
        error={err('email')}
      />
      <TextField
        label={t('field.password')}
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
      <Button type="submit" disabled={pending}>
        {pending ? submittingLabel : submitLabel}
      </Button>
    </form>
  )
}
