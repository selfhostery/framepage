import { useNavigate } from 'react-router'
import { useSetup } from '../api/auth'
import { AccountForm } from '../components/AccountForm'
import { AuthLayout } from '../components/AuthLayout'
import { useTranslation } from 'react-i18next'

/** First run: create the administrator. Shown only while the server has no accounts. */
export function SetupPage() {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const setup = useSetup()

  return (
    <AuthLayout title={t('setup.title')}>
      <p className="text-muted">{t('setup.intro')}</p>
      <AccountForm
        submitLabel={t('setup.submit')}
        submittingLabel={t('setup.submitting')}
        pending={setup.isPending}
        error={setup.error}
        onSubmit={(input) => setup.mutate(input, { onSuccess: () => navigate('/', { replace: true }) })}
      />
    </AuthLayout>
  )
}
