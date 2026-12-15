import type { MessageKey } from '../i18n/en'

/**
 * What sort of title it is within its type (docs/title-categories.md); a title
 * has one or more. Each title type has its own set: movies and series share
 * this one, what sort of picture they are.
 */
export type MovieCategory = 'live_action' | 'animation' | 'anime' | 'documentary'

/** A book's categories: its own set. */
export type BookCategory = 'fiction' | 'non_fiction' | 'light_novel'

/** A manga's categories: its own set, from the country of origin. */
export type MangaCategory = 'manga' | 'manhwa' | 'manhua' | 'manfra' | 'oel_manga'

export type Category = MovieCategory | BookCategory | MangaCategory

/** The kind of title a set of categories is for: movies and series share one, books and manga have their own. */
export type CategoryKind = 'title' | 'book' | 'manga'

/** Every category of movies and series, in the order the server lists them. */
export const CATEGORIES: Category[] = ['live_action', 'animation', 'anime', 'documentary']

/** Every category of books, in the order the server lists them. */
export const BOOK_CATEGORIES: Category[] = ['fiction', 'non_fiction', 'light_novel']

/** Every category of manga, in the order the server lists them. */
export const MANGA_CATEGORIES: Category[] = ['manga', 'manhwa', 'manhua', 'manfra', 'oel_manga']

/** The categories of a kind of title. */
export const categoriesOf = (kind: CategoryKind): Category[] => (kind === 'book' ? BOOK_CATEGORIES : kind === 'manga' ? MANGA_CATEGORIES : CATEGORIES)

/** A category filter: one category or all of them. */
export type CategoryFilter = 'all' | Category

export const CATEGORY_FILTERS: CategoryFilter[] = ['all', ...CATEGORIES]

/** Reads ?category= from an address; anything unknown (or of another kind of title) is "all". */
export const categoryFilterOf = (v: string | null, kind: CategoryKind = 'title'): CategoryFilter => categoriesOf(kind).find((k) => k === v) ?? 'all'

// Spelled out so TypeScript checks that every category has a text.
export const CATEGORY_TEXT = {
  live_action: 'category.live_action',
  animation: 'category.animation',
  anime: 'category.anime',
  documentary: 'category.documentary',
  fiction: 'category.fiction',
  non_fiction: 'category.non_fiction',
  light_novel: 'category.light_novel',
  manga: 'category.manga',
  manhwa: 'category.manhwa',
  manhua: 'category.manhua',
  manfra: 'category.manfra',
  oel_manga: 'category.oel_manga',
} as const satisfies Record<Category, MessageKey>

/** The short explanation under a category in the administrator's edit. */
export const CATEGORY_HINT = {
  live_action: 'categoryHint.live_action',
  animation: 'categoryHint.animation',
  anime: 'categoryHint.anime',
  documentary: 'categoryHint.documentary',
  fiction: 'categoryHint.fiction',
  non_fiction: 'categoryHint.non_fiction',
  light_novel: 'categoryHint.light_novel',
  manga: 'categoryHint.manga',
  manhwa: 'categoryHint.manhwa',
  manhua: 'categoryHint.manhua',
  manfra: 'categoryHint.manfra',
  oel_manga: 'categoryHint.oel_manga',
} as const satisfies Record<Category, MessageKey>

/** The categories a page shows as labels: live action alone is the ordinary case and gets none. */
export const labelledCategories = (categories: Category[]) => categories.filter((k) => k !== 'live_action')
