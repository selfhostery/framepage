import { expect, test, type Browser, type Page } from '@playwright/test'
import { ADMIN, SIGNED_OUT } from './env'
import { gotoMovie, signInAs, startOwnSession } from './fixtures'

// The administrator's view (DESIGN.md, Navigation): a switch in the top bar,
// beside the bell, that only an administrator has. Off, the administrator sees
// exactly what an ordinary user sees; the choice is kept in the account.
//
// The choice belongs to the ONE administrator every other test signs in as, so
// this file runs on its own, in the "admin-view" project, before all the
// others (playwright.config.ts); its tests run in order and it leaves the view
// on, as the others expect it.

test.describe.configure({ mode: 'serial' })

const INCEPTION = 27205
const toggle = (page: Page) => page.getByRole('button', { name: 'Admin view', exact: true })

/** What the navigation offers: every link's address, in order (the library's counts differ between accounts). */
const navLinks = (page: Page) =>
  page
    .getByRole('navigation', { name: 'Main navigation' })
    .first()
    .locator('a')
    .evaluateAll((links) => links.map((a) => a.getAttribute('href')))

/** The administrator's view, put back as the server holds it at the start: on. */
async function setAdminView(page: Page, on: boolean) {
  const res = await page.request.patch('/api/me', { data: { adminView: on } })
  expect(res.status(), await res.text()).toBe(200)
}

/** A page of its own signed in as the shared 'searcher', an ordinary user who only looks. */
async function userPage(browser: Browser): Promise<Page> {
  const ctx = await browser.newContext({ storageState: SIGNED_OUT })
  const page = await ctx.newPage()
  await signInAs(page, 'searcher')
  return page
}

/** Search without a TMDB key, played by page.route (the key itself is one setting of the server, see tmdb-key.spec.ts). */
async function searchWithoutKey(page: Page) {
  await page.route(/\/api\/search\/sections\?/, async (route) => {
    const res = await route.fetch()
    return route.fulfill({ response: res, json: { ...((await res.json()) as object), tmdb: 'no_key' } })
  })
  await page.goto('/')
  await page.getByRole('combobox', { name: 'Search movies' }).fill('inception')
  const results = page.getByRole('listbox', { name: 'Search results' })
  await expect(results).not.toContainText('Searching…')
  return results
}

test.afterAll(async ({ browser }) => {
  const ctx = await browser.newContext()
  await setAdminView(await ctx.newPage(), true)
  await ctx.close()
})

test.describe('wide', () => {
  test.use({ viewport: { width: 1280, height: 800 } })

  test('the administrator switches it off and sees exactly what a user sees, then switches back', async ({ page, browser }) => {
    const user = await userPage(browser)
    await user.goto('/')
    await expect(user.getByRole('group', { name: 'Library' })).toBeVisible()
    const userNav = await navLinks(user)

    await page.goto('/')
    await expect(toggle(page)).toHaveAttribute('aria-pressed', 'true')
    await expect(page.getByRole('group', { name: 'Administration' })).toBeVisible()
    expect(await navLinks(page)).not.toEqual(userNav)

    await toggle(page).click()
    await expect(toggle(page)).toHaveAttribute('aria-pressed', 'false')
    await expect(page.getByRole('status').filter({ hasText: 'Switched to user view: you see the app as a user does' })).toBeVisible()
    await expect(page.getByRole('group', { name: 'Administration' })).toHaveCount(0)
    expect(await navLinks(page)).toEqual(userNav)
    // The account menu reads as a user's too.
    await page.getByRole('button', { name: 'Account menu' }).click()
    await expect(page.getByRole('menu')).toContainText('user')
    await expect(page.getByRole('menu')).not.toContainText('administrator')
    await page.keyboard.press('Escape')

    // The title's page: no editing of the categories, as for the user.
    await gotoMovie(page, INCEPTION)
    await expect(page.getByRole('heading', { level: 1, name: 'Inception' })).toBeVisible()
    await expect(page.getByRole('button', { name: 'Edit categories' })).toHaveCount(0)
    await gotoMovie(user, INCEPTION)
    await expect(user.getByRole('heading', { level: 1, name: 'Inception' })).toBeVisible()
    await expect(user.getByRole('button', { name: 'Edit categories' })).toHaveCount(0)

    // Search without a TMDB key: no word for the administrator, as for the user.
    for (const p of [page, user]) {
      const results = await searchWithoutKey(p)
      await expect(results).not.toContainText('TMDB')
      await expect(results.getByRole('link', { name: 'Add the key →' })).toHaveCount(0)
    }

    // The administration's addresses lead back to the start page, as for the user.
    for (const path of ['/users', '/catalog', '/catalog/people', '/server']) {
      for (const p of [page, user]) {
        await p.goto(path)
        await expect(p).toHaveURL(/\/$/)
      }
    }

    // The rights stay: the server still answers the administrator's endpoints.
    expect((await page.request.get('/api/admin/accounts')).status()).toBe(200)

    // Back on: everything is there again.
    await page.unrouteAll()
    await page.goto('/')
    await toggle(page).click()
    await expect(toggle(page)).toHaveAttribute('aria-pressed', 'true')
    await expect(page.getByRole('status').filter({ hasText: 'Switched to admin view: administration is shown' })).toBeVisible()
    await expect(page.getByRole('group', { name: 'Administration' })).toBeVisible()
    await page.goto('/users')
    await expect(page.getByRole('heading', { level: 1, name: 'Users' })).toBeVisible()
    await gotoMovie(page, INCEPTION)
    await expect(page.getByRole('button', { name: 'Edit categories' })).toBeVisible()
    const results = await searchWithoutKey(page)
    await expect(results.getByRole('link', { name: 'Add the key →' })).toBeVisible()

    await user.context().close()
  })

  test('the choice is kept in the account: after a reload and on another device', async ({ page, browser }) => {
    await page.goto('/')
    await toggle(page).click()
    await expect(toggle(page)).toHaveAttribute('aria-pressed', 'false')
    await expect(page.getByRole('group', { name: 'Administration' })).toHaveCount(0)

    await page.reload()
    await expect(toggle(page)).toHaveAttribute('aria-pressed', 'false')
    await expect(page.getByRole('group', { name: 'Library' })).toBeVisible()
    await expect(page.getByRole('group', { name: 'Administration' })).toHaveCount(0)

    // Another browser, signed in with a session of its own.
    const ctx = await browser.newContext({ storageState: SIGNED_OUT, viewport: { width: 1280, height: 800 } })
    const other = await ctx.newPage()
    await startOwnSession(other, ADMIN.email, ADMIN.password)
    await other.goto('/')
    await expect(toggle(other)).toHaveAttribute('aria-pressed', 'false')
    await expect(other.getByRole('group', { name: 'Administration' })).toHaveCount(0)

    // Switched on there, it is on here after a reload.
    await toggle(other).click()
    await expect(toggle(other)).toHaveAttribute('aria-pressed', 'true')
    await expect(other.getByRole('group', { name: 'Administration' })).toBeVisible()
    await ctx.close()
    await page.reload()
    await expect(toggle(page)).toHaveAttribute('aria-pressed', 'true')
    await expect(page.getByRole('group', { name: 'Administration' })).toBeVisible()
  })

  test('the keyboard reaches it and Enter switches it; a refused save goes back with a message', async ({ page }) => {
    await page.goto('/')
    await toggle(page).focus()
    await page.keyboard.press('Enter')
    await expect(toggle(page)).toHaveAttribute('aria-pressed', 'false')
    await expect(toggle(page)).toBeFocused()
    await page.keyboard.press('Space')
    await expect(toggle(page)).toHaveAttribute('aria-pressed', 'true')

    await page.route('**/api/me', (route) =>
      route.request().method() === 'PATCH' ? route.fulfill({ status: 500, json: { error: { code: 'internal', message: 'boom' } } }) : route.fallback(),
    )
    await toggle(page).click()
    await expect(page.getByRole('status').filter({ hasText: 'The admin view couldn’t be switched.' })).toBeVisible()
    await expect(toggle(page)).toHaveAttribute('aria-pressed', 'true')
    await expect(page.getByRole('group', { name: 'Administration' })).toBeVisible()
  })

  test('an ordinary user has no switch', async ({ browser }) => {
    const user = await userPage(browser)
    await user.goto('/')
    await expect(user.getByRole('button', { name: 'Notifications' })).toBeVisible()
    await expect(toggle(user)).toHaveCount(0)
    await user.context().close()
  })
})

