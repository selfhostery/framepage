import type { TFunction } from 'i18next'
import type { SuggestionGroup } from '../api/media'

/** A ticked row of the sync screen: the version the user saw and its group. */
export interface Picked {
  version: number
  group: SuggestionGroup
  /** The title's name, to say which rows weren't applied even when a filter hides them. */
  title: string
}

/** What the ticked rows do: titles added, statuses or episodes changed, ratings. */
export function selectedTotals(picked: Map<number, Picked>) {
  let add = 0
  let change = 0
  let ratings = 0
  for (const p of picked.values()) {
    if (p.group === 'add') add++
    else if (p.group === 'rating') ratings++
    else change++
  }
  return { add, change, ratings }
}

/** "Add 5, change 3, ratings 7"; null when nothing is ticked. */
export function sumText(t: TFunction, number: Intl.NumberFormat, s: { add: number; change: number; ratings: number }): string | null {
  const parts = [
    s.add > 0 && t('sync.sum.add', { n: number.format(s.add) }),
    s.change > 0 && t('sync.sum.change', { n: number.format(s.change) }),
    s.ratings > 0 && t('sync.sum.ratings', { n: number.format(s.ratings) }),
  ].filter(Boolean) as string[]
  if (parts.length === 0) return null
  const text = parts.join(', ')
  return text.charAt(0).toUpperCase() + text.slice(1)
}
