import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import type { LibraryType } from '../api/auth'
import { useAddTurningTypeOn } from '../lib/entryEditing'
import { ConfirmDialog } from './ConfirmDialog'
import { Button } from './ui/Button'

/** A title of a type the user's library doesn't hold (Settings → Library). */
export interface TypeOffTitle {
  id: string
  type: LibraryType
  title: string
  /** Kept in the library from before the type was turned off: it shows again once the type is on. */
  hasEntry: boolean
}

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

/**
 * In place of Mine on the page of a title whose type the user's library
 * doesn't hold; without the heading on a season's page, which has no Mine.
 */
export function TypeOffMine({ title, heading = true }: { title: TypeOffTitle; heading?: boolean }) {
  const { t } = useTranslation()
  const Tag = heading ? 'section' : 'div'
  return (
    <Tag className="flex flex-col items-start gap-3 rounded-2xl border border-line bg-surface p-5" aria-labelledby={heading ? 'type-off-mine' : undefined}>
      {heading && (
        <h2 id="type-off-mine" className="text-fluid-lg font-bold">
          {t('movie.mine')}
        </h2>
      )}
      <p className="text-sm text-muted">{t(title.type === 'movie' ? 'movie.notInLibrary' : 'series.notInLibraryShort')}</p>
      <TypeOffAddButton title={title} />
    </Tag>
  )
}
