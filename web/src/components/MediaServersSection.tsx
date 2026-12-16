import { useEffect, useEffectEvent, useRef, useState, type ReactNode } from 'react'
import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'
import { CircleSlash, LoaderCircle, Lock, RefreshCw, Server, Sparkles, TriangleAlert } from 'lucide-react'
import { ApiError } from '../api/client'
import {
  useBell,
  useCheckPlexSignIn,
  useChoosePlexProfile,
  useDisconnectMediaServerAccount,
  useMedia,
  useRefreshMediaServerAccount,
  useStartPlexSignIn,
  useSyncMedia,
  type FirstRead,
  type MediaServerAccount,
  type MediaServer,
  type PlexProfile,
  type PlexSignIn,
} from '../api/media'
import { copyText } from '../lib/copy'
import { errorMessage } from '../lib/errors'
import { useReturnFocusOnUnmount } from '../lib/focusReturn'
import { useToast } from '../lib/toast'
import { useLocale } from '../lib/useLocale'
import { ConfirmDialog } from './ConfirmDialog'
import { PlexLogo } from './PlexLogo'
import { Button } from './ui/Button'
import { SOFT_TINT } from '../lib/buttonTint'
import { FormError } from './ui/FormError'
import { TextField } from './ui/TextField'

/** How often the open sign-in dialog asks whether the code was entered on plex.tv/link. */
const CHECK_EVERY_MS = 2000

// Spelled out so TypeScript checks that every key exists.
const SERVER_PROBLEMS = {
  unreachable: { title: 'media.problem.unreachable', text: 'media.problem.unreachableText' },
  address_not_allowed: { title: 'media.problem.address_not_allowed', text: 'media.problem.address_not_allowedText' },
  wrong_server: { title: 'media.problem.wrong_server', text: 'media.problem.wrong_serverText' },
  token_refused: { title: 'media.problem.token_refused', text: 'media.problem.token_refusedText' },
} as const satisfies Record<NonNullable<MediaServer['error']>, { title: string; text: string }>

const CONNECTION_TYPES = {
  local: 'media.connection.local',
  remote: 'media.connection.remote',
  relay: 'media.connection.relay',
} as const satisfies Record<NonNullable<MediaServer['connection']>['type'], string>

const LIBRARY_COUNTS = { movie: 'media.library.movies', show: 'media.library.shows' } as const

function PlexMark() {
  return (
    <span aria-hidden="true" className="grid size-11 shrink-0 place-items-center rounded-xl bg-brand text-amber">
      <PlexLogo className="size-6" />
    </span>
  )
}

/**
 * Settings → Media servers: connecting a Plex account (a code entered on
 * plex.tv/link, then the Plex Home profile when there are several), the
 * servers and libraries it can open
 * with their problems and their last sync, "Sync now", the items that are
 * not matched, and disconnecting. Everything shown comes from Framepage's
 * database; only the buttons ask Plex.
 */
