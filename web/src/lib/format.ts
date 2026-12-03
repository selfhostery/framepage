// Names and dates in the interface language, for the facts of movies and series.

/** Short names people use where the standard one is long ("США", not "Соединенные Штаты"). */
const SHORT_REGIONS: Record<string, Record<string, string>> = { ru: { US: 'США' } }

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
