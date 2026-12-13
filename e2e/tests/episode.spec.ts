import { expect, test, type Page } from '@playwright/test'
import { seriesPath, type AccountKey } from './env'
import { signInAs } from './fixtures'

// An episode's page: opened from its season, the tick, Watched up to here, the episodes around it
// (also past the season's end), its people with the full list, an episode the series doesn't have,
// a series turned off, and a phone. The fake TMDB's Severance is in internal/tmdb/tmdbfake/series.go
// (season 1: three episodes, season 2: two, Specials: one). Every test signs in as an account of its
// own: the ticks are per account.

const SEVERANCE = 95396
const UPCOMING = 63 // its second episode airs in 2099
const episode = (s: number, e: number) => `${seriesPath(SEVERANCE)}/seasons/${s}/episodes/${e}`

async function start(page: Page, key: AccountKey) {
  await signInAs(page, key)
  expect((await page.request.patch('/api/me', { data: { locale: 'en', libraryTypes: ['movie', 'series'] } })).status()).toBe(200)
}

const mine = (page: Page) => page.getByRole('region', { name: 'Mine' })
const around = (page: Page) => page.getByRole('navigation', { name: 'Other episodes' })

test('an episode opens from its season as a page and is ticked there', async ({ page }) => {
  await start(page, 'episodePage')
  await page.goto(`${seriesPath(SEVERANCE)}/seasons/1`)
  await page.getByRole('link', { name: /Good News About Hell/ }).click()
  await expect(page).toHaveURL(episode(1, 1))
  await expect(page.getByRole('heading', { level: 1, name: /Good News About Hell/ })).toBeVisible()
  await expect(page.getByText('S1 · E1', { exact: true })).toBeVisible()
  await expect(page.getByText('57 min', { exact: true })).toBeVisible()
  await expect(page.getByText('TMDB 8.1', { exact: true })).toBeVisible()
  await expect(page.getByText('Helly wakes up.')).toBeVisible()
  await expect(page.getByRole('dialog')).toHaveCount(0)

  await mine(page).getByRole('button', { name: 'Mark S1 E1 watched' }).click()
  const watched = mine(page).getByRole('button', { name: 'Watched: S1 E1' })
  await expect(watched).toHaveAttribute('aria-pressed', 'true')
  await expect(mine(page)).toContainText('Watched on')
  // The season follows; its list keeps its own tick.
  const crumbs = page.getByRole('navigation', { name: 'Breadcrumb' })
  await crumbs.getByRole('link', { name: 'Season 1' }).click()
  await expect(page).toHaveURL(`${seriesPath(SEVERANCE)}/seasons/1`)
  await expect(page.getByRole('button', { name: 'Watched: S1 E1' })).toHaveAttribute('aria-pressed', 'true')
  await page.getByRole('button', { name: 'Watched: S1 E2' }).click()
  await expect(page.getByRole('button', { name: 'Watched: S1 E2' })).toHaveAttribute('aria-pressed', 'true')

  // The row's menu opens the page too; Watched up to here ticks the earlier episodes.
  await page.getByRole('button', { name: 'More for S1 E3' }).click()
  await page.getByRole('menuitem', { name: 'Episode details' }).click()
  await expect(page).toHaveURL(episode(1, 3))
  await mine(page).getByRole('button', { name: 'Watched up to here' }).click()
  await expect(mine(page).getByRole('button', { name: 'Watched: S1 E3' })).toHaveAttribute('aria-pressed', 'true')
  await crumbs.getByRole('link', { name: 'Severance' }).click()
  await expect(page.getByRole('region', { name: 'Mine' })).toContainText('3 of 5 episodes')
})

test('previous and next go through the season and on into the next one; Specials keep to themselves', async ({ page }) => {
  await start(page, 'episodeNav')
  await page.goto(episode(1, 1))
  await expect(page.getByRole('heading', { level: 1, name: /Good News About Hell/ })).toBeVisible()
  await expect(around(page).getByRole('link', { name: /^Previous/ })).toHaveCount(0)
  await around(page).getByRole('link', { name: 'Next: S1 E2 Half Loop' }).click()
  await expect(page).toHaveURL(episode(1, 2))
  await around(page).getByRole('link', { name: 'Next: S1 E3 In Perpetuity' }).click()
  await expect(page.getByText('S1 · E3', { exact: true })).toBeVisible()
  await expect(page.getByText('Season finale', { exact: true })).toBeVisible()
  // Past the season's last episode: season 2's first.
  await around(page).getByRole('link', { name: 'Next: S2 E1 Hello, Ms. Cobel' }).click()
  await expect(page).toHaveURL(episode(2, 1))
  await expect(page.getByRole('navigation', { name: 'Breadcrumb' }).getByRole('link', { name: 'Season 2' })).toBeVisible()
  await around(page).getByRole('link', { name: 'Previous: S1 E3 In Perpetuity' }).click()
  await expect(page).toHaveURL(episode(1, 3))
  // The last episode of the last season has no next one.
  await page.goto(episode(2, 2))
  await expect(page.getByRole('heading', { level: 1, name: /Goodbye, Mrs. Selvig/ })).toBeVisible()
  await expect(around(page).getByRole('link', { name: /^Next/ })).toHaveCount(0)
  // Specials: a single episode, nothing around it.
  await page.goto(episode(0, 1))
  await expect(page.getByRole('heading', { level: 1, name: /Behind the Scenes/ })).toBeVisible()
  await expect(page.getByText('Specials · E1', { exact: true })).toBeVisible()
  await expect(around(page)).toHaveCount(0)
  await expect(mine(page).getByRole('button', { name: 'Watched up to here' })).toHaveCount(0)
})

