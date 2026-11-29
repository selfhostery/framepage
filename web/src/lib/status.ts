import type { ListSort, Status } from '../api/catalog'
import type { MessageKey } from '../i18n/en'

// Spelled out so TypeScript checks that every status has a text.
export const STATUS_TEXT = {
  planning: 'status.planning',
  in_progress: 'status.in_progress',
  completed: 'status.completed',
  paused: 'status.paused',
  dropped: 'status.dropped',
} as const satisfies Record<Status, MessageKey>

/** The short explanation under a status in the status dropdown. */
export const STATUS_HINT = {
  planning: 'statusHint.planning',
  in_progress: 'statusHint.in_progress',
  completed: 'statusHint.completed',
  paused: 'statusHint.paused',
  dropped: 'statusHint.dropped',
} as const satisfies Record<Status, MessageKey>

/** The sort choices of My list. */
export const SORT_TEXT = {
  added: 'list.sort.added',
  title: 'list.sort.title',
  year: 'list.sort.year',
  rating: 'list.sort.rating',
} as const satisfies Record<ListSort, MessageKey>
