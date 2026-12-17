import { useEffect, useRef, useState, type ReactNode } from 'react'
import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'
import { CircleSlash, Link2, RefreshCw, Server, Sparkles, TriangleAlert } from 'lucide-react'
import {
  useBell,
  useChooseMediaLibraries,
  useDisconnectMediaServerAccount,
  useMedia,
  useRefreshMediaServerAccount,
  useSyncMedia,
  type FirstRead,
  type MediaServerAccount,
  type MediaServer,
} from '../api/media'
import { errorMessage } from '../lib/errors'
import { useToast } from '../lib/toast'
import { useLocale } from '../lib/useLocale'
import { ConfirmDialog } from './ConfirmDialog'
import { PlexLogo } from './PlexLogo'
import { Button } from './ui/Button'
import { SOFT_TINT } from '../lib/buttonTint'
import { FormError } from './ui/FormError'
import { PlexConnect } from './PlexConnect'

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
 * Settings → Media servers: connecting a Plex account (in steps on the page:
 * a code entered on plex.tv/link, then the Plex Home profile when there are
 * several), the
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
  // The steps take the Connect button's place: collapsed, they give it the focus back.
  const connectRef = useRef<HTMLButtonElement>(null)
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
          {!signingIn && (
            <>
              <div>
                <Button ref={connectRef} onClick={signIn}>
                  <Link2 aria-hidden="true" />
                  {t('media.connect')}
                </Button>
              </div>
              <p className="text-sm text-muted">{t('media.connectNote')}</p>
            </>
          )}
        </>
      )}

      {own.map((a) => (
        <AccountBlock key={a.id} account={a} syncing={media.data?.syncing ?? false} signingIn={signingIn} onSignInAgain={signIn} />
      ))}

      {/* In one place, also when the account it connects appears above it. */}
      {signingIn && <PlexConnect onClose={() => setSigningIn(false)} returnTo={() => connectRef.current} />}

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
    </section>
  )
}

function AccountBlock({
  account,
  syncing,
  signingIn,
  onSignInAgain,
}: {
  account: MediaServerAccount
  syncing: boolean
  signingIn: boolean
  onSignInAgain: () => void
}) {
  const { t } = useTranslation()
  const locale = useLocale()
  const toast = useToast()
  const refresh = useRefreshMediaServerAccount()
  const sync = useSyncMedia()
  useChooseEveryLibrary(account)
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
          <h3 id={`media-account-${account.id}`} tabIndex={-1} className="font-bold break-words outline-none">{t('media.account', { name: account.name })}</h3>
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
          <Button size="sm" onClick={onSignInAgain} disabled={signingIn}>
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

/**
 * Once the account's servers are read, chooses every library Framepage can
 * read (docs/media-servers.md, "Import from Plex"), once: until the import
 * page lets the user choose, everything is read as before.
 */
function useChooseEveryLibrary(account: MediaServerAccount) {
  const choose = useChooseMediaLibraries()
  const asked = useRef(false)
  const libraries = account.servers.flatMap((s) => (s.error === null ? s.libraries.filter((l) => l.supported).map((l) => ({ server: s.id, key: l.key })) : []))
  const due = account.phase === 'choose' && account.error === null && account.checkedAt !== null && libraries.length > 0
  useEffect(() => {
    if (!due || asked.current) return
    asked.current = true
    choose.mutate({ id: account.id, libraries })
  })
}

// Spelled out so TypeScript checks that every key exists.
const FIRST_READ_STEPS = {
  waiting: 'media.firstRead.waiting',
  servers: 'media.firstRead.servers',
  libraries: 'media.firstRead.libraries',
  matching: 'media.firstRead.matching',
  watched: 'media.firstRead.watched',
  details: 'media.firstRead.details',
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
  // The libraries Framepage reads (the others are off, or music and photos).
  const read = server.libraries.filter((l) => l.read)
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
      {read.length > 0 ? (
        <ul aria-label={t('media.libraries', { name: server.name })} className="flex flex-wrap gap-1.5">
          {read.map((l) => (
            <li key={l.key} className="inline-flex items-center gap-1.5 rounded-lg bg-raised px-2.5 py-1 text-sm font-semibold">
              {l.title}
              <span className="font-normal text-muted">
                {l.syncedAt ? t(LIBRARY_COUNTS[l.type as keyof typeof LIBRARY_COUNTS], { count: l.items, n: number.format(l.items) }) : t('media.library.notRead')}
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
