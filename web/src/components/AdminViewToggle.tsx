import { useTranslation } from 'react-i18next'
import { ShieldCheck, ShieldOff } from 'lucide-react'
import { useAdminView, useUpdateMe, type Account } from '../api/auth'
import { errorMessage } from '../lib/errors'
import { useToast } from '../lib/toast'

/**
 * The administrator's view in the top bar, beside the bell (DESIGN.md,
 * Navigation): a toggle button, pressed while the administration is shown.
 * Off, the app shows exactly what an ordinary user sees (useAdminView). The
 * choice is kept in the account, like the language and the theme; it is shown
 * at once, a short message says what it did once the server has kept it, and
 * it goes back, with a message, if the server refuses it. Only an
 * administrator has it, in both states.
 */
export function AdminViewToggle({ account }: { account: Account }) {
  const { t } = useTranslation()
  const toast = useToast()
  const on = useAdminView(account)
  const update = useUpdateMe(account, {
    onSaved: (_saved, patch) => {
      if (patch.adminView !== undefined) toast.show(t(patch.adminView ? 'adminView.switchedOn' : 'adminView.switchedOff'))
    },
    onFailed: (error) => toast.show(t('adminView.failed', { reason: errorMessage(t, error) })),
  })
  const Icon = on ? ShieldCheck : ShieldOff
  return (
    <button
      type="button"
      aria-pressed={on}
      aria-label={t('adminView.label')}
      title={t(on ? 'adminView.on' : 'adminView.off')}
      onClick={() => update.save({ adminView: !on })}
      className={`grid size-11 shrink-0 place-items-center rounded-full cursor-pointer ${
        on ? 'bg-amber/20 text-accent-text hover:bg-amber/30 active:bg-amber/40' : 'text-muted hover:bg-text/10 active:bg-text/20'
      }`}
    >
      <Icon aria-hidden="true" strokeWidth={1.75} className="size-5" />
    </button>
  )
}