export function MediaServersSection() {
  const { t } = useTranslation()
  const media = useMedia()
  const [signingIn, setSigningIn] = useState(false)
  const signIn = () => setSigningIn(true)
  const own = media.data?.accounts ?? []
  const unmatched = media.data?.unmatched ?? 0
  const locale = useLocale()
  const number = new Intl.NumberFormat(locale)
  const bell = useBell(locale)
  const reading = own.some((a) => a.firstRead !== null && a.error === null)
  const suggested = reading ? 0 : (bell.data?.suggestions.titles ?? 0)

  return (
    <section className="flex flex-col gap-4 rounded-2xl border border-line bg-surface p-6" aria-labelledby="settings-media">
      <h2 id="settings-media" className="text-lg font-bold">
        {t('media.title')}
      </h2>

      {media.isPending && <p className="text-sm text-muted">{t('common.loading')}</p>}
      {media.isError && !media.data && (
        <div className="flex flex-wrap items-center gap-3">
          <p role="alert" className="text-sm font-semibold text-status-drop">
            {errorMessage(t, media.error)}
          </p>
          <Button variant="ghost" className="px-3 py-1.5" onClick={() => void media.refetch()}>
            {t('splash.retry')}
          </Button>
        </div>
      )}

      {media.data && own.length === 0 && (
        <>
          <div className="flex flex-wrap items-center gap-3.5">
            <PlexMark />
            <div className="min-w-48 flex-1">
              <h3 className="font-bold">Plex</h3>
              <p className="mt-0.5 text-sm text-muted">{t('media.about')}</p>
            </div>
          </div>
          <div>
            <Button onClick={signIn}>
              <PlexLogo mono />
              {t('media.connect')}
            </Button>
          </div>
          <p className="text-sm text-muted">{t('media.connectNote')}</p>
        </>
      )}

      {own.map((a) => (
        <AccountBlock key={a.id} account={a} syncing={media.data?.syncing ?? false} onSignInAgain={signIn} />
      ))}

      {suggested > 0 && (
        <div className="flex flex-wrap items-center justify-between gap-3 rounded-xl border border-line bg-raised/50 px-4 py-3">
          <p className="flex items-center gap-2 text-sm">
            <Sparkles aria-hidden="true" className="size-4 shrink-0 text-accent-text" />
            <span>{t('media.suggestions', { count: suggested, n: number.format(suggested) })}</span>
          </p>
          <Link
            to="/media/sync"
            className="rounded-lg bg-amber px-3 py-1.5 text-sm font-semibold text-[#071a33] hover:brightness-105 active:brightness-95 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-accent"
          >
            {t('media.review')}
          </Link>
        </div>
      )}

      {unmatched > 0 && (
        <div className="flex flex-wrap items-center justify-between gap-3 rounded-xl border border-line bg-raised/50 px-4 py-3">
          <p className="flex items-center gap-2 text-sm">
            <CircleSlash aria-hidden="true" className="size-4 shrink-0 text-muted" />
            <span>{t('media.unmatchedCount', { count: unmatched, n: number.format(unmatched) })}</span>
          </p>
          <Link
            to="/settings/media/unmatched"
            className="rounded-lg border border-line px-3 py-1.5 text-sm font-semibold hover:bg-text/10 active:bg-text/20 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-accent"
          >
            {t('media.unmatchedView')}
          </Link>
        </div>
      )}

      {signingIn && <SignInDialog onClose={() => setSigningIn(false)} />}
    </section>
  )
}

