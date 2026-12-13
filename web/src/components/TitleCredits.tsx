import { useId, useRef, useState, type KeyboardEvent, type ReactNode } from 'react'
import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'
import { useMovieCredits, type CastCredit, type Maker, type Movie } from '../api/catalog'
import { episodeCast, useSeasonCredits, useSeriesCredits, type EpisodeActor, type EpisodeCredits as EpisodePeople, type Season, type Series } from '../api/series'
import { useLocale } from '../lib/useLocale'
import { movieErrorMessage, seriesErrorMessage } from '../lib/errors'
import { castLine, departmentName, jobsText } from '../lib/jobs'
import { PersonCard } from './PeopleBits'

type Tab = 'main' | 'cast' | 'crew'
const KEY = '' // the "Key" pill: the title's key crew (the departments are named by TMDB, so no name can clash with this)
/** How many cards the Main tab shows, the directors (a series: its creators) included. */
const MAIN_CARDS = 10

type Actor = CastCredit & { episodes?: number | null; guest?: boolean }

/** What the full lists' request gives the block. */
interface FullCredits {
  data?: { cast: Actor[]; departments: { department: string; people: Maker[] }[] }
  isError: boolean
  error: unknown
  refetch: () => unknown
}

/** Cast and crew on the movie page (see TitleCredits). */
export function MovieCredits({ movie: m }: { movie: Movie }) {
  const locale = useLocale()
  const [opened, setOpened] = useState(false)
  const full = useMovieCredits(m.id, locale, opened)
  return (
    <TitleCredits
      path={`/movies/${m.id}/credits`}
      cast={m.cast}
      makers={m.makers}
      castCount={m.castCount}
      crewCount={m.crewCount}
      lead="Director"
      full={full}
      onOpen={() => setOpened(true)}
      errorText={movieErrorMessage}
    />
  )
}

/** Cast and crew on the series page, over all its seasons (see TitleCredits); its creators lead Main. */
export function SeriesCredits({ series: s }: { series: Series }) {
  const locale = useLocale()
  const [opened, setOpened] = useState(false)
  const full = useSeriesCredits(s.id, locale, opened)
  return (
    <TitleCredits
      path={`/series/${s.id}/credits`}
      cast={s.cast}
      makers={s.makers}
      castCount={s.castCount}
      crewCount={s.crewCount}
      lead="Creator"
      full={full}
      onOpen={() => setOpened(true)}
      errorText={seriesErrorMessage}
    />
  )
}

/** Cast and crew on a season's page: the same section over the season's own people (the episodes count is in the season). */
export function SeasonCredits({ season: se }: { season: Season }) {
  const locale = useLocale()
  const [opened, setOpened] = useState(false)
  const full = useSeasonCredits(se.series.id, se.number, locale, opened)
  return (
    <TitleCredits
      path={`/series/${se.series.id}/seasons/${se.number}/credits`}
      cast={se.cast}
      makers={se.makers}
      castCount={se.castCount}
      crewCount={se.crewCount}
      lead="Creator"
      full={full}
      onOpen={() => setOpened(true)}
      errorText={seriesErrorMessage}
    />
  )
}

/**
 * Cast and crew on an episode's page: its directors lead Main, then its guest stars and the season's regular cast
 * (one request brings them all, so the full lists are there at once).
 */
export function EpisodeCredits({ seriesId, season, episode, credits }: { seriesId: string; season: number; episode: number; credits: EpisodePeople }) {
  const cast: EpisodeActor[] = episodeCast(credits)
  const crew = new Set(credits.departments.flatMap((d) => d.people.map((p) => p.person.id))).size
  return (
    <TitleCredits
      path={`/series/${seriesId}/seasons/${season}/episodes/${episode}/credits`}
      cast={cast}
      makers={credits.makers}
      castCount={cast.length}
      crewCount={crew}
      lead="Director"
      full={{ data: { cast, departments: credits.departments }, isError: false, error: null, refetch: () => {} }}
      onOpen={() => {}}
      errorText={seriesErrorMessage}
    />
  )
}

/**
 * Cast and crew on a title's page: one section with three tabs (Main, Cast, Crew) over
 * one row of cards. Main and the key crew come with the title; the full lists are asked
 * for when the Cast or Crew tab is opened for the first time.
 */
