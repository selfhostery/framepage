import { expect, test, type Page } from '@playwright/test'
import { SIGNED_OUT, account, seriesPath } from './env'
import { signInAs } from './fixtures'

// TV series: the series page (Mine with progress and up next), a season's
// episodes with their ticks, My series, and the phone's action bar. Each test
// signs in as an account of its own: lists and ticks are per account.

const SEVERANCE = 95396
const UPCOMING = 63

const mine = (page: Page) => page.getByRole('region', { name: 'Mine' })
const toast = (page: Page) => page.getByRole('status').filter({ hasText: 'watched' })
const tick = (page: Page, code: string) => page.getByRole('button', { name: `Watched: ${code}` })

test('the series page: hero, seasons, cast, and ticking up next adds it as Watching', async ({ page }) => {
  await signInAs(page, 'seriesPage')
  await page.goto(seriesPath(SEVERANCE))

  await expect(page.getByRole('heading', { level: 1, name: 'Severance' })).toBeVisible()
  await expect(page.getByText('2022– · TV-MA · 2 seasons · Apple TV+')).toBeVisible()
  const seasons = page.getByRole('region', { name: 'Seasons' })
  // The regular seasons first, Specials last.
  await expect(seasons.getByRole('link')).toHaveText([/^Season 1/, /^Season 2/, /^Specials/])
  await expect(page.getByRole('region', { name: 'Cast' }).getByRole('link', { name: /Britt Lower/ })).toContainText('Helly R. / Helena Eagan · 19 episodes')
  const facts = page.getByRole('complementary', { name: 'About the series' })
  await expect(facts).toContainText('Returning')
  await expect(facts).toContainText('Dan Erickson')

  await expect(mine(page)).toContainText('This series isn’t in your list.')
  await mine(page).getByRole('button', { name: 'Mark S1 E1 watched' }).click()
  await expect(toast(page)).toContainText('S1 E1 watched')
  await expect(mine(page).getByRole('button', { name: /^Status Watching/ })).toBeVisible()
  await expect(mine(page)).toContainText('1 of 5 episodes')
  // Up next moves on, with the episode's name.
  await expect(mine(page)).toContainText('Half Loop')
  await expect(mine(page).getByRole('button', { name: 'Mark S1 E2 watched' })).toBeVisible()

  // The status can be set by hand, with the series' own statuses.
  await mine(page).getByRole('button', { name: /^Status / }).click()
  await mine(page).getByRole('listbox', { name: 'Status' }).getByRole('option', { name: /Paused/ }).click()
  await expect(mine(page).getByRole('button', { name: /^Status Paused/ })).toBeVisible()
})

test('a season: tick, watched up to here, the whole season, and an episode in a sheet', async ({ page }) => {
  await signInAs(page, 'seriesSeason')
  await page.goto(seriesPath(SEVERANCE))
  await page.getByRole('region', { name: 'Seasons' }).getByRole('link', { name: /^Season 1/ }).click()
  await expect(page.getByRole('heading', { level: 1, name: /Season 1/ })).toBeVisible()
  await expect(page.getByRole('link', { name: 'Season 1' })).toHaveAttribute('aria-current', 'page')

  await tick(page, 'S1 E2').click()
  await expect(tick(page, 'S1 E2')).toHaveAttribute('aria-pressed', 'true')
  await expect(page.getByText('1 of 3 watched')).toBeVisible()

  await page.getByRole('button', { name: 'More for S1 E3' }).click()
  await page.getByRole('menuitem', { name: 'Watched up to here' }).click()
  for (const code of ['S1 E1', 'S1 E2', 'S1 E3']) await expect(tick(page, code)).toHaveAttribute('aria-pressed', 'true')

  await page.getByRole('button', { name: 'Unmark season' }).click()
  for (const code of ['S1 E1', 'S1 E2', 'S1 E3']) await expect(tick(page, code)).toHaveAttribute('aria-pressed', 'false')
  await expect(page.getByRole('button', { name: 'Mark season watched' })).toBeVisible()

  // An episode opens in a sheet with its details; it can be ticked there.
  await page.getByRole('button', { name: /Good News About Hell/ }).first().click()
  const sheet = page.getByRole('dialog', { name: 'Good News About Hell' })
  await expect(sheet).toContainText('Helly wakes up.')
  await sheet.getByRole('button', { name: 'Mark S1 E1 watched' }).click()
  await expect(sheet.getByRole('button', { name: 'Watched: S1 E1' })).toBeVisible()
  await sheet.getByRole('button', { name: 'Close' }).click()
  await expect(sheet).toBeHidden()
  await expect(tick(page, 'S1 E1')).toHaveAttribute('aria-pressed', 'true')

  // Other seasons are a tab away; the Russian name missing for an episode falls back to English.
  await page.getByRole('link', { name: 'Season 2' }).click()
  await expect(page.getByRole('heading', { level: 1, name: /Season 2/ })).toBeVisible()
  await expect(page.getByText('Hello, Ms. Cobel')).toBeVisible()
})

