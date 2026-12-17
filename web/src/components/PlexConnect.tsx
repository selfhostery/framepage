import { useEffect, useEffectEvent, useRef, useState } from 'react'
import { Trans, useTranslation } from 'react-i18next'
import { useNavigate } from 'react-router'
import { useQueryClient } from '@tanstack/react-query'
import { Check, CircleCheck, Copy, ExternalLink, LoaderCircle, Lock, RefreshCw, TimerOff } from 'lucide-react'
import { ApiError } from '../api/client'
import { mediaKey, useCheckPlexSignIn, useChoosePlexProfile, useStartPlexSignIn, type MediaState, type PlexProfile, type PlexSignIn } from '../api/media'
import { copyText } from '../lib/copy'
import { errorMessage } from '../lib/errors'
import { useReturnFocusOnUnmount } from '../lib/focusReturn'
import { useToast } from '../lib/toast'
import { cn } from '@/lib/utils'
import { Button } from './ui/Button'
import { InfoTip } from './ui/InfoTip'
import { TextField } from './ui/TextField'

/** How often the open sign-in asks whether the code was entered on plex.tv/link. */
export const CHECK_EVERY_MS = 10_000

/** "Checking now…" stays at least this long, so it can be read. */
const CHECKING_AT_LEAST_MS = 1500

/** The longest a code lives (the server never says more). */
const CODE_LIFE_S = 15 * 60

/** The codes that end a sign-in: a new code has to be got. */
const FINAL = new Set(['pin_expired', 'pin_not_found', 'plex_account_taken'])

type Step = 'code' | 'profile' | 'done'

