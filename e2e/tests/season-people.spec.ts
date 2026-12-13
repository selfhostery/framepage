import { expect, test, type Page } from '@playwright/test'
import { seriesPath, type AccountKey } from './env'
import { signInAs } from './fixtures'

// The people of a season (Cast & crew on the season page and its full list), of an episode
// (directors, writers and guest stars in the episode's sheet), and series in a filmography.
// The fake TMDB's Severance is in internal/tmdb/tmdbfake/series.go. Nothing here changes
// data; every test signs in as an account of its own (the language belongs to the account).

const SEVERANCE = 95396
const season = (n: number) => `${seriesPath(SEVERANCE)}/seasons/${n}`

async function start(page: Page, key: AccountKey, locale: 'en' | 'ru' = 'en') {
  await signInAs(page, key)
  expect((await page.request.patch('/api/me', { data: { locale } })).status()).toBe(200)
}

const section = (page: Page) => page.getByRole('region', { name: 'Cast & crew' })

test('season 1 shows its cast with the episodes in the season, and the crew tab', async ({ page }) => {
  await start(page, 'seasonPeople')
  await page.goto(season(1))
  const region = section(page)
  await expect(region.getByRole('heading', { level: 2 })).toHaveText('Cast & crew')
  const tabs = region.getByRole('tablist').getByRole('tab')
  await expect(tabs).toHaveText(['Main', 'Cast 3', 'Crew 2'])
  const cards = region.getByRole('list', { name: 'Main' }).getByRole('listitem')
  await expect(cards.filter({ hasText: 'Adam Scott' })).toContainText('Mark Scout · 3 episodes')
  await expect(cards.filter({ hasText: 'Patricia Arquette' })).toContainText('Harmony Cobel · 2 episodes')

  await tabs.nth(2).click()
  // The season has no key crew: the first department shows, with the others a pill away.
  await expect(region.getByRole('button', { name: /^Key/ })).toHaveCount(0)
  await region.getByRole('button', { name: /^Writing/ }).click()
  await expect(region.getByRole('list', { name: 'Crew' }).getByRole('link', { name: /Dan Erickson/ })).toBeVisible()
  await region.getByRole('button', { name: /^Directing/ }).click()
  const ben = region.getByRole('list', { name: 'Crew' }).getByRole('link', { name: /Ben Stiller/ })
  await expect(ben).toBeVisible()
  await ben.click()
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('Ben Stiller')
})

test('the season section comes after the episodes and opens the season’s full list', async ({ page }) => {
  await start(page, 'seasonPeople')
  await page.goto(season(1))
  const region = section(page)
  const list = await page.getByRole('list', { name: 'Season 1' }).boundingBox()
  const box = await region.boundingBox()
  expect(box!.y).toBeGreaterThan(list!.y + list!.height - 1)

  await region.getByRole('link', { name: 'Full cast and crew →' }).click()
  await expect(page).toHaveURL(`${season(1)}/credits`)
  await expect(page.getByRole('heading', { level: 1, name: 'Cast and crew' })).toBeVisible()
  await expect(page.getByText('Severance · Season 1', { exact: true })).toBeVisible()
  await expect(page.getByRole('region', { name: /^Cast/ }).getByRole('listitem').filter({ hasText: 'Patricia Arquette' })).toContainText('Harmony Cobel · 2 episodes')
  await expect(page.getByRole('region', { name: /^Crew/ }).getByRole('listitem').filter({ hasText: 'Dan Erickson' })).toBeVisible()
  // Season 2 has no Patricia Arquette.
  await page.goto(`${season(2)}/credits`)
  await expect(page.getByRole('region', { name: /^Cast/ })).toContainText('Helly R. / Helena Eagan · 2 episodes')
  await expect(page.getByRole('region', { name: /^Cast/ })).not.toContainText('Patricia Arquette')
  await page.getByRole('link', { name: /^←/ }).click()
  await expect(page).toHaveURL(season(2))
})

