import { useId, useRef, useState, type KeyboardEvent } from 'react'
import { useTranslation } from 'react-i18next'
import { ChevronDown, ExternalLink, Server } from 'lucide-react'
import { SERVER_FILTERS, type OnServer, type ServerFilter } from '../api/catalog'
import { cn } from '../lib/utils'

const PILL =
  'inline-flex min-h-9 items-center gap-2 rounded-full border border-status-done/40 bg-status-done/12 px-3 py-1.5 text-[13px] font-bold text-text hover:border-status-done [@media(pointer:coarse)]:min-h-11'

/** Only web addresses are links, whatever the server answered. */
function safe(url: string): string | undefined {
  return /^https?:\/\//i.test(url) ? url : undefined
}

function ServerLink({ server, children, className }: { server: OnServer; children: React.ReactNode; className?: string }) {
  const { t } = useTranslation()
  const app = t(`server.app.${server.kind}`)
  return (
    <a href={safe(server.url)} target="_blank" rel="noopener noreferrer" className={className}>
      {children}
      <span className="sr-only">{t('server.opensIn', { name: server.name, app })}</span>
    </a>
  )
}

/**
 * "On your server" in a title's Mine card: one link that opens the title in the
 * server's own web app; with several servers a button that opens a short list
 * of their names, each a link. Nothing when the title is on none.
 */
export function OnYourServer({ servers }: { servers: OnServer[] }) {
  const { t } = useTranslation()
  const [open, setOpen] = useState(false)
  const button = useRef<HTMLButtonElement>(null)
  const box = useRef<HTMLDivElement>(null)
  const listId = useId()
  if (servers.length === 0) return null
  const [only] = servers
  if (servers.length === 1 && only) {
    return (
      <div>
        <ServerLink server={only} className={PILL}>
          <Server aria-hidden="true" strokeWidth={2} className="size-4 text-status-done" />
          {t('server.on')}
          <ExternalLink aria-hidden="true" strokeWidth={2} className="size-3.5 text-muted" />
        </ServerLink>
      </div>
    )
  }
  // Escape closes the list; the focus returns to the button when it was inside.
  const onKeyDown = (e: KeyboardEvent) => {
    if (e.key !== 'Escape' || !open) return
    e.stopPropagation()
    if (box.current?.contains(document.activeElement)) button.current?.focus()
    setOpen(false)
  }
  return (
    <div ref={box} onKeyDown={onKeyDown} className="flex flex-col items-start gap-2">
      <button type="button" ref={button} aria-expanded={open} aria-controls={listId} onClick={() => setOpen(!open)} className={cn(PILL, 'cursor-pointer')}>
        <Server aria-hidden="true" strokeWidth={2} className="size-4 text-status-done" />
        {t('server.on')}
        <ChevronDown aria-hidden="true" strokeWidth={2} className={cn('size-4 text-muted transition-transform motion-reduce:transition-none', open && 'rotate-180')} />
      </button>
      {open && (
        <ul id={listId} aria-label={t('server.pick')} className="flex w-full flex-col rounded-xl border border-line bg-raised p-1">
          {servers.map((s) => (
            <li key={`${s.kind}:${s.url}`}>
              <ServerLink
                server={s}
                className="flex min-h-9 items-center justify-between gap-3 rounded-lg px-3 py-1.5 text-sm font-semibold hover:bg-surface [@media(pointer:coarse)]:min-h-11"
              >
                <span className="min-w-0 break-words">{s.name}</span>
                <ExternalLink aria-hidden="true" strokeWidth={2} className="size-3.5 shrink-0 text-muted" />
              </ServerLink>
            </li>
          ))}
        </ul>
      )}
    </div>
  )
}

const SERVER_TEXT = {
  any: 'server.filterAny',
  yes: 'server.filterOn',
  no: 'server.filterOff',
} as const

/** The library's server filter: any server, on my server, not on my server. A segmented control like the categories. */
export function ServerFilterControl({ value, onChange }: { value: ServerFilter; onChange: (v: ServerFilter) => void }) {
  const { t } = useTranslation()
  return (
    // On a phone: the full width, three equal parts, a long text wraps. Wider: one row.
    <div className="w-full sm:w-auto">
      <div role="group" aria-label={t('server.filter')} className="grid w-full grid-cols-3 gap-0.5 rounded-xl bg-raised p-1 sm:inline-flex sm:w-auto">
        {SERVER_FILTERS.map((v) => (
          <button
            key={v}
            type="button"
            aria-pressed={value === v}
            onClick={() => onChange(v)}
            className={cn(
              'inline-flex min-h-9 cursor-pointer items-center justify-center gap-1.5 rounded-lg px-2 py-1.5 text-center text-sm leading-tight font-semibold sm:px-3 sm:whitespace-nowrap [@media(pointer:coarse)]:min-h-11',
              value === v ? 'bg-surface text-text shadow-sm' : 'text-muted hover:text-text',
            )}
          >
            {v === 'yes' && <Server aria-hidden="true" strokeWidth={2} className="hidden size-4 sm:block" />}
            {t(SERVER_TEXT[v])}
          </button>
        ))}
      </div>
    </div>
  )
}

/** The small mark on a poster in the library: the title is on a server. The words are for screen readers. */
export function OnServerMark() {
  const { t } = useTranslation()
  return (
    <span className="absolute top-2 right-2 grid size-7 place-items-center rounded-lg bg-surface/90 text-status-done shadow-sm">
      <Server aria-hidden="true" strokeWidth={2} className="size-4" />
      <span className="sr-only">{t('server.on')}</span>
    </span>
  )
}
