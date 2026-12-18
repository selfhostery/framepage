import type { Status } from '../api/catalog'
import type { ImportRow } from '../api/media'

/** A row of the import page the user picked, with their choices (the status, whether its rating comes); its tab is its type. */
export interface Pick {
  row: ImportRow
  status: Status
  rating: boolean
}

/** What the import page keeps while the user looks at a title and comes back: the picks and the two switches. */
interface Kept {
  picks: [string, Pick][]
  statuses: boolean
  ratings: boolean
}

const keptKey = (accountId: number) => `framepage.plexImport.${accountId}`

/** The picks and switches kept for the account in this tab of the browser; null when none (or the storage can't be read). */
export function readKept(accountId: number): { picks: Map<string, Pick>; statuses: boolean; ratings: boolean } | null {
  try {
    const raw = window.sessionStorage.getItem(keptKey(accountId))
    if (!raw) return null
    const k = JSON.parse(raw) as Kept
    return { picks: new Map(k.picks), statuses: k.statuses !== false, ratings: k.ratings !== false }
  } catch {
    return null
  }
}

/** Keeps the picks and switches for the account (nothing picked and both switches on: forgotten). */
export function writeKept(accountId: number, picks: Map<string, Pick>, statuses: boolean, ratings: boolean) {
  try {
    if (picks.size === 0 && statuses && ratings) window.sessionStorage.removeItem(keptKey(accountId))
    else window.sessionStorage.setItem(keptKey(accountId), JSON.stringify({ picks: [...picks], statuses, ratings } satisfies Kept))
  } catch {
    // Without the storage the page works as before: nothing is kept.
  }
}

/** The statuses a title of the type can have (a movie isn't paused). */
export const statusesOf = (type: ImportRow['type']): Status[] =>
  type === 'movie' ? ['planning', 'watching', 'completed', 'dropped'] : ['planning', 'watching', 'paused', 'completed', 'dropped']

/** Whether a row can be picked: new and different ones. */
export const pickable = (r: ImportRow) => r.state === 'new' || r.state === 'different'

/** Ticking episodes moves Plan to watch, Paused and Dropped to Watching: a series kept there is left unticked (the server's rule). */
const ticksAllowed = (s: Status) => s === 'watching' || s === 'completed'

/**
 * What importing a pick does with the page's switches, as the server works
 * it out (catalog.importChange): the status it ends with, whether it is
 * added, updated (a status changed or episodes ticked) or rated.
 */
export function effectOf(p: Pick, statuses: boolean, ratings: boolean) {
  const { row } = p
  const mine = row.mine
  const status: Status = statuses ? p.status : (mine?.status ?? 'planning')
  const changed = mine === null || status !== mine.status
  const ticks = statuses && ticksAllowed(status) && row.episodesToTick > 0
  const plexRating = row.plex?.rating ?? null
  const rated = ratings && p.rating && plexRating !== null && status !== 'planning' && (mine?.rating ?? null) !== plexRating
  return { status, add: mine === null, update: mine !== null && (changed || ticks), rated, any: changed || ticks || rated }
}
