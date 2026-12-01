import { expect, test, type Page } from '@playwright/test'
import { ADMIN_STATE, tmdbKeys, type TMDBKeys } from './env'
import { gotoMovie } from './fixtures'

// The administrator sets the server's MDBList key (checked against the fake
// MDBList, which lives inside the fake TMDB's process).
//
// Like the TMDB key, it is ONE setting for the whole server and UI tests run in
// parallel; global.setup.ts saves a working key for every other test (the
// background job needs it to fetch ratings). So this file runs on its own, in
// the same last project as tmdb-key.spec.ts (playwright.config.ts), serially,
// starting from "no key". It ends with a working key put back, so nothing that
// runs later (or a reused stand) is left without ratings. No other spec may
// delete or replace the key.

test.describe.configure({ mode: 'serial' })

let keys: TMDBKeys
const section = (page: Page) => page.getByRole('region', { name: 'MDBList key' })
const keyField = (page: Page) => section(page).getByLabel('MDBList key')
const check = (page: Page) => section(page).getByRole('button', { name: 'Check and save' })
const masked = (last4: string) => `••••••••••••${last4}`

type Saved = { configured: boolean; last4: string | null; checkedAt: string | null }
const none: Saved = { configured: false, last4: null, checkedAt: null }

/** What the server really holds, asked through the API. */
async function savedKey(page: Page) {
  return (await (await page.request.get('/api/admin/mdblist')).json()) as Saved
}

async function setKey(baseURL: string | undefined, playwright: typeof import('@playwright/test').request, key: string | null) {
  const ctx = await playwright.newContext({ baseURL, storageState: ADMIN_STATE })
  const res =
    key === null
      ? await ctx.delete('/api/admin/mdblist', { headers: { 'Content-Type': 'application/json' } })
      : await ctx.put('/api/admin/mdblist', { data: { key } })
  expect(res.status()).toBe(key === null ? 204 : 200)
  await ctx.dispose()
}

async function openServerSettings(page: Page) {
  await page.goto('/server')
  await expect(page.getByRole('heading', { level: 1, name: 'Server settings' })).toBeVisible()
}

test.beforeAll(async ({ playwright, baseURL }) => {
  keys = await tmdbKeys()
  await setKey(baseURL, playwright.request, null)
})

test.afterAll(async ({ playwright, baseURL }) => {
  await setKey(baseURL, playwright.request, keys.mdblist)
})

test('no key yet: the section explains what it is for and where to get a key', async ({ page }) => {
  await openServerSettings(page)
  const s = section(page)
  await expect(
    s.getByText('Ratings from IMDb, Rotten Tomatoes and Metacritic on movie pages. Get a free key at mdblist.com → Preferences → API Access (1,000 requests a day).'),
  ).toBeVisible()
  await expect(keyField(page)).toBeVisible()
  await expect(s.getByText('Where to get it: mdblist.com → Preferences → API Access.')).toBeVisible()
})

test('no key: a movie shows only its TMDB rating, even one whose other ratings were fetched before', async ({ page }) => {
  // Interstellar got every rating while the main project ran with a key.
  await gotoMovie(page, 157336)
  const row = page.getByRole('list', { name: 'Ratings' })
  await expect(row.getByRole('link', { name: /^TMDB 8\.4/ })).toBeVisible()
  await expect(row.getByRole('listitem')).toHaveCount(1)
  const id = new URL(page.url()).pathname.split('/').pop()
  const m = (await (await page.request.get(`/api/movies/${id}?lang=en`)).json()) as { ratings: Record<string, unknown> }
  expect([m.ratings.imdb, m.ratings.rottenTomatoes, m.ratings.metacritic]).toEqual([null, null, null])
})

test('no key yet: wrong keys are explained and nothing is saved', async ({ page }) => {
  await openServerSettings(page)
  const s = section(page)

  await check(page).click()
  await expect(s.getByText('Fill this in.')).toBeVisible()

  await keyField(page).fill('hello world')
  await check(page).click()
  await expect(s.getByText('This doesn’t look like an MDBList key.', { exact: false })).toBeVisible()

  await keyField(page).fill(keys.mdblistRejected)
  await check(page).click()
  await expect(s.getByText('MDBList didn’t accept this key. Check that you copied all of it.')).toBeVisible()

  await keyField(page).fill(keys.mdblistBroken)
  await check(page).click()
  await expect(s.getByRole('alert')).toHaveText('MDBList is not responding right now. The key was not saved: try again in a minute.')

  await keyField(page).fill(keys.mdblistBusy)
  await check(page).click()
  await expect(s.getByRole('alert')).toHaveText('MDBList asks to slow down. Try again in a minute.')

  expect(await savedKey(page)).toEqual(none)
  await page.reload()
  await expect(keyField(page)).toBeVisible()
})

