import { useEffect, useState } from 'react'
import { Link, useLocation } from 'react-router'
import { useTranslation } from 'react-i18next'
import { Dialog } from 'radix-ui'
import { Clapperboard, Menu, Search, X } from 'lucide-react'
import { shownName, useLogout, type User } from '../api/auth'
import { errorMessage } from '../lib/errors'
import { SEARCH_INPUT_ID } from '../lib/moviePreview'
import { cn } from '@/lib/utils'
import { isLibraryPath } from '../lib/navPaths'
import { Brand, NavMenu } from './AppNav'
import { Button } from './ui/Button'

const barItem = 'flex min-h-14 flex-col items-center justify-center gap-0.5 text-[11px] font-semibold [&_svg]:size-5'

/** Compact (under 600 px): the bar at the bottom and the drawer behind its Menu button. */
export function BottomBar({ user }: { user: User }) {
  const { t } = useTranslation()
  const path = useLocation().pathname
  const [open, setOpen] = useState(false)
  const library = isLibraryPath(path)
  // The drawer belongs to the phone layout: once the window is wide enough for
  // the rail or the sidebar, it closes, so it never blocks them.
  useEffect(() => {
    const wide = window.matchMedia('(min-width: 600px)')
    const close = () => {
      if (wide.matches) setOpen(false)
    }
    wide.addEventListener('change', close)
    return () => wide.removeEventListener('change', close)
  }, [])
  return (
    <Dialog.Root open={open} onOpenChange={setOpen}>
      <nav
        aria-label={t('nav.quick')}
        className="fixed inset-x-0 bottom-0 z-30 grid grid-cols-3 border-t border-line bg-surface pb-[env(safe-area-inset-bottom,0px)] min-[600px]:hidden"
      >
        <Link to="/" aria-current={library ? 'page' : undefined} className={cn(barItem, library ? 'text-accent-text' : 'text-muted')}>
          <Clapperboard strokeWidth={1.75} aria-hidden="true" />
          {t('nav.movies')}
        </Link>
        <button
          type="button"
          onClick={() => {
            const input = document.getElementById(SEARCH_INPUT_ID)
            input?.focus()
            input?.scrollIntoView({ block: 'nearest' })
          }}
          className={cn(barItem, 'text-muted')}
        >
          <Search strokeWidth={1.75} aria-hidden="true" />
          {t('nav.search')}
        </button>
        <Dialog.Trigger className={cn(barItem, 'text-muted')}>
          <Menu strokeWidth={1.75} aria-hidden="true" />
          {t('nav.menu')}
        </Dialog.Trigger>
      </nav>
      <Dialog.Portal>
        <Dialog.Overlay className="fixed inset-0 z-40 bg-bg/70 backdrop-blur-sm" />
        <Dialog.Content
          aria-describedby={undefined}
          className="fixed inset-y-0 left-0 z-50 flex w-[min(20rem,88vw)] flex-col border-r border-line bg-surface pt-[env(safe-area-inset-top,0px)] shadow-2xl"
        >
          <Dialog.Title className="sr-only">{t('nav.menu')}</Dialog.Title>
          <div className="flex items-center justify-between p-3 pb-2">
            <Brand onNavigate={() => setOpen(false)} />
            <Dialog.Close aria-label={t('nav.menuClose')} className="grid size-11 place-items-center rounded-lg text-muted hover:bg-raised hover:text-text">
              <X strokeWidth={1.75} aria-hidden="true" className="size-5" />
            </Dialog.Close>
          </div>
          <div className="min-h-0 flex-1 overflow-y-auto">
            <NavMenu user={user} touch onNavigate={() => setOpen(false)} />
          </div>
          <AccountActions user={user} onNavigate={() => setOpen(false)} />
        </Dialog.Content>
      </Dialog.Portal>
    </Dialog.Root>
  )
}

/** The account's actions laid out in the drawer (the same ones as the account menu). */
function AccountActions({ user, onNavigate }: { user: User; onNavigate: () => void }) {
  const { t } = useTranslation()
  const logout = useLogout()
  return (
    <div className="space-y-2 border-t border-line p-3 pb-[calc(0.75rem+env(safe-area-inset-bottom,0px))]">
      <div className="px-1 text-sm">
        <div className="truncate font-bold">{shownName(user)}</div>
        {user.displayName && <div className="truncate text-muted">{user.email}</div>}
        <div className="text-muted">{t(`role.${user.role}`)}</div>
      </div>
      <div className="flex gap-2">
        <Link
          to="/settings"
          onClick={onNavigate}
          className="inline-flex min-h-11 flex-1 items-center justify-center rounded-xl bg-raised px-3 text-sm font-bold hover:opacity-90"
        >
          {t('menu.settings')}
        </Link>
        <Button variant="ghost" className="min-h-11 flex-1" disabled={logout.isPending} onClick={() => logout.mutate()}>
          {t('menu.signOut')}
        </Button>
      </div>
      {logout.isError && (
        <p role="alert" className="text-sm font-semibold text-status-drop">
          {errorMessage(t, logout.error)}
        </p>
      )}
    </div>
  )
}
