import { ApiError, NetworkError } from '../api/client'
import type { useTranslation } from 'react-i18next'

type TFunction = ReturnType<typeof useTranslation>['t']

// Turns error codes from the server into text in the user's language.

export function errorMessage(t: TFunction, err: unknown): string {
  if (err instanceof NetworkError) return t('error.network')
  if (err instanceof ApiError && err.code === 'invalid_credentials') return t('error.invalid_credentials')
  if (err instanceof ApiError && err.code === 'account_blocked') return t('error.account_blocked')
  if (err instanceof ApiError && err.code === 'cannot_block_admin') return t('error.cannot_block_admin')
  if (err instanceof ApiError && err.code === 'too_many_attempts') {
    // The server says how long to wait, in seconds; show whole minutes, rounded up.
    return t('error.too_many_attempts', { n: Math.max(1, Math.ceil(err.retryAfter / 60)) })
  }
  if (err instanceof ApiError && err.code === 'already_set_up') return t('error.already_set_up')
  if (err instanceof ApiError && err.code === 'registration_closed') return t('error.registration_closed')
  if (err instanceof ApiError && err.code === 'forbidden') return t('error.forbidden')
  if (err instanceof ApiError && err.code === 'tmdb_unavailable') return t('error.tmdb_unavailable')
  if (err instanceof ApiError && err.code === 'tmdb_rate_limited') return t('error.tmdb_rate_limited')
  if (err instanceof ApiError && err.code === 'mdblist_unavailable') return t('error.mdblist_unavailable')
  if (err instanceof ApiError && err.code === 'mdblist_rate_limited') return t('error.mdblist_rate_limited')
  if (err instanceof ApiError && err.code === 'tmdb_key_missing') return t('error.tmdb_key_missing')
  if (err instanceof ApiError && err.code === 'tmdb_key_rejected') return t('error.tmdb_key_rejected')
  if (err instanceof ApiError && err.code === 'movie_not_found') return t('error.movie_not_found')
  if (err instanceof ApiError && err.code === 'book_not_found') return t('error.book_not_found')
  if (err instanceof ApiError && err.code === 'manga_not_found') return t('error.manga_not_found')
  if (err instanceof ApiError && err.code === 'person_not_found') return t('error.person_not_found')
  if (err instanceof ApiError && err.code === 'franchise_not_found') return t('error.franchise_not_found')
  if (err instanceof ApiError && err.code === 'too_many_tokens') return t('error.too_many_tokens')
  if (err instanceof ApiError && err.code === 'not_in_library') return t('error.not_in_library')
  if (err instanceof ApiError && err.code === 'account_not_found') return t('error.account_not_found')
  if (err instanceof ApiError && err.code === 'cannot_delete_self') return t('error.cannot_delete_self')
  if (err instanceof ApiError && err.code === 'last_admin') return t('error.last_admin')
  if (err instanceof ApiError && err.code === 'reset_link_invalid') return t('error.reset_link_invalid')
  if (err instanceof ApiError && err.code === 'plex_unavailable') return t('error.plex_unavailable')
  if (err instanceof ApiError && err.code === 'media_server_account_not_found') return t('error.media_server_account_not_found')
  if (err instanceof ApiError && err.code === 'plex_account_taken') return t('error.plex_account_taken')
  if (err instanceof ApiError && err.code === 'library_changed') return t('error.library_changed')
  if (err instanceof ApiError && err.code === 'import_not_ready') return t('error.import_not_ready')
  return t('error.generic')
}

/**
 * Like errorMessage, for opening and adding movies. People don't need to know
 * where movie data comes from: trouble with TMDB or its key reads neutrally
 * and sends them to the administrator (who sees the details in server settings).
 */
export function movieErrorMessage(t: TFunction, err: unknown): string {
  if (err instanceof ApiError && (err.code === 'tmdb_unavailable' || err.code === 'tmdb_rate_limited')) return t('error.tmdb_unavailable_movies')
  if (err instanceof ApiError && (err.code === 'tmdb_key_missing' || err.code === 'tmdb_key_rejected')) return t('error.movies_not_set_up')
  return errorMessage(t, err)
}

/** Like movieErrorMessage, for a book (the first open waits for Open Library, which needs no key). */
export function bookErrorMessage(t: TFunction, err: unknown): string {
  if (err instanceof ApiError && err.code === 'openlibrary_rate_limited') return t('error.openlibrary_rate_limited_books')
  if (err instanceof ApiError && err.code === 'openlibrary_unavailable') return t('error.openlibrary_unavailable_books')
  if (err instanceof ApiError && err.code === 'book_not_found') return t('error.book_not_found')
  return errorMessage(t, err)
}

