import { useTranslation } from 'react-i18next'
import type { Movie } from '../api/catalog'
import { useLocale } from '../lib/useLocale'

/** Short names people use where the standard one is long ("США", not "Соединенные Штаты"). */
const SHORT_REGIONS: Record<string, Record<string, string>> = { ru: { US: 'США' } }

function regionName(locale: string, code: string): string {
  const short = SHORT_REGIONS[locale]?.[code]
  if (short) return short
  try {
    return new Intl.DisplayNames(locale, { type: 'region' }).of(code) ?? code
  } catch {
    return code
  }
}

function languageName(locale: string, code: string): string {
  try {
    return new Intl.DisplayNames(locale, { type: 'language' }).of(code) ?? code
  } catch {
    return code
  }
}

function longDate(locale: string, date: string): string {
  return new Intl.DateTimeFormat(locale, { dateStyle: 'long' }).format(new Date(date + 'T12:00:00'))
}

function dollars(locale: string, n: number): string {
  return new Intl.NumberFormat(locale, { style: 'currency', currency: 'USD', notation: 'compact', maximumFractionDigits: 1 }).format(n)
}

/** The facts about a movie (release date, countries, language, studios, money) in a card; null when there are none. */
export function MovieFacts({ movie: m }: { movie: Movie }) {
  const { t } = useTranslation()
  const locale = useLocale()

  const rows: { key: string; label: string; value: string; note?: string }[] = []
  if (m.releaseDate) {
    rows.push({
      key: 'released',
      label: t('movie.releaseDate'),
      value: longDate(locale, m.releaseDate),
    })
  }
  if (m.countries.length > 0) rows.push({ key: 'countries', label: t('movie.countries'), value: m.countries.map((c) => regionName(locale, c)).join(', ') })
  if (m.originalLanguage) rows.push({ key: 'language', label: t('movie.originalLanguage'), value: languageName(locale, m.originalLanguage) })
  if (m.companies.length > 0) rows.push({ key: 'studios', label: t('movie.studios'), value: m.companies.join(', ') })
  if (m.budget !== null) rows.push({ key: 'budget', label: t('movie.budget'), value: dollars(locale, m.budget) })
  if (m.revenue !== null) rows.push({ key: 'boxOffice', label: t('movie.boxOffice'), value: dollars(locale, m.revenue) })
  if (rows.length === 0) return null

  return (
    <aside aria-label={t('movie.about')} className="min-w-0 rounded-2xl border border-line bg-surface p-5">
      <dl className="flex flex-col gap-4 text-sm">
        {rows.map((r) => (
          <div key={r.key}>
            <dt className="text-xs text-muted">{r.label}</dt>
            <dd className="mt-0.5 wrap-break-word">{r.value}</dd>
            {r.note && <dd className="mt-0.5 text-xs text-muted">{r.note}</dd>}
          </div>
        ))}
      </dl>
    </aside>
  )
}
