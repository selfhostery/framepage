import { expect, test, type Page } from '@playwright/test'
import { type AccountKey } from './env'
import { signInAs } from './fixtures'

// The movie page: details and the user's own band "Mine" (status dropdown,
// half-star rating, removal with undo).
//
// A list belongs to its account, and tests run in parallel, so every test signs
// in as an account of its own (ACCOUNT_KEYS in env.ts).

async function start(page: Page, key: AccountKey, tmdbId?: number, status = 'planning') {
  await signInAs(page, key)
  if (tmdbId !== undefined) {
    const res = await page.request.post('/api/list', { data: { tmdbId, status, lang: 'en' } })
    expect(res.status(), await res.text()).toBeLessThan(300)
  }
}

const mine = (page: Page, name = 'Mine') => page.getByRole('region', { name })
const status = (page: Page, label = 'Status', region = 'Mine') => mine(page, region).getByRole('button', { name: new RegExp(`^${label} `) })
const statusList = (page: Page) => mine(page).getByRole('listbox', { name: 'Status' })
const stars = (page: Page) => mine(page).getByRole('slider', { name: 'My rating' })
const toast = (page: Page) => page.getByRole('status')

async function pickStatus(page: Page, name: RegExp) {
  await status(page).click()
  await statusList(page).getByRole('option', { name }).click()
}

/** Clicks the half of a star that gives this rating (7.5 → the left half of star 8). */
async function rate(page: Page, name: string) {
  await mine(page).getByTitle(`${name} out of 10`, { exact: true }).click()
}

test('opens from my list and shows the details', async ({ page }) => {
  await start(page, 'movieDetails', 157336)
  await page.goto('/')
  await page.getByRole('list', { name: 'My list' }).getByRole('link', { name: /Interstellar/ }).click()

  await expect(page).toHaveURL(/\/movies\/157336$/)
  await expect(page.getByRole('heading', { level: 1, name: 'Interstellar' })).toBeVisible()
  await expect(page.getByText('2014 · 2h 49m · Christopher Nolan')).toBeVisible()
  await expect(page.getByText('★ 8.4')).toBeVisible()
  const about = page.getByRole('region', { name: 'About' })
  await expect(about).toContainText('Christopher Nolan')
  await expect(about).toContainText('November 5, 2014')
  await expect(about).toContainText('Adventure, Drama, Science Fiction')
  await expect(page.getByRole('link', { name: 'Open on TMDB ↗' })).toHaveAttribute('href', 'https://www.themoviedb.org/movie/157336')
  await expect(status(page)).toContainText('Plan to watch')
  await expect(stars(page)).toHaveAttribute('aria-valuetext', 'No rating')
  await expect(mine(page).getByText('—', { exact: true })).toBeVisible()
  await expect(mine(page).getByText(/^Added on /)).toBeVisible()
  await expect(page.getByLabel('Note')).toHaveCount(0)
})

test('status: pick from the dropdown, also with the keyboard', async ({ page }) => {
  await start(page, 'movieStatus', 329865)
  await page.goto('/movies/329865')
  await expect(status(page)).toHaveAttribute('aria-expanded', 'false')
  await status(page).click()
  await expect(statusList(page).getByRole('option')).toHaveText([/Plan to watch/, /Watched/, /Dropped/])
  await expect(statusList(page).getByRole('option', { name: /Plan to watch/ })).toHaveAttribute('aria-selected', 'true')
  await statusList(page).getByRole('option', { name: /Watched/ }).click()
  await expect(statusList(page)).toBeHidden()
  await expect(status(page)).toContainText('Watched')
  await page.reload()
  await expect(status(page)).toContainText('Watched')

  // Keyboard: ↓ opens, ↓ moves, Enter picks; Escape closes without a change.
  await status(page).focus()
  await page.keyboard.press('ArrowDown')
  await page.keyboard.press('ArrowDown')
  await page.keyboard.press('Enter')
  await expect(status(page)).toContainText('Dropped')
  await page.keyboard.press('ArrowDown')
  await expect(statusList(page)).toBeVisible()
  await page.keyboard.press('Escape')
  await expect(statusList(page)).toBeHidden()
  await expect(status(page)).toContainText('Dropped')

  await pickStatus(page, /Watched/)
  await page.getByRole('link', { name: 'My list' }).click()
  await expect(page.getByRole('list', { name: 'My list' })).toContainText('Watched')
})

test('rating with halves: pick 7.5, keep after reload, show it in my list, clear', async ({ page }) => {
  await start(page, 'movieRating', 27205, 'completed')
  await page.goto('/movies/27205')
  await rate(page, '7.5')
  await expect(stars(page)).toHaveAttribute('aria-valuenow', '7.5')
  await expect(mine(page).getByText('7.5', { exact: true })).toBeVisible()
  await page.reload()
  await expect(stars(page)).toHaveAttribute('aria-valuetext', '7.5 out of 10')

  await page.goto('/')
  await expect(page.getByRole('list', { name: 'My list' })).toContainText('★ 7.5')
  await page.goto('/movies/27205')
  await rate(page, '10')
  await expect(mine(page).getByText('10', { exact: true })).toBeVisible()
  await mine(page).getByRole('button', { name: 'Clear' }).click()
  await expect(stars(page)).toHaveAttribute('aria-valuetext', 'No rating')
  await page.reload()
  await expect(stars(page)).toHaveAttribute('aria-valuetext', 'No rating')
})

