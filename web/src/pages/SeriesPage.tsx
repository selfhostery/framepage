import { useTranslation } from 'react-i18next'
import { useParams } from 'react-router'
import { isPublicId } from '../api/catalog'
import { ApiError } from '../api/client'
import { useSeries, type Series } from '../api/series'
import { MovieHeroFrame } from '../components/MovieHero'
import { SeasonsRow, SeriesFacts, SeriesHero } from '../components/SeriesBits'
import { SeriesCredits } from '../components/TitleCredits'
import { hasLibraryType, useAccount } from '../api/auth'
import { TypeOffMine } from '../components/TypeOffAdd'
import { ProgressBar, SeriesBar, SeriesMine } from '../components/SeriesMine'
import { PlayerOverlay } from '../components/VideoBits'
import { FormError } from '../components/ui/FormError'
import { SideRail } from '../components/SideRail'
import { seriesErrorMessage } from '../lib/errors'
import { useLocale } from '../lib/useLocale'
import { useMediaQuery } from '../lib/useMediaQuery'
import { useVideoPlayer } from '../lib/useVideoPlayer'

/** /series/:id — a series: the movie page's layout, with seasons, progress and up next. */
export function SeriesPage() {
  const { t } = useTranslation()
  const locale = useLocale()
  const { id = '' } = useParams()
  const valid = isPublicId(id)
  const series = useSeries(valid ? id : null, locale)

  if (!valid) return <FormError>{t('error.series_not_found')}</FormError>
  if (series.isPending || (series.isError && series.isFetching)) return <MovieHeroFrame label={t('series.loadingRegion')} loadingText={t('series.loading')} />
  if (series.isError) {
    if (series.error instanceof ApiError && series.error.code === 'series_not_found') return <FormError>{t('error.series_not_found')}</FormError>
    return <MovieHeroFrame label={t('series.loadingRegion')} loadingText={t('series.loading')} error={seriesErrorMessage(t, series.error)} onRetry={() => void series.refetch()} />
  }
  return <SeriesLayout key={series.data.id} series={series.data} />
}

/**
 * DESIGN.md's movie page for a series. From 1024 px a left rail (Mine, sticky while it fits the window,
 * with the progress and up next, the facts) and the main column (overview,
 * seasons, cast). Narrower: one column, Mine first so the next episode is near;
 * under 600 px the action bar holds the status and the next episode's tick.
 */
function SeriesLayout({ series: s }: { series: Series }) {
  const wide = useMediaQuery('(min-width: 1024px)')
  const phone = useMediaQuery('(max-width: 599px)')
  const player = useVideoPlayer()
  const playTrailer = () => s.trailer && player.play(s.trailer)
  // Series turned off (Settings → Library): the page as usual; Mine shows a kept entry to read only, with a button that turns series on, or offers to add, turning series on.
  const typeOn = hasLibraryType(useAccount(), 'series')
  const mine = typeOn ? <SeriesMine series={s} /> : (
    <TypeOffMine title={{ id: s.id, type: 'series', title: s.title, hasEntry: !!s.entry }} entry={s.entry}>
      <ProgressBar series={s} />
    </TypeOffMine>
  )
  const facts = <SeriesFacts series={s} />
  const main = (
    <div className="flex min-w-0 flex-col gap-[clamp(2rem,1.5rem+2vw,3rem)]">
      <Overview series={s} />
      <SeasonsRow series={s} />
      <SeriesCredits key={s.id} series={s} />
    </div>
  )
  return (
    <div className="flex flex-col gap-8">
      <SeriesHero series={s} onPlayTrailer={playTrailer} />
      {wide ? (
        <div className="grid grid-cols-[260px_minmax(0,1fr)] items-start gap-10">
          <SideRail>
            {mine}
            {facts}
          </SideRail>
          {main}
        </div>
      ) : (
        <div className="flex flex-col gap-8">
          {mine}
          {main}
          {facts}
        </div>
      )}
      <PlayerOverlay player={player} />
      {/* The footer's bottom padding keeps the page's end clear of the bar (AppShell). */}
      {phone && <SeriesBar series={s} onPlayTrailer={playTrailer} typeOn={typeOn} />}
    </div>
  )
}

function Overview({ series: s }: { series: Series }) {
  const { t } = useTranslation()
  if (!s.overview) return null
  return (
    <section aria-labelledby="series-overview" className="flex flex-col gap-3">
      <h2 id="series-overview" className="text-fluid-lg font-bold">
        {t('movie.overview')}
      </h2>
      <p className="max-w-prose text-fluid-base leading-relaxed">{s.overview}</p>
    </section>
  )
}
