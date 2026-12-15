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

/** The statuses of a book are named for reading (the codes are the series'). */
const BOOK_STATUS_TEXT = {
  planning: 'status.book.planning',
  watching: 'status.book.watching',
  paused: 'status.book.paused',
  completed: 'status.book.completed',
  dropped: 'status.book.dropped',
} as const satisfies Record<Status, MessageKey>

const BOOK_STATUS_HINT = {
  planning: 'statusHint.book.planning',
  watching: 'statusHint.book.watching',
  paused: 'statusHint.book.paused',
  completed: 'statusHint.book.completed',
  dropped: 'statusHint.book.dropped',
} as const satisfies Record<Status, MessageKey>

/** The kind of title a status is read for: only a book has its own names ("Reading" for "Watching"). */
export type StatusKind = 'book' | undefined

/** The text key of a status, for a book (type 'book') or any other title. */
export const statusText = (status: Status, type?: StatusKind): (typeof STATUS_TEXT)[Status] | (typeof BOOK_STATUS_TEXT)[Status] => (type === 'book' ? BOOK_STATUS_TEXT : STATUS_TEXT)[status]

/** The text key of the short explanation of a status. */
export const statusHint = (status: Status, type?: StatusKind): (typeof STATUS_HINT)[Status] | (typeof BOOK_STATUS_HINT)[Status] => (type === 'book' ? BOOK_STATUS_HINT : STATUS_HINT)[status]

/** The sort choices of My movies. */
export const SORT_TEXT = {
  added: 'library.sort.added',
  title: 'library.sort.title',
  year: 'library.sort.year',
  rating: 'library.sort.rating',
} as const satisfies Record<ListSort, MessageKey>