test('rating: clicking the same value clears it; the keyboard moves by a half', async ({ page }) => {
  await start(page, 'movieKeys', 27205, 'completed')
  await page.goto('/movies/27205')
  await rate(page, '0.5')
  await expect(mine(page).getByText('0.5', { exact: true })).toBeVisible()
  await rate(page, '0.5')
  await expect(stars(page)).toHaveAttribute('aria-valuetext', 'No rating')

  await stars(page).focus()
  await page.keyboard.press('End')
  await expect(stars(page)).toHaveAttribute('aria-valuenow', '10')
  await page.keyboard.press('ArrowLeft')
  await page.keyboard.press('ArrowLeft')
  await page.keyboard.press('ArrowLeft')
  await expect(stars(page)).toHaveAttribute('aria-valuenow', '8.5')
  await page.keyboard.press('ArrowRight')
  await expect(stars(page)).toHaveAttribute('aria-valuenow', '9')
  // Quick presses are saved one after another: the server must end with the last value.
  await expect
    .poll(async () => (await (await page.request.get('/api/movies/tmdb/27205?lang=en')).json()).entry.rating)
    .toBe(9)
  await page.reload()
  await expect(stars(page)).toHaveAttribute('aria-valuenow', '9')
  await stars(page).focus()
  await page.keyboard.press('Delete')
  await expect(stars(page)).toHaveAttribute('aria-valuetext', 'No rating')
})

test('a change the server refuses is taken back, with a message', async ({ page }) => {
  await start(page, 'movieErrors', 129)
  await page.goto('/movies/129')
  await page.route('**/api/list/*', (route) =>
    route.request().method() === 'PATCH'
      ? route.fulfill({ status: 500, json: { error: { code: 'internal', message: 'internal server error' } } })
      : route.continue(),
  )
  await rate(page, '8')
  await expect(page.getByRole('alert')).toHaveText('Something went wrong. Try again.')
  await expect(stars(page)).toHaveAttribute('aria-valuetext', 'No rating')
  await page.unroute('**/api/list/*')
  await page.reload()
  await expect(stars(page)).toHaveAttribute('aria-valuetext', 'No rating')
})

test('remove from my list, then undo brings everything back', async ({ page }) => {
  await start(page, 'movieRemove', 496243)
  await page.goto('/movies/496243')
  await pickStatus(page, /Watched/)
  await rate(page, '9.5')
  await expect(stars(page)).toHaveAttribute('aria-valuenow', '9.5')
  const added = await mine(page).getByText(/^Added on /).textContent()

  await mine(page).getByRole('button', { name: 'Remove from my list' }).click()
  await expect(toast(page)).toContainText('“Parasite” removed from your list')
  await expect(mine(page)).toContainText('This movie isn’t in your list.')

  await toast(page).getByRole('button', { name: 'Undo' }).click()
  await expect(status(page)).toContainText('Watched')
  await expect(stars(page)).toHaveAttribute('aria-valuenow', '9.5')
  await expect(mine(page).getByText(/^Added on /)).toHaveText(added!)
})

test('removed for good: the page offers to add it again', async ({ page }) => {
  await start(page, 'movieAddAgain', 157336)
  await page.goto('/movies/157336')
  await mine(page).getByRole('button', { name: 'Remove from my list' }).click()
  await expect(mine(page)).toContainText('This movie isn’t in your list.')
  await page.goto('/')
  await expect(page.getByText('Your list is empty')).toBeVisible()

  await page.goto('/movies/157336')
  await mine(page).getByRole('button', { name: 'Add to my list' }).click()
  await expect(status(page)).toContainText('Plan to watch')
})

test('a direct link works for a movie that is not in my list', async ({ page }) => {
  await start(page, 'movieDirect')
  await page.goto('/movies/329865')
  await expect(page.getByRole('heading', { level: 1, name: 'Arrival' })).toBeVisible()
  await expect(mine(page)).toContainText('This movie isn’t in your list.')
  await mine(page).getByRole('button', { name: 'Add with another status' }).click()
  await mine(page).getByRole('menuitem', { name: 'Watched' }).click()
  await expect(status(page)).toContainText('Watched')
})

test('a wrong address says the movie is not found', async ({ page }) => {
  await start(page, 'searcher')
  await page.goto('/movies/1')
  await expect(page.getByRole('alert')).toHaveText('TMDB has no such movie.')
  await page.goto('/movies/abc')
  await expect(page.getByText('TMDB has no such movie.')).toBeVisible()
})

test('the movie page works in Russian', async ({ page }) => {
  await start(page, 'movieRussian', 129)
  expect((await page.request.patch('/api/me', { data: { locale: 'ru' } })).status()).toBe(200)
  await page.goto('/movies/129')
  await expect(page.getByRole('heading', { level: 1, name: 'Унесённые призраками' })).toBeVisible()
  const about = page.getByRole('region', { name: 'О фильме' })
  await expect(about).toContainText('Хаяо Миядзаки')
  await expect(about).toContainText('20 июля 2001')
  const moi = mine(page, 'Моё')
  await expect(status(page, 'Статус', 'Моё')).toContainText('Хочу посмотреть')
  await moi.getByTitle('6,5 из 10', { exact: true }).click()
  await expect(moi.getByText('6,5', { exact: true })).toBeVisible()
  await expect(moi.getByRole('slider', { name: 'Моя оценка' })).toHaveAttribute('aria-valuetext', '6,5 из 10')
  await page.goto('/')
  await expect(page.getByRole('list', { name: 'Мой список' })).toContainText('★ 6,5')
})