function TitleCredits({
  path,
  cast,
  makers,
  castCount,
  crewCount,
  lead,
  full: credits,
  onOpen,
  errorText,
}: {
  path: string
  cast: Actor[]
  makers: Maker[]
  castCount: number
  crewCount: number
  /** The job whose people come first on Main: a movie's directors, a series' creators. */
  lead: string
  /** The full lists, asked for once [onOpen] was called. */
  full: FullCredits
  onOpen: () => void
  errorText: (t: ReturnType<typeof useTranslation>['t'], err: unknown) => string
}) {
  const { t } = useTranslation()
  const uid = useId()
  const [tab, setTab] = useState<Tab>('main')
  const [department, setDepartment] = useState(KEY)
  const refs = useRef<Partial<Record<Tab, HTMLButtonElement | null>>>({})

  const total = castCount + crewCount
  if (total === 0) return null
  // Credits, but none for the row (only crew outside the key jobs): still a way to the full list.
  if (cast.length === 0 && makers.length === 0) {
    return (
      <Link to={path} className="self-start text-sm font-bold text-accent-text hover:underline">
        {t('credits.allLink')}
      </Link>
    )
  }

  const tabs: { key: Tab; name: string; count: number | null }[] = [{ key: 'main', name: t('credits.tabMain'), count: null }]
  if (castCount > 0) tabs.push({ key: 'cast', name: t('credits.tabCast'), count: castCount })
  if (crewCount > 0) tabs.push({ key: 'crew', name: t('credits.tabCrew'), count: crewCount })

  const select = (key: Tab) => {
    setTab(key)
    if (key !== 'main') onOpen()
  }
  const onKeyDown = (e: KeyboardEvent) => {
    // From the tab that has the focus (it can differ from the selected one after a click elsewhere).
    const focused = tabs.findIndex((x) => refs.current[x.key] === document.activeElement)
    const at = focused >= 0 ? focused : Math.max(0, tabs.findIndex((x) => x.key === tab))
    const to = e.key === 'ArrowRight' ? tabs[(at + 1) % tabs.length] : e.key === 'ArrowLeft' ? tabs[(at + tabs.length - 1) % tabs.length] : e.key === 'Home' ? tabs[0] : e.key === 'End' ? tabs[tabs.length - 1] : undefined
    if (!to) return
    e.preventDefault()
    select(to.key)
    refs.current[to.key]?.focus()
  }

  const full = credits.data
  const departments = full?.departments ?? []
  // Nothing key (a season has little more than its composer): the Key pill is left out and the first department shows.
  const noKey = makers.length === 0
  const selected = department === KEY && noKey ? (departments[0]?.department ?? KEY) : department
  const tabId = (k: Tab) => `${uid}-tab-${k}`
  const current = tabs.find((x) => x.key === tab) ?? tabs[0]!

  let cards: ReactNode
  let more: string | null = null
  if (tab === 'main') {
    const leads = makers.filter((mk) => mk.jobs.includes(lead)).slice(0, MAIN_CARDS)
    const actors = cast.slice(0, Math.max(0, MAIN_CARDS - leads.length))
    cards = (
      <>
        {leads.map((mk) => (
          <Card key={`d-${mk.person.id}`}>
            <PersonCard person={mk.person} line={jobsText(t, mk.jobs)} accent />
          </Card>
        ))}
        {actors.map((c, i) => (
          <Card key={`${c.person.id}-${i}`}>
            <PersonCard person={c.person} line={castLine(t, c)} />
          </Card>
        ))}
      </>
    )
    if (total > leads.length + actors.length) more = t('credits.moreAll', { count: total })
  } else if (tab === 'cast') {
    // While the full list loads, the first actors already here keep the row from jumping to empty.
    const list = full ? full.cast : cast
    cards = list.map((c, i) => (
      <Card key={`${c.person.id}-${i}`}>
        <PersonCard person={c.person} line={castLine(t, c)} />
      </Card>
    ))
    more = t('credits.moreActorsAll', { count: castCount })
  } else {
    const dept = selected === KEY ? undefined : departments.find((d) => d.department === selected)
    const people = dept ? dept.people : makers
    cards = people.map((mk) => (
      <Card key={mk.person.id}>
        <PersonCard person={mk.person} line={jobsText(t, mk.jobs)} accent={!dept} />
      </Card>
    ))
    more = t('credits.moreCrewAll', { count: crewCount })
  }

  return (
    <section className="flex flex-col gap-4" aria-labelledby={`${uid}-title`}>
      <div className="flex flex-wrap items-end justify-between gap-x-6 gap-y-2">
        <div>
          <h2 id={`${uid}-title`} className="text-lg font-bold">
            {t('credits.section')}
          </h2>
          <p className="text-sm text-muted">{t('credits.total', { count: total })}</p>
        </div>
        <div role="tablist" aria-label={t('credits.lists')} onKeyDown={onKeyDown} className="flex flex-wrap gap-x-5">
          {tabs.map((x) => (
            <button
              key={x.key}
              ref={(el) => {
                refs.current[x.key] = el
              }}
              type="button"
              role="tab"
              id={tabId(x.key)}
              aria-selected={tab === x.key}
              aria-controls={`${uid}-panel`}
              tabIndex={tab === x.key ? 0 : -1}
              onClick={() => select(x.key)}
              className={`min-h-10 border-b-2 py-1.5 text-sm font-bold ${tab === x.key ? 'border-accent-text text-text' : 'border-transparent text-muted hover:text-text'}`}
            >
              {x.name}
              {x.count !== null && (
                <>
                  {' '}
                  <span className="font-medium opacity-80">{x.count}</span>
                </>
              )}
            </button>
          ))}
        </div>
      </div>
      <div role="tabpanel" id={`${uid}-panel`} aria-labelledby={tabId(tab)} className="flex flex-col gap-4">
        {tab === 'crew' && departments.length > 0 && (
          <div role="group" aria-label={t('credits.departments')} className="flex flex-wrap gap-2">
            {!noKey && (
              <Pill pressed={selected === KEY} onClick={() => setDepartment(KEY)}>
                {t('credits.key')}
              </Pill>
            )}
            {departments.map((d) => (
              <Pill key={d.department} pressed={selected === d.department} onClick={() => setDepartment(d.department)}>
                {departmentName(t, d.department)} <span className="font-medium opacity-80">{d.people.length}</span>
              </Pill>
            ))}
          </div>
        )}
        {tab !== 'main' && credits.isError && (
          <div className="flex flex-wrap items-center gap-3 text-sm">
            <span role="alert" className="text-status-drop">
              {errorText(t, credits.error)}
            </span>
            <button type="button" onClick={() => void credits.refetch()} className="font-bold text-accent-text hover:underline">
              {t('movie.retry')}
            </button>
          </div>
        )}
        {/* Focusable, so the keyboard can scroll the row (the arrow keys scroll it; the cards inside are links to the people). */}
        <ul aria-label={current.name} tabIndex={0} className="-m-1.5 flex gap-4 overflow-x-auto p-1.5 pb-4.5">
          {cards}
          {more && (
            <li className="w-33 shrink-0">
              <Link
                to={path}
                className="grid aspect-2/3 place-items-center rounded-xl border border-dashed border-line p-3 text-center text-sm font-bold text-accent-text hover:underline"
              >
                {t('credits.moreArrow', { text: more })}
              </Link>
            </li>
          )}
        </ul>
      </div>
      <Link to={path} className="self-start text-sm font-bold text-accent-text hover:underline">
        {t('credits.fullLink')}
      </Link>
    </section>
  )
}

function Card({ children }: { children: ReactNode }) {
  return <li className="w-33 shrink-0">{children}</li>
}

function Pill({ pressed, onClick, children }: { pressed: boolean; onClick: () => void; children: ReactNode }) {
  return (
    <button
      type="button"
      aria-pressed={pressed}
      onClick={onClick}
      className={`min-h-9 rounded-full border px-3.5 py-1 text-sm font-bold ${pressed ? 'border-primary bg-primary text-primary-fg' : 'border-line text-muted hover:text-text'}`}
    >
      {children}
    </button>
  )
}
