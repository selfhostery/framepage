import { useState, type ReactNode } from 'react'
import { useTranslation } from 'react-i18next'
import { useAccount, useUpdateMe, withLibraryType, type LibraryType } from '../api/auth'
import type { LibraryEntry } from '../api/catalog'
import { useAddTurningTypeOn } from '../lib/entryEditing'
import { errorMessage } from '../lib/errors'
import { returnFocus } from '../lib/focusReturn'
import { formatRating } from '../lib/rating'
import { useLocale } from '../lib/useLocale'
import { ConfirmDialog } from './ConfirmDialog'
import { StatusChip } from './StatusChip'
import { Button } from './ui/Button'
import { FormError } from './ui/FormError'

/** A title of a type the user's library doesn't hold (Settings → Library). */
export interface TypeOffTitle {
  id: string
  type: LibraryType
  title: string
  /** Kept in the library from before the type was turned off: it shows again once the type is on. */
  hasEntry: boolean
}

/** What a page shows of an entry kept while its type is turned off. */
export type KeptEntryData = Pick<LibraryEntry, 'status' | 'rating'>

/**
 * "Add to library" for a title whose type the user's library doesn't hold:
 * it asks first, since adding turns the type on (My series in the menu,
 * Home, the suggestions), then turns it on and adds the title.
 */
export function TypeOffAddButton({ title, className }: { title: TypeOffTitle; className?: string }) {
  const { t } = useTranslation()
  const adding = useAddTurningTypeOn(title)
  const [asking, setAsking] = useState(false)
  const movies = title.type === 'movie'
  if (adding.pending) {
    return (
      <span role="status" className="text-sm font-semibold text-muted">
        {t('addToLibrary.adding')}
      </span>
    )
  }
  return (
    <>
      <Button type="button" onClick={() => setAsking(true)} className={className}>
        {t('addToLibrary.addToLibrary')}
      </Button>
      {asking && (
        <ConfirmDialog
          title={t(movies ? 'libraryTypes.addQuestionMovies' : 'libraryTypes.addQuestionSeries')}
          text={t(movies ? 'libraryTypes.addExplainMovies' : 'libraryTypes.addExplainSeries', { title: title.title })}
          confirmLabel={t('libraryTypes.addConfirm')}
          onConfirm={() => {
            setAsking(false)
            void adding.add()
          }}
          onCancel={() => setAsking(false)}
        />
      )}
    </>
  )
}


/** "Turn movies on" for a title the library kept: turns the type on and adds nothing. */
export function TurnTypeOnButton({ type, className }: { type: LibraryType; className?: string }) {
  const { t } = useTranslation()
  const account = useAccount()
  const turnOn = useUpdateMe(account)
  return (
    <>
      <Button
        type="button"
        disabled={turnOn.isPending}
        onClick={(e) => {
          // The type on, this button gives way to the status menu: the keyboard focus goes there (or back here if the save fails).
          const bar = e.currentTarget.closest<HTMLElement>('[role="toolbar"]')
          returnFocus(e.currentTarget, () => (bar ?? document).querySelector<HTMLElement>('button[aria-haspopup="listbox"]'))
          turnOn.save({ libraryTypes: withLibraryType(account, type) })
        }}
        className={className}
      >
        {t(type === 'movie' ? 'libraryTypes.turnOnMovies' : 'libraryTypes.turnOnSeries')}
      </Button>
      <FormError>{turnOn.error ? errorMessage(t, turnOn.error) : null}</FormError>
    </>
  )
}

/** The status and the rating of a kept entry, to read only. */
function KeptEntry({ entry }: { entry: KeptEntryData }) {
  const { t } = useTranslation()
  const locale = useLocale()
  return (
    <p className="flex flex-wrap items-center gap-2 text-sm">
      <span className="font-semibold">{t('libraryTypes.inLibrary')}</span>
      <StatusChip status={entry.status} />
      {entry.rating !== null && (
        <span className="font-semibold">
          <span className="text-star" aria-hidden="true">★</span>
          <span className="sr-only">{t('libraryTypes.yourRating')} </span>
          {formatRating(locale, entry.rating)}
        </span>
      )}
    </p>
  )
}

/**
 * In place of Mine on the page of a title whose type the user's library
 * doesn't hold; without the heading on a season's page, which has no Mine.
 * A title the library kept from before shows its entry, to read only (with
 * `children`: a series' progress), and a button that turns the type on;
 * any other title offers "Add to library".
 */
export function TypeOffMine({ title, entry, heading = true, children }: { title: TypeOffTitle; entry: KeptEntryData | null; heading?: boolean; children?: ReactNode }) {
  const { t } = useTranslation()
  const Tag = heading ? 'section' : 'div'
  const movies = title.type === 'movie'
  return (
    <Tag className="flex flex-col items-start gap-3 rounded-2xl border border-line bg-surface p-5" aria-labelledby={heading ? 'type-off-mine' : undefined}>
      {heading && (
        <h2 id="type-off-mine" className="text-fluid-lg font-bold">
          {t('movie.mine')}
        </h2>
      )}
      {entry ? (
        <>
          <KeptEntry entry={entry} />
          {children && <div className="w-full">{children}</div>}
          <p className="text-sm text-muted">{t(movies ? 'libraryTypes.keptMovies' : 'libraryTypes.keptSeries')}</p>
          <TurnTypeOnButton type={title.type} />
        </>
      ) : (
        <>
          <p className="text-sm text-muted">{t(movies ? 'movie.notInLibrary' : 'series.notInLibraryShort')}</p>
          <TypeOffAddButton title={title} />
        </>
      )}
    </Tag>
  )
}

/** The phone bar's part of a title whose type is turned off: its kept status and "Turn … on", or "Add to library". */
export function TypeOffBar({ title, entry }: { title: TypeOffTitle; entry: KeptEntryData | null }) {
  const { t } = useTranslation()
  const movies = title.type === 'movie'
  return (
    <div className="flex min-w-0 flex-1 items-center gap-2">
      {entry ? (
        <>
          <span className="sr-only">{t('libraryTypes.inLibrary')} </span>
          <StatusChip status={entry.status} />
          <span className="sr-only">{t(movies ? 'libraryTypes.keptMovies' : 'libraryTypes.keptSeries')}</span>
          <TurnTypeOnButton type={title.type} className="min-h-11" />
        </>
      ) : (
        <>
          <span className="sr-only">{t(movies ? 'movie.notInLibrary' : 'series.notInLibraryShort')}</span>
          <TypeOffAddButton title={title} className="min-h-11" />
        </>
      )}
    </div>
  )
}
