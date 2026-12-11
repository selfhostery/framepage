import type { ListSort, Status } from '../api/catalog'
import type { MessageKey } from '../i18n/en'

// Spelled out so TypeScript checks that every status has a text.
export const STATUS_TEXT = {
  planning: 'status.planning',
  watching: 'status.watching',
  paused: 'status.paused',
  completed: 'status.completed',
  dropped: 'status.dropped',
} as const satisfies Record<Status, MessageKey>

/** The short explanation under a status in the status dropdown. */
export const STATUS_HINT = {
  planning: 'statusHint.planning',
  watching: 'statusHint.watching',
  paused: 'statusHint.paused',
  completed: 'statusHint.completed',
  dropped: 'statusHint.dropped',
} as const satisfies Record<Status, MessageKey>

/** The sort choices of My movies. */
export const SORT_TEXT = {
  added: 'library.sort.added',
  title: 'library.sort.title',
  year: 'library.sort.year',
  rating: 'library.sort.rating',
} as const satisfies Record<ListSort, MessageKey>
