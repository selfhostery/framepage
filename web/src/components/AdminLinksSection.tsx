import { useEffect, useRef } from 'react'
import { useTranslation } from 'react-i18next'
import { useAnswerOffer, useMedia, type MediaAccount } from '../api/media'
import { errorMessage } from '../lib/errors'
import { useToast } from '../lib/toast'
import { useLocale } from '../lib/useLocale'
import { Button } from './ui/Button'

/**
 * Settings → Media servers, "Links from an administrator": the Plex accounts
 * an administrator offered to link to the user, with their state — waiting
 * (Accept / Decline), accepted (Turn off), declined (Accept: the
 * administrator can't offer it again, the user still can). From
 * Framepage's database only.
 */
export function AdminLinksSection() {
  const { t } = useTranslation()
  const media = useMedia()
  const links = media.data?.accounts.filter((a) => a.link === 'admin') ?? []
  if (!media.data) return null
  return (
    <section className="flex flex-col gap-4 rounded-2xl border border-line bg-surface p-6" aria-labelledby="settings-links">
      <div className="flex flex-col gap-1">
        <h2 id="settings-links" className="text-lg font-bold">
          {t('links.title')}
        </h2>
        <p className="text-sm text-muted">{t('links.about')}</p>
      </div>
      {links.length === 0 ? (
        <p className="text-sm text-muted">{t('links.none')}</p>
      ) : (
        <ul className="flex flex-col gap-3">
          {links.map((a) => (
            <LinkRow key={a.id} link={a} syncing={media.data.syncing} />
          ))}
        </ul>
      )}
    </section>
  )
}

const TAGS = {
  offered: { label: 'links.waiting', className: 'bg-amber/20 text-text' },
  accepted: { label: 'links.accepted', className: 'bg-status-done/12 text-status-done' },
  declined: { label: 'links.declined', className: 'bg-raised text-muted' },
} as const satisfies Record<MediaAccount['state'], { label: string; className: string }>

const PAUSED_TAG = { label: 'links.paused', className: 'bg-amber/20 text-text' } as const

const PAUSED_TEXTS = {
  owner_disconnected: 'links.pausedDisconnected',
  owner_unavailable: 'links.pausedUnavailable',
} as const satisfies Record<NonNullable<MediaAccount['paused']>, string>

const TEXTS = {
  offered: 'links.offeredText',
  accepted: 'links.acceptedText',
  declined: 'links.declinedText',
} as const satisfies Record<MediaAccount['state'], string>

function LinkRow({ link, syncing }: { link: MediaAccount; syncing: boolean }) {
  const { t } = useTranslation()
  const toast = useToast()
  const answer = useAnswerOffer()
  const dateTime = new Intl.DateTimeFormat(useLocale(), { dateStyle: 'medium', timeStyle: 'short' })
  const server = link.offer?.server ?? link.servers[0]?.name ?? ''
  const by = link.offer?.by ? t('links.byName', { name: link.offer.by }) : t('links.byAdmin')
  const headingId = `link-${link.id}`
  // An accepted link that can't be read now shows why instead of its usual text.
  const paused = link.state === 'accepted' ? link.paused : null
  const tag = paused ? PAUSED_TAG : TAGS[link.state]
  // The answered button goes (Accept becomes Turn off, and back): the
  // keyboard focus moves to the new one instead of getting lost. Armed with
  // the state it answered before the request (the new state may come before
  // the request settles), and moved once the new button is enabled.
  const actions = useRef<HTMLDivElement>(null)
  const answeredFrom = useRef<MediaAccount['state'] | null>(null)
  const pending = answer.isPending
  useEffect(() => {
    if (answeredFrom.current === null || answeredFrom.current === link.state || pending) return
    answeredFrom.current = null
    actions.current?.querySelector('button')?.focus()
  }, [link.state, pending])
  const reply = (accept: boolean) => {
    answeredFrom.current = link.state
    answer.mutate(
      { id: link.id, accept },
      {
        onError: () => {
          answeredFrom.current = null
        },
        onSuccess: () => {
          toast.show(
            accept ? t('links.acceptedToast', { account: link.name }) : link.state === 'accepted' ? t('links.offToast', { account: link.name }) : t('links.declinedToast'),
          )
        },
      },
    )
  }
  const reading = link.state === 'accepted' && link.firstRead !== null
  return (
    <li aria-labelledby={headingId} className="flex flex-wrap items-start gap-3 rounded-xl border border-line px-4 py-3.5">
      <div className="min-w-56 flex-1">
        <div className="flex flex-wrap items-center gap-2">
          <h3 id={headingId} className="font-bold break-words">
            {t('links.name', { account: link.name, server })}
          </h3>
          <span className={`rounded-full px-2.5 py-0.5 text-xs font-semibold ${tag.className}`}>{t(tag.label)}</span>
        </div>
        <p className="mt-1 text-sm text-muted">{t(TEXTS[link.state], { by, server })}</p>
        {paused && <p className="mt-1 text-sm font-semibold">{t(PAUSED_TEXTS[paused])}</p>}
        {link.state === 'accepted' && !paused && (
          <p role="status" className="mt-1 text-sm text-muted">
            {reading || syncing ? t('media.syncing') : link.syncedAt ? t('media.lastSync', { date: dateTime.format(new Date(link.syncedAt)) }) : t('media.neverSynced')}
          </p>
        )}
        {answer.error && (
          <p role="alert" className="mt-1.5 text-sm font-semibold text-status-drop">
            {errorMessage(t, answer.error)}
          </p>
        )}
      </div>
      <div ref={actions} className="flex flex-wrap gap-2">
        {link.state !== 'accepted' && (
          <Button size="sm" onClick={() => reply(true)} disabled={answer.isPending}>
            {t('links.accept')}
          </Button>
        )}
        {link.state === 'offered' && (
          <Button size="sm" variant="secondary" onClick={() => reply(false)} disabled={answer.isPending}>
            {t('links.decline')}
          </Button>
        )}
        {link.state === 'accepted' && (
          <Button size="sm" variant="secondary" onClick={() => reply(false)} disabled={answer.isPending}>
            {t('links.turnOff')}
          </Button>
        )}
      </div>
    </li>
  )
}
