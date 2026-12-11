import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'
import { Check } from 'lucide-react'
import { browseOrder, seasonLabel, seriesYears, type Series } from '../api/series'
import { languageName, longDate, regionName } from '../lib/format'
import { useLocale } from '../lib/useLocale'
import { HeroShell, HeroTitle, HeroTrailerButton } from './MovieHero'
import { HeroCategories } from './CategoryBits'
import { Genres } from './MovieBits'
import { PersonCard } from './PeopleBits'
import { Poster } from './Poster'

/** The series page's hero: the movie page's, with years, the age rating, seasons and the network. */
export function SeriesHero({ series: s, onPlayTrailer }: { series: Series; onPlayTrailer: () => void }) {
  const { t } = useTranslation()
  const meta = [seriesYears(s), s.seasonCount > 0 ? t('series.seasonsCount', { count: s.seasonCount }) : '', s.networks[0] ?? ''].filter(Boolean)
  return (
    <HeroShell
      backdropPath={s.backdropPath}
      posterPath={s.posterPath}
      poster={
        s.posterPath && (
          <Poster path={s.posterPath} title={s.title} className="w-25 shrink-0 shadow-2xl min-[600px]:w-40 min-[1024px]:w-55" />
        )
      }
    >
      <HeroTitle title={s.title} originalTitle={s.originalTitle} />
      <p className="text-fluid-sm text-white/80">
        {meta[0]}
        {s.ageRating && (
          <>
            {' · '}
            <span className="rounded border border-current px-1 py-px align-middle text-xs font-semibold">{s.ageRating.rating}</span>
          </>
        )}
        {meta.slice(1).map((m) => ` · ${m}`)}
      </p>
      <HeroCategories id={s.id} categories={s.categories} categoriesManual={s.categoriesManual} />
      <Genres genres={s.genres} className="ring-white/30" />
      {s.trailer && <HeroTrailerButton onClick={onPlayTrailer} />}
    </HeroShell>
  )
}

/** The facts about a series in a card, like a movie's; null when there are none. */
export function SeriesFacts({ series: s }: { series: Series }) {
  const { t } = useTranslation()
  const locale = useLocale()
  const rows: { key: string; label: string; value: string }[] = []
  const state = s.status ? t(`series.state.${s.status}` as 'series.state.Ended', { defaultValue: s.status }) : null
  if (state) rows.push({ key: 'state', label: t('series.state'), value: state })
  if (s.nextAirDate) rows.push({ key: 'next', label: t('series.nextEpisode'), value: longDate(locale, s.nextAirDate) })
  if (s.firstAirDate) rows.push({ key: 'first', label: t('series.firstAired'), value: longDate(locale, s.firstAirDate) })
  if (s.lastAirDate) rows.push({ key: 'last', label: t('series.lastAired'), value: longDate(locale, s.lastAirDate) })
  if (s.seasonCount > 0) {
    rows.push({
      key: 'seasons',
      label: t('series.seasonsAndEpisodes'),
      value: `${t('series.seasonsCount', { count: s.seasonCount })} · ${t('series.episodesCount', { count: s.episodeCount })}`,
    })
  }
  if (s.episodeRuntime) rows.push({ key: 'length', label: t('series.episodeLength'), value: t('series.minutes', { n: s.episodeRuntime }) })
  const creators = s.makers.filter((m) => m.jobs.includes('Creator')).map((m) => m.person.name)
  if (creators.length > 0) rows.push({ key: 'creators', label: t('series.createdBy'), value: creators.join(', ') })
  if (s.networks.length > 0) rows.push({ key: 'network', label: t('series.network'), value: s.networks.join(', ') })
  if (s.countries.length > 0) rows.push({ key: 'countries', label: t('movie.countries'), value: s.countries.map((c) => regionName(locale, c)).join(', ') })
  if (s.originalLanguage) rows.push({ key: 'language', label: t('movie.originalLanguage'), value: languageName(locale, s.originalLanguage) })
  if (s.companies.length > 0) rows.push({ key: 'studios', label: t('movie.studios'), value: s.companies.join(', ') })
  if (rows.length === 0) return null
  return (
    <aside aria-label={t('series.about')} className="min-w-0 rounded-2xl border border-line bg-surface p-5">
      <dl className="flex flex-col gap-4 text-sm">
        {rows.map((r) => (
          <div key={r.key}>
            <dt className="text-xs text-muted">{r.label}</dt>
            <dd className="mt-0.5 wrap-break-word">{r.value}</dd>
          </div>
        ))}
      </dl>
    </aside>
  )
}

