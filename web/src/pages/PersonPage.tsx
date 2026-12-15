import { Button } from '../components/ui/Button'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Link, useParams } from 'react-router'
import { isPublicId, type SearchItem } from '../api/catalog'
import { ApiError } from '../api/client'
import { imdbPersonUrl, tmdbPersonUrl, usePerson, type FilmographyGroup, type FilmographyItem, type PersonManga, type PersonPage as PersonData } from '../api/people'
import { PersonPhoto } from '../components/PeopleBits'
import { Poster } from '../components/Poster'
import { StatusChip } from '../components/StatusChip'
import { FormError } from '../components/ui/FormError'
import { formatDate, parseDate, today, yearsBetween } from '../lib/age'
import { personErrorMessage } from '../lib/errors'
import { jobsText, knownForName, mangaRoleName } from '../lib/jobs'
import { useLocale } from '../lib/useLocale'

/** A biography longer than this is shown cut, with "Show all". */
const LONG_BIOGRAPHY = 800

/** /people/:id — a person: facts, biography, and the whole filmography; the id is the person's public id (the same shape as a movie's). */
export function PersonPage() {
  const { t } = useTranslation()
  const locale = useLocale()
  const { id = '' } = useParams()
  const valid = isPublicId(id)
  const person = usePerson(valid ? id : null, locale)

  if (!valid) return <FormError>{t('error.person_not_found')}</FormError>
  if (person.isError && !person.isFetching) {
    if (person.error instanceof ApiError && person.error.code === 'person_not_found') return <FormError>{t('error.person_not_found')}</FormError>
    return (
      <div className="flex flex-col items-start gap-3">
        <FormError>{personErrorMessage(t, person.error)}</FormError>
        <Button onClick={() => void person.refetch()}>
          {t('movie.retry')}
        </Button>
      </div>
    )
  }
  if (!person.isSuccess) {
    // The first open of a person waits for the import from TMDB.
    return (
      <div className="flex flex-col gap-4">
        <p role="status" className="text-2xl font-extrabold tracking-tight">
          {t('person.loading')}
        </p>
        <div aria-hidden="true" className="h-4 w-1/2 animate-pulse rounded bg-line motion-reduce:animate-none" />
        <div aria-hidden="true" className="h-4 w-1/3 animate-pulse rounded bg-line motion-reduce:animate-none" />
      </div>
    )
  }
  return <Person p={person.data} />
}

