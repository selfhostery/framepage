import { useMutation, useQuery, useQueryClient, type QueryClient } from '@tanstack/react-query'
import type { Language } from '../i18n'
import { meKey, type User } from './auth'
import type { Status } from './catalog'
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
      // A sync that ended may have brought suggestions.
      if (before?.syncing && !now.syncing) for (const queryKey of [unmatchedKey, bellKey, ['movie'], ['series']]) void qc.invalidateQueries({ queryKey })
      return now
    },
    refetchInterval: (q) => (q.state.data?.syncing ? SYNC_POLL_MS : false),
  })
}

/** "Sync now": nudges the background sync; useMedia follows it. */
export function useSyncMedia() {
  const qc = useQueryClient()
  const account = () => qc.getQueryData<User | null>(meKey)?.id ?? null
  return useMutation({
    mutationFn: () => api<MediaState>('/me/media/sync', post()),
    onMutate: () => ({ account: account() }),
    // The answer says the sync runs, so useMedia sees it end however short it
    // is; the not-matched list and the bell too, for a sync that was over at once.
    // Not when another account signed in meanwhile: the answer isn't theirs.
    onSuccess: (state, _v, ctx) => {
      if (ctx.account !== account()) return
      qc.setQueryData(mediaKey, state)
      return Promise.all([qc.invalidateQueries({ queryKey: mediaKey, exact: true }), qc.invalidateQueries({ queryKey: unmatchedKey }), qc.invalidateQueries({ queryKey: bellKey })])
    },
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

/**
 * A change Plex suggests for a title (docs/media-servers.md): `list` gives
 * the title `status` (adding it when it is not in the list) and ticks the
 * `episodes`; `rating` sets the rating, or removes it when null. Nothing
 * changes until the user accepts it.
 */
export interface Suggestion {
  id: number
  version: number
  kind: 'list' | 'rating'
  status?: Status
  episodes?: { season: number; number: number }[]
  rating?: number | null
  /** Where the newest event behind it happened; null when unknown. */
  server: string | null
  eventAt: string
}

/** What the user's answers did. */
export interface SuggestionsApplied {
  added: number
  changed: number
  rated: number
  declined: number
  /** Answers that were not applied: the suggestion changed since (`changed`), or the list doesn't allow the rating now. */
  skipped: { id: number; reason: 'changed' | 'not_allowed' }[]
}

/** What waits for the user: the titles with suggestions and the notifications. */
export interface Bell {
  count: number
  suggestions: {
    titles: number
    recent: { id: string; type: 'movie' | 'series'; title: string; year: number | null; posterPath: string }[]
  }
  notifications: { id: number; kind: 'link_offer' | 'sync_ready'; createdAt: string }[]
}

export const bellKey = ['me', 'notifications'] as const

/** How often the bell asks again while a page is open (it reads Framepage's database only). */
const BELL_POLL_MS = 60_000

/** The bell's count and list, the titles in the interface's language. */
export function useBell(lang: Language) {
  return useQuery({ queryKey: [...bellKey, lang], queryFn: () => api<Bell>(`/me/notifications?lang=${lang}`), refetchInterval: BELL_POLL_MS })
}

export type SuggestionRef = { id: number; version: number }

/** Accepts or declines suggestions; the title pages, the lists and the bell follow. */
export function useApplySuggestions() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (answers: { accept?: SuggestionRef[]; decline?: SuggestionRef[] }) => api<SuggestionsApplied>('/me/media/suggestions/apply', post(answers)),
    onSettled: () => Promise.all([bellKey, ['movie'], ['series'], ['season'], ['list'], ['search']].map((queryKey) => qc.invalidateQueries({ queryKey }))),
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
