/** Splits "YYYY-MM-DD" (the only form TMDB sends that we use); null for anything else. */
export function parseDate(s: string | null): { y: number; m: number; d: number } | null {
  const match = s ? /^(\d{4})-(\d{2})-(\d{2})$/.exec(s) : null
  if (!match) return null
  const [y, m, d] = [Number(match[1]), Number(match[2]), Number(match[3])]
  return m >= 1 && m <= 12 && d >= 1 && d <= 31 ? { y, m, d } : null
}

/**
 * Whole years from `from` to `to` (both "YYYY-MM-DD"): the birthday must have
 * passed in the year of `to`, otherwise one year less. Null when either date
 * is not a date or `to` is before `from`.
 */
export function yearsBetween(from: string | null, to: string | null): number | null {
  const a = parseDate(from)
  const b = parseDate(to)
  if (!a || !b) return null
  const years = b.y - a.y - (b.m < a.m || (b.m === a.m && b.d < a.d) ? 1 : 0)
  return years >= 0 ? years : null
}

/** Today in the browser's time zone as "YYYY-MM-DD". */
export function today(now: Date = new Date()): string {
  const p = (n: number) => String(n).padStart(2, '0')
  return `${now.getFullYear()}-${p(now.getMonth() + 1)}-${p(now.getDate())}`
}

/** "YYYY-MM-DD" as a long date in the user's locale; the text itself when it isn't a date. */
export function formatDate(s: string, locale: string): string {
  const d = parseDate(s)
  if (!d) return s
  return new Intl.DateTimeFormat(locale, { dateStyle: 'long' }).format(new Date(d.y, d.m - 1, d.d, 12))
}
