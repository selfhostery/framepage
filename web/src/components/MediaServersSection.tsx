import { useEffect, useEffectEvent, useRef, useState, type ReactNode, type RefObject } from 'react'
import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'
import { CircleSlash, Link2, RefreshCw, Server, TriangleAlert } from 'lucide-react'
import { ApiError } from '../api/client'
import {
  useCheckPlexSignIn,
  useDisconnectMediaAccount,
  useMedia,
  useRefreshMediaAccount,
  useStartPlexSignIn,
  useSyncMedia,
  type MediaAccount,
  type MediaServer,
  type PlexSignIn,
} from '../api/media'
import { errorMessage } from '../lib/errors'
import { useReturnFocusOnUnmount } from '../lib/focusReturn'
import { useToast } from '../lib/toast'
import { useLocale } from '../lib/useLocale'
import { ConfirmDialog } from './ConfirmDialog'
import { Button } from './ui/Button'
import { SOFT_TINT } from '../lib/buttonTint'
import { FormError } from './ui/FormError'

/** How often the open sign-in dialog asks whether the user allowed Framepage on plex.tv. */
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
      <Server className="size-5" />
    </span>
  )
}

/**
 * Settings → Media servers: connecting a Plex account (sign-in on plex.tv in a
 * new tab, a dialog that waits for it), the servers and libraries it can open
 * with their problems and their last sync, "Sync now", the items that are
 * not matched, and disconnecting. Everything shown comes from Framepage's
 * database; only the buttons ask Plex.
 */
export function MediaServersSection() {
  const { t } = useTranslation()
  const media = useMedia()
  const [signingIn, setSigningIn] = useState(false)
  // plex.tv's tab is opened in the click itself (a popup blocker lets only
  // that through); the dialog sends it to plex.tv's page.
  const tab = useRef<Window | null>(null)
  const signIn = () => {
    tab.current = window.open('', '_blank')
    setSigningIn(true)
  }
  const own = media.data?.accounts.filter((a) => a.link === 'self') ?? []
  const unmatched = media.data?.unmatched ?? 0
  const number = new Intl.NumberFormat(useLocale())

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
              <Link2 aria-hidden="true" />
              {t('media.connect')}
            </Button>
          </div>
          <p className="text-sm text-muted">{t('media.connectNote')}</p>
        </>
      )}

      {own.map((a) => (
        <AccountBlock key={a.id} account={a} syncing={media.data?.syncing ?? false} onSignInAgain={signIn} />
      ))}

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

      {signingIn && <SignInDialog tabRef={tab} onClose={() => setSigningIn(false)} />}
    </section>
  )
}

