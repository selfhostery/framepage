import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { tmdbMovieUrl, useAddToList, useMovie, type MovieStatus } from '../api/catalog'
import { STATUS_TEXT } from '../lib/status'
import { useLocale } from '../lib/useLocale'
import { useToast } from '../lib/toast'
import { AddToListButton } from './AddToListButton'
import { Genres, MovieMeta, TMDBRating } from './MovieBits'
import { PreviewActions, PreviewDialog } from './PreviewDialog'
import { StatusChip } from './StatusChip'

/** A movie's preview card: year, runtime and director, genres, the TMDB rating; "Add to my list ▾". */
export function MoviePreview({ id, onClose }: { id: string; onClose: () => void }) {
  const { t } = useTranslation()
  const locale = useLocale()
  const preview = useMovie(id, locale)
  const add = useAddToList(locale)
  const toast = useToast()
  // Status menu of the "Add to my list ▾" button; Escape closes it first, then the dialog.
  const [menuOpen, setMenuOpen] = useState(false)

  const m = preview.data
  const addAs = (status: MovieStatus) =>
    add.mutate(
      { id, status },
      { onSuccess: (item) => toast.show(t('toast.added', { title: item.title, status: t(STATUS_TEXT[item.entry.status]) })) },
    )

  return (
    <PreviewDialog
      query={preview}
      onClose={onClose}
      menuOpen={menuOpen}
      setMenuOpen={setMenuOpen}
      meta={
        m && (
          <>
            <MovieMeta movie={m} />
            <Genres genres={m.genres} />
            <TMDBRating movie={m} />
          </>
        )
      }
      actions={
        <PreviewActions
          error={add.error}
          inList={m?.entry && <StatusChip status={m.entry.status} />}
          adding={add.isPending}
          button={<AddToListButton menuOpen={menuOpen} setMenuOpen={setMenuOpen} onAdd={addAs} />}
        />
      }
      pageLink={{ to: `/movies/${id}`, text: t('preview.openPage') }}
      tmdbLink={{ href: m ? tmdbMovieUrl(m.tmdbId, locale) : '', text: t('preview.openTmdb') }}
    />
  )
}
