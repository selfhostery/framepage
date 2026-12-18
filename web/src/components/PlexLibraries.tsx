import { useEffect, useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'
import { ChevronRight, Film, Folder, Image, Music, RefreshCw, Server, Tv } from 'lucide-react'
import { useChooseMediaLibraries, useMedia, type MediaLibrary, type MediaServerAccount } from '../api/media'
import { errorMessage } from '../lib/errors'
import { useReturnFocusOnUnmount } from '../lib/focusReturn'
import { useLibrarySize } from '../lib/librarySize'
import { turnTypeOnKey, typeOffKey, unsupportedKey } from '../lib/unsupportedLibrary'
import { cn } from '../lib/utils'
import { Problem } from './MediaServerProblem'
import { SERVER_PROBLEMS, useCheckAgain } from '../lib/serverProblems'
import { Button } from './ui/Button'
import { FormError } from './ui/FormError'
import { InfoTip } from './ui/InfoTip'

const ICONS: Record<string, typeof Film> = { movie: Film, show: Tv, artist: Music, photo: Image }

const libraryId = (server: number, key: string) => `${server}/${key}`

/** The servers of an account whose libraries can be chosen: those that answered it. */
const readableServers = (account: MediaServerAccount) => account.servers.filter((s) => s.error === null && s.libraries.length > 0)

/**
 * A library the user can turn on: one of movies or series whose type is on
 * in Framepage (one read already stays choosable when its type goes off).
 */
const choosable = (l: MediaLibrary) => l.supported && (!l.typeOff || l.read)

/**
 * Which libraries of a Plex account Framepage reads (docs/media-servers.md,
 * "Import from Plex"): a switch per library of every server that answered,
 * music and photo libraries grey and off with a note why, and so the ones
 * of a type turned off in Framepage, with a link that turns it on. A server
 * that didn't answer says so, with "Check again"; what that check reads
 * shows here at once. `first`: the first choice, every library on, "Read N
 * libraries"; otherwise the account's choice with Cancel and Save. Saving
 * sends the whole choice.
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
  const busy = useMedia().data?.syncing ?? false
  const recheck = useCheckAgain(account.id, busy)
  const servers = readableServers(account)
  const failing = account.servers.filter((s) => s.error !== null)
  // With several servers a library is named with its server ("Home · Movies"): the titles repeat.
  const named = (server: { name: string }, title: string) => (servers.length > 1 ? `${server.name} · ${title}` : title)
  const supported = servers.flatMap((s) => s.libraries.filter(choosable).map((l) => ({ server: s.id, name: named(s, l.title), library: l })))
  // Only the switches the user flipped: a library that shows up later (a
  // server that answers after "Check again") starts as the rest do.
  const [flipped, setFlipped] = useState<ReadonlyMap<string, boolean>>(new Map())
  const isOn = (server: number, l: MediaLibrary) => choosable(l) && (flipped.get(libraryId(server, l.key)) ?? (first || l.read))
  const count = supported.filter((x) => isOn(x.server, x.library)).length

  const toggle = (id: string, now: boolean) => setFlipped((prev) => new Map(prev).set(id, !now))
  const save = () => {
    const picked = supported.filter((x) => isOn(x.server, x.library))
    // Not mutate's own callback: the page may leave the chooser before it comes (a library turned on is read at once).
    choose
      .mutateAsync({ id: account.id, libraries: picked.map((x) => ({ server: x.server, key: x.library.key })) })
      .then(() => onSaved(picked.filter((x) => !x.library.read).map((x) => x.name)))
      .catch(() => {}) // shown by choose.error
  }

  return (
    <div className="flex flex-col gap-4">
      {failing.map((s) => {
        const problem = s.error && SERVER_PROBLEMS[s.error]
        if (!problem) return null
        return (
          <section key={s.id} aria-label={t(s.owned ? 'plexImport.choose.own' : 'plexImport.choose.shared', { name: s.name })} className="flex flex-col gap-2">
            <p className="flex items-center gap-2 text-[12.5px] font-bold text-muted">
              <Server aria-hidden="true" className="size-4" />
              {t(s.owned ? 'plexImport.choose.own' : 'plexImport.choose.shared', { name: s.name })}
            </p>
            <Problem title={t(problem.title)} text={t(problem.text)}>
              <Button size="sm" variant="secondary" onClick={recheck.check} disabled={recheck.checking}>
                <RefreshCw aria-hidden="true" className={recheck.checking ? 'motion-safe:animate-spin' : undefined} />
                {recheck.checking ? t('media.checking') : t('media.checkAgain')}
              </Button>
            </Problem>
          </section>
        )
      })}
      {recheck.error && <FormError>{errorMessage(t, recheck.error)}</FormError>}
      {servers.length === 0 && failing.length === 0 && <p className="text-sm text-muted">{t('plexImport.choose.none')}</p>}
      {servers.map((s) => (
        <ul key={s.id} aria-label={t('plexImport.choose.list', { name: s.name })} className="rounded-2xl border border-line">
          <li className="flex items-center gap-2 rounded-t-2xl bg-raised px-4 py-2.5 text-[12.5px] font-bold text-muted">
            <Server aria-hidden="true" className="size-4" />
            {t(s.owned ? 'plexImport.choose.own' : 'plexImport.choose.shared', { name: s.name })}
          </li>
          {s.libraries.map((l) => {
            const id = libraryId(s.id, l.key)
            const Icon = ICONS[l.type] ?? Folder
            const checked = isOn(s.id, l)
            const usable = choosable(l)
            return (
              <li
                key={l.key}
                className={cn('flex items-center gap-3.5 border-t border-line px-4 py-3 last:rounded-b-2xl', !usable && 'bg-raised/45')}
              >
                <span aria-hidden="true" className={cn('grid size-9 shrink-0 place-items-center rounded-lg bg-raised', checked ? 'text-text' : 'text-muted', !usable && 'opacity-60')}>
                  <Icon className="size-5" />
                </span>
                <span className={cn('min-w-0 flex-1', !usable && 'opacity-60')}>
                  <span className={cn('block font-bold break-words', !checked && 'text-muted')}>{l.title}</span>
                  <span className="block text-xs text-muted">
                    {size(l)}
                    {!l.supported ? ` · ${t(unsupportedKey(l.type))}` : l.typeOff && ` · ${t(typeOffKey(l.type))}`}
                  </span>
                </span>
                {!l.supported && (
                  <InfoTip label={t('plexImport.choose.why', { title: named(s, l.title) })}>
                    <p>{t('plexImport.choose.unsupportedTip')}</p>
                  </InfoTip>
                )}
                {l.supported && l.typeOff && (
                  <Link
                    to="/settings/library"
                    aria-label={t(turnTypeOnKey(l.type))}
                    className="shrink-0 text-sm font-bold text-accent-text underline underline-offset-3 hover:brightness-110"
                  >
                    {t('plexImport.choose.turnOn')}
                  </Link>
                )}
                <Switch label={t('plexImport.choose.read', { title: named(s, l.title) })} checked={checked} disabled={!usable} onChange={() => toggle(id, checked)} />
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
