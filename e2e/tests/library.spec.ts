import { expect, test, type Page } from '@playwright/test'
import { movieId, type AccountKey } from './env'
import { signInAs } from './fixtures'

// "My movies": status filter with counts, sorting, and the choice kept in the URL.
// A library belongs to its account, and tests run in parallel, so every test signs
// in as an account of its own (ACCOUNT_KEYS in env.ts) and adds the same five
// movies (see seed).

/**
 * Adds five movies in this order (so newest added first is Parasite … Interstellar):
 * Interstellar 2014 watched 9, Inception 2010 watched 9, Arrival 2016 plan,
 * Spirited Away 2001 dropped 7.5, Parasite 2019 plan.
 */
async function seed(page: Page, key: AccountKey) {
  await signInAs(page, key)
  const movies: [number, string, number | null][] = [
    [157336, 'completed', 9],
    [27205, 'completed', 9],
    [329865, 'planning', null],
    [129, 'dropped', 7.5],
    [496243, 'planning', null],
  ]
  for (const [tmdbId, status, rating] of movies) {
    const added = await page.request.post('/api/library?lang=en', { data: { id: movieId(tmdbId), status: 'planning' } })
    expect(added.status()).toBe(201)
    const { id } = (await added.json()) as { id: string }
    const patch = await page.request.patch(`/api/library/${id}`, { data: { status, rating } })
    expect(patch.status()).toBe(200)
  }
}

const NEWEST = ['Parasite', 'Spirited Away', 'Arrival', 'Inception', 'Interstellar']

const filters = (page: Page) => page.getByRole('group', { name: /^(Filter by status|Фильтр по статусу)$/ })
const sortSelect = (page: Page) => page.getByRole('combobox', { name: /^(Sort|Сортировка)$/ })
const cards = (page: Page) => page.getByRole('list', { name: /^(My movies|Мои фильмы)$/ }).getByRole('listitem')

/** The cards on the page, in order; each one starts with its title. */
const titles = (page: Page) => ({
  async toHaveText(want: string[]) {
    await expect(cards(page)).toHaveText(want.map((w) => new RegExp(`^${w}`)))
  },
})

test('shows the filter buttons with counts and the total', async ({ page }) => {
  await seed(page, 'libraryCounts')
  await page.goto('/movies')

  await expect(page.getByText('Movies: 5')).toBeVisible()
  const group = filters(page)
  await expect(group.getByRole('button')).toHaveText(['All5', 'Plan to watch2', 'Watching0', 'Watched2', 'Dropped1'])
  await expect(group.getByRole('button', { name: /^All/ })).toHaveAttribute('aria-pressed', 'true')
  await expect(group.getByRole('button', { name: /^Dropped/ })).toHaveAttribute('aria-pressed', 'false')
  await expect(sortSelect(page)).toHaveValue('added')
  await titles(page).toHaveText(NEWEST)
})

test('filters by status, counts stay the same, URL follows', async ({ page }) => {
  await seed(page, 'libraryFilter')
  await page.goto('/movies')

  await filters(page).getByRole('button', { name: /^Watched/ }).click()
  await expect(page).toHaveURL(/\/movies\?status=completed$/)
  await titles(page).toHaveText(['Inception', 'Interstellar'])
  await expect(filters(page).getByRole('button', { name: /^Watched/ })).toHaveAttribute('aria-pressed', 'true')
  await expect(filters(page).getByRole('button')).toHaveText(['All5', 'Plan to watch2', 'Watching0', 'Watched2', 'Dropped1'])
  await expect(page.getByText('Movies: 5')).toBeVisible()

  await filters(page).getByRole('button', { name: /^Plan to watch/ }).click()
  await titles(page).toHaveText(['Parasite', 'Arrival'])
  await filters(page).getByRole('button', { name: /^Dropped/ }).click()
  await titles(page).toHaveText(['Spirited Away'])
  await expect(page).toHaveURL(/\?status=dropped$/)

  // "All" is the default and leaves the URL.
  await filters(page).getByRole('button', { name: /^All/ }).click()
  await titles(page).toHaveText(NEWEST)
  await expect(page).toHaveURL(/\/movies$/)
})

