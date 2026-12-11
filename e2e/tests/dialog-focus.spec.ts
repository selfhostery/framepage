import { expect, test, type Locator, type Page } from '@playwright/test'
import { movieId, moviePath, seriesPath, type AccountKey } from './env'
import { gotoMovie, signInAs } from './fixtures'

// Keyboard focus after a dialog, a sheet or a menu closes (web/src/lib/focusReturn.ts):
// it goes back to the control that opened it, also when the save it made drew the
// page anew, disabled that control for a moment or removed it (then to the control
// that took its place, or the nearest one). Lists belong to their accounts, so every
// test that changes one signs in as an account of its own (ACCOUNT_KEYS in env.ts).

const ARRIVAL = 329865
const INTERSTELLAR = 157336
const INCEPTION = 27205
const SEVERANCE = 95396
const UPCOMING = 63

const JSON_HEADERS = { 'Content-Type': 'application/json' }

/** Takes a movie out of the library (a repeated run on one stand finds it there). */
async function removeMovie(page: Page, tmdbId: number) {
  const res = await page.request.delete(`/api/library/${movieId(tmdbId)}`, { headers: JSON_HEADERS })
  expect([200, 204, 404], await res.text()).toContain(res.status())
}

async function start(page: Page, key: AccountKey, add?: { tmdbId: number; status: string; rating?: number }) {
  await signInAs(page, key)
  if (!add) return
  await removeMovie(page, add.tmdbId)
  const res = await page.request.post('/api/library?lang=en', { data: { id: movieId(add.tmdbId), status: add.status } })
  expect(res.status(), await res.text()).toBeLessThan(300)
  if (add.rating !== undefined) {
    const rated = await page.request.patch(`/api/library/${movieId(add.tmdbId)}`, { data: { rating: add.rating } })
    expect(rated.status(), await rated.text()).toBe(200)
  }
}

/** Asserts the focus, saying in a failure where it is instead. */
async function expectFocused(page: Page, target: Locator) {
  await expect(target).toBeFocused().catch(async (err: Error) => {
    const now = await page.evaluate(() => {
      const el = document.activeElement
      return el ? `<${el.tagName.toLowerCase()}> ${el.getAttribute('aria-label') ?? el.textContent?.trim().slice(0, 60)}` : 'nothing'
    })
    throw new Error(`${err.message}\nThe focus is on: ${now}`)
  })
}

const toast = (page: Page) => page.getByRole('status')

// The administrator's edit of the categories. Saving the categories a title already has
// changes only "set by hand", and "Back to automatic" puts that back, so no other
// test sees a difference. One test: the steps share the two titles.
test("the categories dialog gives the focus back to Edit categories, also after a save drew the hero anew", async ({ page }) => {
  const edit = page.getByRole('button', { name: 'Edit categories' })
  const dialog = page.getByRole('dialog', { name: 'Categories' })
  const closes: [string, () => Promise<unknown>][] = [
    ['Cancel', () => dialog.getByRole('button', { name: 'Cancel' }).click()],
    ['×', () => dialog.getByRole('button', { name: 'Close' }).click()],
    ['Escape', () => page.keyboard.press('Escape')],
    ['a press on the backdrop', () => page.mouse.click(5, 5)],
    ['Save', () => dialog.getByRole('button', { name: 'Save' }).click()],
    ['Back to automatic', () => dialog.getByRole('button', { name: 'Back to automatic' }).click()],
  ]

  await gotoMovie(page, ARRIVAL)
  for (const [how, close] of closes) {
    await test.step(how, async () => {
      await edit.click()
      await expect(dialog).toBeVisible()
      await close()
      await expect(dialog).toBeHidden()
      await expectFocused(page, edit)
    })
  }
  await expect(toast(page)).toContainText('Categories are set automatically again')

  await test.step('a series: Save and Back to automatic', async () => {
    const opened = await page.request.get(`/api/series/${seriesPath(UPCOMING).split('/').pop()}?lang=en`)
    expect(opened.status(), await opened.text()).toBe(200)
    await page.goto(seriesPath(UPCOMING))
    for (const button of ['Save', 'Back to automatic']) {
      await edit.click()
      await dialog.getByRole('button', { name: button }).click()
      await expect(dialog).toBeHidden()
      await expectFocused(page, edit)
    }
  })

  await test.step('a bottom sheet on a phone: Save and Back to automatic', async () => {
    await page.setViewportSize({ width: 390, height: 844 })
    await page.goto(moviePath(ARRIVAL))
    for (const button of ['Save', 'Back to automatic']) {
      await edit.click()
      await dialog.getByRole('button', { name: button }).click()
      await expect(dialog).toBeHidden()
      await expectFocused(page, edit)
    }
  })
})

