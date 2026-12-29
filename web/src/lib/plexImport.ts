import type { ImportRow } from '../api/media'

export interface Pick {
  row: ImportRow
}

interface Kept {
  picks: [string, Pick][]
}

const keptKey = (accountId: number) => `framepage.plexImport.${accountId}`

export function readKept(accountId: number): { picks: Map<string, Pick> } | null {
  try {
    const raw = window.sessionStorage.getItem(keptKey(accountId))
    if (!raw) return null
    const k = JSON.parse(raw) as Kept
    return { picks: new Map(k.picks.filter(([, p]) => pickable(p.row))) }
  } catch {
    return null
  }
}

export function writeKept(accountId: number, picks: Map<string, Pick>) {
  try {
    if (picks.size === 0) window.sessionStorage.removeItem(keptKey(accountId))
    else window.sessionStorage.setItem(keptKey(accountId), JSON.stringify({ picks: [...picks] } satisfies Kept))
  } catch {
    // Without the storage the page works as before: nothing is kept.
  }
}

export const pickable = (r: ImportRow) => r.state === 'new'
