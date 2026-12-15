import { useMutation, useMutationState, useQuery, useQueryClient, type Query, type QueryClient } from '@tanstack/react-query'
import type { Language } from '../i18n'
import type { Theme } from '../lib/theme'
import { ApiError, api, post } from './client'

/** Interface choices kept in the account, so they follow the user to every device. */
export interface Preferences {
  /** null until the user picks a language (the browser's language is used). */
  locale: Language | null
  theme: Theme
  /**
   * An administrator's choice to see the administration (true) or exactly what
   * an ordinary user sees (false); only the interface, the role and its rights
   * stay. Always false for an ordinary user. Read it through useAdminView.
   */
  adminView: boolean
}

/** A type of titles a library can hold today (manga comes later). */
export type LibraryType = 'movie' | 'series' | 'book'

/** Every type a library can hold, in their order. */
export const LIBRARY_TYPES: readonly LibraryType[] = ['movie', 'series', 'book']

export interface Account {
  id: number
  email: string
  /** "" until the user sets a name in the settings. */
  displayName: string
  role: 'admin' | 'user'
  preferences: Preferences
  /** The types the user's library holds, never empty; the user's own lists and suggestions of the others are hidden. */
  libraryTypes: LibraryType[]
  /** False until the user has answered "What will your library hold?" (asked before anything else). */
  libraryTypesChosen: boolean
}

/** The one type the user's library holds, or null when there are more. */
export function onlyType(account: Pick<Account, 'libraryTypes'>): LibraryType | null {
  return account.libraryTypes.length === 1 ? (account.libraryTypes[0] ?? null) : null
}

/** Whether the user's library holds titles of the type. */
export function hasLibraryType(account: Pick<Account, 'libraryTypes'>, type: LibraryType): boolean {
  return account.libraryTypes.includes(type)
}

/** The user's library types with one more turned on, in their order. */
export function withLibraryType(account: Pick<Account, 'libraryTypes'>, type: LibraryType): LibraryType[] {
  return LIBRARY_TYPES.filter((x) => x === type || account.libraryTypes.includes(x))
}

/** What a user can change about their own account; only the fields given are changed. */
export interface MePatch {
  displayName?: string
  locale?: Language
  theme?: Theme
  /** Administrators only: show the administration or not. */
  adminView?: boolean
  /** Replaces the library types (at least one) and answers "What will your library hold?". */
  libraryTypes?: LibraryType[]
}

/** Body of first-run setup and sign-in. */
export interface Credentials {
  email: string
  password: string
}

/** Name to show for a user: their name if set, otherwise the e-mail. */
export function shownName(u: Pick<Account, 'displayName' | 'email'>): string {
  return u.displayName || u.email
}

export const setupKey = ['setup'] as const
export const meKey = ['auth', 'me'] as const

/**
 * Forgets everything cached for the previous account (lists, searches,
 * settings). Used whenever another account takes over the browser:
 * sign-out, sign-in, first-run setup and registration. The setup status and the
 * current user (the app is subscribed to them) stay.
 */
export function clearAccountCache(qc: QueryClient) {
  qc.removeQueries({ predicate: (q) => q.queryKey[0] !== 'setup' && q.queryKey[0] !== 'auth' })
  // The server's version is told to signed-in users only: ask again for the new account.
  void qc.invalidateQueries({ queryKey: setupKey })
}

/** Whether an error says the browser's session is no longer valid (the server's 401 for a request that needs an account). */
export function isSessionLost(error: unknown): boolean {
  return error instanceof ApiError && error.status === 401 && error.code === 'unauthenticated'
}

/**
 * Signs the browser out when the server stops accepting its session (the
 * password was reset on another device, the account was deleted, the session
 * expired). The query client calls it for every failed request, so the app
 * shows the sign-in page (which brings the user back to the same address)
 * instead of an error on the page. A 401 while nobody is signed in (a wrong
 * password) is left to the form that sent it.
 */
export function signOutLostSession(qc: QueryClient, error: unknown) {
  if (!isSessionLost(error) || !qc.getQueryData<Account | null>(meKey)) return
  void qc.cancelQueries({ queryKey: meKey })
  qc.setQueryData(meKey, null)
  clearAccountCache(qc)
}

/** What the app needs to know about the server before anything else (GET /api/setup). */
export interface SetupStatus {
  /** True until the administrator exists (first run). */
  needsSetup: boolean
  /** The server build, for a signed-in user only. */
  version: string | null
}

/** Whether the server still needs its administrator (first run), and what the footer shows. */
export function useSetupStatus() {
  return useQuery({
    queryKey: setupKey,
    queryFn: () => api<SetupStatus>('/setup'),
    staleTime: Infinity,
  })
}

/** The signed-in user, inside the app's pages (they are shown only to a signed-in user). */
export function useAccount(): Account {
  const { data } = useMe()
  if (!data) throw new Error('useAccount outside the signed-in app')
  return data
}

/** The signed-in user, or null when signed out. */
export function useMe() {
  return useQuery({
    queryKey: meKey,
    queryFn: async () => {
      try {
        return await api<Account>('/me')
      } catch (e) {
        if (e instanceof ApiError && e.status === 401) return null
        throw e
      }
    },
    staleTime: Infinity,
  })
}

export function useSetup() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (input: Credentials) => api<Account>('/setup', post(input)),
    onSuccess: async (account) => {
      // A /me started before setup (answering "signed out") must not
      // overwrite the administrator stored here.
      await qc.cancelQueries({ queryKey: meKey })
      clearAccountCache(qc)
      qc.setQueryData(meKey, account)
      qc.setQueryData<SetupStatus>(setupKey, (s) => s && { ...s, needsSetup: false })
    },
  })
}

