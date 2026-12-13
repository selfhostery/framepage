import { expect, test, type Page } from '@playwright/test'
import { movieId, moviePath, personPath, type AccountKey } from './env'
import { gotoMovie, signInAs } from './fixtures'

// A person's page, /people/:id. The fake TMDB's people are written in
// internal/tmdb/tmdbfake (credits.go and people.go): Christopher Nolan directs, writes and
// produces (one of his movies, Following, is credited with two writing jobs; one has no
// release date), Michael Caine acts in five movies (two characters in one) and has no Russian
// biography, Jóhann Jóhannsson has a deathday. Only Interstellar and Inception are movies the
// fake has a page for; the others are listed in a filmography but can't be opened. Every
// test has an account of its own: statuses and the language belong to the account.

const INTERSTELLAR = 157336
const INCEPTION = 27205
const NOLAN = 525
const CAINE = 3895
const JOHANNSSON = 1129

async function start(page: Page, key: AccountKey, locale: 'en' | 'ru' = 'en') {
  await signInAs(page, key)
  expect((await page.request.patch('/api/me', { data: { locale } })).status()).toBe(200)
}

/** The age in whole years on the day the test runs, worked out the plain way. */
function ageOn(birthday: string, until = new Date()): number {
  const [y, m, d] = birthday.split('-').map(Number) as [number, number, number]
  return until.getFullYear() - y - (until.getMonth() + 1 < m || (until.getMonth() + 1 === m && until.getDate() < d) ? 1 : 0)
}

const group = (page: Page, name: string) => page.getByRole('region', { name, exact: true })

test('a cast card opens the person: facts, biography, links and the filmography by job', async ({ page }) => {
  await start(page, 'personFromCast')
  await gotoMovie(page, INTERSTELLAR)
  await page.getByRole('region', { name: 'Cast & crew' }).getByRole('link', { name: /Michael Caine/ }).click()
  await expect(page).toHaveURL(personPath(CAINE))

  await expect(page.getByRole('heading', { level: 1 })).toHaveText('Michael Caine')
  await expect(page.getByText('Acting', { exact: true })).toBeVisible()
  const facts = page.getByRole('term')
  await expect(facts).toHaveText(['Born', 'Place of birth'])
  await expect(page.getByRole('definition').first()).toHaveText(`March 14, 1933 (${ageOn('1933-03-14')} years old)`)
  await expect(page.getByRole('definition').nth(1)).toHaveText('London, England, UK')
  await expect(page.getByText('Michael Caine is a made-up biography for the tests.')).toBeVisible()
  // The big photo comes from our image cache.
  await expect(page.locator('main img').first()).toHaveAttribute('src', '/api/images/h632/caine.jpg')
  await expect(page.getByRole('link', { name: /^TMDB/ })).toHaveAttribute('href', 'https://www.themoviedb.org/person/3895')
  await expect(page.getByRole('link', { name: /^IMDb/ })).toHaveAttribute('href', 'https://www.imdb.com/name/nm0000323/')

  // Acting only: one group, newest first, the character under the title.
  await expect(page.getByRole('heading', { level: 2 })).toHaveText(['Actor 5'])
  const rows = group(page, 'Actor').getByRole('listitem')
  const films: [string, string, string][] = [
    ['2014', 'Interstellar', 'Professor Brand'],
    ['2010', 'Inception', 'Miles'],
    ['2008', 'The Dark Knight', 'Alfred Pennyworth'],
    ['2006', 'The Prestige', 'Cutter / Narrator'],
    ['2005', 'Batman Begins', 'Alfred'],
  ]
  await expect(rows).toHaveCount(films.length)
  for (const [i, [year, title, character]] of films.entries()) {
    await expect(rows.nth(i)).toContainText(year)
    await expect(rows.nth(i)).toContainText(title)
    await expect(rows.nth(i)).toContainText(character)
  }
  await expect(rows.first().getByRole('link')).toHaveAttribute('href', moviePath(INTERSTELLAR))
  // Not in the library: no status.
  await expect(rows.first()).not.toContainText('Watched')
  await expect(page.getByText('In your library')).toHaveCount(0)
})

