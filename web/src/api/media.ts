import { keepPreviousData, useInfiniteQuery, useMutation, useQuery, useQueryClient, type QueryClient } from '@tanstack/react-query'
import type { Language } from '../i18n'
import { meKey, type Account } from './auth'
import type { MovieCategory } from '../lib/categories'
import type { Status } from './catalog'
import { ApiError, api, post } from './client'

/** A library a linked account can open on a server. */
export interface MediaLibrary {
  key: string
  title: string
  /** movie, show; other kinds (artist: music, photo) are listed but never read. */
  type: string
  /** Framepage reads it: the user chose it. */
  read: boolean
  /** Framepage can read it (movies and shows). */
  supported: boolean
  /** Movies or series of a type the user turned off: it can't be turned on until the type is on again (one read already stays). */
  typeOff: boolean
  /** Its movies, series, tracks or photos on the server. */
  size: number
  /** A library of shows: its episodes on the server; null for other kinds. */
  episodes: number | null
  /** Its movies or series stored by Framepage, as last read. */
  items: number
  /** When its items were last read; null: not yet, or not read. */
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

/** A Plex account (or a profile of a Plex Home) connected to the user. */
export interface MediaServerAccount {
  id: number
  kind: 'plex'
  name: string
  linkedAt: string
  /** null: the servers weren’t read yet (its first sync reads them, or plex.tv didn’t answer). */
  checkedAt: string | null
  /** When its last sync ended; null: never. */
  syncedAt: string | null
  /**
   * choose: the libraries to read aren't chosen yet; reading: its first read
   * (or the read of a library turned on) runs; ready: it can be imported from.
   */
  phase: 'choose' | 'reading' | 'ready'
  /** How far its first read got; null when it was read already. */
  firstRead: FirstRead | null
  /** token_invalid: plex.tv refused the sign-in; sign in again. */
  error: 'token_invalid' | null
  servers: MediaServer[]
}

/**
 * How far an account's first read got (docs/media-servers.md, "the first
 * connection"): `done` of `total` items (`libraries`) or titles brought
 * into the catalog (`details`); 0 of 0 for the other steps.
 */
export interface FirstRead {
  step: 'waiting' | 'servers' | 'libraries' | 'matching' | 'watched' | 'details'
  done: number
  total: number
}

/** A sign-in in progress: its code is entered on plex.tv/link. */
export interface PlexSignIn {
  id: string
  /** The short code to enter on `linkUrl`. */
  code: string
  linkUrl: string
  expiresAt: string
  /** Seconds the code still lives by the server's clock (at most 900): the countdown starts from the answer. */
  expiresIn: number
}

/** A profile of the Plex Home of the account that entered the code. */
export interface PlexProfile {
  id: number
  name: string
  /** The Home's owner. */
  admin: boolean
  /** A managed user (no plex.tv account of their own). */
  managed: boolean
  /** Picking it needs the profile's PIN. */
  protected: boolean
}

export interface PlexSignInState {
  state: 'waiting' | 'choose_profile' | 'linked'
  accountId: number | null
  /** choose_profile: the profiles to pick from. */
  profiles: PlexProfile[] | null
}

/** What Settings → Media servers shows. */
export interface MediaState {
  accounts: MediaServerAccount[]
  /** A sync the user asked for ("Sync now", or the first one) waits or runs. */
  syncing: boolean
  /** How many movies and shows of the user's libraries are not matched. */
  unmatched: number
}

/** Why an item is not matched. */
export type UnmatchedReason = 'no_ids' | 'unknown_id' | 'no_year' | 'several'

export const mediaKey = ['me', 'media'] as const
export const importKey = ['me', 'media', 'import'] as const

/** How often the settings ask whether a sync the user asked for is done. */
const SYNC_POLL_MS = 2000

/**
 * The user's linked accounts with their servers and libraries (from
 * Framepage's database only). While a sync the user asked for runs, it is
 * read again every two seconds; when it ends, the import pages too.
 */
export function useMedia() {
  const qc = useQueryClient()
  return useQuery({
    queryKey: mediaKey,
    queryFn: async () => {
      const before = qc.getQueryData<MediaState>(mediaKey)
      const now = await api<MediaState>('/me/media')
      // A sync that ended may have brought suggestions, and changed what is on the user's servers.
      if (before?.syncing && !now.syncing) for (const queryKey of [importKey, bellKey, syncKey, ['movie'], ['series'], ['library']]) void qc.invalidateQueries({ queryKey })
      return now
    },
    refetchInterval: (q) => (q.state.data?.syncing ? SYNC_POLL_MS : false),
  })
}

/** "Sync now": nudges the background sync; useMedia follows it. */
export function useSyncMedia() {
  const qc = useQueryClient()
  const account = () => qc.getQueryData<Account | null>(meKey)?.id ?? null
  return useMutation({
    mutationFn: () => api<MediaState>('/me/media/sync', post()),
    onMutate: () => ({ account: account() }),
    // The answer says the sync runs, so useMedia sees it end however short it
    // is; the import pages and the bell too, for a sync that was over at once.
    // Not when another account signed in meanwhile: the answer isn't theirs.
    onSuccess: (state, _v, ctx) => {
      if (ctx.account !== account()) return
      qc.setQueryData(mediaKey, state)
      return Promise.all([qc.invalidateQueries({ queryKey: mediaKey, exact: true }), qc.invalidateQueries({ queryKey: importKey }), qc.invalidateQueries({ queryKey: bellKey })])
    },
  })
}

/** Starts a sign-in to Plex: the answer is the code to enter on plex.tv/link. */
export function useStartPlexSignIn() {
  return useMutation({ mutationFn: () => api<PlexSignIn>('/me/media/plex/pin', post()) })
}

/** Asks once whether the code was entered on plex.tv/link. */
export function useCheckPlexSignIn() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (id: string) => linkedAnyway(qc, () => api<PlexSignInState>(`/me/media/plex/pin/${encodeURIComponent(id)}`, post())),
    onSuccess: (s) => {
      if (s.state === 'linked') void qc.invalidateQueries({ queryKey: mediaKey })
    },
  })
}

