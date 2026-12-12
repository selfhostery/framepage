import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'
import type { TrackedType } from '../api/auth'

/**
 * In place of Mine on the page of a title whose type the user has turned off
 * (Settings → Tracking): the page opens as usual, but nothing of the library
 * changes for it (the server refuses it too). What the library has stays.
 */
export function NotTrackedNote({ type }: { type: TrackedType }) {
  const { t } = useTranslation()
  return (
    <p className="rounded-2xl border border-line bg-surface p-5 text-sm text-muted">
      {t(type === 'movie' ? 'tracking.notTrackedMovies' : 'tracking.notTrackedSeries')}{' '}
      <Link to="/settings/tracking" className="font-semibold text-text underline underline-offset-2 hover:text-amber">
        {t('tracking.turnOn')}
      </Link>
    </p>
  )
}
