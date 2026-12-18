import { useTranslation } from 'react-i18next'
import { CircleCheck, LoaderCircle, RefreshCw } from 'lucide-react'
import type { FirstRead } from '../api/media'
import { useLocale } from '../lib/useLocale'

// Spelled out so TypeScript checks that every key exists.
const FIRST_READ_STEPS = {
  waiting: 'media.firstRead.waiting',
  servers: 'media.firstRead.servers',
  libraries: 'media.firstRead.libraries',
  matching: 'media.firstRead.matching',
  watched: 'media.firstRead.watched',
  details: 'media.firstRead.details',
} as const satisfies Record<FirstRead['step'], string>

/** The phases the import page lists, and the phase each step of the read belongs to. */
const PHASES = ['plexImport.phase.libraries', 'plexImport.phase.matching', 'plexImport.phase.watched', 'plexImport.phase.details'] as const
const PHASE_OF: Record<FirstRead['step'], number> = { waiting: 0, servers: 0, libraries: 0, matching: 1, watched: 2, details: 3 }

/**
 * "Reading Plex: 1,200 of 3,400": how far an account's read got, with a bar;
 * with `phases`, the four phases of the read under it (the import page).
 * The user may leave the page meanwhile. null: a read without counts.
 */
export function PlexReadProgress({ progress: p, phases = false, note = true }: { progress: FirstRead | null; phases?: boolean; note?: boolean }) {
  const { t } = useTranslation()
  const number = new Intl.NumberFormat(useLocale())
  const counted = p !== null && p.total > 0
  const pct = counted ? Math.min(100, Math.round((p.done / p.total) * 100)) : null
  const head = p === null ? t('media.firstRead.waiting') : t(FIRST_READ_STEPS[p.step], { done: number.format(p.done), total: number.format(p.total) })
  const at = p === null ? 0 : PHASE_OF[p.step]
  return (
    <div role="group" aria-label={t('media.firstRead')} className="flex flex-col gap-2.5">
      <div className="flex items-baseline justify-between gap-3">
        <b className="flex items-center gap-2 tabular-nums">
          {pct === null && <LoaderCircle aria-hidden="true" className="size-4 shrink-0 motion-safe:animate-spin" />}
          {head}
        </b>
        {pct !== null && <span className="text-sm text-muted tabular-nums">{pct}%</span>}
      </div>
      <div
        role="progressbar"
        aria-label={head}
        aria-valuemin={0}
        aria-valuemax={counted ? p.total : undefined}
        aria-valuenow={counted ? p.done : undefined}
        aria-valuetext={counted ? undefined : head}
        aria-busy={counted ? undefined : true}
        data-indeterminate={counted ? undefined : ''}
        className="h-2 overflow-hidden rounded-full bg-raised"
      >
        <div
          className={pct === null ? 'indeterminate-bar h-full w-1/3 rounded-full bg-amber' : 'h-full rounded-full bg-amber transition-[width] duration-500 ease-out motion-reduce:transition-none'}
          style={pct === null ? undefined : { width: `${pct}%` }}
        />
      </div>
      {phases && (
        <ol aria-label={t('plexImport.phases')} className="mt-1.5 flex flex-col gap-2 text-sm">
          {PHASES.map((key, i) => (
            <li key={key} aria-current={i === at ? 'step' : undefined} className={`flex items-center gap-2.5 ${i < at ? 'text-text' : i === at ? 'font-bold text-text' : 'text-muted'}`}>
              {i < at ? (
                <CircleCheck aria-hidden="true" className="size-4 shrink-0 text-status-done" />
              ) : i === at ? (
                <RefreshCw aria-hidden="true" className="size-4 shrink-0 motion-safe:animate-spin" />
              ) : (
<span aria-hidden="true" className="inline-block w-4 text-center before:content-['·']" />
              )}
              {t(key)}
            </li>
          ))}
        </ol>
      )}
      {note && <p className="text-sm text-muted">{t('media.firstRead.text')}</p>}
    </div>
  )
}