/** Connects the Plex Home profile the user picked (with its PIN, when it has one). */
export function useChoosePlexProfile() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (v: { id: string; profileId: number; pin: string | null }) =>
      linkedAnyway(qc, () =>
        api<PlexSignInState>(`/me/media/plex/pin/${encodeURIComponent(v.id)}/profile`, post({ profileId: v.profileId, pin: v.pin })),
      ),
    onSuccess: (s) => {
      if (s.state === 'linked') void qc.invalidateQueries({ queryKey: mediaKey })
    },
  })
}

/** Answers that say for sure that nothing was connected. */
const NOT_LINKED = new Set(['validation_failed', 'plex_account_taken', 'plex_profile_not_found'])

/**
 * Runs a sign-in request; when it fails, reads the accounts again: the
 * server may have connected the account although its answer was lost (a
 * dropped connection, a proxy's timeout, or the retry of a sign-in that is
 * already finished). An account that is new since, or no longer refused,
 * is answered as "linked".
 */
async function linkedAnyway(qc: QueryClient, request: () => Promise<PlexSignInState>): Promise<PlexSignInState> {
  const before = qc.getQueryData<MediaState>(mediaKey)
  try {
    return await request()
  } catch (e) {
    if (!before || (e instanceof ApiError && NOT_LINKED.has(e.code))) throw e
    let now: MediaState
    try {
      now = await api<MediaState>('/me/media')
    } catch {
      throw e
    }
    const was = new Map(before.accounts.map((a) => [a.id, a]))
    const linked = now.accounts.find((a) => a.error === null && (!was.has(a.id) || was.get(a.id)?.error !== null))
    if (!linked) throw e
    return { state: 'linked', accountId: linked.id, profiles: null }
  }
}

/** The media state and what depends on it: "On your server" on the title pages and in the library. */
function invalidateMedia(qc: QueryClient) {
  return Promise.all([mediaKey, ['movie'], ['series'], ['library']].map((queryKey) => qc.invalidateQueries({ queryKey })))
}

/**
 * Chooses the libraries of an account Framepage reads (all of them; the
 * others are off). The first choice starts the account's first read.
 */
export function useChooseMediaLibraries() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (v: { id: number; libraries: { server: number; key: string }[] }) =>
      api<MediaState>(`/me/media/server-accounts/${v.id}/libraries`, { method: 'PUT', body: JSON.stringify({ libraries: v.libraries }) }),
    onSuccess: () => invalidateMedia(qc),
  })
}

/** Reads an account's servers and libraries again (asks plex.tv and the servers). */
export function useRefreshMediaServerAccount() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (id: number) => api<MediaState>(`/me/media/server-accounts/${id}/refresh`, post()),
    // Refetch rather than write the answer: it may be older than a disconnect
    // made meanwhile, or belong to an account that has signed out since.
    onSuccess: () => invalidateMedia(qc),
  })
}