/** A row of season cards, each with the user's progress; the regular seasons first, Specials last. */
export function SeasonsRow({ series: s }: { series: Series }) {
  const { t } = useTranslation()
  if (s.seasons.length === 0) return null
  return (
    <section aria-labelledby="series-seasons" className="flex flex-col gap-3">
      <h2 id="series-seasons" className="text-fluid-lg font-bold">
        {t('series.seasons')}
      </h2>
      <ul className="-mx-1 -mt-1 pt-1 grid snap-x snap-mandatory auto-cols-[minmax(130px,150px)] grid-flow-col gap-4 overflow-x-auto px-1 pb-2 min-[1024px]:auto-cols-[160px]">
        {browseOrder(s.seasons).map((se) => {
          const name = seasonLabel(t, se)
          const done = se.episodeCount > 0 && se.watchedCount >= se.episodeCount
          return (
            <li key={se.number} className="snap-start">
              <Link to={`/series/${s.id}/seasons/${se.number}`} className="group flex flex-col gap-2">
                <div className="relative">
                  <Poster path={se.posterPath ?? s.posterPath} title={name} size="sm" className="transition group-hover:ring-3 group-hover:ring-amber/60" />
                  {se.watchedCount > 0 && (
                    <span
                      className={`absolute top-2 right-2 inline-flex min-w-9 items-center justify-center gap-1 rounded-full px-2 py-1 text-xs font-bold tabular-nums ${
                        done ? 'bg-status-done text-brand' : 'bg-brand/85 text-white'
                      }`}
                    >
                      {done ? <Check aria-hidden="true" strokeWidth={3} className="size-3.5" /> : null}
                      {done ? <span className="sr-only">{t('series.seasonProgress', { watched: se.watchedCount, total: se.episodeCount })}</span> : `${se.watchedCount}/${se.episodeCount}`}
                    </span>
                  )}
                </div>
                <span className="text-sm leading-snug font-bold group-hover:underline">{name}</span>
                <span className="text-xs text-muted tabular-nums">
                  {[se.airDate?.slice(0, 4), t('series.episodesCount', { count: se.episodeCount })].filter(Boolean).join(' · ')}
                </span>
              </Link>
            </li>
          )
        })}
      </ul>
    </section>
  )
}

/** The first actors with their characters and how many episodes they are in. */
export function SeriesCastRow({ series: s }: { series: Series }) {
  const { t } = useTranslation()
  if (s.cast.length === 0) return null
  return (
    <section aria-labelledby="series-cast" className="flex flex-col gap-3">
      <h2 id="series-cast" className="text-fluid-lg font-bold">
        {t('series.cast')}
      </h2>
      <ul className="-mx-1 -mt-1 pt-1 grid snap-x snap-mandatory auto-cols-[112px] grid-flow-col gap-4 overflow-x-auto px-1 pb-2 min-[1024px]:auto-cols-[124px]">
        {s.cast.map((c) => (
          <li key={c.person.id + (c.character ?? '')} className="snap-start">
            <PersonCard
              person={c.person}
              line={[c.character, c.episodes ? t('series.episodesCount', { count: c.episodes }) : null].filter(Boolean).join(' · ') || null}
            />
          </li>
        ))}
      </ul>
    </section>
  )
}
