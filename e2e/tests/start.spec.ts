import { expect, test, type Page } from '@playwright/test'

// The start page and the app around it. Language and theme live in the settings (settings.spec.ts).
// Tests start signed in as the administrator (see global.setup.ts).

const status = (page: Page) => page.getByTestId('server-status')
const html = (page: Page) => page.locator('html')

test('shows that the server is up, with its version', async ({ page }) => {
  await page.goto('/')
  await expect(page).toHaveTitle('Framepage')
  await expect(page.getByRole('heading', { level: 1, name: 'Framepage' })).toBeVisible()
  await expect(status(page)).toHaveAttribute('data-state', 'ok')
  await expect(status(page)).toHaveText(/^Server is up · version \S+$/)
})

test('says so when the server does not answer', async ({ page }) => {
  await page.route('**/api/health', (route) =>
    route.fulfill({ status: 503, json: { error: { code: 'db_unavailable', message: 'database is not available' } } }),
  )
  await page.goto('/')
  await expect(status(page)).toHaveAttribute('data-state', 'down')
  await expect(status(page)).toHaveText('Server is not answering')
})

test('an address the app does not have leads to the start page', async ({ page }) => {
  await page.goto('/movies/157336')
  await expect(page.getByRole('heading', { level: 1, name: 'Framepage' })).toBeVisible()
  await expect(page).toHaveURL('/')
})

test.describe('with a Russian browser', () => {
  test.use({ locale: 'ru-RU' })

  // The administrator has not chosen a language, so the browser's one is used.
  test('the interface starts in Russian', async ({ page }) => {
    await page.goto('/')
    await expect(html(page)).toHaveAttribute('lang', 'ru')
    await expect(status(page)).toHaveText(/^Сервер работает/)
  })
})

test('language and theme are not in the page header any more: they are in the settings', async ({ page }) => {
  await page.goto('/')
  await expect(status(page)).toBeVisible()
  await expect(page.getByRole('combobox')).toHaveCount(0)
  await expect(page.getByRole('radio')).toHaveCount(0)
})

// The saved theme is applied by a small script in index.html before anything is
// drawn: even with the app's own code blocked, the page already has it.
test('the saved theme is applied before the app loads', async ({ page }) => {
  await page.addInitScript(() => localStorage.setItem('framepage.theme', 'dark'))
  await page.route('**/assets/*.js', (route) => route.abort())
  await page.goto('/')
  await expect(html(page)).toHaveAttribute('data-theme', 'dark')
})
