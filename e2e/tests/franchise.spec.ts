import { expect, test, type Page } from '@playwright/test'
import { FRANCHISE_PATH, movieId, moviePath, type AccountKey } from './env'
import { gotoMovie, signInAs } from './fixtures'

// A movie's franchise: the strip on the movie page and the page /franchises/:id. The fake TMDB
// has one collection, "Stargazers Collection" (internal/tmdb/tmdbfake/franchises.go): Inception,
// Interstellar, Arrival, "Stargazers: Beyond" (a movie nothing but this collection leads to) and
// "Stargazers: Untitled" (no release date, no page of its own). Spirited Away is in no collection.
// Every test has an account of its own: statuses and the language belong to the account.

const INCEPTION = 27205
const INTERSTELLAR = 157336
const SPIRITED_AWAY = 129
const ARRIVAL = 329865
const BEYOND = 9000101

async function start(page: Page, key: AccountKey, locale: 'en' | 'ru' = 'en') {
  await signInAs(page, key)
  expect((await page.request.patch('/api/me', { data: { locale } })).status()).toBe(200)
}

async function addToLibrary(page: Page, tmdbId: number, status: 'planning' | 'completed' | 'dropped') {
  const res = await page.request.post('/api/library?lang=en', { data: { id: movieId(tmdbId), status } })
  expect(res.status(), await res.text()).toBe(201)
}

const strip = (page: Page) => page.getByTestId('franchise-strip')
const noOverflow = (page: Page) => page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)

test('the movie page shows its franchise: name, count, the other movies with titles and years', async ({ page }) => {
  await start(page, 'franchiseStrip')
  await gotoMovie(page, INCEPTION)

  const section = strip(page)
  await expect(section).toBeVisible()
  await expect(section).toContainText('Franchise')
  await expect(section.getByRole('heading', { level: 2, name: 'Stargazers Collection' })).toBeVisible()
  await expect(section).toContainText('5 movies')
  await expect(section).not.toContainText('in your library')
  // The section comes after the cast and crew.
  const credits = await page.getByRole('region', { name: 'Cast & crew' }).boundingBox()
  const box = await section.boundingBox()
  expect(credits && box && box.y > credits.y).toBe(true)

  // The movies in release order, each with its title and year; the current one is marked and is not a link.
  const movies = section.getByRole('list', { name: 'Movies of the franchise' }).getByRole('listitem')
  await expect(movies).toHaveCount(5)
  await expect(movies.nth(0)).toContainText('Inception2010 · this movie')
  await expect(movies.nth(1)).toContainText('Interstellar2014')
  await expect(movies.nth(4)).toContainText('—')
  await expect(section.locator('[data-current="true"]')).toHaveCount(1)
  await expect(section.locator('[data-current="true"]').getByRole('link')).toHaveCount(0)
  await expect(movies.first().locator('img')).toHaveAttribute('src', '/api/images/w92/inception.jpg')

  // Your own library is counted.
  await addToLibrary(page, INCEPTION, 'completed')
  await addToLibrary(page, INTERSTELLAR, 'planning')
  await page.reload()
  await expect(section).toContainText('5 movies · 2 in your library')
  // Each movie in the library shows its status; the others none.
  await expect(movies.nth(0)).toContainText('Watched')
  await expect(movies.nth(1)).toContainText('Plan to watch')
  await expect(movies.nth(2).getByText(/Watched|Plan to watch|Dropped/)).toHaveCount(0)

  // Changing the status on this page shows in the franchise row at once.
  const mine = page.getByRole('region', { name: 'Mine' })
  await mine.getByRole('button', { name: /^Status / }).click()
  await mine.getByRole('listbox', { name: 'Status' }).getByRole('option', { name: /Dropped/ }).click()
  await expect(movies.nth(0)).toContainText('Dropped')

  // Another movie opens its own page; the name and "see all" open the franchise.
  await movies.nth(1).getByRole('link').click()
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('Interstellar')
  await expect(strip(page).locator('[data-current="true"]')).toContainText('Interstellar')
  await strip(page).getByRole('link', { name: 'see all →' }).click()
  await expect(page).toHaveURL(FRANCHISE_PATH)
  await page.goBack()
  await strip(page).getByRole('link', { name: 'Stargazers Collection' }).click()
  await expect(page).toHaveURL(FRANCHISE_PATH)
})

test('a movie of no franchise has no strip', async ({ page }) => {
  await start(page, 'franchiseNone')
  await gotoMovie(page, SPIRITED_AWAY)
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('Spirited Away')
  await expect(page.getByRole('region', { name: 'Cast & crew' })).toBeVisible()
  await expect(strip(page)).toHaveCount(0)
  await expect(page.getByRole('main').getByText('Franchise')).toHaveCount(0)
})

