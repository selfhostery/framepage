/** A rating 0.5 … 10 as people read it: "7.5" in English, "7,5" in Russian. */
export function formatRating(locale: string, n: number): string {
  return new Intl.NumberFormat(locale, { maximumFractionDigits: 1 }).format(n)
}

/** Keeps a rating within 0.5 … 10 in steps of 0.5; null below 0.5. */
export function clampRating(n: number): number | null {
  const v = Math.round(n * 2) / 2
  if (v < 0.5) return null
  return Math.min(10, v)
}
