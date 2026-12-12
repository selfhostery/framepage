import { expect, test, type Page, type Request, type Route } from '@playwright/test'
import { ADMIN_STATE, SIGNED_OUT, newPassword } from './env'
import { fillAccountForm } from './fixtures'

// The first-run screen. The real first run happens once in global.setup.ts; here
// a server that still has no administrator is played with page.route, because the
// real one has its administrator by now (and it can only be created once).
test.use({ storageState: SIGNED_OUT })

const account = { id: 1, email: 'admin@example.com', displayName: '', role: 'admin', preferences: { locale: null, theme: 'system', adminView: true }, libraryTypes: ['movie', 'series'], libraryTypesChosen: false }

/**
 * The server says "needs setup" (until `state.created` is set, as a real one
 * would after a successful setup); POST /api/setup is answered by `onPost`.
 */
async function freshServer(page: Page, onPost?: (route: Route, request: Request) => Promise<void>, state = { created: false }) {
  await page.route('**/api/setup', (route) => {
    if (route.request().method() === 'GET')
      return route.fulfill({ json: { needsSetup: !state.created, version: state.created ? 'dev' : null } })
    if (onPost) return onPost(route, route.request())
    return route.abort()
  })
}

const password = newPassword()

const createButton = (page: Page) => page.getByRole('button', { name: 'Create and sign in' })

test('any address shows the setup form while there is no administrator', async ({ page }) => {
  await freshServer(page)
  for (const path of ['/', '/login', '/movies/1']) {
    await page.goto(path)
    await expect(page.getByRole('heading', { name: 'Create the administrator' })).toBeVisible()
  }
})

test('password rules turn green as they are met', async ({ page }) => {
  await freshServer(page)
  await page.goto('/')
  // Rules are found by their text; whether each is met is checked separately.
  const rules = page.getByRole('list', { name: 'Password rules' })
  const rule = (text: string) => rules.getByRole('listitem').filter({ hasText: text })
  const length = rule('At least 10 characters')
  const lower = rule('A lowercase letter')
  const upper = rule('An uppercase letter')
  const digit = rule('A digit')
  const symbol = rule('A symbol')
  const met = async (item: ReturnType<typeof rule>, yes: boolean) =>
    yes ? expect(item).toContainText('done') : expect(item).not.toContainText('done')
  for (const r of [length, lower, upper, digit, symbol]) await met(r, false)

  const field = page.getByLabel('Password', { exact: true })
  await field.fill('a')
  await met(lower, true)
  await met(upper, false)
  await field.fill('aB3!')
  await met(upper, true)
  await met(digit, true)
  await met(symbol, true)
  await met(length, false)
  await field.fill('aB3!aB3!aB')
  for (const r of [length, lower, upper, digit, symbol]) await met(r, true)
})

test('the form explains what is wrong before asking the server', async ({ page }) => {
  let posted = false
  await freshServer(page, (route) => {
    posted = true
    return route.abort()
  })
  await page.goto('/')
  await createButton(page).click()
  await expect(page.getByText('Fill this in.')).toHaveCount(2) // e-mail, password
  // Focus moves to the first wrong field, so screen readers announce it.
  await expect(page.getByLabel('E-mail')).toBeFocused()
  await expect(page.getByLabel('E-mail')).toHaveAccessibleDescription(/Fill this in\./)

  await fillAccountForm(page, 'admin', 'weakpassword', 'other')
  await createButton(page).click()
  await expect(page.getByText('Enter an e-mail like name@example.com.')).toBeVisible()
  await expect(page.getByText('The password doesn’t meet all the rules below.')).toBeVisible()
  await expect(page.getByText('Passwords don’t match.')).toBeVisible()

  await page.getByLabel('Password', { exact: true }).fill('Ab1!')
  await createButton(page).click()
  await expect(page.getByText('At least 10 characters.', { exact: true })).toBeVisible()
  expect(posted).toBe(false)
})

test('problems the server finds are shown next to the field', async ({ page }) => {
  await freshServer(page, (route) =>
    route.fulfill({
      status: 422,
      json: { error: { code: 'validation_failed', message: 'invalid input', fields: { email: 'invalid', password: 'weak' } } },
    }),
  )
  await page.goto('/')
  // Fine for the browser's own checks, the (pretend) server disagrees.
  await fillAccountForm(page, 'admin@example.com', password)
  await createButton(page).click()
  await expect(page.getByText('Enter an e-mail like name@example.com.')).toBeVisible()
  await expect(page.getByText('The password doesn’t meet all the rules below.')).toBeVisible()
  await expect(page.getByRole('alert')).toHaveCount(0)

  // Editing a field clears its message.
  await page.getByLabel('E-mail').fill('admin2@example.com')
  await expect(page.getByText('Enter an e-mail like name@example.com.')).toHaveCount(0)
  await expect(page.getByText('The password doesn’t meet all the rules below.')).toBeVisible()
})

test('says so when the administrator already exists', async ({ page }) => {
  await freshServer(page, (route) =>
    route.fulfill({ status: 409, json: { error: { code: 'already_set_up', message: 'the administrator already exists' } } }),
  )
  await page.goto('/')
  await fillAccountForm(page, 'admin@example.com', password)
  await createButton(page).click()
  await expect(page.getByRole('alert')).toHaveText('The administrator already exists. Reload the page and sign in.')
})

test.describe(() => {
  // A real setup sets the new administrator's session cookie. The played one
  // can't, so the browser carries the test administrator's session: the app's
  // own requests after it (the list, the navigation) are answered, not refused
  // as signed out (which would lead back to sign-in).
  test.use({ storageState: ADMIN_STATE })

test('creating the administrator signs you in, asks what the library will hold and opens the app', async ({ page }) => {
  let body: unknown
  const state = { created: false }
  await freshServer(
    page,
    (route, request) => {
      body = request.postDataJSON()
      state.created = true
      return route.fulfill({ status: 201, json: account })
    },
    state,
  )
  await page.goto('/movies/1')
  await fillAccountForm(page, 'Admin@Example.com', password)
  await createButton(page).click()
  expect(body).toEqual({ email: 'Admin@Example.com', password: password })

  // A new administrator is asked first what its library will hold (the answer is played: the real administrator exists).
  let answer: unknown
  await page.route('**/api/me', (route) => {
    if (route.request().method() !== 'PATCH') return route.fallback()
    answer = route.request().postDataJSON()
    return route.fulfill({ json: { ...account, libraryTypesChosen: true } })
  })
  await expect(page.getByRole('heading', { name: 'What will your library hold?' })).toBeVisible()
  await page.getByRole('button', { name: 'Continue' }).click()
  await expect(page.getByRole('heading', { level: 1, name: 'Home' })).toBeVisible()
  await expect(page).toHaveURL('/')
  expect(answer).toEqual({ libraryTypes: ['movie', 'series'] })
  await page.getByRole('button', { name: 'Account menu' }).click()
  const menu = page.getByRole('menu')
  await expect(menu.getByText('admin@example.com', { exact: true })).toBeVisible()
  await expect(menu.getByText('administrator', { exact: true })).toBeVisible()
})
})

test('on a server that has its administrator the form is gone and cannot be used', async ({ page }) => {
  await page.goto('/')
  await expect(page.getByRole('heading', { name: 'Sign in' })).toBeVisible()
  await expect(page.getByRole('heading', { name: 'Create the administrator' })).toHaveCount(0)

  const again = await page.request.post('/api/setup', { data: { email: 'eve@example.com', password: newPassword() } })
  expect(again.status()).toBe(409)
})
