import { expect, test, type Page } from '@playwright/test'
import { SIGNED_OUT, account, movieId, TMDB_FAKE_URL, type AccountKey } from './env'
import { gotoMovie, signInAs } from './fixtures'

// The personal poster: a picker on the movie page (posters in the interface
// language from TMDB), a full-size viewer, and a choice that is per user and
// per language. Interstellar has 3 English and 2 Russian posters in the fake
// TMDB (plus a textless and a French one that must never be offered);
// Spirited Away has only its default.
//
// A library and a poster choice belong to an account, and tests run in parallel,
// so every test signs in as an account of its own (ACCOUNT_KEYS in env.ts).

/** The fake TMDB's image server: the picker loads posters straight from it, not through our cache. */
const TMDB_IMAGES = `${TMDB_FAKE_URL}/t/p`

async function start(page: Page, key: AccountKey, ...tmdbIds: number[]) {
  await signInAs(page, key)
  for (const tmdbId of tmdbIds) {
    const res = await page.request.post('/api/library?lang=en', { data: { id: movieId(tmdbId), status: 'planning' } })
    expect(res.status(), await res.text()).toBeLessThan(300)
  }
}

const hero = (page: Page, name = 'Poster') => page.getByRole('group', { name })
const heroImg = (page: Page, name = 'Poster') => hero(page, name).locator('img')
const picker = (page: Page, name = 'Poster') => page.getByRole('dialog', { name, exact: true })
const tiles = (page: Page, name = 'Poster') => picker(page, name).getByRole('button', { name: /^(Poster|Постер) \d+$/ })
const viewer = (page: Page, name = 'Poster at full size') => page.getByRole('dialog', { name })
const toast = (page: Page) => page.getByRole('status')

async function openPicker(page: Page, label = 'Change poster', name = 'Poster') {
  await hero(page, name).getByRole('button', { name: label }).click()
  await expect(picker(page, name)).toBeVisible()
  await expect(tiles(page, name).first()).toBeVisible()
}

/** The addresses of the pictures in the picker, in order. */
const sources = (page: Page, name = 'Poster') =>
  picker(page, name)
    .locator('img')
    .evaluateAll((els) => els.map((e) => (e as HTMLImageElement).getAttribute('src') ?? ''))

/** Our cached copy of a poster file, as the hero and the list show it. */
const file = (name: string) => new RegExp(`/api/images/w\\d+/${name.replace('.', '\\.')}$`)

test('change the poster from a tile: hero, toast, my movies, reload', async ({ page }) => {
  await start(page, 'posterChange', 157336)
  await gotoMovie(page, 157336)
  await expect(heroImg(page)).toHaveAttribute('src', file('interstellar.jpg'))

  await openPicker(page)
  await expect(picker(page)).toContainText('English posters. Only you see your choice.')
  await expect(tiles(page)).toHaveCount(3)
  await expect(tiles(page).first()).toHaveAttribute('aria-pressed', 'true')
  await expect(tiles(page).nth(1)).toHaveAttribute('aria-pressed', 'false')
  await expect(tiles(page).first()).toBeVisible()
  await expect(tiles(page).first()).toContainText('default')
  await expect(tiles(page).nth(1)).not.toContainText('default')

  await tiles(page).nth(1).click()
  await expect(picker(page)).toBeHidden()
  await expect(toast(page)).toContainText('Poster changed')
  await expect(heroImg(page)).toHaveAttribute('src', file('interstellar-en-2.jpg'))

  await page.goto('/movies')
  await expect(page.getByRole('list', { name: 'My movies' }).locator('img')).toHaveAttribute('src', file('interstellar-en-2.jpg'))
  await gotoMovie(page, 157336)
  await expect(heroImg(page)).toHaveAttribute('src', file('interstellar-en-2.jpg'))
  // The picker remembers it, too.
  await openPicker(page)
  await expect(tiles(page).nth(1)).toHaveAttribute('aria-pressed', 'true')
  await expect(tiles(page).first()).toHaveAttribute('aria-pressed', 'false')
})

