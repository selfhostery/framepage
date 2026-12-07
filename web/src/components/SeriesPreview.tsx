import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { SERIES_STATUSES, type Status } from '../api/catalog'
import { seriesYears, tmdbSeriesUrl, useAddSeries, useSeries, type Series } from '../api/series'
import { seriesErrorMessage } from '../lib/errors'
import { STATUS_TEXT } from '../lib/status'
import { useLocale } from '../lib/useLocale'
import { useToast } from '../lib/toast'
import { AddToListButton } from './AddToListButton'
import { Genres, TMDBRating } from './MovieBits'
import { PreviewActions, PreviewDialog } from './PreviewDialog'
import { StatusChip } from './StatusChip'

/**
 * A series' preview card: a movie's, with seasons and episodes in place of the
 * runtime. A series new to the catalog is imported first (with its seasons).
 */
export function SeriesPreview({ id, onClose }: { id: string; onClose: () => void }) {
  const { t } = useTranslation()
  const locale = useLocale()
  const preview = useSeries(id, locale)
  const add = useAddSeries(locale)
  const toast = useToast()
  const [menuOpen, setMenuOpen] = useState(false)

  const s = preview.data
  const addAs = (status: Status) =>
    add.mutate(
      { id, status },
      { onSuccess: (item) => toast.show(t('toast.added', { title: item.title, status: t(STATUS_TEXT[item.entry.status]) })) },
    )

  return (
    <PreviewDialog
      query={preview}
      onClose={onClose}
      menuOpen={menuOpen}
      setMenuOpen={setMenuOpen}
      meta={
        s && (
          <>
            <p className="text-sm text-muted">{seriesMeta(t, s)}</p>
            <Genres genres={s.genres} />
            <TMDBRating movie={s} />
          </>
        )
      }
      actions={
        <PreviewActions
          error={add.error}
          errorText={seriesErrorMessage}
          inList={s?.entry && <StatusChip status={s.entry.status} />}
          adding={add.isPending}
          button={<AddToListButton statuses={SERIES_STATUSES} menuOpen={menuOpen} setMenuOpen={setMenuOpen} onAdd={addAs} />}
        />
      }
      pageLink={{ to: `/series/${id}`, text: t('preview.openSeriesPage') }}
      tmdbLink={{ href: s ? tmdbSeriesUrl(s.tmdbId, locale) : '', text: t('preview.openTmdb') }}
      errorText={seriesErrorMessage}
    />
  )
}

/** "2022– · 2 seasons · 5 episodes · Dan Erickson": years, seasons, episodes and the creators. */
function seriesMeta(t: ReturnType<typeof useTranslation>['t'], s: Series): string {
  const creators = s.makers.filter((m) => m.jobs.includes('Creator')).map((m) => m.person.name)
  return [
    seriesYears(s),
    s.seasonCount > 0 ? t('series.seasonsCount', { count: s.seasonCount }) : '',
    s.episodeCount > 0 ? t('series.episodesCount', { count: s.episodeCount }) : '',
    creators.join(', '),
  ]
    .filter(Boolean)
    .join(' · ')
}