function AccountBlock({ account, syncing, onSignInAgain }: { account: MediaServerAccount; syncing: boolean; onSignInAgain: () => void }) {
  const { t } = useTranslation()
  const locale = useLocale()
  const toast = useToast()
  const refresh = useRefreshMediaServerAccount()
  const sync = useSyncMedia()
  const busy = syncing || sync.isPending
  const disconnect = useDisconnectMediaServerAccount()
  const [asking, setAsking] = useState(false)
  const date = new Intl.DateTimeFormat(locale, { dateStyle: 'medium' })
  const dateTime = new Intl.DateTimeFormat(locale, { dateStyle: 'medium', timeStyle: 'short' })
  const troubled = account.checkedAt === null || account.servers.some((s) => s.error !== null)
  // The first read: its progress instead of the servers until it is done.
  const firstRead = account.error === null ? account.firstRead : null

  // "Check again" only starts the check: the background sync does it, and
  // the button says so until that sync ended.
  const [checkAsked, setCheckAsked] = useState(false)
  if (checkAsked && !busy && !refresh.isPending) setCheckAsked(false)
  const checking = refresh.isPending || (checkAsked && busy)
  const checkAgain = () => {
    setCheckAsked(true)
    refresh.mutate(account.id)
  }

  return (
    <div className="flex flex-col gap-4">
      <div className="flex flex-wrap items-center gap-3.5">
        <PlexMark />
        <div className="min-w-48 flex-1">
          <h3 className="font-bold break-words">{t('media.account', { name: account.name })}</h3>
          <p className="flex flex-wrap gap-x-4 gap-y-1 text-sm text-muted">
            <span>{t('media.signedIn', { date: date.format(new Date(account.linkedAt)) })}</span>
            {account.error === null && (
              <span role="status">
                {busy
                  ? t('media.syncing')
                  : account.syncedAt
                    ? t('media.lastSync', { date: dateTime.format(new Date(account.syncedAt)) })
                    : t('media.neverSynced')}
              </span>
            )}
          </p>
        </div>
        <div className="flex flex-wrap gap-2">
          {account.error === null && firstRead === null && (
            <Button variant="secondary" onClick={() => sync.mutate()} disabled={busy}>
              <RefreshCw aria-hidden="true" className={busy ? 'motion-safe:animate-spin' : undefined} />
              {busy ? t('media.syncingButton') : t('media.syncNow')}
            </Button>
          )}
          {troubled && account.error === null && firstRead === null && (
            <Button variant="secondary" onClick={checkAgain} disabled={checking}>
              <RefreshCw aria-hidden="true" className={checking ? 'motion-safe:animate-spin' : undefined} />
              {checking ? t('media.checking') : t('media.checkAgain')}
            </Button>
          )}
          <Button variant="ghost" className={`text-danger ${SOFT_TINT}`} onClick={() => setAsking(true)} disabled={disconnect.isPending}>
            {t('media.disconnect')}
          </Button>
        </div>
      </div>

      <FormError>
        {refresh.error
          ? errorMessage(t, refresh.error)
          : sync.error
            ? errorMessage(t, sync.error)
            : disconnect.error
              ? errorMessage(t, disconnect.error)
              : null}
      </FormError>

      {account.error === 'token_invalid' && (
        <Problem title={t('media.expired')} text={t('media.expiredText')}>
          <Button size="sm" onClick={onSignInAgain}>
            {t('media.signInAgain')}
          </Button>
        </Problem>
      )}
      {firstRead !== null && <FirstReadProgress progress={firstRead} />}

      {account.checkedAt === null && account.error === null && firstRead === null && <p className="text-sm text-muted">{t('media.notChecked')}</p>}

      {account.checkedAt !== null && firstRead === null && (
        <div className="flex flex-col gap-3">
          <h3 className="font-bold">{t('media.servers')}</h3>
          {account.servers.length === 0 ? (
            <p className="rounded-xl border border-dashed border-line p-5 text-center text-sm text-muted">{t('media.noServers')}</p>
          ) : (
            <ul aria-label={t('media.servers')} className="flex flex-col gap-3">
              {account.servers.map((s) => (
                <ServerCard key={s.id} server={s} format={dateTime} />
              ))}
            </ul>
          )}
        </div>
      )}

      {asking && (
        <ConfirmDialog
          title={t('media.confirmTitle', { name: account.name })}
          text={t('media.confirmText')}
          confirmLabel={t('media.disconnect')}
          onCancel={() => setAsking(false)}
          onConfirm={() => {
            setAsking(false)
            disconnect.mutate(account.id, { onSuccess: () => toast.show(t('media.disconnected')) })
          }}
        />
      )}
    </div>
  )
}

// Spelled out so TypeScript checks that every key exists.
const FIRST_READ_STEPS = {
  waiting: 'media.firstRead.waiting',
  servers: 'media.firstRead.servers',
  libraries: 'media.firstRead.libraries',
  matching: 'media.firstRead.matching',
  watched: 'media.firstRead.watched',
  suggestions: 'media.firstRead.suggestions',
} as const satisfies Record<FirstRead['step'], string>

