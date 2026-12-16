import type { ComponentType, ReactNode } from 'react'
import { Link, useLocation } from 'react-router'
import { useTranslation } from 'react-i18next'
import { BookOpen, Book, Clapperboard, House, LayoutGrid, ServerCog, Tv, UserCog, Users, type LucideProps } from 'lucide-react'
import { useCatalogTotals } from '../api/admin-catalog'
import { hasLibraryType, useAdminView, type Account } from '../api/auth'
import { cn } from '@/lib/utils'
import { isBooksPath, isHomePath, isLibraryPath, isMangaPath, isSeriesPath } from '../lib/navPaths'
import { activeNavClass } from '../lib/navStyles'
import { Logo } from './Logo'

type Icon = ComponentType<LucideProps>

const activeClass = activeNavClass

// narrowIcon: on a very narrow phone only the logo, so the search beside it keeps room for its hint.
function Brand({ onNavigate, iconOnly, narrowIcon }: { onNavigate?: () => void; iconOnly?: boolean; narrowIcon?: boolean }) {
  return (
    <Link to="/" onClick={onNavigate} aria-label={iconOnly || narrowIcon ? 'Framepage' : undefined} className="flex items-center gap-2.5 rounded-lg px-2 py-1 text-lg font-extrabold tracking-tight">
      <Logo size={30} />
      {!iconOnly && <span className={narrowIcon ? 'max-[420px]:hidden' : undefined}>Framepage</span>}
    </Link>
  )
}

function itemClass(active: boolean, touch: boolean, extra?: string) {
  return cn(
    'flex w-full items-center gap-3 rounded-lg px-3 text-sm font-semibold [&_svg]:size-5 [&_svg]:shrink-0',
    touch ? 'h-11' : 'h-10 [@media(pointer:coarse)]:h-11',
    active ? activeClass : 'text-muted hover:bg-raised hover:text-text',
    extra,
  )
}

function NavItem({ to, icon: I, active, touch, onNavigate, indent, children, count }: {
  to: string
  icon: Icon
  active: boolean
  touch: boolean
  onNavigate?: () => void
  indent?: boolean
  children: ReactNode
  count?: number
}) {
  return (
    <Link to={to} onClick={onNavigate} aria-current={active ? 'page' : undefined} className={itemClass(active, touch, indent ? 'pl-9' : undefined)}>
      <I strokeWidth={1.75} aria-hidden="true" />
      <span className="min-w-0 flex-1 truncate">{children}</span>
      {count !== undefined && <span className="text-xs font-medium tabular-nums text-muted">{count}</span>}
    </Link>
  )
}

function GroupTitle({ id, children }: { id: string; children: ReactNode }) {
  return (
    <div id={id} className="px-3 pb-1 text-[11px] font-bold tracking-wider text-muted uppercase">
      {children}
    </div>
  )
}

/** The administrator's group: its own component so the totals are only asked for by an administrator. */
function AdminGroup({ path, touch, onNavigate }: { path: string; touch: boolean; onNavigate?: () => void }) {
  const { t } = useTranslation()
  const totals = useCatalogTotals()
  return (
    <div role="group" aria-labelledby="nav-admin" className="mt-5">
      <GroupTitle id="nav-admin">{t('nav.administration')}</GroupTitle>
      <ul className="space-y-0.5">
        <li>
          <div className={cn(itemClass(false, touch), 'text-text')}>
            <LayoutGrid strokeWidth={1.75} aria-hidden="true" />
            <span>{t('nav.catalog')}</span>
          </div>
          <ul className="space-y-0.5">
            <li>
              <NavItem to="/catalog" icon={Clapperboard} indent active={path === '/catalog'} touch={touch} onNavigate={onNavigate} count={totals.movies}>
                {t('nav.movies')}
              </NavItem>
            </li>
            <li>
              <NavItem to="/catalog/people" icon={Users} indent active={path === '/catalog/people'} touch={touch} onNavigate={onNavigate} count={totals.people}>
                {t('nav.people')}
              </NavItem>
            </li>
            <li>
              <NavItem to="/catalog/series" icon={Tv} indent active={path === '/catalog/series'} touch={touch} onNavigate={onNavigate} count={totals.series}>
                {t('nav.series')}
              </NavItem>
            </li>
            <li>
              <NavItem to="/catalog/books" icon={Book} indent active={path === '/catalog/books'} touch={touch} onNavigate={onNavigate} count={totals.books}>
                {t('nav.books')}
              </NavItem>
            </li>
            <li>
              <NavItem to="/catalog/manga" icon={BookOpen} indent active={path === '/catalog/manga'} touch={touch} onNavigate={onNavigate} count={totals.manga}>
                {t('nav.manga')}
              </NavItem>
            </li>
          </ul>
        </li>
        <li>
          <NavItem to="/users" icon={UserCog} active={path === '/users'} touch={touch} onNavigate={onNavigate}>
            {t('nav.users')}
          </NavItem>
        </li>
        <li>
          <NavItem to="/server" icon={ServerCog} active={path === '/server'} touch={touch} onNavigate={onNavigate}>
            {t('nav.server')}
          </NavItem>
        </li>
      </ul>
    </div>
  )
}

