import type { Status } from '../api/catalog'
import type { MessageKey } from '../i18n/en'

// Spelled out so TypeScript checks that every status has a text.
export const STATUS_TEXT = {
  planning: 'status.planning',
  in_progress: 'status.in_progress',
  completed: 'status.completed',
  paused: 'status.paused',
  dropped: 'status.dropped',
} as const satisfies Record<Status, MessageKey>