/** "Reading Plex: 1,200 of 3,400": how far the first read got; the user may leave the page meanwhile. */
function FirstReadProgress({ progress: p }: { progress: FirstRead }) {
  const { t } = useTranslation()
  const number = new Intl.NumberFormat(useLocale())
  const counted = p.total > 0
  const pct = counted ? Math.min(100, Math.round((p.done / p.total) * 100)) : null
  return (
    <div role="group" aria-label={t('media.firstRead')} className="flex flex-col gap-2.5">
      <div className="flex items-baseline justify-between gap-3">
        <b className="tabular-nums">{t(FIRST_READ_STEPS[p.step], { done: number.format(p.done), total: number.format(p.total) })}</b>
        {pct !== null && <span className="text-sm text-muted tabular-nums">{pct}%</span>}
      </div>
      <div
        role="progressbar"
        aria-label={t(FIRST_READ_STEPS[p.step], { done: number.format(p.done), total: number.format(p.total) })}
        aria-valuemin={0}
        aria-valuemax={counted ? p.total : undefined}
        aria-valuenow={counted ? p.done : undefined}
        className="h-2 overflow-hidden rounded-full bg-raised"
      >
        <div
          className={pct === null ? 'h-full w-1/3 rounded-full bg-amber motion-safe:animate-pulse' : 'h-full rounded-full bg-amber transition-[width] duration-500 motion-reduce:transition-none'}
          style={pct === null ? undefined : { width: `${pct}%` }}
        />
      </div>
      <p className="text-sm text-muted">{t('media.firstRead.text')}</p>
    </div>
  )
}

function ServerCard({ server, format }: { server: MediaServer; format: Intl.DateTimeFormat }) {
  const { t } = useTranslation()
  const number = new Intl.NumberFormat(useLocale())
  const headingId = `media-server-${server.id}`
  const problem = server.error ? SERVER_PROBLEMS[server.error] : null
  return (
    <li className="flex flex-col gap-2.5 rounded-xl border border-line p-4" aria-labelledby={headingId}>
      <div className="flex flex-wrap items-center gap-2">
        <Server aria-hidden="true" className="size-4 text-muted" />
        <h4 id={headingId} className="font-bold break-words">
          {server.name}
        </h4>
        <span
          className={`rounded-full px-2.5 py-0.5 text-xs font-semibold ${server.owned ? 'bg-status-done/12 text-status-done' : 'bg-raised text-muted'}`}
        >
          {server.owned ? t('media.owned') : t('media.shared')}
        </span>
        {problem && <span className="rounded-full bg-danger/12 px-2.5 py-0.5 text-xs font-semibold text-danger">{t('media.cantConnect')}</span>}
      </div>
      {(server.connection || (!problem && server.syncedAt)) && (
        <p className="flex flex-wrap gap-x-4 gap-y-1 text-sm text-muted">
          {server.connection && (
            <span>
              {server.connection.secure ? 'https' : 'http'} · {t(CONNECTION_TYPES[server.connection.type])}
            </span>
          )}
          {!problem && server.syncedAt && <span>{t('media.lastSync', { date: format.format(new Date(server.syncedAt)) })}</span>}
        </p>
      )}
      {server.libraries.length > 0 ? (
        <ul aria-label={t('media.libraries', { name: server.name })} className="flex flex-wrap gap-1.5">
          {server.libraries.map((l) => (
            <li key={l.key} className="inline-flex items-center gap-1.5 rounded-lg bg-raised px-2.5 py-1 text-sm font-semibold">
              {l.title}
              <span className="font-normal text-muted">
                {l.syncedAt ? t(LIBRARY_COUNTS[l.type], { count: l.items, n: number.format(l.items) }) : t('media.library.notRead')}
              </span>
            </li>
          ))}
        </ul>
      ) : (
        !problem && <p className="text-sm text-muted">{t('media.noLibraries')}</p>
      )}
      {problem && <Problem title={t(problem.title)} text={t(problem.text)} />}
    </li>
  )
}

