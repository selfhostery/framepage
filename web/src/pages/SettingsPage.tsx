import { useState, type ChangeEvent, type ComponentType, type FormEvent } from 'react'
import { flushSync } from 'react-dom'
import { useTranslation } from 'react-i18next'
import { Link, Navigate, Outlet, useLocation, useNavigate } from 'react-router'
import { ChevronLeft, ChevronRight, HardDrive, Library, Plug, ShieldCheck, SlidersHorizontal, UserRound, type LucideProps } from 'lucide-react'
import { useShownPreferences, useUpdateMe, type LibraryType, type Account } from '../api/auth'
import { ApiError } from '../api/client'
import { Button } from '../components/ui/Button'
import { MediaServersSection } from '../components/MediaServersSection'
import { PasswordSection } from '../components/PasswordSection'
import { TokensSection } from '../components/TokensSection'
import { LibraryTypesPicker } from '../components/LibraryTypesPicker'
import { FormError } from '../components/ui/FormError'
import { TextField } from '../components/ui/TextField'
import { LANGUAGE_NAMES, LANGUAGES, currentLanguage, type Language } from '../i18n'
import { errorMessage, fieldMessage } from '../lib/errors'
import { activeNavClass } from '../lib/navStyles'
import { THEMES, type Theme } from '../lib/theme'
import { useMediaQuery } from '../lib/useMediaQuery'
import { cn } from '../lib/utils'
import { checkDisplayName } from '../lib/validation'

// Spelled out so TypeScript checks that every key exists.
const THEME_LABELS = {
  system: 'theme.system',
  light: 'theme.light',
  dark: 'theme.dark',
} as const satisfies Record<Theme, string>

const isLanguage = (v: string): v is Language => LANGUAGES.some((l) => l === v)

/** The sections of the settings, in the menu's order; each has its own address. */
const SECTIONS = [
  { path: '/settings/profile', label: 'settings.section.profile', icon: UserRound },
  { path: '/settings/preferences', label: 'settings.section.preferences', icon: SlidersHorizontal },
  { path: '/settings/library', label: 'settings.section.library', icon: Library },
  { path: '/settings/security', label: 'settings.section.security', icon: ShieldCheck },
  { path: '/settings/media', label: 'settings.section.media', icon: HardDrive },
  { path: '/settings/api', label: 'settings.section.api', icon: Plug },
] as const satisfies readonly { path: string; label: string; icon: ComponentType<LucideProps> }[]
type Section = (typeof SECTIONS)[number]

/** Under this width the settings are a list of sections first, then one section at a time. */
const PHONE = '(max-width: 767px)'

/** Set on the links of the phone's list, so "back" in a section can return to it in the history. */
interface FromList {
  fromList?: boolean
}

/**
 * /settings: the user's own settings, in sections (Profile, Preferences,
 * Library, Security, Media servers, API & MCP), each at its own address under
 * /settings. Wide: the sections' menu on the left, the chosen one on the
 * right (/settings opens Profile). Narrow: /settings is the list of sections,
 * and a section has a way back to it.
 */
export function SettingsPage() {
  const { t } = useTranslation()
  const phone = useMediaQuery(PHONE)
  const location = useLocation()
  const navigate = useNavigate()
  // "/settings/security/" is the same section as "/settings/security".
  const pathname = location.pathname.replace(/\/+$/, '')
  const active = SECTIONS.find((s) => pathname === s.path || pathname.startsWith(`${s.path}/`))

  if (!active && !phone) return <Navigate to={SECTIONS[0].path} replace />

  // A section alone on a phone; a deeper page of a section (what is not
  // matched) has its own way back.
  const alone = phone && active !== undefined
  const backLink = alone && pathname === active.path
  const fromList = (location.state as FromList | null)?.fromList === true

  // One tree for every width: the section (its Outlet) keeps its place when
  // the window crosses the breakpoint, so a token just shown or a form being
  // filled in is not lost.
  return (
    <div className="mx-auto flex max-w-5xl flex-col gap-6">
      <h1 className={alone ? 'sr-only' : 'text-3xl font-extrabold tracking-tight'}>{t('settings.title')}</h1>
      {backLink && (
        <Link
          to="/settings"
          aria-label={t('settings.backLabel')}
          onClick={(e) => {
            // Came from the list: step back in the history, so the browser's
            // "back" doesn't bring this section again afterwards.
            // A click with a modifier opens the list in a new tab or window, as any link.
            if (!fromList || e.button !== 0 || e.metaKey || e.ctrlKey || e.shiftKey || e.altKey) return
            e.preventDefault()
            void navigate(-1)
          }}
          className="-mt-2 -ml-2 inline-flex min-h-11 items-center gap-1 self-start rounded-lg px-2 text-sm font-semibold text-accent-text hover:underline"
        >
          <ChevronLeft aria-hidden="true" strokeWidth={1.75} className="size-5" />
          {t('settings.title')}
        </Link>
      )}
      <div className={phone ? 'flex flex-col' : 'grid grid-cols-[13rem_minmax(0,1fr)] items-start gap-8'}>
        {phone ? !active && <SectionList /> : <SectionMenu active={active} />}
        <div className="flex min-w-0 flex-col gap-6">
          <Outlet />
        </div>
      </div>
    </div>
  )
}

