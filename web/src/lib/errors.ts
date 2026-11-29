import { ApiError, NetworkError } from '../api/client'
import type { useTranslation } from 'react-i18next'

type TFunction = ReturnType<typeof useTranslation>['t']

// Turns error codes from the server into text in the user's language.

export function errorMessage(t: TFunction, err: unknown): string {
  if (err instanceof NetworkError) return t('error.network')
  if (err instanceof ApiError && err.code === 'invalid_credentials') return t('error.invalid_credentials')
  if (err instanceof ApiError && err.code === 'too_many_attempts') {
    // The server says how long to wait, in seconds; show whole minutes, rounded up.
    return t('error.too_many_attempts', { n: Math.max(1, Math.ceil(err.retryAfter / 60)) })
  }
  if (err instanceof ApiError && err.code === 'already_set_up') return t('error.already_set_up')
  if (err instanceof ApiError && err.code === 'registration_closed') return t('error.registration_closed')
  if (err instanceof ApiError && err.code === 'forbidden') return t('error.forbidden')
  if (err instanceof ApiError && err.code === 'tmdb_unavailable') return t('error.tmdb_unavailable')
  if (err instanceof ApiError && err.code === 'tmdb_rate_limited') return t('error.tmdb_rate_limited')
  if (err instanceof ApiError && err.code === 'tmdb_key_missing') return t('error.tmdb_key_missing')
  if (err instanceof ApiError && err.code === 'tmdb_key_rejected') return t('error.tmdb_key_rejected')
  if (err instanceof ApiError && err.code === 'movie_not_found') return t('error.movie_not_found')
  if (err instanceof ApiError && err.code === 'not_in_list') return t('error.not_in_list')
  return t('error.generic')
}

/** Like errorMessage, for searching and adding movies: TMDB being down says nothing about a key being saved. */
export function movieErrorMessage(t: TFunction, err: unknown): string {
  if (err instanceof ApiError && err.code === 'tmdb_unavailable') return t('error.tmdb_unavailable_movies')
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
    case 'password2.mismatch':
      return t('fieldError.password2.mismatch')
    case 'maxLoginAttempts.invalid':
      return t('fieldError.maxLoginAttempts.invalid')
    case 'key.invalid':
      return t('fieldError.key.invalid')
    case 'key.rejected':
      return t('fieldError.key.rejected')
  }
  return problem === 'required' ? t('fieldError.required') : t('fieldError.invalid')
}
