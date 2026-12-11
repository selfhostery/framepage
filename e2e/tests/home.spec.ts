import { expect, test, type Page } from '@playwright/test'
import { moviePath, movieId, seriesPath, type AccountKey } from './env'
import { signInAs } from './fixtures'

// Home (/): Continue watching — the movies and series with the status
// Watching, a series with its next episode and a tick for it — the first
// steps for a new user, and the note for a list with nothing in progress.
// My movies itself lives at /movies; old links to / with its filters go there.
// Each test signs in as an account of its own: lists are per account.

const INCEPTION = 27205
const INTERSTELLAR = 157336
const ARRIVAL = 329865
const SEVERANCE = 95396
const TITAN = 1429 // one episode, ended

const JSON_HEADERS = { 'Content-Type': 'application/json' }

/** Signs in as the account and empties its library, so a rerun on the same stand starts the same. */
async function freshAccount(page: Page, key: AccountKey) {
  await signInAs(page, key)
  expect((await page.request.patch('/api/me', { data: { locale: 'en' } })).status()).toBe(200)
  for (const type of ['movie', 'series']) {
    const res = await page.request.get(`/api/library?type=${type}`)
    const { items } = (await res.json()) as { items: { id: string }[] }
    for (const it of items) expect((await page.request.delete(`/api/library/${it.id}`, { headers: JSON_HEADERS })).status()).toBe(200)
  }
}

async function add(page: Page, id: string, status: string) {
  const res = await page.request.post('/api/library?lang=en', { data: { id, status }, headers: JSON_HEADERS })
  expect(res.status(), await res.text()).toBe(201)
}

/** Adds a series as Watching with no episode ticked (ticks outlive a removal from the library). */
async function addSeries(page: Page, tmdbId: number) {
  await add(page, seriesId(tmdbId), 'watching')
  const untick = await page.request.delete(`/api/series/${seriesId(tmdbId)}/seasons/1/watched`, { headers: JSON_HEADERS })
  expect(untick.status(), await untick.text()).toBe(200)
}

const seriesId = (tmdbId: number) => seriesPath(tmdbId).replace('/series/', '')
const watching = (page: Page) => page.getByRole('region', { name: 'Continue watching' })
const toast = (page: Page) => page.getByRole('status').filter({ hasText: 'watched' })
const offer = (page: Page) => page.getByRole('status').filter({ hasText: 'All episodes watched. Mark Attack on Titan as Watched?' })

test('a new user is welcomed with the first steps: find a title, connect Plex', async ({ page }) => {
  await freshAccount(page, 'homeWelcome')
  await page.goto('/')
  await expect(page.getByRole('heading', { level: 1, name: 'Home' })).toBeAttached()
  const welcome = page.getByRole('region', { name: 'Welcome to Framepage' })
  await expect(welcome).toBeVisible()
  await expect(welcome.getByRole('heading', { level: 3 })).toHaveText(['Find a movie or a series', 'Connect Plex'])
  await expect(watching(page)).toHaveCount(0)

  // The first step puts the keyboard in the search.
  await welcome.getByRole('button', { name: 'Search' }).click()
  await expect(page.getByRole('combobox', { name: 'Search movies' })).toBeFocused()

  // The second opens Settings → Media servers.
  await welcome.getByRole('link', { name: 'Media servers' }).click()
  await expect(page).toHaveURL(/\/settings\/media$/)
  await expect(page.getByRole('region', { name: 'Media servers' })).toBeVisible()

  // In Russian too.
  expect((await page.request.patch('/api/me', { data: { locale: 'ru' } })).status()).toBe(200)
  await page.goto('/')
  await expect(page.getByRole('heading', { level: 1, name: 'Главная' })).toBeAttached()
  await expect(page.getByRole('region', { name: 'Добро пожаловать во Framepage' }).getByRole('link', { name: 'Медиасерверы' })).toBeVisible()

  // With Plex connected, the welcome has only the first step.
  expect((await page.request.patch('/api/me', { data: { locale: 'en' } })).status()).toBe(200)
  await page.route('**/api/me/media', (route) =>
    route.fulfill({
      json: { accounts: [{ id: 1, kind: 'plex', name: 'Example', linkedAt: '2026-12-01T10:00:00Z', checkedAt: '2026-12-01T10:00:00Z', syncedAt: '2026-12-01T10:05:00Z' }], syncing: false, unmatched: 0 },
    }),
  )
  await page.goto('/')
  const linked = page.getByRole('region', { name: 'Welcome to Framepage' })
  await expect(linked.getByRole('heading', { level: 3 })).toHaveText(['Find a movie or a series'])
  await expect(linked.getByRole('link', { name: 'Media servers' })).toHaveCount(0)
})