/**
 * A change Plex suggests for a title (docs/media-servers.md): `library` gives
 * the title `status` (adding it when it is not in the library) and ticks the
 * `episodes`; `rating` sets the rating, or removes it when null. Nothing
 * changes until the user accepts it.
 */
export interface Suggestion {
  id: number
  version: number
  kind: 'library' | 'rating'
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
  /** Answers that were not applied: the suggestion changed since (`changed`), or the library doesn't allow the rating now. */
  skipped: { id: number; reason: 'changed' | 'not_allowed' }[]
}

/** What waits for the user: the titles with suggestions and the notifications. */
export interface Bell {
  count: number
  suggestions: {
    titles: number
    recent: { id: string; type: 'movie' | 'series'; title: string; year: number | null; posterPath: string }[]
  }
  notifications: {
    id: number
    kind: 'import_ready' | 'plex_signin' | 'server_down'
    createdAt: string
    /** What it is about: the server (server_down) and the Plex account (plex_signin, import_ready). */
    server: string | null
    account: string | null
    /** import_ready: the Plex account whose titles wait, and how many. */
    accountId: number | null
    titles: number | null
  }[]
}

export const bellKey = ['me', 'notifications'] as const

/** How often the bell asks again while a page is open (it reads Framepage's database only). */
const BELL_POLL_MS = 60_000

/** The bell's count and list, the titles in the interface's language. */
export function useBell(lang: Language) {
  return useQuery({ queryKey: [...bellKey, lang], queryFn: () => api<Bell>(`/me/notifications?lang=${lang}`), refetchInterval: BELL_POLL_MS })
}

export type SuggestionRef = { id: number; version: number }

/** Accepts or declines suggestions; the title pages, the library and the bell follow. */
export function useApplySuggestions() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (answers: { accept?: SuggestionRef[]; decline?: SuggestionRef[] }) => api<SuggestionsApplied>('/me/media/suggestions/apply', post(answers)),
    onSettled: () => invalidateAnswered(qc),
  })
}

/** What depends on the answers to suggestions: the title pages, the library, the bell and the sync screen. */
function invalidateAnswered(qc: QueryClient) {
  return Promise.all([bellKey, syncKey, ['movie'], ['series'], ['season'], ['library'], ['search']].map((queryKey) => qc.invalidateQueries({ queryKey })))
}

/** The group of a row on the sync screen, in the screen's order. */
export const SUGGESTION_GROUPS = ['add', 'status', 'episodes', 'rating'] as const
export type SuggestionGroup = (typeof SUGGESTION_GROUPS)[number]

/** A suggestion as the sync screen shows it: with its title and what the user has now. */
export interface SuggestionRow extends Suggestion {
  group: SuggestionGroup
  title: { id: string; type: 'movie' | 'series'; title: string; year: number | null; posterPath: string }
  current: { status: Status | null; rating: number | null }
  library: string | null
  removedAt: string | null
  /** How far the movie was played in Plex, in percent; null when no play is in progress. */
  progress: number | null
}

/** One page of the sync screen. */
export interface SuggestionsPage {
  asOf: string
  reading: boolean
  total: number
  titles: number
  matching: number
  groups: Record<SuggestionGroup, number>
  items: SuggestionRow[]
  next: number | null
}

/** The sync screen's filters (empty: all). */
export interface SyncFilters {
  type: 'movie' | 'series' | null
  server: number | null
  library: string | null
  q: string
}

export const syncKey = ['me', 'media', 'suggestions'] as const

/** How many rows one request of the sync screen reads (the most the API gives). */
const SYNC_PAGE = 500

/**
 * The sync screen's rows that match the filters, every page of them, read
 * as of one moment (`asOf`): the first answer gives it, and the screen keeps
 * it until the user answers (`snapshot` changes then), so the list doesn't
 * fill up while the user looks at it. From Framepage's database only.
 */