function Problem({ title, text, children }: { title: string; text: string; children?: ReactNode }) {
  return (
    <div className="flex gap-3 rounded-xl border border-danger/45 bg-danger/7 px-3.5 py-3">
      <TriangleAlert aria-hidden="true" className="mt-0.5 size-5 shrink-0 text-danger" />
      <div className="flex flex-col gap-1">
        <p className="font-bold">{title}</p>
        <p className="text-sm">{text}</p>
        {children && <div className="mt-1.5">{children}</div>}
      </div>
    </div>
  )
}

/** The codes that end a sign-in: a new one has to be started. */
const FINAL = new Set(['pin_expired', 'pin_not_found', 'plex_account_taken'])

/**
 * Connecting Plex, as a TV app does: plex.tv gives a short code, and whoever
 * is signed in to the right Plex account enters it on plex.tv/link — the user,
 * or the owner of the Plex Home their profile is in (the user sends them the
 * code). The dialog asks every two seconds whether it was entered. When that
 * account's Plex Home has other profiles, the user then says who they are
 * (with the profile's PIN when it has one). A native modal dialog keeps the
 * focus inside; Escape and Cancel stop waiting.
 */
function SignInDialog({ onClose }: { onClose: () => void }) {
  const { t } = useTranslation()
  const toast = useToast()
  const ref = useRef<HTMLDialogElement>(null)
  const codeRef = useRef<HTMLElement>(null)
  const start = useStartPlexSignIn()
  const check = useCheckPlexSignIn()
  const choose = useChoosePlexProfile()
  const [pin, setPin] = useState<PlexSignIn | null>(null)
  const [profiles, setProfiles] = useState<PlexProfile[] | null>(null)
  const [final, setFinal] = useState<unknown>(null)
  const started = useRef(false)
  const checking = useRef(false)
  useReturnFocusOnUnmount()

  useEffect(() => {
    const dialog = ref.current
    if (!dialog) return
    if (!dialog.open) dialog.showModal()
    return () => {
      if (dialog.open) dialog.close()
    }
  }, [])

  const connected = () => {
    toast.show(t('media.connected'))
    onClose()
  }

  const begin = () => {
    setFinal(null)
    setPin(null)
    setProfiles(null)
    check.reset()
    choose.reset()
    start.mutate(undefined, { onSuccess: setPin })
  }

  // The sign-in starts with the dialog.
  const beginNow = useEffectEvent(begin)
  useEffect(() => {
    // Once, also when Strict Mode runs effects twice.
    if (started.current) return
    started.current = true
    beginNow()
  }, [])

  // The user pressed "Code entered": the button shows that it connects (the
  // checks every two seconds don't).
  const [pressed, setPressed] = useState(false)
  const ask = (id: string, byUser = false) => {
    if (byUser) setPressed(true)
    if (checking.current) return
    checking.current = true
    check.mutate(id, {
      onSuccess: (s) => {
        if (s.state === 'linked') connected()
        else if (s.state === 'choose_profile' && s.profiles) setProfiles(s.profiles)
      },
      onError: (e) => {
        if (e instanceof ApiError && FINAL.has(e.code)) setFinal(e)
      },
      onSettled: () => {
        checking.current = false
        setPressed(false)
      },
    })
  }

  const tick = useEffectEvent(() => {
    if (pin) ask(pin.id)
  })
  useEffect(() => {
    if (!pin || profiles || final) return
    const timer = window.setInterval(tick, CHECK_EVERY_MS)
    return () => window.clearInterval(timer)
  }, [pin, profiles, final])

  const copy = async () => {
    if (pin && (await copyText(pin.code, codeRef.current))) toast.show(t('media.codeCopied'))
  }

  const problem = final ?? start.error ?? (profiles ? null : check.error)
  const problemText =
    problem instanceof ApiError && problem.code === 'pin_expired'
      ? t('media.pinExpired')
      : problem instanceof ApiError && problem.code === 'plex_account_taken'
        ? t('media.accountTaken')
        : problem
          ? errorMessage(t, problem)
          : null
  const restart = final || (start.isError && !pin)

  return (
    <dialog
      ref={ref}
      aria-labelledby="plex-signin-title"
      onCancel={(e) => {
        e.preventDefault()
        onClose()
      }}
      className="m-auto w-[calc(100%-2rem)] max-w-md rounded-2xl bg-surface p-6 text-text shadow-2xl backdrop:bg-black/55"
    >
      <h2 id="plex-signin-title" className="flex items-center gap-2 text-lg font-bold">
        <PlexLogo />
        {profiles && !final ? t('media.whoTitle') : t('media.signInTitle')}
      </h2>
      {profiles && !final ? (
        <ProfilePicker
          profiles={profiles}
          choose={choose}
          onPick={(profileId, code) =>
            pin &&
            choose.mutate(
              { id: pin.id, profileId, pin: code },
              {
                onSuccess: (s) => {
                  if (s.state === 'linked') connected()
                },
                onError: (e) => {
                  if (e instanceof ApiError && FINAL.has(e.code)) setFinal(e)
                },
              },
            )
          }
          onCancel={onClose}
        />
      ) : (
        <>
          <p className="mt-3">{t('media.signInText')}</p>
          {/* An old code is no use once it expired or the sign-in ended. */}
          {pin && !final && (
            <div className="mt-3 flex flex-wrap items-center gap-3">
              <code
                ref={codeRef}
                aria-label={t('media.code')}
                className="rounded-xl border border-line bg-raised px-4 py-2 font-mono text-3xl font-bold tracking-[0.3em] select-all"
              >
                {pin.code}
              </code>
              <div className="flex flex-col items-start gap-1">
                <a href={pin.linkUrl} target="_blank" rel="noopener noreferrer" className="text-sm font-semibold text-accent-text underline">
                  {t('media.openLink')}
                </a>
                <button type="button" onClick={() => void copy()} className="text-sm font-semibold text-accent-text underline">
                  {t('media.copyCode')}
                </button>
              </div>
            </div>
          )}
          <p className="mt-3 text-sm text-muted">{t('media.whoEnters')}</p>
          <p role="status" className="mt-3 text-sm font-semibold text-muted">
            {!problem && (pin ? t('media.waiting') : t('media.starting'))}
          </p>
          {problemText && (
            <p role="alert" className="mt-1 text-sm font-semibold text-status-drop">
              {problemText}
            </p>
          )}
          <div className="mt-5 flex flex-wrap justify-end gap-2">
            <Button variant="ghost" onClick={onClose}>
              {t('common.cancel')}
            </Button>
            {restart ? (
              <Button onClick={begin} disabled={start.isPending}>
                {t('media.startAgain')}
              </Button>
            ) : (
              <Button onClick={() => pin && ask(pin.id, true)} disabled={!pin || check.isPending}>
                {pressed && check.isPending && <LoaderCircle aria-hidden="true" className="motion-safe:animate-spin" />}
                {pressed && check.isPending ? t('media.connecting') : t('media.allowed')}
              </Button>
            )}
          </div>
        </>
      )}
    </dialog>
  )
}