test('undo restores the previous poster', async ({ page }) => {
  await start(page, 'posterUndo', 157336)
  await gotoMovie(page, 157336)
  await openPicker(page)
  await tiles(page).nth(1).click()
  await toast(page).getByRole('button', { name: 'Undo' }).click()
  await expect(heroImg(page)).toHaveAttribute('src', file('interstellar.jpg'))

  // From one own poster to another: undo goes back to the first one.
  await openPicker(page)
  await tiles(page).nth(1).click()
  await expect(heroImg(page)).toHaveAttribute('src', file('interstellar-en-2.jpg'))
  await openPicker(page)
  await tiles(page).nth(2).click()
  await expect(heroImg(page)).toHaveAttribute('src', file('interstellar-en-3.jpg'))
  await toast(page).getByRole('button', { name: 'Undo' }).click()
  await expect(heroImg(page)).toHaveAttribute('src', file('interstellar-en-2.jpg'))
  await page.reload()
  await expect(heroImg(page)).toHaveAttribute('src', file('interstellar-en-2.jpg'))
})

test('choosing the default poster goes back to the default', async ({ page }) => {
  await start(page, 'posterDefault', 157336)
  await gotoMovie(page, 157336)
  await openPicker(page)
  await tiles(page).nth(2).click()
  await expect(heroImg(page)).toHaveAttribute('src', file('interstellar-en-3.jpg'))

  await openPicker(page)
  await tiles(page).first().click()
  await expect(toast(page)).toContainText('Back to the default poster')
  await expect(heroImg(page)).toHaveAttribute('src', file('interstellar.jpg'))
  await page.reload()
  await expect(heroImg(page)).toHaveAttribute('src', file('interstellar.jpg'))
  // Choosing the poster that is already shown just closes the picker.
  await openPicker(page)
  await tiles(page).first().click()
  await expect(picker(page)).toBeHidden()
})

test('full-size viewer from a tile: counter, arrows, keys, use this poster', async ({ page }) => {
  await start(page, 'posterViewer', 157336)
  await gotoMovie(page, 157336)
  await openPicker(page)

  await picker(page).getByRole('button', { name: 'View full poster' }).nth(1).click()
  await expect(viewer(page)).toBeVisible()
  await expect(viewer(page).getByText('2 / 3')).toBeVisible()
  // Straight from TMDB's image server: only looked at, not saved by us.
  await expect(viewer(page).getByRole('img')).toHaveAttribute('src', `${TMDB_IMAGES}/w780/interstellar-en-2.jpg`)
  await page.keyboard.press('ArrowRight')
  await expect(viewer(page).getByText('3 / 3')).toBeVisible()
  await page.keyboard.press('ArrowRight') // wraps around
  await expect(viewer(page).getByText('1 / 3')).toBeVisible()
  await expect(viewer(page)).toContainText('✓ Selected') // the first one is the one shown now
  await expect(viewer(page).getByRole('button', { name: 'Use this poster' })).toHaveCount(0)
  await page.keyboard.press('ArrowLeft')
  await expect(viewer(page).getByText('3 / 3')).toBeVisible()
  await viewer(page).getByRole('button', { name: 'Previous poster' }).click()
  await expect(viewer(page).getByText('2 / 3')).toBeVisible()
  await viewer(page).getByRole('button', { name: 'Next poster' }).click()
  await expect(viewer(page).getByText('3 / 3')).toBeVisible()

  await viewer(page).getByRole('button', { name: 'Use this poster' }).click()
  await expect(viewer(page)).toBeHidden()
  await expect(picker(page)).toBeHidden()
  await expect(toast(page)).toContainText('Poster changed')
  await expect(heroImg(page)).toHaveAttribute('src', file('interstellar-en-3.jpg'))
  // Both closed at once: the focus goes back to what opened the picker.
  await expect(hero(page).getByRole('button', { name: 'Change poster' })).toBeFocused()
})

test('Escape closes the viewer first (back to the picker), then the picker', async ({ page }) => {
  await start(page, 'posterEscape', 157336)
  await gotoMovie(page, 157336)
  await openPicker(page)
  const zoom = picker(page).getByRole('button', { name: 'View full poster' }).first()
  await zoom.click()
  await expect(viewer(page)).toBeVisible()
  await page.keyboard.press('Escape')
  await expect(viewer(page)).toBeHidden()
  await expect(picker(page)).toBeVisible()
  await expect(zoom).toBeFocused()

  // A click on the dark background closes the viewer, too.
  await zoom.click()
  await expect(viewer(page)).toBeVisible()
  await page.mouse.click(5, 5)
  await expect(viewer(page)).toBeHidden()
  await expect(picker(page)).toBeVisible()

  await page.keyboard.press('Escape')
  await expect(picker(page)).toBeHidden()
  await expect(hero(page).getByRole('button', { name: 'Change poster' })).toBeFocused()
  await expect(heroImg(page)).toHaveAttribute('src', file('interstellar.jpg')) // nothing changed
})

