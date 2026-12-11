import type { ReactNode } from 'react'
import { useTranslation } from 'react-i18next'
import { Play } from 'lucide-react'
import { imageUrl, type Movie } from '../api/catalog'
import { cn } from '@/lib/utils'
import { FormError } from './ui/FormError'
import { Button } from './ui/Button'
import { HeroPoster } from './HeroPoster'
import { HeroCategories } from './CategoryBits'
import { Genres, MovieMeta } from './MovieBits'

/**
 * Full width of the content column (it breaks out of the page's max width and
 * gutters: the column is a size container, see AppShell), and it rides up over
 * the page's top padding. Always dark under its text, in both themes.
 */
const HERO =
  'relative isolate -mt-10 ml-[calc(50%-50cqw)] w-[100cqw] overflow-hidden bg-brand text-white [--focus:var(--amber)]'

/** What the hero's ground is: the backdrop, else the blurred poster, else a calm brand ground. */
type Ground = 'backdrop' | 'poster' | 'plain'

/**
 * The movie page's hero (DESIGN.md, "The movie page"): the backdrop, tall,
 * darkened toward the bottom and the left; over its lower part the poster and
 * next to it the title, the original title, the meta line and the genres.
 */
export function MovieHero({ movie: m, onPlayTrailer }: { movie: Movie; onPlayTrailer: () => void }) {
  return (
    <HeroShell
      backdropPath={m.backdropPath}
      posterPath={m.posterPath}
      // key: a new instance per movie, so a save still running for another movie can't touch this one's dialogs.
      // Without a poster the title stands alone; but in my library the placeholder stays, so a poster can still be picked.
      poster={(m.posterPath || m.entry) && <HeroPoster key={m.id} movie={m} />}
    >
      <HeroTitle title={m.title} originalTitle={m.originalTitle} />
      <MovieMeta movie={m} className="text-fluid-sm text-white/80" ageRating />
      <HeroCategories id={m.id} categories={m.categories} categoriesManual={m.categoriesManual} />
      <Genres genres={m.genres} className="ring-white/30" />
      {m.trailer && <HeroTrailerButton onClick={onPlayTrailer} />}
    </HeroShell>
  )
}

/** The hero's title (the page's h1) and the original title when it differs. */
export function HeroTitle({ title, originalTitle }: { title: string; originalTitle: string }) {
  return (
    <>
      <h1 id="movie-title" className="text-fluid-2xl font-extrabold tracking-tight text-balance">
        {title}
      </h1>
      {originalTitle !== title && <p className="text-fluid-base text-white/75">{originalTitle}</p>}
    </>
  )
}

/** "Watch the trailer" on the hero; on a phone the trailer is in the action bar instead. */
export function HeroTrailerButton({ onClick }: { onClick: () => void }) {
  const { t } = useTranslation()
  return (
    <Button
      variant="secondary"
      onClick={onClick}
      className="mt-1 hidden self-start bg-white/15 text-white ring-1 ring-white/30 ring-inset hover:bg-white/25 active:bg-white/35 min-[600px]:inline-flex"
    >
      <Play aria-hidden="true" fill="currentColor" strokeWidth={0} className="size-4.5" />
      {t('videos.watchTrailer')}
    </Button>
  )
}

/**
 * The hero's frame, shared by movies and series: the ground (backdrop, else
 * the blurred poster, else a calm brand ground), the poster on the page's
 * columns and the text beside it. The text is labelled by the h1 of HeroTitle.
 */