test("an episode's sheet gives the focus back to its row; Watched up to here to its menu button", async ({ page }) => {
  await start(page, 'focusSeries')
  // A repeated run on one stand starts from an unwatched season.
  const unmark = await page.request.delete(`/api/series/${seriesPath(SEVERANCE).split('/').pop()}/seasons/1/watched`, { headers: JSON_HEADERS })
  expect(unmark.status(), await unmark.text()).toBeLessThan(500)
  await page.goto(seriesPath(SEVERANCE))
  await page.getByRole('region', { name: 'Seasons' }).getByRole('link', { name: /^Season 1/ }).click()
  await expect(page.getByRole('heading', { level: 1, name: /Season 1/ })).toBeVisible()

  const row = page.getByRole('button', { name: /^Episode 1\b.*Good News About Hell/ })
  const sheet = page.getByRole('dialog', { name: 'Good News About Hell' })

  await row.click()
  await sheet.getByRole('button', { name: 'Close' }).click()
  await expect(sheet).toBeHidden()
  await expectFocused(page, row)

  // A tick in the sheet redraws the list behind it; Escape still lands on the row.
  await row.click()
  await sheet.getByRole('button', { name: 'Mark S1 E1 watched' }).click()
  await expect(sheet.getByRole('button', { name: 'Watched: S1 E1' })).toBeVisible()
  await page.keyboard.press('Escape')
  await expect(sheet).toBeHidden()
  await expectFocused(page, row)

  // Opened from the row's menu: the menu is gone by then, so the row's button.
  await page.getByRole('button', { name: 'More for S1 E2' }).click()
  await page.getByRole('menuitem', { name: 'Episode details' }).click()
  const second = page.getByRole('dialog', { name: 'Half Loop' })
  await expect(second).toBeVisible()
  await page.keyboard.press('Escape')
  await expect(second).toBeHidden()
  await expectFocused(page, page.getByRole('button', { name: /^Episode 2\b.*Half Loop/ }))

  // The menu's button is disabled while the save runs, then takes the focus back.
  const more = page.getByRole('button', { name: 'More for S1 E3' })
  await more.click()
  await page.getByRole('menuitem', { name: 'Watched up to here' }).click()
  await expect(page.getByRole('button', { name: 'Watched: S1 E3' })).toHaveAttribute('aria-pressed', 'true')
  await expectFocused(page, more)
})

test('the "remove your rating?" question gives the focus back to the status', async ({ page }) => {
  await start(page, 'focusMovie', { tmdbId: INTERSTELLAR, status: 'completed', rating: 7 })
  await gotoMovie(page, INTERSTELLAR)
  const mine = page.getByRole('region', { name: 'Mine' })
  const status = mine.getByRole('button', { name: /^Status / })
  const dialog = page.getByRole('dialog', { name: 'Remove your rating?' })
  const askPlanning = async () => {
    await status.click()
    await mine.getByRole('listbox', { name: 'Status' }).getByRole('option', { name: /Plan to watch/ }).click()
    await expect(dialog).toBeVisible()
  }

  await askPlanning()
  await dialog.getByRole('button', { name: 'Cancel' }).click()
  await expect(dialog).toHaveCount(0)
  await expectFocused(page, status)

  await askPlanning()
  await dialog.getByRole('button', { name: 'Remove rating' }).click()
  await expect(status).toContainText('Plan to watch')
  await expectFocused(page, status)
})

test('"Add to library ▾": the focus moves on to the status that takes its place', async ({ page }) => {
  await start(page, 'focusAdd')
  for (const tmdbId of [ARRIVAL, INCEPTION, INTERSTELLAR]) await removeMovie(page, tmdbId)

  await test.step("the movie page's Mine", async () => {
    await gotoMovie(page, ARRIVAL)
    const mine = page.getByRole('region', { name: 'Mine' })
    await mine.getByRole('button', { name: 'Add with another status' }).click()
    await mine.getByRole('menuitem', { name: /Watched/ }).click()
    const status = mine.getByRole('button', { name: /^Status / })
    await expect(status).toContainText('Watched')
    await expectFocused(page, status)
  })

  await test.step("the phone's action bar", async () => {
    await page.setViewportSize({ width: 390, height: 844 })
    await gotoMovie(page, INTERSTELLAR)
    const bar = page.getByRole('toolbar', { name: 'My movie' })
    await bar.getByRole('button', { name: 'Add with another status' }).click()
    await bar.getByRole('menuitem', { name: /Dropped/ }).click()
    const status = bar.getByRole('button', { name: /Dropped/ })
    await expect(status).toBeVisible()
    await expectFocused(page, status)
  })
})

