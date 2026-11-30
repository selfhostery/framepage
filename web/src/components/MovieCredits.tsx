import type { ReactNode } from 'react'
import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'
import type { Movie } from '../api/catalog'
import { jobsText } from '../lib/jobs'
import { PersonCard } from './PeopleBits'

const creditsPath = (m: Movie) => `/movies/${m.id}/credits`

/**
 * The cast and the makers on the movie page: two rows of cards, each hidden when
 * the movie has nothing for it (credits not filled in yet).
 */
export function MovieCredits({ movie: m }: { movie: Movie }) {
  const { t } = useTranslation()
  const moreCrew = Math.max(0, m.crewCount - m.makers.length)
  const moreActors = Math.max(0, m.castCount - m.cast.length)
  const castMore =
    moreActors > 0 && m.crewCount > 0
      ? t('credits.and', { first: t('credits.moreActors', { count: moreActors }), second: t('credits.crewPeople', { count: m.crewCount }) })
      : moreActors > 0
        ? t('credits.moreActors', { count: moreActors })
        : m.crewCount > 0
          ? t('credits.moreCrew', { count: m.crewCount })
          : null

  return (
    <>
      {m.cast.length > 0 && (
        <CardRow id="movie-cast" title={t('credits.cast')} link={t('credits.allLink')} to={creditsPath(m)} more={castMore}>
          {m.cast.map((c, i) => (
            <li key={`${c.person.id}-${i}`} className="w-33 shrink-0">
              <PersonCard person={c.person} line={c.character} />
            </li>
          ))}
        </CardRow>
      )}
      {m.makers.length > 0 && (
        <CardRow id="movie-makers" title={t('credits.makers')} link={t('credits.crewLink')} to={creditsPath(m)} more={moreCrew > 0 ? t('credits.moreCrew', { count: moreCrew }) : null}>
          {m.makers.map((mk) => (
            <li key={mk.person.id} className="w-33 shrink-0">
              <PersonCard person={mk.person} line={jobsText(t, mk.jobs)} />
            </li>
          ))}
        </CardRow>
      )}
      {/* Credits, but none for the rows (only crew outside the key jobs): still a way to the full list. */}
      {m.cast.length === 0 && m.makers.length === 0 && m.castCount + m.crewCount > 0 && (
        <Link to={creditsPath(m)} className="self-start text-sm font-bold text-accent-text hover:underline">
          {t('credits.allLink')}
        </Link>
      )}
    </>
  )
}

/** A section with a header link and a horizontally scrolling list of cards; `more` is the text of the last card, a link to the full list. */
function CardRow({ id, title, link, to, more, children }: { id: string; title: string; link: string; to: string; more: string | null; children: ReactNode }) {
  const { t } = useTranslation()
  return (
    <section className="flex flex-col gap-4 rounded-2xl border border-line bg-surface p-6" aria-labelledby={id}>
      <div className="flex flex-wrap items-baseline justify-between gap-x-4 gap-y-1">
        <h2 id={id} className="text-lg font-bold">
          {title}
        </h2>
        <Link to={to} className="text-sm font-bold text-accent-text hover:underline">
          {link}
        </Link>
      </div>
      {/* Focusable, so the keyboard can scroll the row (the arrow keys scroll it; the cards inside are links to the people). */}
      <ul aria-labelledby={id} tabIndex={0} className="flex gap-4 overflow-x-auto pb-3">
        {children}
        {more && (
          <li className="w-33 shrink-0">
            <Link
              to={to}
              className="grid aspect-2/3 place-items-center rounded-xl border border-dashed border-line p-3 text-center text-sm font-bold text-accent-text hover:underline"
            >
              {t('credits.moreArrow', { text: more })}
            </Link>
          </li>
        )}
      </ul>
    </section>
  )
}