export function HeroShell({
  backdropPath,
  posterPath,
  poster,
  children,
}: {
  backdropPath: string | null
  posterPath: string
  poster: ReactNode
  children: ReactNode
}) {
  const ground: Ground = backdropPath ? 'backdrop' : posterPath ? 'poster' : 'plain'
  return (
    <section data-hero={ground} aria-labelledby="movie-title" className={HERO}>
      <HeroGround backdropPath={backdropPath} posterPath={posterPath} ground={ground} />
      <div
        className={cn(
          // From 1024 px the hero uses the page's own columns (the 260 px rail, a 40 px gap, the main column),
          // so the poster stands over the rail and the title starts where the main column does.
          'relative mx-auto flex w-full max-w-6xl items-end gap-4 px-4 pb-6 min-[600px]:gap-6 min-[1024px]:grid min-[1024px]:grid-cols-[260px_minmax(0,1fr)] min-[1024px]:gap-10 min-[1024px]:pb-8',
          ground === 'backdrop' && 'pt-[clamp(120px,20cqw,280px)]',
          ground === 'poster' && 'pt-16 min-[1024px]:pt-20',
          ground === 'plain' && 'pt-12 min-[1024px]:pt-16',
        )}
      >
        {poster}
        <div className="flex min-w-0 flex-1 flex-col gap-2 min-[600px]:gap-3 min-[1024px]:col-start-2">{children}</div>
      </div>
    </section>
  )
}

function HeroGround({ backdropPath, posterPath, ground }: { backdropPath: string | null; posterPath: string; ground: Ground }) {
  if (ground === 'backdrop') {
    return (
      <>
        <img src={imageUrl(backdropPath, 'w1280') ?? ''} alt="" className="absolute inset-0 -z-10 size-full object-cover object-top" />
        <div aria-hidden="true" className="absolute inset-0 bg-gradient-to-t from-brand via-brand/60 to-transparent" />
        <div aria-hidden="true" className="absolute inset-0 bg-gradient-to-r from-brand/85 via-brand/35 to-transparent" />
      </>
    )
  }
  if (ground === 'poster') {
    return (
      <>
        {/* The poster, blurred, is the ground; scaled up so the blur's soft edge stays outside. */}
        <img src={imageUrl(posterPath, 'w342') ?? ''} alt="" className="absolute inset-0 -z-10 size-full scale-125 object-cover blur-[48px]" />
        <div aria-hidden="true" className="absolute inset-0 bg-brand/70" />
        <div aria-hidden="true" className="absolute inset-0 bg-gradient-to-t from-brand to-transparent" />
      </>
    )
  }
  return (
    <div
      aria-hidden="true"
      className="absolute inset-0 bg-[radial-gradient(ellipse_at_85%_0%,color-mix(in_oklab,var(--amber)_18%,transparent),transparent_60%)]"
    />
  )
}

/** The page before the details are here: the hero as a placeholder with the loading text, or the error with "Retry". */
export function MovieHeroFrame({ error, onRetry, label, loadingText }: { error?: string; onRetry?: () => void; label?: string; loadingText?: string }) {
  const { t } = useTranslation()
  return (
    <section data-hero="plain" aria-label={label ?? t('movie.loadingRegion')} className={HERO}>
      <div aria-hidden="true" className="absolute inset-0 bg-[radial-gradient(ellipse_at_85%_0%,color-mix(in_oklab,var(--amber)_18%,transparent),transparent_60%)]" />
      <div className="relative mx-auto flex w-full max-w-6xl items-end gap-4 px-4 pt-24 pb-8 min-[600px]:gap-6">
        <div aria-hidden="true" className="aspect-2/3 w-25 shrink-0 animate-pulse rounded-lg bg-white/15 motion-reduce:animate-none min-[600px]:w-40 min-[1024px]:w-65" />
        <div className="flex min-w-0 flex-1 flex-col gap-3">
          {error ? (
            <>
              <FormError>{error}</FormError>
              <Button className="self-start" onClick={onRetry}>
                {t('movie.retry')}
              </Button>
            </>
          ) : (
            <>
              <p role="status" className="text-fluid-2xl font-extrabold tracking-tight">
                {loadingText ?? t('movie.loadingTmdb')}
              </p>
              <div aria-hidden="true" className="h-4 w-2/3 animate-pulse rounded bg-white/15 motion-reduce:animate-none" />
              <div aria-hidden="true" className="h-4 w-1/2 animate-pulse rounded bg-white/15 motion-reduce:animate-none" />
            </>
          )}
        </div>
      </div>
    </section>
  )
}