test('"Add to library" itself: the focus moves on to the status too, for a movie and a series', async ({ page }) => {
  await start(page, 'focusAddPlain')
  await removeMovie(page, ARRIVAL)
  const seriesId = seriesPath(SEVERANCE).split('/').pop()!
  const gone = await page.request.delete(`/api/library/${seriesId}`, { headers: JSON_HEADERS })
  expect([200, 204, 404], await gone.text()).toContain(gone.status())

  for (const [what, open, toolbar] of [
    ['a movie', () => gotoMovie(page, ARRIVAL), 'My movie'],
    ['a series', () => page.goto(seriesPath(SEVERANCE)), 'My series'],
  ] as const) {
    for (const phone of [false, true]) {
      await test.step(`${what}${phone ? ' on a phone' : ''}`, async () => {
        await page.setViewportSize(phone ? { width: 390, height: 844 } : { width: 1280, height: 800 })
        await open()
        const scope = phone ? page.getByRole('toolbar', { name: toolbar }) : page.getByRole('region', { name: 'Mine' })
        const add = scope.getByRole('button', { name: 'Add to library', exact: true })
        // One line, not wrapped (the bar is narrow).
        const box = await add.boundingBox()
        expect(box!.height).toBeLessThan(48)
        await add.click()
        const status = scope.getByRole('button', { name: /^Status / })
        await expect(status).toBeVisible()
        await expectFocused(page, status)
        // Back to "not in the library" for the next round.
        await removeMovie(page, ARRIVAL)
        await page.request.delete(`/api/library/${seriesId}`, { headers: JSON_HEADERS })
      })
    }
  }
})

test('"Remove from library": the focus moves on to "Add to library" that takes its place', async ({ page }) => {
  await start(page, 'focusRemove')
  await removeMovie(page, ARRIVAL)
  const seriesId = seriesPath(SEVERANCE).split('/').pop()!
  const gone = await page.request.delete(`/api/library/${seriesId}`, { headers: JSON_HEADERS })
  expect([200, 204, 404], await gone.text()).toContain(gone.status())

  for (const [what, open] of [
    ['a movie', () => gotoMovie(page, ARRIVAL)],
    ['a series', () => page.goto(seriesPath(SEVERANCE))],
  ] as const) {
    await test.step(what, async () => {
      await open()
      const mine = page.getByRole('region', { name: 'Mine' })
      const add = mine.getByRole('button', { name: 'Add to library', exact: true })
      await add.click()
      const remove = mine.getByRole('button', { name: 'Remove from library' })
      await remove.focus()
      await page.keyboard.press('Enter')
      await expect(remove).toHaveCount(0)
      await expectFocused(page, add)
    })
  }
})

test('deleting an access token moves the focus to the next one; Cancel keeps it on Delete', async ({ page }) => {
  await start(page, 'focusTokens')
  const listed = await page.request.get('/api/me/tokens')
  for (const k of ((await listed.json()) as { tokens: { id: number }[] }).tokens) {
    const del = await page.request.delete(`/api/me/tokens/${k.id}`, { headers: JSON_HEADERS })
    expect(del.status()).toBe(204)
  }
  await page.goto('/settings/api')
  const s = page.getByRole('region', { name: 'Access tokens' })
  for (const name of ['first', 'second']) {
    await s.getByRole('button', { name: '+ New token' }).click()
    await s.getByLabel('Name').fill(name)
    await s.getByRole('button', { name: 'Create token' }).click()
    await s.getByRole('button', { name: 'Done, I copied it' }).click()
    // "Done" goes away with the new token: the focus moves to "New token", back in its place.
    await expectFocused(page, s.getByRole('button', { name: '+ New token' }))
  }

  const dialog = page.getByRole('dialog')
  const deleteFirst = s.getByRole('button', { name: 'Delete token “first”' })
  await deleteFirst.click()
  await dialog.getByRole('button', { name: 'Cancel' }).click()
  await expect(dialog).toHaveCount(0)
  await expectFocused(page, deleteFirst)

  // The row goes once the server has answered: the focus moves on to the next token.
  const firstRow = s.getByRole('listitem').filter({ hasText: 'first' })
  await deleteFirst.click()
  await dialog.getByRole('button', { name: 'Revoke' }).click()
  await expect(firstRow).toHaveCount(0)
  const remaining = s.getByRole('listitem')
  await expect(remaining).toHaveCount(1)
  await expectFocused(page, remaining.getByRole('button', { name: /^Delete token/ }))
})