test('the hero poster opens at full size; "Change poster" there opens the picker', async ({ page }) => {
  await start(page, 'posterHero', 157336)
  await gotoMovie(page, 157336)
  await hero(page).getByRole('button', { name: 'View full poster' }).click()
  await expect(viewer(page)).toBeVisible()
  await expect(viewer(page).getByRole('img')).toHaveAttribute('src', file('interstellar.jpg'))
  await expect(viewer(page).getByText(/ \/ /)).toHaveCount(0) // one poster: nothing to page through
  await page.keyboard.press('Escape')
  await expect(viewer(page)).toBeHidden()

  await hero(page).getByRole('button', { name: 'View full poster' }).click()
  await viewer(page).getByRole('button', { name: 'Change poster' }).click()
  await expect(viewer(page)).toBeHidden()
  await expect(picker(page)).toBeVisible()
  await expect(tiles(page)).toHaveCount(3)
})

test('a movie that is not in my movies: the viewer works, no way to change', async ({ page }) => {
  await start(page, 'posterNotInLibrary')
  await gotoMovie(page, 329865)
  await expect(page.getByRole('heading', { level: 1, name: 'Arrival' })).toBeVisible()
  await expect(hero(page).getByRole('button', { name: 'Change poster' })).toHaveCount(0)
  await hero(page).getByRole('button', { name: 'View full poster' }).click()
  await expect(viewer(page)).toBeVisible()
  await expect(viewer(page).getByRole('button', { name: 'Change poster' })).toHaveCount(0)
  await page.keyboard.press('Escape')
  await expect(viewer(page)).toBeHidden()
})

test('TMDB is asked for posters only when the picker opens', async ({ page }) => {
  const asked: string[] = []
  page.on('request', (r) => {
    if (r.url().includes('/posters')) asked.push(r.url())
  })
  await start(page, 'posterAsks', 157336)
  await gotoMovie(page, 157336)
  await expect(heroImg(page)).toBeVisible()
  await page.goto('/movies')
  await expect(page.getByRole('list', { name: 'My movies' })).toBeVisible()
  await gotoMovie(page, 157336)
  await hero(page).getByRole('button', { name: 'View full poster' }).click()
  await page.keyboard.press('Escape')
  expect(asked).toEqual([])
  await openPicker(page)
  expect(asked).toHaveLength(1)
  expect(asked[0]).toContain('lang=en')
})

test('the picker offers only posters in the interface language', async ({ page }) => {
  await start(page, 'posterLanguage', 157336, 129)
  await gotoMovie(page, 157336)
  await openPicker(page)
  const srcs = await sources(page)
  expect(srcs).toHaveLength(3)
  for (const s of srcs) expect(s).not.toMatch(/textless|-fr|-ru/)
  // Thumbnails come straight from TMDB's image server, not through our cache.
  for (const s of srcs) expect(s.startsWith(`${TMDB_IMAGES}/w185/`)).toBe(true)
  await expect(picker(page).locator('img').first()).toHaveAttribute('referrerpolicy', 'no-referrer')
  await expect(picker(page)).not.toContainText('There are no other English posters yet.')

  // One poster only: say so.
  await page.keyboard.press('Escape')
  await gotoMovie(page, 129)
  await openPicker(page)
  await expect(tiles(page)).toHaveCount(1)
  await expect(picker(page)).toContainText('There are no other English posters yet.')
})

test('Russian interface: Russian texts and Russian posters', async ({ page }) => {
  await start(page, 'posterRussian', 157336, 129)
  expect((await page.request.patch('/api/me', { data: { locale: 'ru' } })).status()).toBe(200)
  await gotoMovie(page, 157336)
  await expect(heroImg(page, 'Постер')).toHaveAttribute('src', file('interstellar-ru.jpg'))
  await openPicker(page, 'Сменить постер', 'Постер')
  await expect(picker(page, 'Постер')).toContainText('Постеры на русском. Выбор видите только вы.')
  await expect(tiles(page, 'Постер')).toHaveCount(2)
  await expect(tiles(page, 'Постер').first()).toContainText('по умолчанию')
  expect(await sources(page, 'Постер')).toEqual([expect.stringMatching(/interstellar-ru\.jpg$/), expect.stringMatching(/interstellar-ru-2\.jpg$/)])

  await picker(page, 'Постер').getByRole('button', { name: 'Открыть постер целиком' }).nth(1).click()
  const full = viewer(page, 'Постер целиком')
  await expect(full.getByText('2 / 2')).toBeVisible()
  await full.getByRole('button', { name: 'Выбрать этот постер' }).click()
  await expect(toast(page)).toContainText('Постер изменён')
  await toast(page).getByRole('button', { name: 'Отменить' }).click()
  await expect(heroImg(page, 'Постер')).toHaveAttribute('src', file('interstellar-ru.jpg'))

  await gotoMovie(page, 129)
  await openPicker(page, 'Сменить постер', 'Постер')
  await expect(tiles(page, 'Постер')).toHaveCount(1)
  await expect(picker(page, 'Постер')).toContainText('Других постеров на русском пока нет.')
})

