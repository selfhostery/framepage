import { expect, test, type Page } from '@playwright/test'
import { SIGNED_OUT, account, movieId, moviePath, seriesPath, type AccountKey } from './env'
import { gotoMovie, signInAs } from './fixtures'

// Categories of titles (docs/title-categories.md): live action, animation, anime and
// documentary. The fake TMDB has one movie of each: Inception (live action),
// Spirited Away (anime), Aladdin (animation), Free Solo (documentary) and Waltz
// with Bashir (animation and documentary). Tests start as the shared
// administrator; libraries belong to their accounts, so the library tests sign in as
// accounts of their own. The administrator's edit changes Parasite only, which
// no other test looks at the categories of, and puts it back.

const categoryFilter = (page: Page) => page.getByRole('group', { name: /^(Filter by category|Фильтр по категории)$/ })
const statusFilter = (page: Page) => page.getByRole('group', { name: 'Filter by status' })
const cards = (page: Page) => page.getByRole('list', { name: 'My movies' }).getByRole('listitem')
const seriesIdOf = (tmdbId: number) => seriesPath(tmdbId).split('/').pop() ?? ''

async function addAll(page: Page, key: AccountKey, ids: string[]) {
  await signInAs(page, key)
  for (const id of ids) {
    const res = await page.request.post('/api/library?lang=en', { data: { id, status: 'planning' } })
    // 200: already there, from an earlier run on a stand still up.
    expect([200, 201], await res.text()).toContain(res.status())
  }
}

test('My movies filters by category, and the status counts follow the category', async ({ page }) => {
  // Added in this order, so newest first is Waltz with Bashir … Inception.
  await addAll(page, 'categoriesList', [27205, 129, 812, 515042, 8885].map(movieId))
  const done = await page.request.patch(`/api/library/${movieId(812)}`, { data: { status: 'completed' } })
  expect(done.status()).toBe(200)
  await page.goto('/movies')

  await expect(categoryFilter(page).getByRole('button')).toHaveText(['All5', 'Live action1', 'Animation2', 'Anime1', 'Documentary2'])
  await expect(categoryFilter(page).getByRole('button', { name: /^All/ })).toHaveAttribute('aria-pressed', 'true')

  await categoryFilter(page).getByRole('button', { name: /^Animation/ }).click()
  await expect(page).toHaveURL(/\/movies\?category=animation$/)
  await expect(cards(page)).toHaveText([/^Waltz with Bashir/, /^Aladdin/])
  await expect(statusFilter(page).getByRole('button')).toHaveText(['All2', 'Plan to watch1', 'Watching0', 'Watched1', 'Dropped0'])
  // The category counts stay those of the whole list.
  await expect(categoryFilter(page).getByRole('button')).toHaveText(['All5', 'Live action1', 'Animation2', 'Anime1', 'Documentary2'])

  // The status filter works inside the category, and both are kept in the address.
  await statusFilter(page).getByRole('button', { name: /^Watched/ }).click()
  await expect(page).toHaveURL(/\/movies\?category=animation&status=completed$/)
  await expect(cards(page)).toHaveText([/^Aladdin/])
  await page.reload()
  await expect(cards(page)).toHaveText([/^Aladdin/])

  // A new category starts from every status.
  await categoryFilter(page).getByRole('button', { name: /^Documentary/ }).click()
  await expect(page).toHaveURL(/\/movies\?category=documentary$/)
  await expect(cards(page)).toHaveText([/^Waltz with Bashir/, /^Free Solo/])
  await categoryFilter(page).getByRole('button', { name: /^Anime/ }).click()
  await expect(cards(page)).toHaveText([/^Spirited Away/])

  await page.goBack()
  await expect(cards(page)).toHaveText([/^Waltz with Bashir/, /^Free Solo/])
  await categoryFilter(page).getByRole('button', { name: /^All/ }).click()
  await expect(page).toHaveURL(/\/movies$/)
  await expect(cards(page)).toHaveCount(5)
})

test('My series: a category with nothing in it is not an empty list', async ({ page }) => {
  await addAll(page, 'categoriesSeries', [seriesIdOf(1429)]) // Attack on Titan: anime
  await page.goto('/series')

  await expect(categoryFilter(page).getByRole('button')).toHaveText(['All1', 'Live action0', 'Animation0', 'Anime1', 'Documentary0'])
  await categoryFilter(page).getByRole('button', { name: /^Animation/ }).click()
  await expect(page).toHaveURL(/\/series\?category=animation$/)
  await expect(page.getByText('Nothing in this category in your library yet')).toBeVisible()
  // The filters stay, so another category is one click away.
  await categoryFilter(page).getByRole('button', { name: /^Anime/ }).click()
  await expect(page.getByRole('list', { name: 'My series' }).getByRole('listitem')).toHaveText([/^Attack on Titan/])
})

