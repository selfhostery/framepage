import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { useIsMutating } from '@tanstack/react-query'
import { useUpdateMe, useAccount, withLibraryType, type LibraryType } from '../api/auth'
import { useAddToLibrary, useUpdateEntry, type LibraryEntry, type Movie, type MovieStatus, type Status } from '../api/catalog'
import { ApiError } from '../api/client'
import { useAddBook } from '../api/books'
import { useAddManga } from '../api/manga'
import { useAddSeries, type Series } from '../api/series'
import { errorMessage, movieErrorMessage, readErrorMessage, seriesErrorMessage } from './errors'
import { STATUS_TEXT, statusKindOf, statusText } from './status'
import { useToast } from './toast'
import { useLocale } from './useLocale'

/**
 * Changing one library entry of my library: the status and the rating. A movie you only
 * plan to watch has no rating, so moving a rated one to "Plan to watch" first
 * asks (`confirmPlanning`). Used by the Mine card and by the phone's action bar.
 */
export function useEntryEditing(entry: LibraryEntry, movie: Pick<Movie, 'id'>, kind: 'movie' | 'book' | 'manga' = 'movie') {
  const locale = useLocale()
  const { t } = useTranslation()
  const toast = useToast()
  const update = useUpdateEntry(movie.id, locale, kind)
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

/** Adding a book or a manga that is not in my library yet, with the toast. */
export function useAddReadEntry(title: { id: string }, type: 'book' | 'manga') {
  const { t } = useTranslation()
  const locale = useLocale()
  const addBook = useAddBook(locale)
  const addManga = useAddManga(locale)
  const add = type === 'manga' ? addManga : addBook
  const toast = useToast()
  return {
    pending: add.isPending,
    error: add.error ? readErrorMessage(t, type, add.error) : null,
    add: (status: Status) =>
      add.mutate(
        { id: title.id, status },
        { onSuccess: (item) => toast.show(t('toast.added', { title: item.title, status: t(statusText(item.entry.status, type)) })) },
      ),
  }
}

/**
 * Adding a title whose type the user's library doesn't hold (Settings →
 * Library): the type is turned on first (the server refuses the title
 * before that), then the title is added with Plan to watch. A title the
 * library kept from before is not added again: it shows once its type is on.
 * Promises rather than callbacks: the page swaps this button for Mine as soon
 * as the type is on, and the adding goes on after that.
 */
export function useAddTurningTypeOn(title: { id: string; type: LibraryType; hasEntry: boolean }) {
  const { t } = useTranslation()
  const locale = useLocale()
  const account = useAccount()
  const turnOn = useUpdateMe(account)
  const addMovie = useAddToLibrary(locale)
  const addSeries = useAddSeries(locale)
  const addBook = useAddBook(locale)
  const addManga = useAddManga(locale)
  const toast = useToast()
  const add = async () => {
    try {
      await turnOn.mutateAsync({ patch: { libraryTypes: withLibraryType(account, title.type) }, accountId: account.id })
    } catch (err) {
      toast.show(errorMessage(t, err))
      return
    }
    if (title.hasEntry) return
    try {
      const adder = { movie: addMovie, series: addSeries, book: addBook, manga: addManga }[title.type]
      const item = await adder.mutateAsync({ id: title.id, status: 'planning' })
      toast.show(t('toast.added', { title: item.title, status: t(statusText(item.entry.status, statusKindOf(title.type))) }))
    } catch (err) {
      toast.show(title.type === 'movie' ? movieErrorMessage(t, err) : title.type === 'series' ? seriesErrorMessage(t, err) : readErrorMessage(t, title.type, err))
    }
  }
  return { add, pending: turnOn.isPending || addMovie.isPending || addSeries.isPending || addBook.isPending || addManga.isPending }
}
