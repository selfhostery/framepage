import { expect, test, type Page } from '@playwright/test'
import { movieId } from './env'
import { gotoMovie, signInAs } from './fixtures'

// Scroll on navigation (web/src/components/ScrollManager.tsx): a link opens a page at the top,
// Back brings the earlier position back, a change of the query alone (a filter) keeps the position.

const INCEPTION = 27205
const INTERSTELLAR = 157336

const scrollY = (page: Page) => page.evaluate(() => Math.round(window.scrollY))

test('a link opens the page at the top; Back restores the position', async ({ page }) => {
  await page.setViewportSize({ width: 1280, height: 400 })
  await signInAs(page, 'scrollPages')
  expect((await page.request.patch('/api/me', { data: { locale: 'en' } })).status()).toBe(200)
  await gotoMovie(page, INCEPTION)

  const link = page.getByRole('region', { name: 'Stargazers Collection' }).getByRole('link', { name: /Interstellar/ }).first()
  await link.scrollIntoViewIfNeeded()
  await expect.poll(() => scrollY(page)).toBeGreaterThan(100)
  const before = await scrollY(page)
  // The position is noted a moment after scrolling stops.
  await page.waitForTimeout(300)

  await link.click()
  await expect(page).toHaveURL(new RegExp(`/movies/${movieId(INTERSTELLAR)}$`))
  await expect(page.getByRole('heading', { level: 1, name: 'Interstellar' })).toBeVisible()
  expect(await scrollY(page)).toBe(0)

  await page.goBack()
  await expect(page).toHaveURL(new RegExp(`/movies/${movieId(INCEPTION)}$`))
  await expect.poll(async () => Math.abs((await scrollY(page)) - before)).toBeLessThanOrEqual(5)
})

test('changing the list filter keeps the scroll position', async ({ page }) => {
  await page.setViewportSize({ width: 1280, height: 300 })
  await signInAs(page, 'scrollFilter')
  expect((await page.request.patch('/api/me', { data: { locale: 'en' } })).status()).toBe(200)
  for (const [tmdb, status] of [[INCEPTION, 'completed'], [INTERSTELLAR, 'planning']] as const) {
    const res = await page.request.post('/api/library?lang=en', { data: { id: movieId(tmdb), status } })
    expect(res.status(), await res.text()).toBe(201)
  }
  await page.goto('/movies')
  const filter = page.getByRole('group', { name: 'Filter by status' })
  await expect(filter).toBeVisible()
  await page.evaluate(() => window.scrollTo(0, 40))
  await expect.poll(() => scrollY(page)).toBe(40)

  await filter.getByRole('button', { name: /Watched/ }).click()
  await expect(page).toHaveURL(/status=completed/)
  expect(await scrollY(page)).toBe(40)
})

test('on a slow connection the position is held while the data arrives', async ({ page }) => {
  await page.setViewportSize({ width: 1280, height: 400 })
  await signInAs(page, 'scrollSlow')
  expect((await page.request.patch('/api/me', { data: { locale: 'en' } })).status()).toBe(200)
  await gotoMovie(page, INCEPTION)

  const link = page.getByRole('region', { name: 'Stargazers Collection' }).getByRole('link', { name: /Interstellar/ }).first()
  await link.scrollIntoViewIfNeeded()
  await expect.poll(() => scrollY(page)).toBeGreaterThan(100)
  const before = await scrollY(page)
  await page.waitForTimeout(300)

  // The page's data comes late: the page is short at first and grows when it arrives.
  await page.route(/\/api\/movies\//, async (route) => {
    await new Promise((resolve) => setTimeout(resolve, 1200))
    await route.continue()
  })
  await page.reload()
  await expect(page.getByRole('region', { name: 'Stargazers Collection' })).toBeVisible()
  // Wait past the growth of the page: the position must not slide when the data lands.
  await page.waitForTimeout(1500)
  expect(Math.abs((await scrollY(page)) - before)).toBeLessThanOrEqual(5)
})

test('scrolling by hand (a key) while the position is being restored cancels the restore', async ({ page }) => {
  await page.setViewportSize({ width: 1280, height: 400 })
  await signInAs(page, 'scrollKeys')
  expect((await page.request.patch('/api/me', { data: { locale: 'en' } })).status()).toBe(200)
  await gotoMovie(page, INCEPTION)

  const link = page.getByRole('region', { name: 'Stargazers Collection' }).getByRole('link', { name: /Interstellar/ }).first()
  await link.scrollIntoViewIfNeeded()
  await expect.poll(() => scrollY(page)).toBeGreaterThan(100)
  await page.waitForTimeout(300)

  await page.route(/\/api\/movies\//, async (route) => {
    await new Promise((resolve) => setTimeout(resolve, 1200))
    await route.continue()
  })
  await page.reload()
  // The page is still waiting for its data and the restore is waiting with it: a key takes over.
  await expect(page.getByRole('navigation', { name: 'Main navigation' })).toBeVisible()
  await page.keyboard.press('Home')
  await expect(page.getByRole('region', { name: 'Stargazers Collection' })).toBeVisible()
  await page.waitForTimeout(1000)
  expect(await scrollY(page)).toBe(0)
})
