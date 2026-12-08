import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'
import { useMovieVideos, type Movie, type Video } from '../api/catalog'
import { useLocale } from '../lib/useLocale'
import { moreVideosCount } from '../lib/videos'
import { VideoCard } from './VideoBits'

/** How many cards the row has; the rest are on the videos page. */
const ROW_CARDS = 10

/**
 * "More videos" on the movie page (after Cast & crew): a row of thumbnail cards
 * that scrolls sideways, the main trailer left out, and the way to the full list.
 * The list is our own API, so it is asked for as the page opens; YouTube is not
 * touched until a card is played.
 */
export function MoreVideos({ movie: m, onPlay }: { movie: Movie; onPlay: (video: Video) => void }) {
  const { t } = useTranslation()
  const locale = useLocale()
  const count = moreVideosCount(m)
  const videos = useMovieVideos(m.id, locale, count > 0)
  if (count === 0) return null
  const cards = (videos.data?.videos ?? []).filter((v) => v.key !== m.trailer?.key).slice(0, ROW_CARDS)
  // The list is on its way (or failed): the section waits rather than showing an empty row.
  if (cards.length === 0) return null
  return (
    <section aria-labelledby="movie-videos" className="flex flex-col gap-4">
      <div className="flex flex-wrap items-end justify-between gap-x-6 gap-y-1">
        <div>
          <h2 id="movie-videos" className="text-lg font-bold">
            {t('videos.section')}
          </h2>
          <p className="text-sm text-muted">{t('videos.moreNote', { count })}</p>
        </div>
        <Link to={`/movies/${m.id}/videos`} className="text-sm font-bold text-accent-text hover:underline">
          {t('videos.allLink')}
        </Link>
      </div>
      {/* Focusable, so the keyboard can scroll the row (the arrow keys scroll it). */}
      <ul aria-label={t('videos.section')} tabIndex={0} className="-m-1.5 flex gap-4 overflow-x-auto p-1.5 pb-4.5">
        {cards.map((v) => (
          <li key={v.key} className="w-56 shrink-0">
            <VideoCard video={v} onSelect={() => onPlay(v)} />
          </li>
        ))}
      </ul>
    </section>
  )
}