function AccountBlock({ account, syncing, onSignInAgain }: { account: MediaAccount; syncing: boolean; onSignInAgain: () => void }) {
  const { t } = useTranslation()
  const locale = useLocale()
  const toast = useToast()
  const refresh = useRefreshMediaAccount()
  const sync = useSyncMedia()
  const busy = syncing || sync.isPending
  const disconnect = useDisconnectMediaAccount()
  const [asking, setAsking] = useState(false)
  const date = new Intl.DateTimeFormat(locale, { dateStyle: 'medium' })
  const dateTime = new Intl.DateTimeFormat(locale, { dateStyle: 'medium', timeStyle: 'short' })
  const troubled = account.checkedAt === null || account.servers.some((s) => s.error !== null)

  const checkAgain = () => refresh.mutate(account.id)

  return (
    <div className="flex flex-col gap-4">
      <div className="flex flex-wrap items-center gap-3.5">
        <PlexMark />
        <div className="min-w-48 flex-1">
          <h3 className="font-bold break-words">{t('media.account', { name: account.name })}</h3>
          <p className="flex flex-wrap gap-x-4 gap-y-1 text-sm text-muted">
            {account.linkedAt && <span>{t('media.signedIn', { date: date.format(new Date(account.linkedAt)) })}</span>}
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
          {account.error === null && (
            <Button variant="secondary" onClick={() => sync.mutate()} disabled={busy}>
              <RefreshCw aria-hidden="true" className={busy ? 'motion-safe:animate-spin' : undefined} />
              {busy ? t('media.syncingButton') : t('media.syncNow')}
            </Button>
          )}
          {troubled && account.error === null && (
            <Button variant="secondary" onClick={checkAgain} disabled={refresh.isPending}>
              <RefreshCw aria-hidden="true" className={refresh.isPending ? 'motion-safe:animate-spin' : undefined} />
              {refresh.isPending ? t('media.checking') : t('media.checkAgain')}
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
      {account.checkedAt === null && account.error === null && <p className="text-sm text-muted">{t('media.notChecked')}</p>}

      {account.checkedAt !== null && (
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
 * The sign-in: plex.tv opens in a new tab (opened at once in the click, so no
 * popup blocker stops it, then sent to plex.tv's page), and this dialog asks
 * every two seconds whether the user allowed Framepage there. A native modal
 * dialog keeps the focus inside; Escape and Cancel stop waiting.
 */
function SignInDialog({ tabRef, onClose }: { tabRef: RefObject<Window | null>; onClose: () => void }) {
  const { t } = useTranslation()
  const toast = useToast()
  const ref = useRef<HTMLDialogElement>(null)
  const start = useStartPlexSignIn()
  const check = useCheckPlexSignIn()
  const [pin, setPin] = useState<PlexSignIn | null>(null)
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

  // Starts a sign-in and sends the tab (opened by the click) to plex.tv.
  const begin = (tab: Window | null) => {
    setFinal(null)
    setPin(null)
    start.mutate(undefined, {
      onSuccess: (p) => {
        setPin(p)
        if (tab) {
          tab.opener = null
          tab.location.href = p.authUrl
        }
      },
      onError: () => tab?.close(),
    })
  }

  // The sign-in starts with the dialog, in the tab the click opened.
  const beginNow = useEffectEvent(() => begin(tabRef.current))
  useEffect(() => {
    // Once, also when Strict Mode runs effects twice.
    if (started.current) return
    started.current = true
    beginNow()
  }, [])

  const ask = (id: string) => {
    if (checking.current) return
    checking.current = true
    check.mutate(id, {
      onSuccess: (s) => {
        if (s.state === 'linked') {
          toast.show(t('media.connected'))
          onClose()
        }
      },
      onError: (e) => {
        if (e instanceof ApiError && FINAL.has(e.code)) setFinal(e)
      },
      onSettled: () => {
        checking.current = false
      },
    })
  }

  const tick = useEffectEvent(() => {
    if (pin) ask(pin.id)
  })
  useEffect(() => {
    if (!pin || final) return
    const timer = window.setInterval(tick, CHECK_EVERY_MS)
    return () => window.clearInterval(timer)
  }, [pin, final])

  const problem = final ?? start.error ?? check.error
  const problemText =
    problem instanceof ApiError && problem.code === 'pin_expired'
      ? t('media.pinExpired')
      : problem instanceof ApiError && problem.code === 'plex_account_taken'
        ? t('media.accountTaken')
        : problem
          ? errorMessage(t, problem)
          : null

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
      <h2 id="plex-signin-title" className="text-lg font-bold">
        {t('media.signInTitle')}
      </h2>
      <p className="mt-3">{t('media.signInText')}</p>
      {/* The old PIN's page is no use once it expired or plex.tv failed. */}
      {pin && !final && !check.isError && (
        <p className="mt-2 text-sm text-muted">
          {t('media.signInHint')}{' '}
          <a href={pin.authUrl} target="_blank" rel="noopener noreferrer" className="font-semibold text-accent-text underline">
            {t('media.openPlex')}
          </a>
        </p>
      )}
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
        {final || (start.isError && !pin) ? (
          <Button onClick={() => begin(window.open('', '_blank'))} disabled={start.isPending}>
            {t('media.startAgain')}
          </Button>
        ) : (
          <Button onClick={() => pin && ask(pin.id)} disabled={!pin || check.isPending}>
            {t('media.allowed')}
          </Button>
        )}
      </div>
    </dialog>
  )
}