test('the choice is separate for each language', async ({ page }) => {
  await start(page, 'posterSeparate', 157336)
  await gotoMovie(page, 157336)
  await openPicker(page)
  await tiles(page).nth(1).click()
  await expect(heroImg(page)).toHaveAttribute('src', file('interstellar-en-2.jpg'))

  expect((await page.request.patch('/api/me', { data: { locale: 'ru' } })).status()).toBe(200)
  await gotoMovie(page, 157336)
  await expect(heroImg(page, 'Постер')).toHaveAttribute('src', file('interstellar-ru.jpg'))
  await openPicker(page, 'Сменить постер', 'Постер')
  await tiles(page, 'Постер').nth(1).click()
  await expect(heroImg(page, 'Постер')).toHaveAttribute('src', file('interstellar-ru-2.jpg'))

  expect((await page.request.patch('/api/me', { data: { locale: 'en' } })).status()).toBe(200)
  await gotoMovie(page, 157336)
  await expect(heroImg(page)).toHaveAttribute('src', file('interstellar-en-2.jpg'))
  await page.goto('/movies')
  await expect(page.getByRole('list', { name: 'My movies' }).locator('img')).toHaveAttribute('src', file('interstellar-en-2.jpg'))
})

test('removing the movie hides my poster; undo brings it back', async ({ page }) => {
  await start(page, 'posterRemove', 157336)
  await gotoMovie(page, 157336)
  await openPicker(page)
  await tiles(page).nth(1).click()
  await expect(heroImg(page)).toHaveAttribute('src', file('interstellar-en-2.jpg'))

  await page.getByRole('region', { name: 'Mine' }).getByRole('button', { name: 'Remove from library' }).click()
  await expect(heroImg(page)).toHaveAttribute('src', file('interstellar.jpg'))
  await expect(hero(page).getByRole('button', { name: 'Change poster' })).toHaveCount(0)

  await toast(page).getByRole('button', { name: 'Undo' }).click()
  await expect(heroImg(page)).toHaveAttribute('src', file('interstellar-en-2.jpg'))
})

test('another user does not see my poster', async ({ page, playwright, baseURL }) => {
  await start(page, 'posterPrivate', 157336)
  await gotoMovie(page, 157336)
  await openPicker(page)
  await tiles(page).nth(1).click()
  await expect(heroImg(page)).toHaveAttribute('src', file('interstellar-en-2.jpg'))

  // The other account has its own session; it looks at the same movie, also after adding it.
  const other = await playwright.request.newContext({ baseURL, storageState: SIGNED_OUT })
  try {
    expect((await other.post('/api/auth/login', { data: account('posterOther') })).status()).toBe(200)
    const before = await (await other.get(`/api/movies/${movieId(157336)}?lang=en`)).json()
    expect(before.posterPath).toBe('/interstellar.jpg')
    expect(before.posterCustom).toBe(false)
    expect((await other.post('/api/library?lang=en', { data: { id: movieId(157336), status: 'planning' } })).status()).toBe(201)
    const after = await (await other.get(`/api/movies/${movieId(157336)}?lang=en`)).json()
    expect(after.posterPath).toBe('/interstellar.jpg')
    expect(after.posterCustom).toBe(false)
  } finally {
    await other.dispose()
  }
  // Mine is unchanged.
  const mine = await (await page.request.get(`/api/movies/${movieId(157336)}?lang=en`)).json()
  expect(mine.posterPath).toBe('/interstellar-en-2.jpg')
  expect(mine.posterCustom).toBe(true)
})

/**
 * Where the focus is: the name of the dialog it is in, or "outside". At the end
 * of a dialog the browser may pass focus through its own interface, which the
 * page sees as <body> ("browser"); the next Tab comes back into the dialog.
 */
