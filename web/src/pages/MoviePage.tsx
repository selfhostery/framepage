import { useEffect, useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { useParams } from 'react-router'
import { MOVIE_STATUSES, imageUrl, tmdbMovieUrl, useAddToList, usePreview, useRemoveEntry, useRestoreEntry, useUpdateEntry, type Entry, type Movie, type Status, isMovieId, useMovie } from '../api/catalog'
import { ApiError } from '../api/client'
import { AddToListButton } from '../components/AddToListButton'
import { Genres, MovieMeta, TMDBRating } from '../components/MovieBits'
import { HeroPoster } from '../components/HeroPoster'
import { StarRating } from '../components/StarRating'
import { StatusSelect } from '../components/StatusSelect'
import { ConfirmDialog } from '../components/ConfirmDialog'
import { FormError } from '../components/ui/FormError'
import { errorMessage, movieErrorMessage } from '../lib/errors'
import { formatRating } from '../lib/rating'
import { STATUS_TEXT } from '../lib/status'
import { useToast } from '../lib/toast'
import { useLocale } from '../lib/useLocale'

/** /movies/:id — everything about a movie, and the user's own status and rating; the id is the movie's public id. */
export function MoviePage() {
  const { t } = useTranslation()
  const locale = useLocale()
  const { id = '' } = useParams()
  const valid = isMovieId(id)
  const byId = useMovie(valid ? id : null, locale)
  // Once the id is known, the page works with the movie's TMDB id, like the preview.
  const tmdbId = byId.data?.tmdbId ?? 0
  const preview = usePreview(byId.data ? tmdbId : null, locale)
  const movie = byId.data ? preview : byId

  if (!valid) return <FormError>{t('error.movie_not_found')}</FormError>
  // The frame of the page is there at once, while the movie loads.
  if (movie.isPending || (movie.isError && movie.isFetching)) return <MovieFrame />
  if (movie.isError) {
    if (movie.error instanceof ApiError && movie.error.code === 'movie_not_found') return <FormError>{movieErrorMessage(t, movie.error)}</FormError>
    return <MovieFrame error={movieErrorMessage(t, movie.error)} onRetry={() => void movie.refetch()} />
  }
  const m = movie.data

  const released = m.releaseDate ? new Intl.DateTimeFormat(locale, { dateStyle: 'long' }).format(new Date(m.releaseDate + 'T12:00:00')) : null
  const runtime = m.runtime ? t('preview.runtime', { h: Math.floor(m.runtime / 60), m: m.runtime % 60 }) : null

  return (
    <div className="flex flex-col gap-6">
      <section className="relative overflow-hidden rounded-3xl bg-brand text-white" aria-labelledby="movie-title">
        {m.backdropPath && <img src={imageUrl(m.backdropPath, 'w1280') ?? ''} alt="" className="absolute inset-0 size-full object-cover" />}
        <div className="absolute inset-0 bg-gradient-to-r from-black/90 via-black/75 to-black/40" />
        <div className="relative flex flex-wrap gap-6 p-6 sm:p-8">
          {/* key: a new instance per movie, so a save still running for another movie can't touch this one's dialogs */}
          <HeroPoster key={tmdbId} movie={m} />
          <div className="flex min-w-60 flex-1 flex-col gap-3">
            <h1 id="movie-title" className="text-3xl font-extrabold tracking-tight text-balance sm:text-4xl">
              {m.title}
            </h1>
            {m.originalTitle !== m.title && <p className="text-white/75">{m.originalTitle}</p>}
            <MovieMeta movie={m} className="text-white/80" />
            <Genres genres={m.genres} className="ring-white/30" />
            <div className="flex flex-wrap items-center gap-4">
              <TMDBRating movie={m} className="text-lg" />
              <a href={tmdbMovieUrl(tmdbId, locale)} target="_blank" rel="noopener noreferrer" className="text-sm font-bold text-amber hover:underline">
                {t('preview.openTmdb')}
              </a>
            </div>
            {m.overview && <p className="max-w-prose leading-relaxed text-white/90">{m.overview}</p>}
          </div>
        </div>
      </section>

      <MineSection movie={m} tmdbId={tmdbId} />

      <section className="rounded-2xl border border-line bg-surface p-6" aria-labelledby="movie-about">
        <h2 id="movie-about" className="mb-4 text-lg font-bold">
          {t('movie.about')}
        </h2>
        <dl className="grid grid-cols-[auto_1fr] gap-x-6 gap-y-2 text-sm">
          {!!m.directors?.length && (
            <>
              <dt className="text-muted">{t('movie.director')}</dt>
              <dd>{m.directors.join(', ')}</dd>
            </>
          )}
          {released && (
            <>
              <dt className="text-muted">{t('movie.released')}</dt>
              <dd>{released}</dd>
            </>
          )}
          {runtime && (
            <>
              <dt className="text-muted">{t('movie.runtime')}</dt>
              <dd>{runtime}</dd>
            </>
          )}
          {!!m.genres?.length && (
            <>
              <dt className="text-muted">{t('movie.genres')}</dt>
              <dd>{m.genres.join(', ')}</dd>
            </>
          )}
          {m.voteAverage !== undefined && (
            <>
              <dt className="text-muted">{t('movie.tmdbRating')}</dt>
              <dd>
                {m.voteAverage.toFixed(1)} · {t('preview.votes', { n: new Intl.NumberFormat(locale).format(m.voteCount ?? 0) })}
              </dd>
            </>
          )}
        </dl>
      </section>
    </div>
  )
}

/** The page before the details are here: the hero as a placeholder with the loading text, or the error with "Retry". */
function MovieFrame({ error, onRetry }: { error?: string; onRetry?: () => void }) {
  const { t } = useTranslation()
  return (
    <div className="flex flex-col gap-6">
      <section className="relative overflow-hidden rounded-3xl bg-brand text-white" aria-label={t('movie.loadingRegion')}>
        <div className="absolute inset-0 bg-gradient-to-r from-black/90 via-black/75 to-black/40" />
        <div className="relative flex flex-wrap gap-6 p-6 sm:p-8">
          <div aria-hidden="true" className="aspect-2/3 w-40 shrink-0 animate-pulse rounded-xl bg-white/15 motion-reduce:animate-none sm:w-48" />
          <div className="flex min-w-60 flex-1 flex-col gap-3">
            {error ? (
              <>
                <FormError>{error}</FormError>
                <button
                  type="button"
                  onClick={onRetry}
                  className="self-start rounded-xl bg-primary px-4 py-2.5 text-sm font-bold text-primary-fg hover:opacity-90"
                >
                  {t('movie.retry')}
                </button>
              </>
            ) : (
              <>
                <p role="status" className="text-2xl font-extrabold tracking-tight">
                  {t('movie.loadingTmdb')}
                </p>
                <div aria-hidden="true" className="h-4 w-2/3 animate-pulse rounded bg-white/15 motion-reduce:animate-none" />
                <div aria-hidden="true" className="h-4 w-1/2 animate-pulse rounded bg-white/15 motion-reduce:animate-none" />
              </>
            )}
          </div>
        </div>
      </section>
    </div>
  )
}

/** "Mine": a full-width band under the hero — status, rating, added date and removal; or "Add" when not in the list. */
function MineSection({ movie: m, tmdbId }: { movie: Movie; tmdbId: number }) {
  const { t } = useTranslation()
  const locale = useLocale()
  const add = useAddToList(locale)
  const toast = useToast()
  const entry = m.entry

  return (
    <section className="flex flex-col gap-5 rounded-2xl border border-line bg-surface p-6" aria-labelledby="movie-mine">
      <h2 id="movie-mine" className="text-lg font-bold">
        {t('movie.mine')}
      </h2>
      {entry ? (
        <EntryEditor key={entry.titleId} entry={entry} movie={m} tmdbId={tmdbId} />
      ) : (
        <div className="flex flex-col items-start gap-3">
          <p className="text-muted">{t('movie.notInList')}</p>
          <FormError>{add.error ? movieErrorMessage(t, add.error) : null}</FormError>
          {add.isPending ? (
            <p role="status" className="text-sm font-semibold text-muted">
              {t('preview.adding')}
            </p>
          ) : (
            <AddToListButton
              menuBelow
              onAdd={(status) =>
                add.mutate(
                  { tmdbId, status },
                  { onSuccess: (item) => toast.show(t('toast.added', { title: item.title, status: t(STATUS_TEXT[item.status]) })) },
                )
              }
            />
          )}
        </div>
      )}
    </section>
  )
}

function EntryEditor({ entry, movie: m, tmdbId }: { entry: Entry; movie: Movie; tmdbId: number }) {
  const { t } = useTranslation()
  const locale = useLocale()
  const update = useUpdateEntry(tmdbId, locale)
  const remove = useRemoveEntry(tmdbId)
  const restore = useRestoreEntry(tmdbId)
  const toast = useToast()
  const statuses: Status[] = MOVIE_STATUSES.includes(entry.status) ? MOVIE_STATUSES : [...MOVIE_STATUSES, entry.status]
  const patch = (p: Parameters<typeof update.mutate>[0]['patch']) =>
    update.mutate(
      { titleId: entry.titleId, patch: p },
      {
        // The page is about to switch to "not in your list": the editor, and its error line, go away, so say it in a toast.
        onError: (err) => {
          if (err instanceof ApiError && err.code === 'not_in_list') toast.show(errorMessage(t, err))
        },
      },
    )
  // A movie you only plan to watch has no rating: moving a rated one to
  // "Plan to watch" removes the rating, so ask first.
  const [confirmPlanning, setConfirmPlanning] = useState(false)
  const changeStatus = (s: Status) => {
    if (s === 'planning' && entry.status !== 'planning' && entry.rating !== null) setConfirmPlanning(true)
    else patch({ status: s })
  }
  const failure = update.error ?? remove.error ?? restore.error
  // The restore runs from the toast, after this editor is gone: a failure is shown in
  // a new toast that keeps "Undo", so it can be tried again.
  // If the movie is already in the list again, Undo has nothing to do: say so, without offering it again.
  const undo = (removed: Entry) => {
    restore.mutateAsync(removed).catch((err: unknown) => {
      if (err instanceof ApiError && err.code === 'already_in_list') toast.show(t('toast.alreadyInList', { title: m.title }))
      else toast.show(t('toast.undoFailed', { title: m.title, reason: movieErrorMessage(t, err) }), { label: t('toast.undo'), onClick: () => undo(removed) })
    })
  }
  // While the page is open a failed removal shows in the line above; after the user left, only a toast can tell.
  const open = useRef(true)
  useEffect(() => {
    open.current = true
    return () => {
      open.current = false
    }
  }, [])

  return (
    <>
      {confirmPlanning && entry.rating !== null && (
        <ConfirmDialog
          title={t('movie.planningQuestion')}
          text={t('movie.planningExplain', { title: m.title, rating: formatRating(locale, entry.rating) })}
          confirmLabel={t('movie.planningConfirm')}
          onConfirm={() => {
            setConfirmPlanning(false)
            patch({ status: 'planning' })
          }}
          onCancel={() => setConfirmPlanning(false)}
        />
      )}
      <FormError>{failure ? movieErrorMessage(t, failure) : null}</FormError>
      <div className="grid items-center gap-x-7 gap-y-5 lg:grid-cols-[minmax(240px,320px)_1fr_auto]">
        <div className="flex flex-col gap-2">
          <span id="mine-status" className="text-sm font-semibold">
            {t('movie.status')}
          </span>
          <StatusSelect value={entry.status} options={statuses} labelId="mine-status" onChange={changeStatus} />
        </div>

        <div className="flex flex-col gap-2">
          <span id="mine-rating" className="text-sm font-semibold">
            {t('movie.myRating')}
          </span>
          {entry.status === 'planning' ? (
            <p className="text-sm text-muted">{t('movie.rateAfterWatching')}</p>
          ) : (
            <StarRating value={entry.rating} labelId="mine-rating" onChange={(v) => patch({ rating: v })} />
          )}
        </div>

        <div className="flex items-center justify-between gap-3 border-t border-line pt-4 text-[13px] lg:flex-col lg:items-end lg:border-0 lg:pt-0">
          <span className="text-muted">
            {t('movie.addedOn', { date: new Intl.DateTimeFormat(locale, { dateStyle: 'long' }).format(new Date(entry.addedAt)) })}
          </span>
          <button
            type="button"
            disabled={remove.isPending}
            onClick={() =>
              // mutateAsync, not per-call callbacks: those don't run once the user has left the page,
              // and the Undo toast must appear anyway (a failure is shown by remove.error while the page is open).
              remove
                .mutateAsync(entry.titleId)
                .then((removed) => toast.show(t('toast.removed', { title: m.title }), { label: t('toast.undo'), onClick: () => undo(removed) }))
                .catch((err: unknown) => {
                  if (!open.current) toast.show(t('toast.removeFailed', { title: m.title, reason: movieErrorMessage(t, err) }))
                })
            }
            className="inline-flex items-center gap-1.5 font-semibold text-status-drop hover:underline"
          >
            <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth={2} strokeLinecap="round" strokeLinejoin="round" aria-hidden="true" className="size-4">
              <path d="M4 7h16M9 7V4h6v3M6 7l1 13h10l1-13" />
            </svg>
            {t('movie.remove')}
          </button>
        </div>
      </div>
    </>
  )
}