export function useSyncScreen(lang: Language, filters: SyncFilters, snapshot: number, asOf: string | null, enabled = true) {
  return useInfiniteQuery({
    queryKey: [...syncKey, lang, snapshot, filters],
    // Not until the interface speaks the account's language: no list in the wrong one first.
    enabled,
    // The first page reads as of asOf (null: now); the next ones as of the first.
    initialPageParam: { offset: 0, asOf },
    queryFn: async ({ pageParam }) => {
      const p = new URLSearchParams({ lang, limit: String(SYNC_PAGE), offset: String(pageParam.offset) })
      // A refetch of the first page (after a sync) keeps the cutoff the screen settled on.
      const at = pageParam.offset === 0 ? (asOf ?? pageParam.asOf) : pageParam.asOf
      if (at) p.set('asOf', at)
      if (filters.type) p.set('type', filters.type)
      if (filters.server !== null) p.set('server', String(filters.server))
      if (filters.server !== null && filters.library !== null) p.set('library', filters.library)
      if (filters.q.trim()) p.set('q', filters.q.trim())
      return api<SuggestionsPage>(`/me/media/suggestions?${p}`)
    },
    getNextPageParam: (last) => (last.next === null ? undefined : { offset: last.next, asOf: last.asOf }),
    // A new filter shows the old rows until its own come (no flash of "Loading…").
    placeholderData: keepPreviousData,
  })
}

/** The most answers one request carries (the API takes 5000). */
const ANSWERS_PER_REQUEST = 2000

/**
 * The sync screen's answers: Sync accepts the ticked rows, Decline declines
 * them; `declineRest` (with the list's `asOf`) declines everything else the
 * screen showed — Decline all. Many
 * answers go in several requests, in the order given (the library changes
 * before the ratings: a rating may need its title in the library), the rest
 * with the last one.
 */
export function useSyncAnswers() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: async (a: { accept?: SuggestionRef[]; decline?: SuggestionRef[]; declineRest?: boolean; asOf?: string }) => {
      // The requests go one after another: if the account signed out meanwhile
      // (or another one signed in), the rest must not go with someone else's cookie.
      const accountId = qc.getQueryData<Account | null>(meKey)?.id
      const all = [...(a.accept ?? []).map((r) => ['accept', r] as const), ...(a.decline ?? []).map((r) => ['decline', r] as const)]
      const sum: SuggestionsApplied = { added: 0, changed: 0, rated: 0, declined: 0, skipped: [] }
      let i = 0
      do {
        const chunk = all.slice(i, i + ANSWERS_PER_REQUEST)
        i += ANSWERS_PER_REQUEST
        const last = i >= all.length
        const body = {
          accept: chunk.filter(([k]) => k === 'accept').map(([, r]) => r),
          decline: chunk.filter(([k]) => k === 'decline').map(([, r]) => r),
          ...(last && a.declineRest ? { declineRest: true, asOf: a.asOf } : {}),
        }
        if (qc.getQueryData<Account | null>(meKey)?.id !== accountId) {
          throw new ApiError(401, 'account_changed', 'the account that gave these answers is no longer signed in')
        }
        const r = await api<SuggestionsApplied>('/me/media/suggestions/apply', post(body))
        sum.added += r.added
        sum.changed += r.changed
        sum.rated += r.rated
        sum.declined += r.declined
        sum.skipped.push(...r.skipped)
      } while (i < all.length)
      return sum
    },
    onSettled: () => invalidateAnswered(qc),
  })
}

/** Disconnects a connected account (its tokens are deleted; the library stays). */
export function useDisconnectMediaServerAccount() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (id: number) => api<void>(`/me/media/server-accounts/${id}`, { method: 'DELETE' }),
    onSettled: () => invalidateMedia(qc),
  })
}

/** A filter of the import page: the state of its rows (unmatched is a tab of its own). */
export type ImportFilter = 'new' | 'different' | 'same' | 'unmatched'

/** A tab of the import page's types of titles. */
export type ImportType = 'movie' | 'series'

/** A movie or series of the libraries (one row per title, whatever libraries have it), compared with the user's library (docs/media-servers.md, "Import from Plex"). */
export interface ImportRow {
  /** The item's id on the server's list (Ignore takes it). */
  id: number
  type: ImportType
  /** As Plex knows it. */
  title: string
  year: number | null
  state: ImportFilter
  /** The title in Framepage; null: not matched. */
  titleId: string | null
  /** The title's categories in the catalog. */
  categories: MovieCategory[]
  posterPath: string
  /** Not matched: where the item is in Plex. */
  library: { server: { id: number; name: string }; title: string } | null
  /** What Plex says; null: not matched. */
  plex: {
    status: 'planning' | 'watching' | 'completed'
    watchedAt: string | null
    progress: number | null
    episodesWatched: number | null
    episodesAired: number | null
    rating: number | null
    plays: number
  } | null
  /** The user's entry; null: not in the library. */
  mine: { status: Status; rating: number | null } | null
  /** What the import gives by default: Plex's, never backwards. */
  defaultStatus: Status | null
  /** The user's Paused or Dropped meets another status of Plex's: both are shown. */
  conflict: boolean
  /** Plex's status is behind the user's, which stays. */
  heldBack: boolean
  /** A series: the episodes watched in Plex the user hasn't ticked. */
  episodesToTick: number
  reason: UnmatchedReason | null
  candidates: { title: string; year: number | null }[]
  file: string | null
  ignored: boolean
}