export function useLogin() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (input: Credentials) => api<Account>('/auth/login', post(input)),
    onSuccess: async (account) => {
      await qc.cancelQueries({ queryKey: meKey })
      clearAccountCache(qc)
      qc.setQueryData(meKey, account)
    },
  })
}

const updateMeKey = ['update-me'] as const

/**
 * Saves the name, language or theme in the account.
 *
 * The cached user (meKey) only ever holds what the server confirmed. A
 * language or theme still being saved is shown on top of it by
 * useShownPreferences, from the pending saves themselves: when a save fails
 * its choice simply disappears, so there is nothing to roll back and no other
 * save's value can be undone. Saves run one after another (scope).
 */
/** A save and the account it was made for. */
interface QueuedPatch {
  patch: MePatch
  accountId: number
}

/**
 * Outcome of each save. Passed to useMutation itself (not to mutate), so it is
 * called for every save even when a newer one has started meanwhile.
 */
export interface SaveHandlers {
  onSaved?: (saved: Account, patch: MePatch) => void
  onFailed?: (error: unknown, patch: MePatch) => void
}

/** Every query of the signed-in account's data (not the server's setup state or the sign-in). */
const accountData = (q: Query) => q.queryKey[0] !== 'setup' && q.queryKey[0] !== 'auth'

export function useUpdateMe(account: Account, handlers: SaveHandlers = {}) {
  const qc = useQueryClient()
  const mutation = useMutation({
    mutationKey: updateMeKey,
    scope: { id: 'update-me' },
    mutationFn: async ({ patch, accountId }: QueuedPatch) => {
      // A save waits in line behind earlier ones. If its account signed out
      // meanwhile (or another one signed in), it must not be sent at all:
      // the browser's session cookie would now belong to someone else.
      if (qc.getQueryData<Account | null>(meKey)?.id !== accountId) {
        throw new ApiError(401, 'account_changed', 'the account that made this change is no longer signed in')
      }
      return api<Account>('/me', { method: 'PATCH', body: JSON.stringify(patch) })
    },
    onSuccess: async (saved, { patch }) => {
      // A refetch started after an earlier failed save may carry older data:
      // stop it before writing what the server just confirmed.
      await qc.cancelQueries({ queryKey: meKey })
      // Only while the same account is still signed in: an answer that arrives
      // after signing out (null) or into another account is dropped.
      qc.setQueryData<Account | null>(meKey, (current) => (current && current.id === saved.id ? saved : current))
      // Other library types change what lists, suggestions and the
      // bell hold: everything of the account is asked again when next shown.
      if (patch.libraryTypes) void qc.invalidateQueries({ predicate: accountData })
      handlers.onSaved?.(saved, patch)
    },
    onError: (error, { patch }) => {
      // The server may have saved it although the answer was lost: ask again
      // (and, for library types, everything that depends on them).
      void qc.invalidateQueries({ queryKey: meKey })
      if (patch.libraryTypes) void qc.invalidateQueries({ predicate: accountData })
      handlers.onFailed?.(error, patch)
    },
  })
  /** Saves the given fields for this user. */
  const save = (patch: MePatch, options?: { onSuccess?: (saved: Account) => void }) =>
    mutation.mutate({ patch, accountId: account.id }, options)
  return { ...mutation, save }
}

/** The account's language and theme, with choices that are still being saved on top. */
export function useShownPreferences(account: Account): Preferences {
  const pending = useMutationState({
    filters: { mutationKey: updateMeKey, status: 'pending' },
    select: (m) => m.state.variables as QueuedPatch | undefined,
  })
  const shown = { ...account.preferences }
  for (const queued of pending) {
    if (!queued || queued.accountId !== account.id) continue
    const { patch } = queued
    if (patch.locale) shown.locale = patch.locale
    if (patch.theme) shown.theme = patch.theme
    if (patch.adminView !== undefined) shown.adminView = patch.adminView
  }
  return shown
}

/**
 * Whether the app shows the administration: the account is an administrator
 * and the administrator's view is on (a switch still being saved counts).
 * Every place that differs for administrators asks this, never the role
 * itself, so with the view off an administrator sees exactly what an
 * ordinary user sees. The rights don't depend on it: the server checks the role.
 */
export function useAdminView(account: Account | null | undefined): boolean {
  const pending = useMutationState({
    filters: { mutationKey: updateMeKey, status: 'pending' },
    select: (m) => m.state.variables as QueuedPatch | undefined,
  })
  if (account?.role !== 'admin') return false
  let on = account.preferences.adminView
  for (const queued of pending) {
    if (queued && queued.accountId === account.id && queued.patch.adminView !== undefined) on = queued.patch.adminView
  }
  return on
}

export function useLogout() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: () => api<void>('/auth/logout', post()),
    // Only once the server confirms: if signing out fails the session is still
    // valid, so the user stays signed in and sees the error (UserMenu).
    onSuccess: async () => {
      // A /me still on its way (e.g. after a failed save) must not bring
      // the signed-out user back.
      await qc.cancelQueries({ queryKey: meKey })
      // Mark as signed out (the app is subscribed to this query, so it must be
      // updated, not removed), then forget everything else cached for this user.
      qc.setQueryData(meKey, null)
      clearAccountCache(qc)
    },
  })
}

/**
 * Changes the signed-in user's password. This browser stays signed in; the
 * account's other sessions end on the server. Nothing cached changes.
 */
export function useChangePassword() {
  return useMutation({
    mutationFn: (input: { currentPassword: string; newPassword: string }) => api<void>('/me/password', post(input)),
  })
}