/**
 * "Who are you?": the profiles of the Plex Home of the account that entered
 * the code, the owner among them. The user picks theirs and presses Connect;
 * a profile with a PIN then asks for it in a step of its own (Back returns to
 * the list), and a wrong PIN can be tried again.
 */
function ProfilePicker({
  profiles,
  choose,
  onPick,
  onCancel,
}: {
  profiles: PlexProfile[]
  choose: ReturnType<typeof useChoosePlexProfile>
  onPick: (profileId: number, pin: string | null) => void
  onCancel: () => void
}) {
  const { t } = useTranslation()
  const [picked, setPicked] = useState<number | null>(null)
  const [askPin, setAskPin] = useState(false)
  const [code, setCode] = useState('')
  const profile = profiles.find((p) => p.id === picked) ?? null
  const pinStep = askPin && profile !== null
  const back = () => {
    setAskPin(false)
    setCode('')
    choose.reset()
  }
  const pinError =
    choose.error instanceof ApiError && choose.error.code === 'validation_failed'
      ? choose.error.fields.pin === 'invalid'
        ? t('media.pinWrong')
        : choose.error.fields.pin
          ? t('media.pinRequired')
          : null
      : null
  const otherError = choose.error && !pinError ? errorMessage(t, choose.error) : null
  return (
    <form
      className="mt-3 flex flex-col gap-4"
      onSubmit={(e) => {
        e.preventDefault()
        if (!profile) return
        // A profile with a PIN asks for it first; the others connect at once.
        if (!profile.protected) onPick(profile.id, null)
        else if (!pinStep) setAskPin(true)
        else onPick(profile.id, code.trim())
      }}
    >
      {pinStep ? (
        <>
          <p>{t('media.pinText', { name: profile.name })}</p>
          {/* Fixed while the profile is being connected: its answer closes the dialog. */}
          <fieldset className="flex flex-col gap-2" disabled={choose.isPending}>
            <TextField
              label={t('media.pinLabel', { name: profile.name })}
              type="password"
              inputMode="numeric"
              autoComplete="off"
              autoFocus
              maxLength={16}
              value={code}
              onChange={(e) => {
                setCode(e.target.value)
                if (!choose.isPending) choose.reset()
              }}
              error={pinError}
              required
            />
          </fieldset>
        </>
      ) : (
        <>
          <p>{t('media.whoText')}</p>
          {/* Fixed while a profile is being connected: its answer closes the dialog. */}
          <fieldset className="flex flex-col gap-2" disabled={choose.isPending}>
            <legend className="sr-only">{t('media.profiles')}</legend>
            {profiles.map((p) => (
              <label key={p.id} className="flex cursor-pointer items-center gap-2.5 rounded-xl border border-line px-3 py-2.5 has-checked:border-accent">
                <input
                  type="radio"
                  name="plex-profile"
                  checked={picked === p.id}
                  onChange={() => {
                    setPicked(p.id)
                    choose.reset()
                  }}
                />
                <span className="min-w-0 flex-1 font-semibold break-words">{p.name}</span>
                {p.admin && <span className="rounded-full bg-raised px-2 py-0.5 text-xs font-semibold text-muted">{t('media.profile.owner')}</span>}
                {p.managed && <span className="rounded-full bg-raised px-2 py-0.5 text-xs font-semibold text-muted">{t('media.profile.managed')}</span>}
                {p.protected && (
                  <span className="inline-flex items-center gap-1 rounded-full bg-raised px-2 py-0.5 text-xs font-semibold text-muted">
                    <Lock aria-hidden="true" className="size-3" />
                    {t('media.profile.pin')}
                  </span>
                )}
              </label>
            ))}
          </fieldset>
        </>
      )}
      {otherError && (
        <p role="alert" className="text-sm font-semibold text-status-drop">
          {otherError}
        </p>
      )}
      <div className="flex flex-wrap justify-end gap-2">
        {pinStep ? (
          <Button type="button" variant="ghost" onClick={back} disabled={choose.isPending}>
            {t('media.back')}
          </Button>
        ) : (
          <Button type="button" variant="ghost" onClick={onCancel}>
            {t('common.cancel')}
          </Button>
        )}
        <Button type="submit" disabled={!profile || choose.isPending || (pinStep && code.trim() === '')}>
          {choose.isPending && <LoaderCircle aria-hidden="true" className="motion-safe:animate-spin" />}
          {choose.isPending ? t('media.connecting') : t('media.connectProfile')}
        </Button>
      </div>
    </form>
  )
}
