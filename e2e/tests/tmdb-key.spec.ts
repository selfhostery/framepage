import { expect, test, type Page } from '@playwright/test'
import { ADMIN_STATE, SIGNED_OUT, tmdbKeys, type TMDBKeys } from './env'
import { signInAs } from './fixtures'

// The administrator sets the server's TMDB key (checked against the fake TMDB).
//
// The key is ONE setting for the whole server, and UI tests run in parallel.
// Every other test needs a working key (search and adding use it): global.setup.ts
// saves one. So this file runs on its own, in the "tmdb-key" project, after all
// the others have finished (playwright.config.ts). Its tests run in order in one
// worker (serial), start from "no key" and end with the key deleted. No other
// spec may delete or replace the key; one that needs a state without a key
// belongs here, or plays the server's answers with page.route.

test.describe.configure({ mode: 'serial' })

let keys: TMDBKeys
const section = (page: Page) => page.getByRole('region', { name: 'TMDB key' })
const keyField = (page: Page) => section(page).getByLabel('TMDB key')
const check = (page: Page) => section(page).getByRole('button', { name: 'Check and save' })
const masked = (last4: string) => `••••••••••••${last4}`

/** What the server really holds, asked through the API. */
async function savedKey(page: Page) {
  return (await (await page.request.get('/api/admin/tmdb')).json()) as { configured: boolean; format: string | null; last4: string | null; checkedAt: string | null }
}

async function clearKey(baseURL: string | undefined, playwright: typeof import('@playwright/test').request) {
  const ctx = await playwright.newContext({ baseURL, storageState: ADMIN_STATE })
  const res = await ctx.delete('/api/admin/tmdb', { headers: { 'Content-Type': 'application/json' } })
  expect(res.status()).toBe(204)
  await ctx.dispose()
}

async function openServerSettings(page: Page) {
  await page.goto('/server')
  await expect(page.getByRole('heading', { level: 1, name: 'Server settings' })).toBeVisible()
}

/**
 * Pastes text into a field like a paste does: all at once, with no key presses.
 * (The clipboard itself isn't available on the stand's plain http address.)
 */
async function paste(page: Page, field: ReturnType<Page['getByLabel']>, text: string) {
  await field.focus()
  await page.keyboard.insertText(text)
}

test.beforeAll(async ({ playwright, baseURL }) => {
  keys = await tmdbKeys()
  await clearKey(baseURL, playwright.request)
})

test.afterAll(async ({ playwright, baseURL }) => {
  await clearKey(baseURL, playwright.request)
})

// The footer's TMDB attribution is always there, with or without a key (footer.spec.ts has the rest of the footer).
const footer = (page: Page) => page.getByRole('contentinfo')
const tmdbNotice = (page: Page) => footer(page).getByText('This product uses the TMDB API but is not endorsed or certified by TMDB.')
const tmdbLogo = (page: Page) => footer(page).getByRole('link', { name: 'The Movie Database (TMDB)' })

test('no key yet: the footer still has TMDB’s attribution, also on the sign-in page', async ({ page, browser }) => {
  await page.goto('/')
  await expect(footer(page).getByRole('link', { name: 'Powered by Framepage' })).toBeVisible()
  await expect(tmdbNotice(page)).toBeVisible()
  await expect(tmdbLogo(page)).toBeVisible()

  const visitor = await browser.newContext({ storageState: SIGNED_OUT })
  const signIn = await visitor.newPage()
  await signIn.goto('/login')
  await expect(footer(signIn).getByRole('link', { name: 'Powered by Framepage' })).toBeVisible()
  await expect(footer(signIn).getByText('This product uses the TMDB API but is not endorsed or certified by TMDB.')).toBeVisible()
  await visitor.close()
})

