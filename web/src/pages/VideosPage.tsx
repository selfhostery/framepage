import { useMemo, useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Link, useParams } from 'react-router'
import { isMovieId, useMovie, useMovieVideos, type ListedVideo, type Movie } from '../api/catalog'
import { ApiError } from '../api/client'
import { PlayBadge, VideoCard, VideoFrame, VideoThumb, YouTubeLink } from '../components/VideoBits'
import { FormError } from '../components/ui/FormError'
import { movieErrorMessage } from '../lib/errors'
import { useLocale } from '../lib/useLocale'
import { GROUPS, VIDEO_TYPES, languageName, videoGroup, videoTypeName } from '../lib/videos'

/** /movies/:id/videos — all the videos of a movie; the id is the movie's public id. */
export function VideosPage() {
  const { t } = useTranslation()
  const locale = useLocale()
  const { id = '' } = useParams()
  const valid = isMovieId(id)
  const movie = useMovie(valid ? id : null, locale)
  // The videos are read from the catalog only: the movie's own request imports a movie it doesn't have yet.
  const videos = useMovieVideos(valid ? id : null, locale, movie.isSuccess)

  if (!valid) return <FormError>{t('error.movie_not_found')}</FormError>
  if (movie.isError && !movie.isFetching) {
    if (movie.error instanceof ApiError && movie.error.code === 'movie_not_found') return <FormError>{movieErrorMessage(t, movie.error)}</FormError>
    return <Problem message={movieErrorMessage(t, movie.error)} onRetry={() => void movie.refetch()} />
  }
  if (videos.isError && !videos.isFetching) return <Problem message={movieErrorMessage(t, videos.error)} onRetry={() => void videos.refetch()} />
  if (!movie.isSuccess || !videos.isSuccess) {
    return (
      <p role="status" className="text-muted">
        {t('videos.loading')}
      </p>
    )
  }
  // A new instance per movie and language: the choice of a language and of a video starts over.
  return <Videos key={`${movie.data.id}-${locale}`} movie={movie.data} languages={videos.data.languages} list={videos.data.videos} />
}

function Problem({ message, onRetry }: { message: string; onRetry: () => void }) {
  const { t } = useTranslation()
  return (
    <div className="flex flex-col items-start gap-3">
      <FormError>{message}</FormError>
      <button type="button" onClick={onRetry} className="rounded-xl bg-primary px-4 py-2.5 text-sm font-bold text-primary-fg hover:opacity-90">
        {t('movie.retry')}
      </button>
    </div>
  )
}

function Videos({ movie: m, languages, list }: { movie: Movie; languages: { lang: string; count: number }[]; list: ListedVideo[] }) {
  const { t } = useTranslation()
  const locale = useLocale()
  const label = m.year ? `${m.title} (${m.year})` : m.title
  // The language picked, while the list still has it; else the answer's language, or the original one when the answer's has no videos.
  const [picked, setLang] = useState<string | null>(null)
  const lang = languages.some((l) => l.lang === picked) ? picked! : (languages.find((l) => l.lang === locale)?.lang ?? languages[0]?.lang ?? '')
  const [selectedKey, setSelectedKey] = useState<string | null>(null)
  // The player stays a picture with a play button until it is pressed.
  const [played, setPlayed] = useState<string | null>(null)
  const player = useRef<HTMLDivElement>(null)

  const shown = useMemo(() => list.filter((v) => v.lang === lang), [list, lang])
  // The video shown above the groups: the one picked, else the movie's main trailer, else an official trailer of this language, else the first.
  const selected =
    shown.find((v) => v.key === selectedKey) ??
    shown.find((v) => v.key === m.trailer?.key) ??
    shown.find((v) => v.type === 'Trailer' && v.official) ??
    shown[0]
  const groups = useMemo(() => {
    const out = new Map<keyof typeof GROUPS, ListedVideo[]>()
    for (const type of [...VIDEO_TYPES, 'Other'] as const) out.set(type, [])
    for (const v of shown) out.get(videoGroup(v.type))?.push(v)
    return [...out].filter(([, vs]) => vs.length > 0)
  }, [shown])

  const select = (v: ListedVideo) => {
    setSelectedKey(v.key)
    setPlayed(null)
    const reduced = window.matchMedia('(prefers-reduced-motion: reduce)').matches
    player.current?.scrollIntoView({ behavior: reduced ? 'auto' : 'smooth', block: 'start' })
  }

  return (
    <div className="flex flex-col gap-6">
      <Link to={`/movies/${m.id}`} className="self-start text-sm font-semibold text-accent-text hover:underline">
        {t('credits.back', { movie: label })}
      </Link>
      <div>
        <h1 className="text-3xl font-extrabold tracking-tight text-balance">{t('videos.title')}</h1>
        <p className="text-muted">{label}</p>
      </div>
      {list.length === 0 || !selected ? (
        <p className="text-muted">{t('videos.empty')}</p>
      ) : (
        <>
          {languages.length > 1 && (
            <div role="group" aria-label={t('videos.languages')} className="flex flex-wrap gap-2">
              {languages.map((l) => {
                const name = languageName(l.lang, locale)
                const original = l.lang === m.originalLanguage
                return (
                  <button
                    key={l.lang}
                    type="button"
                    aria-pressed={lang === l.lang}
                    onClick={() => {
                      setLang(l.lang)
                      setSelectedKey(null)
                      setPlayed(null)
                    }}
                    className={`min-h-9 [@media(any-pointer:coarse)]:min-h-11 rounded-full border px-3.5 py-1 text-sm font-bold ${lang === l.lang ? 'border-primary bg-primary text-primary-fg' : 'border-line text-muted hover:text-text'}`}
                  >
                    {original ? t('videos.inLanguageOriginal', { language: name }) : t('videos.inLanguage', { language: name })}{' '}
                    <span className="font-medium opacity-80">{l.count}</span>
                  </button>
                )
              })}
            </div>
          )}
          <div ref={player} className="flex scroll-mt-20 flex-col gap-3 max-w-4xl">
            <div className="relative">
              {played === selected.key ? (
                <VideoFrame video={selected} />
              ) : (
                <button
                  type="button"
                  onClick={() => setPlayed(selected.key)}
                  aria-label={t('videos.play', { name: selected.name })}
                  className="group relative block w-full rounded-xl"
                >
                  <VideoThumb video={selected} />
                  <PlayBadge big />
                </button>
              )}
            </div>
            <div className="flex flex-wrap items-baseline justify-between gap-x-6 gap-y-1">
              <div className="min-w-0">
                <h2 className="text-fluid-lg font-bold">{selected.name}</h2>
                <p className="text-sm text-muted">{videoTypeName(t, selected.type)}</p>
              </div>
              <YouTubeLink video={selected} />
            </div>
          </div>
          {groups.map(([group, vs]) => (
            <section key={group} aria-labelledby={`videos-${group.replaceAll(' ', '-')}`} className="flex flex-col gap-4">
              <h2 id={`videos-${group.replaceAll(' ', '-')}`} className="text-lg font-bold">
                {t(GROUPS[group])} <span className="text-sm font-medium text-muted">{vs.length}</span>
              </h2>
              <ul className="grid grid-cols-1 gap-x-4 gap-y-6 min-[480px]:grid-cols-2 min-[900px]:grid-cols-3 min-[1280px]:grid-cols-4">
                {vs.map((v) => (
                  <li key={v.key}>
                    <VideoCard video={v} selected={v.key === selected.key} onSelect={() => select(v)} />
                  </li>
                ))}
              </ul>
            </section>
          ))}
        </>
      )}
    </div>
  )
}
