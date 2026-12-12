import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'
import { SlidersHorizontal } from 'lucide-react'
import type { TrackedType } from '../api/auth'

/**
 * /movies or /series while the user has that type turned off (an old link, a
 * bookmark): says so and leads to Settings → Tracking. The library itself is
 * kept on the server and comes back when the type is turned on.
 */
export function TypeOffPage({ type }: { type: TrackedType }) {
  const { t } = useTranslation()
  return (
    <section aria-labelledby="type-off" className="flex max-w-2xl flex-col gap-4">
      <h1 id="type-off" className="text-fluid-xl font-extrabold tracking-tight text-balance">
        {t(type === 'movie' ? 'tracking.offMovies' : 'tracking.offSeries')}
      </h1>
      <div className="flex flex-col items-start gap-4 rounded-2xl border border-line bg-surface p-5">
        <p className="max-w-prose text-muted">{t('tracking.offText')}</p>
        <Link
          to="/settings/tracking"
          className="inline-flex min-h-10 items-center justify-center gap-2 rounded-xl bg-raised px-4 text-sm font-bold transition-[background-color] duration-150 hover:bg-[color-mix(in_srgb,var(--text)_12%,var(--raised))] active:bg-[color-mix(in_srgb,var(--text)_22%,var(--raised))] motion-reduce:transition-none [@media(any-pointer:coarse)]:min-h-11"
        >
          <SlidersHorizontal aria-hidden="true" strokeWidth={1.75} className="size-4.5" />
          {t('tracking.offAction')}
        </Link>
      </div>
    </section>
  )
}
