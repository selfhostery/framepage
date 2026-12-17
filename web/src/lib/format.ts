// Names and dates in the interface language, for the facts of movies and series.

/** Short names people use where the standard one is long ("США", not "Соединенные Штаты"; "USA", not "Vereinigte Staaten"). */
const SHORT_REGIONS: Record<string, Record<string, string>> = { ru: { US: 'США' }, de: { US: 'USA' } }

export function regionName(locale: string, code: string): string {
  const short = SHORT_REGIONS[locale]?.[code]
  if (short) return short
  try {
    return new Intl.DisplayNames(locale, { type: 'region' }).of(code) ?? code
  } catch {
    return code
  }
}

export function languageName(locale: string, code: string): string {
  try {
    return new Intl.DisplayNames(locale, { type: 'language' }).of(code) ?? code
  } catch {
    return code
  }
}

export function longDate(locale: string, date: string): string {
  return new Intl.DateTimeFormat(locale, { dateStyle: 'long' }).format(new Date(date + 'T12:00:00'))
}

/** A position or a length in seconds as a clock: "1:10" (hours and minutes) when long, else "47:05" (minutes and seconds). */
export function clockTime(seconds: number, long: boolean): string {
  const s = Math.max(0, Math.floor(seconds))
  const two = (n: number) => String(n).padStart(2, '0')
  if (long) return `${Math.floor(s / 3600)}:${two(Math.floor((s % 3600) / 60))}`
  return `${Math.floor(s / 60)}:${two(s % 60)}`
}

/** An instant (an RFC 3339 time) as a long date in the interface language, in the browser's time zone. */
export function longDay(locale: string, at: string): string {
  return new Intl.DateTimeFormat(locale, { dateStyle: 'long' }).format(new Date(at))
}
