import { useEffect, useEffectEvent, useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { CircleCheck, Copy, ExternalLink, LoaderCircle, Lock, RefreshCw } from 'lucide-react'
import { ApiError } from '../api/client'
import { useCheckPlexSignIn, useChoosePlexProfile, useStartPlexSignIn, type PlexProfile, type PlexSignIn } from '../api/media'
import { copyText } from '../lib/copy'
import { errorMessage } from '../lib/errors'
import { useReturnFocusOnUnmount } from '../lib/focusReturn'
import { useToast } from '../lib/toast'
import { cn } from '@/lib/utils'
import { Button } from './ui/Button'
import { InfoTip } from './ui/InfoTip'
import { TextField } from './ui/TextField'

/** How often the open sign-in asks whether the code was entered on plex.tv/link. */
export const CHECK_EVERY_MS = 5000

/** The codes that end a sign-in: a new code has to be got. */
const FINAL = new Set(['pin_expired', 'pin_not_found', 'plex_account_taken'])

type Step = 'code' | 'profile' | 'done'

/** "14:32": minutes and seconds left. */
function minutesSeconds(ms: number) {
  const s = Math.max(0, Math.ceil(ms / 1000))
  return `${Math.floor(s / 60)}:${String(s % 60).padStart(2, '0')}`
}

/**
 * Connecting Plex, as a TV app does, in steps on the settings page: plex.tv
 * gives a short code, and whoever is signed in to the right Plex account
 * enters it on plex.tv/link — the user, or the owner of the Plex Home their
 * profile is in (the user sends them the code; the ⓘ note says so). The page
 * asks every five seconds whether it was entered and says when it asks next;
 * "Code entered" asks at once. The code expires at the time plex.tv gave it;
 * then, or whenever the user wants, "Get a new code" starts again (the
 * server forgets the old one). When that account's Plex Home has other
 * profiles, the user then says who they are (with the profile's PIN when it
 * has one). Cancel collapses the steps.
 */
export function PlexConnect({ onClose, returnTo }: { onClose: () => void; returnTo?: () => HTMLElement | null }) {
  const { t } = useTranslation()
  const start = useStartPlexSignIn()
  const check = useCheckPlexSignIn()
  const choose = useChoosePlexProfile()
  const [pin, setPin] = useState<PlexSignIn | null>(null)
  const [profiles, setProfiles] = useState<PlexProfile[] | null>(null)
  const [final, setFinal] = useState<unknown>(null)
  const [done, setDone] = useState(false)
  // The account connected: Done gives the focus to its heading.
  const [accountId, setAccountId] = useState<number | null>(null)
  const linked = (id: number | null) => {
    setAccountId(id)
    setDone(true)
  }
  // The clock of the countdowns, a tick a second while a code waits.
  const [now, setNow] = useState(() => Date.now())
  const [nextAt, setNextAt] = useState(0)
  // "Code entered" was pressed and its check runs; then whether it was not entered yet.
  const [pressed, setPressed] = useState(false)
  const [notYet, setNotYet] = useState(false)
  const [asking, setAsking] = useState(false)
  // The sign-in the answers belong to: those of a code given up are dropped.
  const current = useRef<string | null>(null)
  const checking = useRef(false)
  const userAsked = useRef(false)
  const started = useRef(false)
  const titleRef = useRef<HTMLHeadingElement>(null)
  // Collapsed, the focus goes back to what opened the steps, or to what took its place.
  useReturnFocusOnUnmount(() => (accountId !== null ? document.getElementById(`media-account-${accountId}`) : null) ?? returnTo?.() ?? null)

  const step: Step = done ? 'done' : profiles && !final ? 'profile' : 'code'
  const expiresAt = pin ? Date.parse(pin.expiresAt) : 0
  const expired = pin !== null && ((final instanceof ApiError && final.code === 'pin_expired') || now >= expiresAt)
  const waiting = step === 'code' && pin !== null && !final && !expired

  const begin = () => {
    current.current = null
    checking.current = false
    userAsked.current = false
    setFinal(null)
    setPin(null)
    setProfiles(null)
    setPressed(false)
    setNotYet(false)
    setAsking(false)
    check.reset()
    choose.reset()
    start.mutate(undefined, {
      onSuccess: (p) => {
        current.current = p.id
        const at = Date.now()
        setNow(at)
        setNextAt(at + CHECK_EVERY_MS)
        setPin(p)
      },
    })
  }

  // The sign-in starts with the steps, once (also when Strict Mode runs effects twice).
  const beginNow = useEffectEvent(begin)
  useEffect(() => {
    if (started.current) return
    started.current = true
    titleRef.current?.focus()
    beginNow()
  }, [])

  const ask = (byUser: boolean) => {
    const id = current.current
    if (!id) return
    if (byUser) {
      setPressed(true)
      setNotYet(false)
      userAsked.current = true
    }
    // A check already on its way answers the press too.
    if (checking.current) return
    checking.current = true
    setAsking(true)
    check.mutate(id, {
      onSuccess: (s) => {
        if (current.current !== id) return
        if (s.state === 'linked') linked(s.accountId)
        else if (s.state === 'choose_profile' && s.profiles) setProfiles(s.profiles)
        else if (userAsked.current) setNotYet(true)
      },
      onError: (e) => {
        if (current.current === id && e instanceof ApiError && FINAL.has(e.code)) setFinal(e)
      },
      onSettled: () => {
        if (current.current !== id) return
        checking.current = false
        userAsked.current = false
        setPressed(false)
        setAsking(false)
        const at = Date.now()
        setNow(at)
        setNextAt(at + CHECK_EVERY_MS)
      },
    })
  }

  // A tick a second for the countdowns.
  useEffect(() => {
    if (!waiting) return
    const timer = window.setInterval(() => setNow(Date.now()), 1000)
    return () => window.clearInterval(timer)
  }, [waiting])

  // The next check, five seconds after the last answer.
  const tick = useEffectEvent(() => ask(false))
  useEffect(() => {
    if (!waiting || asking) return
    const timer = window.setTimeout(tick, Math.max(0, nextAt - Date.now()))
    return () => window.clearTimeout(timer)
  }, [waiting, asking, nextAt])

  const problem = (final && !expired ? final : null) ?? start.error ?? (step === 'code' && !expired ? check.error : null)
  const problemText =
    problem instanceof ApiError && problem.code === 'plex_account_taken' ? t('media.accountTaken') : problem ? errorMessage(t, problem) : null
  // The sign-in ended: only a new code helps.
  const ended = (final !== null && !expired) || (start.isError && !pin)

  const pick = (profileId: number, code: string | null) => {
    const id = current.current
    if (!id) return
    choose.mutate(
      { id, profileId, pin: code },
      {
        onSuccess: (s) => {
          if (s.state === 'linked') linked(s.accountId)
        },
        onError: (e) => {
          if (e instanceof ApiError && FINAL.has(e.code)) setFinal(e)
        },
      },
    )
  }

  const steps: { key: Step; label: string }[] = [
    { key: 'code', label: t('media.step.code') },
    { key: 'profile', label: t('media.step.profile') },
    { key: 'done', label: t('media.step.done') },
  ]
  const at = steps.findIndex((s) => s.key === step)

  return (
    <section aria-labelledby="plex-connect-title" className="flex flex-col gap-4 rounded-xl border border-line bg-raised/40 p-4 sm:p-5">
      <div className="flex flex-wrap items-baseline justify-between gap-x-4 gap-y-2">
        <h3 id="plex-connect-title" ref={titleRef} tabIndex={-1} className="font-bold outline-none">
          {t('media.signInTitle')}
        </h3>
        <ol aria-label={t('media.steps')} className="flex flex-wrap gap-x-3 gap-y-1 text-xs font-semibold text-muted">
          {steps.map((s, i) => (
            <li key={s.key} aria-current={i === at ? 'step' : undefined} className={cn('flex items-center gap-1.5', i === at && 'text-text')}>
              <span
                aria-hidden="true"
                className={cn(
                  'grid size-5 place-items-center rounded-full border text-[11px] tabular-nums',
                  i < at ? 'border-status-done bg-status-done/15 text-status-done' : i === at ? 'border-accent text-text' : 'border-line',
                )}
              >
                {i + 1}
              </span>
              {s.label}
            </li>
          ))}
        </ol>
      </div>

      {step === 'done' && <Connected onDone={onClose} />}

      {step === 'profile' && profiles && (
        <>
          <p role="status" className="flex items-center gap-2 text-sm font-semibold text-status-done">
            <CircleCheck aria-hidden="true" className="size-4 shrink-0" />
            {t('media.codeEntered')}
          </p>
          <ProfilePicker profiles={profiles} choose={choose} onPick={pick} onCancel={onClose} />
        </>
      )}

      {step === 'code' && (
        <>
          {/* An old code is no use once the sign-in ended. */}
          {pin && !ended ? (
            <CodeBox pin={pin} expired={expired} />
          ) : (
            !ended && (
              <p role="status" className="text-sm font-semibold text-muted">
                {t('media.starting')}
              </p>
            )
          )}

          {waiting && (
            <p className="flex flex-wrap gap-x-4 gap-y-1 text-sm text-muted tabular-nums">
              <span>{asking ? t('media.checkingCode') : t('media.checkEvery', { n: Math.min(CHECK_EVERY_MS / 1000, Math.max(1, Math.ceil((nextAt - now) / 1000))) })}</span>
              <span>{t('media.expiresIn', { time: minutesSeconds(expiresAt - now) })}</span>
            </p>
          )}
          {/* What changed, read out once: not the countdowns. */}
          <p role="status" className={cn('text-sm font-semibold empty:hidden', expired ? 'text-text' : 'text-muted')}>
            {expired ? t('media.codeExpired') : waiting && notYet ? t('media.notYet') : null}
          </p>
          {problemText && (
            <p role="alert" className="text-sm font-semibold text-status-drop">
              {problemText}
            </p>
          )}

          {/* On a phone one column, the main action on top. */}
          <div className="flex flex-col-reverse gap-2 sm:flex-row sm:flex-wrap sm:items-center sm:justify-end">
            {waiting && (
              <Button variant="ghost" className="sm:mr-auto" onClick={begin} disabled={start.isPending}>
                <RefreshCw aria-hidden="true" className="size-4" />
                {t('media.newCode')}
              </Button>
            )}
            <Button variant="ghost" onClick={onClose}>
              {t('common.cancel')}
            </Button>
            {ended || expired ? (
              <Button onClick={begin} disabled={start.isPending}>
                {expired ? t('media.newCode') : t('media.startAgain')}
              </Button>
            ) : (
              <Button onClick={() => ask(true)} disabled={!pin || pressed}>
                {pressed && <LoaderCircle aria-hidden="true" className="motion-safe:animate-spin" />}
                {pressed ? t('media.connecting') : t('media.allowed')}
              </Button>
            )}
          </div>
        </>
      )}
    </section>
  )
}

/** The code, big, with Copy code and Open plex.tv/link; greyed out once it expired. */
function CodeBox({ pin, expired }: { pin: PlexSignIn; expired: boolean }) {
  const { t } = useTranslation()
  const toast = useToast()
  const codeRef = useRef<HTMLElement>(null)
  const copy = async () => {
    if (await copyText(pin.code, codeRef.current)) toast.show(t('media.codeCopied'))
  }
  return (
    <div className="flex flex-col gap-3">
      <p className="font-semibold">{t('media.signInText')}</p>
      <div className="flex flex-wrap items-center gap-3">
        <code
          ref={codeRef}
          aria-label={t('media.code')}
          aria-disabled={expired || undefined}
          className={cn(
            'rounded-xl border border-line bg-surface px-4 py-2 font-mono text-3xl font-bold tracking-[0.3em] select-all',
            expired && 'text-muted line-through opacity-60 select-none',
          )}
        >
          {pin.code}
        </code>
        {!expired && (
          <div className="flex flex-wrap gap-2">
            <Button variant="secondary" size="sm" onClick={() => void copy()}>
              <Copy aria-hidden="true" className="size-4" />
              {t('media.copyCode')}
            </Button>
            <a
              href={pin.linkUrl}
              target="_blank"
              rel="noopener noreferrer"
              className="inline-flex items-center gap-2 rounded-xl bg-raised px-3 py-1.5 text-sm font-bold hover:bg-[color-mix(in_srgb,var(--text)_12%,var(--raised))] active:bg-[color-mix(in_srgb,var(--text)_22%,var(--raised))] focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-accent [@media(any-pointer:coarse)]:min-h-11"
            >
              <ExternalLink aria-hidden="true" className="size-4" />
              {t('media.openLink')}
            </a>
          </div>
        )}
      </div>
      {!expired && (
        <div>
          <InfoTip text={t('media.notOwner')}>
            <p>{t('media.whoOwn')}</p>
            <p>{t('media.whoHome')}</p>
          </InfoTip>
        </div>
      )}
    </div>
  )
}

/** The last step: connected; the first read shows above, in the account. */
function Connected({ onDone }: { onDone: () => void }) {
  const { t } = useTranslation()
  const ref = useRef<HTMLButtonElement>(null)
  useEffect(() => ref.current?.focus(), [])
  return (
    <div className="flex flex-wrap items-center justify-between gap-3">
      <p role="status" className="flex items-center gap-2 font-semibold text-status-done">
        <CircleCheck aria-hidden="true" className="size-5 shrink-0" />
        {t('media.connected')}
      </p>
      <Button ref={ref} onClick={onDone}>
        {t('media.done')}
      </Button>
    </div>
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
      aria-labelledby="plex-who-title"
      className="flex flex-col gap-4"
      onSubmit={(e) => {
        e.preventDefault()
        if (!profile) return
        // A profile with a PIN asks for it first; the others connect at once.
        if (!profile.protected) onPick(profile.id, null)
        else if (!pinStep) setAskPin(true)
        else onPick(profile.id, code.trim())
      }}
    >
      <h4 id="plex-who-title" className="font-bold">
        {t('media.whoTitle')}
      </h4>
      {pinStep ? (
        <>
          <p>{t('media.pinText', { name: profile.name })}</p>
          {/* Fixed while the profile is being connected. */}
          <fieldset className="flex max-w-xs flex-col gap-2" disabled={choose.isPending}>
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
          {/* Fixed while a profile is being connected. */}
          <fieldset className="flex flex-col gap-2" disabled={choose.isPending}>
            <legend className="sr-only">{t('media.profiles')}</legend>
            {profiles.map((p) => (
              <label
                key={p.id}
                className="flex cursor-pointer items-center gap-2.5 rounded-xl border border-line bg-surface px-3 py-2.5 has-checked:border-accent"
              >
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