test.describe('a user', () => {
  test.use({ storageState: SIGNED_OUT })

  test('sees the categories on a page, but no way to change them', async ({ page }) => {
    const a = account('categoriesUser')
    const res = await page.request.post('/api/auth/login', { data: a })
    expect(res.status()).toBe(200)

    await gotoMovie(page, 8885)
    await expect(page.getByRole('heading', { level: 1, name: 'Waltz with Bashir' })).toBeVisible()
    await expect(page.getByRole('list', { name: 'Category' }).getByRole('listitem')).toHaveText(['Animation', 'Documentary'])
    await expect(page.getByRole('button', { name: 'Edit categories' })).toHaveCount(0)

    // Live action alone is the ordinary case: no label.
    await gotoMovie(page, 27205)
    await expect(page.getByRole('heading', { level: 1, name: 'Inception' })).toBeVisible()
    await expect(page.getByRole('list', { name: 'Category' })).toHaveCount(0)

    // A series too.
    await page.goto(seriesPath(1429))
    await expect(page.getByRole('heading', { level: 1, name: 'Attack on Titan' })).toBeVisible()
    await expect(page.getByRole('list', { name: 'Category' }).getByRole('listitem')).toHaveText(['Anime'])
  })
})

test('the administrator sets the categories by hand and puts them back', async ({ page }) => {
  await gotoMovie(page, 496243) // Parasite: live action by the rule
  await expect(page.getByRole('heading', { level: 1, name: 'Parasite' })).toBeVisible()
  await expect(page.getByRole('list', { name: 'Category' })).toHaveCount(0)

  await page.getByRole('button', { name: 'Edit categories' }).click()
  const dialog = page.getByRole('dialog', { name: 'Categories' })
  await expect(dialog).toContainText('Set automatically from the genres and the original language.')
  await expect(dialog.getByRole('checkbox', { name: /^Live action/ })).toBeChecked()

  // Nothing chosen can't be saved.
  await dialog.getByRole('checkbox', { name: /^Live action/ }).uncheck()
  await expect(dialog.getByRole('alert')).toHaveText('Choose at least one category.')
  await expect(dialog.getByRole('button', { name: 'Save' })).toBeDisabled()

  await dialog.getByRole('checkbox', { name: /^Animation/ }).check()
  await dialog.getByRole('checkbox', { name: /^Live action/ }).check()
  await dialog.getByRole('button', { name: 'Save' }).click()
  await expect(dialog).toBeHidden()
  await expect(page.getByRole('status')).toContainText('Categories saved')
  await expect(page.getByRole('list', { name: 'Category' }).getByRole('listitem')).toHaveText(['Animation'])
  await expect(page.getByText('Categories set by hand')).toBeVisible()

  // Kept after a reload, and the catalog shows it too.
  await page.reload()
  await expect(page.getByRole('list', { name: 'Category' }).getByRole('listitem')).toHaveText(['Animation'])
  await page.goto('/catalog')
  await categoryFilter(page).getByRole('button', { name: 'Animation' }).click()
  await expect(page.getByRole('list', { name: 'Catalog' }).getByRole('listitem').filter({ hasText: 'Parasite' })).toBeVisible()

  // Back to automatic.
  await page.goto(moviePath(496243))
  await page.getByRole('button', { name: 'Edit categories' }).click()
  await expect(dialog).toContainText('Set by hand: updates from TMDB keep them.')
  await dialog.getByRole('button', { name: 'Back to automatic' }).click()
  await expect(dialog).toBeHidden()
  await expect(page.getByRole('status')).toContainText('Categories are set automatically again')
  await expect(page.getByRole('list', { name: 'Category' })).toHaveCount(0)
  await expect(page.getByText('Categories set by hand')).toHaveCount(0)
})

