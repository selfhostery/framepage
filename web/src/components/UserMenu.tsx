import { useEffect, useRef, useState } from 'react'
import { shownName, useLogout, type User } from '../api/auth'
import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'
import { errorMessage } from '../lib/errors'

/**
 * The account at the bottom of the sidebar. `sidebar` shows the name and role
 * next to the avatar; `avatar` (the icon rail) only the avatar. The menu opens
 * upward over the page.
 */
export function UserMenu({ user, variant = 'avatar' }: { user: User; variant?: 'avatar' | 'sidebar' }) {
  const { t } = useTranslation()
  const [open, setOpen] = useState(false)
  const ref = useRef<HTMLDivElement>(null)
  const buttonRef = useRef<HTMLButtonElement>(null)
  const logout = useLogout()

  useEffect(() => {
    if (!open) return
    const onDown = (e: MouseEvent) => {
      if (!ref.current?.contains(e.target as Node)) setOpen(false)
    }
    const onKey = (e: KeyboardEvent) => {
      if (e.key !== 'Escape') return
      setOpen(false)
      // The focused item disappears with the menu; give focus back to the button.
      buttonRef.current?.focus()
    }
    document.addEventListener('mousedown', onDown)
    document.addEventListener('keydown', onKey)
    return () => {
      document.removeEventListener('mousedown', onDown)
      document.removeEventListener('keydown', onKey)
    }
  }, [open])

  return (
    <div ref={ref} className="relative">
      <button
        ref={buttonRef}
        type="button"
        aria-label={t('menu.open')}
        aria-haspopup="menu"
        aria-expanded={open}
        onClick={() => setOpen((o) => !o)}
        className={
          variant === 'sidebar'
            ? 'flex w-full items-center gap-3 rounded-lg p-2 text-left hover:bg-raised'
            : 'grid size-11 place-items-center rounded-lg hover:bg-raised'
        }
      >
        <span className="relative grid size-9 shrink-0 place-items-center rounded-full bg-brand text-sm font-bold text-white">
          {[...shownName(user)][0]?.toUpperCase()}
          {user.role === 'admin' && (
            <span aria-hidden="true" className="absolute -right-0.5 -bottom-0.5 size-3 rounded-full border-2 border-surface bg-amber" />
          )}
        </span>
        {variant === 'sidebar' && (
          <span className="min-w-0 flex-1 text-sm">
            <span className="block truncate font-semibold">{shownName(user)}</span>
            <span className="block truncate text-xs text-muted">{t(`role.${user.role}`)}</span>
          </span>
        )}
      </button>
      {open && (
        <div role="menu" className="absolute bottom-full left-0 z-40 mb-2 min-w-56 rounded-xl border border-line bg-surface p-1.5 shadow-xl">
          <div className="max-w-72 border-b border-line px-2.5 pt-1.5 pb-2.5 text-sm">
            <div className="truncate font-bold">
              {shownName(user)}
            </div>
            {user.displayName && (
              <div className="truncate text-muted">
                {user.email}
              </div>
            )}
            <div className="text-muted">
              {t(`role.${user.role}`)}
            </div>
          </div>
          <Link
            to="/settings"
            role="menuitem"
            onClick={() => setOpen(false)}
            className="mt-1 block w-full rounded-lg px-2.5 py-2 text-left text-sm hover:bg-bg"
          >
            {t('menu.settings')}
          </Link>
          <button
            type="button"
            role="menuitem"
            disabled={logout.isPending}
            onClick={() => logout.mutate()}
            className="mt-1 w-full rounded-lg px-2.5 py-2 text-left text-sm hover:bg-bg"
          >
            {t('menu.signOut')}
          </button>
          {logout.isError && (
            <p role="alert" className="px-2.5 pt-1 pb-1.5 text-sm font-semibold text-status-drop">
              {errorMessage(t, logout.error)}
            </p>
          )}
        </div>
      )}
    </div>
  )
}
