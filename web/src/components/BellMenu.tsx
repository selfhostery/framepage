import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'
import { Popover } from 'radix-ui'
import { Bell as BellIcon, Link2, Sparkles } from 'lucide-react'
import { useBell, type Bell } from '../api/media'
import { useLocale } from '../lib/useLocale'

/** The biggest number the badge spells out. */
const BADGE_MAX = 99

/**
 * The bell in the top bar, at every size (docs/media-servers.md, Screens):
 * the number of things waiting for the user's decision, and a list of them —
 * the titles with suggestions from Plex (each opens its page, where the
 * suggestion is accepted or declined) and the notifications. No banner, no
 * e-mail, no push.
 */
export function BellMenu() {
  const { t } = useTranslation()
  const bell = useBell(useLocale())
  const [open, setOpen] = useState(false)
  const count = bell.data?.count ?? 0
  return (
    <Popover.Root open={open} onOpenChange={setOpen}>
      <Popover.Trigger
        aria-label={count > 0 ? t('bell.openWaiting', { count }) : t('bell.open')}
        className="relative grid size-11 shrink-0 place-items-center rounded-full cursor-pointer hover:bg-text/10 active:bg-text/20 data-[state=open]:bg-text/10"
      >
        <BellIcon aria-hidden="true" strokeWidth={1.75} className="size-5" />
        {count > 0 && (
          <span
            aria-hidden="true"
            className="absolute top-1 right-0.5 grid h-[19px] min-w-[19px] place-items-center rounded-full border-2 border-bg bg-amber px-1 text-[11px] font-extrabold text-[#071a33] tabular-nums"
          >
            {count > BADGE_MAX ? `${BADGE_MAX}+` : count}
          </span>
        )}
      </Popover.Trigger>
      <Popover.Portal>
        <Popover.Content
          align="end"
          sideOffset={6}
          collisionPadding={8}
          aria-label={t('bell.title')}
          className="z-50 w-[min(24rem,calc(100vw-1rem))] overflow-hidden rounded-xl border border-line bg-overlay text-text shadow-xl"
        >
          <div className="flex items-baseline justify-between gap-3 border-b border-line px-4 pt-3.5 pb-2.5">
            <h2 className="text-[15px] font-bold">{t('bell.title')}</h2>
            {bell.data && <span className="text-sm text-muted tabular-nums">{count > 0 ? count : t('bell.none')}</span>}
          </div>
          {bell.data ? (
            <BellItems bell={bell.data} onPick={() => setOpen(false)} />
          ) : (
            // Nothing read yet: on its way, or it failed (the query tries again by itself).
            <p role="status" className="px-4 py-7 text-center text-sm text-muted">
              {bell.isError ? t('bell.failed') : t('bell.loading')}
            </p>
          )}
        </Popover.Content>
      </Popover.Portal>
    </Popover.Root>
  )
}

function BellItems({ bell, onPick }: { bell: Bell; onPick: () => void }) {
  const { t } = useTranslation()
  const { titles, recent } = bell.suggestions
  if (titles === 0 && bell.notifications.length === 0) return <p className="px-4 py-7 text-center text-sm text-muted">{t('bell.empty')}</p>
  const icon = 'grid size-9 shrink-0 place-items-center rounded-[10px] bg-amber/20 text-accent-text'
  return (
    <div className="max-h-[min(28rem,70dvh)] overflow-y-auto">
      {bell.notifications.map((n) => (
        <div key={n.id} className="flex gap-3 border-b border-line px-4 py-3.5">
          <span className={icon}>
            <Link2 aria-hidden="true" strokeWidth={1.75} className="size-5" />
          </span>
          <p className="text-sm font-bold">{t(n.kind === 'link_offer' ? 'bell.linkOffer' : 'bell.syncReady')}</p>
        </div>
      ))}
      {titles > 0 && (
        <div className="flex gap-3 px-4 pt-3.5 pb-2">
          <span className={icon}>
            <Sparkles aria-hidden="true" strokeWidth={1.75} className="size-5" />
          </span>
          <div className="min-w-0">
            <p className="text-sm font-bold">{t('bell.plex', { count: titles })}</p>
            <p className="mt-0.5 text-[13px] text-muted">{t('bell.plexHint')}</p>
          </div>
        </div>
      )}
      {recent.length > 0 && (
        <ul className="px-2 pb-2">
          {recent.map((r) => (
            <li key={r.id}>
              <Link
                to={r.type === 'series' ? `/series/${r.id}` : `/movies/${r.id}`}
                onClick={onPick}
                className="flex min-h-11 items-center gap-2 rounded-lg py-2 pr-2.5 pl-[3.25rem] text-sm hover:bg-raised"
              >
                <span className="min-w-0 truncate font-semibold">{r.title}</span>
                {r.year !== null && <span className="shrink-0 text-muted tabular-nums">{r.year}</span>}
              </Link>
            </li>
          ))}
          {titles > recent.length && <li className="py-1.5 pr-2.5 pl-[3.25rem] text-[13px] text-muted">{t('bell.more', { count: titles - recent.length })}</li>}
        </ul>
      )}
    </div>
  )
}