test('an episode that has not aired cannot be ticked', async ({ page }) => {
  await signInAs(page, 'seriesSeason')
  await page.goto(`${seriesPath(UPCOMING)}/seasons/1`)
  await expect(tick(page, 'S1 E2')).toBeDisabled()
  await expect(page.getByText(/Airs January 1, 2099/)).toBeVisible()
  await expect(page.getByText('1 still to air', { exact: false })).toBeVisible()
})

test('My series: TV Series in the navigation, the progress, and a tick for the next episode', async ({ page }) => {
  await signInAs(page, 'seriesList')
  await page.goto('/')
  await page.getByRole('navigation', { name: 'Main' }).getByRole('link', { name: 'TV Series' }).click()
  await expect(page).toHaveURL(/\/series$/)
  await expect(page.getByRole('heading', { name: 'No series yet' })).toBeVisible()

  await page.goto(seriesPath(SEVERANCE))
  await mine(page).getByRole('button', { name: 'Mark S1 E1 watched' }).click()
  await expect(mine(page)).toContainText('1 of 5 episodes')

  await page.goto('/series')
  const card = page.getByRole('list', { name: 'My series' }).getByRole('listitem').filter({ hasText: 'Severance' })
  await expect(card).toContainText('Watching')
  await expect(card).toContainText('Next: S1 E2 · 4 left')
  await card.getByRole('button', { name: 'Mark S1 E2 watched' }).click()
  await expect(card).toContainText('Next: S1 E3 · 3 left')

  await page.getByRole('group', { name: 'Filter by status' }).getByRole('button', { name: /^Paused/ }).click()
  await expect(page).toHaveURL(/status=paused/)
  await expect(page.getByText('Nothing here yet')).toBeVisible()
})

test('on 1280 × 800 the whole left rail is reached by scrolling the page', async ({ page }) => {
  await page.setViewportSize({ width: 1280, height: 800 })
  // Only looks: the account's list stays empty.
  await signInAs(page, 'searcher')
  await page.goto(seriesPath(SEVERANCE))
  const facts = page.getByRole('complementary', { name: 'About the series' })
  await expect(facts).toContainText('Dan Erickson')
  const rail = mine(page).locator('xpath=..')
  // No scroll area of its own: sticky only while it fits, else it moves with the page.
  expect(await rail.evaluate((el) => el.scrollHeight <= el.clientHeight && getComputedStyle(el).overflowY === 'visible')).toBe(true)
  const fits = await rail.evaluate((el) => el.offsetHeight + 96 <= window.innerHeight)
  expect(await rail.evaluate((el) => getComputedStyle(el).position)).toBe(fits ? 'sticky' : 'static')
  const b = (await facts.boundingBox())!
  const bottom = b.y + b.height + (await page.evaluate(() => window.scrollY))
  await page.evaluate((y) => window.scrollTo(0, y), bottom - 780)
  const now = (await facts.boundingBox())!
  expect(now.y + now.height).toBeLessThanOrEqual(800)
  expect(now.y + now.height).toBeGreaterThan(0)
})

test.describe('on a phone', () => {
  test.use({ viewport: { width: 390, height: 844 } })

  test('the action bar has the status and the next episode, and the bottom bar has Series', async ({ page }) => {
    await signInAs(page, 'seriesPhone')
    await page.goto(seriesPath(SEVERANCE))
    const bar = page.getByRole('toolbar', { name: 'My series' })
    await expect(bar).toContainText('This series isn’t in your list.')
    await bar.getByRole('button', { name: 'S1 E1 watched' }).click()
    await expect(bar.getByRole('button', { name: /^Status Watching/ })).toBeVisible()
    await expect(bar.getByRole('button', { name: 'S1 E2 watched' })).toBeVisible()
    await expect(page.getByRole('navigation', { name: 'Quick navigation' }).getByRole('link', { name: 'Series' })).toHaveAttribute('aria-current', 'page')
    // Nothing scrolls sideways.
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(true)
  })

  test.describe('in Russian', () => {
    test.use({ locale: 'ru-RU' })

    test('the action bar speaks of a series, not a movie', async ({ page }) => {
      // Only looks: the account's list stays empty.
      await signInAs(page, 'searcher')
      await page.goto(seriesPath(SEVERANCE))
      const bar = page.getByRole('toolbar', { name: 'Мой сериал' })
      await expect(bar).toContainText('Этого сериала нет в вашем списке.')
      await expect(page.getByRole('main').getByText(/фильм/i)).toHaveCount(0)
    })
  })
})