test('the franchise page: the movies in release order with my statuses', async ({ page }) => {
  await start(page, 'franchisePage')
  await gotoMovie(page, INCEPTION) // the franchise is in the catalog once a movie of it is
  await addToLibrary(page, INCEPTION, 'completed')
  await addToLibrary(page, INTERSTELLAR, 'planning')
  await page.goto(FRANCHISE_PATH)

  await expect(page.getByRole('heading', { level: 1 })).toHaveText('Stargazers Collection')
  await expect(page.getByText('Franchise', { exact: true })).toBeVisible()
  await expect(page.getByTestId('franchise-meta')).toHaveText('5 movies · 2010–2019 · in your library 2, watched 1')
  await expect(page.getByText('A made-up series about people who watch the stars.')).toBeVisible()
  await expect(page.locator('main img').first()).toHaveAttribute('src', '/api/images/w1280/stargazers-bg.jpg')

  const rows = page.getByRole('list', { name: 'Movies of the franchise' }).getByRole('listitem')
  await expect(rows).toHaveCount(5)
  const films: [string, string][] = [
    ['Inception (2010)', 'Watched'],
    ['Interstellar (2014)', 'Plan to watch'],
    ['Arrival (2016)', 'Not in your library'],
    ['Stargazers: Beyond (2019)', 'Not in your library'],
    ['Stargazers: Untitled (—)', 'Not in your library'],
  ]
  for (const [i, [title, status]] of films.entries()) {
    await expect(rows.nth(i)).toContainText(title)
    await expect(rows.nth(i)).toContainText(status)
  }
  await expect(rows.first().getByRole('link')).toHaveAttribute('href', moviePath(INCEPTION))
  await expect(rows.nth(3).getByRole('link')).toHaveAttribute('href', moviePath(BEYOND))

  // Changing a status elsewhere shows when the page is opened again.
  // (Arrival, not Beyond: Beyond stays out of the catalog for the import test.)
  await addToLibrary(page, ARRIVAL, 'dropped')
  await page.reload()
  await expect(page.getByTestId('franchise-meta')).toHaveText('5 movies · 2010–2019 · in your library 3, watched 1')
  await expect(rows.nth(2)).toContainText('Dropped')
})

test('a movie of the franchise that the catalog does not have is imported when it is opened', async ({ page }) => {
  await start(page, 'franchisePart')
  await gotoMovie(page, INCEPTION)
  await page.goto(FRANCHISE_PATH)
  const beyond = page.getByRole('link', { name: /Stargazers: Beyond/ })
  await expect(beyond).toBeVisible()
  await beyond.click()
  await expect(page).toHaveURL(moviePath(BEYOND))
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('Stargazers: Beyond')
  // It is a movie of the franchise too: the strip is there, with this movie marked.
  await expect(strip(page)).toContainText('Stargazers Collection')
  await expect(strip(page).locator('[data-current="true"]')).toContainText('2019 · this movie')
})

test('in Russian: the strip and the page', async ({ page }) => {
  await start(page, 'franchiseRussian', 'ru')
  await gotoMovie(page, INCEPTION)
  await addToLibrary(page, INCEPTION, 'completed')
  await page.reload()
  await expect(strip(page)).toContainText('Франшиза')
  await expect(strip(page)).toContainText('Звездочёты: Коллекция')
  await expect(strip(page)).toContainText('5 фильмов · 1 в вашей библиотеке')
  await expect(strip(page).locator('[data-current="true"]')).toContainText('Начало2010 · этот фильм')

  await strip(page).getByRole('link', { name: 'смотреть все →' }).click()
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('Звездочёты: Коллекция')
  await expect(page.getByTestId('franchise-meta')).toHaveText('5 фильмов · 2010–2019 · в вашей библиотеке 1, просмотрено 1')
  const rows = page.getByRole('list', { name: 'Фильмы франшизы' }).getByRole('listitem')
  await expect(rows.first()).toContainText('Начало (2010)')
  await expect(rows.first()).toContainText('Просмотрено')
  await expect(rows.nth(1)).toContainText('Интерстеллар (2014)')
  await expect(rows.nth(1)).toContainText('Нет в вашей библиотеке')
})

test('an unknown franchise says so', async ({ page }) => {
  await start(page, 'franchiseErrors')
  // A well-formed id nobody imported (a movie's id is not a franchise's), and one that is not an id.
  for (const id of [movieId(SPIRITED_AWAY), 'nonsense']) {
    await page.goto(`/franchises/${id}`)
    await expect(page.getByText('There is no such franchise.')).toBeVisible()
  }
})

test('on a 360px screen nothing scrolls sideways', async ({ page }) => {
  await start(page, 'franchiseNarrow')
  await page.setViewportSize({ width: 360, height: 800 })
  await gotoMovie(page, INTERSTELLAR)
  await expect(strip(page)).toBeVisible()
  await expect(strip(page)).toContainText('5 movies')
  expect(await noOverflow(page)).toBe(true)
  await strip(page).getByRole('link', { name: 'see all →' }).click()
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('Stargazers Collection')
  await expect(page.getByRole('list', { name: 'Movies of the franchise' }).getByRole('listitem')).toHaveCount(5)
  expect(await noOverflow(page)).toBe(true)
})