test('a list with nothing being watched: a short note with the way to My movies and My series', async ({ page }) => {
  await freshAccount(page, 'homeNothing')
  await add(page, movieId(ARRIVAL), 'planning')
  await page.goto('/')
  await expect(watching(page)).toContainText('Nothing in progress.')
  await expect(page.getByRole('region', { name: 'Welcome to Framepage' })).toHaveCount(0)

  await watching(page).getByRole('link', { name: 'My movies' }).click()
  await expect(page).toHaveURL(/\/movies$/)
  await expect(page.getByRole('heading', { level: 1, name: 'My movies' })).toBeVisible()
  await page.goBack()
  await watching(page).getByRole('link', { name: 'My series' }).click()
  await expect(page).toHaveURL(/\/series$/)
})

test('continue watching: the movies and series being watched, the next episode ticked from Home and taken back', async ({ page }) => {
  await freshAccount(page, 'homeWatching')
  await add(page, movieId(INCEPTION), 'watching')
  await add(page, movieId(ARRIVAL), 'completed')
  await addSeries(page, SEVERANCE)
  await page.goto('/')

  // Only what is being watched; without Plex, a movie has no progress.
  const movies = watching(page).getByRole('list', { name: 'Movies' }).getByRole('listitem')
  await expect(movies).toHaveCount(1)
  await expect(movies.first()).toContainText('Inception')
  await expect(movies.first().getByRole('progressbar')).toHaveCount(0)

  // A series says which episode comes next, with its name.
  const card = watching(page).getByRole('list', { name: 'TV Series' }).getByRole('listitem').filter({ hasText: 'Severance' })
  await expect(card).toContainText('Next: S1 E1 · 5 left')
  await expect(card).toContainText('Good News About Hell')

  // Ticked from Home, it moves on to the next one...
  await card.getByRole('button', { name: 'Mark S1 E1 watched' }).click()
  await expect(toast(page)).toContainText('S1 E1 watched')
  await expect(card).toContainText('Next: S1 E2 · 4 left')
  await expect(card).toContainText('Half Loop')
  // ...and Undo takes it back.
  await toast(page).getByRole('button', { name: 'Undo' }).click()
  await expect(card).toContainText('Next: S1 E1 · 5 left')
  const series = (await (await page.request.get(`${seriesPath(SEVERANCE).replace('/series/', '/api/series/')}?lang=en`)).json()) as { progress: { watched: number } }
  expect(series.progress.watched).toBe(0)

  // The last action first: a movie started later comes before Inception, until Inception is rated.
  await add(page, movieId(INTERSTELLAR), 'watching')
  await page.reload()
  await expect(movies).toHaveText([/Interstellar/, /Inception/])
  const rated = await page.request.patch(`/api/library/${movieId(INCEPTION)}`, { data: { rating: 8 }, headers: JSON_HEADERS })
  expect(rated.status()).toBe(200)
  await page.reload()
  await expect(movies).toHaveText([/Inception/, /Interstellar/])

  // A card opens its title.
  await movies.first().getByRole('link', { name: /Inception/ }).click()
  await expect(page).toHaveURL(new RegExp(`${moviePath(INCEPTION)}$`))
})

test('an Undo the server refuses says so and can be tried again', async ({ page }) => {
  await freshAccount(page, 'homeUndoFails')
  await addSeries(page, SEVERANCE)
  await page.goto('/')
  const card = watching(page).getByRole('list', { name: 'TV Series' }).getByRole('listitem').filter({ hasText: 'Severance' })
  await card.getByRole('button', { name: 'Mark S1 E1 watched' }).click()
  await expect(card).toContainText('Next: S1 E2 · 4 left')

  // The first unmark fails, the second goes through.
  let refused = false
  await page.route('**/api/series/*/seasons/1/episodes/1/watched', (route) => {
    if (route.request().method() !== 'DELETE' || refused) return route.fallback()
    refused = true
    return route.fulfill({ status: 500, json: { error: { code: 'internal', message: 'internal error' } } })
  })
  await toast(page).getByRole('button', { name: 'Undo' }).click()
  const failed = page.getByRole('status').filter({ hasText: 'S1 E1 is still marked watched.' })
  await expect(failed).toBeVisible()
  await expect(card).toContainText('Next: S1 E2 · 4 left')
  await failed.getByRole('button', { name: 'Undo' }).click()
  await expect(card).toContainText('Next: S1 E1 · 5 left')
})