const focusedIn = (page: Page) =>
  page.evaluate(() => {
    if (document.activeElement === document.body) return 'browser'
    const d = document.activeElement?.closest('dialog')
    if (!d) return 'outside'
    return d.getAttribute('aria-label') ?? document.getElementById(d.getAttribute('aria-labelledby') ?? '')?.textContent ?? ''
  })

/**
 * Presses a key `times` times. Each time the focus must be in the dialog `name`, or
 * passing through the browser, and the dialog must be seen at least once (a run
 * of presses may not stay in the browser's own interface).
 */
async function tabInside(page: Page, name: string, key = 'Tab', times = 1) {
  const seen: string[] = []
  for (let i = 0; i < times; i++) {
    await page.keyboard.press(key)
    const where = await focusedIn(page)
    expect([name, 'browser']).toContain(where)
    seen.push(where)
  }
  expect(seen).toContain(name)
}

test('Tab stays inside the dialog on top: picker, then the viewer opened from it', async ({ page }) => {
  await start(page, 'posterFocus', 157336)
  await gotoMovie(page, 157336)
  await openPicker(page)
  // More Tab presses than there are controls on the page: focus must wrap around inside the picker.
  await tabInside(page, 'Poster', 'Tab', 12)
  await tabInside(page, 'Poster', 'Shift+Tab', 3)

  // The viewer on top of the picker: the picker behind it can no longer be reached.
  await picker(page).getByRole('button', { name: 'View full poster' }).nth(1).click()
  await expect(viewer(page)).toBeVisible()
  await tabInside(page, 'Poster at full size', 'Tab', 12)
  await tabInside(page, 'Poster at full size', 'Shift+Tab', 3)

  // Back to the picker (focus on the tile that opened the viewer), and Tab stays there.
  await page.keyboard.press('Escape')
  await expect(viewer(page)).toBeHidden()
  await tabInside(page, 'Poster', 'Tab', 3)
  await page.keyboard.press('Escape')
  await expect(picker(page)).toBeHidden()

  // The hero's viewer is a dialog of its own, too.
  await hero(page).getByRole('button', { name: 'View full poster' }).click()
  await expect(viewer(page)).toBeVisible()
  await tabInside(page, 'Poster at full size', 'Tab', 6)
})

test('a failed save from the full-size viewer is shown there, and can be retried', async ({ page }) => {
  await start(page, 'posterSaveFails', 157336)
  await gotoMovie(page, 157336)
  await openPicker(page)
  await picker(page).getByRole('button', { name: 'View full poster' }).nth(1).click()
  await expect(viewer(page)).toBeVisible()

  await page.route('**/api/library/*/poster?*', (route) => route.abort('failed'))
  await viewer(page).getByRole('button', { name: 'Use this poster' }).click()
  await expect(viewer(page).getByRole('alert')).toContainText('No connection to the server')
  await expect(viewer(page)).toBeVisible() // still there, to try again
  await expect(heroImg(page)).toHaveAttribute('src', file('interstellar.jpg'))

  await page.unroute('**/api/library/*/poster?*')
  await viewer(page).getByRole('button', { name: 'Use this poster' }).click()
  await expect(viewer(page)).toBeHidden()
  await expect(picker(page)).toBeHidden()
  await expect(heroImg(page)).toHaveAttribute('src', file('interstellar-en-2.jpg'))
})

test('a failed undo says so in a toast and can be tried again', async ({ page }) => {
  await start(page, 'posterUndoFails', 157336)
  await gotoMovie(page, 157336)
  await openPicker(page)
  await tiles(page).nth(1).click()
  await expect(heroImg(page)).toHaveAttribute('src', file('interstellar-en-2.jpg'))

  await page.route('**/api/library/*/poster?*', (route) => route.abort('failed'))
  await toast(page).getByRole('button', { name: 'Undo' }).click()
  await expect(toast(page)).toContainText('The poster was not restored. No connection to the server')
  await expect(heroImg(page)).toHaveAttribute('src', file('interstellar-en-2.jpg'))

  await page.unroute('**/api/library/*/poster?*')
  await toast(page).getByRole('button', { name: 'Undo' }).click()
  await expect(heroImg(page)).toHaveAttribute('src', file('interstellar.jpg'))
})

