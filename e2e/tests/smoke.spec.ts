import { expect, test } from './fixtures'

// Skeleton checks: the built UI is served, talks to the API, and the
// language/theme switches work. Feature tests go in their own spec files.

test('home page shows the app and a healthy server', async ({ page }) => {
  await page.goto('/')
  await expect(page.getByRole('heading', { name: 'Framepage' })).toBeVisible()
  const status = page.getByTestId('server-status')
  await expect(status).toHaveAttribute('data-state', 'ok')
  await expect(status).toContainText('Server is running')
})

test('language switch translates the UI and is remembered', async ({ page }) => {
  await page.goto('/')
  await page.getByTestId('locale-select').selectOption('ru')
  await expect(page.getByTestId('server-status')).toContainText('Сервер работает')
  await expect(page.locator('html')).toHaveAttribute('lang', 'ru')

  await page.reload()
  await expect(page.getByTestId('server-status')).toContainText('Сервер работает')
})

test('browser language picks Russian by default', async ({ browser }) => {
  const context = await browser.newContext({ locale: 'ru-RU' })
  const page = await context.newPage()
  await page.goto('/')
  await expect(page.getByTestId('server-status')).toContainText('Сервер работает')
  await context.close()
})

test('theme switch sets and clears data-theme', async ({ page }) => {
  await page.goto('/')
  const html = page.locator('html')
  await page.getByTestId('theme-select').selectOption('dark')
  await expect(html).toHaveAttribute('data-theme', 'dark')
  await page.getByTestId('theme-select').selectOption('light')
  await expect(html).toHaveAttribute('data-theme', 'light')
  await page.getByTestId('theme-select').selectOption('system')
  await expect(html).not.toHaveAttribute('data-theme', /.*/)
})

test('deep links load the app (client-side routing fallback)', async ({ page }) => {
  await page.goto('/movies/157336')
  await expect(page.getByRole('heading', { name: 'Framepage' })).toBeVisible()
})

test('API answers on the same origin', async ({ api }) => {
  const res = await api.get('/api/health')
  expect(res.ok()).toBeTruthy()
  expect(await res.json()).toMatchObject({ status: 'ok' })
})
