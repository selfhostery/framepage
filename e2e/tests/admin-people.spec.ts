import { expect, test, type Page } from '@playwright/test'
import { movieId, personPath } from './env'
import { signInAs } from './fixtures'

// The People tab of the administrator's catalog, /catalog/people. Tests start as the shared
// administrator (global.setup.ts). The people catalog is shared by every test, so assertions
// look for the people of movies a test opened itself (the fake TMDB's credits are in
// internal/tmdb/tmdbfake).

const INTERSTELLAR = 157336
const INCEPTION = 27205
const NOLAN = 525

/** Opening a movie (as its preview or page does) imports it, with its people. */
async function open(page: Page, ...tmdbIds: number[]) {
  for (const id of tmdbIds) {
    const res = await page.request.get(`/api/movies/${movieId(id)}?lang=en`)
    expect(res.status(), await res.text()).toBe(200)
  }
}

test('the catalog sections are in the menu, with the numbers, and keep the address', async ({ page }) => {
  await open(page, INTERSTELLAR)
  await page.goto('/catalog')
  const admin = page.getByRole('group', { name: 'Administration' })
  await expect(page.getByRole('navigation', { name: 'Catalog sections' })).toHaveCount(0)
  await expect(admin.getByRole('link', { name: /^Movies \d+$/ })).toHaveAttribute('aria-current', 'page')
  await expect(admin.getByRole('link', { name: /^People \d+$/ })).not.toHaveAttribute('aria-current', 'page')
  await expect(page.getByRole('heading', { level: 1, name: 'Catalog · Movies' })).toBeVisible()
  await expect(page.getByRole('list', { name: 'Catalog' })).toBeVisible()

  await admin.getByRole('link', { name: /^People/ }).click()
  await expect(page).toHaveURL(/\/catalog\/people$/)
  await expect(admin.getByRole('link', { name: /^People/ })).toHaveAttribute('aria-current', 'page')
  await expect(admin.getByRole('link', { name: /^Movies/ })).not.toHaveAttribute('aria-current', 'page')
  await expect(page.getByRole('list', { name: 'People' })).toBeVisible()
  await expect(page.getByRole('heading', { level: 1, name: 'Catalog · People' })).toBeVisible()
  // The explanation stays, and now tells about people too.
  await expect(page.getByRole('region', { name: 'How the catalog fills up' })).toContainText('A person’s own page')

  // A reload and the back button stay on the section the address names.
  await page.reload()
  await expect(page.getByRole('list', { name: 'People' })).toBeVisible()
  await admin.getByRole('link', { name: /^Movies/ }).click()
  await expect(page).toHaveURL(/\/catalog$/)
  await page.goBack()
  await expect(page.getByRole('list', { name: 'People' })).toBeVisible()
})

test('the people of imported movies are listed with their movies, and can be searched in any language', async ({ page }) => {
  await open(page, INTERSTELLAR, INCEPTION)
  await page.goto('/catalog/people')
  const list = page.getByRole('list', { name: 'People' })
  await expect(list.getByRole('listitem').first()).toBeVisible()
  await expect(page.getByText(/^\d+ people · pages loaded for \d+$/)).toBeVisible()

  const search = page.getByRole('searchbox', { name: 'Search people' })
  await expect(search).toHaveAttribute('placeholder', 'Name in any language')
  // An English name; Nolan directs, writes and produces Interstellar and directs Inception: two movies.
  await search.fill('christopher nolan')
  const nolan = list.getByRole('listitem').filter({ hasText: 'Christopher Nolan' })
  await expect(nolan).toHaveCount(1)
  await expect(nolan).toContainText('Directing')
  await expect(nolan).toContainText('2 movies in the catalog')
  await expect(nolan).toContainText('Added')
  await expect(page.getByText(/^\d+ person · pages loaded for \d+$/)).toBeVisible()
  await expect(nolan.getByRole('link')).toHaveAttribute('href', personPath(NOLAN))
  await expect(nolan.locator('img')).toHaveAttribute('src', '/api/images/w185/nolan.jpg')

  // A Russian name finds the same person, in any case and by a part of the name.
  await search.fill('НОЛАН')
  await expect(list.getByRole('listitem').filter({ hasText: 'Christopher Nolan' })).toHaveCount(1)
  await search.fill('Кристофер')
  await expect(list.getByRole('listitem')).toHaveCount(1)
  // A person with one movie, and no photo letters needed: the photo is there.
  await search.fill('Hathaway')
  await expect(list.getByRole('listitem')).toHaveCount(1)
  await expect(list.getByRole('listitem')).toContainText('1 movie in the catalog')

  await search.fill('nobody is called like this')
  await expect(page.getByText('Nobody found.')).toBeVisible()
})

