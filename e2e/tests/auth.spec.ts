import { expect, test, type Page } from '@playwright/test'
import { ADMIN, SIGNED_OUT, newPassword } from './env'
import { signInWithForm, startOwnSession } from './fixtures'

// Sign in, sign out and the guard around the app. Tests start signed in as the
// shared administrator (see global.setup.ts); the ones that need a visitor say so.

const start = (page: Page) => page.getByRole('heading', { level: 1, name: 'Home' })

test.describe('signed out', () => {
  test.use({ storageState: SIGNED_OUT })

  test('visitors are sent to the sign-in page, and it remembers where they wanted to go', async ({ page }) => {
    await page.goto('/some/page?x=1')
    await expect(page.getByRole('heading', { name: 'Sign in' })).toBeVisible()
    await expect(page).toHaveURL(/\/login\?next=%2Fsome%2Fpage%3Fx%3D1$/)

    await page.goto('/')
    await expect(page).toHaveURL(/\/login\?next=%2F$/)
  })

  test('there is no registration link while registration is closed', async ({ page }) => {
    // The switch is server-wide and registration.spec.ts flips it, so this plays "closed".
    await page.route('**/api/registration', (route) => route.fulfill({ json: { open: false } }))
    await page.goto('/login')
    await expect(page.getByRole('heading', { name: 'Sign in' })).toBeVisible()
    await expect(page.getByRole('main').getByRole('link')).toHaveCount(0) // the footer's links aside
  })

  test('wrong password shows an error and keeps you signed out', async ({ page }) => {
    await page.goto('/login')
    await signInWithForm(page, ADMIN.email, newPassword())
    await expect(page.getByRole('alert')).toHaveText('Wrong e-mail or password.')
    await expect(page.getByRole('heading', { name: 'Sign in' })).toBeVisible()
    expect((await page.request.get('/api/me')).status()).toBe(401)
  })

  test('an empty form asks to fill the fields', async ({ page }) => {
    await page.goto('/login')
    await page.getByRole('button', { name: 'Sign in' }).click()
    await expect(page.getByText('Fill this in.')).toHaveCount(2)
    await expect(page.getByLabel('E-mail')).toBeFocused()
    await expect(page.getByLabel('E-mail')).toHaveAccessibleDescription(/Fill this in\./)
  })

  test('signing in goes back to where you wanted to go, and survives a reload', async ({ page }) => {
    await page.goto('/login?next=%2F%3Fa%3D1')
    await signInWithForm(page, ADMIN.email.toUpperCase(), ADMIN.password)
    await expect(start(page)).toBeVisible()
    await expect(page).toHaveURL('/?a=1')

    await page.reload()
    await expect(start(page)).toBeVisible()
  })

  test('an address the app does not have ends up on the start page after signing in', async ({ page }) => {
    await page.goto('/login?next=%2Funknown')
    await signInWithForm(page, ADMIN.email, ADMIN.password)
    await expect(start(page)).toBeVisible()
    await expect(page).toHaveURL('/')
  })

  test('only addresses inside the app are followed after signing in', async ({ page }) => {
    await page.goto('/login?next=https%3A%2F%2Fevil.example%2F')
    await signInWithForm(page, ADMIN.email, ADMIN.password)
    await expect(start(page)).toBeVisible()
    await expect(page).toHaveURL('/')
  })

  test('a tab or newline cannot sneak another site into ?next=', async ({ page }) => {
    // The URL parser drops tabs and newlines, so "/\t/evil.example" would become "//evil.example".
    await page.goto('/login?next=%2F%09%2Fevil.example')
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
    await page.getByLabel('Пароль').fill(newPassword())
    await page.getByRole('button', { name: 'Войти' }).click()
    await expect(page.getByRole('alert')).toHaveText('Неверный email или пароль.')
    await context.close()
  })

  test('signing out returns to sign-in and the app is guarded again', async ({ page }) => {
    // Its own session: signing out ends it on the server, the shared one stays.
    await startOwnSession(page, ADMIN.email, ADMIN.password)
    await page.goto('/')
    await page.getByRole('button', { name: 'Account menu' }).click()
    await expect(page.getByRole('menu').getByText(ADMIN.email, { exact: true })).toBeVisible()
    await page.getByRole('menuitem', { name: 'Sign out' }).click()
    await expect(page.getByRole('heading', { name: 'Sign in' })).toBeVisible()
    await expect(page).toHaveURL(/\/login/)

    await page.goto('/')
    await expect(page.getByRole('heading', { name: 'Sign in' })).toBeVisible()
    expect((await page.request.get('/api/me')).status()).toBe(401)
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
    await page.goto('/login?next=%2F%3Fa%3D1')
    await expect(start(page)).toBeVisible()
    await expect(page).toHaveURL('/?a=1')
  })

  test('a session that ended elsewhere leads to sign-in, and back to the same page', async ({ page }) => {
    // Its own session, ended on the server while this browser still holds its
    // cookie (as when the password is reset on another device).
    await startOwnSession(page, ADMIN.email, ADMIN.password)
    await page.goto('/')
    await expect(start(page)).toBeVisible()
    await expect(page.getByRole('contentinfo')).toContainText('Version')
    const cookies = await page.context().cookies()
    expect((await page.request.post('/api/auth/logout', { headers: { 'Content-Type': 'application/json' } })).status()).toBe(204)
    await page.context().addCookies(cookies)

    // The next page asks the server for the user's data and gets 401: no error
    // on the page, the sign-in page instead, and what was cached for the
    // account (the footer's version from /api/setup too) is asked again.
    const setupAgain = page.waitForResponse((r) => r.url().endsWith('/api/setup'))
    await page.getByRole('button', { name: 'Account menu' }).click()
    await page.getByRole('menuitem', { name: 'Settings', exact: true }).click()
    // Profile asks the server nothing; the access tokens do.
    await page.getByRole('navigation', { name: 'Settings sections' }).getByRole('link', { name: 'API & MCP' }).click()
    await expect(page.getByRole('heading', { name: 'Sign in' })).toBeVisible()
    await expect(page).toHaveURL('/login?next=%2Fsettings%2Fapi')
    await setupAgain
    await expect(page.getByText('Something went wrong')).toHaveCount(0)
    await expect(page.getByRole('contentinfo')).not.toContainText('Version')

    await signInWithForm(page, ADMIN.email, ADMIN.password)
    await expect(page.getByRole('region', { name: 'Access tokens' })).toBeVisible()
    await expect(page).toHaveURL('/settings/api')
  })

  test('if signing out fails, you stay signed in and see why', async ({ page }) => {
    await page.route('**/api/auth/logout', (route) =>
      route.fulfill({ status: 500, json: { error: { code: 'internal', message: 'internal server error' } } }),
    )
    await page.goto('/')
    await page.getByRole('button', { name: 'Account menu' }).click()
    await page.getByRole('menuitem', { name: 'Sign out' }).click()
    await expect(page.getByRole('alert')).toBeVisible()
    await expect(start(page)).toBeVisible()
    await expect(page).toHaveURL('/')
  })

  test('the account menu shows who you are, and closes with Escape and by clicking outside', async ({ page }) => {
    await page.goto('/')
    const button = page.getByRole('button', { name: 'Account menu' })
    await button.click()
    await expect(page.getByRole('menu')).toBeVisible()
    const menu = page.getByRole('menu')
    await expect(menu.getByText(ADMIN.email, { exact: true })).toBeVisible()
    await expect(menu.getByText('administrator', { exact: true })).toBeVisible()
    await page.keyboard.press('Escape')
    await expect(page.getByRole('menu')).toHaveCount(0)
    await expect(button).toBeFocused()
    await button.click()
    await page.getByRole('main').click({ position: { x: 5, y: 5 } })
    await expect(page.getByRole('menu')).toHaveCount(0)
  })
})
