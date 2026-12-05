import { useTranslation } from 'react-i18next'
import { useMe, useSetupStatus } from '../api/auth'
import tmdbLogo from '../assets/tmdb-logo.svg'
import { cn } from '../lib/utils'

const REPOSITORY = 'https://github.com/selfhostery/framepage'
const TMDB_SITE = 'https://www.themoviedb.org'

/**
 * The footer under every page (DESIGN.md, Footer): "Powered by Framepage" with
 * the server's version (told to signed-in users only), and, once the
 * administrator has added a TMDB key, the attribution TMDB's terms ask for: their
 * logo (smaller than Framepage's own marks) and their notice. Everything comes from
 * the setup status the app loads when it starts: no request of its own.
 * `compact` is the sign-in screens' variant: centered, under the card.
 */
export function AppFooter({ compact = false, className }: { compact?: boolean; className?: string }) {
  const { t } = useTranslation()
  const { data } = useSetupStatus()
  // The version only while someone is signed in, also before a refreshed status arrives after signing out.
  const { data: me } = useMe()
  const version = me ? data?.version : null
  return (
    <footer
      className={cn(
        'flex flex-col gap-1 text-xs text-muted',
        compact ? 'items-center text-center' : 'min-[600px]:flex-row min-[600px]:items-center min-[600px]:justify-between min-[600px]:gap-6',
        className,
      )}
    >
      {data?.tmdb && (
        <div className={cn('flex flex-col', compact ? 'items-center' : 'min-[600px]:flex-row min-[600px]:items-center min-[600px]:gap-3')}>
          <a href={TMDB_SITE} target="_blank" rel="noopener noreferrer" className="inline-flex min-h-11 w-fit shrink-0 items-center rounded-sm">
            {/* TMDB's own logo, unchanged (their terms); its colours read on both themes. */}
            <img src={tmdbLogo} alt={t('footer.tmdb')} width={94} height={12} className="block h-3 w-auto" />
          </a>
          <p className="max-w-[65ch] text-pretty">{t('footer.tmdbNotice')}</p>
        </div>
      )}
      <p className="flex shrink-0 items-center gap-1.5 whitespace-nowrap">
        <a href={REPOSITORY} target="_blank" rel="noopener noreferrer" className="inline-flex min-h-11 items-center font-semibold text-text hover:underline">
          {t('footer.poweredBy')}
        </a>
        {version && (
          <>
            <span aria-hidden="true">·</span>
            <span className="tabular-nums">
              <span className="sr-only">{t('footer.version')} </span>
              {version}
            </span>
          </>
        )}
      </p>
    </footer>
  )
}
