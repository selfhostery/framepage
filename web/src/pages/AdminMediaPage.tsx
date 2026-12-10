import { useEffect, useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'
import { CircleSlash, RefreshCw, Server, TriangleAlert } from 'lucide-react'
import { useAdminMedia, useAdminMediaSync, useOfferLink, useWithdrawOffer, type AdminMedia, type AdminMediaAccount, type AdminMediaServer } from '../api/admin-media'
import { Button } from '../components/ui/Button'
import { FormError } from '../components/ui/FormError'
import { errorMessage } from '../lib/errors'
import { useToast } from '../lib/toast'
import { useLocale } from '../lib/useLocale'

// Spelled out so TypeScript checks that every key exists.
const PROBLEMS = {
  unreachable: { title: 'media.problem.unreachable', text: 'media.problem.unreachableText' },
  address_not_allowed: { title: 'media.problem.address_not_allowed', text: 'media.problem.address_not_allowedText' },
  wrong_server: { title: 'media.problem.wrong_server', text: 'media.problem.wrong_serverText' },
  token_refused: { title: 'media.problem.token_refused', text: 'media.problem.token_refusedText' },
} as const satisfies Record<NonNullable<AdminMediaServer['error']>, { title: string; text: string }>

const CONNECTION_TYPES = { local: 'media.connection.local', remote: 'media.connection.remote', relay: 'media.connection.relay' } as const
const LIBRARY_COUNTS = { movie: 'media.library.movies', show: 'media.library.shows' } as const
const KINDS = { owner: 'adminMedia.kind.owner', friend: 'adminMedia.kind.friend', home: 'adminMedia.kind.home' } as const

const LINKS = {
  self: { label: 'adminMedia.link.self', className: 'bg-status-done/12 text-status-done' },
  accepted: { label: 'adminMedia.link.accepted', className: 'bg-status-done/12 text-status-done' },
  offered: { label: 'adminMedia.link.offered', className: 'bg-amber/20 text-text' },
  declined: { label: 'adminMedia.link.declined', className: 'bg-raised text-muted' },
} as const

/**
 * Administrator only, at /media-servers: the servers the administrator's own
 * Plex account owns — their libraries with what is not matched, "Sync now",
 * and the Plex accounts on them, where a link is offered to a Framepage user
 * (who accepts or declines it) or an offer withdrawn. From Framepage's
 * database only.
 */
export function AdminMediaPage() {
  const { t } = useTranslation()
  const media = useAdminMedia()
  return (
    <div className="mx-auto flex max-w-5xl flex-col gap-6">
      <div className="flex flex-col gap-1.5">
        <h1 className="text-3xl font-extrabold tracking-tight">{t('adminMedia.title')}</h1>
        <p className="text-muted">{t('adminMedia.about')}</p>
      </div>
      {media.isPending && (
        <p role="status" className="text-muted">
          {t('common.loading')}
        </p>
      )}
      {media.isError && !media.data && (
        <div className="flex flex-wrap items-center gap-3">
          <FormError>{errorMessage(t, media.error)}</FormError>
          <Button variant="ghost" className="px-3 py-1.5" onClick={() => void media.refetch()}>
            {t('splash.retry')}
          </Button>
        </div>
      )}
      {media.data && media.data.servers.length === 0 && (
        <div className="flex flex-col items-start gap-3 rounded-2xl border border-dashed border-line p-6">
          <p className="text-sm text-muted">{t('adminMedia.none')}</p>
          <Link
            to="/settings/media"
            className="rounded-lg border border-line px-3 py-1.5 text-sm font-semibold hover:bg-text/10 active:bg-text/20 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-accent"
          >
            {t('adminMedia.toSettings')}
          </Link>
        </div>
      )}
      {media.data?.servers.map((sv) => (
        <ServerCard key={sv.id} server={sv} data={media.data} />
      ))}
    </div>
  )
}

function ServerCard({ server: sv, data }: { server: AdminMediaServer; data: AdminMedia }) {
  const { t } = useTranslation()
  const locale = useLocale()
  const number = new Intl.NumberFormat(locale)
  const dateTime = new Intl.DateTimeFormat(locale, { dateStyle: 'medium', timeStyle: 'short' })
  const sync = useAdminMediaSync()
  const busy = data.syncing || sync.isPending
  const headingId = `admin-server-${sv.id}`
  const problem = sv.error ? PROBLEMS[sv.error] : null
  const owner = sv.accounts.find((a) => a.kind === 'owner')
  return (
    <section aria-labelledby={headingId} className="flex flex-col gap-5 rounded-2xl border border-line bg-surface p-6">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <h2 id={headingId} className="flex flex-wrap items-center gap-2 text-lg font-bold">
          <Server aria-hidden="true" className="size-5 text-muted" />
          <span className="break-words">{sv.name}</span>
          <span
            className={`rounded-full px-2.5 py-0.5 text-xs font-semibold ${problem ? 'bg-danger/12 text-danger' : 'bg-status-done/12 text-status-done'}`}
          >
            {problem ? t('media.cantConnect') : t('adminMedia.online')}
          </span>
        </h2>
        {/* aria-disabled, not disabled, while it syncs: the keyboard focus stays on the button. */}
        <Button
          variant="secondary"
          aria-disabled={busy}
          className="aria-disabled:cursor-default aria-disabled:opacity-60"
          onClick={() => {
            if (!busy) sync.mutate(sv.id)
          }}
        >
          <RefreshCw aria-hidden="true" className={busy ? 'motion-safe:animate-spin' : undefined} />
          {busy ? t('media.syncingButton') : t('media.syncNow')}
        </Button>
      </div>
      <FormError>{sync.error ? errorMessage(t, sync.error) : null}</FormError>
      {problem && (
        <div className="flex gap-3 rounded-xl border border-danger/45 bg-danger/7 px-3.5 py-3">
          <TriangleAlert aria-hidden="true" className="mt-0.5 size-5 shrink-0 text-danger" />
          <div className="flex flex-col gap-1">
            <p className="font-bold">{t(problem.title)}</p>
            <p className="text-sm">{t(problem.text)}</p>
          </div>
        </div>
      )}
      <p role="status" className="flex flex-wrap gap-x-4 gap-y-1 text-sm text-muted">
        {owner && <span>{t('adminMedia.owner', { name: owner.name })}</span>}
        {sv.connection && (
          <span>
            {sv.connection.secure ? 'https' : 'http'} · {t(CONNECTION_TYPES[sv.connection.type])}
          </span>
        )}
        <span>{busy ? t('media.syncing') : sv.syncedAt ? t('media.lastSync', { date: dateTime.format(new Date(sv.syncedAt)) }) : t('media.neverSynced')}</span>
      </p>

      <div className="flex flex-col gap-2.5">
        <h3 className="font-bold">{t('adminMedia.libraries')}</h3>
        <ul aria-label={t('adminMedia.librariesOf', { name: sv.name })} className="flex flex-wrap gap-1.5">
          {sv.libraries.map((l) => (
            <li key={l.key} className="inline-flex flex-wrap items-center gap-1.5 rounded-lg bg-raised px-2.5 py-1 text-sm font-semibold">
              {l.title}
              <span className="font-normal text-muted tabular-nums">
                {l.syncedAt ? t(LIBRARY_COUNTS[l.type], { count: l.items, n: number.format(l.items) }) : t('media.library.notRead')}
                {l.unmatched > 0 && <> · {t('adminMedia.libUnmatched', { count: l.unmatched, n: number.format(l.unmatched) })}</>}
              </span>
            </li>
          ))}
        </ul>
        {sv.unmatched > 0 && (
          <Link
            to="/media-servers/unmatched"
            className="inline-flex items-center gap-2 self-start rounded-lg px-2.5 py-1.5 text-sm font-semibold hover:bg-text/10 active:bg-text/20 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-accent"
          >
            <CircleSlash aria-hidden="true" className="size-4 text-muted" />
            {t('adminMedia.unmatched', { count: sv.unmatched, n: number.format(sv.unmatched) })}
          </Link>
        )}
      </div>

      <div className="flex flex-col gap-2.5">
        <h3 className="font-bold">{t('adminMedia.accounts')}</h3>
        {sv.accounts.length === 0 ? (
          <p className="text-sm text-muted">{t('adminMedia.noAccounts')}</p>
        ) : (
          <div className="overflow-x-auto rounded-xl border border-line max-sm:overflow-visible">
            <table className="w-full border-collapse text-sm">
              <thead className="max-sm:hidden">
                <tr className="bg-raised text-left text-xs font-bold text-muted">
                  <th scope="col" className="px-3.5 py-2.5 whitespace-nowrap">
                    {t('adminMedia.col.account')}
                  </th>
                  <th scope="col" className="px-3.5 py-2.5 whitespace-nowrap">
                    {t('adminMedia.col.user')}
                  </th>
                  <th scope="col" className="px-3.5 py-2.5 whitespace-nowrap">
                    {t('adminMedia.col.link')}
                  </th>
                  <th scope="col" className="px-3.5 py-2.5 whitespace-nowrap">
                    {t('adminMedia.col.action')}
                  </th>
                </tr>
              </thead>
              <tbody>
                {sv.accounts.map((a) => (
                  <AccountRow key={a.id} server={sv} account={a} users={data.users} />
                ))}
              </tbody>
            </table>
          </div>
        )}
        <p className="text-sm text-muted">{t('adminMedia.note')}</p>
      </div>
    </section>
  )
}

function AccountRow({ server, account: a, users }: { server: AdminMediaServer; account: AdminMediaAccount; users: AdminMedia['users'] }) {
  const { t } = useTranslation()
  const toast = useToast()
  const date = new Intl.DateTimeFormat(useLocale(), { dateStyle: 'medium' })
  const offer = useOfferLink()
  const withdraw = useWithdrawOffer()
  const [pick, setPick] = useState('')
  const selectId = `offer-${server.id}-${a.id}`
  const tag = a.link === 'none' ? null : LINKS[a.link]
  const error = offer.error ?? withdraw.error
  const cell = 'px-3.5 py-3 align-middle max-sm:p-0'
  // Offering swaps the picker for "Withdraw offer" and back: the keyboard
  // focus moves to what took the place of the button. Armed with the state
  // before the request (the new one may come before the request settles).
  const action = useRef<HTMLTableCellElement>(null)
  const changedFrom = useRef<AdminMediaAccount['link'] | null>(null)
  useEffect(() => {
    if (changedFrom.current === null || changedFrom.current === a.link) return
    changedFrom.current = null
    action.current?.querySelector<HTMLElement>('select, button')?.focus()
  }, [a.link])
  const disarm = () => {
    changedFrom.current = null
  }
  return (
    <tr className="border-t border-line first:border-t-0 max-sm:grid max-sm:gap-1.5 max-sm:px-3.5 max-sm:py-3">
      <td className={cell}>
        <b className="break-words">{a.name}</b>
        <div className="text-xs text-muted">{t(KINDS[a.kind])}</div>
      </td>
      <td className={cell}>
        {a.user ? (
          <span className="inline-flex flex-wrap items-center gap-1.5">
            <span className="break-words">{a.user.name}</span>
            {a.user.blocked && <span className="rounded-full bg-danger/12 px-2.5 py-0.5 text-xs font-semibold text-danger">{t('adminMedia.blocked')}</span>}
          </span>
        ) : (
          <span className="text-muted">—</span>
        )}
      </td>
      <td className={cell}>
        {tag ? (
          <span className="inline-flex flex-wrap items-center gap-1.5">
            <span className={`rounded-full px-2.5 py-0.5 text-xs font-semibold ${tag.className}`}>{t(tag.label)}</span>
            {a.link !== 'self' && a.changedAt && <span className="text-xs text-muted">{date.format(new Date(a.changedAt))}</span>}
          </span>
        ) : (
          <span className="text-muted">{t('adminMedia.link.none')}</span>
        )}
      </td>
      <td ref={action} className={cell}>
        {a.kind === 'owner' || a.link === 'self' ? (
          <span className="text-muted">{t('adminMedia.cantOffer')}</span>
        ) : a.link === 'declined' ? (
          <span className="text-muted">{t('adminMedia.cantOfferAgain')}</span>
        ) : a.link === 'accepted' ? (
          <span className="text-muted">—</span>
        ) : a.link === 'offered' ? (
          <Button
            size="sm"
            variant="secondary"
            disabled={withdraw.isPending}
            onClick={() => {
              changedFrom.current = a.link
              offer.reset()
              withdraw.mutate(
                { serverId: server.id, accountId: a.id },
                {
                  onError: disarm,
                  onSuccess: () => {
                    setPick('')
                    toast.show(t('adminMedia.withdrawn', { name: a.user?.name ?? a.name }))
                  },
                },
              )
            }}
          >
            {t('adminMedia.withdraw')}
          </Button>
        ) : (
          <div className="flex flex-wrap items-center gap-2">
            <label htmlFor={selectId} className="sr-only">
              {t('adminMedia.pickLabel', { name: a.name })}
            </label>
            <select
              id={selectId}
              value={pick}
              onChange={(e) => setPick(e.target.value)}
              className="min-h-9 max-w-full rounded-lg border border-line bg-surface px-2.5 py-1.5 text-sm outline-none focus:border-focus focus:ring-3 focus:ring-focus/50"
            >
              <option value="">{t('adminMedia.pick')}</option>
              {users.map((u) => (
                <option key={u.id} value={u.id}>
                  {u.name}
                </option>
              ))}
            </select>
            <Button
              size="sm"
              disabled={pick === '' || offer.isPending}
              onClick={() => {
                const user = users.find((u) => String(u.id) === pick)
                changedFrom.current = a.link
                withdraw.reset()
                offer.mutate(
                  { serverId: server.id, accountId: a.id, userId: Number(pick) },
                  {
                    onError: disarm,
                    onSuccess: () => {
                      toast.show(t('adminMedia.offered', { name: user?.name ?? '' }))
                    },
                  },
                )
              }}
            >
              {t('adminMedia.offer')}
            </Button>
          </div>
        )}
        {error && (
          <p role="alert" className="mt-1.5 text-xs font-semibold text-status-drop">
            {errorMessage(t, error)}
          </p>
        )}
      </td>
    </tr>
  )
}
