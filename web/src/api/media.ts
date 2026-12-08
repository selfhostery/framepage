import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { api, post } from './client'

/** A library a linked account can open on a server. */
export interface MediaLibrary {
  key: string
  title: string
  type: 'movie' | 'show'
}

/** Why a server can't be read; null when it can. */
export type MediaServerError = 'unreachable' | 'address_not_allowed' | 'wrong_server' | 'token_refused'

/** A server a linked account can open (never its token or address). */
export interface MediaServer {
  id: number
  kind: 'plex'
  name: string
  /** The account owns it (false: shared with it). */
  owned: boolean
  /** How it answered; null while it can't be reached. */
  connection: { secure: boolean; type: 'local' | 'remote' | 'relay' } | null
  checkedAt: string
  error: MediaServerError | null
  libraries: MediaLibrary[]
}

/** A Plex account linked to the user. */
export interface MediaAccount {
  id: number
  kind: 'plex'
  name: string
  link: 'self' | 'admin'
  state: 'offered' | 'accepted' | 'declined'
  linkedAt: string | null
  /** null: the servers weren't read yet (plex.tv didn't answer). */
  checkedAt: string | null
  /** token_invalid: plex.tv refused the sign-in; sign in again. */
  error: 'token_invalid' | null
  servers: MediaServer[]
}

export interface PlexSignIn {
  id: string
  authUrl: string
  expiresAt: string
}

export interface PlexSignInState {
  state: 'waiting' | 'linked'
  accountId: number | null
}

export const mediaKey = ['me', 'media'] as const

/** The user's linked accounts with their servers and libraries (from Framepage's database only). */
export function useMedia() {
  return useQuery({ queryKey: mediaKey, queryFn: async () => (await api<{ accounts: MediaAccount[] }>('/me/media')).accounts })
}

/** Starts a sign-in to Plex: the answer says where the user signs in. */
export function useStartPlexSignIn() {
  return useMutation({ mutationFn: () => api<PlexSignIn>('/me/media/plex/pin', post()) })
}

/** Asks once whether the user allowed Framepage on plex.tv. */
export function useCheckPlexSignIn() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (id: string) => api<PlexSignInState>(`/me/media/plex/pin/${encodeURIComponent(id)}`, post()),
    onSuccess: (s) => {
      if (s.state === 'linked') void qc.invalidateQueries({ queryKey: mediaKey })
    },
  })
}

/** Reads an account's servers and libraries again (asks plex.tv and the servers). */
export function useRefreshMediaAccount() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (id: number) => api<{ accounts: MediaAccount[] }>(`/me/media/accounts/${id}/refresh`, post()),
    // Refetch rather than write the answer: it may be older than a disconnect
    // made meanwhile, or belong to an account that has signed out since.
    onSuccess: () => qc.invalidateQueries({ queryKey: mediaKey }),
  })
}

/** Disconnects a linked account (its tokens are deleted; the list stays). */
export function useDisconnectMediaAccount() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (id: number) => api<void>(`/me/media/accounts/${id}`, { method: 'DELETE' }),
    onSettled: () => qc.invalidateQueries({ queryKey: mediaKey }),
  })
}