function Person({ p }: { p: PersonData }) {
  const { t } = useTranslation()
  const locale = useLocale()
  const born = parseDate(p.birthday)
  const age = yearsBetween(p.birthday, p.deathday ?? today())
  const noFilms = p.filmography.length === 0
  const onlyBooks = p.books.length > 0 && p.manga.length === 0 && noFilms
  const onlyManga = p.manga.length > 0 && p.books.length === 0 && noFilms
  const subtitle = [p.originalName, p.knownFor ? knownForName(t, p.knownFor, onlyBooks, onlyManga) : null].filter(Boolean).join(' · ')

  return (
    <div className="flex flex-col gap-8">
      <div className="grid gap-7 sm:grid-cols-[200px_1fr]">
        <PersonPhoto person={p} size="h632" className="w-40 sm:w-full" />
        <div className="flex min-w-0 flex-col gap-3.5">
          <h1 className="text-3xl leading-tight font-extrabold tracking-tight text-balance">{p.name}</h1>
          {subtitle && <p className="text-muted">{subtitle}</p>}
          <dl className="grid grid-cols-[max-content_1fr] gap-x-4 gap-y-1.5 text-sm">
            {p.birthday && (
              <>
                <dt className="text-muted">{t('person.born')}</dt>
                <dd>
                  {formatDate(p.birthday, locale)}
                  {born && age !== null && !p.deathday && ` (${t('person.age', { count: age })})`}
                </dd>
              </>
            )}
            {p.deathday && (
              <>
                <dt className="text-muted">{t('person.died')}</dt>
                <dd>
                  {formatDate(p.deathday, locale)}
                  {age !== null && p.birthday && ` (${t('person.agedAt', { count: age })})`}
                </dd>
              </>
            )}
            {p.placeOfBirth && (
              <>
                <dt className="text-muted">{t('person.birthplace')}</dt>
                <dd>{p.placeOfBirth}</dd>
              </>
            )}
            {p.inLibrary.total > 0 && (
              <>
                <dt className="text-muted">{t('person.inLibrary')}</dt>
                {/* Movies and series on one line, books and manga on others: watched and read are not the same thing. */}
                <dd className="flex flex-col">
                  {p.inLibrary.moviesAndSeries.total > 0 && (
                    <span>{t('person.library', { count: p.inLibrary.moviesAndSeries.total, watched: p.inLibrary.moviesAndSeries.completed })}</span>
                  )}
                  {p.inLibrary.books.total > 0 && <span>{t('person.libraryBooks', { count: p.inLibrary.books.total, read: p.inLibrary.books.completed })}</span>}
                  {p.inLibrary.manga.total > 0 && <span>{t('person.libraryManga', { count: p.inLibrary.manga.total, read: p.inLibrary.manga.completed })}</span>}
                </dd>
              </>
            )}
          </dl>
          {p.biography && <Biography text={p.biography} />}
          <div className="flex flex-wrap gap-4 text-sm font-semibold">
            {p.tmdbId !== null && (
              <a href={tmdbPersonUrl(p.tmdbId, locale)} target="_blank" rel="noopener noreferrer" className="text-accent-text hover:underline">
                {t('person.linkTmdb')} ↗
              </a>
            )}
            {p.openLibraryUrl && (
              <a href={p.openLibraryUrl} target="_blank" rel="noopener noreferrer" className="text-accent-text hover:underline">
                {t('person.linkOpenLibrary')} ↗
              </a>
            )}
            {p.anilistUrl && (
              <a href={p.anilistUrl} target="_blank" rel="noopener noreferrer" className="text-accent-text hover:underline">
                {t('person.linkAniList')} ↗
              </a>
            )}
            {p.imdbId && (
              <a href={imdbPersonUrl(p.imdbId)} target="_blank" rel="noopener noreferrer" className="text-accent-text hover:underline">
                {t('person.linkImdb')} ↗
              </a>
            )}
          </div>
        </div>
      </div>
      {p.books.length > 0 && <BooksGroup books={p.books} />}
      {p.manga.length > 0 && <MangaGroup manga={p.manga} />}
      {p.filmography.length > 0 ? p.filmography.map((g) => <Group key={g.job} group={g} />) : p.books.length === 0 && p.manga.length === 0 && <p className="text-muted">{t('person.noMovies')}</p>}
    </div>
  )
}

/** The biography; a long one is cut to a few lines with a button for the rest. */
function Biography({ text }: { text: string }) {
  const { t } = useTranslation()
  const [open, setOpen] = useState(false)
  const long = text.length > LONG_BIOGRAPHY
  return (
    <div className="flex max-w-prose flex-col items-start gap-1.5">
      <p id="person-bio" className={`whitespace-pre-line ${long && !open ? 'line-clamp-5' : ''}`}>
        {text}
      </p>
      {long && (
        <button type="button" aria-expanded={open} aria-controls="person-bio" onClick={() => setOpen(!open)} className="rounded text-sm font-bold text-accent-text hover:underline">
          {open ? t('person.showLess') : t('person.showAll')}
        </button>
      )}
    </div>
  )
}

function Group({ group }: { group: FilmographyGroup }) {
  const { t } = useTranslation()
  const heading = jobsText(t, [group.job])
  return (
    <section aria-label={heading} className="flex flex-col gap-2">
      <h2 className="text-xl font-bold">
        {heading} <span className="text-sm font-medium text-muted">{group.items.length}</span>
      </h2>
      <ul className="divide-y divide-line">
        {group.items.map((it) => (
          <li key={it.title.id}>
            <MovieRow item={it} acting={group.job === 'Actor'} />
          </li>
        ))}
      </ul>
    </section>
  )
}

