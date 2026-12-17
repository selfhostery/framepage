import type { TFunction } from 'i18next'
import { keepPreviousData, useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import type { Language } from '../i18n'
import type { Category, CategoryFilter } from '../lib/categories'
import { accountOf, entryScope, fence, type CastCredit, type Fenced, type LibraryEntry, type LibraryEntryPatch, type Maker, type MovieSummary, type OnServer, type ServerFilter, type ServerProgress, type ServerRating, type Status, type Video, type Watches, tmdbLanguageQuery } from './catalog'
import { ApiError, api, post } from './client'
import { bellKey, type Suggestion } from './media'

/** One season in a series' answer. */
export interface SeasonSummary {
  /** 0 is Specials. */
  number: number
  name: string | null
  posterPath: string | null
  airDate: string | null
  episodeCount: number
  voteAverage: number | null
  /** How many of its episodes the user has watched. */
  watchedCount: number
}

/** The episode the user watches next. */
export interface UpNext {
  season: number
  episode: number
  name: string | null
  airDate: string | null
  stillPath: string | null
}

/** The user's progress in a series: regular episodes only (not Specials). */
export interface Progress {
  watched: number
  aired: number
  total: number
  /** The first aired episode not watched yet; null when none is left. */
  upNext: UpNext | null
}

export interface SeriesCast extends CastCredit {
  episodes: number | null
}

/** A series with its details (`GET /series/{id}`). */
export interface Series extends MovieSummary {
  tmdbId: number
  firstAirDate: string | null
  lastAirDate: string | null
  nextAirDate: string | null
  /** TMDB's: Returning Series, Ended, Canceled, In Production, Planned, Pilot. */
  status: string | null
  kind: string | null
  seasonCount: number
  episodeCount: number
  episodeRuntime: number | null
  genres: string[]
  /** Its categories (live action, animation, anime, documentary), in their fixed order. */
  categories: Category[]
  /** An administrator set the categories by hand; imports from TMDB keep them. */
  categoriesManual: boolean
  countries: string[]
  originalLanguage: string | null
  networks: string[]
  companies: string[]
  ageRating: { country: string; rating: string } | null
  overview: string | null
  backdropPath: string | null
  voteAverage: number | null
  voteCount: number | null
  imdbId: string | null
  posterCustom: boolean
  cast: SeriesCast[]
  /** The creators (and composer). */
  makers: Maker[]
  castCount: number
  crewCount: number
  trailer: Video | null
  videoCount: number
  /** The media servers the user can open where the whole series is; empty when none, and when access can't be known for sure. */
  onServers: OnServer[]
  /** The user's own rating of the series in Plex; null when none. */
  serverRating: ServerRating | null
  /** The newest episode in progress in Plex; null when none. */
  serverProgress: ServerProgress | null
  /** The plays of its episodes their media servers reported. */
  watches: Watches
  /** Open suggestions from the user's media servers for it. */
  suggestions: Suggestion[]
  /** In number order: Specials (0) first. */
  seasons: SeasonSummary[]
  progress: Progress
}

export interface Episode {
  number: number
  name: string | null
  overview: string | null
  airDate: string | null
  runtime: number | null
  stillPath: string | null
  voteAverage: number | null
  voteCount: number | null
  /** standard, finale, mid_season. */
  kind: string | null
  /** When the user marked it; null when not watched. */
  watchedAt: string | null
  /** A play of it in progress in Plex; null when none. */
  serverProgress: ServerProgress | null
}

/** One season with its episodes (`GET /series/{id}/seasons/{n}`). */
export interface Season extends SeasonSummary {
  series: { id: string; title: string }
  overview: string | null
  episodes: Episode[]
  /** The season's first actors (the number of episodes is in this season), its key crew, and the distinct people in all of it. */
  cast: SeriesCast[]
  makers: Maker[]
  castCount: number
  crewCount: number
}

/** A series in the user's library. */
export interface SeriesLibraryItem extends MovieSummary {
  entry: LibraryEntry
  categories: Category[]
  progress: Progress
  onServer: boolean
}

/** counts (per status) cover the chosen category and server filter; categoryCounts (per category) the library narrowed by the server filter. */
export interface MySeriesList {
  items: SeriesLibraryItem[]
  counts: Partial<Record<'all' | Status, number>>
  categoryCounts: Record<CategoryFilter, number>
  total: number
  hasServers: boolean
}

/** What marking episodes answers: the entry (maybe new, maybe a new status) and the progress. */
export interface WatchResult {
  entry: LibraryEntry | null
  progress: Progress
  /** Ended series, every regular episode watched, status not Watched: the status is the user's to set (see useOfferWatched). */
  allWatched: boolean
  /** Unmarked a Watched series so that not all aired episodes are watched: the status is the user's to set (see useOfferWatching). */
  notAllWatched: boolean
}

/** What to mark: one episode, a whole season, or everything up to an episode. */
export type WatchTarget =
  | { kind: 'episode'; season: number; episode: number }
  | { kind: 'season'; season: number }
  | { kind: 'upTo'; season: number; episode: number }

/** The season's name as TMDB gives it, else ours: "Season 2", "Specials". */
export function seasonLabel(t: TFunction, s: { number: number; name: string | null }): string {
  if (s.name) return s.name
  return s.number === 0 ? t('series.specials') : t('series.season', { n: s.number })
}

/** Has this date (YYYY-MM-DD) come, by the user's own clock? A missing date has not. */
export function hasAired(date: string | null): boolean {
  if (!date) return false
  const now = new Date()
  const today = `${now.getFullYear()}-${String(now.getMonth() + 1).padStart(2, '0')}-${String(now.getDate()).padStart(2, '0')}`
  return date <= today
}

/** "2022–" while it runs, "2008–2013" when it is over, "2022" for a single year. */
export function seriesYears(s: Pick<Series, 'firstAirDate' | 'lastAirDate' | 'status' | 'year'>): string {
  const first = s.firstAirDate?.slice(0, 4) ?? (s.year ? String(s.year) : '')
  if (!first) return ''
  const over = s.status === 'Ended' || s.status === 'Canceled'
  const last = s.lastAirDate?.slice(0, 4) ?? ''
  if (!over) return `${first}–`
  return last && last !== first ? `${first}–${last}` : first
}

/** Seasons in the order people browse them: the regular ones, then Specials. */
export function browseOrder<T extends { number: number }>(seasons: T[]): T[] {
  return [...seasons.filter((s) => s.number > 0), ...seasons.filter((s) => s.number === 0)]
}

/**
 * A series by its public id, for its page. The server imports it into the
 * catalog the first time anyone opens it.
 */
export function useSeries(id: string | null, lang: Language) {
  return useQuery({
    queryKey: ['series', lang, id],
    queryFn: () => api<Series>(`/series/${id}?lang=${lang}`),
    enabled: id !== null,
    retry: false,
    staleTime: 30_000,
  })
}

/** One season with its episodes and the user's marks. */
export function useSeason(id: string | null, season: number, lang: Language) {
  return useQuery({
    queryKey: ['season', lang, id, season],
    queryFn: () => api<Season>(`/series/${id}/seasons/${season}?lang=${lang}`),
    enabled: id !== null,
    retry: false,
    staleTime: 30_000,
    placeholderData: keepPreviousData,
  })
}

/** The whole cast and crew of a series, over all its seasons (`GET /series/{id}/credits`). */
export interface SeriesCredits {
  /** Every actor with all their characters and their number of episodes. */
  cast: SeriesCast[]
  /** The crew by department in the server's fixed order; a person once per department with all their jobs there. */
  departments: { department: string; people: Maker[] }[]
}

/** The full cast and crew of a series. It must be in the catalog (opening the series imports it), so ask once `enabled`. */
export function useSeriesCredits(id: string | null, lang: Language, enabled: boolean) {
  return useQuery({
    queryKey: ['seriesCredits', lang, id],
    queryFn: () => api<SeriesCredits>(`/series/${id}/credits?lang=${lang}`),
    enabled: enabled && id !== null,
    retry: false,
    staleTime: 30_000,
  })
}

/** The whole cast and crew of one season (`GET /series/{id}/seasons/{n}/credits`); the series must be in the catalog. */
export function useSeasonCredits(id: string | null, season: number, lang: Language, enabled: boolean) {
  return useQuery({
    queryKey: ['seasonCredits', lang, id, season],
    queryFn: () => api<SeriesCredits>(`/series/${id}/seasons/${season}/credits?lang=${lang}`),
    enabled: enabled && id !== null,
    retry: false,
    staleTime: 30_000,
  })
}

/** The people of one episode (`GET /series/{id}/seasons/{n}/episodes/{e}/credits`). */
export interface EpisodeCredits extends SeriesCredits {
  guestStars: CastCredit[]
  /** Who directed and wrote it. */
  makers: Maker[]
}

export function useEpisodeCredits(id: string | null, season: number, episode: number, lang: Language) {
  return useQuery({
    queryKey: ['episodeCredits', lang, id, season, episode],
    queryFn: () => api<EpisodeCredits>(`/series/${id}/seasons/${season}/episodes/${episode}/credits?lang=${lang}`),
    enabled: id !== null,
    retry: false,
    staleTime: 30_000,
  })
}

/** An episode's actor: a guest star of the episode, or one of the season's regular cast with their episodes in the season. */
export type EpisodeActor = CastCredit & { episodes?: number | null; guest?: boolean }

/** An episode's actors as one list: its guest stars first (marked as such), then the season's regular cast. */
export function episodeCast(c: EpisodeCredits): EpisodeActor[] {
  return [...c.guestStars.map((g) => ({ ...g, guest: true })), ...c.cast]
}

/** The user's series with their progress, filtered by status and sorted by the server. */
export function useMySeries(lang: Language, status: 'all' | Status, sort: string, category: CategoryFilter = 'all', server: ServerFilter = 'any', enabled = true) {
  return useQuery({
    queryKey: ['library', 'series', lang, status, sort, category, server],
    // Not asked while the user has series turned off (the server would refuse).
    enabled,
    queryFn: () => api<MySeriesList>(`/library?type=series&lang=${lang}&status=${status}&sort=${sort}&category=${category}&onServer=${server}`),
    placeholderData: keepPreviousData,
  })
}

function invalidateSeries(qc: ReturnType<typeof useQueryClient>) {
  // A tick may take a suggestion from Plex away: the bell too.
  void qc.invalidateQueries({ queryKey: bellKey })
  void qc.invalidateQueries({ queryKey: ['series'] })
  void qc.invalidateQueries({ queryKey: ['season'] })
  void qc.invalidateQueries({ queryKey: ['library'] })
}

function watchRequest(id: string, target: WatchTarget, watched: boolean): Promise<WatchResult> {
  const method = watched ? 'PUT' : 'DELETE'
  switch (target.kind) {
    case 'episode':
      return api<WatchResult>(`/series/${id}/seasons/${target.season}/episodes/${target.episode}/watched`, { method })
    case 'season':
      return api<WatchResult>(`/series/${id}/seasons/${target.season}/watched`, { method })
    case 'upTo':
      return api<WatchResult>(`/series/${id}/watched-up-to`, post({ season: target.season, episode: target.episode }))
  }
}

/**
 * Marks episodes watched, or not. One episode shows its mark at once (and
 * takes it back if the server refuses); then the series, its seasons and the
 * library are fetched again, since the status may have moved. The series' changes
 * share one scope with its status and rating, so they reach the server in order.
 */
export function useWatch(id: string, lang: Language) {
  const qc = useQueryClient()
  const m = useMutation({
    mutationKey: ['watch', id],
    scope: entryScope(id),
    mutationFn: (v: { target: WatchTarget; watched: boolean } & Fenced) => {
      fence(qc, v)
      return watchRequest(id, v.target, v.watched)
    },
    onMutate: async ({ target, watched }) => {
      const account = accountOf(qc)
      if (target.kind !== 'episode') return { account }
      const key = ['season', lang, id, target.season]
      await qc.cancelQueries({ queryKey: key })
      const before = qc.getQueryData<Season>(key)
      if (before) {
        const at = watched ? new Date().toISOString() : null
        const was = before.episodes.find((e) => e.number === target.episode)?.watchedAt != null
        qc.setQueryData<Season>(key, {
          ...before,
          watchedCount: before.watchedCount + (watched === was ? 0 : watched ? 1 : -1),
          episodes: before.episodes.map((e) => (e.number === target.episode ? { ...e, watchedAt: watched ? (e.watchedAt ?? at) : null } : e)),
        })
      }
      return { key, before, account }
    },
    onError: (_e, _v, ctx) => {
      if (ctx?.key && ctx.before && ctx.account === accountOf(qc)) qc.setQueryData(ctx.key, ctx.before)
    },
    onSettled: () => invalidateSeries(qc),
  })
  // The account is taken when the change is made, not when it is sent.
  return {
    ...m,
    mutate: (v: { target: WatchTarget; watched: boolean }, o?: Parameters<typeof m.mutate>[1]) => m.mutate({ ...v, account: accountOf(qc) }, o),
    // A promise still settles after the component that started it is gone (mutate's own callbacks would not run then).
    mutateAsync: (v: { target: WatchTarget; watched: boolean }) => m.mutateAsync({ ...v, account: accountOf(qc) }),
  }
}

/** Adds a series to the library with a status. */
export function useAddSeries(lang: Language) {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (v: { id: string; status: Status }) => api<MovieSummary & { entry: LibraryEntry }>(`/library?lang=${lang}`, post(v)),
    onSuccess: () => invalidateSeries(qc),
  })
}