test.describe('compact', () => {
  test.use({ viewport: { width: 360, height: 760 } })

  test('on a phone the switch is in the top bar and the drawer follows it', async ({ page }) => {
    await page.goto('/')
    await expect(toggle(page)).toBeVisible()
    await expect(toggle(page)).toHaveAttribute('aria-pressed', 'true')
    await toggle(page).click()
    await expect(toggle(page)).toHaveAttribute('aria-pressed', 'false')
    await page.getByRole('button', { name: 'Menu', exact: true }).click()
    const drawer = page.getByRole('dialog', { name: 'Menu' })
    await expect(drawer.getByRole('group', { name: 'Library' })).toBeVisible()
    await expect(drawer.getByRole('group', { name: 'Administration' })).toHaveCount(0)
    await page.keyboard.press('Escape')
    // Nothing in the top bar spills over the phone's width.
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(true)
    await toggle(page).click()
    await expect(toggle(page)).toHaveAttribute('aria-pressed', 'true')
  })

  test('beside the switch, the bell’s widest count stays whole on the screen', async ({ page }) => {
    await page.route(/\/api\/me\/notifications\?/, (route) =>
      route.fulfill({ json: { count: 120, suggestions: { titles: 120, recent: [] }, notifications: [] } }),
    )
    await page.goto('/')
    await expect(toggle(page)).toBeVisible()
    const bell = page.getByRole('button', { name: 'Notifications, 120 waiting' })
    const badge = bell.getByText('99+', { exact: true })
    await expect(badge).toBeVisible()
    const [b, n] = [(await badge.boundingBox())!, (await bell.boundingBox())!]
    // Inside the bell's own button (it grows to the left), so inside the screen.
    expect(b.x + b.width).toBeLessThanOrEqual(n.x + n.width + 0.5)
    expect(b.x + b.width).toBeLessThanOrEqual(360)
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(true)
  })

  test('the switch is translated', async ({ page }) => {
    await page.route('**/api/me', async (route) => {
      const res = await route.fetch()
      const me = await res.json()
      await route.fulfill({ response: res, json: { ...me, preferences: { ...me.preferences, locale: 'ru' } } })
    })
    await page.goto('/')
    await expect(page.getByRole('button', { name: 'Вид администратора', exact: true })).toHaveAttribute('aria-pressed', 'true')
    // The message that follows a switch, in both directions.
    await page.getByRole('button', { name: 'Вид администратора', exact: true }).click()
    await expect(
      page.getByRole('status').filter({ hasText: 'Включён вид пользователя: приложение выглядит как у обычного пользователя' }),
    ).toBeVisible()
    await page.getByRole('button', { name: 'Вид администратора', exact: true }).click()
    await expect(page.getByRole('status').filter({ hasText: 'Включён вид администратора: администрирование показано' })).toBeVisible()
  })
})
