import type { Status } from '../api/catalog'
import type { ImportRow } from '../api/media'

/** A row of the import page the user picked, with their choices (the status, whether its rating comes). */
export interface Pick {
  row: ImportRow
  /** The tab it is on: "server/key", and the library's title. */
  library: string
  libraryTitle: string
  status: Status
  rating: boolean
}

/** The statuses a title of the type can have (a movie isn't paused). */
export const statusesOf = (type: ImportRow['type']): Status[] =>
  type === 'movie' ? ['planning', 'watching', 'completed', 'dropped'] : ['planning', 'watching', 'paused', 'completed', 'dropped']

/** Whether a row can be picked: new and different ones. */
export const pickable = (r: ImportRow) => r.category === 'new' || r.category === 'different'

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
