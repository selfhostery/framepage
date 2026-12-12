import type { TFunction } from 'i18next'
import type { LibraryEntry } from '../api/catalog'
import type { Suggestion } from '../api/media'
import { formatRating } from './rating'
import { STATUS_TEXT } from './status'

/** "1–3, 5": episode numbers (sorted) as ranges. */
export function numberRanges(numbers: number[]): string {
  const runs: [number, number][] = []
  for (const n of numbers) {
    const last = runs.at(-1)
    if (last && n === last[1] + 1) last[1] = n
    else runs.push([n, n])
  }
  return runs.map(([a, b]) => (a === b ? String(a) : `${a}–${b}`)).join(', ')
}

/** "episodes 1–5 of season 1, episode 1 of season 2": what a suggestion ticks, by season. */
export function episodesText(t: TFunction, episodes: { season: number; number: number }[]): string {
  const bySeason = new Map<number, number[]>()
  for (const e of episodes) bySeason.set(e.season, [...(bySeason.get(e.season) ?? []), e.number])
  return [...bySeason]
    .map(([season, numbers]) =>
      season === 0
        ? t('suggest.specials', { count: numbers.length, numbers: numberRanges(numbers) })
        : t('suggest.episodes', { count: numbers.length, numbers: numberRanges(numbers), season }),
    )
    .join(', ')
}

/** A rating suggestion can be accepted only while the title's status allows a rating. */
export function ratingWaits(s: Suggestion, entry: LibraryEntry | null): boolean {
  return s.kind === 'rating' && (entry === null || entry.status === 'planning')
}

/**
 * The sentence of a suggestion on a title's page: what Plex saw and what
 * accepting it does, with the user's current value beside the suggested one.
 */
export function suggestionText(t: TFunction, locale: string, s: Suggestion, entry: LibraryEntry | null): string {
  if (s.kind === 'rating') {
    const value = s.rating ?? null
    if (value === null) return t('suggest.ratingRemove')
    const v = formatRating(locale, value)
    return entry?.rating != null ? t('suggest.ratingUpdate', { value: v, mine: formatRating(locale, entry.rating) }) : t('suggest.ratingCopy', { value: v })
  }
  const to = t(STATUS_TEXT[s.status ?? 'watching'])
  const episodes = s.episodes?.length ? episodesText(t, s.episodes) : ''
  const server = s.server ?? 'Plex'
  if (!entry) {
    if (episodes) return t('suggest.addTick', { status: to, episodes })
    return t(s.status === 'completed' ? 'suggest.watchedAdd' : 'suggest.startedAdd', { server, status: to })
  }
  if (entry.status === s.status) return t('suggest.tick', { episodes })
  const from = t(STATUS_TEXT[entry.status])
  return episodes ? t('suggest.changeTick', { from, to, episodes }) : t('suggest.change', { from, to })
}
