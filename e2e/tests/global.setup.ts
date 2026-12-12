import { type APIRequestContext, expect, type Page, test as setup } from '@playwright/test'
import { mkdir, writeFile } from 'node:fs/promises'
import { dirname } from 'node:path'
import { randomBytes } from 'node:crypto'
import { ACCOUNTS_FILE, ACCOUNT_KEYS, ADMIN, ADMIN_STATE, UNCHOSEN_KEYS, newPassword, tmdbKeys, type Account, type AccountKey } from './env'
import { fillAccountForm, signInWithForm } from './fixtures'

// Runs once, before the other tests. The stand starts ONE fresh server per run,
// so this is the real first run: the administrator is created through the first-run
// screen, and the signed-in session is saved for every test that needs one
// (they start with it, see playwright.config.ts). Tests that need a visitor
// who is not signed in say so with `test.use({ storageState: SIGNED_OUT })`.
//
// It also saves a working (fake) TMDB key, so search and adding work in every
// test, and a working (fake) MDBList key for the ratings. Each key is one
// setting for the whole server; tmdb-key.spec.ts and mdblist-key.spec.ts, the
// only specs that remove them, run after all the others (see playwright.config.ts).

setup('first run: create the administrator and keep the session', async ({ page, playwright, baseURL }) => {
  await page.goto('/')
  const setupForm = page.getByRole('heading', { name: 'Create the administrator' })
  const signInForm = page.getByRole('heading', { name: 'Sign in' })
  await expect(setupForm.or(signInForm)).toBeVisible()

  if (await setupForm.isVisible()) {
    await fillAccountForm(page, ADMIN.email, ADMIN.password)
    await page.getByRole('button', { name: 'Create and sign in' }).click()
    // The first administrator is asked what its library will hold before anything else
    // (library-types.spec.ts looks at the step itself): Movies and TV Series, as offered.
    await expect(page.getByRole('heading', { name: 'What will your library hold?' })).toBeVisible()
    await page.getByRole('button', { name: 'Continue' }).click()
  } else {
    // Not a fresh server (a stand that was reused): sign in as the same administrator.
    await signInWithForm(page, ADMIN.email, ADMIN.password)
  }
  await expect(page.getByRole('heading', { level: 1, name: 'Home' })).toBeVisible()

  // Only the cookies: the page's own storage (language, theme) must not leak into other tests.
  const { cookies } = await page.context().storageState()
  await mkdir(dirname(ADMIN_STATE), { recursive: true })
  await writeFile(ADMIN_STATE, JSON.stringify({ cookies, origins: [] }))

  // A working TMDB key (the fake accepts it), saved through the API like the
  // administrator would, which also checks it with the fake TMDB.
  const keys = await tmdbKeys()
  const saved = await page.request.put('/api/admin/tmdb', { data: { key: keys.token } })
  expect(saved.status(), await saved.text()).toBe(200)

  // The same for MDBList (the fake one), so every movie imported in any test
  // gets its ratings from the background job.
  const ratings = await page.request.put('/api/admin/mdblist', { data: { key: keys.mdblist } })
  expect(ratings.status(), await ratings.text()).toBe(200)

  // Accounts for the tests that change their own name, language or theme (see
  // ACCOUNT_KEYS in env.ts). Registration is open only while they are made:
  // this runs before every other test, so nothing can notice, and the switch
  // goes back to what it was, whatever happens.
  const status = await page.request.get('/api/registration')
  expect(status.status(), await status.text()).toBe(200)
  const wasOpen = ((await status.json()) as { open: boolean }).open
  if (!wasOpen) await setRegistration(page, true)
  let visitor: APIRequestContext | undefined
  try {
    visitor = await playwright.request.newContext({ baseURL })
    const run = randomBytes(4).toString('hex')
    const accounts = {} as Record<AccountKey, Account>
    for (const key of ACCOUNT_KEYS) {
      accounts[key] = { email: `${key.toLowerCase()}-${run}@example.com`, password: newPassword() }
      const res = await visitor.post('/api/register', { data: accounts[key] })
      expect(res.status(), await res.text()).toBe(201)
      // Signed in as it by the sign-up: answer "What will your library hold?" as
      // offered, so its tests start in the app (except the accounts kept for the question itself).
      if (UNCHOSEN_KEYS.includes(key)) continue
      const chosen = await visitor.patch('/api/me', { data: { libraryTypes: ['movie', 'series'] } })
      expect(chosen.status(), await chosen.text()).toBe(200)
    }
    await writeFile(ACCOUNTS_FILE, JSON.stringify(accounts))
  } finally {
    // Restore the switch whatever happened, also if disposing fails.
    try {
      await visitor?.dispose()
    } finally {
      if (!wasOpen) await setRegistration(page, false)
    }
  }
})

async function setRegistration(page: Page, open: boolean) {
  const res = await page.request.put('/api/admin/registration', { data: { open } })
  expect(res.status(), await res.text()).toBe(200)
}