/** The page's own steady clock, in ms: the countdowns don't depend on the time of day the browser thinks it is. */
const clock = () => performance.now()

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
 * asks every ten seconds whether it was entered and says when it asks next
 * ("Checking now…" while it asks, for at least 1.5 s); "Code entered" asks
 * at once. The code expires `expiresIn` seconds after the server's answer,
 * counted by the page's own clock, so a browser clock that is off doesn't
 * matter; then, or whenever the user wants, "Get a new code" starts again
 * (the server forgets the old one). While a code is being got, a veil with
 * a spinner covers the code's panel, which keeps its place and size. When
 * that account's Plex Home has other profiles, the user then says who they
 * are (with the profile's PIN when it has one). Cancel collapses the steps.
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
  // The account connected: Done gives the focus to its heading. A new
  // account goes on to its import page at once (its libraries are chosen there).
  const [accountId, setAccountId] = useState<number | null>(null)
  const navigate = useNavigate()
  const qc = useQueryClient()
  const [known] = useState(() => qc.getQueryData<MediaState>(mediaKey)?.accounts.map((a) => a.id) ?? [])
  const linked = (id: number | null) => {
    if (id !== null && !known.includes(id)) {
      navigate(`/media/import/${id}`)
      return
    }
    setAccountId(id)
    setDone(true)
  }
  // The clock of the countdowns (clock()), a tick a second while a code
  // waits; when the code expires and when the next check is due.
  const [now, setNow] = useState(clock)
  const [deadline, setDeadline] = useState(0)
  const [nextAt, setNextAt] = useState(0)
  // "Code entered" was pressed and its check runs; then whether it was not entered yet.
  const [pressed, setPressed] = useState(false)
  const [notYet, setNotYet] = useState(false)
  // "Checking now…": a check runs, or ended less than 1.5 s after it started.
  const [checkingNow, setCheckingNow] = useState(false)
  // The sign-in the answers belong to: those of a code given up are dropped.
  const current = useRef<string | null>(null)
  const checking = useRef(false)
  const userAsked = useRef(false)
  const started = useRef(false)
  // The last check started, and the timer that ends its "Checking now…".
  const lastCheck = useRef(0)
  const holdTimer = useRef(0)
  const titleRef = useRef<HTMLHeadingElement>(null)
  // Collapsed, the focus goes back to what opened the steps, or to what took its place.
  useReturnFocusOnUnmount(() => (accountId !== null ? document.getElementById(`media-account-${accountId}`) : null) ?? returnTo?.() ?? null)
  useEffect(() => () => window.clearTimeout(holdTimer.current), [])

  const step: Step = done ? 'done' : profiles && !final ? 'profile' : 'code'
  const fetching = start.isPending
  const expired = pin !== null && ((final instanceof ApiError && final.code === 'pin_expired') || now >= deadline)
  const waiting = step === 'code' && pin !== null && !final && !expired && !fetching
  // The sign-in ended: only a new code helps.
  const ended = (final !== null && !expired) || (start.isError && !pin)

  const begin = () => {
    current.current = null
    checking.current = false
    userAsked.current = false
    window.clearTimeout(holdTimer.current)
    // The old code stays under the veil until the new one comes; one that
    // ended is not shown again.
    if (ended) setPin(null)
    setFinal(null)
    setProfiles(null)
    setPressed(false)
    setNotYet(false)
    setCheckingNow(false)
    check.reset()
    choose.reset()
    start.mutate(undefined, {
      onSuccess: (p) => {
        current.current = p.id
        const at = clock()
        setNow(at)
        setDeadline(at + Math.min(CODE_LIFE_S, Math.max(0, p.expiresIn)) * 1000)
        setNextAt(at + CHECK_EVERY_MS)
        setPin(p)
      },
      // The error shows in the step, with Start again.
      onError: () => setPin(null),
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
    const seq = ++lastCheck.current
    const startedAt = clock()
    window.clearTimeout(holdTimer.current)
    setCheckingNow(true)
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
        // "Checking now…" stays until 1.5 s after the check started; the
        // next check is ten seconds after this one started.
        const after = () => {
          if (current.current !== id || lastCheck.current !== seq) return
          setCheckingNow(false)
          setNow(clock())
          setNextAt(startedAt + CHECK_EVERY_MS)
        }
        const wait = startedAt + CHECKING_AT_LEAST_MS - clock()
        if (wait > 0) holdTimer.current = window.setTimeout(after, wait)
        else after()
      },
    })
  }

  // A tick a second for the countdowns.
  useEffect(() => {
    if (!waiting) return
    const timer = window.setInterval(() => setNow(clock()), 1000)
    return () => window.clearInterval(timer)
  }, [waiting])

  // The next check, ten seconds after the last one started.
  const tick = useEffectEvent(() => ask(false))
  useEffect(() => {
    if (!waiting || checkingNow) return
    const timer = window.setTimeout(tick, Math.max(0, nextAt - clock()))
    return () => window.clearTimeout(timer)
  }, [waiting, checkingNow, nextAt])

  const problem = (final && !expired ? final : null) ?? start.error ?? (step === 'code' && !expired ? check.error : null)
  const problemText =
    problem instanceof ApiError && problem.code === 'plex_account_taken' ? t('media.accountTaken') : problem ? errorMessage(t, problem) : null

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

  // Connected is no step of its own: it shows the account at once, with both steps done.
  const steps: { key: Step; label: string }[] = [
    { key: 'code', label: t('media.step.code') },
    { key: 'profile', label: t('media.step.profile') },
  ]
  const at = step === 'done' ? steps.length : steps.findIndex((s) => s.key === step)
  // The checks line: the countdown, or "Checking now…"; both keep their
  // place, so the line never changes its height.
  const live = pin !== null && !final && !expired && !fetching
  const showCountdown = live && !checkingNow
  const showChecking = live && checkingNow
  // Without a usable code "Code entered" is plainly unavailable, not a pressed primary.
  const noCode = !pin || fetching || expired
  const left = pin && !expired ? deadline - now : null
  // Read out once each: the last minute, and the expiry (not the countdowns).
  const told = expired && !fetching ? t('media.codeExpired') : waiting && left !== null && left <= 60_000 ? t('media.lastMinute') : ''

  return (
    <section aria-labelledby="plex-connect-title" className="flex flex-col gap-4 rounded-xl border border-line bg-raised/40 p-4 sm:p-5">
      <div className="flex flex-wrap items-baseline justify-between gap-x-4 gap-y-2">
        <h3 id="plex-connect-title" ref={titleRef} tabIndex={-1} className="font-bold outline-none">
          {t('media.signInTitle')}
        </h3>
        {step !== 'done' && (
          <p className="text-xs font-semibold text-muted sm:hidden">
            {t('media.stepOf', { n: at + 1, total: steps.length, label: steps[at]?.label ?? '' })}
          </p>
        )}
        <ol aria-label={t('media.steps')} className="hidden items-center text-xs font-semibold text-muted sm:flex">
          {steps.map((s, i) => (
            <li key={s.key} aria-current={i === at ? 'step' : undefined} className={cn('flex items-center', i === at && 'text-text')}>
              {i > 0 && <span aria-hidden="true" className={cn('mx-2 h-0.5 w-6 rounded-full', i <= at ? 'bg-primary' : 'bg-line')} />}
              <span className={cn('flex items-center gap-1.5', i > at && 'text-muted')}>
                <span
                  aria-hidden="true"
                  className={cn(
                    'grid size-5 place-items-center rounded-full border text-[11px] tabular-nums',
                    i < at ? 'border-primary bg-primary text-primary-fg' : i === at ? 'border-primary text-text' : 'border-muted',
                  )}
                >
                  {i < at ? <Check className="size-3" strokeWidth={3} /> : i + 1}
                </span>
                {s.label}
              </span>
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
          {/* An old code is no use once the sign-in ended. While a code is
              being got, a veil covers the panel, which keeps its place and size. */}
          {!ended && (
            <div data-testid="plex-code-panel" className="relative" aria-busy={fetching || undefined}>
              <div inert={fetching || expired || undefined} className={cn('flex flex-col gap-3', expired && 'invisible')}>
                <CodeBox pin={pin} expired={expired} left={left} />
                <p aria-hidden="true" className="grid text-sm text-muted tabular-nums">
                  <span className={cn('col-start-1 row-start-1', !showCountdown && 'invisible')}>
                    {t('media.checkEvery', { n: Math.min(CHECK_EVERY_MS / 1000, Math.max(1, Math.ceil((nextAt - now) / 1000))) })}
                  </span>
                  <span className={cn('col-start-1 row-start-1 flex items-center gap-1.5', !showChecking && 'invisible')}>
                    <LoaderCircle aria-hidden="true" className="size-4 motion-safe:animate-spin" />
                    {t('media.checkingNow')}
                  </span>
                </p>
              </div>
              {/* Expired: in the code's place, the same size, what happened and what to do. */}
              {expired && (
                <div className="absolute inset-0 flex flex-col items-center justify-center gap-3 rounded-xl border border-dashed border-line bg-surface/60 p-4 text-center">
                  <p aria-hidden="true" className="flex items-center gap-2 font-semibold">
                    <TimerOff aria-hidden="true" className="size-5 shrink-0 text-muted" />
                    {t('media.codeExpired')}
                  </p>
                  <Button onClick={begin} disabled={fetching}>
                    <RefreshCw aria-hidden="true" className="size-4" />
                    {t('media.newCode')}
                  </Button>
                </div>
              )}
              {fetching && (
                <div className="absolute -inset-2 grid place-items-center rounded-xl bg-raised/80 backdrop-blur-[2px]">
                  <p role="status" className="flex items-center gap-2 rounded-full border border-line bg-surface px-4 py-2 text-sm font-semibold shadow-sm">
                    <LoaderCircle aria-hidden="true" className="size-4 motion-safe:animate-spin" />
                    {pin ? t('media.gettingNewCode') : t('media.starting')}
                  </p>
                </div>
              )}
            </div>
          )}

          <p role="status" className="sr-only">
            {told}
          </p>
          {/* The answer to a press of Code entered, read out once. */}
          <p role="status" className="text-sm font-semibold text-muted empty:hidden">
            {waiting && notYet ? t('media.notYet') : null}
          </p>
          {problemText && !fetching && (
            <p role="alert" className="text-sm font-semibold text-status-drop">
              {problemText}
            </p>
          )}

          {/* On a phone one column, the main action on top. The same buttons
              while a code is got, waits and expired (then Get a new code is
              in the panel), so the row keeps its height. */}
          <div className="flex flex-col-reverse gap-2 sm:flex-row sm:flex-wrap sm:items-center sm:justify-end">
            {!ended && (
              <Button
                variant="ghost"
                className={cn('sm:mr-auto', expired && 'invisible')}
                onClick={begin}
                disabled={fetching}
                inert={expired || undefined}
              >
                <RefreshCw aria-hidden="true" className="size-4" />
                {t('media.newCode')}
              </Button>
            )}
            <Button variant="ghost" onClick={onClose}>
              {t('common.cancel')}
            </Button>
            {ended ? (
              <Button onClick={begin} disabled={fetching}>
                {t('media.startAgain')}
              </Button>
            ) : (
              <Button
                onClick={() => ask(true)}
                disabled={noCode || pressed}
                className={cn(noCode && 'disabled:bg-raised disabled:text-muted disabled:opacity-100')}
              >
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

/**
 * The code, big, with Copy code and Open plex.tv/link, and under it how long
 * it still lives; greyed out once it expired. Without a code yet, a
 * placeholder of the same size. What is not shown keeps its place, so the
 * panel's size doesn't change when a new code comes.
 */
function CodeBox({ pin, expired, left }: { pin: PlexSignIn | null; expired: boolean; left: number | null }) {
  const { t } = useTranslation()
  const toast = useToast()
  const codeRef = useRef<HTMLElement>(null)
  const copy = async () => {
    if (pin && (await copyText(pin.code, codeRef.current))) toast.show(t('media.codeCopied'))
  }
  const usable = pin !== null && !expired
  return (
    <div className="flex flex-col gap-3">
      <p className="font-semibold">{t('media.signInText')}</p>
      <div className="flex flex-wrap items-start gap-x-3 gap-y-2">
        <div className="flex flex-col gap-1">
          {pin ? (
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
          ) : (
            <span aria-hidden="true" className="rounded-xl border border-line bg-surface px-4 py-2 font-mono text-3xl font-bold tracking-[0.3em]">
              <span className="invisible">0000</span>
            </span>
          )}
          {/* The code's own countdown, under it; not read out. */}
          <span aria-hidden="true" className={cn('text-sm text-muted tabular-nums', left === null && 'invisible')}>
            {t('media.expiresIn', { time: minutesSeconds(left ?? CODE_LIFE_S * 1000) })}
          </span>
        </div>
        <div inert={!usable || undefined} className={cn('flex flex-wrap gap-2 sm:pt-2.5', !usable && 'invisible')}>
          <Button variant="secondary" size="sm" onClick={() => void copy()}>
            <Copy aria-hidden="true" className="size-4" />
            {t('media.copyCode')}
          </Button>
          <a
            href={pin?.linkUrl ?? 'https://plex.tv/link'}
            target="_blank"
            rel="noopener noreferrer"
            className="inline-flex items-center gap-2 rounded-xl bg-raised px-3 py-1.5 text-sm font-bold hover:bg-[color-mix(in_srgb,var(--text)_12%,var(--raised))] active:bg-[color-mix(in_srgb,var(--text)_22%,var(--raised))] focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-accent [@media(any-pointer:coarse)]:min-h-11"
          >
            <ExternalLink aria-hidden="true" className="size-4" />
            {t('media.openLink')}
          </a>
        </div>
      </div>
      <div inert={!usable || undefined} className={cn(!usable && 'invisible')}>
        <InfoTip text={t('media.notOwner')}>
          <p>
            <Trans
              i18nKey="media.whoHome"
              components={{
                plex: (
                  <a href="https://plex.tv/link" target="_blank" rel="noopener noreferrer" className="font-semibold underline underline-offset-2">
                    plex.tv/link
                  </a>
                ),
              }}
            />
          </p>
        </InfoTip>
      </div>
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
