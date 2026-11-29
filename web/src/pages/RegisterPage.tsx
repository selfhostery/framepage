import { useTranslation } from 'react-i18next'
import { Link, useNavigate } from 'react-router'
import { useRegister, useRegistrationStatus } from '../api/registration'
import { AccountForm } from '../components/AccountForm'
import { AuthLayout } from '../components/AuthLayout'
import { Splash } from './Splash'

/** Sign-up. Works only while the administrator keeps registration open. */
export function RegisterPage() {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const status = useRegistrationStatus()
  const register = useRegister()

  if (status.isPending) return <Splash />
  // Unknown is not "closed": say the server didn't answer and offer to retry.
  if (status.isError && !register.isSuccess) return <Splash error onRetry={() => void status.refetch()} />

  const toLogin = (
    <p className="text-sm text-muted">
      {t('register.haveAccount')}{' '}
      <Link to="/login" className="font-semibold text-accent-text hover:underline">
        {t('register.toLogin')}
      </Link>
    </p>
  )

  if (!status.data?.open && !register.isSuccess) {
    return (
      <AuthLayout title={t('register.closedTitle')}>
        <p className="text-muted">{t('register.closedText')}</p>
        {toLogin}
      </AuthLayout>
    )
  }

  return (
    <AuthLayout title={t('register.title')}>
      <AccountForm
        submitLabel={t('register.submit')}
        submittingLabel={t('register.submitting')}
        pending={register.isPending}
        error={register.error}
        onSubmit={(input) => register.mutate(input, { onSuccess: () => navigate('/', { replace: true }) })}
      />
      {toLogin}
    </AuthLayout>
  )
}