test('from the keyboard: ticking and Undo keep the keyboard on the card, or on the section when the card leaves', async ({ page }) => {
  await freshAccount(page, 'homeKeyboard')
  await addSeries(page, SEVERANCE)
  await addSeries(page, TITAN)
  await page.goto('/')
  const cards = watching(page).getByRole('list', { name: 'TV Series' }).getByRole('listitem')
  const severance = cards.filter({ hasText: 'Severance' })

  // Enter on the tick: the keyboard is on the next episode's button.
  await severance.getByRole('button', { name: 'Mark S1 E1 watched' }).focus()
  await page.keyboard.press('Enter')
  await expect(severance.getByRole('button', { name: 'Mark S1 E2 watched' })).toBeFocused()
  // Undo from the keyboard: back on the card's button, not lost.
  await toast(page).getByRole('button', { name: 'Undo' }).focus()
  await page.keyboard.press('Enter')
  await expect(severance.getByRole('button', { name: 'Mark S1 E1 watched' })).toBeFocused()

  // The last episode of an ended series: the status is offered; accepted, the series is finished and leaves Home, and the keyboard goes to the section.
  await cards.filter({ hasText: 'Attack on Titan' }).getByRole('button', { name: /^Mark S1 E\d+ watched$/ }).focus()
  await page.keyboard.press('Enter')
  await offer(page).getByRole('button', { name: 'Mark watched' }).focus()
  await page.keyboard.press('Enter')
  await expect(cards.filter({ hasText: 'Attack on Titan' })).toHaveCount(0)
  await expect(watching(page).getByRole('heading', { level: 2, name: 'Continue watching' })).toBeFocused()
})

test('from the keyboard: finishing the only series being watched leaves the keyboard on the note that nothing is', async ({ page }) => {
  await freshAccount(page, 'homeKeyboardLast')
  await addSeries(page, TITAN)
  await page.goto('/')
  await watching(page).getByRole('button', { name: /^Mark S1 E\d+ watched$/ }).focus()
  await page.keyboard.press('Enter')
  await offer(page).getByRole('button', { name: 'Mark watched' }).focus()
  await page.keyboard.press('Enter')
  await expect(watching(page)).toContainText('Nothing in progress.')
  await expect(watching(page).getByRole('heading', { level: 2, name: 'Continue watching' })).toBeFocused()
})

test('old My movies links open /movies with the same filters', async ({ page }) => {
  await freshAccount(page, 'homeOldLinks')
  await add(page, movieId(ARRIVAL), 'completed')
  await add(page, movieId(INCEPTION), 'planning')

  await page.goto('/?status=completed&sort=title')
  await expect(page).toHaveURL(/\/movies\?status=completed&sort=title$/)
  await expect(page.getByRole('heading', { level: 1, name: 'My movies' })).toBeVisible()
  await expect(page.getByRole('group', { name: 'Filter by status' }).getByRole('button', { name: /^Watched/ })).toHaveAttribute('aria-pressed', 'true')
  await expect(page.getByRole('list', { name: 'My movies' }).getByRole('listitem')).toHaveText([/Arrival/])

  // An older link still: categories were called kinds (?kind=).
  await page.goto('/?kind=animation&server=no')
  await expect(page).toHaveURL(/\/movies\?category=animation&server=no$/)
  await expect(page.getByRole('heading', { level: 1, name: 'My movies' })).toBeVisible()

  // Back does not return to the old link: the redirect replaced it.
  await page.goto('/movies?sort=year')
  await expect(page.getByRole('heading', { level: 1, name: 'My movies' })).toBeVisible()
  await page.goto('/?status=planning')
  await expect(page).toHaveURL(/\/movies\?status=planning$/)
  await page.goBack()
  await expect(page).toHaveURL(/\/movies\?sort=year$/)
})

