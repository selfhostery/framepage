import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { ApiError, api, post } from './client'

export interface User {
  id: number
  email: string
  /** "" until the user sets a name. */
  displayName: string
  role: 'admin' | 'user'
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
