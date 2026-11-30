import { expect, type Page } from '@playwright/test'
import { account, movieId, moviePath, type AccountKey } from './env'

// Small helpers shared by UI tests.

/** Fills the first-run form (e-mail, password, repeat). */
export async function fillAccountForm(page: Page, email: string, password: string, repeat = password) {
  await page.getByLabel('E-mail').fill(email)
  await page.getByLabel('Password', { exact: true }).fill(password)
  await page.getByLabel('Repeat password').fill(repeat)
}

/** Fills the sign-in form like a person and presses the button. */
export async function signInWithForm(page: Page, email: string, password: string) {
  await page.getByLabel('E-mail').fill(email)
  await page.getByLabel('Password').fill(password)
  await page.getByRole('button', { name: 'Sign in' }).click()
}

/**
 * Signs in through the API: a NEW session for this page's browser context.
 * Use it when a test would end its session (sign out) — never touch the shared
 * administrator session that other tests run with. A sign-in deletes the session
 * the browser came with, so the context's cookies are dropped first (the shared
 * session is only forgotten by this context, not deleted on the server).
 */
export async function startOwnSession(page: Page, email: string, password: string) {
  await page.context().clearCookies()
  const res = await page.request.post('/api/auth/login', { data: { email, password } })
  expect(res.status(), await res.text()).toBe(200)
}

/** Signs in (through the API) as one of the test accounts made for tests that change their own settings. */
export async function signInAs(page: Page, key: AccountKey): Promise<{ email: string; password: string }> {
  const a = account(key)
  await startOwnSession(page, a.email, a.password)
  return a
}

/**
 * Opens a movie's page. Only movies in the shared catalog have one, so the movie
 * is opened through the API first, as a preview does (it imports a new movie).
 */
export async function gotoMovie(page: Page, tmdbId: number) {
  const res = await page.request.get(`/api/movies/${movieId(tmdbId)}?lang=en`)
  expect(res.status(), await res.text()).toBe(200)
  await page.goto(moviePath(tmdbId))
}