test('navigation: Home comes first in the sidebar and the rail, and Movies opens My movies', async ({ page }) => {
  await freshAccount(page, 'homeNav')
  await page.setViewportSize({ width: 1280, height: 800 })
  await page.goto('/movies')
  const nav = page.getByRole('navigation', { name: 'Main navigation' })
  await expect(nav.getByRole('link').first()).toHaveText('Home')
  await expect(nav.getByRole('link', { name: 'Movies', exact: true })).toHaveAttribute('aria-current', 'page')
  await expect(nav.getByRole('link', { name: 'Home' })).not.toHaveAttribute('aria-current', 'page')

  await nav.getByRole('link', { name: 'Home' }).click()
  await expect(page).toHaveURL(/\/$/)
  await expect(nav.getByRole('link', { name: 'Home' })).toHaveAttribute('aria-current', 'page')
  await expect(nav.getByRole('link', { name: 'Movies', exact: true })).not.toHaveAttribute('aria-current', 'page')
  await nav.getByRole('link', { name: 'Movies', exact: true }).click()
  await expect(page).toHaveURL(/\/movies$/)

  // The rail (600–1023 px): Home first as well.
  await page.setViewportSize({ width: 800, height: 900 })
  await page.goto('/')
  const rail = page.getByRole('navigation', { name: 'Main navigation' })
  await expect(rail.getByRole('link').first()).toHaveAccessibleName('Home')
  await expect(rail.getByRole('link', { name: 'Home' })).toHaveAttribute('aria-current', 'page')
})

test('on a phone: Home first in the bottom bar, the cards fit, and the next episode is ticked from there', async ({ page }) => {
  await freshAccount(page, 'homePhone')
  await addSeries(page, SEVERANCE)
  await add(page, movieId(INCEPTION), 'watching')
  await page.setViewportSize({ width: 390, height: 844 })
  await page.goto('/')

  const bar = page.getByRole('navigation', { name: 'Quick navigation' })
  await expect(bar.getByRole('link')).toHaveText(['Home', 'Movies', 'Series'])
  await expect(bar.getByRole('link', { name: 'Home' })).toHaveAttribute('aria-current', 'page')

  const card = watching(page).getByRole('list', { name: 'TV Series' }).getByRole('listitem').filter({ hasText: 'Severance' })
  await expect(card).toContainText('Next: S1 E1 · 5 left')
  await expect(watching(page).getByRole('list', { name: 'Movies' }).getByRole('listitem')).toHaveCount(1)
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(true)

  await card.getByRole('button', { name: 'Mark S1 E1 watched' }).click()
  await expect(toast(page)).toContainText('S1 E1 watched')
  await expect(card).toContainText('Next: S1 E2 · 4 left')

  await bar.getByRole('link', { name: 'Movies' }).click()
  await expect(page).toHaveURL(/\/movies$/)
  await expect(bar.getByRole('link', { name: 'Movies' })).toHaveAttribute('aria-current', 'page')
})

test('the last episode of a finished series offers Watched on Home: ignored it stays Watching, Undo takes the tick back, Mark watched sets it', async ({ page }) => {
  await freshAccount(page, 'homeOffer')
  await addSeries(page, TITAN)
  await page.goto('/')
  const card = watching(page).getByRole('list', { name: 'TV Series' }).getByRole('listitem').filter({ hasText: 'Attack on Titan' })
  const status = async () => ((await (await page.request.get(`/api/series/${seriesId(TITAN)}?lang=en`)).json()) as { entry: { status: string } }).entry.status

  // The status doesn't change by itself: the card stays, and the toast asks.
  await card.getByRole('button', { name: 'Mark S1 E1 watched' }).click()
  await expect(offer(page)).toBeVisible()
  await expect(card).toContainText('You’re up to date')
  expect(await status()).toBe('watching')
  // Not pressed: after a reload it is still Watching.
  await page.reload()
  await expect(card).toBeVisible()
  expect(await status()).toBe('watching')

  // Undo takes back the tick only.
  expect((await page.request.delete(`/api/series/${seriesId(TITAN)}/seasons/1/watched`, { headers: JSON_HEADERS })).status()).toBe(200)
  await page.reload()
  await card.getByRole('button', { name: 'Mark S1 E1 watched' }).click()
  await offer(page).getByRole('button', { name: 'Undo' }).click()
  await expect(card.getByRole('button', { name: 'Mark S1 E1 watched' })).toBeVisible()
  expect(await status()).toBe('watching')

  // Mark watched sets the status, and the series leaves Continue watching.
  await card.getByRole('button', { name: 'Mark S1 E1 watched' }).click()
  await offer(page).getByRole('button', { name: 'Mark watched' }).click()
  await expect(card).toHaveCount(0)
  expect(await status()).toBe('completed')
})