/**
 * Changes a series' status or rating: shown at once, taken back if the server
 * refuses, in the series' scope (see useUpdateEntry for movies).
 */
export function useUpdateSeriesEntry(id: string, lang: Language) {
  const qc = useQueryClient()
  const key = ['series', lang, id]
  const mutationKey = ['entry', id]
  const m = useMutation({
    mutationKey,
    scope: entryScope(id),
    mutationFn: (v: { patch: LibraryEntryPatch } & Fenced) => {
      fence(qc, v)
      return api<LibraryEntry>(`/library/${id}`, { method: 'PATCH', body: JSON.stringify(v.patch) })
    },
    onMutate: async ({ patch }) => {
      await qc.cancelQueries({ queryKey: key })
      const before = qc.getQueryData<Series>(key)
      if (before?.entry) {
        const entry = { ...before.entry, ...patch }
        if (patch.status === 'planning') entry.rating = null
        qc.setQueryData<Series>(key, { ...before, entry })
      }
      return { before, account: accountOf(qc) }
    },
    onError: (e, _v, ctx) => {
      if (ctx && ctx.account !== accountOf(qc)) return
      const gone = e instanceof ApiError && e.code === 'not_in_library'
      if (!gone && ctx?.before) qc.setQueryData(key, ctx.before)
      if (gone || qc.isMutating({ mutationKey }) <= 1) void qc.invalidateQueries({ queryKey: key })
    },
    onSuccess: async (entry, _v, ctx) => {
      if (ctx.account !== accountOf(qc)) return
      await qc.cancelQueries({ queryKey: key })
      const cur = qc.getQueryData<Series>(key)
      const last = qc.isMutating({ mutationKey }) <= 1
      if (cur?.entry && last) qc.setQueryData<Series>(key, { ...cur, entry })
      // A change by hand may have changed the suggestions from Plex.
      if (last) void qc.invalidateQueries({ queryKey: key })
      void qc.invalidateQueries({ queryKey: bellKey })
      void qc.invalidateQueries({ queryKey: ['library'] })
    },
  })
  return {
    ...m,
    mutate: (v: { patch: LibraryEntryPatch }, o?: Parameters<typeof m.mutate>[1]) => m.mutate({ ...v, account: accountOf(qc) }, o),
    // A promise still settles after the component that started it is gone.
    mutateAsync: (v: { patch: LibraryEntryPatch }) => m.mutateAsync({ ...v, account: accountOf(qc) }),
  }
}

/** The series' page on themoviedb.org, a link the user opens on purpose. */
export function tmdbSeriesUrl(tmdbId: number, lang: Language): string {
  return `https://www.themoviedb.org/tv/${tmdbId}${tmdbLanguageQuery(lang)}`
}
