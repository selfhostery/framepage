import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { useIsMutating } from '@tanstack/react-query'
import { useAddToLibrary, useUpdateEntry, type LibraryEntry, type Movie, type MovieStatus, type Status } from '../api/catalog'
import { ApiError } from '../api/client'
import { useAddSeries, type Series } from '../api/series'
import { errorMessage, movieErrorMessage, seriesErrorMessage } from './errors'
import { STATUS_TEXT } from './status'
import { useToast } from './toast'
import { useLocale } from './useLocale'

/**
 * Changing one library entry of my library: the status and the rating. A movie you only
 * plan to watch has no rating, so moving a rated one to "Plan to watch" first
 * asks (`confirmPlanning`). Used by the Mine card and by the phone's action bar.
 */
export function useEntryEditing(entry: LibraryEntry, movie: Movie) {
  const locale = useLocale()
  const { t } = useTranslation()
  const toast = useToast()
  const update = useUpdateEntry(movie.id, locale)
  const saving = useIsMutating({ mutationKey: ['entry', movie.id] }) > 0
  const patch = (p: Parameters<typeof update.mutate>[0]['patch']) =>
    update.mutate(
      { patch: p },
      {
        // The page is about to switch to "not in your library": the editor, and its error line, go away, so say it in a toast.
        onError: (err) => {
          if (err instanceof ApiError && err.code === 'not_in_library') toast.show(errorMessage(t, err))
        },
      },
    )
  const [confirmPlanning, setConfirmPlanning] = useState(false)
  const changeStatus = (s: Status) => {
    if (s === 'planning' && entry.status !== 'planning' && entry.rating !== null) setConfirmPlanning(true)
    else patch({ status: s })
  }
  return { patch, changeStatus, saving, error: update.error, confirmPlanning, setConfirmPlanning }
}

/** Adding a movie that is not in my library yet, with the toast. */
export function useAddMovie(movie: Movie) {
  const { t } = useTranslation()
  const locale = useLocale()
  const add = useAddToLibrary(locale)
  const toast = useToast()
  return {
    pending: add.isPending,
    error: add.error ? movieErrorMessage(t, add.error) : null,
    add: (status: MovieStatus) =>
      add.mutate(
        { id: movie.id, status },
        { onSuccess: (item) => toast.show(t('toast.added', { title: item.title, status: t(STATUS_TEXT[item.entry.status]) })) },
      ),
  }
}

/** Adding a series that is not in my library yet, with the toast. */
export function useAddSeriesEntry(series: Series) {
  const { t } = useTranslation()
  const locale = useLocale()
  const add = useAddSeries(locale)
  const toast = useToast()
  return {
    pending: add.isPending,
    error: add.error ? seriesErrorMessage(t, add.error) : null,
    add: (status: Status) =>
      add.mutate(
        { id: series.id, status },
        { onSuccess: (item) => toast.show(t('toast.added', { title: item.title, status: t(STATUS_TEXT[item.entry.status]) })) },
      ),
  }
}