test('no key yet: search offers the catalog only and points the administrator to the settings', async ({ page }) => {
  await page.goto('/')
  await page.getByRole('combobox', { name: 'Search movies' }).fill('interstellar')
  const results = page.getByRole('listbox', { name: 'Search results' })
  await expect(results).toContainText('Only the catalog is searched: no TMDB key is set, so movies and series that aren’t in the catalog yet can’t be found.')
  await results.getByRole('link', { name: 'Add the key →' }).click()
  await expect(page.getByRole('heading', { level: 1, name: 'Server settings' })).toBeVisible()
})

test('no key yet: a regular user just searches the catalog, with no word about TMDB', async ({ page }) => {
  await signInAs(page, 'searcher') // only searches: its library stays empty
  await page.goto('/')
  await page.getByRole('combobox', { name: 'Search movies' }).fill('interstellar')
  const results = page.getByRole('listbox', { name: 'Search results' })
  await expect(results).not.toContainText('Searching…')
  await expect(results).not.toContainText('TMDB')
  await expect(results.getByRole('link', { name: 'Add the key →' })).toHaveCount(0)
})

test('no key yet: wrong keys are explained and nothing is saved', async ({ page }) => {
  await openServerSettings(page)
  const s = section(page)
  await expect(keyField(page)).toBeVisible()
  await expect(s.getByText('Where to get it: themoviedb.org → Settings → API.')).toBeVisible()

  await check(page).click()
  await expect(s.getByText('Fill this in.')).toBeVisible()

  await keyField(page).fill('hello world')
  await check(page).click()
  await expect(s.getByText('This doesn’t look like a TMDB key.', { exact: false })).toBeVisible()

  await keyField(page).fill(keys.rejected)
  await check(page).click()
  await expect(s.getByText('TMDB didn’t accept this key. Check that you copied all of it.')).toBeVisible()

  await keyField(page).fill(keys.broken)
  await check(page).click()
  await expect(s.getByRole('alert')).toHaveText('TMDB is not responding right now. The key was not saved: try again in a minute.')

  await keyField(page).fill(keys.busy)
  await check(page).click()
  await expect(s.getByRole('alert')).toHaveText('TMDB asks to slow down. Try again in a minute.')

  expect(await savedKey(page)).toEqual({ configured: false, format: null, last4: null, checkedAt: null })
  await page.reload()
  await expect(keyField(page)).toBeVisible()
  await expect(s.getByText('Key works', { exact: false })).toHaveCount(0)
})

test('pasting does nothing by itself; the administrator saves with the button', async ({ page }) => {
  await openServerSettings(page)
  const s = section(page)
  await paste(page, keyField(page), `  ${keys.token}\n`)
  await expect(keyField(page)).toHaveValue(`  ${keys.token}`) // the single-line field drops the newline

  // Nothing was checked or saved on paste.
  await page.waitForTimeout(500)
  await expect(s.getByText('Checking the key with TMDB…')).toHaveCount(0)
  expect(await savedKey(page)).toEqual({ configured: false, format: null, last4: null, checkedAt: null })

  await check(page).click()
  await expect(s.getByText('Key works · API Read Access Token')).toBeVisible()
  await expect(s.getByText(masked(keys.token.slice(-4)))).toBeVisible()
  await expect(s.getByText(/^Checked /)).toBeVisible()
  // The page never shows the key itself.
  await expect(page.getByText(keys.token.slice(0, 20))).toHaveCount(0)

  await page.reload()
  await expect(section(page).getByText('Key works · API Read Access Token')).toBeVisible()
  await expect(tmdbNotice(page)).toBeVisible()
})