test('a working key is saved by the button, shown only by its last four characters', async ({ page }) => {
  await openServerSettings(page)
  const s = section(page)
  await keyField(page).fill(`  ${keys.mdblist}  `)
  // Nothing is checked until the button is pressed.
  await expect(s.getByText('Checking the key with MDBList…')).toHaveCount(0)
  expect(await savedKey(page)).toEqual(none)

  await check(page).click()
  await expect(s.getByText('Key works')).toBeVisible()
  await expect(s.getByText(masked(keys.mdblist.slice(-4)))).toBeVisible()
  await expect(s.getByText(/^Checked /)).toBeVisible()
  await expect(s.getByRole('status')).toContainText('Key saved')
  await expect(page.getByText(keys.mdblist.slice(0, 20))).toHaveCount(0)

  await page.reload()
  await expect(section(page).getByText('Key works')).toBeVisible()
  expect(await savedKey(page)).toMatchObject({ configured: true, last4: keys.mdblist.slice(-4) })
})

test('replacing the key: cancel keeps the old one, a failed check keeps it, a good key replaces it', async ({ page }) => {
  await openServerSettings(page)
  const s = section(page)
  await s.getByRole('button', { name: 'Replace key' }).click()
  await s.getByRole('button', { name: 'Cancel' }).click()
  await expect(s.getByText('Key works')).toBeVisible()

  await s.getByRole('button', { name: 'Replace key' }).click()
  await keyField(page).fill(keys.mdblistRejected)
  await check(page).click()
  await expect(s.getByText('MDBList didn’t accept this key.', { exact: false })).toBeVisible()
  expect(await savedKey(page)).toMatchObject({ configured: true, last4: keys.mdblist.slice(-4) })

  await keyField(page).fill(keys.mdblist)
  await check(page).click()
  await expect(s.getByRole('status')).toContainText('Key saved')
  await expect(s.getByText(masked(keys.mdblist.slice(-4)))).toBeVisible()
})

test('deleting the key asks first', async ({ page }) => {
  await openServerSettings(page)
  const s = section(page)
  await s.getByRole('button', { name: 'Delete key' }).click()
  const dialog = s.getByRole('alertdialog', { name: 'Delete the MDBList key?' })
  await expect(dialog).toContainText('No new ratings are loaded until a new key is set. The ratings already loaded stay.')
  await dialog.getByRole('button', { name: 'Cancel' }).click()
  await expect(s.getByText('Key works')).toBeVisible()
  expect(await savedKey(page)).toMatchObject({ configured: true })

  await s.getByRole('button', { name: 'Delete key' }).click()
  await s.getByRole('alertdialog').getByRole('button', { name: 'Delete', exact: true }).click()
  await expect(keyField(page)).toBeVisible()
  expect(await savedKey(page)).toEqual(none)
  await page.reload()
  await expect(keyField(page)).toBeVisible()
})

test.describe('in Russian', () => {
  test.use({ locale: 'ru-RU' })

  test('the section and its answers are in Russian', async ({ page }) => {
    await page.goto('/server')
    await expect(page.getByRole('heading', { level: 1, name: 'Настройки сервера' })).toBeVisible()
    const s = page.getByRole('region', { name: 'Ключ MDBList' })
    await expect(s.getByText('Оценки IMDb, Rotten Tomatoes и Metacritic на странице фильма.', { exact: false })).toBeVisible()
    await s.getByLabel('Ключ MDBList').fill(keys.mdblistRejected)
    await s.getByRole('button', { name: 'Проверить и сохранить' }).click()
    await expect(s.getByText('MDBList не принял этот ключ.', { exact: false })).toBeVisible()
    await s.getByLabel('Ключ MDBList').fill(keys.mdblist)
    await s.getByRole('button', { name: 'Проверить и сохранить' }).click()
    await expect(s.getByText('Ключ работает')).toBeVisible()
    await expect(s.getByText(/^Проверен /)).toBeVisible()
    await s.getByRole('button', { name: 'Удалить ключ' }).click()
    await s.getByRole('alertdialog').getByRole('button', { name: 'Удалить', exact: true }).click()
    await expect(s.getByLabel('Ключ MDBList')).toBeVisible()
  })
})