/** The whole menu: the sidebar on a wide screen and the content of the drawer on a phone. */
export function NavMenu({ account, touch = false, onNavigate }: { account: Account; touch?: boolean; onNavigate?: () => void }) {
  const { t } = useTranslation()
  const path = useLocation().pathname
  const admin = useAdminView(account)
  return (
    <nav aria-label={t('nav.label')} className="px-3 pb-3">
      <ul className="mb-4">
        <li>
          <NavItem to="/" icon={House} active={isHomePath(path)} touch={touch} onNavigate={onNavigate}>
            {t('nav.home')}
          </NavItem>
        </li>
      </ul>
      <div role="group" aria-labelledby="nav-library">
        <GroupTitle id="nav-library">{t('nav.library')}</GroupTitle>
        <ul className="space-y-0.5">
          {/* A type that is not in the library (turned off in Settings → Library) has no item. */}
          {hasLibraryType(account, 'movie') && (
            <li>
              <NavItem to="/movies" icon={Clapperboard} active={isLibraryPath(path)} touch={touch} onNavigate={onNavigate}>
                {t('nav.movies')}
              </NavItem>
            </li>
          )}
          {hasLibraryType(account, 'series') && (
            <li>
              <NavItem to="/series" icon={Tv} active={isSeriesPath(path)} touch={touch} onNavigate={onNavigate}>
                {t('nav.series')}
              </NavItem>
            </li>
          )}
          {hasLibraryType(account, 'book') && (
            <li>
              <NavItem to="/books" icon={Book} active={isBooksPath(path)} touch={touch} onNavigate={onNavigate}>
                {t('nav.books')}
              </NavItem>
            </li>
          )}
          {hasLibraryType(account, 'manga') && (
            <li>
              <NavItem to="/manga" icon={BookOpen} active={isMangaPath(path)} touch={touch} onNavigate={onNavigate}>
                {t('nav.manga')}
              </NavItem>
            </li>
          )}
        </ul>
      </div>
      {admin && <AdminGroup path={path} touch={touch} onNavigate={onNavigate} />}
    </nav>
  )
}

/** Expanded (1024 px and wider): the full sidebar. */
export function Sidebar({ account }: { account: Account }) {
  return (
    <aside className="sticky top-0 z-30 hidden h-dvh w-62 shrink-0 flex-col border-r border-line bg-surface lg:flex">
      <div className="p-3 pb-4">
        <Brand />
      </div>
      <div className="min-h-0 flex-1 overflow-y-auto">
        <NavMenu account={account} />
      </div>
    </aside>
  )
}

/** A rail label longer than this (in characters) is set in a smaller type. */
const LONG_RAIL_LABEL = 9

/**
 * A label under a rail icon. The rail is narrow, so a long word is set in a
 * smaller type to stay whole; only if it still doesn't fit does it wrap inside
 * the item instead of running out of it (hyphenated where the browser knows
 * the language, else broken anywhere).
 */
function RailLabel({ children }: { children: string }) {
  // A long word is set smaller instead of being broken in the middle; the others keep the size.
  const long = children.length > LONG_RAIL_LABEL
  return <span className={cn('w-full text-center leading-tight hyphens-auto [overflow-wrap:anywhere]', long && 'text-[9px] tracking-tight')}>{children}</span>
}

/**
 * A rail item. Its short label may break with a soft hyphen, which would end up
 * in the link's name (voice control, screen readers): the name is the full label.
 */
