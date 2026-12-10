import { useState, type ChangeEvent, type FormEvent } from 'react'
import { flushSync } from 'react-dom'
import { useTranslation } from 'react-i18next'
import { useChangePassword } from '../api/auth'
import { ApiError } from '../api/client'
import { PasswordRules } from './PasswordRules'
import { Button } from './ui/Button'
import { FormError } from './ui/FormError'
import { TextField } from './ui/TextField'
import { errorMessage, fieldMessage } from '../lib/errors'
import { checkPassword, collect } from '../lib/validation'

const FIELDS = ['currentPassword', 'newPassword', 'password2'] as const
type Field = (typeof FIELDS)[number]
const EMPTY: Record<Field, string> = { currentPassword: '', newPassword: '', password2: '' }

/**
 * Settings → Security: the user changes their own password with the current
 * one. This browser stays signed in; the account's other sessions end.
 */
export function PasswordSection({ email }: { email: string }) {
  const { t } = useTranslation()
  const change = useChangePassword()
  const [form, setForm] = useState(EMPTY)
  const [problems, setProblems] = useState<Record<string, string>>({})

  const set = (k: Field) => (e: ChangeEvent<HTMLInputElement>) => {
    setForm((f) => ({ ...f, [k]: e.target.value }))
    setProblems((p) => {
      const rest = { ...p }
      delete rest[k]
      return rest
    })
    if (!change.isPending) change.reset()
  }

  const focus = (form: HTMLFormElement, field: string) => {
    const input = form.elements.namedItem(field)
    if (input instanceof HTMLInputElement) input.focus()
  }

  const submit = (e: FormEvent<HTMLFormElement>) => {
    e.preventDefault()
    const el = e.currentTarget
    const found = collect({
      currentPassword: form.currentPassword === '' ? 'required' : null,
      newPassword: checkPassword(form.newPassword),
      password2: form.password2 !== form.newPassword ? 'mismatch' : null,
    })
    // flushSync: the error must be in the page before focus moves to the field.
    flushSync(() => setProblems(found))
    const first = FIELDS.find((f) => f in found)
    if (first) {
      focus(el, first)
      return
    }
    change.mutate(
      { currentPassword: form.currentPassword, newPassword: form.newPassword },
      {
        onSuccess: () => setForm(EMPTY),
        onError: (err) => {
          // Let the user correct the field the server refused. Kept with the
          // form's own problems, so typing in a field clears its complaint;
          // flushSync: the text is in the page before focus moves there.
          if (err instanceof ApiError && err.code === 'validation_failed') {
            flushSync(() => setProblems(err.fields))
            const field = FIELDS.find((f) => f in err.fields)
            if (field) focus(el, field)
          }
        },
      },
    )
  }

  const err = (field: Field) => {
    const problem = problems[field]
    if (!problem) return null
    // The new password follows the same rules (and texts) as every password.
    return fieldMessage(t, field === 'newPassword' ? 'password' : field, problem)
  }
  const formError =
    change.error && !(change.error instanceof ApiError && change.error.code === 'validation_failed') ? errorMessage(t, change.error) : null

  return (
    <section className="flex flex-col gap-4 rounded-2xl border border-line bg-surface p-6" aria-labelledby="settings-password">
      <div className="flex flex-col gap-1.5">
        <h2 id="settings-password" className="text-lg font-bold">
          {t('password.changeTitle')}
        </h2>
        <p className="text-sm text-muted">{t('password.changeAbout')}</p>
      </div>
      <form className="flex max-w-md flex-col gap-4" onSubmit={submit} noValidate>
        <FormError>{formError}</FormError>
        {/* Password managers save the new password under this e-mail. */}
        <input type="email" name="username" autoComplete="username" value={email} readOnly hidden />
        <TextField
          label={t('password.current')}
          name="currentPassword"
          type="password"
          autoComplete="current-password"
          value={form.currentPassword}
          onChange={set('currentPassword')}
          readOnly={change.isPending}
          error={err('currentPassword')}
        />
        <TextField
          label={t('password.new')}
          name="newPassword"
          type="password"
          autoComplete="new-password"
          value={form.newPassword}
          onChange={set('newPassword')}
          readOnly={change.isPending}
          error={err('newPassword')}
          below={(id) => <PasswordRules id={id} password={form.newPassword} />}
        />
        <TextField
          label={t('field.password2')}
          name="password2"
          type="password"
          autoComplete="new-password"
          value={form.password2}
          onChange={set('password2')}
          readOnly={change.isPending}
          error={err('password2')}
        />
        <div className="flex flex-wrap items-center gap-x-4 gap-y-2">
          <Button type="submit" disabled={change.isPending}>
            {change.isPending ? t('password.changing') : t('password.change')}
          </Button>
          <span role="status" className="text-sm font-semibold text-status-done">
            {change.isSuccess ? `✓ ${t('password.changed')}` : ''}
          </span>
        </div>
      </form>
    </section>
  )
}