test('undo restores the language the choice was made in, not the current one', async ({ page }) => {
  await start(page, 'posterUndoLanguage', 157336)
  await gotoMovie(page, 157336)
  await openPicker(page)
  await tiles(page).nth(1).click()
  await expect(toast(page)).toContainText('Poster changed')

  // Switch the interface to Russian without reloading, so the toast stays.
  await page.getByRole('button', { name: 'Account menu' }).click()
  await page.getByRole('menuitem', { name: 'Settings', exact: true }).click()
  await page.getByRole('navigation', { name: 'Settings sections' }).getByRole('link', { name: 'Preferences' }).click()
  await page.getByLabel('Language').selectOption('ru')
  await expect(page.getByRole('heading', { level: 1, name: 'Настройки' })).toBeVisible()

  const sent = page.waitForRequest((r) => r.method() === 'PUT' && r.url().includes('/poster'))
  await toast(page).getByRole('button', { name: 'Undo' }).click()
  const req = await sent
  expect(req.url()).toContain('?lang=en')
  expect(req.postDataJSON()).toEqual({ path: null })

  // The English choice is gone; the Russian poster was never touched.
  await expect.poll(async () => (await (await page.request.get(`/api/movies/${movieId(157336)}?lang=en`)).json()).posterCustom).toBe(false)
  expect((await (await page.request.get(`/api/movies/${movieId(157336)}?lang=ru`)).json()).posterCustom).toBe(false)
})

test("a movie's poster saves go to the server one after another, and the picker waits for a running Undo", async ({ page }) => {
  await start(page, 'posterOrder', 157336)
  await page.goto('/movies')
  await page.getByRole('link', { name: /Interstellar/ }).click()
  await openPicker(page)
  await tiles(page).nth(1).click()
  await expect(heroImg(page)).toHaveAttribute('src', file('interstellar-en-2.jpg'))

  // The undo's request is held back by the "server"; later ones are recorded.
  const sent: (string | null)[] = []
  let release = () => {}
  const gate = new Promise<void>((resolve) => (release = resolve))
  await page.route('**/api/library/*/poster?*', async (route) => {
    sent.push((route.request().postDataJSON() as { path: string | null }).path)
    if (sent.length === 1) await gate
    await route.fallback()
  })
  await toast(page).getByRole('button', { name: 'Undo' }).click()
  await expect.poll(() => sent.length).toBe(1)

  // Leave the page and come back: a new component, which does not know about the running save.
  await page.goBack()
  await expect(page.getByRole('list', { name: 'My movies' })).toBeVisible()
  await page.goForward()
  await openPicker(page)
  // While the Undo runs, the picker takes no new choice: nothing more is sent.
  await expect(tiles(page).nth(2)).toBeDisabled()
  expect(sent).toEqual([null])

  release()
  await expect(tiles(page).nth(2)).toBeEnabled()
  await tiles(page).nth(2).click()
  await expect(heroImg(page)).toHaveAttribute('src', file('interstellar-en-3.jpg'))
  expect(sent).toEqual([null, '/interstellar-en-3.jpg'])
})

test('undo restores what the server replaced, even when an earlier undo was still queued', async ({ page }) => {
  await start(page, 'posterUndoQueued', 157336)
  await gotoMovie(page, 157336)
  await openPicker(page)
  await tiles(page).nth(1).click() // B
  await expect(heroImg(page)).toHaveAttribute('src', file('interstellar-en-2.jpg'))

  // The undo of B is held back by the "server".
  let release = () => {}
  const gate = new Promise<void>((resolve) => (release = resolve))
  let held = 0
  await page.route('**/api/library/*/poster?*', async (route) => {
    if (held++ === 0) await gate
    await route.fallback()
  })
  await toast(page).getByRole('button', { name: 'Undo' }).click()
  await expect.poll(() => held).toBe(1)

  // The picker still shows B as current, but takes no choice while the undo runs.
  await openPicker(page)
  await expect(tiles(page).nth(1)).toHaveAttribute('aria-pressed', 'true')
  await expect(tiles(page).nth(2)).toBeDisabled()
  release()
  await expect(tiles(page).nth(2)).toBeEnabled()
  await tiles(page).nth(2).click() // C
  await expect(heroImg(page)).toHaveAttribute('src', file('interstellar-en-3.jpg'))

  // Undo of C goes back to the default (what was stored right before C), not to B.
  await toast(page).getByRole('button', { name: 'Undo' }).click()
  await expect(heroImg(page)).toHaveAttribute('src', file('interstellar.jpg'))
  await page.reload()
  await expect(heroImg(page)).toHaveAttribute('src', file('interstellar.jpg'))
})

