import { expect, test, type Page } from '@playwright/test'
import { ADMIN, SIGNED_OUT } from './env'
import { signInWithForm, startOwnSession } from './fixtures'

// Sign in, sign out and the guard around the app. Tests start signed in as the
// shared administrator (see global.setup.ts); the ones that need a visitor say so.

const start = (page: Page) => page.getByRole('heading', { level: 1, name: 'Framepage' })

test.describe('signed out', () => {
  test.use({ storageState: SIGNED_OUT })

  test('visitors are sent to the sign-in page, and it remembers where they wanted to go', async ({ page }) => {
    await page.goto('/some/page?x=1')
    await expect(page.getByRole('heading', { name: 'Sign in' })).toBeVisible()
    await expect(page).toHaveURL(/\/login\?next=%2Fsome%2Fpage%3Fx%3D1$/)

    await page.goto('/')
    await expect(page).toHaveURL(/\/login\?next=%2F$/)
  })

  test('there is no registration link yet', async ({ page }) => {
    await page.goto('/login')
    await expect(page.getByRole('link')).toHaveCount(0)
  })

  test('wrong password shows an error and keeps you signed out', async ({ page }) => {
    await page.goto('/login')
    await signInWithForm(page, ADMIN.email, 'Not-the-password-1')
    await expect(page.getByRole('alert')).toHaveText('Wrong e-mail or password.')
    await expect(page.getByRole('heading', { name: 'Sign in' })).toBeVisible()
    expect((await page.request.get('/api/auth/me')).status()).toBe(401)
  })

  test('an empty form asks to fill the fields', async ({ page }) => {
    await page.goto('/login')
    await page.getByRole('button', { name: 'Sign in' }).click()
    await expect(page.getByText('Fill this in.')).toHaveCount(2)
  })

  test('signing in goes back to where you wanted to go, and survives a reload', async ({ page }) => {
    await page.goto('/login?next=%2Funknown%3Fa%3D1')
    await signInWithForm(page, ADMIN.email.toUpperCase(), ADMIN.password)
    // The unknown address is not a page of the app: it ends up on the start page.
    await expect(start(page)).toBeVisible()
    await expect(page).toHaveURL('/')

    await page.reload()
    await expect(start(page)).toBeVisible()
  })

  test('only addresses inside the app are followed after signing in', async ({ page }) => {
    await page.goto('/login?next=https%3A%2F%2Fevil.example%2F')
    await signInWithForm(page, ADMIN.email, ADMIN.password)
    await expect(start(page)).toBeVisible()
    await expect(page).toHaveURL('/')
  })

  test('the sign-in page works in Russian', async ({ browser }) => {
    const context = await browser.newContext({ locale: 'ru-RU', storageState: SIGNED_OUT })
    const page = await context.newPage()
    await page.goto('/login')
    await expect(page.getByRole('heading', { name: 'Вход' })).toBeVisible()
    await page.getByLabel('Email').fill(ADMIN.email)
    await page.getByLabel('Пароль').fill('Wrong-password-1')
    await page.getByRole('button', { name: 'Войти' }).click()
    await expect(page.getByRole('alert')).toHaveText('Неверный email или пароль.')
    await context.close()
  })

  test('signing out returns to sign-in and the app is guarded again', async ({ page }) => {
    // Its own session: signing out ends it on the server, the shared one stays.
    await startOwnSession(page, ADMIN.email, ADMIN.password)
    await page.goto('/')
    await page.getByRole('button', { name: 'Account menu' }).click()
    await expect(page.getByTestId('menu-display-name')).toHaveText(ADMIN.email)
    await page.getByRole('menuitem', { name: 'Sign out' }).click()
    await expect(page.getByRole('heading', { name: 'Sign in' })).toBeVisible()
    await expect(page).toHaveURL(/\/login/)

    await page.goto('/')
    await expect(page.getByRole('heading', { name: 'Sign in' })).toBeVisible()
    expect((await page.request.get('/api/auth/me')).status()).toBe(401)
  })

  test('an error screen when the server is not reachable, and its retry works', async ({ page }) => {
    await page.route('**/api/setup', (route) =>
      route.fulfill({ status: 503, json: { error: { code: 'db_unavailable', message: 'database is not available' } } }),
    )
    await page.goto('/')
    await expect(page.getByRole('heading', { name: 'Can’t reach the server' })).toBeVisible()
    await expect(page.getByText('No connection to the server. Check that it’s running and try again.')).toBeVisible()

    await page.unroute('**/api/setup')
    await page.getByRole('button', { name: 'Try again' }).click()
    await expect(page.getByRole('heading', { name: 'Sign in' })).toBeVisible()
  })
})

test.describe('signed in', () => {
  test('the sign-in page sends you to the app', async ({ page }) => {
    await page.goto('/login')
    await expect(start(page)).toBeVisible()
    await expect(page).toHaveURL('/')
  })

  test('the sign-in page follows ?next= for someone already signed in', async ({ page }) => {
    await page.goto('/login?next=%2Fsomewhere')
    await expect(start(page)).toBeVisible()
  })

  test('the account menu shows who you are, and closes with Escape and by clicking outside', async ({ page }) => {
    await page.goto('/')
    const button = page.getByRole('button', { name: 'Account menu' })
    await button.click()
    await expect(page.getByRole('menu')).toBeVisible()
    await expect(page.getByTestId('menu-display-name')).toHaveText(ADMIN.email)
    await expect(page.getByTestId('menu-role')).toHaveText('administrator')
    await page.keyboard.press('Escape')
    await expect(page.getByRole('menu')).toHaveCount(0)
    await button.click()
    await start(page).click()
    await expect(page.getByRole('menu')).toHaveCount(0)
  })
})