test('sorts: by title, year and my rating', async ({ page }) => {
  await seed(page, 'librarySorts')
  await page.goto('/movies')

  await sortSelect(page).selectOption({ label: 'By title' })
  await expect(page).toHaveURL(/\/movies\?sort=title$/)
  await titles(page).toHaveText(['Arrival', 'Inception', 'Interstellar', 'Parasite', 'Spirited Away'])

  await sortSelect(page).selectOption({ label: 'By year' })
  await expect(page).toHaveURL(/\/movies\?sort=year$/)
  await titles(page).toHaveText(['Parasite', 'Arrival', 'Interstellar', 'Inception', 'Spirited Away'])

  // Equal ratings: the newer one first; unrated ones go last.
  await sortSelect(page).selectOption({ label: 'By my rating' })
  await expect(page).toHaveURL(/\/movies\?sort=rating$/)
  await titles(page).toHaveText(['Inception', 'Interstellar', 'Spirited Away', 'Parasite', 'Arrival'])

  await sortSelect(page).selectOption({ label: 'Recently added' })
  await expect(page).toHaveURL(/\/movies$/)
  await titles(page).toHaveText(NEWEST)
})

test('filter and sort work together and the URL holds both', async ({ page }) => {
  await seed(page, 'libraryBoth')
  await page.goto('/movies')
  await filters(page).getByRole('button', { name: /^Plan to watch/ }).click()
  await sortSelect(page).selectOption('title')
  await expect(page).toHaveURL(/\/movies\?status=planning&sort=title$/)
  await titles(page).toHaveText(['Arrival', 'Parasite'])
})

test('reload and a direct link keep the choice', async ({ page }) => {
  await seed(page, 'libraryReload')
  await page.goto('/movies?status=completed&sort=title')
  await titles(page).toHaveText(['Inception', 'Interstellar'])
  await expect(sortSelect(page)).toHaveValue('title')
  await expect(filters(page).getByRole('button', { name: /^Watched/ })).toHaveAttribute('aria-pressed', 'true')

  await page.reload()
  await titles(page).toHaveText(['Inception', 'Interstellar'])
  await expect(sortSelect(page)).toHaveValue('title')
  await expect(filters(page).getByRole('button', { name: /^Watched/ })).toHaveAttribute('aria-pressed', 'true')

  // Nonsense in the URL falls back to the defaults.
  await page.goto('/movies?status=bogus&sort=bogus')
  await titles(page).toHaveText(NEWEST)
  await expect(sortSelect(page)).toHaveValue('added')
})

test('Back returns to the previous filter', async ({ page }) => {
  await seed(page, 'libraryBack')
  await page.goto('/movies')
  await filters(page).getByRole('button', { name: /^Watched/ }).click()
  await filters(page).getByRole('button', { name: /^Dropped/ }).click()
  await titles(page).toHaveText(['Spirited Away'])

  await page.goBack()
  await expect(page).toHaveURL(/\?status=completed$/)
  await titles(page).toHaveText(['Inception', 'Interstellar'])
  await expect(filters(page).getByRole('button', { name: /^Watched/ })).toHaveAttribute('aria-pressed', 'true')
  await page.goBack()
  await expect(page).toHaveURL(/\/movies$/)
  await titles(page).toHaveText(NEWEST)
  await page.goForward()
  await titles(page).toHaveText(['Inception', 'Interstellar'])
})

test('a filter with no movies says so and keeps the filters', async ({ page }) => {
  await signInAs(page, 'libraryNothing')
  const added = await page.request.post('/api/library?lang=en', { data: { id: movieId(157336), status: 'planning' } })
  expect(added.status()).toBe(201)
  await page.goto('/movies')
  await expect(filters(page).getByRole('button')).toHaveText(['All1', 'Plan to watch1', 'Watching0', 'Watched0', 'Dropped0'])

  await filters(page).getByRole('button', { name: /^Watched/ }).click()
  await expect(page.getByText('Nothing here yet')).toBeVisible()
  await expect(cards(page)).toHaveCount(0)
  await expect(filters(page)).toBeVisible()
  await expect(sortSelect(page)).toBeVisible()
  await expect(page.getByText('Movies: 1')).toBeVisible()

  await filters(page).getByRole('button', { name: /^All/ }).click()
  await titles(page).toHaveText(['Interstellar'])
})

test('an empty list has no filters or sorting', async ({ page }) => {
  await signInAs(page, 'libraryEmpty')
  await page.goto('/movies')
  await expect(page.getByRole('heading', { name: 'Your library is empty' })).toBeVisible()
  await expect(filters(page)).toHaveCount(0)
  await expect(sortSelect(page)).toHaveCount(0)
})