/** One page of the import page's rows. */
export interface ImportPage {
  /** The tabs of the types, with how many titles each can import (new and different). */
  types: { type: ImportType; ready: number }[]
  /** Items not matched, the ignored ones left out: the tab Not matched. */
  unmatched: number
  /** The rows' type; null on Not matched. */
  type: ImportType | null
  filter: ImportFilter
  categories: MovieCategory[]
  /** The type's titles by state, of the categories asked. */
  counts: Record<Exclude<ImportFilter, 'unmatched'>, number>
  /** The type's titles by category, of the filter asked. */
  categoryCounts: Partial<Record<MovieCategory, number>>
  matching: number
  ignored: number
  /** Titles of the libraries Framepage can't get: the server has no TMDB key (0 with one). */
  noKey: number
  /** With a TMDB key: matched titles not fetched yet; Read again gets them. */
  waiting: number
  items: ImportRow[]
}

/** What the import page shows: a type (null: the first with something to import), a filter, the categories (none: all), a search, the ignored items too. */
export interface ImportQuery {
  type: ImportType | null
  filter: ImportFilter
  categories: MovieCategory[]
  q: string
  ignored: boolean
}

/** How many rows one request of the import page reads (the most the API gives). */
const IMPORT_PAGE = 500

/** The import page of an account, every page of its rows as asked for (from Framepage's database only). */
export function usePlexImport(lang: Language, accountId: number, query: ImportQuery, enabled: boolean) {
  return useInfiniteQuery({
    queryKey: [...importKey, accountId, lang, query],
    enabled,
    initialPageParam: 0,
    queryFn: ({ pageParam }) => {
      const p = new URLSearchParams({ lang, filter: query.filter, limit: String(IMPORT_PAGE), offset: String(pageParam) })
      if (query.filter !== 'unmatched') {
        if (query.type !== null) p.set('type', query.type)
        for (const c of query.categories) p.append('category', c)
      }
      if (query.q.trim()) p.set('q', query.q.trim())
      if (query.ignored) p.set('ignored', 'true')
      return api<ImportPage>(`/me/media/server-accounts/${accountId}/import?${p}`)
    },
    getNextPageParam: (last, pages) => {
      const read = pages.reduce((n, pg) => n + pg.items.length, 0)
      return read < last.matching && last.items.length > 0 ? read : undefined
    },
    // Another tab or filter shows the old rows until its own come (no flash of "Loading…").
    placeholderData: keepPreviousData,
  })
}

/** A title picked on the import page. */
export interface ImportPick {
  id: string
  status?: Status
  rating?: boolean
}

/** What an import did. */
export interface ImportResult {
  titles: number
  added: number
  updated: number
  ratings: number
  plays: number
  movies: number
  series: number
  /** Of the titles imported, those that still differ from Plex (a status kept, statuses or ratings left out). */
  different: number
}

/** Imports the titles picked; the import pages, the library and the bell follow. */
export function useApplyPlexImport() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (v: { accountId: number; statuses: boolean; ratings: boolean; titles: ImportPick[] }) =>
      api<ImportResult>(`/me/media/server-accounts/${v.accountId}/import`, post({ statuses: v.statuses, ratings: v.ratings, titles: v.titles })),
    onSettled: () => Promise.all([importKey, mediaKey, ...[bellKey, syncKey, ['movie'], ['series'], ['season'], ['library'], ['search']]].map((queryKey) => qc.invalidateQueries({ queryKey }))),
  })
}

/** Ignores an item that isn't matched, or shows it again. */
export function useIgnoreMediaItem() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (v: { id: number; ignored: boolean }) => api<void>(`/me/media/items/${v.id}/ignore`, { method: v.ignored ? 'PUT' : 'DELETE' }),
    onSettled: () => Promise.all([importKey, mediaKey].map((queryKey) => qc.invalidateQueries({ queryKey, exact: queryKey === mediaKey }))),
  })
}
