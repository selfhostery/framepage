import { useState, type ChangeEvent, type FormEvent } from 'react'
import { flushSync } from 'react-dom'
import { useTranslation } from 'react-i18next'
import { useShownPreferences, useUpdateMe, type User } from '../api/auth'
import { ApiError } from '../api/client'
import { Button } from '../components/ui/Button'
import { AdminLinksSection } from '../components/AdminLinksSection'
import { MediaServersSection } from '../components/MediaServersSection'
import { TokensSection } from '../components/TokensSection'
import { FormError } from '../components/ui/FormError'
import { TextField } from '../components/ui/TextField'
import { LANGUAGE_NAMES, LANGUAGES, currentLanguage, type Language } from '../i18n'
import { errorMessage, fieldMessage } from '../lib/errors'
import { THEMES, type Theme } from '../lib/theme'
import { checkDisplayName } from '../lib/validation'

// Spelled out so TypeScript checks that every key exists.
const THEME_LABELS = {
  system: 'theme.system',
  light: 'theme.light',
  dark: 'theme.dark',
} as const satisfies Record<Theme, string>

const isLanguage = (v: string): v is Language => LANGUAGES.some((l) => l === v)

/** Personal settings, saved in the account: the name, the language and the theme. */
export function SettingsPage({ user }: { user: User }) {
  const { t } = useTranslation()
  return (
    <div className="mx-auto flex max-w-3xl flex-col gap-6">
      <h1 className="text-3xl font-extrabold tracking-tight">{t('settings.title')}</h1>
      <ProfileSection user={user} />
      <InterfaceSection user={user} />
      <MediaServersSection />
      <AdminLinksSection />
      <TokensSection />
    </div>
  )
}

function Saved({ show }: { show: boolean }) {
  const { t } = useTranslation()
  return (
    <span role="status" className="text-sm font-semibold text-status-done">
      {show ? `✓ ${t('settings.saved')}` : ''}
    </span>
  )
}

function ProfileSection({ user }: { user: User }) {
  const { t } = useTranslation()
  const update = useUpdateMe(user)
  const [name, setName] = useState(user.displayName)
  const [local, setLocal] = useState<string | null>(null)
  const changed = name.trim() !== user.displayName

  const serverProblem =
    update.error instanceof ApiError && update.error.code === 'validation_failed' ? (update.error.fields.displayName ?? null) : null
  const problem = local ?? serverProblem
  const formError = update.error && !serverProblem ? errorMessage(t, update.error) : null

  const onChange = (e: ChangeEvent<HTMLInputElement>) => {
    setName(e.target.value)
    setLocal(null)
    // Clear a finished save's complaint (it is about the old text); never
    // detach a save that is still running.
    if (!update.isPending) update.reset()
  }

  const submit = (e: FormEvent) => {
    e.preventDefault()
    const found = checkDisplayName(name)
    // flushSync: the error text and aria-describedby must be in the page
    // before focus moves to the field, so screen readers read the error.
    flushSync(() => setLocal(found))
    if (found) {
      const input = (e.currentTarget as HTMLFormElement).elements.namedItem('displayName')
      if (input instanceof HTMLInputElement) input.focus()
      return
    }
    const submitted = name.trim()
    update.save(
      { displayName: submitted },
      // Keep what was typed meanwhile; only the submitted text takes the saved form.
      { onSuccess: (u) => setName((draft) => (draft.trim() === submitted ? u.displayName : draft)) },
    )
  }

  return (
    <section className="flex flex-col gap-4 rounded-2xl border border-line bg-surface p-6" aria-labelledby="settings-profile">
      <div className="flex items-baseline justify-between gap-4">
        <h2 id="settings-profile" className="text-lg font-bold">
          {t('settings.profile')}
        </h2>
        <Saved show={update.isSuccess && !changed} />
      </div>
      <dl className="flex flex-col gap-1">
        <dt className="text-sm font-semibold">{t('field.email')}</dt>
        <dd className="text-muted">{user.email}</dd>
      </dl>
      <form className="flex flex-col gap-3" onSubmit={submit} noValidate>
        <FormError>{formError}</FormError>
        <TextField
          label={t('settings.name')}
          name="displayName"
          autoComplete="name"
          className="max-w-md"
          hint={t('settings.nameHint')}
          value={name}
          onChange={onChange}
          error={problem ? fieldMessage(t, 'displayName', problem) : null}
        />
        <div>
          <Button type="submit" disabled={!changed || update.isPending}>
            {update.isPending ? t('settings.saving') : t('settings.save')}
          </Button>
        </div>
      </form>
    </section>
  )
}