function RailItem({ to, icon: I, active, label, children }: { to: string; icon: Icon; active: boolean; label: string; children: string }) {
  return (
    <Link
      to={to}
      aria-label={label}
      aria-current={active ? 'page' : undefined}
      className={cn('flex min-h-11 w-full flex-col items-center gap-1 rounded-lg px-0.5 py-2 text-[11px] font-semibold [&_svg]:size-5', active ? activeClass : 'text-muted hover:bg-raised hover:text-text')}
    >
      <I strokeWidth={1.75} aria-hidden="true" />
      <RailLabel>{children}</RailLabel>
    </Link>
  )
}

/** Medium (600 to 1023 px): the icon rail. */
export function Rail({ account }: { account: Account }) {
  const { t } = useTranslation()
  const path = useLocation().pathname
  const admin = useAdminView(account)
  return (
    <aside className="sticky top-0 z-30 hidden h-dvh w-19 shrink-0 flex-col items-center border-r border-line bg-surface min-[600px]:flex lg:hidden">
      <div className="py-3">
        <Brand iconOnly />
      </div>
      <nav aria-label={t('nav.label')} className="min-h-0 w-full flex-1 overflow-y-auto px-1">
        <ul className="space-y-0.5">
          <li>
            <RailItem to="/" icon={House} active={isHomePath(path)} label={t('nav.home')}>
              {t('nav.home')}
            </RailItem>
          </li>
          {hasLibraryType(account, 'movie') && (
            <li>
              <RailItem to="/movies" icon={Clapperboard} active={isLibraryPath(path)} label={t('nav.movies')}>
                {t('nav.movies')}
              </RailItem>
            </li>
          )}
          {hasLibraryType(account, 'series') && (
            <li>
              <RailItem to="/series" icon={Tv} active={isSeriesPath(path)} label={t('nav.series')}>
                {t('nav.seriesShort')}
              </RailItem>
            </li>
          )}
          {hasLibraryType(account, 'book') && (
            <li>
              <RailItem to="/books" icon={Book} active={isBooksPath(path)} label={t('nav.books')}>
                {t('nav.books')}
              </RailItem>
            </li>
          )}
          {hasLibraryType(account, 'manga') && (
            <li>
              <RailItem to="/manga" icon={BookOpen} active={isMangaPath(path)} label={t('nav.manga')}>
                {t('nav.manga')}
              </RailItem>
            </li>
          )}
        </ul>
        {admin && (
          <div className="mt-3 border-t border-line pt-3">
            <div role="group" aria-labelledby="rail-admin">
              <div id="rail-admin" className="flex flex-col items-center gap-0.5 pb-1 text-[10px] font-bold tracking-wider text-muted uppercase">
                <LayoutGrid strokeWidth={1.75} aria-hidden="true" className="size-4" />
                {t('nav.catalog')}
              </div>
              <ul className="space-y-0.5">
                <li>
                  <RailItem to="/catalog" icon={Clapperboard} active={path === '/catalog'} label={`${t('nav.catalog')}: ${t('nav.movies')}`}>
                    {t('nav.movies')}
                  </RailItem>
                </li>
                <li>
                  <RailItem to="/catalog/people" icon={Users} active={path === '/catalog/people'} label={`${t('nav.catalog')}: ${t('nav.people')}`}>
                    {t('nav.people')}
                  </RailItem>
                </li>
                <li>
                  <RailItem to="/catalog/series" icon={Tv} active={path === '/catalog/series'} label={`${t('nav.catalog')}: ${t('nav.series')}`}>
                    {t('nav.seriesShort')}
                  </RailItem>
                </li>
                <li>
                  <RailItem to="/catalog/books" icon={Book} active={path === '/catalog/books'} label={`${t('nav.catalog')}: ${t('nav.books')}`}>
                    {t('nav.books')}
                  </RailItem>
                </li>
                <li>
                  <RailItem to="/catalog/manga" icon={BookOpen} active={path === '/catalog/manga'} label={`${t('nav.catalog')}: ${t('nav.manga')}`}>
                    {t('nav.manga')}
                  </RailItem>
                </li>
              </ul>
            </div>
            <ul className="mt-3 border-t border-line pt-3">
              <li>
                <RailItem to="/users" icon={UserCog} active={path === '/users'} label={t('nav.users')}>
                  {t('nav.usersShort')}
                </RailItem>
              </li>
              <li>
                <RailItem to="/server" icon={ServerCog} active={path === '/server'} label={t('nav.server')}>
                  {t('nav.serverShort')}
                </RailItem>
              </li>
            </ul>
          </div>
        )}
      </nav>
    </aside>
  )
}

export { Brand }
