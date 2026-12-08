import { DropdownMenu } from 'radix-ui'
import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'
import { shownName, useLogout, type User } from '../api/auth'
import { errorMessage } from '../lib/errors'

const item = 'block w-full cursor-default rounded-lg px-2.5 py-2 text-left text-sm outline-none data-[disabled]:opacity-60 data-[highlighted]:bg-raised data-[highlighted]:ring-2 data-[highlighted]:ring-focus data-[highlighted]:ring-inset'

/** Up to two initials of the display name; the first letter of the e-mail without one. */
function initials(user: User): string {
  const words = user.displayName?.split(/\s+/).filter(Boolean) ?? []
  const letters = words.length ? words.slice(0, 2).map((w) => [...w][0]) : [[...user.email][0]]
  return letters.join('').toUpperCase()
}

/**
 * The account in the top bar's right corner: a round avatar (with the short
 * name beside it from 1024 px) that opens a menu with who is signed in,
 * Settings, Server settings (administrators) and Sign out.
 */
export function UserMenu({ user }: { user: User }) {
  const { t } = useTranslation()
  const logout = useLogout()
  const name = shownName(user)
  return (
    <DropdownMenu.Root modal={false}>
      <DropdownMenu.Trigger
        aria-label={t('menu.open')}
        className="flex min-h-11 shrink-0 items-center gap-2.5 rounded-full text-sm font-semibold hover:bg-raised/60 data-[state=open]:bg-raised/60 min-[1024px]:pr-3"
      >
        <span className="grid size-11 place-items-center">
          <span aria-hidden="true" className="grid size-9 place-items-center rounded-full bg-raised text-sm font-bold text-text">
            {initials(user)}
          </span>
        </span>
        <span className="hidden max-w-40 truncate min-[1024px]:block">{name}</span>
      </DropdownMenu.Trigger>
      <DropdownMenu.Portal>
        <DropdownMenu.Content
          align="end"
          sideOffset={6}
          collisionPadding={8}
          className="z-50 min-w-56 max-w-[min(20rem,calc(100vw-1rem))] rounded-xl border border-line bg-overlay p-1.5 text-text shadow-xl"
        >
          <div className="border-b border-line px-2.5 pt-1.5 pb-2.5 text-sm">
            <div className="truncate font-bold">{name}</div>
            {user.displayName && <div className="truncate text-xs text-muted">{user.email}</div>}
            <div className="text-xs text-muted">{t(`role.${user.role}`)}</div>
          </div>
          <DropdownMenu.Item asChild className={`${item} mt-1`}>
            <Link to="/settings">{t('menu.settings')}</Link>
          </DropdownMenu.Item>
          {user.role === 'admin' && (
            <DropdownMenu.Item asChild className={`${item} mt-1`}>
              <Link to="/server">{t('nav.server')}</Link>
            </DropdownMenu.Item>
          )}
          <DropdownMenu.Separator className="mx-1 mt-1.5 h-px bg-line" />
          <DropdownMenu.Item
            disabled={logout.isPending}
            // Stay open: a failed sign-out shows its error here.
            onSelect={(e) => {
              e.preventDefault()
              logout.mutate()
            }}
            className={`${item} mt-1`}
          >
            {t('menu.signOut')}
          </DropdownMenu.Item>
          {logout.isError && (
            <p role="alert" className="px-2.5 pt-1 pb-1.5 text-sm font-semibold text-status-drop">
              {errorMessage(t, logout.error)}
            </p>
          )}
        </DropdownMenu.Content>
      </DropdownMenu.Portal>
    </DropdownMenu.Root>
  )
}
