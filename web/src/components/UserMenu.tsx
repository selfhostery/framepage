import { useEffect, useRef, useState } from 'react'
import { shownName, useLogout, type User } from '../api/auth'
import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'
import { errorMessage } from '../lib/errors'

export function UserMenu({ user }: { user: User }) {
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
        className="relative grid size-9 place-items-center rounded-full bg-brand text-sm font-bold text-white"
      >
        {[...shownName(user)][0]?.toUpperCase()}
        {user.role === 'admin' && (
          <span aria-hidden="true" className="absolute -right-0.5 -bottom-0.5 size-3 rounded-full border-2 border-bg bg-amber" />
        )}
      </button>
      {open && (
        <div role="menu" className="absolute top-11 right-0 z-40 min-w-56 rounded-xl border border-line bg-surface p-1.5 shadow-xl">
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
          {user.role === 'admin' && (
            <Link
              to="/server"
              role="menuitem"
              onClick={() => setOpen(false)}
              className="mt-1 block w-full rounded-lg px-2.5 py-2 text-left text-sm hover:bg-bg"
            >
              {t('menu.server')}
            </Link>
          )}
          {user.role === 'admin' && (
            <Link
              to="/catalog"
              role="menuitem"
              onClick={() => setOpen(false)}
              className="mt-1 block w-full rounded-lg px-2.5 py-2 text-left text-sm hover:bg-bg"
            >
              {t('menu.catalog')}
            </Link>
          )}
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
