import { expect, test, type Page } from '@playwright/test'
import { seriesPath, type AccountKey } from './env'
import { signInAs } from './fixtures'

// The next episode is a link to its own page: on Home, in My series and as
// Up next on the series page. The poster and title still open the series, and
// the tick marks without opening anything. Each test has an account of its own.

const SEVERANCE = 95396
const JSON_HEADERS = { 'Content-Type': 'application/json' }
const seriesId = seriesPath(SEVERANCE).replace('/series/', '')
const EPISODE_1 = new RegExp(`${seriesPath(SEVERANCE)}/seasons/1/episodes/1$`)
const EPISODE_2 = new RegExp(`${seriesPath(SEVERANCE)}/seasons/1/episodes/2$`)

/** Signs in, empties the library and adds Severance as Watching with nothing ticked. */
async function setup(page: Page, key: AccountKey) {
  await signInAs(page, key)
  expect((await page.request.patch('/api/me', { data: { locale: 'en' } })).status()).toBe(200)
  const res = await page.request.get('/api/library?type=series')
  const { items } = (await res.json()) as { items: { id: string }[] }
  for (const it of items) expect((await page.request.delete(`/api/library/${it.id}`, { headers: JSON_HEADERS })).status()).toBe(200)
  const add = await page.request.post('/api/library?lang=en', { data: { id: seriesId, status: 'watching' }, headers: JSON_HEADERS })
  expect(add.status(), await add.text()).toBe(201)
  const untick = await page.request.delete(`/api/series/${seriesId}/seasons/1/watched`, { headers: JSON_HEADERS })
  expect(untick.status(), await untick.text()).toBe(200)
}

const homeCard = (page: Page) => page.getByRole('region', { name: 'Continue watching' }).getByRole('list', { name: 'TV Series' }).getByRole('listitem').filter({ hasText: 'Severance' })
const listCard = (page: Page) => page.getByRole('list', { name: 'My series' }).getByRole('listitem').filter({ hasText: 'Severance' })

test('the next episode opens its page from Home, My series and the series page; the tick and the title do not', async ({ page }) => {
  await setup(page, 'nextLink')

  // Home: the line with the code and the name; the title opens the series.
  await page.goto('/')
  await homeCard(page).getByRole('link', { name: 'S1 E1: Good News About Hell' }).click()
  await expect(page).toHaveURL(EPISODE_1)
  await expect(page.getByRole('heading', { level: 1, name: /Good News About Hell/ })).toBeVisible()
  await page.goto('/')
  await homeCard(page).getByRole('link', { name: 'Severance' }).click()
  await expect(page).toHaveURL(new RegExp(`${seriesPath(SEVERANCE)}$`))

  // The tick marks and stays on Home, and the link follows to the next episode.
  await page.goto('/')
  let card = homeCard(page)
  await card.getByRole('button', { name: 'Mark S1 E1 watched' }).click()
  await expect(card).toContainText('Next: S1 E2 · 4 left')
  await expect(page).toHaveURL(/\/$/)
  await card.getByRole('link', { name: /^S1 E2: / }).click()
  await expect(page).toHaveURL(EPISODE_2)

  // My series.
  await page.goto('/series')
  card = listCard(page)
  await expect(card).toContainText('Next: S1 E2 · 4 left')
  await card.getByRole('button', { name: 'Mark S1 E2 watched' }).click()
  await expect(card).toContainText('Next: S1 E3 · 3 left')
  await expect(page).toHaveURL(/\/series$/)
  await card.getByRole('link', { name: /^S1 E3: / }).click()
  await expect(page).toHaveURL(/\/seasons\/1\/episodes\/3$/)

  // The series page: Up next in Mine.
  await page.goto(seriesPath(SEVERANCE))
  const mine = page.getByRole('region', { name: 'Mine' })
  await mine.getByRole('button', { name: 'Mark S1 E3 watched' }).click()
  await expect(mine.getByRole('link', { name: /^S2 E1: / })).toBeVisible()
  await expect(page).toHaveURL(new RegExp(`${seriesPath(SEVERANCE)}$`))
  await mine.getByRole('link', { name: /^S2 E1: / }).click()
  await expect(page).toHaveURL(/\/seasons\/2\/episodes\/1$/)
})

test('from the keyboard the link comes before the tick and Enter opens it; on a phone it fits', async ({ page }) => {
  await setup(page, 'nextLinkPhone')
  await page.setViewportSize({ width: 390, height: 844 })
  await page.goto('/')
  const link = homeCard(page).getByRole('link', { name: 'S1 E1: Good News About Hell' })
  await link.focus()
  await expect(link).toBeInViewport()
  await page.keyboard.press('Tab')
  await expect(homeCard(page).getByRole('button', { name: 'Mark S1 E1 watched' })).toBeFocused()
  await link.focus()
  await page.keyboard.press('Enter')
  await expect(page).toHaveURL(EPISODE_1)
})
