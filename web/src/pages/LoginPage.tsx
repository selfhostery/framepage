import { useState, type FormEvent } from 'react'
import { flushSync } from 'react-dom'
import { Link, useNavigate, useSearchParams } from 'react-router'
import { useLogin } from '../api/auth'
import { useRegistrationStatus } from '../api/registration'
import { AuthLayout } from '../components/AuthLayout'
import { Button } from '../components/ui/Button'
import { FormError } from '../components/ui/FormError'
import { TextField } from '../components/ui/TextField'
import { useTranslation } from 'react-i18next'
import { errorMessage, fieldMessage } from '../lib/errors'
import { safeNext } from '../lib/redirect'

export function LoginPage() {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const [params] = useSearchParams()
  const login = useLogin()
  const registration = useRegistrationStatus()
  const [email, setEmail] = useState('')
  const [password, setPassword] = useState('')
  const [problems, setProblems] = useState<Record<string, string>>({})

  const submit = (e: FormEvent) => {
    e.preventDefault()
    const found: Record<string, string> = {}
    if (!email.trim()) found.email = 'required'
    if (!password) found.password = 'required'
    // flushSync: the error must be in the page before focus moves to the field.
    flushSync(() => setProblems(found))
    const first = (['email', 'password'] as const).find((f) => f in found)
    if (first) {
      // Move focus to the first wrong field, so screen readers announce its error.
      const input = (e.currentTarget as HTMLFormElement).elements.namedItem(first)
      if (input instanceof HTMLInputElement) input.focus()
      return
    }
    login.mutate({ email, password }, { onSuccess: () => navigate(safeNext(params.get('next')), { replace: true }) })
  }

  const err = (field: string) => (problems[field] ? fieldMessage(t, field, problems[field]) : null)

  return (
    <AuthLayout title={t('login.title')}>
      <form className="flex flex-col gap-4" onSubmit={submit} noValidate>
        <FormError>{login.error ? errorMessage(t, login.error) : null}</FormError>
        {/* autoComplete="username": password managers fill the e-mail here */}
        <TextField
          label={t('field.email')}
          name="email"
          type="email"
          autoComplete="username"
          autoCapitalize="none"
          spellCheck={false}
          value={email}
          onChange={(e) => setEmail(e.target.value)}
          error={err('email')}
        />
        <TextField
          label={t('field.password')}
          name="password"
          type="password"
          autoComplete="current-password"
          value={password}
          onChange={(e) => setPassword(e.target.value)}
          error={err('password')}
        />
        <Button type="submit" disabled={login.isPending}>
          {login.isPending ? t('login.submitting') : t('login.submit')}
        </Button>
      </form>
      {registration.data?.open && (
        <p className="text-sm text-muted">
          {t('login.noAccount')}{' '}
          <Link to="/register" className="font-semibold text-accent-text hover:underline">
            {t('login.toRegister')}
          </Link>
        </p>
      )}
    </AuthLayout>
  )
}