test('on a narrow screen the season’s full list has tabs', async ({ page }) => {
  await page.setViewportSize({ width: 390, height: 800 })
  await start(page, 'seasonPeopleNarrow')
  await page.goto(`${season(1)}/credits`)
  const tabs = page.getByRole('tablist', { name: 'Lists' }).getByRole('tab')
  await expect(tabs).toHaveText(['Cast 3', 'Crew 2'])
  await expect(page.getByRole('tabpanel')).toContainText('Adam Scott')
  await tabs.nth(1).click()
  await expect(page.getByRole('tabpanel')).toContainText('Ben Stiller')
})

test('Specials have no Cast & crew section', async ({ page }) => {
  await start(page, 'seasonSpecials')
  await page.goto(season(0))
  await expect(page.getByRole('heading', { level: 1, name: /Specials/ })).toBeVisible()
  await expect(section(page)).toHaveCount(0)
  // The full list's page, reached by its address, says the season has none.
  await page.goto(`${season(0)}/credits`)
  await expect(page.getByText('There is no cast or crew list for this season yet.')).toBeVisible()
})

test('Russian: the season’s people have Russian names', async ({ page }) => {
  await start(page, 'seasonPeopleRu', 'ru')
  await page.goto(season(1))
  const region = page.getByRole('region', { name: 'Актёры и съёмочная группа' })
  await expect(region.getByRole('link', { name: /Адам Скотт/ })).toContainText('Mark Scout · 3 серии')
  await expect(region.getByRole('link', { name: /Патрисия Аркетт/ })).toBeVisible()
  await region.getByRole('tab', { name: /^Съёмочная группа/ }).click()
  await expect(region.getByRole('link', { name: /Бен Стиллер/ })).toBeVisible()
})

test('an episode’s sheet shows who directed and wrote it and its guest stars', async ({ page }) => {
  await start(page, 'episodePeople')
  await page.goto(season(1))
  await page.getByRole('button', { name: /Good News About Hell/ }).first().click()
  const sheet = page.getByRole('dialog', { name: 'Good News About Hell' })
  await expect(sheet).toContainText('Directed by Ben Stiller')
  await expect(sheet).toContainText('Written by Dan Erickson')
  await expect(sheet.getByRole('heading', { name: 'Guest stars' })).toBeVisible()
  const guest = sheet.getByRole('link', { name: /Michael Chernus/ })
  await expect(guest).toContainText('Ricken')
  // The season's regular cast is not in the sheet.
  await expect(sheet).not.toContainText('Adam Scott')
  await guest.click()
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('Michael Chernus')
  await expect(page.getByRole('dialog')).toHaveCount(0)
})

test('an episode without guest stars shows only its makers', async ({ page }) => {
  await start(page, 'episodeNoGuests')
  await page.goto(season(1))
  await page.getByRole('button', { name: /In Perpetuity/ }).first().click()
  const sheet = page.getByRole('dialog', { name: 'In Perpetuity' })
  await expect(sheet).toContainText('Written by Dan Erickson')
  await expect(sheet).not.toContainText('Directed by')
  await expect(sheet.getByRole('heading', { name: 'Guest stars' })).toHaveCount(0)
})

test('a person’s filmography lists series with episodes and seasons, and a series opens', async ({ page }) => {
  await start(page, 'personSeries')
  // Open the series first: it is then in the catalog and the seasons are known.
  await page.goto(season(1))
  await section(page).getByRole('link', { name: /Adam Scott/ }).click()
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('Adam Scott')
  const actor = page.getByRole('region', { name: 'Actor', exact: true }).getByRole('listitem')
  const severance = actor.filter({ hasText: 'Severance' })
  await expect(severance).toContainText('Mark Scout')
  await expect(severance).toContainText('19 episodes · 2 seasons')
  await expect(severance).toContainText('Series')
  await expect(actor.filter({ hasText: 'Parks and Recreation' })).toContainText('46 episodes')
  await expect(actor.filter({ hasText: 'Parks and Recreation' })).not.toContainText('seasons')
  await severance.getByRole('link').click()
  await expect(page).toHaveURL(seriesPath(SEVERANCE))
  await expect(page.getByRole('heading', { level: 1, name: 'Severance' })).toBeVisible()
})
