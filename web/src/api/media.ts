import { useMutation, useQuery, useQueryClient, type QueryClient } from '@tanstack/react-query'
import { api, post } from './client'

/** A library a linked account can open on a server. */
export interface MediaLibrary {
  key: string
  title: string
  type: 'movie' | 'show'
  /** Its movies or shows, as last read. */
  items: number
  /** When its items were last read; null: not yet. */
  syncedAt: string | null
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
  /** When every library listed was last read; null when one never was. */
  syncedAt: string | null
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
  /** When its last sync ended; null: never. */
  syncedAt: string | null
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

/** What Settings → Media servers shows. */
export interface MediaState {
  accounts: MediaAccount[]
  /** A sync the user asked for ("Sync now", or the first one) waits or runs. */
  syncing: boolean
  /** How many movies and shows of the user's libraries are not matched. */
  unmatched: number
}

/** Why an item is not matched. */
export type UnmatchedReason = 'no_ids' | 'unknown_id' | 'no_year' | 'several'

/** A movie or a show of the user's libraries that is not matched to TMDB. */
export interface UnmatchedItem {
  id: number
  server: { id: number; name: string }
  library: { key: string; title: string }
  type: 'movie' | 'show'
  title: string
  year: number | null
  file: string | null
  imdbId: string | null
  tvdbId: number | null
  reason: UnmatchedReason
  candidates: { title: string; year: number | null }[]
}

export const mediaKey = ['me', 'media'] as const
export const unmatchedKey = ['me', 'media', 'unmatched'] as const

/** How often the settings ask whether a sync the user asked for is done. */
const SYNC_POLL_MS = 2000

/**
 * The user's linked accounts with their servers and libraries (from
 * Framepage's database only). While a sync the user asked for runs, it is
 * read again every two seconds; when it ends, the not-matched list too.
 */
export function useMedia() {
  const qc = useQueryClient()
  return useQuery({
    queryKey: mediaKey,
    queryFn: async () => {
      const before = qc.getQueryData<MediaState>(mediaKey)
      const now = await api<MediaState>('/me/media')
      if (before?.syncing && !now.syncing) void qc.invalidateQueries({ queryKey: unmatchedKey })
      return now
    },
    refetchInterval: (q) => (q.state.data?.syncing ? SYNC_POLL_MS : false),
  })
}

/** "Sync now": nudges the background sync; useMedia follows it. */
export function useSyncMedia() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: () => api<MediaState>('/me/media/sync', post()),
    // The list of what is not matched too: a short sync may be over before
    // the settings read it again.
    onSuccess: () => Promise.all([qc.invalidateQueries({ queryKey: mediaKey, exact: true }), qc.invalidateQueries({ queryKey: unmatchedKey })]),
  })
}

/** The items of the user's libraries that are not matched (from Framepage's database only). */
export function useUnmatchedMedia() {
  return useQuery({
    queryKey: unmatchedKey,
    queryFn: () => api<{ items: UnmatchedItem[]; pending: number }>('/me/media/unmatched'),
  })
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
/** The media state and what depends on it: "On your server" on the title pages and in the lists. */
function invalidateMedia(qc: QueryClient) {
  return Promise.all([mediaKey, ['movie'], ['series'], ['list']].map((queryKey) => qc.invalidateQueries({ queryKey })))
}

export function useRefreshMediaAccount() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (id: number) => api<MediaState>(`/me/media/accounts/${id}/refresh`, post()),
    // Refetch rather than write the answer: it may be older than a disconnect
    // made meanwhile, or belong to an account that has signed out since.
    onSuccess: () => invalidateMedia(qc),
  })
}

/** Disconnects a linked account (its tokens are deleted; the list stays). */
export function useDisconnectMediaAccount() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (id: number) => api<void>(`/me/media/accounts/${id}`, { method: 'DELETE' }),
    onSettled: () => invalidateMedia(qc),
  })
}