test('the search finds series next to movies, and All · Movies · Series narrows it', async ({ page }) => {
  await signInAs(page, 'seriesSearch')
  await page.goto('/')
  const search = page.getByRole('combobox', { name: 'Search movies and series' })
  const results = page.getByRole('listbox', { name: 'Search results' })
  const types = page.getByRole('group', { name: 'What to search' })

  await search.fill('severance')
  const row = results.getByRole('option', { name: /Severance/ })
  await expect(row).toContainText('Series')
  await expect(types.getByRole('button', { name: 'All' })).toHaveAttribute('aria-pressed', 'true')

  // Movies only: the series is gone; Series only: it is back. The choice stays for the next search.
  await types.getByRole('button', { name: 'Movies' }).click()
  await expect(types.getByRole('button', { name: 'Movies' })).toHaveAttribute('aria-pressed', 'true')
  await expect(results).toContainText('Nothing found.')
  await expect(search).toBeFocused()
  await types.getByRole('button', { name: 'Series' }).click()
  await expect(row).toBeVisible()
  await search.fill('interstellar')
  await expect(results).toContainText('Nothing found.')
  await types.getByRole('button', { name: 'All' }).click()
  await expect(results.getByRole('option', { name: /Interstellar/ }).first()).toContainText('Movie')

  // A series opens in its preview, as a movie does.
  await search.fill('severance')
  await results.getByRole('option', { name: /Severance/ }).click()
  await expect(page.getByRole('dialog', { name: 'Severance' })).toBeVisible()
})

test('the series preview: seasons and episodes, the series statuses, and a link to its page', async ({ page }) => {
  await signInAs(page, 'seriesPreview')
  await page.goto('/')
  const search = page.getByRole('combobox', { name: 'Search movies and series' })
  await expect(search).toBeVisible()

  // The keyboard opens it too: ↓ picks the row, Enter opens the preview.
  await search.fill('severance')
  const row = page.getByRole('listbox', { name: 'Search results' }).getByRole('option', { name: /Severance/ })
  await expect(row).toBeVisible()
  await page.keyboard.press('ArrowDown')
  await expect(row).toHaveAttribute('aria-selected', 'true')
  await page.keyboard.press('Enter')

  const dialog = page.getByRole('dialog', { name: 'Severance' })
  await expect(dialog).toBeVisible()
  await expect(dialog.getByText('2022– · 2 seasons · 5 episodes · Dan Erickson')).toBeVisible()
  await expect(dialog).toContainText('Drama')
  await expect(dialog).toContainText('★ 8.4')
  await expect(dialog).toContainText('Office workers whose memories are split.')
  await expect(dialog.getByRole('link', { name: 'Open on TMDB ↗' })).toHaveAttribute('href', 'https://www.themoviedb.org/tv/95396')

  // ▾ offers the series' own statuses; Escape closes the menu first, not the dialog.
  const more = dialog.getByRole('button', { name: 'Add with another status' })
  await more.click()
  const menu = dialog.getByRole('menu', { name: 'Add with another status' })
  await expect(menu.getByRole('menuitem')).toHaveText(['Plan to watchdefault', 'Watching', 'Paused', 'Watched', 'Dropped'])
  await page.keyboard.press('Escape')
  await expect(menu).toHaveCount(0)
  await expect(dialog).toBeVisible()

  await more.click()
  await menu.getByRole('menuitem', { name: 'Watching' }).click()
  await expect(dialog.getByText('In your list:')).toContainText('Watching')
  await expect(page.getByRole('status').filter({ hasText: 'added' })).toHaveText('“Severance” added to your list: Watching')

  // A press on the backdrop closes it.
  await page.mouse.click(5, 5)
  await expect(dialog).toHaveCount(0)

  // The preview links to the series page, and closes itself on the way.
  await search.fill('severance')
  await row.click()
  await dialog.getByRole('link', { name: 'Open the series page →' }).click()
  await expect(page).toHaveURL(new RegExp(`${seriesPath(SEVERANCE)}$`))
  await expect(page.getByRole('dialog')).toHaveCount(0)
  await expect(page.getByRole('heading', { level: 1, name: 'Severance' })).toBeVisible()
  await expect(mine(page).getByRole('button', { name: /^Status Watching/ })).toBeVisible()
})

test('a series new to the catalog is imported when its preview opens, and nobody gets it in a list', async ({ page, playwright, baseURL }) => {
  await signInAs(page, 'seriesPreviewNew')
  await page.goto('/')
  await page.getByRole('combobox', { name: 'Search movies and series' }).fill('attack on titan')
  await page.getByRole('listbox', { name: 'Search results' }).getByRole('option', { name: /Attack on Titan/ }).click()

  const dialog = page.getByRole('dialog', { name: 'Attack on Titan' })
  await expect(dialog).toBeVisible()
  await expect(dialog).toContainText('進撃の巨人')
  await expect(dialog.getByText('2013 · 1 season · 1 episode')).toBeVisible()
  await expect(dialog.getByRole('button', { name: 'Add to my list' })).toBeVisible()

  // Someone else now finds it in the shared catalog, not in anyone's list.
  const other = account('catalogReader')
  const api = await playwright.request.newContext({ baseURL, storageState: SIGNED_OUT })
  try {
    expect((await api.post('/api/auth/login', { data: { email: other.email, password: other.password } })).status()).toBe(200)
    const found = await api.get('/api/search?q=attack&lang=en&type=series')
    const body = (await found.json()) as { results: { title: string; entry: unknown }[] }
    expect(body.results).toContainEqual(expect.objectContaining({ title: 'Attack on Titan', entry: null }))
  } finally {
    await api.dispose()
  }
  await page.keyboard.press('Escape')
  await expect(dialog).toHaveCount(0)
})
