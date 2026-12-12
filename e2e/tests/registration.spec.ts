import { expect, test, type Page } from '@playwright/test'
import { randomBytes } from 'node:crypto'
import { ADMIN_STATE, SIGNED_OUT, newPassword } from './env'
import { fillAccountForm, startOwnSession } from './fixtures'

// Registration is ONE switch for the whole server, and the tests of a run
// share one server and run in parallel. So:
// - the "serial" block below is the only place that really flips the switch.
//   Its tests run one after another in one worker, in order, and afterAll puts
//   the switch back to "closed", even when a test fails half-way;
// - no other test may depend on the switch: they play the server's answer
//   with page.route instead (the second block here, and auth.spec.ts).

const start = (page: Page) => page.getByRole('heading', { level: 1, name: 'Home' })

// A fresh address per run, in case the stand's server is reused.
const VISITOR = {
  email: `visitor-${randomBytes(4).toString('hex')}@example.com`,
  password: newPassword(),
} as const

test.describe('administrator and visitors, on the real switch', () => {
  test.describe.configure({ mode: 'serial' })

  test.afterAll(async ({ browser }) => {
    const admin = await browser.newContext({ storageState: ADMIN_STATE })
    await admin.request.put('/api/admin/registration', { data: { open: false } })
    await admin.close()
  })

  test('the administrator opens registration in the server settings', async ({ page }) => {
    await page.goto('/')
    await page.getByRole('group', { name: 'Administration' }).getByRole('link', { name: 'Server settings' }).click()
    await expect(page).toHaveURL('/server')
    await expect(page.getByRole('heading', { level: 1, name: 'Server settings' })).toBeVisible()

    const section = page.getByRole('region', { name: 'Registration' })
    const toggle = section.getByRole('switch', { name: 'Registration' })
    const link = section.getByText(new URL('/register', page.url()).href, { exact: true })
    await expect(toggle).toHaveAttribute('aria-checked', 'false')
    await expect(section.getByText('Closed', { exact: true })).toBeVisible()
    await expect(link).toHaveCount(0)

    await toggle.click()
    await expect(toggle).toHaveAttribute('aria-checked', 'true')
    await expect(section.getByText('Open', { exact: true })).toBeVisible()
    await expect(link).toBeVisible()

    // It is saved on the server, not only shown.
    await page.reload()
    await expect(page.getByRole('switch', { name: 'Registration' })).toHaveAttribute('aria-checked', 'true')
  })

  test('the sign-in page offers sign-up, and a visitor registers as a regular user', async ({ browser }) => {
    const context = await browser.newContext({ storageState: SIGNED_OUT })
    const page = await context.newPage()
    await page.goto('/login')
    await page.getByRole('link', { name: 'Register' }).click()
    await expect(page).toHaveURL('/register')
    await expect(page.getByRole('heading', { name: 'Register' })).toBeVisible()

    await fillAccountForm(page, VISITOR.email.toUpperCase(), VISITOR.password)
    await page.getByRole('button', { name: 'Register' }).click()

    // First the question what the library will hold (library-types.spec.ts tries its choices), then the app.
    await expect(page.getByRole('heading', { name: 'What will your library hold?' })).toBeVisible()
    await page.getByRole('button', { name: 'Continue' }).click()
    await expect(start(page)).toBeVisible()
    await expect(page).toHaveURL('/')
    await page.getByRole('button', { name: 'Account menu' }).click()
    const menu = page.getByRole('menu')
    await expect(menu.getByText(VISITOR.email, { exact: true })).toBeVisible()
    await expect(menu.getByText('user', { exact: true })).toBeVisible()
    await expect(page.getByRole('link', { name: 'Server settings' })).toHaveCount(0)

    // Signed in for good: still there after a reload, and /register leads back into the app.
    await page.reload()
    await expect(start(page)).toBeVisible()
    await page.goto('/register')
    await expect(start(page)).toBeVisible()
    await expect(page).toHaveURL('/')
    await context.close()
  })

  test('an e-mail that is already registered shows an error next to the field', async ({ browser }) => {
    const context = await browser.newContext({ storageState: SIGNED_OUT })
    const page = await context.newPage()
    await page.goto('/register')
    await fillAccountForm(page, VISITOR.email, VISITOR.password)
    await page.getByRole('button', { name: 'Register' }).click()
    await expect(page.getByText('This e-mail is already registered. Sign in instead.')).toBeVisible()
    await expect(page.getByRole('heading', { name: 'Register' })).toBeVisible()
    expect((await page.request.get('/api/me')).status()).toBe(401)
    await context.close()
  })

  test('a regular user cannot open the server settings', async ({ browser }) => {
    const context = await browser.newContext({ storageState: SIGNED_OUT })
    const page = await context.newPage()
    await startOwnSession(page, VISITOR.email, VISITOR.password)
    await page.goto('/server')
    await expect(start(page)).toBeVisible()
    await expect(page).toHaveURL('/')

    // The server refuses too: the page is not the only guard.
    const res = await page.request.put('/api/admin/registration', { data: { open: false } })
    expect(res.status()).toBe(403)
    expect((await page.request.get('/api/registration')).ok()).toBe(true)
    // Sign-in protection is the administrator's too: no section, and the API says no.
    await expect(page.getByRole('heading', { name: 'Sign-in protection' })).toHaveCount(0)
    expect((await page.request.get('/api/admin/security')).status()).toBe(403)
    expect((await page.request.put('/api/admin/security', { data: { maxLoginAttempts: 20 } })).status()).toBe(403)
    await context.close()
  })

  test('the administrator closes registration again: no link, and the sign-up page says so', async ({ page, browser }) => {
    await page.goto('/server')
    const section = page.getByRole('region', { name: 'Registration' })
    const toggle = section.getByRole('switch', { name: 'Registration' })
    const link = section.getByText(new URL('/register', page.url()).href, { exact: true })
    await expect(toggle).toHaveAttribute('aria-checked', 'true')
    await toggle.click()
    await expect(toggle).toHaveAttribute('aria-checked', 'false')
    await expect(section.getByText('Closed', { exact: true })).toBeVisible()
    await expect(link).toHaveCount(0)

    const context = await browser.newContext({ storageState: SIGNED_OUT })
    const visitor = await context.newPage()
    await visitor.goto('/login')
    await expect(visitor.getByRole('heading', { name: 'Sign in' })).toBeVisible()
    await expect(visitor.getByRole('main').getByRole('link')).toHaveCount(0) // the footer's links aside

    await visitor.goto('/register')
    await expect(visitor.getByRole('heading', { name: 'Registration is closed' })).toBeVisible()
    await expect(visitor.getByRole('button', { name: 'Register' })).toHaveCount(0)
    await expect(visitor.getByRole('link', { name: 'Sign in' })).toBeVisible()

    // People who registered earlier can still sign in.
    await visitor.goto('/login')
    await visitor.getByLabel('E-mail').fill(VISITOR.email)
    await visitor.getByLabel('Password').fill(VISITOR.password)
    await visitor.getByRole('button', { name: 'Sign in' }).click()
    await expect(start(visitor)).toBeVisible()
    await context.close()
  })
})