test('replacing the key: cancel keeps the old one, a failed check keeps it, an API key is detected', async ({ page }) => {
  await openServerSettings(page)
  const s = section(page)
  await s.getByRole('button', { name: 'Replace key' }).click()
  await s.getByRole('button', { name: 'Cancel' }).click()
  await expect(s.getByText('Key works · API Read Access Token')).toBeVisible()

  await s.getByRole('button', { name: 'Replace key' }).click()
  await keyField(page).fill(keys.rejected)
  await check(page).click()
  await expect(s.getByText('TMDB didn’t accept this key.', { exact: false })).toBeVisible()
  // A failed replacement keeps the working key on the server.
  expect(await savedKey(page)).toMatchObject({ configured: true, format: 'token', last4: keys.token.slice(-4) })

  await keyField(page).fill(keys.apiKey)
  await check(page).click()
  await expect(s.getByText('Key works · API Key')).toBeVisible()
  await expect(s.getByText(masked(keys.apiKey.slice(-4)))).toBeVisible()
  await expect(s.getByRole('status')).toHaveText('✓ Key saved')
})

test('deleting the key asks first', async ({ page }) => {
  await openServerSettings(page)
  const s = section(page)
  await s.getByRole('button', { name: 'Delete key' }).click()
  const dialog = s.getByRole('alertdialog', { name: 'Delete the TMDB key?' })
  await expect(dialog).toContainText('Everything that needs TMDB stops until a new key is set.')
  await dialog.getByRole('button', { name: 'Cancel' }).click()
  await expect(s.getByText('Key works · API Key')).toBeVisible()
  expect(await savedKey(page)).toMatchObject({ configured: true })

  await s.getByRole('button', { name: 'Delete key' }).click()
  await s.getByRole('alertdialog').getByRole('button', { name: 'Delete', exact: true }).click()
  await expect(keyField(page)).toBeVisible()
  await expect(tmdbNotice(page)).toBeVisible() // TMDB's data stays in the catalog: the attribution stays
  expect(await savedKey(page)).toEqual({ configured: false, format: null, last4: null, checkedAt: null })
  await page.reload()
  await expect(keyField(page)).toBeVisible()
  await expect(tmdbNotice(page)).toBeVisible()
})

test.describe('in Russian', () => {
  test.use({ locale: 'ru-RU' })

  test('the section and its answers are in Russian', async ({ page }) => {
    await russian(page)
  })
})

async function russian(page: Page) {
  await page.goto('/server')
  await expect(page.getByRole('heading', { level: 1, name: 'Настройки сервера' })).toBeVisible()
  const s = page.getByRole('region', { name: 'Ключ TMDB' })
  await s.getByLabel('Ключ TMDB').fill(keys.rejected)
  await s.getByRole('button', { name: 'Проверить и сохранить' }).click()
  await expect(s.getByText('TMDB не принял этот ключ.', { exact: false })).toBeVisible()
  await s.getByLabel('Ключ TMDB').fill(keys.apiKey)
  await s.getByRole('button', { name: 'Проверить и сохранить' }).click()
  await expect(s.getByText('Ключ работает · API Key')).toBeVisible()
  await expect(s.getByText(/^Проверен /)).toBeVisible()
  await s.getByRole('button', { name: 'Удалить ключ' }).click()
  await s.getByRole('alertdialog').getByRole('button', { name: 'Удалить', exact: true }).click()
  await expect(s.getByLabel('Ключ TMDB')).toBeVisible()
}

test('a regular user does not see server settings', async ({ page }) => {
  // The server refuses a non-administrator too (API tests); here the page for it is not offered.
  await page.route('**/api/me', async (route) => {
    const res = await route.fetch()
    const me = await res.json()
    await route.fulfill({ response: res, json: { ...me, role: 'user' } })
  })
  await page.goto('/server')
  // The app sends a user away from the page: waited for, so the checks below see the account the route gave.
  await expect(page).toHaveURL((url) => url.pathname === '/')
  await expect(page.getByRole('heading', { level: 1, name: 'Server settings' })).toHaveCount(0)
  await expect(page.getByRole('link', { name: 'Server settings' })).toHaveCount(0)
  // A request still in the route (the account asked again) must not outlive the test.
  await page.unrouteAll({ behavior: 'wait' })
})