function InterfaceSection({ user }: { user: User }) {
  const { t } = useTranslation()
  // The outcome of every save, also when another one started meanwhile: a
  // failure is not hidden by a later success, and "Saved" only shows when the
  // last save to finish went through.
  const [outcome, setOutcome] = useState<{ error: unknown } | 'saved' | null>(null)
  const update = useUpdateMe(user, {
    onSaved: () => setOutcome((o) => (o && o !== 'saved' ? o : 'saved')),
    onFailed: (error) => setOutcome({ error }),
  })
  const save = (patch: Parameters<typeof update.save>[0]) => {
    setOutcome(null)
    update.save(patch)
  }
  // Choices still being saved show at once; a failed save drops back to the saved value.
  const preferences = useShownPreferences(user)
  const { theme } = preferences
  // No language chosen yet: the interface follows the browser. That is its own
  // option, so choosing the browser's language saves it like any other.
  const language = preferences.locale ?? ''

  return (
    <section className="flex flex-col gap-5 rounded-2xl border border-line bg-surface p-6" aria-labelledby="settings-interface">
      <div className="flex items-baseline justify-between gap-4">
        <h2 id="settings-interface" className="text-lg font-bold">
          {t('settings.interface')}
        </h2>
        <Saved show={outcome === 'saved' && !update.isPending} />
      </div>
      <FormError>{outcome && outcome !== 'saved' ? errorMessage(t, outcome.error) : null}</FormError>

      <div className="flex flex-col gap-1.5">
        <label htmlFor="settings-language" className="text-sm font-semibold">
          {t('settings.language')}
        </label>
        <select
          id="settings-language"
          className="max-w-xs rounded-xl border border-line bg-bg px-3 py-2.5"
          value={language}
          onChange={(e) => {
            if (isLanguage(e.target.value)) save({ locale: e.target.value })
          }}
        >
          {language === '' && (
            <option value="" disabled>
              {t('settings.languageBrowser', { name: LANGUAGE_NAMES[currentLanguage()] })}
            </option>
          )}
          {LANGUAGES.map((l) => (
            <option key={l} value={l}>
              {LANGUAGE_NAMES[l]}
            </option>
          ))}
        </select>
        <p className="text-xs text-muted">{t('settings.syncHint')}</p>
      </div>

      <fieldset className="flex flex-col gap-1.5">
        <legend className="mb-1.5 text-sm font-semibold">{t('settings.theme')}</legend>
        <div className="inline-flex w-fit gap-1 rounded-xl border border-line bg-bg p-1">
          {THEMES.map((th) => (
            <label
              key={th}
              className={`cursor-pointer rounded-lg px-3.5 py-1.5 text-sm font-semibold has-focus-visible:outline-2 has-focus-visible:outline-offset-2 has-focus-visible:outline-focus ${
                theme === th ? 'bg-text text-bg' : 'text-muted hover:text-text'
              }`}
            >
              <input
                type="radio"
                name="theme"
                value={th}
                className="sr-only"
                checked={theme === th}
                onChange={() => save({ theme: th })}
              />
              {t(THEME_LABELS[th])}
            </label>
          ))}
        </div>
      </fieldset>
    </section>
  )
}