// These never touch the real switch: the server's answers are made up, so they
// can run at any time next to everything else.
test.describe('sign-up screens with made-up answers', () => {
  test.use({ storageState: SIGNED_OUT })

  test('the sign-in page shows the sign-up link only while registration is open', async ({ page }) => {
    await page.route('**/api/registration', (route) => route.fulfill({ json: { open: true } }))
    await page.goto('/login')
    await expect(page.getByText('No account?')).toBeVisible()
    await expect(page.getByRole('link', { name: 'Register' })).toHaveAttribute('href', '/register')
  })

  test('the sign-up page of a closed server explains it and leads to sign-in', async ({ page }) => {
    await page.route('**/api/registration', (route) => route.fulfill({ json: { open: false } }))
    await page.goto('/register')
    await expect(page.getByRole('heading', { name: 'Registration is closed' })).toBeVisible()
    await expect(page.getByText('Ask the administrator to open registration.')).toBeVisible()
    await page.getByRole('link', { name: 'Sign in' }).click()
    await expect(page).toHaveURL(/\/login/)
  })

  test('closing registration while the form is open: the refusal is explained', async ({ page }) => {
    await page.route('**/api/registration', (route) => route.fulfill({ json: { open: true } }))
    await page.route('**/api/register', (route) =>
      route.fulfill({ status: 403, json: { error: { code: 'registration_closed', message: 'registration is closed' } } }),
    )
    await page.goto('/register')
    await fillAccountForm(page, 'late@example.com', newPassword())
    await page.getByRole('button', { name: 'Register' }).click()
    await expect(page.getByRole('alert')).toHaveText('Registration is closed. Ask the administrator to open it.')
    await expect(page.getByRole('heading', { name: 'Register' })).toBeVisible()
  })

  test('the sign-up form checks the fields before asking the server', async ({ page }) => {
    await page.route('**/api/registration', (route) => route.fulfill({ json: { open: true } }))
    let asked = false
    await page.route('**/api/register', (route) => {
      asked = true
      return route.abort()
    })
    await page.goto('/register')
    await fillAccountForm(page, 'not-an-email', 'weak', 'different')
    await page.getByRole('button', { name: 'Register' }).click()
    await expect(page.getByText('Enter an e-mail like name@example.com.')).toBeVisible()
    await expect(page.getByText('Passwords don’t match.')).toBeVisible()
    expect(asked).toBe(false)
  })

  test('when the server does not say whether sign-up is open, the page offers to retry', async ({ page }) => {
    let fail = true
    await page.route('**/api/registration', (route) =>
      fail ? route.fulfill({ status: 500, json: { error: { code: 'internal', message: 'internal server error' } } }) : route.fulfill({ json: { open: true } }),
    )
    await page.goto('/register')
    const retry = page.getByRole('button', { name: 'Try again' })
    await expect(retry).toBeVisible()
    await expect(page.getByRole('heading', { name: 'Registration is closed' })).toHaveCount(0)
    fail = false
    await retry.click()
    await expect(page.getByRole('heading', { name: 'Register' })).toBeVisible()
  })

  test('the sign-up page works in Russian', async ({ browser }) => {
    const context = await browser.newContext({ locale: 'ru-RU', storageState: SIGNED_OUT })
    const page = await context.newPage()
    await page.route('**/api/registration', (route) => route.fulfill({ json: { open: false } }))
    await page.goto('/register')
    await expect(page.getByRole('heading', { name: 'Регистрация закрыта' })).toBeVisible()
    await context.close()
  })
})

test.describe('signed in', () => {
  test('a signed-in administrator is taken from /register to the app', async ({ page }) => {
    await page.goto('/register')
    await expect(start(page)).toBeVisible()
    await expect(page).toHaveURL('/')
  })

  test('server settings do not show "Closed" when the server did not answer', async ({ page }) => {
    let fail = true
    await page.route('**/api/registration', (route) =>
      fail ? route.fulfill({ status: 500, json: { error: { code: 'internal', message: 'internal server error' } } }) : route.fulfill({ json: { open: false } }),
    )
    await page.goto('/server')
    const section = page.getByRole('region', { name: 'Registration' })
    await expect(section.getByRole('alert')).toBeVisible()
    await expect(section.getByRole('switch', { name: 'Registration' })).toBeDisabled()
    await expect(section.getByText('Closed', { exact: true })).toHaveCount(0)
    fail = false
    await section.getByRole('button', { name: 'Try again' }).click()
    await expect(section.getByText('Closed', { exact: true })).toBeVisible()
    await expect(section.getByRole('switch', { name: 'Registration' })).toBeEnabled()
  })
})
