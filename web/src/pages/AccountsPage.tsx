import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { useAdminAccounts, useBlockAccount, useDeleteAccount, type AdminAccount } from '../api/admin-accounts'
import { shownName, type Account } from '../api/auth'
import { ConfirmDialog } from '../components/ConfirmDialog'
import { ResetLinkDialog } from '../components/ResetLinkDialog'
import { Button } from '../components/ui/Button'
import { FormError } from '../components/ui/FormError'
import { errorMessage } from '../lib/errors'
import { useToast } from '../lib/toast'
import { useDebounced } from '../lib/useDebounced'

/** Administrator only: every account, with a password reset link and deleting an account. At /accounts. */
export function AccountsPage({ me }: { me: Account }) {
  const { t, i18n } = useTranslation()
  const toast = useToast()
  const [q, setQ] = useState('')
  const query = useDebounced(q.trim(), 250)
  const accounts = useAdminAccounts(query)
  const remove = useDeleteAccount()
  const block = useBlockAccount()
  const [resetFor, setResetFor] = useState<AdminAccount | null>(null)
  const [deleting, setDeleting] = useState<AdminAccount | null>(null)
  const [blocking, setBlocking] = useState<AdminAccount | null>(null)
  // One block, unblock or delete at a time: a second call on the same hook would drop the first one's toast or error.
  const busy = block.isPending || remove.isPending
  const items = accounts.data?.pages.flatMap((p) => p.accounts) ?? []
  const total = accounts.data?.pages[0]?.total
  const date = new Intl.DateTimeFormat(i18n.resolvedLanguage, { dateStyle: 'medium' })

  const meta = (u: AdminAccount) =>
    [
      t('accounts.joined', { date: date.format(new Date(u.createdAt)) }),
      u.lastSignInAt ? t('accounts.lastSignIn', { date: date.format(new Date(u.lastSignInAt)) }) : t('accounts.neverSignedIn'),
      t('accounts.titles', { count: u.titles }),
      ...(u.blockedAt ? [t('accounts.blockedSince', { date: date.format(new Date(u.blockedAt)) })] : []),
    ].join(' · ')

  return (
    <div className="mx-auto flex max-w-3xl flex-col gap-6">
      <div className="flex flex-col gap-2">
        <h1 className="text-3xl font-extrabold tracking-tight">{t('accounts.title')}</h1>
        <p className="text-sm text-muted">{t('accounts.about')}</p>
      </div>

      <div className="flex flex-wrap items-center justify-between gap-3">
        <input
          type="search"
          aria-label={t('accounts.search')}
          placeholder={t('accounts.search')}
          autoComplete="off"
          value={q}
          onChange={(e) => setQ(e.target.value)}
          className="min-h-11 w-full max-w-md flex-1 rounded-xl border border-line bg-surface px-3 py-2 text-[15px] outline-none focus:border-focus focus:ring-3 focus:ring-focus/50"
        />
        {total !== undefined && <span className="text-sm text-muted">{t('accounts.count', { count: total })}</span>}
      </div>

      <FormError>{remove.error ? errorMessage(t, remove.error) : block.error ? errorMessage(t, block.error) : null}</FormError>

      {accounts.isError && !accounts.data ? (
        <div className="flex flex-wrap items-center gap-3">
          <p role="alert" className="text-sm font-semibold text-status-drop">
            {errorMessage(t, accounts.error)}
          </p>
          <Button variant="ghost" className="px-3 py-1.5" onClick={() => void accounts.refetch()}>
            {t('splash.retry')}
          </Button>
        </div>
      ) : accounts.isPending ? (
        <p className="text-muted">{t('common.loading')}</p>
      ) : items.length === 0 ? (
        <p className="rounded-2xl border border-line bg-surface p-6 text-muted">{t('accounts.nobody')}</p>
      ) : (
        <ul aria-label={t('accounts.list')} className="flex flex-col divide-y divide-line rounded-2xl border border-line bg-surface">
          {items.map((u) => {
            const name = shownName(u)
            const self = u.id === me.id
            return (
              <li key={u.id} className="flex flex-wrap items-center gap-x-4 gap-y-2 px-4 py-3">
                <div className="flex min-w-0 flex-1 basis-64 flex-col gap-0.5">
                  <div className="flex flex-wrap items-center gap-2">
                    <span className="truncate font-bold">{name}</span>
                    {u.role === 'admin' && (
                      <span className="rounded-full bg-amber/15 px-2 py-0.5 text-xs font-bold text-accent-text">{t('accounts.admin')}</span>
                    )}
                    {u.blockedAt && (
                      <span className="rounded-full bg-status-drop/15 px-2 py-0.5 text-xs font-bold text-status-drop">{t('accounts.blocked')}</span>
                    )}
                    {self && <span className="rounded-full px-2 py-0.5 text-xs font-bold text-muted ring-1 ring-line ring-inset">{t('accounts.you')}</span>}
                  </div>
                  {u.displayName && <span className="truncate text-sm text-muted">{u.email}</span>}
                  <span className="text-xs text-muted">{meta(u)}</span>
                  {self && <span className="text-xs text-muted">{t('accounts.selfNote')}</span>}
                </div>
                <div className="flex min-w-0 max-w-full flex-wrap gap-2">
                  <Button variant="ghost" size="sm" aria-label={t('accounts.resetLabel', { name })} onClick={() => setResetFor(u)}>
                    {t('accounts.resetPassword')}
                  </Button>
                  {u.role !== 'admin' &&
                    (u.blockedAt ? (
                      <Button
                        variant="ghost"
                        size="sm"
                        aria-label={t('accounts.unblockLabel', { name })}
                        disabled={busy}
                        onClick={() => {
                          remove.reset()
                          block.mutate({ id: u.id, block: false }, { onSuccess: () => toast.show(t('accounts.unblockedDone', { name })) })
                        }}
                      >
                        {t('accounts.unblock')}
                      </Button>
                    ) : (
                      <Button variant="ghost" size="sm" aria-label={t('accounts.blockLabel', { name })} disabled={busy} onClick={() => setBlocking(u)}>
                        {t('accounts.block')}
                      </Button>
                    ))}
                  <Button
                    variant="ghost"
                    size="sm"
                    aria-label={t('accounts.deleteLabel', { name })}
                    disabled={self || busy}
                    title={self ? t('accounts.selfNote') : undefined}
                    onClick={() => setDeleting(u)}
                  >
                    {t('accounts.delete')}
                  </Button>
                </div>
              </li>
            )
          })}
        </ul>
      )}

      {accounts.hasNextPage && (
        <Button variant="ghost" className="self-center px-4 py-2" disabled={accounts.isFetchingNextPage} onClick={() => void accounts.fetchNextPage()}>
          {accounts.isFetchingNextPage ? t('common.loading') : t('catalog.more')}
        </Button>
      )}

      {resetFor && <ResetLinkDialog account={resetFor} onClose={() => setResetFor(null)} />}
      {blocking && (
        <ConfirmDialog
          title={t('accounts.blockTitle', { name: shownName(blocking) })}
          text={t('accounts.blockText')}
          confirmLabel={t('accounts.blockYes')}
          onCancel={() => setBlocking(null)}
          onConfirm={() => {
            const u = blocking
            remove.reset()
            block.mutate({ id: u.id, block: true }, { onSuccess: () => toast.show(t('accounts.blockedDone', { name: shownName(u) })) })
            setBlocking(null)
          }}
        />
      )}
      {deleting && (
        <ConfirmDialog
          title={t('accounts.confirmTitle', { name: shownName(deleting) })}
          text={t('accounts.confirmText')}
          confirmLabel={t('accounts.confirmYes')}
          onCancel={() => setDeleting(null)}
          onConfirm={() => {
            const u = deleting
            block.reset()
            remove.mutate(u.id, { onSuccess: () => toast.show(t('accounts.deleted', { name: shownName(u) })) })
            setDeleting(null)
          }}
        />
      )}
    </div>
  )
}