test('changing a movie updates the counts and the filtered list', async ({ page }) => {
  await seed(page, 'libraryChange')
  await page.goto('/movies?status=dropped')
  await titles(page).toHaveText(['Spirited Away'])

  // Like a person: open the movie, change its status there, come back by the link
  // (no reload, so the list must be refreshed by the app itself).
  await page.getByRole('link', { name: /Spirited Away/ }).click()
  const mine = page.getByRole('region', { name: 'Mine' })
  const saved = page.waitForResponse((r) => r.request().method() === 'PATCH' && r.ok())
  await mine.getByRole('button', { name: /^Status / }).click()
  await mine.getByRole('listbox', { name: 'Status' }).getByRole('option', { name: /^Watched/ }).click()
  await saved
  await page.getByRole('group', { name: 'Library' }).getByRole('link', { name: 'Movies' }).click()
  await filters(page).getByRole('button', { name: /^Dropped/ }).click()
  await expect(page.getByText('Nothing here yet')).toBeVisible()
  await expect(filters(page).getByRole('button')).toHaveText(['All5', 'Plan to watch2', 'Watching0', 'Watched3', 'Dropped0'])
})

test('a movie set to Watching shows under the Watching filter, and can be taken off it', async ({ page }) => {
  await signInAs(page, 'libraryWatching')
  const added = await page.request.post('/api/library?lang=en', { data: { id: movieId(157336), status: 'planning' } })
  expect(added.status()).toBe(201)
  await page.goto(`/movies/${movieId(157336)}`)
  const mine = page.getByRole('region', { name: 'Mine' })
  const status = mine.getByRole('button', { name: /^Status / })
  const pick = async (name: RegExp) => {
    const saved = page.waitForResponse((r) => r.request().method() === 'PATCH' && r.ok())
    await status.click()
    await mine.getByRole('listbox', { name: 'Status' }).getByRole('option', { name }).click()
    await saved
  }
  await pick(/^Watching/)
  await expect(status).toContainText('Watching')

  await page.goto('/movies')
  await expect(filters(page).getByRole('button')).toHaveText(['All1', 'Plan to watch0', 'Watching1', 'Watched0', 'Dropped0'])
  await filters(page).getByRole('button', { name: /^Watching/ }).click()
  await expect(page).toHaveURL(/\?status=watching$/)
  await titles(page).toHaveText(['Interstellar'])

  await page.goto(`/movies/${movieId(157336)}`)
  await pick(/^Watched/)
  await page.goto('/movies?status=watching')
  await expect(page.getByText('Nothing here yet')).toBeVisible()
})

test('in Russian: labels and title order', async ({ page }) => {
  await seed(page, 'libraryRussian')
  expect((await page.request.patch('/api/me', { data: { locale: 'ru' } })).status()).toBe(200)
  await page.goto('/movies')

  await expect(page.getByText('Фильмов: 5')).toBeVisible()
  await expect(page.getByRole('group', { name: 'Фильтр по статусу' })).toBeVisible()
  await expect(filters(page).getByRole('button')).toHaveText(['Все5', 'Хочу посмотреть2', 'Смотрю0', 'Просмотрено2', 'Брошено1'])
  await expect(page.getByLabel('Сортировка')).toBeVisible()
  await expect(sortSelect(page).locator('option')).toHaveText(['Недавно добавленные', 'По названию', 'По году', 'По моей оценке'])

  await sortSelect(page).selectOption({ label: 'По названию' })
  await titles(page).toHaveText(['Интерстеллар', 'Начало', 'Паразиты', 'Прибытие', 'Унесённые призраками'])

  await filters(page).getByRole('button', { name: /^Брошено/ }).click()
  await expect(page).toHaveURL(/\/movies\?status=dropped&sort=title$/)
  await titles(page).toHaveText(['Унесённые призраками'])
  await filters(page).getByRole('button', { name: /^Просмотрено/ }).click()
  await filters(page).getByRole('button', { name: /^Хочу/ }).click()
  await titles(page).toHaveText(['Паразиты', 'Прибытие'])
})

test('on a narrow phone screen the controls wrap without page scroll', async ({ page }) => {
  await seed(page, 'libraryNarrow')
  await page.setViewportSize({ width: 360, height: 740 })
  await page.goto('/movies')
  await expect(filters(page)).toBeVisible()
  const overflow = await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth)
  expect(overflow).toBeLessThanOrEqual(0)
})

test('while a new filter loads, the old selection is not shown under it', async ({ page }) => {
  await seed(page, 'libraryLoading')
  await page.goto('/movies')
  await expect(cards(page)).toHaveCount(5)
  let release!: () => void
  const gate = new Promise<void>((resolve) => (release = resolve))
  await page.route('**/api/library?*status=completed*', async (route) => {
    await gate
    await route.continue()
  })
  await filters(page).getByRole('button', { name: /^Watched/ }).click()
  await expect(page.getByText('Loading…')).toBeVisible()
  await expect(page.getByRole('list', { name: 'My movies' })).toHaveCount(0)
  release()
  await expect(page.getByText('Loading…')).toHaveCount(0)
  await expect(page.getByRole('list', { name: 'My movies' })).toBeVisible()
})

