import { useEffect, useState } from 'react'
import { Link, useLocation } from 'react-router'
import { useTranslation } from 'react-i18next'
import { Dialog } from 'radix-ui'
import { Book, BookOpen, Clapperboard, House, Menu, Search, Tv, X } from 'lucide-react'
import { hasLibraryType, type Account } from '../api/auth'
import { focusSearch } from '../lib/search'
import { cn } from '@/lib/utils'
import { isBooksPath, isHomePath, isLibraryPath, isMangaPath, isSeriesPath } from '../lib/navPaths'
import { Brand, NavMenu } from './AppNav'

const barItem = 'flex min-h-14 flex-col items-center justify-center gap-0.5 text-[11px] font-semibold [&_svg]:size-5'

/** Compact (under 600 px): the bar at the bottom and the drawer behind its Menu button. */
export function BottomBar({ account }: { account: Account }) {
  const { t } = useTranslation()
  const path = useLocation().pathname
  const [open, setOpen] = useState(false)
  const home = isHomePath(path)
  const library = isLibraryPath(path)
  const series = isSeriesPath(path)
  const books = isBooksPath(path)
  const manga = isMangaPath(path)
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
        className={cn(
          'fixed inset-x-0 bottom-0 z-30 grid border-t border-line bg-surface pb-[env(safe-area-inset-bottom,0px)] min-[600px]:hidden',
          // Home, Search and Menu, and one item per type the user's library holds.
          ['grid-cols-4', 'grid-cols-5', 'grid-cols-6', 'grid-cols-7'][account.libraryTypes.length - 1],
        )}
      >
        <Link to="/" aria-current={home ? 'page' : undefined} className={cn(barItem, home ? 'text-accent-text' : 'text-muted')}>
          <House strokeWidth={1.75} aria-hidden="true" />
          {t('nav.home')}
        </Link>
        {hasLibraryType(account, 'movie') && (
          <Link to="/movies" aria-current={library ? 'page' : undefined} className={cn(barItem, library ? 'text-accent-text' : 'text-muted')}>
            <Clapperboard strokeWidth={1.75} aria-hidden="true" />
            {t('nav.movies')}
          </Link>
        )}
        {hasLibraryType(account, 'series') && (
          <Link to="/series" aria-current={series ? 'page' : undefined} className={cn(barItem, series ? 'text-accent-text' : 'text-muted')}>
            <Tv strokeWidth={1.75} aria-hidden="true" />
            {t('nav.seriesShort')}
          </Link>
        )}
        {hasLibraryType(account, 'book') && (
          <Link to="/books" aria-current={books ? 'page' : undefined} className={cn(barItem, books ? 'text-accent-text' : 'text-muted')}>
            <Book strokeWidth={1.75} aria-hidden="true" />
            {t('nav.books')}
          </Link>
        )}
        {hasLibraryType(account, 'manga') && (
          <Link to="/manga" aria-current={manga ? 'page' : undefined} className={cn(barItem, manga ? 'text-accent-text' : 'text-muted')}>
            <BookOpen strokeWidth={1.75} aria-hidden="true" />
            {t('nav.manga')}
          </Link>
        )}
        <button
          type="button"
          onClick={focusSearch}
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
            <NavMenu account={account} touch onNavigate={() => setOpen(false)} />
          </div>
        </Dialog.Content>
      </Dialog.Portal>
    </Dialog.Root>
  )
}