test('the makers card: all of the person’s jobs in groups, newest first, no date last', async ({ page }) => {
  await start(page, 'personFromMakers')
  await gotoMovie(page, INTERSTELLAR)
  await page.getByRole('region', { name: 'Cast & crew' }).getByRole('link', { name: /Christopher Nolan/ }).click()
  await expect(page).toHaveURL(personPath(NOLAN))
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('Christopher Nolan')
  await expect(page.getByText('Directing', { exact: true })).toBeVisible()

  // Director, then screenplay (with writer), then producer, then the other jobs.
  await expect(page.getByRole('heading', { level: 2 })).toHaveText(['Director 6', 'Screenplay 5', 'Producer 4', 'Executive producer 1'])
  const directed = group(page, 'Director').getByRole('listitem')
  await expect(directed.locator('a')).toHaveText([
    /2023\s*Oppenheimer/,
    /2014\s*Interstellar/,
    /2010\s*Inception/,
    /2008\s*The Dark Knight/,
    /1998\s*Following/,
    /—\s*Untitled Christopher Nolan Project/,
  ])
  // A movie with two writing jobs is listed once, with both.
  const writing = group(page, 'Screenplay').getByRole('listitem')
  await expect(writing).toHaveCount(5)
  await expect(writing.filter({ hasText: 'Following' })).toContainText('Screenplay, writer')
  await expect(writing.filter({ hasText: 'Interstellar' })).toContainText('Screenplay')
  await expect(group(page, 'Producer').getByRole('listitem').filter({ hasText: 'Oppenheimer' })).toContainText('Producer')
  await expect(group(page, 'Executive producer').getByRole('listitem')).toContainText('Following')
})

test('the full list links its rows to the people', async ({ page }) => {
  await start(page, 'personFromList')
  await gotoMovie(page, INTERSTELLAR)
  await page.goto(`${moviePath(INTERSTELLAR)}/credits`)
  const row = page.getByRole('region', { name: /^Crew/ }).getByRole('listitem').filter({ hasText: 'Hans Zimmer' })
  await expect(row.getByRole('link')).toHaveAttribute('href', personPath(947))
  await row.getByRole('link').click()
  await expect(page).toHaveURL(personPath(947))
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('Hans Zimmer')
  // No facts TMDB doesn't have: no rows for them.
  await expect(page.getByRole('term')).toHaveCount(0)
  // Back goes to the list it came from.
  await page.goBack()
  await expect(page.getByRole('heading', { level: 1, name: 'Cast and crew' })).toBeVisible()
})

test('the status of a movie in the library is shown, and how many of the person’s movies are', async ({ page }) => {
  await start(page, 'personChips')
  for (const [tmdbId, status] of [
    [INTERSTELLAR, 'completed'],
    [INCEPTION, 'planning'],
  ] as const) {
    const res = await page.request.post('/api/library?lang=en', { data: { id: movieId(tmdbId), status } })
    expect([200, 201]).toContain(res.status())
  }
  await page.goto(personPath(NOLAN))
  const directed = group(page, 'Director').getByRole('listitem')
  await expect(directed.filter({ hasText: 'Interstellar' })).toContainText('Watched')
  await expect(directed.filter({ hasText: 'Inception' })).toContainText('Plan to watch')
  await expect(directed.filter({ hasText: 'Oppenheimer' })).not.toContainText(/Watched|Plan to watch/)
  await expect(page.getByRole('definition').filter({ hasText: '2 movies and series · 1 watched' })).toBeVisible()
  // The status shows in every group the movie is in.
  await expect(group(page, 'Producer').getByRole('listitem').filter({ hasText: 'Interstellar' })).toContainText('Watched')

  // A change on the movie page shows up here when coming back.
  await page.getByRole('link', { name: /Inception/ }).first().click()
  await expect(page.getByRole('heading', { level: 1, name: 'Inception' })).toBeVisible()
  const removed = await page.request.delete(`/api/library/${movieId(INCEPTION)}`, { headers: { 'Content-Type': 'application/json' } })
  expect(removed.status()).toBe(200)
  await page.goBack()
  await expect(page.getByRole('definition').filter({ hasText: '1 movie or series · 1 watched' })).toBeVisible()
})

test('a movie of the filmography opens (the first open imports it if the catalog lacks it)', async ({ page }) => {
  await start(page, 'personNotInCatalog')
  // The person is opened before any movie of theirs: the filmography links to movies by id, in the catalog or not.
  await page.goto(personPath(NOLAN))
  await group(page, 'Director').getByRole('link', { name: /Inception/ }).click()
  await expect(page).toHaveURL(moviePath(INCEPTION))
  await expect(page.getByRole('heading', { level: 1, name: 'Inception' })).toBeVisible()
  // The movie page shows its people as links again.
  await page.getByRole('region', { name: 'Cast & crew' }).getByRole('link', { name: /Christopher Nolan/ }).click()
  await expect(page).toHaveURL(personPath(NOLAN))
})

