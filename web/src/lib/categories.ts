import type { MessageKey } from '../i18n/en'

/**
 * What sort of title it is within its type (docs/title-categories.md); a title
 * has one or more. Each title type has its own set: movies and series share
 * this one, what sort of picture they are.
 */
export type Category = 'live_action' | 'animation' | 'anime' | 'documentary'

/** Every category, in the order the server lists them. */
export const CATEGORIES: Category[] = ['live_action', 'animation', 'anime', 'documentary']

/** A category filter: one category or all of them. */
export type CategoryFilter = 'all' | Category

export const CATEGORY_FILTERS: CategoryFilter[] = ['all', ...CATEGORIES]

/** Reads ?category= from an address; anything unknown is "all". */
export const categoryFilterOf = (v: string | null): CategoryFilter => CATEGORY_FILTERS.find((k) => k === v) ?? 'all'

// Spelled out so TypeScript checks that every category has a text.
export const CATEGORY_TEXT = {
  live_action: 'category.live_action',
  animation: 'category.animation',
  anime: 'category.anime',
  documentary: 'category.documentary',
} as const satisfies Record<Category, MessageKey>

/** The short explanation under a category in the administrator's edit. */
export const CATEGORY_HINT = {
  live_action: 'categoryHint.live_action',
  animation: 'categoryHint.animation',
  anime: 'categoryHint.anime',
  documentary: 'categoryHint.documentary',
} as const satisfies Record<Category, MessageKey>

/** The categories a page shows as labels: live action alone is the ordinary case and gets none. */
export const labelledCategories = (categories: Category[]) => categories.filter((k) => k !== 'live_action')
