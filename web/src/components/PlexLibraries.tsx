import { useEffect, useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { ChevronRight, Film, Folder, Image, Music, Server, Tv } from 'lucide-react'
import { useChooseMediaLibraries, type MediaServerAccount } from '../api/media'
import { errorMessage } from '../lib/errors'
import { useReturnFocusOnUnmount } from '../lib/focusReturn'
import { useLibrarySize } from '../lib/librarySize'
import { unsupportedKey } from '../lib/unsupportedLibrary'
import { cn } from '../lib/utils'
import { Button } from './ui/Button'
import { FormError } from './ui/FormError'
import { InfoTip } from './ui/InfoTip'

const ICONS: Record<string, typeof Film> = { movie: Film, show: Tv, artist: Music, photo: Image }

const libraryId = (server: number, key: string) => `${server}/${key}`

/** The servers of an account whose libraries can be chosen: those that answered it. */
const readableServers = (account: MediaServerAccount) => account.servers.filter((s) => s.error === null && s.libraries.length > 0)

/**
 * Which libraries of a Plex account Framepage reads (docs/media-servers.md,
 * "Import from Plex"): a switch per library of every server that answered,
 * music and photo libraries grey and off with a note why. `first`: the first
 * choice, every library on, "Read N libraries"; otherwise the account's
 * choice with Cancel and Save. Saving sends the whole choice.
 */
export function LibraryChooser({
  account,
  first,
  onSaved,
  onCancel,
}: {
  account: MediaServerAccount
  first: boolean
  /** Saved: the titles of the libraries turned on. */
  onSaved: (added: string[]) => void
  onCancel?: () => void
}) {
  const { t } = useTranslation()
  const size = useLibrarySize()
  const choose = useChooseMediaLibraries()
  const servers = readableServers(account)
  // With several servers a library is named with its server ("Home · Movies"): the titles repeat.
  const named = (server: { name: string }, title: string) => (servers.length > 1 ? `${server.name} · ${title}` : title)
  const supported = servers.flatMap((s) => s.libraries.filter((l) => l.supported).map((l) => ({ server: s.id, name: named(s, l.title), library: l })))
  const [on, setOn] = useState(() => new Set(supported.filter((x) => first || x.library.read).map((x) => libraryId(x.server, x.library.key))))
  const count = supported.filter((x) => on.has(libraryId(x.server, x.library.key))).length

  const toggle = (id: string) =>
    setOn((prev) => {
      const next = new Set(prev)
      if (next.has(id)) next.delete(id)
      else next.add(id)
      return next
    })
  const save = () => {
    const picked = supported.filter((x) => on.has(libraryId(x.server, x.library.key)))
    // Not mutate's own callback: the page may leave the chooser before it comes (a library turned on is read at once).
    choose
      .mutateAsync({ id: account.id, libraries: picked.map((x) => ({ server: x.server, key: x.library.key })) })
      .then(() => onSaved(picked.filter((x) => !x.library.read).map((x) => x.name)))
      .catch(() => {}) // shown by choose.error
  }

  return (
    <div className="flex flex-col gap-4">
      {servers.length === 0 && <p className="text-sm text-muted">{t('plexImport.choose.none')}</p>}
      {servers.map((s) => (
        <ul key={s.id} aria-label={t('plexImport.choose.list', { name: s.name })} className="rounded-2xl border border-line">
          <li className="flex items-center gap-2 rounded-t-2xl bg-raised px-4 py-2.5 text-[12.5px] font-bold text-muted">
            <Server aria-hidden="true" className="size-4" />
            {t(s.owned ? 'plexImport.choose.own' : 'plexImport.choose.shared', { name: s.name })}
          </li>
          {s.libraries.map((l) => {
            const id = libraryId(s.id, l.key)
            const Icon = ICONS[l.type] ?? Folder
            const checked = l.supported && on.has(id)
            return (
              <li
                key={l.key}
                className={cn('flex items-center gap-3.5 border-t border-line px-4 py-3 last:rounded-b-2xl', !l.supported && 'bg-raised/45')}
              >
                <span aria-hidden="true" className={cn('grid size-9 shrink-0 place-items-center rounded-lg bg-raised', checked ? 'text-text' : 'text-muted', !l.supported && 'opacity-60')}>
                  <Icon className="size-5" />
                </span>
                <span className={cn('min-w-0 flex-1', !l.supported && 'opacity-60')}>
                  <span className={cn('block font-bold break-words', !checked && 'text-muted')}>{l.title}</span>
                  <span className="block text-xs text-muted">
                    {size(l)}
                    {!l.supported && ` · ${t(unsupportedKey(l.type))}`}
                  </span>
                </span>
                {!l.supported && (
                  <InfoTip label={t('plexImport.choose.why', { title: named(s, l.title) })}>
                    <p>{t('plexImport.choose.unsupportedTip')}</p>
                  </InfoTip>
                )}
                <Switch label={t('plexImport.choose.read', { title: named(s, l.title) })} checked={checked} disabled={!l.supported} onChange={() => toggle(id)} />
              </li>
            )
          })}
        </ul>
      ))}
      <p className="text-sm text-muted">{t('plexImport.choose.offNote')}</p>
      <FormError>{choose.error ? errorMessage(t, choose.error) : null}</FormError>
      <div className="flex flex-wrap items-center justify-end gap-2">
        {first ? (
          <>
            <span className="mr-auto text-sm text-muted">{t('plexImport.choose.count', { on: count, all: supported.length })}</span>
            <Button onClick={save} disabled={count === 0 || choose.isPending}>
              {t('plexImport.choose.start', { count, n: count })}
              <ChevronRight aria-hidden="true" />
            </Button>
          </>
        ) : (
          <>
            <Button variant="ghost" onClick={onCancel}>
              {t('common.cancel')}
            </Button>
            <Button onClick={save} disabled={count === 0 || choose.isPending}>
              {t('plexImport.choose.save')}
            </Button>
          </>
        )}
      </div>
    </div>
  )
}

/** A switch (role="switch"): the import page's on/off controls. */
export function Switch({
  label,
  labelledBy,
  checked,
  disabled,
  onChange,
}: {
  label?: string
  labelledBy?: string
  checked: boolean
  disabled?: boolean
  onChange: () => void
}) {
  return (
    <button
      type="button"
      role="switch"
      aria-checked={checked}
      aria-label={label}
      aria-labelledby={labelledBy}
      disabled={disabled}
      onClick={onChange}
      className={cn(
        'relative h-[22px] w-[38px] shrink-0 cursor-pointer rounded-full p-0 transition-colors focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-accent disabled:cursor-not-allowed disabled:opacity-45 motion-reduce:transition-none',
        "after:absolute after:top-[3px] after:left-[3px] after:size-4 after:rounded-full after:shadow after:transition-transform after:content-[''] motion-reduce:after:transition-none",
        checked ? 'bg-primary after:translate-x-4 after:bg-primary-fg' : 'bg-muted/45 after:bg-white',
      )}
    />
  )
}

/** The Libraries dialog: the account's choice, changed and saved (a library turned on is read now). */
export function LibrariesDialog({ account, onClose, onSaved }: { account: MediaServerAccount; onClose: () => void; onSaved: (added: string[]) => void }) {
  const { t } = useTranslation()
  const ref = useRef<HTMLDialogElement>(null)
  useReturnFocusOnUnmount()
  useEffect(() => {
    const dialog = ref.current
    if (!dialog) return
    if (!dialog.open) dialog.showModal()
    return () => {
      if (dialog.open) dialog.close()
    }
  }, [])
  return (
    <dialog
      ref={ref}
      aria-labelledby="libraries-title"
      onCancel={(e) => {
        e.preventDefault()
        onClose()
      }}
      onMouseDown={(e) => {
        const r = e.currentTarget.getBoundingClientRect()
        if (e.clientX < r.left || e.clientX > r.right || e.clientY < r.top || e.clientY > r.bottom) onClose()
      }}
      className="m-auto max-h-[calc(100dvh-2rem)] w-[calc(100%-2rem)] max-w-xl overflow-y-auto rounded-2xl border border-line bg-surface p-6 text-text shadow-2xl backdrop:bg-black/55"
    >
      <h2 id="libraries-title" className="text-lg font-bold">
        {t('plexImport.choose.title')}
      </h2>
      <p className="mt-1 mb-4 text-sm text-muted">{t('plexImport.choose.dialogText')}</p>
      <LibraryChooser
        account={account}
        first={false}
        onCancel={onClose}
        onSaved={(added) => {
          onSaved(added)
          onClose()
        }}
      />
    </dialog>
  )
}
