import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { useShownPreferences, useUpdateMe, type LibraryType, type User } from '../api/auth'
import { AuthLayout } from '../components/AuthLayout'
import { PreferencesSync } from '../components/PreferencesSync'
import { LibraryTypesPicker } from '../components/LibraryTypesPicker'
import { Button } from '../components/ui/Button'
import { FormError } from '../components/ui/FormError'
import { errorMessage } from '../lib/errors'

/**
 * "What will your library hold?": asked once, before anything else, of an
 * account that hasn't answered it (after sign-up; the first administrator and
 * other accounts made without signing up, at their first sign-in). Movies and
 * TV Series are on to begin with. Continue saves the choice; the app then
 * opens where the user was going.
 */
export function LibraryStepPage({ user }: { user: User }) {
  const { t } = useTranslation()
  const [types, setTypes] = useState<LibraryType[]>(user.libraryTypes)
  const update = useUpdateMe(user)
  // Asked before the app's shell: the account's language and theme apply here already.
  const preferences = useShownPreferences(user)
  return (
    <AuthLayout title={t('libraryTypes.title')}>
      <PreferencesSync preferences={preferences} />
      <form
        className="flex flex-col gap-4"
        onSubmit={(e) => {
          e.preventDefault()
          update.save({ libraryTypes: types })
        }}
      >
        <FormError>{update.error ? errorMessage(t, update.error) : null}</FormError>
        <LibraryTypesPicker value={types} onChange={setTypes} disabled={update.isPending} />
        <p className="text-sm text-muted">{t('libraryTypes.later')}</p>
        <Button type="submit" disabled={update.isPending} className="self-start">
          {update.isPending ? t('libraryTypes.saving') : t('libraryTypes.continue')}
        </Button>
      </form>
    </AuthLayout>
  )
}
