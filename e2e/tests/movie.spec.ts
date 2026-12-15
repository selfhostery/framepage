import { expect, test, type Page, type Response } from '@playwright/test'
import { movieId, moviePath, type AccountKey } from './env'
import { gotoMovie, signInAs } from './fixtures'

// The movie page: details and the user's own band "Mine" (status dropdown,
// half-star rating, removal with undo).
//
// A library belongs to its account, and tests run in parallel, so every test signs
// in as an account of its own (ACCOUNT_KEYS in env.ts).

async function start(page: Page, key: AccountKey, tmdbId?: number, status = 'planning') {
  await signInAs(page, key)
  if (tmdbId !== undefined) {
    const res = await page.request.post('/api/library?lang=en', { data: { id: movieId(tmdbId), status } })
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

/** Runs an action and waits until the server has answered the save it causes, so a reload sees it. */
async function saved(page: Page, action: () => Promise<void>) {
  const done = page.waitForResponse((r) => r.request().method() === 'PATCH' && /\/api\/library\/[0-9a-z]{10}$/.test(new URL(r.url()).pathname) && r.ok())
  await action()
  await done
}

const movieRequest = (r: Response) => r.request().method() === 'GET' && /\/api\/movies\/[0-9a-z]{10}$/.test(new URL(r.url()).pathname)

/** Clicks the half of a star that gives this rating (7.5 → the left half of star 8). */
async function rate(page: Page, name: string) {
  await mine(page).getByTitle(`${name} out of 10`, { exact: true }).click()
}

test('opens from my movies and shows the details', async ({ page }) => {
  await start(page, 'movieDetails', 157336, 'completed')
  await page.goto('/movies')
  await page.getByRole('list', { name: 'My movies' }).getByRole('link', { name: /Interstellar/ }).click()

  await expect(page).toHaveURL(new RegExp(`${moviePath(157336)}$`))
  await expect(page.getByRole('heading', { level: 1, name: 'Interstellar' })).toBeVisible()
  await expect(page.getByText('2014 · PG-13 · 2h 49m · Christopher Nolan')).toBeVisible()
  await expect(page.getByRole('list').filter({ hasText: 'Science Fiction' }).first()).toContainText('Adventure')
  // The old "About" section is gone: its facts are in the hero and in the facts card.
  await expect(page.getByRole('region', { name: 'About' })).toHaveCount(0)
  // TMDB's own vote is a tile in the hero's ratings row, and the link to TMDB.
  await expect(page.getByRole('list', { name: 'Ratings' }).getByRole('link', { name: 'TMDB 8.4, 37.2K votes' })).toHaveAttribute(
    'href',
    'https://www.themoviedb.org/movie/157336',
  )
  await expect(page.getByRole('complementary', { name: 'About the movie' })).not.toContainText('TMDB rating')
  await expect(status(page)).toContainText('Watched')
  await expect(stars(page)).toHaveAttribute('aria-valuetext', 'No rating')
  // No rating is 0 on the slider, which starts at 0 (never below its minimum).
  await expect(stars(page)).toHaveAttribute('aria-valuenow', '0')
  await expect(stars(page)).toHaveAttribute('aria-valuemin', '0')
  await expect(stars(page)).toHaveAttribute('aria-valuemax', '10')
  await expect(mine(page).getByText('—', { exact: true })).toBeVisible()
  await expect(mine(page).getByText(/^Added on /)).toBeVisible()
})

test('status: pick from the dropdown, also with the keyboard', async ({ page }) => {
  await start(page, 'movieStatus', 329865)
  await gotoMovie(page, 329865)
  await expect(status(page)).toHaveAttribute('aria-expanded', 'false')
  await status(page).click()
  await expect(statusList(page).getByRole('option')).toHaveText([/Plan to watch/, /Watching/, /Watched/, /Dropped/])
  await expect(statusList(page).getByRole('option', { name: /Plan to watch/ })).toHaveAttribute('aria-selected', 'true')
  await saved(page, () => statusList(page).getByRole('option', { name: /Watched/ }).click())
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
  // The highlighted option is announced through aria-activedescendant on the focused button.
  const highlighted = async () => page.locator(`[id="${await status(page).getAttribute('aria-activedescendant')}"]`)
  await expect(await highlighted()).toContainText('Dropped')
  await page.keyboard.press('ArrowDown')
  await expect(await highlighted()).toContainText('Plan to watch')
  await page.keyboard.press('ArrowUp')
  await expect(await highlighted()).toContainText('Dropped')
  await page.keyboard.press('Escape')
  await expect(statusList(page)).toBeHidden()
  await expect(status(page)).toContainText('Dropped')

  await pickStatus(page, /Watched/)
  await page.getByRole('group', { name: 'Library' }).getByRole('link', { name: 'Movies' }).click()
  await expect(page.getByRole('list', { name: 'My movies' })).toContainText('Watched')
})

test('rating with halves: pick 7.5, keep after reload, show it in my movies, clear', async ({ page }) => {
  await start(page, 'movieRating', 27205, 'completed')
  await gotoMovie(page, 27205)
  await saved(page, () => rate(page, '7.5'))
  await expect(stars(page)).toHaveAttribute('aria-valuenow', '7.5')
  await expect(mine(page).getByText('7.5', { exact: true })).toBeVisible()
  await page.reload()
  await expect(stars(page)).toHaveAttribute('aria-valuetext', '7.5 out of 10')

  await page.goto('/movies')
  await expect(page.getByRole('list', { name: 'My movies' })).toContainText('★ 7.5')
  await gotoMovie(page, 27205)
  await saved(page, () => rate(page, '10'))
  await expect(mine(page).getByText('10', { exact: true })).toBeVisible()
  await saved(page, () => mine(page).getByRole('button', { name: 'Clear' }).click())
  await expect(stars(page)).toHaveAttribute('aria-valuetext', 'No rating')
  await page.reload()
  await expect(stars(page)).toHaveAttribute('aria-valuetext', 'No rating')
})

test('rating: clicking the same value clears it; the keyboard moves by a half', async ({ page }) => {
  await start(page, 'movieKeys', 27205, 'completed')
  await gotoMovie(page, 27205)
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
    .poll(async () => (await (await page.request.get(`/api/movies/${movieId(27205)}?lang=en`)).json()).entry.rating)
    .toBe(9)
  await page.reload()
  await expect(stars(page)).toHaveAttribute('aria-valuenow', '9')
  await stars(page).focus()
  await page.keyboard.press('Delete')
  await expect(stars(page)).toHaveAttribute('aria-valuetext', 'No rating')
})

test('a change the server refuses is taken back, with a message', async ({ page }) => {
  await start(page, 'movieErrors', 129, 'completed') // rated below: a planned movie has no rating
  await gotoMovie(page, 129)
  await page.route('**/api/library/*', (route) =>
    route.request().method() === 'PATCH'
      ? route.fulfill({ status: 500, json: { error: { code: 'internal', message: 'internal server error' } } })
      : route.continue(),
  )
  // After taking the change back, the page asks the server what is really there.
  const refetched = page.waitForResponse(movieRequest)
  await rate(page, '8')
  await expect(page.getByRole('alert')).toHaveText('Something went wrong. Try again.')
  await refetched
  await expect(stars(page)).toHaveAttribute('aria-valuetext', 'No rating')
  await page.unroute('**/api/library/*')
  await page.reload()
  await expect(stars(page)).toHaveAttribute('aria-valuetext', 'No rating')
})

test('remove from my movies, then undo brings everything back', async ({ page }) => {
  await start(page, 'movieRemove', 496243)
  await gotoMovie(page, 496243)
  await pickStatus(page, /Watched/)
  await rate(page, '9.5')
  await expect(stars(page)).toHaveAttribute('aria-valuenow', '9.5')
  const added = await mine(page).getByText(/^Added on /).textContent()

  await mine(page).getByRole('button', { name: 'Remove from library' }).click()
  await expect(toast(page)).toContainText('“Parasite” removed from your library')
  await expect(mine(page)).toContainText('This movie isn’t in your library.')

  await toast(page).getByRole('button', { name: 'Undo' }).click()
  await expect(status(page)).toContainText('Watched')
  await expect(stars(page)).toHaveAttribute('aria-valuenow', '9.5')
  await expect(mine(page).getByText(/^Added on /)).toHaveText(added!)
})

test('undo that fails says so and keeps Undo for another try', async ({ page }) => {
  await start(page, 'movieUndo', 496243, 'completed')
  await gotoMovie(page, 496243)
  await mine(page).getByRole('button', { name: 'Remove from library' }).click()
  await expect(mine(page)).toContainText('This movie isn’t in your library.')

  let failed = false
  await page.route('**/api/library/*/restore', (route) => {
    if (!failed) {
      failed = true
      return route.fulfill({ status: 500, json: { error: { code: 'internal', message: 'internal server error' } } })
    }
    return route.continue()
  })
  await toast(page).getByRole('button', { name: 'Undo' }).click()
  await expect(toast(page)).toContainText('“Parasite” was not restored. Something went wrong. Try again.')
  await expect(mine(page)).toContainText('This movie isn’t in your library.')

  await toast(page).getByRole('button', { name: 'Undo' }).click()
  await expect(status(page)).toContainText('Watched')
})

test('undo when the movie is already back in the library says so and does not offer Undo again', async ({ page }) => {
  await start(page, 'movieUndoConflict', 496243, 'completed')
  await gotoMovie(page, 496243)
  await mine(page).getByRole('button', { name: 'Remove from library' }).click()
  await expect(mine(page)).toContainText('This movie isn’t in your library.')

  await page.route('**/api/library/*/restore', (route) =>
    route.fulfill({ status: 409, json: { error: { code: 'already_in_library', message: 'this movie is already in your library' } } }),
  )
  await toast(page).getByRole('button', { name: 'Undo' }).click()
  await expect(toast(page)).toContainText('“Parasite” is already in your library.')
  await expect(toast(page).getByRole('button', { name: 'Undo' })).toHaveCount(0)
})

test('a removal that fails after the page was left is told in a toast', async ({ page }) => {
  await start(page, 'movieLeaveFail', 496243)
  let release: () => void = () => {}
  const gate = new Promise<void>((resolve) => (release = resolve))
  await page.route('**/api/library/*', async (route) => {
    if (route.request().method() !== 'DELETE') return route.continue()
    await gate
    return route.fulfill({ status: 500, json: { error: { code: 'internal', message: 'internal server error' } } })
  })
  await gotoMovie(page, 496243)
  await mine(page).getByRole('button', { name: 'Remove from library' }).click()
  await page.getByRole('group', { name: 'Library' }).getByRole('link', { name: 'Movies' }).click()
  await expect(page.getByRole('list', { name: 'My movies' })).toContainText('Parasite')
  release()
  await expect(toast(page)).toContainText('“Parasite” was not removed. Something went wrong. Try again.')
  await expect(toast(page).getByRole('button', { name: 'Undo' })).toHaveCount(0)
})

test('the status list closes when Tab moves the focus on', async ({ page }) => {
  await start(page, 'movieTab', 329865)
  await gotoMovie(page, 329865)
  await status(page).click()
  await expect(statusList(page)).toBeVisible()
  await page.keyboard.press('Tab')
  await expect(statusList(page)).toBeHidden()
  await expect(status(page)).toHaveAttribute('aria-expanded', 'false')
})

test('a toast with Undo stays until it is used or dismissed', async ({ page }) => {
  await start(page, 'movieToast', 496243)
  await page.clock.install()
  await gotoMovie(page, 496243)
  await mine(page).getByRole('button', { name: 'Remove from library' }).click()
  await expect(toast(page)).toContainText('“Parasite” removed from your library')
  await page.clock.fastForward('02:00')
  await expect(toast(page).getByRole('button', { name: 'Undo' })).toBeVisible()
  await toast(page).getByRole('button', { name: 'Dismiss' }).click()
  await expect(toast(page)).toHaveCount(0)
})

test('the Undo toast appears even if the page was left before the removal finished', async ({ page }) => {
  await start(page, 'movieLeave', 496243)
  let release: () => void = () => {}
  const gate = new Promise<void>((resolve) => (release = resolve))
  await page.route('**/api/library/*', async (route) => {
    if (route.request().method() !== 'DELETE') return route.continue()
    await gate
    return route.continue()
  })
  await gotoMovie(page, 496243)
  await mine(page).getByRole('button', { name: 'Remove from library' }).click()
  await page.getByRole('group', { name: 'Library' }).getByRole('link', { name: 'Movies' }).click()
  await expect(page.getByRole('list', { name: 'My movies' })).toContainText('Parasite')
  release()
  await expect(toast(page)).toContainText('“Parasite” removed from your library')
  // The list has caught up with the removal, so the check below proves that Undo brought it back.
  await expect(page.getByRole('main').getByRole('link', { name: /Parasite/ })).toHaveCount(0)
  await toast(page).getByRole('button', { name: 'Undo' }).click()
  await expect(page.getByRole('list', { name: 'My movies' })).toContainText('Parasite')
})

test('a rating saved for a movie removed elsewhere does not bring it back', async ({ page }) => {
  await start(page, 'movieGone', 129, 'completed')
  await gotoMovie(page, 129)
  await expect(stars(page)).toBeVisible()
  // Removed in another tab or on another device while this page stays open.
  const movie = await (await page.request.get(`/api/movies/${movieId(129)}?lang=en`)).json()
  expect((await page.request.delete(`/api/library/${movie.id}`, { headers: { 'Content-Type': 'application/json' } })).status()).toBe(200)

  await rate(page, '8')
  await expect(toast(page)).toHaveText('This movie is no longer in your library.')
  await expect(mine(page)).toContainText('This movie isn’t in your library.')
  await expect(stars(page)).toHaveCount(0)
})

test('removed for good: the page offers to add it again', async ({ page }) => {
  await start(page, 'movieAddAgain', 157336)
  await gotoMovie(page, 157336)
  await mine(page).getByRole('button', { name: 'Remove from library' }).click()
  await expect(mine(page)).toContainText('This movie isn’t in your library.')
  await page.goto('/movies')
  await expect(page.getByText('Your library is empty')).toBeVisible()

  await gotoMovie(page, 157336)
  await mine(page).getByRole('button', { name: 'Add to library' }).click()
  await expect(status(page)).toContainText('Plan to watch')
})

test('a direct link works for a movie that is not in my movies', async ({ page }) => {
  await start(page, 'movieDirect')
  await gotoMovie(page, 329865)
  await expect(page.getByRole('heading', { level: 1, name: 'Arrival' })).toBeVisible()
  await expect(mine(page)).toContainText('This movie isn’t in your library.')
  await mine(page).getByRole('button', { name: 'Add with another status' }).click()
  await mine(page).getByRole('menuitem', { name: 'Watched' }).click()
  await expect(status(page)).toContainText('Watched')
})

test('opening the address of a movie the catalog may not have yet imports it on the spot', async ({ page }) => {
  await start(page, 'movieOpenNew')
  // Straight to the page by its id, with no step that opened or added the movie before.
  await page.goto(moviePath(496243))
  await expect(page.getByRole('heading', { level: 1, name: 'Parasite' })).toBeVisible()
  await expect(mine(page)).toContainText('This movie isn’t in your library.')
  // It is in the shared catalog now.
  const found = await page.request.get('/api/search/sections?q=parasite&lang=en&type=movie')
  const body = (await found.json()) as { sections: { items: { id: string }[] }[] }
  expect(body.sections[0]?.items.map((r) => r.id)).toContain(movieId(496243))
})

test('a direct link shows the page at once and loads the details in the background', async ({ page }) => {
  await start(page, 'movieLoading')
  let release!: () => void
  const gate = new Promise<void>((resolve) => (release = resolve))
  await page.route(`**/api/movies/${movieId(157336)}*`, async (route) => {
    await gate
    await route.continue()
  })
  await gotoMovie(page, 157336)
  await expect(page.getByRole('banner')).toBeVisible()
  await expect(page.getByRole('status')).toHaveText('Loading the movie…')
  await expect(page.getByRole('heading', { level: 1, name: 'Interstellar' })).toHaveCount(0)

  release()
  await expect(page.getByRole('heading', { level: 1, name: 'Interstellar' })).toBeVisible()
  await expect(page.getByText('Loading the movie…')).toHaveCount(0)
})

test('a direct link that fails to load shows the error with Retry', async ({ page }) => {
  await start(page, 'movieLoading')
  let fail = true
  await page.route(`**/api/movies/${movieId(27205)}*`, (route) =>
    fail ? route.fulfill({ status: 502, json: { error: { code: 'tmdb_unavailable', message: 'TMDB is down' } } }) : route.continue(),
  )
  await gotoMovie(page, 27205)
  await expect(page.getByRole('alert')).toHaveText('Movie data can’t be loaded right now. Try again in a minute; if that doesn’t help, tell the server’s administrator.')
  fail = false
  await page.getByRole('button', { name: 'Retry' }).click()
  await expect(page.getByRole('heading', { level: 1, name: 'Inception' })).toBeVisible()
  await expect(page.getByRole('alert')).toHaveCount(0)
})

test('the "Add with another status" menu works with the keyboard', async ({ page }) => {
  await start(page, 'movieMenuKeys')
  await gotoMovie(page, 329865)
  const toggle = mine(page).getByRole('button', { name: 'Add with another status' })
  const menu = mine(page).getByRole('menu', { name: 'Add with another status' })
  const items = menu.getByRole('menuitem')

  // Enter opens it with the first item focused; ↓ ↑ move and wrap; End and Home jump.
  await toggle.focus()
  await page.keyboard.press('Enter')
  await expect(items.first()).toBeFocused()
  await page.keyboard.press('ArrowDown')
  await expect(items.nth(1)).toBeFocused()
  await page.keyboard.press('ArrowUp')
  await page.keyboard.press('ArrowUp')
  await expect(items.last()).toBeFocused()
  await page.keyboard.press('ArrowDown')
  await expect(items.first()).toBeFocused()
  await page.keyboard.press('End')
  await expect(items.last()).toBeFocused()
  await page.keyboard.press('Home')
  await expect(items.first()).toBeFocused()

  // Escape closes it and the focus goes back to the button.
  await page.keyboard.press('Escape')
  await expect(menu).toBeHidden()
  await expect(toggle).toBeFocused()

  // ↓ opens it with the first item focused, ↑ with the last.
  await page.keyboard.press('ArrowDown')
  await expect(items.first()).toBeFocused()
  await page.keyboard.press('Escape')
  await expect(toggle).toBeFocused()
  await page.keyboard.press('ArrowUp')
  await expect(items.last()).toBeFocused()

  // Tab closes it and moves on.
  await page.keyboard.press('Tab')
  await expect(menu).toBeHidden()
  await expect(toggle).not.toBeFocused()

  // Space opens it too, and Enter on an item adds the movie with that status.
  await toggle.focus()
  await page.keyboard.press('Space')
  await expect(items.first()).toBeFocused()
  await page.keyboard.press('ArrowDown')
  await page.keyboard.press('ArrowDown')
  await page.keyboard.press('Enter')
  await expect(status(page)).toContainText('Watched')
})

test('a wrong address says the movie is not found', async ({ page }) => {
  await start(page, 'searcher')
  // Not a movie id at all (an old TMDB-number address, say), and an id that TMDB has no movie for.
  await page.goto('/movies/27205')
  await expect(page.getByText('There is no such movie.')).toBeVisible()
  await page.goto('/movies/abc')
  await expect(page.getByText('There is no such movie.')).toBeVisible()
  await page.goto(moviePath(999999999))
  await expect(page.getByRole('alert')).toHaveText('There is no such movie.')
})

test('the movie page works in Russian', async ({ page }) => {
  await start(page, 'movieRussian', 129, 'completed')
  expect((await page.request.patch('/api/me', { data: { locale: 'ru' } })).status()).toBe(200)
  await gotoMovie(page, 129)
  await expect(page.getByRole('heading', { level: 1, name: 'Унесённые призраками' })).toBeVisible()
  await expect(page.getByText('2001 · 2 ч 5 мин · Хаяо Миядзаки')).toBeVisible()
  const moi = mine(page, 'Моё')
  await expect(status(page, 'Статус', 'Моё')).toContainText('Просмотрено')
  await saved(page, () => moi.getByTitle('6,5 из 10', { exact: true }).click())
  await expect(moi.getByText('6,5', { exact: true })).toBeVisible()
  await expect(moi.getByRole('slider', { name: 'Моя оценка' })).toHaveAttribute('aria-valuetext', '6,5 из 10')
  await page.goto('/movies')
  await expect(page.getByRole('list', { name: 'Мои фильмы' })).toContainText('★ 6,5')
})

test('a movie you plan to watch has no rating; moving a rated one back asks first', async ({ page }) => {
  await start(page, 'movieRatingPlanned', 157336)
  await gotoMovie(page, 157336)
  await expect(status(page)).toContainText('Plan to watch')
  await expect(stars(page)).toHaveCount(0)
  await expect(mine(page)).toContainText('You can rate it once you’ve watched it.')

  // No rating yet: changing the status asks nothing.
  await saved(page, () => pickStatus(page, /Dropped/))
  await expect(page.getByRole('dialog')).toHaveCount(0)
  await saved(page, () => pickStatus(page, /Plan to watch/))
  await expect(page.getByRole('dialog')).toHaveCount(0)

  await saved(page, () => pickStatus(page, /Watched/))
  await saved(page, () => rate(page, '7.5'))
  await expect(stars(page)).toHaveAttribute('aria-valuetext', '7.5 out of 10')

  // With a rating it asks; Cancel (and Escape) leave everything as it was.
  const dialog = page.getByRole('dialog', { name: 'Remove your rating?' })
  await pickStatus(page, /Plan to watch/)
  await expect(dialog).toContainText('“Interstellar” will move to Plan to watch, and your rating of 7.5 will be removed.')
  await expect(dialog.getByRole('button', { name: 'Cancel' })).toBeFocused()
  await dialog.getByRole('button', { name: 'Cancel' }).click()
  await expect(dialog).toHaveCount(0)
  await pickStatus(page, /Plan to watch/)
  await page.keyboard.press('Escape')
  await expect(dialog).toHaveCount(0)
  await expect(status(page)).toContainText('Watched')
  await expect(stars(page)).toHaveAttribute('aria-valuetext', '7.5 out of 10')

  // Confirmed: the status changes and the rating goes, for good.
  await pickStatus(page, /Plan to watch/)
  await saved(page, () => dialog.getByRole('button', { name: 'Remove rating' }).click())
  await expect(status(page)).toContainText('Plan to watch')
  await expect(stars(page)).toHaveCount(0)
  await page.reload()
  await expect(status(page)).toContainText('Plan to watch')
  await expect(mine(page)).toContainText('You can rate it once you’ve watched it.')
})