test('a row opens the person, and the person’s page is then marked as loaded', async ({ page }) => {
  await open(page, INTERSTELLAR, INCEPTION)
  await page.goto('/catalog/people')
  await page.getByRole('searchbox', { name: 'Search people' }).fill('Cillian Murphy')
  const row = page.getByRole('list', { name: 'People' }).getByRole('listitem').filter({ hasText: 'Cillian Murphy' })
  await expect(row).toHaveCount(1)
  await row.getByRole('link').click()
  await expect(page).toHaveURL(/\/people\/\w+$/)
  await expect(page.getByRole('heading', { level: 1, name: 'Cillian Murphy' })).toBeVisible()

  // Back inside the app (no reload): the list is asked again, so the row already shows the change.
  await page.goBack()
  await expect(page).toHaveURL(/\/catalog\/people/)
  await page.getByRole('searchbox', { name: 'Search people' }).fill('Cillian Murphy')
  await expect(page.getByRole('list', { name: 'People' }).getByRole('listitem').filter({ hasText: 'Cillian Murphy' })).toContainText('page loaded')
  // Someone only known from credits (nothing opens Arrival's actors) has the other chip.
  await open(page, 329865)
  await page.goto('/catalog/people')
  await page.getByRole('searchbox', { name: 'Search people' }).fill('Tzi Ma')
  await expect(page.getByRole('list', { name: 'People' }).getByRole('listitem').filter({ hasText: 'Tzi Ma' })).toContainText('only from credits')
})

test('on a phone the numbers go under the name', async ({ page }) => {
  await open(page, INTERSTELLAR)
  await page.setViewportSize({ width: 390, height: 800 })
  await page.goto('/catalog/people')
  await page.getByRole('searchbox', { name: 'Search people' }).fill('Matthew McConaughey')
  const row = page.getByRole('list', { name: 'People' }).getByRole('listitem').first()
  await expect(row).toContainText('McConaughey')
  const name = (await row.getByText('Matthew McConaughey', { exact: true }).boundingBox())!
  const count = (await row.getByText('1 movie in the catalog').boundingBox())!
  expect(count.y).toBeGreaterThan(name.y + name.height - 1)
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(true)
})

test.describe('in Russian', () => {
  test.use({ locale: 'ru-RU' })

  test('the section, the names and the chips are in Russian', async ({ page }) => {
    await open(page, INTERSTELLAR)
    await page.goto('/catalog/people')
    await expect(page.getByRole('heading', { level: 1, name: 'Каталог · Люди' })).toBeVisible()
    await expect(page.getByRole('group', { name: 'Администрирование' }).getByRole('link', { name: /^Люди \d/ })).toHaveAttribute('aria-current', 'page')
    await expect(page.getByText(/^[\d\s  ]+ (человек|человека) · страницы загружены у [\d\s  ]+$/)).toBeVisible()
    const search = page.getByRole('searchbox', { name: 'Поиск по людям' })
    await expect(search).toHaveAttribute('placeholder', 'Имя на любом языке')

    // The Russian name first, the English one and the department under it.
    await search.fill('Кристофер Нолан')
    const list = page.getByRole('list', { name: 'Люди' })
    const row = list.getByRole('listitem').filter({ hasText: 'Кристофер Нолан' })
    await expect(row).toHaveCount(1)
    await expect(row).toContainText('Christopher Nolan · Режиссура')
    await expect(row).toContainText(/\d+ фильм(а|ов)? в каталоге/)
    await expect(row).toContainText(/страница загружена|только из титров/)
    await expect(row).toContainText('Добавлен')
    await search.fill('Hathaway')
    await expect(list.getByRole('listitem')).toHaveCount(1)
    await expect(list.getByRole('listitem')).toContainText('Энн Хэтэуэй')
    await search.fill('нет такого человека')
    await expect(page.getByText('Никого не нашлось.')).toBeVisible()
  })
})

test('regular users have no people tab', async ({ page }) => {
  await signInAs(page, 'searcher')
  await page.goto('/catalog/people')
  await expect(page).toHaveURL(/\/$/)
  await expect(page.getByRole('heading', { level: 1, name: 'My list' })).toBeVisible()
})
