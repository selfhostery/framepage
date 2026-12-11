import { expect, test, type Page } from '@playwright/test'
import { SIGNED_OUT } from './env'

// My movies (and the start page, Home, it grew out of) and the app around it. Language and theme live in the
// settings (settings.spec.ts); search and adding movies are in search.spec.ts.
// Tests start signed in as the administrator (see global.setup.ts). The
// administrator's library is never filled by any test, so it is empty here.

const html = (page: Page) => page.locator('html')
const heading = (page: Page) => page.getByRole('heading', { level: 1, name: 'My movies' })

test('the start page is my movies, empty until a movie is added', async ({ page }) => {
  await page.goto('/movies')
  await expect(page).toHaveTitle('Framepage')
  await expect(heading(page)).toBeVisible()
  await expect(page.getByRole('heading', { name: 'Your library is empty' })).toBeVisible()
  await expect(page.getByText('Find a movie with the search at the top and add it to your library.')).toBeVisible()
  // The shell: the brand, the search field, Movies (my movies) in the sidebar and the account menu.
  await expect(page.getByRole('link', { name: 'Framepage', exact: true })).toBeVisible()
  await expect(page.getByRole('combobox', { name: 'Search movies' })).toBeVisible()
  await expect(page.getByRole('group', { name: 'Library' }).getByRole('link', { name: 'Movies' })).toBeVisible()
  await expect(page.getByRole('button', { name: 'Account menu' })).toBeVisible()
})

test('the server answers health checks, and tells its version only to a signed-in user', async ({ page, playwright, baseURL }) => {
  const signedIn = await page.request.get('/api/health')
  expect(signedIn.status()).toBe(200)
  const body = (await signedIn.json()) as { status: string; version: string | null }
  expect(body.status).toBe('ok')
  expect(typeof body.version).toBe('string')

  const anonymous = await playwright.request.newContext({ baseURL, storageState: SIGNED_OUT })
  try {
    const res = await anonymous.get('/api/health')
    expect(res.status()).toBe(200)
    expect(await res.json()).toEqual({ status: 'ok', version: null })
  } finally {
    await anonymous.dispose()
  }
})

test('says so when the list cannot be loaded', async ({ page }) => {
  await page.route('**/api/library?*', (route) =>
    route.fulfill({ status: 500, json: { error: { code: 'internal', message: 'internal server error' } } }),
  )
  await page.goto('/movies')
  await expect(heading(page)).toBeVisible()
  await expect(page.getByRole('alert')).toHaveText('Something went wrong. Try again.')
  await expect(page.getByRole('heading', { name: 'Your library is empty' })).toHaveCount(0)
})

test('shows that the list is loading, not an empty list', async ({ page }) => {
  let release!: () => void
  const gate = new Promise<void>((resolve) => (release = resolve))
  await page.route('**/api/library?*', async (route) => {
    await gate
    await route.continue()
  })
  await page.goto('/movies')
  await expect(heading(page)).toBeVisible()
  await expect(page.getByText('Loading…')).toBeVisible()
  await expect(page.getByRole('heading', { name: 'Your library is empty' })).toHaveCount(0)
  release()
  await expect(page.getByRole('heading', { name: 'Your library is empty' })).toBeVisible()
  await expect(page.getByText('Loading…')).toHaveCount(0)
})

test('an address the app does not have leads to the start page', async ({ page }) => {
  await page.goto('/no/such/page')
  await expect(page.getByRole('heading', { level: 1, name: 'Home' })).toBeVisible()
  await expect(page).toHaveURL('/')
})

test.describe('with a Russian browser', () => {
  test.use({ locale: 'ru-RU' })

  // The administrator has not chosen a language, so the browser's one is used.
  test('the interface starts in Russian', async ({ page }) => {
    await page.goto('/movies')
    await expect(html(page)).toHaveAttribute('lang', 'ru')
    await expect(page.getByRole('heading', { level: 1, name: 'Мои фильмы' })).toBeVisible()
    await expect(page.getByRole('heading', { name: 'Библиотека пока пуста' })).toBeVisible()
    await expect(page.getByRole('combobox', { name: 'Поиск фильмов' })).toBeVisible()
  })
})

test('language and theme are not in the page header any more: they are in the settings', async ({ page }) => {
  await page.goto('/movies')
  await expect(heading(page)).toBeVisible()
  // The only combobox is the search field.
  await expect(page.getByRole('combobox')).toHaveCount(1)
  await expect(page.locator('select')).toHaveCount(0)
  await expect(page.getByRole('radio')).toHaveCount(0)
})

// The saved theme is applied by a small script in index.html before anything is
// drawn: even with the app's own code blocked, the page already has it.
test('the saved theme is applied before the app loads', async ({ page }) => {
  await page.addInitScript(() => localStorage.setItem('framepage.theme', 'dark'))
  await page.route('**/assets/*.js', (route) => route.abort())
  await page.goto('/movies')
  await expect(html(page)).toHaveAttribute('data-theme', 'dark')
})
