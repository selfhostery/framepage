import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { useShownPreferences, useUpdateMe, type TrackedType, type Account } from '../api/auth'
import { AuthLayout } from '../components/AuthLayout'
import { PreferencesSync } from '../components/PreferencesSync'
import { TrackedTypesPicker } from '../components/TrackedTypesPicker'
import { Button } from '../components/ui/Button'
import { FormError } from '../components/ui/FormError'
import { errorMessage } from '../lib/errors'

/**
 * "What do you want to track?": asked once, before anything else, of an
 * account that hasn't answered it (after sign-up; the first administrator and
 * other accounts made without signing up, at their first sign-in). Movies and
 * TV Series are on to begin with. Continue saves the choice; the app then
 * opens where the user was going.
 */
export function TrackingStepPage({ account }: { account: Account }) {
  const { t } = useTranslation()
  const [types, setTypes] = useState<TrackedType[]>(account.trackedTypes)
  const update = useUpdateMe(account)
  // Asked before the app's shell: the account's language and theme apply here already.
  const preferences = useShownPreferences(account)
  return (
    <AuthLayout title={t('tracking.title')}>
      <PreferencesSync preferences={preferences} />
      <form
        className="flex flex-col gap-4"
        onSubmit={(e) => {
          e.preventDefault()
          update.save({ trackedTypes: types })
        }}
      >
        <FormError>{update.error ? errorMessage(t, update.error) : null}</FormError>
        <TrackedTypesPicker value={types} onChange={setTypes} disabled={update.isPending} />
        <p className="text-sm text-muted">{t('tracking.later')}</p>
        <Button type="submit" disabled={update.isPending} className="self-start">
          {update.isPending ? t('tracking.saving') : t('tracking.continue')}
        </Button>
      </form>
    </AuthLayout>
  )
}
