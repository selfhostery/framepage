import type { MessageKey } from '../i18n/en'

/** What sort of picture a title is (docs/title-kinds.md); a title has one or more. */
export type Kind = 'live_action' | 'animation' | 'anime' | 'documentary'

/** Every kind, in the order the server lists them. */
export const KINDS: Kind[] = ['live_action', 'animation', 'anime', 'documentary']

/** A kind filter: one kind or all of them. */
export type KindFilter = 'all' | Kind

export const KIND_FILTERS: KindFilter[] = ['all', ...KINDS]

/** Reads ?kind= from an address; anything unknown is "all". */
export const kindFilterOf = (v: string | null): KindFilter => KIND_FILTERS.find((k) => k === v) ?? 'all'

// Spelled out so TypeScript checks that every kind has a text.
export const KIND_TEXT = {
  live_action: 'kind.live_action',
  animation: 'kind.animation',
  anime: 'kind.anime',
  documentary: 'kind.documentary',
} as const satisfies Record<Kind, MessageKey>

/** The short explanation under a kind in the administrator's edit. */
export const KIND_HINT = {
  live_action: 'kindHint.live_action',
  animation: 'kindHint.animation',
  anime: 'kindHint.anime',
  documentary: 'kindHint.documentary',
} as const satisfies Record<Kind, MessageKey>

/** The kinds a page shows as labels: live action alone is the ordinary case and gets none. */
export const labelledKinds = (kinds: Kind[]) => kinds.filter((k) => k !== 'live_action')