test('the edit is a bottom sheet on a phone', async ({ page }) => {
  await page.setViewportSize({ width: 390, height: 844 })
  await gotoMovie(page, 515042) // Free Solo
  await page.getByRole('button', { name: 'Edit categories' }).click()
  const dialog = page.getByRole('dialog', { name: 'Categories' })
  await expect(dialog.getByRole('checkbox', { name: /^Documentary/ })).toBeChecked()
  // At the bottom of the screen once it has slid in.
  await expect.poll(async () => {
    const box = await dialog.boundingBox()
    return box && Math.round(box.y + box.height)
  }).toBe(844)
  await dialog.getByRole('button', { name: 'Cancel' }).click()
  await expect(dialog).toBeHidden()
  await expect(page.getByRole('list', { name: 'Category' }).getByRole('listitem')).toHaveText(['Documentary'])
})

test('the administrator filters the catalog by category', async ({ page }) => {
  for (const id of [27205, 515042, 8885]) {
    const res = await page.request.get(`/api/movies/${movieId(id)}?lang=en`)
    expect(res.status()).toBe(200)
  }
  await page.goto('/catalog')
  const rows = page.getByRole('list', { name: 'Catalog' }).getByRole('listitem')
  await expect(rows.filter({ hasText: 'Inception' })).toBeVisible()

  await categoryFilter(page).getByRole('button', { name: 'Documentary' }).click()
  await expect(rows.filter({ hasText: 'Free Solo' })).toBeVisible()
  await expect(rows.filter({ hasText: 'Waltz with Bashir' })).toContainText('AnimationDocumentary')
  await expect(rows.filter({ hasText: 'Inception' })).toHaveCount(0)

  // Series have their own filter.
  const opened = await page.request.get(`/api/series/${seriesIdOf(456)}?lang=en`)
  expect(opened.status()).toBe(200)
  await page.goto('/catalog/series')
  await categoryFilter(page).getByRole('button', { name: 'Animation' }).click()
  await expect(rows.filter({ hasText: 'The Simpsons' })).toBeVisible()
  await expect(rows.filter({ hasText: 'Severance' })).toHaveCount(0)
})

// The filter scrolls sideways on a phone; the chosen category must be in view.
const chipInView = (page: Page, name: RegExp) =>
  categoryFilter(page)
    .getByRole('button', { name })
    .evaluate((el) => {
      const box = el.getBoundingClientRect()
      const bar = (el.closest('[role=group]')?.parentElement as HTMLElement).getBoundingClientRect()
      return box.left >= bar.left - 1 && box.right <= bar.right + 1
    })

test('on a phone the chosen category is scrolled into view', async ({ page }) => {
  await addAll(page, 'categoriesChips', [27205, 8885].map(movieId))
  for (const width of [360, 390]) {
    await page.setViewportSize({ width, height: 800 })
    expect((await page.request.patch('/api/me', { data: { locale: 'en' } })).status()).toBe(200)

    // Opened by a link with the last category.
    await page.goto('/movies?category=documentary')
    await expect(categoryFilter(page).getByRole('button', { name: /^Documentary/ })).toHaveAttribute('aria-pressed', 'true')
    await expect.poll(() => chipInView(page, /^Documentary/)).toBe(true)
    expect(await page.evaluate(() => Math.round(window.scrollY))).toBe(0)

    // Choosing the first one brings the bar back; Back shows the last one again.
    await categoryFilter(page).getByRole('button', { name: /^All/ }).click()
    // The click scrolls the chip into view by itself: the choice is waited for, or Back would undo a choice not yet drawn.
    await expect(categoryFilter(page).getByRole('button', { name: /^All/ })).toHaveAttribute('aria-pressed', 'true')
    await expect.poll(() => chipInView(page, /^All/)).toBe(true)
    await page.goBack()
    await expect.poll(() => chipInView(page, /^Documentary/)).toBe(true)

    // Russian labels are longer.
    expect((await page.request.patch('/api/me', { data: { locale: 'ru' } })).status()).toBe(200)
    await page.goto('/movies?category=documentary')
    await expect(categoryFilter(page).getByRole('button', { name: /^Документальное|^Документальные/ })).toHaveAttribute('aria-pressed', 'true')
    await expect.poll(() => chipInView(page, /^Документальн/)).toBe(true)
  }
  // A wide window made narrow keeps the chosen one in view.
  await page.setViewportSize({ width: 1280, height: 800 })
  await page.goto('/movies?category=documentary')
  await expect(categoryFilter(page).getByRole('button', { name: /^Документальн/ })).toHaveAttribute('aria-pressed', 'true')
  await page.setViewportSize({ width: 360, height: 800 })
  await expect.poll(() => chipInView(page, /^Документальн/)).toBe(true)
})
