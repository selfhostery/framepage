import { useMutation, useMutationState, useQuery, useQueryClient } from '@tanstack/react-query'
import type { Language } from '../i18n'
import type { Theme } from '../lib/theme'
import { ApiError, api, post } from './client'

/** Interface choices kept in the account, so they follow the user to every device. */
export interface Preferences {
  /** null until the user picks a language (the browser's language is used). */
  locale: Language | null
  theme: Theme
}

export interface User {
  id: number
  email: string
  /** "" until the user sets a name in the settings. */
  displayName: string
  role: 'admin' | 'user'
  preferences: Preferences
}

/** What a user can change about their own account; only the fields given are changed. */
export interface MePatch {
  displayName?: string
  locale?: Language
  theme?: Theme
}

/** Body of first-run setup and sign-in. */
export interface Credentials {
  email: string
  password: string
}

/** Name to show for a user: their name if set, otherwise the e-mail. */
export function shownName(u: Pick<User, 'displayName' | 'email'>): string {
  return u.displayName || u.email
}

export const setupKey = ['setup'] as const
export const meKey = ['auth', 'me'] as const

/** Whether the server still needs its administrator (first run). */
export function useSetupStatus() {
  return useQuery({
    queryKey: setupKey,
    queryFn: () => api<{ needsSetup: boolean }>('/setup'),
    staleTime: Infinity,
  })
}

/** The signed-in user, or null when signed out. */
export function useMe() {
  return useQuery({
    queryKey: meKey,
    queryFn: async () => {
      try {
        return await api<User>('/auth/me')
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
    mutationFn: (input: Credentials) => api<User>('/setup', post(input)),
    onSuccess: async (user) => {
      // A /auth/me started before setup (answering "signed out") must not
      // overwrite the administrator stored here.
      await qc.cancelQueries({ queryKey: meKey })
      qc.setQueryData(meKey, user)
      qc.setQueryData(setupKey, { needsSetup: false })
    },
  })
}

export function useLogin() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (input: Credentials) => api<User>('/auth/login', post(input)),
    onSuccess: async (user) => {
      await qc.cancelQueries({ queryKey: meKey })
      qc.setQueryData(meKey, user)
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
export function useUpdateMe() {
  const qc = useQueryClient()
  return useMutation({
    mutationKey: updateMeKey,
    scope: { id: 'update-me' },
    mutationFn: (patch: MePatch) => api<User>('/me', { method: 'PATCH', body: JSON.stringify(patch) }),
    // Remember whose save this is, so a late answer can't touch another account.
    onMutate: () => ({ userId: qc.getQueryData<User | null>(meKey)?.id }),
    onSuccess: (user) =>
      // Only while the same account is still signed in: an answer that arrives
      // after signing out (null) or into another account is dropped.
      qc.setQueryData<User | null>(meKey, (current) => (current && current.id === user.id ? user : current)),
  })
}

/** The account's language and theme, with choices that are still being saved on top. */
export function useShownPreferences(user: User): Preferences {
  const pending = useMutationState({
    filters: { mutationKey: updateMeKey, status: 'pending' },
    select: (m) => ({
      patch: m.state.variables as MePatch | undefined,
      userId: (m.state.context as { userId?: number } | undefined)?.userId,
    }),
  })
  const shown = { ...user.preferences }
  for (const { patch, userId } of pending) {
    if (!patch || userId !== user.id) continue
    if (patch.locale) shown.locale = patch.locale
    if (patch.theme) shown.theme = patch.theme
  }
  return shown
}

export function useLogout() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: () => api<void>('/auth/logout', post()),
    // Only once the server confirms: if signing out fails the session is still
    // valid, so the user stays signed in and sees the error (UserMenu).
    onSuccess: () => {
      // Mark as signed out (the app is subscribed to this query, so it must be
      // updated, not removed), then forget everything else cached for this user.
      qc.setQueryData(meKey, null)
      qc.removeQueries({ predicate: (q) => q.queryKey[0] !== 'setup' && q.queryKey[0] !== 'auth' })
    },
  })
}
