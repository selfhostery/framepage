import { useTranslation } from 'react-i18next'
import { Link, useParams } from 'react-router'
import { useBook, type Book } from '../api/books'
import { hasLibraryType, useAccount } from '../api/auth'
import { isPublicId } from '../api/catalog'
import { ApiError } from '../api/client'
import { personPath } from '../api/people'
import { ReadingMine } from '../components/ReadingMine'
import { MyReadingBar } from '../components/MyReadingBar'
import { HeroCategories } from '../components/CategoryBits'
import { HeroPoster } from '../components/HeroPoster'
import { HeroShell, HeroTitle, MovieHeroFrame } from '../components/MovieHero'
import { Genres } from '../components/MovieBits'
import { SideRail } from '../components/SideRail'
import { TypeOffMine } from '../components/TypeOffAdd'
import { FormError } from '../components/ui/FormError'
import { bookErrorMessage } from '../lib/errors'
import { useLocale } from '../lib/useLocale'
import { useMediaQuery } from '../lib/useMediaQuery'

/** /books/:id — a book (a work on Open Library), and the user's own status and rating; the id is the book's public id. */
export function BookPage() {
  const { t } = useTranslation()
  const locale = useLocale()
  const { id = '' } = useParams()
  const valid = isPublicId(id)
  const book = useBook(valid ? id : null, locale)

  if (!valid) return <FormError>{t('error.book_not_found')}</FormError>
  // The frame of the page is there at once, while the book loads (the first open of a book waits for Open Library).
  if (book.isPending || (book.isError && book.isFetching)) return <MovieHeroFrame label={t('book.loadingRegion')} loadingText={t('book.loading')} />
  if (book.isError) {
    if (book.error instanceof ApiError && book.error.code === 'book_not_found') return <FormError>{bookErrorMessage(t, book.error)}</FormError>
    return <MovieHeroFrame label={t('book.loadingRegion')} error={bookErrorMessage(t, book.error)} onRetry={() => void book.refetch()} />
  }
  // A new instance per book: no add or save state carries over from the previous one.
  return <BookLayout key={book.data.id} book={book.data} />
}

/** The hero, then from 1024 px the rail with Mine beside the main column; narrower, one column with Mine last. */
function BookLayout({ book: b }: { book: Book }) {
  const wide = useMediaQuery('(min-width: 1024px)')
  const phone = useMediaQuery('(max-width: 599px)')
  // Books turned off (Settings → Library): the page as usual; Mine shows a kept entry to read only, or offers to add, turning books on.
  const typeOn = hasLibraryType(useAccount(), 'book')
  const mine = typeOn ? <ReadingMine title={b} type="book" /> : <TypeOffMine title={{ id: b.id, type: 'book', title: b.title, hasEntry: !!b.entry }} entry={b.entry} />
  const main = (
    <div className="flex min-w-0 flex-col gap-[clamp(2rem,1.5rem+2vw,3rem)]">
      <Overview book={b} />
      <Links book={b} />
    </div>
  )
  return (
    <div className="flex flex-col gap-8">
      <BookHero book={b} />
      {wide ? (
        <div className="grid grid-cols-[260px_minmax(0,1fr)] items-start gap-10">
          <SideRail>{mine}</SideRail>
          {main}
        </div>
      ) : (
        <div className="flex flex-col gap-8">
          {main}
          {mine}
        </div>
      )}
      {/* The footer's bottom padding keeps the page's end clear of the bar (AppShell). */}
      {phone && <MyReadingBar title={b} type="book" typeOn={typeOn} />}
    </div>
  )
}

/** The hero: the cover, the title, the authors (each a link to their page), the year, the categories and the subjects. */
function BookHero({ book: b }: { book: Book }) {
  return (
    <HeroShell backdropPath={null} posterPath={b.posterPath} poster={(b.posterPath || b.entry) && <HeroPoster key={b.id} movie={b} changeable={false} />}>
      <HeroTitle title={b.title} originalTitle={b.originalTitle} />
      <BookMeta book={b} />
      <HeroCategories id={b.id} categories={b.categories} categoriesManual={b.categoriesManual} kind="book" />
      <Genres genres={b.subjects} className="ring-white/30" />
    </HeroShell>
  )
}

function BookMeta({ book: b }: { book: Book }) {
  const { t } = useTranslation()
  return (
    <p className="flex flex-wrap items-baseline gap-x-2 text-fluid-sm text-white/80">
      {b.authors.length > 0 && (
        <span>
          <span className="sr-only">{t('book.authors')}: </span>
          {b.authors.map((a, i) => (
            <span key={a.id}>
              {i > 0 && ', '}
              <Link to={personPath(a)} className="font-semibold text-white hover:underline">
                {a.name}
              </Link>
            </span>
          ))}
        </span>
      )}
      {b.year !== null && (
        <span>
          {b.authors.length > 0 && <span aria-hidden="true">· </span>}
          {b.year}
        </span>
      )}
    </p>
  )
}

function Overview({ book: b }: { book: Book }) {
  const { t } = useTranslation()
  if (!b.overview) return null
  return (
    <section aria-labelledby="book-overview" className="flex flex-col gap-3">
      <h2 id="book-overview" className="text-fluid-lg font-bold">
        {t('book.about')}
      </h2>
      <p className="max-w-prose text-fluid-base leading-relaxed whitespace-pre-line">{b.overview}</p>
    </section>
  )
}

/** The book's page on Open Library, a link the user opens on purpose. */
function Links({ book: b }: { book: Book }) {
  const { t } = useTranslation()
  return (
    <section aria-label={t('person.links')} className="flex flex-wrap gap-4 text-sm font-semibold">
      <a href={b.openLibraryUrl} target="_blank" rel="noopener noreferrer" className="text-accent-text hover:underline">
        {t('book.openOpenLibrary')}
      </a>
    </section>
  )
}
