import type { useTranslation } from 'react-i18next'
import { midSentence } from '../i18n'
import type { MessageKey } from '../i18n/en'

type TFunction = ReturnType<typeof useTranslation>['t']

// TMDB names jobs and departments in English; the common ones are translated here,
// all in one place. Anything not listed shows as TMDB names it.
// Job texts are in sentence case ("Executive producer"), so a list of jobs can be
// written "Director, screenplay, producer".

const JOBS = {
  Actor: 'job.actor',
  Director: 'job.director',
  Screenplay: 'job.screenplay',
  Writer: 'job.writer',
  Story: 'job.story',
  Novel: 'job.novel',
  Producer: 'job.producer',
  'Executive Producer': 'job.executiveProducer',
  'Original Music Composer': 'job.composer',
  'Director of Photography': 'job.cinematographer',
  Editor: 'job.editor',
  Casting: 'job.casting',
  'Production Design': 'job.productionDesign',
  'Costume Design': 'job.costumeDesign',
  'Sound Designer': 'job.soundDesigner',
  'Visual Effects Supervisor': 'job.vfxSupervisor',
  'Co-Producer': 'job.coProducer',
  'Associate Producer': 'job.associateProducer',
  'Art Direction': 'job.artDirection',
  'Set Decoration': 'job.setDecoration',
  'Makeup Artist': 'job.makeupArtist',
} as const satisfies Record<string, MessageKey>

const DEPARTMENTS = {
  Acting: 'department.acting',
  Directing: 'department.directing',
  Writing: 'department.writing',
  Production: 'department.production',
  Sound: 'department.sound',
  Camera: 'department.camera',
  Editing: 'department.editing',
  Art: 'department.art',
  'Costume & Make-Up': 'department.costume',
  'Visual Effects': 'department.vfx',
  Lighting: 'department.lighting',
  Crew: 'department.crew',
} as const satisfies Record<string, MessageKey>

const known = <T extends object>(table: T, name: string): name is Extract<keyof T, string> => Object.hasOwn(table, name)

export function departmentName(t: TFunction, department: string): string {
  return known(DEPARTMENTS, department) ? t(DEPARTMENTS[department]) : department
}

/**
 * The department a person is known for, as a person's page and the catalog's
 * list show it. An author known only from books has "Writing" too (the
 * department of a book's credit): it reads "Author", not "Screenplay". A
 * screenwriter of movies, an author too or not, keeps "Writing". Known only
 * from manga, "Writing" reads "Mangaka".
 */
export function knownForName(t: TFunction, knownFor: string, onlyBooks: boolean, onlyManga = false): string {
  if (onlyManga && knownFor === 'Writing') return t('department.mangaka')
  return onlyBooks && knownFor === 'Writing' ? t('department.author') : departmentName(t, knownFor)
}

const ROLES = {
  Acting: 'search.roleActor',
  Directing: 'search.roleDirector',
  Writing: 'search.roleWriter',
  Production: 'search.roleProducer',
} as const satisfies Record<string, MessageKey>

/**
 * What a person is, as a search row says it: "Actor", "Director", "Writer", "Author" (known only from books), "Mangaka" (only
 * from manga), else the department they are known for.
 */
export function personRoleName(t: TFunction, knownFor: string, onlyBooks: boolean, onlyManga = false): string {
  if (onlyManga && knownFor === 'Writing') return t('department.mangaka')
  if (onlyBooks && knownFor === 'Writing') return t('department.author')
  return known(ROLES, knownFor) ? t(ROLES[knownFor]) : departmentName(t, knownFor)
}

const MANGA_ROLES = {
  Story: 'manga.job.story',
  Art: 'manga.job.art',
  'Story & Art': 'manga.job.storyArt',
} as const satisfies Record<string, MessageKey>

/** A maker's job on a manga in words: Story, Art or Story & Art; another AniList role stays as it is. */
export function mangaRoleName(t: TFunction, role: string): string {
  return known(MANGA_ROLES, role) ? t(MANGA_ROLES[role]) : role
}

const upperFirst = (s: string) => s.charAt(0).toLocaleUpperCase() + s.slice(1)

/**
 * A person's jobs as one line: "Director, screenplay, producer". Translated names that
 * come out the same (Screenplay and Writer in Russian) are written once; the first
 * letter of the line is a capital, a translated name after it starts with a small letter
 * (in German it keeps its capital: "Regie, Drehbuch").
 */
export function jobsText(t: TFunction, jobs: string[]): string {
  const seen = new Set<string>()
  const parts: string[] = []
  for (const job of jobs) {
    const text = known(JOBS, job) ? t(JOBS[job]) : job
    if (seen.has(text)) continue
    seen.add(text)
    parts.push(parts.length > 0 && known(JOBS, job) ? midSentence(text) : text)
  }
  if (parts.length > 0) parts[0] = upperFirst(parts[0] ?? '')
  return parts.join(', ')
}

/**
 * An actor's line under their name: the character, and for a series how many episodes they are in ("Mark Scout · 19 episodes");
 * an episode's guest star says so ("Ricken · Guest star").
 */
export function castLine(t: TFunction, c: { character: string | null; episodes?: number | null; guest?: boolean }): string | null {
  return [c.character, c.episodes ? t('series.episodesCount', { count: c.episodes }) : null, c.guest ? t('episode.guestStar') : null].filter(Boolean).join(' · ') || null
}
