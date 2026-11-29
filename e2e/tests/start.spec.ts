import { expect, test, type Page } from '@playwright/test'

// The start page: the server status, the language and the theme.
// Tests start signed in as the administrator (see global.setup.ts).

const status = (page: Page) => page.getByTestId('server-status')
const language = (page: Page) => page.getByRole('combobox', { name: /Language|Язык/ })
const theme = (page: Page) => page.getByRole('combobox', { name: /Theme|Тема/ })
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

test('switching to Russian changes the texts and stays after a reload', async ({ page }) => {
  await page.goto('/')
  await expect(html(page)).toHaveAttribute('lang', 'en')
  await language(page).selectOption('ru')

  await expect(html(page)).toHaveAttribute('lang', 'ru')
  await expect(page.getByText('Ваш собственный журнал всего, что вы смотрите и читаете')).toBeVisible()
  await expect(status(page)).toHaveText(/^Сервер работает · версия \S+$/)
  await expect(language(page)).toHaveValue('ru')
  await expect(theme(page).locator('option')).toHaveText(['Как в системе', 'Светлая', 'Тёмная'])

  await page.reload()
  await expect(html(page)).toHaveAttribute('lang', 'ru')
  await expect(status(page)).toHaveText(/^Сервер работает/)

  await language(page).selectOption('en')
  await expect(status(page)).toHaveText(/^Server is up/)
})

test.describe('with a Russian browser', () => {
  test.use({ locale: 'ru-RU' })

  test('the interface starts in Russian', async ({ page }) => {
    await page.goto('/')
    await expect(html(page)).toHaveAttribute('lang', 'ru')
    await expect(language(page)).toHaveValue('ru')
    await expect(status(page)).toHaveText(/^Сервер работает/)
  })
})

test('the theme switches colors and stays after a reload', async ({ page }) => {
  await page.goto('/')
  const background = () => html(page).evaluate((el) => getComputedStyle(el).backgroundColor)

  // System theme: no data-theme; the browser here prefers light.
  await expect(theme(page)).toHaveValue('system')
  await expect(html(page)).not.toHaveAttribute('data-theme')
  const light = await background()

  await theme(page).selectOption('dark')
  await expect(html(page)).toHaveAttribute('data-theme', 'dark')
  expect(await background()).not.toBe(light)

  await page.reload()
  await expect(theme(page)).toHaveValue('dark')
  await expect(html(page)).toHaveAttribute('data-theme', 'dark')

  await theme(page).selectOption('system')
  await expect(html(page)).not.toHaveAttribute('data-theme')
  expect(await background()).toBe(light)
})

test.describe('with a dark system theme', () => {
  test.use({ colorScheme: 'dark' })

  test('"System" follows it, "Light" overrides it', async ({ page }) => {
    await page.goto('/')
    const background = () => html(page).evaluate((el) => getComputedStyle(el).backgroundColor)
    const dark = await background()

    await theme(page).selectOption('light')
    expect(await background()).not.toBe(dark)
    await theme(page).selectOption('system')
    expect(await background()).toBe(dark)
  })
})

// The saved theme is applied by a small script in index.html before anything is
// drawn: even with the app's own code blocked, the page already has it.
test('the saved theme is applied before the app loads', async ({ page }) => {
  await page.addInitScript(() => localStorage.setItem('framepage.theme', 'dark'))
  await page.route('**/assets/*.js', (route) => route.abort())
  await page.goto('/')
  await expect(html(page)).toHaveAttribute('data-theme', 'dark')
})
