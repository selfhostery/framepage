import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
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

/**
 * Saves the name, language or theme in the account. A language or theme shows
 * at once (the cached user is updated before the server answers) and is rolled
 * back if the server refuses; the name waits for the answer, so the form can
 * show the server's complaint next to the field.
 */
export function useUpdateMe() {
  const qc = useQueryClient()
  return useMutation({
    // One after another: overlapping saves could otherwise finish out of order.
    scope: { id: 'update-me' },
    mutationFn: (patch: MePatch) => api<User>('/me', { method: 'PATCH', body: JSON.stringify(patch) }),
    onMutate: async (patch) => {
      await qc.cancelQueries({ queryKey: meKey })
      const before = qc.getQueryData<User | null>(meKey)
      if (before && (patch.locale || patch.theme)) {
        const preferences = { ...before.preferences }
        if (patch.locale) preferences.locale = patch.locale
        if (patch.theme) preferences.theme = patch.theme
        qc.setQueryData(meKey, { ...before, preferences })
      }
      return { before }
    },
    onError: (_err, patch, ctx) => {
      const before = ctx?.before
      if (!before) return
      // Restore only the fields this save changed; others may have been saved since.
      qc.setQueryData<User | null>(meKey, (current) => {
        if (!current) return current
        const preferences = { ...current.preferences }
        if (patch.locale) preferences.locale = before.preferences.locale
        if (patch.theme) preferences.theme = before.preferences.theme
        return { ...current, preferences }
      })
    },
    onSuccess: (user) => qc.setQueryData(meKey, user),
  })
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