test('a save finished after leaving the page still shows its toast, and Undo works', async ({ page }) => {
  await start(page, 'posterLeft', 157336)
  await page.goto('/movies')
  await page.getByRole('link', { name: /Interstellar/ }).click()
  await openPicker(page)

  // The save is held back by the "server"; meanwhile the user leaves the page.
  let release = () => {}
  const gate = new Promise<void>((resolve) => (release = resolve))
  let held = 0
  await page.route('**/api/library/*/poster?*', async (route) => {
    held++
    await gate
    await route.fallback()
  })
  await tiles(page).nth(1).click()
  await expect.poll(() => held).toBe(1)
  await page.goBack()
  await expect(page.getByRole('list', { name: 'My movies' })).toBeVisible()

  release()
  await expect(toast(page)).toContainText('Poster changed')
  await expect(page.getByRole('list', { name: 'My movies' }).locator('img')).toHaveAttribute('src', file('interstellar-en-2.jpg'))
  await page.unroute('**/api/library/*/poster?*')
  await toast(page).getByRole('button', { name: 'Undo' }).click()
  await expect(page.getByRole('list', { name: 'My movies' }).locator('img')).toHaveAttribute('src', file('interstellar.jpg'))
})

test('a failed save after leaving the page is told in a toast', async ({ page }) => {
  await start(page, 'posterLeftFails', 157336)
  await page.goto('/movies')
  await page.getByRole('link', { name: /Interstellar/ }).click()
  await openPicker(page)

  let release = () => {}
  const gate = new Promise<void>((resolve) => (release = resolve))
  let held = 0
  await page.route('**/api/library/*/poster?*', async (route) => {
    held++
    await gate
    await route.abort('failed')
  })
  await tiles(page).nth(1).click()
  await expect.poll(() => held).toBe(1)
  await page.goBack()
  await expect(page.getByRole('list', { name: 'My movies' })).toBeVisible()
  release()
  await expect(toast(page)).toContainText('The poster was not saved. No connection to the server')
})

test('a failed save is told in a toast when the picker was closed meanwhile', async ({ page }) => {
  await start(page, 'posterClosedFails', 157336)
  await gotoMovie(page, 157336)
  await openPicker(page)
  let release = () => {}
  const gate = new Promise<void>((resolve) => (release = resolve))
  let held = 0
  await page.route('**/api/library/*/poster?*', async (route) => {
    held++
    await gate
    await route.abort('failed')
  })
  await tiles(page).nth(1).click()
  await expect.poll(() => held).toBe(1)
  await page.keyboard.press('Escape')
  await expect(page.getByRole('dialog')).toHaveCount(0)
  release()
  await expect(toast(page)).toContainText('The poster was not saved. No connection to the server')
})

test('reopening the picker while a save is running still shows its failure', async ({ page }) => {
  await start(page, 'posterReopenFails', 157336)
  await gotoMovie(page, 157336)
  await openPicker(page)
  let release = () => {}
  const gate = new Promise<void>((resolve) => (release = resolve))
  let held = 0
  await page.route('**/api/library/*/poster?*', async (route) => {
    held++
    await gate
    await route.abort('failed')
  })
  await tiles(page).nth(1).click()
  await expect.poll(() => held).toBe(1)
  await page.keyboard.press('Escape')
  await openPicker(page)
  await expect(tiles(page).nth(1)).toBeDisabled() // still saving
  release()
  await expect(page.getByRole('dialog').getByRole('alert')).toBeVisible()
})

test('an open picker shows the right current poster after an Undo finishes', async ({ page }) => {
  await start(page, 'posterPickerFresh', 157336)
  await gotoMovie(page, 157336)
  await openPicker(page)
  await tiles(page).nth(1).click()
  await expect(heroImg(page)).toHaveAttribute('src', file('interstellar-en-2.jpg'))

  // The Undo is held back; the picker opens meanwhile and still shows the own poster as current.
  let release = () => {}
  const gate = new Promise<void>((resolve) => (release = resolve))
  let held = 0
  await page.route('**/api/library/*/poster?*', async (route) => {
    held++
    await gate
    await route.fallback()
  })
  await toast(page).getByRole('button', { name: 'Undo' }).click()
  await expect.poll(() => held).toBe(1)
  await openPicker(page)
  await expect(tiles(page).nth(1)).toHaveAttribute('aria-pressed', 'true')
  // While the Undo runs, nothing can be chosen (a click on "current" would just close the picker).
  await expect(tiles(page).nth(1)).toBeDisabled()
  await expect(tiles(page).first()).toBeDisabled()

  release()
  await expect(tiles(page).first()).toHaveAttribute('aria-pressed', 'true')
  await expect(tiles(page).nth(1)).toHaveAttribute('aria-pressed', 'false')
  await expect(tiles(page).first()).toBeEnabled()
  await expect(tiles(page).nth(1)).toBeEnabled()
})