test('Russian: names, jobs, facts and the biography', async ({ page }) => {
  await start(page, 'personRussian', 'ru')
  await page.goto(personPath(NOLAN))
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('Кристофер Нолан')
  await expect(page.getByText('Christopher Nolan · Режиссура')).toBeVisible()
  await expect(page.getByRole('term')).toHaveText(['Родился', 'Место рождения'])
  const age = ageOn('1970-07-30')
  await expect(page.getByRole('definition').first()).toHaveText(new RegExp(`^30 июля 1970 г\\. \\(${age} (год|года|лет)\\)$`))
  await expect(page.getByText('Кристофер Нолан — вымышленная биография для тестов.')).toBeVisible()
  await expect(page.getByRole('heading', { level: 2 })).toHaveText(['Режиссёр 6', 'Сценарий 5', 'Продюсер 4', 'Исполнительный продюсер 1'])
  await expect(group(page, 'Режиссёр').getByRole('listitem').first()).toContainText('Оппенгеймер')
  await expect(page.getByRole('link', { name: /^TMDB/ })).toHaveAttribute('href', 'https://www.themoviedb.org/person/525?language=ru-RU')

  // No Russian biography on TMDB: the English one.
  await page.goto(personPath(CAINE))
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('Майкл Кейн')
  await expect(page.getByText('Michael Caine is a made-up biography for the tests.')).toBeVisible()
  await expect(page.getByRole('heading', { level: 2 })).toHaveText(['Актёр 5'])
  await expect(group(page, 'Актёр').getByRole('listitem').nth(3)).toContainText('Катер / Рассказчик')
})

test('someone who died: both dates and the age at death', async ({ page }) => {
  await start(page, 'personDied')
  await page.goto(personPath(JOHANNSSON))
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('Jóhann Jóhannsson')
  await expect(page.getByRole('term')).toHaveText(['Born', 'Died', 'Place of birth'])
  await expect(page.getByRole('definition')).toHaveText(['September 19, 1969', 'February 9, 2018 (aged 48)', 'Reykjavik, Iceland'])
  await expect(page.getByText('years old')).toHaveCount(0)
})

test('loading, an unknown person and TMDB trouble', async ({ page }) => {
  await start(page, 'personErrors')
  // The first open waits for the import: a status line, then the page.
  let release = () => {}
  const gate = new Promise<void>((resolve) => (release = resolve))
  await page.route('**/api/people/*', async (route) => {
    await gate
    await route.continue()
  })
  await page.goto(personPath(NOLAN))
  await expect(page.getByRole('status')).toHaveText('Loading the person…')
  release()
  await expect(page.getByRole('heading', { level: 1, name: 'Christopher Nolan' })).toBeVisible()
  await page.unroute('**/api/people/*')

  // Not a person: a movie's id and something that is no id at all.
  await page.goto(`/people/${movieId(999999999)}`)
  await expect(page.getByRole('alert')).toHaveText('There is no such person.')
  await page.goto('/people/nonsense')
  await expect(page.getByRole('alert')).toHaveText('There is no such person.')

  // TMDB can't be reached on a first open: a calm message and Retry.
  let down = true
  await page.route('**/api/people/*', (route) =>
    down
      ? route.fulfill({ status: 502, json: { error: { code: 'tmdb_unavailable', message: 'TMDB is not reachable right now' } } })
      : route.continue(),
  )
  await page.goto(personPath(CAINE))
  await expect(page.getByRole('alert')).toHaveText(/^The person can’t be loaded right now/)
  down = false
  await page.getByRole('button', { name: 'Retry' }).click()
  await expect(page.getByRole('heading', { level: 1, name: 'Michael Caine' })).toBeVisible()
})

test('a long biography is cut, with a button for the rest', async ({ page }) => {
  await start(page, 'personBio')
  const long = 'A very long made-up sentence about a person. '.repeat(30).trim()
  await page.route('**/api/people/*', async (route) => {
    const res = await route.fetch()
    const p = (await res.json()) as Record<string, unknown>
    await route.fulfill({ response: res, json: { ...p, biography: long } })
  })
  await page.goto(personPath(NOLAN))
  const bio = page.getByText(/^A very long made-up sentence/)
  await expect(bio).toBeVisible()
  const cut = await bio.evaluate((el) => el.scrollHeight > el.clientHeight)
  expect(cut).toBe(true)
  const button = page.getByRole('button', { name: 'Show all' })
  await expect(button).toHaveAttribute('aria-expanded', 'false')
  await button.click()
  await expect(page.getByRole('button', { name: 'Show less' })).toHaveAttribute('aria-expanded', 'true')
  expect(await bio.evaluate((el) => el.scrollHeight > el.clientHeight)).toBe(false)
  // The page doesn't scroll sideways on a phone.
  await page.setViewportSize({ width: 390, height: 844 })
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(true)
})