/** From 768 px: the sections on the left, the current one marked. */
function SectionMenu({ active }: { active: Section | undefined }) {
  const { t } = useTranslation()
  return (
    <nav aria-label={t('settings.sections')} className="sticky top-20">
      <ul className="flex flex-col gap-0.5">
        {SECTIONS.map((s) => {
          const current = s === active
          return (
            <li key={s.path}>
              <Link
                to={s.path}
                aria-current={current ? 'page' : undefined}
                className={cn(
                  'flex h-10 w-full items-center gap-3 rounded-lg px-3 text-sm font-semibold [@media(pointer:coarse)]:h-11',
                  current ? activeNavClass : 'text-muted hover:bg-raised hover:text-text',
                )}
              >
                <s.icon aria-hidden="true" strokeWidth={1.75} className="size-5 shrink-0" />
                <span className="min-w-0 flex-1 truncate">{t(s.label)}</span>
              </Link>
            </li>
          )
        })}
      </ul>
    </nav>
  )
}

/** The phone's first screen: every section, one tap away. */
function SectionList() {
  const { t } = useTranslation()
  return (
    <nav aria-label={t('settings.sections')}>
      <ul className="flex flex-col divide-y divide-line overflow-hidden rounded-2xl border border-line bg-surface">
        {SECTIONS.map((s) => (
          <li key={s.path}>
            <Link
              to={s.path}
              state={{ fromList: true } satisfies FromList}
              className="flex min-h-14 items-center gap-3 px-4 font-semibold hover:bg-raised focus-visible:-outline-offset-2"
            >
              <s.icon aria-hidden="true" strokeWidth={1.75} className="size-5 shrink-0 text-muted" />
              <span className="min-w-0 flex-1">{t(s.label)}</span>
              <ChevronRight aria-hidden="true" strokeWidth={1.75} className="size-5 shrink-0 text-muted" />
            </Link>
          </li>
        ))}
      </ul>
    </nav>
  )
}

/** Settings → Media servers: the user's Plex accounts. */
export function MediaSettings() {
  return <MediaServersSection />
}

/** Settings → Security: the user's own password. */
export function SecuritySettings({ account }: { account: Account }) {
  return <PasswordSection email={account.email} />
}

/** Settings → API & MCP: the access tokens for AI assistants. */
export function ApiSettings() {
  return <TokensSection />
}

function Saved({ show }: { show: boolean }) {
  const { t } = useTranslation()
  return (
    <span role="status" className="text-sm font-semibold text-status-done">
      {show ? `✓ ${t('settings.saved')}` : ''}
    </span>
  )
}

/** Settings → Profile: the e-mail and the name. */
export function ProfileSection({ account }: { account: Account }) {
  const { t } = useTranslation()
  const update = useUpdateMe(account)
  const [name, setName] = useState(account.displayName)
  const [local, setLocal] = useState<string | null>(null)
  const changed = name.trim() !== account.displayName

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
        <dd className="text-muted">{account.email}</dd>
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

/** Settings → Preferences: the language and the theme, saved in the account. */
export function PreferencesSection({ account }: { account: Account }) {
  const { t } = useTranslation()
  // The outcome of every save, also when another one started meanwhile: a
  // failure is not hidden by a later success, and "Saved" only shows when the
  // last save to finish went through.
  const [outcome, setOutcome] = useState<{ error: unknown } | 'saved' | null>(null)
  const update = useUpdateMe(account, {
    onSaved: () => setOutcome((o) => (o && o !== 'saved' ? o : 'saved')),
    onFailed: (error) => setOutcome({ error }),
  })
  const save = (patch: Parameters<typeof update.save>[0]) => {
    setOutcome(null)
    update.save(patch)
  }
  // Choices still being saved show at once; a failed save drops back to the saved value.
  const preferences = useShownPreferences(account)
  const { theme } = preferences
  // No language chosen yet: the interface follows the browser. That is its own
  // option, so choosing the browser's language saves it like any other.
  const language = preferences.locale ?? ''

  return (
    <section className="flex flex-col gap-5 rounded-2xl border border-line bg-surface p-6" aria-labelledby="settings-preferences">
      <div className="flex items-baseline justify-between gap-4">
        <h2 id="settings-preferences" className="text-lg font-bold">
          {t('settings.preferences')}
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

/**
 * Settings → Library: the types of titles the user's library holds, saved at once.
 * The last type that is on can't be turned off.
 */
export function LibrarySection({ account }: { account: Account }) {
  const { t } = useTranslation()
  const [outcome, setOutcome] = useState<{ error: unknown } | 'saved' | null>(null)
  // The latest choice shows at once, also while it is being saved; a failed
  // save drops back to what the account has.
  const [choice, setChoice] = useState<LibraryType[] | null>(null)
  const update = useUpdateMe(account, {
    onSaved: () => setOutcome((o) => (o && o !== 'saved' ? o : 'saved')),
    onFailed: (error) => {
      setOutcome({ error })
      setChoice(null)
    },
  })
  const types = choice ?? account.libraryTypes
  return (
    <section className="flex flex-col gap-5 rounded-2xl border border-line bg-surface p-6" aria-labelledby="settings-library">
      <div className="flex items-baseline justify-between gap-4">
        <div className="flex flex-col gap-1">
          <h2 id="settings-library" className="text-lg font-bold">
            {t('settings.library')}
          </h2>
          <p className="text-sm font-semibold">{t('settings.librarySubtitle')}</p>
        </div>
        <Saved show={outcome === 'saved' && !update.isPending} />
      </div>
      <p className="max-w-prose text-sm text-muted">{t('settings.libraryHint')}</p>
      <FormError>{outcome && outcome !== 'saved' ? errorMessage(t, outcome.error) : null}</FormError>
      <LibraryTypesPicker
        value={types}
        onChange={(next) => {
          setOutcome(null)
          setChoice(next)
          update.save({ libraryTypes: next })
        }}
      />
    </section>
  )
}