/** An author's books, newest first: the year, the cover, the title and the user's status. */
function BooksGroup({ books }: { books: SearchItem[] }) {
  const { t } = useTranslation()
  return (
    <section aria-label={t('person.books')} className="flex flex-col gap-2">
      <h2 className="text-xl font-bold">
        {t('person.books')} <span className="text-sm font-medium text-muted">{books.length}</span>
      </h2>
      <ul className="divide-y divide-line">
        {books.map((b) => (
          <li key={b.id}>
            <Link to={`/books/${b.id}`} className="group grid grid-cols-[44px_40px_1fr] items-center gap-x-3.5 gap-y-1 rounded-lg py-2.5 sm:grid-cols-[52px_46px_1fr_auto]">
              <span className="font-semibold text-muted tabular-nums">{b.year ?? t('person.noYear')}</span>
              <Poster path={b.posterPath} title={b.title} size="xs" className="w-10 rounded-md sm:w-[46px]" />
              <span className="font-bold group-hover:underline">{b.title}</span>
              {b.entry && (
                <span className="col-start-3 justify-self-start sm:col-start-auto">
                  <StatusChip status={b.entry.status} type="book" />
                </span>
              )}
            </Link>
          </li>
        ))}
      </ul>
    </section>
  )
}

/** A maker's manga, newest first: the year, the cover, the title with the person's role on it, and the user's status. */
function MangaGroup({ manga }: { manga: PersonManga[] }) {
  const { t } = useTranslation()
  return (
    <section aria-label={t('person.manga')} className="flex flex-col gap-2">
      <h2 className="text-xl font-bold">
        {t('person.manga')} <span className="text-sm font-medium text-muted">{manga.length}</span>
      </h2>
      <ul className="divide-y divide-line">
        {manga.map((m) => (
          <li key={m.id}>
            <Link to={`/manga/${m.id}`} className="group grid grid-cols-[44px_40px_1fr] items-center gap-x-3.5 gap-y-1 rounded-lg py-2.5 sm:grid-cols-[52px_46px_1fr_auto]">
              <span className="font-semibold text-muted tabular-nums">{m.year ?? t('person.noYear')}</span>
              <Poster path={m.posterPath} title={m.title} size="xs" className="w-10 rounded-md sm:w-[46px]" />
              <span className="flex min-w-0 flex-col">
                <span className="font-bold group-hover:underline">{m.title}</span>
                <span className="text-[13px] leading-snug text-muted">{mangaRoleName(t, m.role)}</span>
              </span>
              {m.entry && (
                <span className="col-start-3 justify-self-start sm:col-start-auto">
                  <StatusChip status={m.entry.status} type="manga" />
                </span>
              )}
            </Link>
          </li>
        ))}
      </ul>
    </section>
  )
}

function MovieRow({ item, acting }: { item: FilmographyItem; acting: boolean }) {
  const { t } = useTranslation()
  const movie = item.title
  const series = movie.type === 'series'
  const line = acting ? item.character : jobsText(t, item.jobs)
  const counts = [item.episodes ? t('series.episodesCount', { count: item.episodes }) : null, item.seasons !== null ? t('series.seasonsCount', { count: item.seasons }) : null].filter(Boolean).join(' · ')
  return (
    <Link
      to={`/${series ? 'series' : 'movies'}/${movie.id}`}
      className="group grid grid-cols-[44px_40px_1fr] items-center gap-x-3.5 gap-y-1 rounded-lg py-2.5 sm:grid-cols-[52px_46px_1fr_auto]"
    >
      <span className="font-semibold text-muted tabular-nums">{movie.year ?? t('person.noYear')}</span>
      <Poster path={movie.posterPath} title={movie.title} size="xs" className="w-10 rounded-md sm:w-[46px]" />
      <span className="flex min-w-0 flex-col">
        <span className="font-bold group-hover:underline">
          {movie.title}
          {series && <span className="ml-2 rounded border border-line px-1.5 py-px align-middle text-[10.5px] font-bold tracking-wide text-muted uppercase">{t('person.series')}</span>}
        </span>
        {line && <span className="text-[13px] leading-snug text-muted">{line}</span>}
        {series && counts && <span className="text-[13px] leading-snug text-muted">{counts}</span>}
      </span>
      {movie.entry && (
        <span className="col-start-3 justify-self-start sm:col-start-auto">
          <StatusChip status={movie.entry.status} />
        </span>
      )}
    </Link>
  )
}
