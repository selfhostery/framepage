import { useEffect, useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { resetLink, useCreatePasswordReset, type AdminAccount, type PasswordReset } from '../api/admin-accounts'
import { shownName } from '../api/auth'
import { copyText } from '../lib/copy'
import { errorMessage } from '../lib/errors'
import { useReturnFocusOnUnmount } from '../lib/focusReturn'
import { useLocale } from '../lib/useLocale'
import { Button } from './ui/Button'
import { FormError } from './ui/FormError'

/**
 * The administrator makes a one-time link for a user to set a new password:
 * first a question (a new link cancels an earlier one), then the link, shown
 * once with "Copy". The link lives only in this component's state.
 */
export function ResetLinkDialog({ account, onClose }: { account: AdminAccount; onClose: () => void }) {
  const { t } = useTranslation()
  const locale = useLocale()
  const ref = useRef<HTMLDialogElement>(null)
  const code = useRef<HTMLElement>(null)
  const create = useCreatePasswordReset()
  const [made, setMade] = useState<PasswordReset | null>(null)
  const [copy, setCopy] = useState<'idle' | 'done' | 'failed'>('idle')
  useReturnFocusOnUnmount()
  const name = shownName(account)

  useEffect(() => {
    const dialog = ref.current
    if (!dialog) return
    if (!dialog.open) dialog.showModal()
    dialog.querySelector<HTMLButtonElement>('[data-cancel]')?.focus()
    return () => {
      if (dialog.open) dialog.close()
    }
  }, [])
  // Once the link is there, the focus goes to it, so a screen reader reads it.
  useEffect(() => {
    if (made) ref.current?.querySelector<HTMLElement>('[data-link]')?.focus()
  }, [made])

  const link = made ? resetLink(made.token) : ''
  const until = made ? new Intl.DateTimeFormat(locale, { dateStyle: 'medium', timeStyle: 'short' }).format(new Date(made.expiresAt)) : ''

  return (
    <dialog
      ref={ref}
      aria-labelledby="reset-title"
      onCancel={(e) => {
        e.preventDefault()
        // Not while the link is being made: it would be made and never shown.
        if (!create.isPending) onClose()
      }}
      className="m-auto w-[calc(100%-2rem)] max-w-lg rounded-2xl bg-surface p-6 text-text shadow-2xl backdrop:bg-black/55"
    >
      <h2 id="reset-title" className="text-lg font-bold">
        {t('accounts.resetTitle', { name })}
      </h2>
      {!made ? (
        <>
          <p className="mt-2 text-sm text-muted">{t('accounts.resetAsk')}</p>
          <div className="mt-3">
            <FormError>{create.error ? errorMessage(t, create.error) : null}</FormError>
          </div>
          <div className="mt-5 flex flex-wrap justify-end gap-2">
            <Button data-cancel variant="ghost" onClick={onClose} disabled={create.isPending}>
              {t('common.cancel')}
            </Button>
            <Button
              disabled={create.isPending}
              onClick={() =>
                create.mutate(account.id, {
                  onSuccess: (r) => {
                    setMade(r)
                    // The result holds the token: don't leave it in the mutation.
                    create.reset()
                  },
                })
              }
            >
              {create.isPending ? t('accounts.makingLink') : t('accounts.makeLink')}
            </Button>
          </div>
        </>
      ) : (
        <div className="mt-3 flex flex-col gap-3">
          <p className="text-sm">{t('accounts.resetText', { date: until })}</p>
          <p className="text-sm font-semibold">{t('accounts.resetWarning')}</p>
          <div className="flex flex-wrap items-center gap-2">
            <code
              ref={code}
              data-link
              tabIndex={-1}
              aria-label={t('accounts.linkLabel')}
              className="min-w-0 flex-1 rounded-lg bg-bg px-3 py-2 font-mono text-sm break-all outline-none select-all focus-visible:ring-3 focus-visible:ring-focus/50"
            >
              {link}
            </code>
            <Button variant="ghost" onClick={() => void copyText(link, code.current).then((ok) => setCopy(ok ? 'done' : 'failed'))}>
              {copy === 'done' ? `✓ ${t('tokens.copied')}` : t('tokens.copy')}
            </Button>
          </div>
          {copy === 'failed' && (
            <p role="alert" className="text-sm font-semibold text-status-drop">
              {t('accounts.copyFailed')}
            </p>
          )}
          <div className="mt-2 flex justify-end">
            <Button onClick={onClose}>{t('tokens.done')}</Button>
          </div>
        </div>
      )}
    </dialog>
  )
}