/** Like bookErrorMessage, for a manga (the first open waits for AniList, which needs no key). */
export function mangaErrorMessage(t: TFunction, err: unknown): string {
  if (err instanceof ApiError && err.code === 'anilist_rate_limited') return t('error.anilist_rate_limited_manga')
  if (err instanceof ApiError && err.code === 'anilist_unavailable') return t('error.anilist_unavailable_manga')
  if (err instanceof ApiError && err.code === 'manga_not_found') return t('error.manga_not_found')
  return errorMessage(t, err)
}

/** The error text of a book or a manga: by the type of the title the page is about. */
export function readErrorMessage(t: TFunction, type: 'book' | 'manga', err: unknown): string {
  return type === 'manga' ? mangaErrorMessage(t, err) : bookErrorMessage(t, err)
}

/** Like errorMessage, for refreshing from TMDB, Open Library or AniList (the administrator's panel and rows): no word about saving a key. */
export function refreshErrorMessage(t: TFunction, err: unknown): string {
  if (err instanceof ApiError && err.code === 'tmdb_unavailable') return t('error.tmdb_unavailable_refresh')
  if (err instanceof ApiError && (err.code === 'openlibrary_unavailable' || err.code === 'openlibrary_rate_limited')) return t('error.openlibrary_unavailable_refresh')
  if (err instanceof ApiError && (err.code === 'anilist_unavailable' || err.code === 'anilist_rate_limited')) return t('error.anilist_unavailable_refresh')
  return errorMessage(t, err)
}

/** Like movieErrorMessage, for a person's page (the first open waits for TMDB too). */
export function personErrorMessage(t: TFunction, err: unknown): string {
  if (err instanceof ApiError && (err.code === 'tmdb_unavailable' || err.code === 'tmdb_rate_limited' || err.code === 'openlibrary_unavailable' || err.code === 'openlibrary_rate_limited' || err.code === 'anilist_unavailable' || err.code === 'anilist_rate_limited')) return t('error.tmdb_unavailable_people')
  if (err instanceof ApiError && (err.code === 'tmdb_key_missing' || err.code === 'tmdb_key_rejected')) return t('error.people_not_set_up')
  return errorMessage(t, err)
}

/** Like movieErrorMessage, for a series and its seasons. */
export function seriesErrorMessage(t: TFunction, err: unknown): string {
  if (err instanceof ApiError && (err.code === 'tmdb_unavailable' || err.code === 'tmdb_rate_limited')) return t('error.tmdb_unavailable_series')
  if (err instanceof ApiError && (err.code === 'tmdb_key_missing' || err.code === 'tmdb_key_rejected')) return t('error.series_not_set_up')
  if (err instanceof ApiError && err.code === 'not_in_library') return t('error.series_not_in_library')
  return errorMessage(t, err)
}

export function fieldMessage(t: TFunction, field: string, problem: string): string {
  switch (`${field}.${problem}`) {
    case 'email.invalid':
      return t('fieldError.email.invalid')
    case 'email.too_long':
      return t('fieldError.email.too_long')
    case 'email.taken':
      return t('fieldError.email.taken')
    case 'displayName.too_long':
      return t('fieldError.displayName.too_long')
    case 'password.too_short':
      return t('fieldError.password.too_short')
    case 'password.too_long':
      return t('fieldError.password.too_long')
    case 'password.weak':
      return t('fieldError.password.weak')
    case 'currentPassword.invalid':
      return t('fieldError.currentPassword.invalid')
    case 'password2.mismatch':
      return t('fieldError.password2.mismatch')
    case 'name.too_long':
      return t('fieldError.name.too_long')
    case 'maxLoginAttempts.invalid':
      return t('fieldError.maxLoginAttempts.invalid')
    case 'key.invalid':
      return t('fieldError.key.invalid')
    case 'key.rejected':
      return t('fieldError.key.rejected')
    case 'mdblistKey.invalid':
      return t('fieldError.mdblistKey.invalid')
    case 'mdblistKey.rejected':
      return t('fieldError.mdblistKey.rejected')
  }
  return problem === 'required' ? t('fieldError.required') : t('fieldError.invalid')
}
