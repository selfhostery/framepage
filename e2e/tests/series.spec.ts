import { expect, test, type Page } from '@playwright/test'
import { SIGNED_OUT, account, seriesPath } from './env'
import { signInAs } from './fixtures'

// TV series: the series page (Mine with progress and up next), a season's
// episodes with their ticks, My series, and the phone's action bar. Each test
// signs in as an account of its own: lists and ticks are per account.

const SEVERANCE = 95396
const UPCOMING = 63
const TITAN = 1429 // one episode, ended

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
  await expect(page.getByRole('region', { name: 'Cast & crew' }).getByRole('link', { name: /Britt Lower/ })).toContainText('Helly R. / Helena Eagan · 19 episodes')
  const facts = page.getByRole('complementary', { name: 'About the series' })
  await expect(facts).toContainText('Returning')
  await expect(facts).toContainText('Dan Erickson')

  await expect(mine(page)).toContainText('This series isn’t in your library.')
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
  // Only looks: the account's library stays empty.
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
    await expect(bar).toContainText('This series isn’t in your library.')
    await expect(bar.getByRole('button', { name: 'S1 E1 watched' })).toHaveCount(0)
    await mine(page).getByRole('button', { name: 'Mark S1 E1 watched' }).click()
    await expect(bar.getByRole('button', { name: /^Status Watching/ })).toBeVisible()
    await expect(bar.getByRole('button', { name: 'S1 E2 watched' })).toBeVisible()
    await expect(page.getByRole('navigation', { name: 'Quick navigation' }).getByRole('link', { name: 'Series' })).toHaveAttribute('aria-current', 'page')
    // Nothing scrolls sideways.
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(true)
  })

  test('the action bar adds a series with the status from ▾', async ({ page }) => {
    await signInAs(page, 'seriesPhoneAdd')
    await page.goto(seriesPath(SEVERANCE))
    const bar = page.getByRole('toolbar', { name: 'My series' })
    await bar.getByRole('button', { name: 'Add with another status' }).click()
    await page.getByRole('menuitem', { name: 'Paused' }).click()
    await expect(bar.getByRole('button', { name: /^Status Paused/ })).toBeVisible()
  })

  test.describe('in Russian', () => {
    test.use({ locale: 'ru-RU' })

    test('the action bar speaks of a series, not a movie', async ({ page }) => {
      // Only looks: the account's library stays empty.
      await signInAs(page, 'searcher')
      await page.goto(seriesPath(SEVERANCE))
      const bar = page.getByRole('toolbar', { name: 'Мой сериал' })
      await expect(bar).toContainText('Этого сериала нет в вашей библиотеке.')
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

  // A click on a series opens its page.
  await search.fill('severance')
  await results.getByRole('option', { name: /Severance/ }).click()
  await expect(page).toHaveURL(new RegExp(`${seriesPath(SEVERANCE)}$`))
  await expect(page.getByRole('heading', { level: 1, name: 'Severance' })).toBeVisible()
  await expect(results).toHaveCount(0)
  await expect(search).not.toBeFocused()
})

test('Enter on a series result opens its page, where it is added', async ({ page }) => {
  await signInAs(page, 'seriesOpen')
  await page.goto('/')
  const search = page.getByRole('combobox', { name: 'Search movies and series' })
  await expect(search).toBeVisible()

  // ↓ picks the row, Enter opens the page.
  await search.fill('severance')
  const row = page.getByRole('listbox', { name: 'Search results' }).getByRole('option', { name: /Severance/ })
  await expect(row).toBeVisible()
  await page.keyboard.press('ArrowDown')
  await expect(row).toHaveAttribute('aria-selected', 'true')
  await page.keyboard.press('Enter')

  await expect(page).toHaveURL(new RegExp(`${seriesPath(SEVERANCE)}$`))
  await expect(page.getByRole('heading', { level: 1, name: 'Severance' })).toBeVisible()
  await expect(page.getByRole('listbox', { name: 'Search results' })).toHaveCount(0)
  await expect(search).not.toBeFocused()

  // Adding is on the page: Plan to watch.
  await mine(page).getByRole('button', { name: 'Add to library' }).click()
  await expect(page.getByRole('status').filter({ hasText: 'added' })).toHaveText('“Severance” added to your library: Plan to watch')
  await expect(mine(page).getByRole('button', { name: /^Status Plan to watch/ })).toBeVisible()
})

test('▾ on Add to library adds a series with the chosen status, by keyboard too', async ({ page }) => {
  await signInAs(page, 'seriesAddMenu')
  await page.goto(seriesPath(SEVERANCE))
  const choose = mine(page).getByRole('button', { name: 'Add with another status' })
  await choose.click()
  const menu = page.getByRole('menu', { name: 'Add with another status' })
  await expect(menu.getByRole('menuitem')).toHaveText(['Plan to watchdefault', 'Watching', 'Paused', 'Watched', 'Dropped'])
  await menu.getByRole('menuitem', { name: 'Watching' }).click()
  await expect(page.getByRole('status').filter({ hasText: 'added' })).toHaveText('“Severance” added to your library: Watching')
  await expect(mine(page).getByRole('button', { name: /^Status Watching/ })).toBeVisible()

  // The same from the keyboard: ↓ opens the menu with the first item focused, Escape gives the focus back to ▾.
  await mine(page).getByRole('button', { name: 'Remove from library' }).click()
  await expect(choose).toBeVisible()
  await choose.focus()
  await page.keyboard.press('ArrowDown')
  await expect(menu.getByRole('menuitem', { name: /Plan to watch/ })).toBeFocused()
  await page.keyboard.press('Escape')
  await expect(menu).toHaveCount(0)
  await expect(choose).toBeFocused()
  await page.keyboard.press('ArrowUp')
  await expect(menu.getByRole('menuitem', { name: 'Dropped' })).toBeFocused()
  await page.keyboard.press('Enter')
  await expect(mine(page).getByRole('button', { name: /^Status Dropped/ })).toBeVisible()
})

test('a series new to the catalog is imported when its page opens, and nobody gets it in their library', async ({ page, playwright, baseURL }) => {
  await signInAs(page, 'seriesOpenNew')
  await page.goto('/')
  await page.getByRole('combobox', { name: 'Search movies and series' }).fill('attack on titan')
  await page.getByRole('listbox', { name: 'Search results' }).getByRole('option', { name: /Attack on Titan/ }).click()

  await expect(page.getByRole('heading', { level: 1, name: 'Attack on Titan' })).toBeVisible()
  await expect(page.getByText('進撃の巨人')).toBeVisible()
  await expect(mine(page).getByRole('button', { name: 'Add to library' })).toBeVisible()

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
})

test('the last episode of a finished series offers Watched on its page and on its season, and never sets it by itself', async ({ page }) => {
  await signInAs(page, 'seriesOffer')
  await page.request.patch('/api/me', { data: { locale: 'en' } })
  const id = seriesPath(TITAN).replace('/series/', '')
  const status = async () => ((await (await page.request.get(`/api/series/${id}?lang=en`)).json()) as { entry: { status: string } }).entry.status
  const offer = page.getByRole('status').filter({ hasText: 'All episodes watched. Mark Attack on Titan as Watched?' })

  // The series page: the next-episode tick offers it, with Undo beside it.
  await page.goto(seriesPath(TITAN))
  await mine(page).getByRole('button', { name: 'Mark S1 E1 watched' }).click()
  await expect(offer).toBeVisible()
  expect(await status()).toBe('watching')
  await offer.getByRole('button', { name: 'Undo' }).click()
  await expect(mine(page)).toContainText('0 of 1 episodes')
  expect(await status()).toBe('watching')

  // The season page: Mark season watched offers it too; Mark watched sets it.
  await page.goto(`${seriesPath(TITAN)}/seasons/1`)
  await page.getByRole('button', { name: 'Mark season watched' }).click()
  await expect(offer).toBeVisible()
  expect(await status()).toBe('watching')
  await offer.getByRole('button', { name: 'Mark watched' }).click()
  await expect(offer).toBeHidden()
  await expect.poll(status).toBe('completed')
})

test('unticking in a Watched series offers Watching; ignored it stays Watched, accepted it is Watching', async ({ page }) => {
  await signInAs(page, 'seriesBack')
  await page.request.patch('/api/me', { data: { locale: 'en' } })
  const id = seriesPath(TITAN).replace('/series/', '')
  const status = async () => ((await (await page.request.get(`/api/series/${id}?lang=en`)).json()) as { entry: { status: string } }).entry.status
  const offer = page.getByRole('status').filter({ hasText: 'Not all episodes are watched now. Mark Attack on Titan as Watching?' })
  // Watched, every episode ticked (opening the page imports the series first).
  await page.goto(seriesPath(TITAN))
  await expect(page.getByRole('heading', { level: 1, name: 'Attack on Titan' })).toBeVisible()
  expect((await page.request.put(`/api/series/${id}/seasons/1/watched`, { headers: { 'Content-Type': 'application/json' } })).status()).toBe(200)
  expect((await page.request.patch(`/api/library/${id}`, { data: { status: 'completed' }, headers: { 'Content-Type': 'application/json' } })).status()).toBe(200)

  await page.goto(`${seriesPath(TITAN)}/seasons/1`)
  await page.getByRole('button', { name: 'Unmark season' }).click()
  await expect(offer).toBeVisible()
  expect(await status()).toBe('completed')
  await page.reload()
  expect(await status()).toBe('completed')

  // Ticking again and unticking one episode; Mark watching sets the status.
  await page.getByRole('button', { name: 'Mark season watched' }).click()
  await expect(tick(page, 'S1 E1')).toHaveAttribute('aria-pressed', 'true')
  await tick(page, 'S1 E1').click()
  await expect(offer).toBeVisible()
  await offer.getByRole('button', { name: 'Mark watching' }).click()
  await expect(offer).toBeHidden()
  await expect.poll(status).toBe('watching')
})

test.describe('on a phone', () => {
  test.use({ viewport: { width: 390, height: 844 } })

  test('a toast is above the episode sheet and can be pressed there', async ({ page }) => {
    await signInAs(page, 'seriesSheetToast')
    await page.request.patch('/api/me', { data: { locale: 'en' } })
    const id = seriesPath(TITAN).replace('/series/', '')
    const json = { 'Content-Type': 'application/json' }
    await page.goto(seriesPath(TITAN))
    await expect(page.getByRole('heading', { level: 1, name: 'Attack on Titan' })).toBeVisible()
    expect((await page.request.put(`/api/series/${id}/seasons/1/watched`, { headers: json })).status()).toBe(200)
    expect((await page.request.patch(`/api/library/${id}`, { data: { status: 'completed' }, headers: json })).status()).toBe(200)
    const season = (await (await page.request.get(`/api/series/${id}/seasons/1?lang=en`)).json()) as { episodes: { name: string }[] }

    await page.goto(`${seriesPath(TITAN)}/seasons/1`)
    await page.getByRole('button', { name: season.episodes[0].name }).first().click()
    await page.getByRole('dialog').getByRole('button', { name: 'Watched: S1 E1' }).click()
    // The offer is on top of the sheet: a tap at its button reaches it.
    // (An open sheet hides the rest of the page from the accessibility tree, so the toast is found by its markup.)
    const offer = page.locator('[role="status"]').filter({ hasText: 'Not all episodes are watched now' })
    await expect(offer).toBeVisible()
    await offer.locator('button', { hasText: 'Mark watching' }).click()
    await expect(offer).toBeHidden()
    await expect
      .poll(async () => ((await (await page.request.get(`/api/series/${id}?lang=en`)).json()) as { entry: { status: string } }).entry.status)
      .toBe('watching')
  })
})