test('the people of an episode: who made it, its guest stars and the season’s cast, and the full list', async ({ page }) => {
  await start(page, 'episodePeoplePage')
  await page.goto(episode(1, 1))
  await expect(page.getByText('Directed by Ben Stiller')).toBeVisible()
  await expect(page.getByText('Written by Dan Erickson')).toBeVisible()
  const region = page.getByRole('region', { name: 'Cast & crew' })
  const main = region.getByRole('list', { name: 'Main' }).getByRole('listitem')
  // The director first, then the guest star, then the season's regular cast.
  await expect(main.first()).toContainText('Ben Stiller')
  await expect(main.filter({ hasText: 'Michael Chernus' })).toContainText('Ricken · Guest star')
  await expect(main.filter({ hasText: 'Adam Scott' })).toContainText('Mark Scout · 3 episodes')
  await region.getByRole('tab', { name: /^Crew/ }).click()
  await region.getByRole('button', { name: /^Camera/ }).click()
  await expect(region.getByRole('list', { name: 'Crew' }).getByRole('link', { name: /Jessica Lee Gagné/ })).toBeVisible()

  await region.getByRole('link', { name: 'Full cast and crew →' }).click()
  await expect(page).toHaveURL(`${episode(1, 1)}/credits`)
  await expect(page.getByText('Severance · S1 E1', { exact: true })).toBeVisible()
  await expect(page.getByRole('region', { name: /^Cast/ }).getByRole('listitem').filter({ hasText: 'Michael Chernus' })).toContainText('Ricken · Guest star')
  await expect(page.getByRole('region', { name: /^Crew/ })).toContainText('Jessica Lee Gagné')
  await page.getByRole('link', { name: /^←/ }).click()
  await expect(page).toHaveURL(episode(1, 1))

  await page.getByRole('link', { name: /Michael Chernus/ }).first().click()
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('Michael Chernus')
})

test('people that fail to load say so, and Retry brings them', async ({ page }) => {
  await start(page, 'episodePeopleFail')
  let fail = true
  await page.route('**/api/series/*/seasons/1/episodes/2/credits*', (route) => (fail ? route.fulfill({ status: 500, contentType: 'application/json', body: '{"error":{"code":"internal","message":"x"}}' }) : route.fallback()))
  await page.goto(episode(1, 2))
  await expect(page.getByRole('heading', { level: 1, name: /Half Loop/ })).toBeVisible()
  await expect(page.getByRole('alert')).toBeVisible()
  fail = false
  await page.getByRole('button', { name: 'Retry' }).click()
  await expect(page.getByRole('region', { name: 'Cast & crew' })).toContainText('Michael Chernus')
  // The focus goes with Retry to the section that took its place.
  await expect(page.getByRole('region', { name: 'Cast & crew' }).getByRole('tab', { name: 'Main' })).toBeFocused()
})

test('an episode not aired yet says when once, and has nothing to mark', async ({ page }) => {
  await start(page, 'episodeUpcoming')
  await page.goto(`${seriesPath(UPCOMING)}/seasons/1/episodes/2`)
  await expect(page.getByRole('heading', { level: 1, name: /Later/ })).toBeVisible()
  await expect(page.getByText(/^Airs /)).toHaveCount(1)
  await expect(mine(page)).toHaveCount(0)
})

test('an episode the series doesn’t have says so, as a season does', async ({ page }) => {
  await start(page, 'episodeUnknown')
  await page.goto(episode(1, 9))
  await expect(page.getByText('This series has no such episode.')).toBeVisible()
  await page.goto(episode(7, 1))
  await expect(page.getByText('This series has no such season.')).toBeVisible()
  await page.goto(`${episode(1, 9)}/credits`)
  await expect(page.getByText('This series has no such episode.')).toBeVisible()
})

test('series turned off: the episode shows without its tick', async ({ page }) => {
  await signInAs(page, 'episodeTypeOff')
  expect((await page.request.patch('/api/me', { data: { locale: 'en', libraryTypes: ['movie'] } })).status()).toBe(200)
  await page.goto(episode(1, 2))
  await expect(page.getByRole('heading', { level: 1, name: /Half Loop/ })).toBeVisible()
  await expect(page.getByRole('button', { name: /Mark S1 E2 watched/ })).toHaveCount(0)
  await expect(page.getByRole('button', { name: 'Add to library' })).toBeVisible()
})

test.describe('on a phone', () => {
  test.use({ viewport: { width: 390, height: 844 } })

  test('the episode fits the screen and is ticked there', async ({ page }) => {
    await start(page, 'episodePhone')
    await page.goto(`${seriesPath(SEVERANCE)}/seasons/1`)
    await page.getByRole('link', { name: /Half Loop/ }).click()
    await expect(page.getByRole('heading', { level: 1, name: /Half Loop/ })).toBeVisible()
    // Nothing wider than the screen.
    expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(390)
    await mine(page).getByRole('button', { name: 'Mark S1 E2 watched' }).click()
    await expect(mine(page).getByRole('button', { name: 'Watched: S1 E2' })).toHaveAttribute('aria-pressed', 'true')
    await expect(around(page).getByRole('link', { name: 'Previous: S1 E1 Good News About Hell' })).toBeVisible()
    await expect(around(page).getByRole('link', { name: 'Next: S1 E3 In Perpetuity' })).toBeVisible()
  })
})