test('a failure to load the posters reads neutrally and points to the administrator', async ({ page }) => {
  await start(page, 'posterLoadFails', 157336)
  await gotoMovie(page, 157336)
  await page.route('**/api/library/*/posters*', (route) =>
    route.fulfill({ status: 502, json: { error: { code: 'tmdb_unavailable', message: 'TMDB is down' } } }),
  )
  await hero(page).getByRole('button', { name: 'Change poster' }).click()
  await expect(picker(page).getByRole('alert')).toHaveText('Movie data can’t be loaded right now. Try again in a minute; if that doesn’t help, tell the server’s administrator.')
})

test('a movie without a default poster: the own choice can be cleared from the picker', async ({ page }) => {
  await start(page, 'posterNoDefault', 157336)
  await gotoMovie(page, 157336)
  // TMDB "has" no default poster; the user's own choice is the current one.
  await page.route('**/api/library/*/posters*', (route) =>
    route.fulfill({
      json: {
        posters: [
          { path: '/interstellar-en-2.jpg', width: 1000, height: 1500 },
          { path: '/interstellar-en-3.jpg', width: 1000, height: 1500 },
        ],
        defaultPath: '',
        currentPath: '/interstellar-en-2.jpg',
        imageBaseUrl: TMDB_IMAGES,
      },
    }),
  )
  await openPicker(page)
  const sent = page.waitForRequest((r) => r.method() === 'PUT' && r.url().includes('/poster'))
  await picker(page).getByRole('button', { name: 'Use the default (no poster)' }).click()
  const req = await sent
  expect(req.url()).toContain('?lang=en')
  expect(req.postDataJSON()).toEqual({ path: null })
  await expect(toast(page)).toContainText('Back to the default poster')
})

test('a movie with a default poster has no "no poster" button', async ({ page }) => {
  await start(page, 'posterHasDefault', 157336)
  await gotoMovie(page, 157336)
  await openPicker(page)
  await expect(picker(page).getByRole('button', { name: 'Use the default (no poster)' })).toHaveCount(0)
})

test("an Undo keeps its own movie's order after the user went to another movie and back", async ({ page }) => {
  await start(page, 'posterUndoScope', 157336, 129)
  await page.goto('/movies')
  await page.getByRole('link', { name: /Interstellar/ }).click()
  await openPicker(page)
  await tiles(page).nth(1).click()
  await expect(heroImg(page)).toHaveAttribute('src', file('interstellar-en-2.jpg'))

  // The Undo's request is held back by the "server"; later ones are recorded.
  const sent: (string | null)[] = []
  let release = () => {}
  const gate = new Promise<void>((resolve) => (release = resolve))
  await page.route('**/api/library/*/poster?*', async (route) => {
    sent.push((route.request().postDataJSON() as { path: string | null }).path)
    if (sent.length === 1) await gate
    await route.fallback()
  })
  await toast(page).getByRole('button', { name: 'Undo' }).click()
  await expect.poll(() => sent.length).toBe(1)

  // To the other movie and back, without reloading: the Undo must still be queued with the first movie's saves.
  await page.goBack()
  await page.getByRole('link', { name: /Spirited Away/ }).click()
  await expect(hero(page)).toBeVisible()
  await page.goBack()
  await page.getByRole('link', { name: /Interstellar/ }).click()
  await openPicker(page)
  // The Undo is still counted for this movie: the picker takes no choice, nothing new is sent.
  await expect(tiles(page).nth(2)).toBeDisabled()
  expect(sent).toEqual([null])

  release()
  await expect(tiles(page).nth(2)).toBeEnabled()
  await tiles(page).nth(2).click()
  await expect(heroImg(page)).toHaveAttribute('src', file('interstellar-en-3.jpg'))
  expect(sent).toEqual([null, '/interstellar-en-3.jpg'])
  expect((await (await page.request.get(`/api/movies/${movieId(157336)}?lang=en`)).json()).posterPath).toBe('/interstellar-en-3.jpg')
})
