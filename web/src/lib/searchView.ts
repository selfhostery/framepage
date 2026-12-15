import type { BookSearchAnswer, MangaSearchAnswer, SearchAnswer, SearchHit, SearchSection, SearchType } from '../api/catalog'

/** How many results a section of All shows (the server sends no more). */
export const SECTION_LIMIT = 4

/** What the search list shows: the best result on top (All only) and the sections in their order. */
export interface SearchView {
  top: SearchHit | null
  sections: SearchSection[]
}

/**
 * The search's answer with the late searches merged in, when they came: Open Library's books fill the books section and
 * AniList's manga the manga section, the authors and the makers the people section, each added after what is already
 * there, so nothing shown moves. A section that wasn't there goes last. On All a section keeps SECTION_LIMIT results;
 * nothing is shown twice (by id).
 */
export function mergeSearchView(main: SearchAnswer, late: { books?: BookSearchAnswer; manga?: MangaSearchAnswer }, tab: SearchType): SearchView {
  const top = main.top
  const sections = main.sections.map((s) => ({ ...s, items: [...s.items] }))
  const shown = new Set<string>([top?.id ?? '', ...sections.flatMap((s) => s.items.map((h) => h.id))])
  const add = (type: 'book' | 'manga' | 'person', more: SearchHit[]) => {
    if (tab !== 'all' && tab !== type) return
    const fresh = more.filter((h) => !shown.has(h.id))
    fresh.forEach((h) => shown.add(h.id))
    let sec = sections.find((s) => s.type === type)
    if (!sec) {
      if (fresh.length === 0) return
      sec = { type, items: [], more: false }
      sections.push(sec)
    }
    sec.items.push(...fresh)
    if (tab === 'all' && sec.items.length > SECTION_LIMIT) {
      sec.more = true
      sec.items = sec.items.slice(0, SECTION_LIMIT)
    }
  }
  if (late.books) {
    add('book', late.books.books)
    add('person', late.books.authors)
  }
  if (late.manga) {
    add('manga', late.manga.manga)
    add('person', late.manga.people)
  }
  return { top, sections: sections.filter((s) => s.items.length > 0) }
}

/** A row the keyboard walks: a result, or a section's "All movies →" (only when the section has more than it shows). */
export type SearchRow = { key: string; kind: 'hit'; hit: SearchHit } | { key: string; kind: 'more'; type: SearchSection['type'] }

/** The rows on screen, in their order. */
export function searchRows(view: SearchView, tab: SearchType): SearchRow[] {
  const rows: SearchRow[] = []
  if (view.top) rows.push({ key: `top:${view.top.id}`, kind: 'hit', hit: view.top })
  for (const s of view.sections) {
    for (const h of s.items) rows.push({ key: `${s.type}:${h.id}`, kind: 'hit', hit: h })
    if (tab === 'all' && s.more) rows.push({ key: `more:${s.type}`, kind: 'more', type: s.type })
  }
  return rows
}

/** The address of a result's page. */
export function hitPath(h: SearchHit): string {
  switch (h.type) {
    case 'person':
      return `/people/${h.id}`
    case 'series':
      return `/series/${h.id}`
    case 'book':
      return `/books/${h.id}`
    case 'manga':
      return `/manga/${h.id}`
    default:
      return `/movies/${h.id}`
  }
}
