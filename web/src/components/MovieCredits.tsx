import { useId, useRef, useState, type KeyboardEvent, type ReactNode } from 'react'
import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'
import { useMovieCredits, type Movie } from '../api/catalog'
import { useLocale } from '../lib/useLocale'
import { movieErrorMessage } from '../lib/errors'
import { departmentName, jobsText } from '../lib/jobs'
import { PersonCard } from './PeopleBits'

const creditsPath = (m: Movie) => `/movies/${m.id}/credits`

type Tab = 'main' | 'cast' | 'crew'
const KEY = '' // the "Key" pill: the movie's key crew (the departments are named by TMDB, so no name can clash with this)
/** How many cards the Main tab shows, the directors included. */
const MAIN_CARDS = 10

/**
 * Cast and crew on the movie page: one section with three tabs (Main, Cast, Crew) over
 * one row of cards. Main and the key crew come with the movie; the full lists are asked
 * for when the Cast or Crew tab is opened for the first time.
 */
export function MovieCredits({ movie: m }: { movie: Movie }) {
  const { t } = useTranslation()
  const locale = useLocale()
  const uid = useId()
  const [tab, setTab] = useState<Tab>('main')
  const [department, setDepartment] = useState(KEY)
  const [opened, setOpened] = useState(false)
  const refs = useRef<Partial<Record<Tab, HTMLButtonElement | null>>>({})
  const credits = useMovieCredits(m.id, locale, opened)

  const total = m.castCount + m.crewCount
  if (total === 0) return null
  // Credits, but none for the row (only crew outside the key jobs): still a way to the full list.
  if (m.cast.length === 0 && m.makers.length === 0) {
    return (
      <Link to={creditsPath(m)} className="self-start text-sm font-bold text-accent-text hover:underline">
        {t('credits.allLink')}
      </Link>
    )
  }

  const tabs: { key: Tab; name: string; count: number | null }[] = [{ key: 'main', name: t('credits.tabMain'), count: null }]
  if (m.castCount > 0) tabs.push({ key: 'cast', name: t('credits.tabCast'), count: m.castCount })
  if (m.crewCount > 0) tabs.push({ key: 'crew', name: t('credits.tabCrew'), count: m.crewCount })

  const select = (key: Tab) => {
    setTab(key)
    if (key !== 'main') setOpened(true)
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
  const tabId = (k: Tab) => `${uid}-tab-${k}`
  const current = tabs.find((x) => x.key === tab) ?? tabs[0]!

  let cards: ReactNode
  let more: string | null = null
  if (tab === 'main') {
    const directors = m.makers.filter((mk) => mk.jobs.includes('Director')).slice(0, MAIN_CARDS)
    const actors = m.cast.slice(0, Math.max(0, MAIN_CARDS - directors.length))
    cards = (
      <>
        {directors.map((mk) => (
          <Card key={`d-${mk.person.id}`}>
            <PersonCard person={mk.person} line={jobsText(t, mk.jobs)} accent />
          </Card>
        ))}
        {actors.map((c, i) => (
          <Card key={`${c.person.id}-${i}`}>
            <PersonCard person={c.person} line={c.character} />
          </Card>
        ))}
      </>
    )
    if (total > directors.length + actors.length) more = t('credits.moreAll', { count: total })
  } else if (tab === 'cast') {
    // While the full list loads, the first actors already here keep the row from jumping to empty.
    const list = full ? full.cast : m.cast
    cards = list.map((c, i) => (
      <Card key={`${c.person.id}-${i}`}>
        <PersonCard person={c.person} line={c.character} />
      </Card>
    ))
    more = t('credits.moreActorsAll', { count: m.castCount })
  } else {
    const dept = department === KEY ? undefined : departments.find((d) => d.department === department)
    const people = dept ? dept.people : m.makers
    cards = people.map((mk) => (
      <Card key={mk.person.id}>
        <PersonCard person={mk.person} line={jobsText(t, mk.jobs)} accent={!dept} />
      </Card>
    ))
    more = t('credits.moreCrewAll', { count: m.crewCount })
  }

  return (
    <section className="flex flex-col gap-4 rounded-2xl border border-line bg-surface p-6" aria-labelledby={`${uid}-title`}>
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
            <Pill pressed={department === KEY} onClick={() => setDepartment(KEY)}>
              {t('credits.key')}
            </Pill>
            {departments.map((d) => (
              <Pill key={d.department} pressed={department === d.department} onClick={() => setDepartment(d.department)}>
                {departmentName(t, d.department)} <span className="font-medium opacity-80">{d.people.length}</span>
              </Pill>
            ))}
          </div>
        )}
        {tab !== 'main' && credits.isError && (
          <div className="flex flex-wrap items-center gap-3 text-sm">
            <span role="alert" className="text-status-drop">
              {movieErrorMessage(t, credits.error)}
            </span>
            <button type="button" onClick={() => void credits.refetch()} className="font-bold text-accent-text hover:underline">
              {t('movie.retry')}
            </button>
          </div>
        )}
        {/* Focusable, so the keyboard can scroll the row (the arrow keys scroll it; the cards inside are links to the people). */}
        <ul aria-label={current.name} tabIndex={0} className="flex gap-4 overflow-x-auto pb-3">
          {cards}
          {more && (
            <li className="w-33 shrink-0">
              <Link
                to={creditsPath(m)}
                className="grid aspect-2/3 place-items-center rounded-xl border border-dashed border-line p-3 text-center text-sm font-bold text-accent-text hover:underline"
              >
                {t('credits.moreArrow', { text: more })}
              </Link>
            </li>
          )}
        </ul>
      </div>
      <Link to={creditsPath(m)} className="self-start text-sm font-bold text-accent-text hover:underline">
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
