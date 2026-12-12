import { useTranslation } from 'react-i18next'
import { useParams } from 'react-router'
import { isPublicId, useMovie, type Movie } from '../api/catalog'
import { ApiError } from '../api/client'
import { FranchiseStrip } from '../components/FranchiseStrip'
import { hasLibraryType, useAccount } from '../api/auth'
import { MineCard } from '../components/MineCard'
import { TypeOffMine } from '../components/TypeOffAdd'
import { MovieCredits } from '../components/MovieCredits'
import { MovieFacts } from '../components/MovieFacts'
import { MovieHero, MovieHeroFrame } from '../components/MovieHero'
import { MoreVideos } from '../components/MoreVideos'
import { MyMovieBar } from '../components/MyMovieBar'
import { RatingsCard } from '../components/RatingsCard'
import { PlayerOverlay } from '../components/VideoBits'
import { FormError } from '../components/ui/FormError'
import { SideRail } from '../components/SideRail'
import { movieErrorMessage } from '../lib/errors'
import { hasFacts } from '../lib/movieFacts'
import { useLocale } from '../lib/useLocale'
import { useMediaQuery } from '../lib/useMediaQuery'
import { useVideoPlayer } from '../lib/useVideoPlayer'

/** /movies/:id — everything about a movie, and the user's own status and rating; the id is the movie's public id. */
export function MoviePage() {
  const { t } = useTranslation()
  const locale = useLocale()
  const { id = '' } = useParams()
  const valid = isPublicId(id)
  const movie = useMovie(valid ? id : null, locale)

  if (!valid) return <FormError>{t('error.movie_not_found')}</FormError>
  // The frame of the page is there at once, while the movie loads.
  if (movie.isPending || (movie.isError && movie.isFetching)) return <MovieHeroFrame />
  if (movie.isError) {
    if (movie.error instanceof ApiError && movie.error.code === 'movie_not_found') return <FormError>{movieErrorMessage(t, movie.error)}</FormError>
    return <MovieHeroFrame error={movieErrorMessage(t, movie.error)} onRetry={() => void movie.refetch()} />
  }
  // A new instance per movie: no add or save state carries over from the previous one.
  return <MovieLayout key={movie.data.id} movie={movie.data} />
}

/**
 * The page under DESIGN.md's "The movie page". From 1024 px: a left rail (sticky while it fits the window)
 * (Mine, Ratings, Facts) and the main column (overview, Cast & crew, More videos, Franchise).
 * Narrower: one column in reading order, the ratings first, Mine and the facts
 * last; under 600 px the action bar holds my own controls.
 */
function MovieLayout({ movie: m }: { movie: Movie }) {
  const wide = useMediaQuery('(min-width: 1024px)')
  const phone = useMediaQuery('(max-width: 599px)')
  // The video in the player overlay; the player exists only while it is set.
  const player = useVideoPlayer()
  const playTrailer = () => m.trailer && player.play(m.trailer)
  const ratings = <RatingsCard movie={m} />
  // Movies turned off (Settings → Library): the page as usual; Mine shows a kept entry to read only, with a button that turns movies on, or offers to add, turning movies on.
  const typeOn = hasLibraryType(useAccount(), 'movie')
  const mine = typeOn ? <MineCard movie={m} /> : <TypeOffMine title={{ id: m.id, type: 'movie', title: m.title, hasEntry: !!m.entry }} entry={m.entry} />
  const facts = hasFacts(m) ? <MovieFacts movie={m} /> : null
  const main = (
    <div className="flex min-w-0 flex-col gap-[clamp(2rem,1.5rem+2vw,3rem)]">
      <Overview movie={m} />
      <MovieCredits key={m.id} movie={m} />
      <MoreVideos movie={m} onPlay={player.play} />
      {m.franchise && <FranchiseStrip franchise={m.franchise} currentId={m.id} />}
    </div>
  )

  return (
    <div className="flex flex-col gap-8">
      <MovieHero movie={m} onPlayTrailer={playTrailer} />
      {wide ? (
        <div className="grid grid-cols-[260px_minmax(0,1fr)] items-start gap-10">
          <SideRail>
            {mine}
            {ratings}
            {facts}
          </SideRail>
          {main}
        </div>
      ) : (
        <div className="flex flex-col gap-8">
          {ratings}
          {main}
          {mine}
          {facts}
        </div>
      )}
      <PlayerOverlay player={player} />
      {/* The footer's bottom padding keeps the page's end clear of the bar (AppShell). */}
      {phone && <MyMovieBar movie={m} onPlayTrailer={playTrailer} typeOn={typeOn} />}
    </div>
  )
}

function Overview({ movie: m }: { movie: Movie }) {
  const { t } = useTranslation()
  if (!m.overview) return null
  return (
    <section aria-labelledby="movie-overview" className="flex flex-col gap-3">
      <h2 id="movie-overview" className="text-fluid-lg font-bold">
        {t('movie.overview')}
      </h2>
      <p className="max-w-prose text-fluid-base leading-relaxed">{m.overview}</p>
    </section>
  )
}
