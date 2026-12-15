import { useTranslation } from 'react-i18next'
import { Link, useParams } from 'react-router'
import { useManga, type Manga } from '../api/manga'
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
import { mangaErrorMessage } from '../lib/errors'
import { mangaRoleName } from '../lib/jobs'
import { useLocale } from '../lib/useLocale'
import { useMediaQuery } from '../lib/useMediaQuery'

/** /manga/:id — a manga (an entry on AniList), and the user's own status and rating; the id is the manga's public id. */
export function MangaPage() {
  const { t } = useTranslation()
  const locale = useLocale()
  const { id = '' } = useParams()
  const valid = isPublicId(id)
  const manga = useManga(valid ? id : null, locale)

  if (!valid) return <FormError>{t('error.manga_not_found')}</FormError>
  // The frame of the page is there at once, while the manga loads (the first open of a manga waits for AniList).
  if (manga.isPending || (manga.isError && manga.isFetching)) return <MovieHeroFrame label={t('manga.loadingRegion')} loadingText={t('manga.loading')} />
  if (manga.isError) {
    if (manga.error instanceof ApiError && manga.error.code === 'manga_not_found') return <FormError>{mangaErrorMessage(t, manga.error)}</FormError>
    return <MovieHeroFrame label={t('manga.loadingRegion')} error={mangaErrorMessage(t, manga.error)} onRetry={() => void manga.refetch()} />
  }
  // A new instance per manga: no add or save state carries over from the previous one.
  return <MangaLayout key={manga.data.id} manga={manga.data} />
}

/** The hero, then from 1024 px the rail with Mine beside the main column; narrower, one column with Mine last. */
function MangaLayout({ manga: m }: { manga: Manga }) {
  const wide = useMediaQuery('(min-width: 1024px)')
  const phone = useMediaQuery('(max-width: 599px)')
  // Manga turned off (Settings → Library): the page as usual; Mine shows a kept entry to read only, or offers to add, turning manga on.
  const typeOn = hasLibraryType(useAccount(), 'manga')
  const mine = typeOn ? <ReadingMine title={m} type="manga" /> : <TypeOffMine title={{ id: m.id, type: 'manga', title: m.title, hasEntry: !!m.entry }} entry={m.entry} />
  const main = (
    <div className="flex min-w-0 flex-col gap-[clamp(2rem,1.5rem+2vw,3rem)]">
      <Overview manga={m} />
      <Links manga={m} />
    </div>
  )
  return (
    <div className="flex flex-col gap-8">
      <MangaHero manga={m} />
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
      {phone && <MyReadingBar title={m} type="manga" typeOn={typeOn} />}
    </div>
  )
}

/** The hero: the cover, the titles, the makers (each a link to their page) and the years, the facts, the categories, the genres and the tags. */
function MangaHero({ manga: m }: { manga: Manga }) {
  // The romaji is a third title line when it is neither of the two above.
  const romaji = m.titleRomaji && m.titleRomaji !== m.title && m.titleRomaji !== m.originalTitle ? m.titleRomaji : null
  return (
    <HeroShell backdropPath={null} posterPath={m.posterPath} poster={(m.posterPath || m.entry) && <HeroPoster key={m.id} movie={m} changeable={false} />}>
      <HeroTitle title={m.title} originalTitle={m.originalTitle} />
      {romaji && (
        <p className="text-fluid-sm text-white/60">{romaji}</p>
      )}
      <MangaMeta manga={m} />
      <MangaFacts manga={m} />
      <HeroCategories id={m.id} categories={m.categories} categoriesManual={m.categoriesManual} kind="manga" />
      <Genres genres={[...new Set([...m.genres, ...m.tags])]} className="ring-white/30" />
    </HeroShell>
  )
}

/** The years: "1999–2023", "1999–" while it is still coming out, else the year it started. */
function yearsText(m: Manga): string | null {
  if (m.year === null) return null
  if (m.publication === 'releasing' && m.format === 'manga') return `${m.year}–`
  return m.endYear !== null && m.endYear !== m.year ? `${m.year}–${m.endYear}` : String(m.year)
}

/** The makers, each a link to their page with the job in words, then the years. */
function MangaMeta({ manga: m }: { manga: Manga }) {
  const { t } = useTranslation()
  const years = yearsText(m)
  return (
    <p className="flex flex-wrap items-baseline gap-x-2 text-fluid-sm text-white/80">
      {m.creators.length > 0 && (
        <span>
          <span className="sr-only">{t('manga.makers')}: </span>
          {m.creators.map((c, i) => (
            <span key={c.person.id}>
              {i > 0 && ', '}
              <Link to={personPath(c.person)} className="font-semibold text-white hover:underline">
                {c.person.name}
              </Link>{' '}
              <span>({mangaRoleName(t, c.job)})</span>
            </span>
          ))}
        </span>
      )}
      {years && (
        <span>
          {m.creators.length > 0 && <span aria-hidden="true">· </span>}
          {years}
        </span>
      )}
    </p>
  )
}

/** Chapters and volumes, how it is going and whether it is a one-shot, in words. */
function MangaFacts({ manga: m }: { manga: Manga }) {
  const { t } = useTranslation()
  const facts: string[] = []
  if (m.format === 'one_shot') facts.push(t('manga.oneShot'))
  if (m.chapters !== null) facts.push(t('manga.chapters', { count: m.chapters }))
  if (m.volumes !== null) facts.push(t('manga.volumes', { count: m.volumes }))
  if (m.publication) facts.push(t(`manga.publication.${m.publication}`))
  if (facts.length === 0) return null
  return <p className="text-fluid-sm text-white/80">{facts.join(' · ')}</p>
}

function Overview({ manga: m }: { manga: Manga }) {
  const { t } = useTranslation()
  if (!m.overview) return null
  return (
    <section aria-labelledby="manga-overview" className="flex flex-col gap-3">
      <h2 id="manga-overview" className="text-fluid-lg font-bold">
        {t('manga.about')}
      </h2>
      <p className="max-w-prose text-fluid-base leading-relaxed whitespace-pre-line">{m.overview}</p>
    </section>
  )
}

/** The manga's page on AniList, a link the user opens on purpose. */
function Links({ manga: m }: { manga: Manga }) {
  const { t } = useTranslation()
  return (
    <section aria-label={t('person.links')} className="flex flex-wrap gap-4 text-sm font-semibold">
      <a href={m.anilistUrl} target="_blank" rel="noopener noreferrer" className="text-accent-text hover:underline">
        {t('manga.openAniList')}
      </a>
    </section>
  )
}
