import { expect, test, type Page } from '@playwright/test'
import { account } from './env'
import { signInAs } from './fixtures'

// Search under the header field, the preview card and adding to my list.
//
// The server has a (fake) TMDB key from the start (global.setup.ts); the only
// spec that removes it, tmdb-key.spec.ts, runs after this one.
//
// A list belongs to its account, and tests run in parallel, so every test that
// ADDS a movie signs in as an account of its own (ACCOUNT_KEYS in env.ts). The
// tests that only look share 'searcher', whose list stays empty. The shared
// CATALOG is another matter: a movie is in it as soon as anyone adds it, so a
// result may sit under "In the Framepage catalog" or only under "TMDB" depending
// on what the other tests did. Assertions accept either, unless the test set
// that up itself (a movie only that test adds).

const search = (page: Page) => page.getByRole('combobox', { name: 'Search movies' })
const results = (page: Page) => page.getByRole('listbox', { name: 'Search results' })
const row = (page: Page, title: string) => results(page).getByRole('option').filter({ hasText: title })
const group = (page: Page, name: string) => results(page).getByRole('group', { name })
const myList = (page: Page, name = 'My list') => page.getByRole('list', { name })
const toast = (page: Page) => page.getByRole('status')

test('typing shows results right under the field, TMDB a moment later', async ({ page }) => {
  await signInAs(page, 'searcher')
  await page.goto('/')
  await search(page).fill('interst')
  await expect(results(page)).toBeVisible()
  await expect(row(page, 'Interstellar')).toBeVisible()
  await expect(row(page, 'Interstellar')).toContainText('2014')
  await expect(group(page, 'In my list')).toHaveCount(0)
  await expect(page).toHaveURL(/\/$/) // still on the same page

  await search(page).fill('nothing like this at all')
  await expect(results(page)).toContainText('Nothing found.')

  await page.keyboard.press('Escape')
  await expect(results(page)).toHaveCount(0)
})

test('adding from the results puts the movie into my list', async ({ page }) => {
  await signInAs(page, 'adder')
  await page.goto('/')
  await expect(page.getByText('Your list is empty')).toBeVisible()
  await search(page).fill('arrival')
  await row(page, 'Arrival').getByRole('button', { name: '+ Add' }).click()
  await expect(toast(page)).toHaveText('“Arrival” added to your list: Plan to watch')

  // Now it is under "In my list", with its status.
  const mine = group(page, 'In my list')
  await expect(mine.getByRole('option')).toHaveCount(1)
  await expect(mine).toContainText('Arrival')
  await expect(mine).toContainText('Plan to watch')
  await expect(mine.getByRole('button', { name: '+ Add' })).toHaveCount(0)

  // Clicking elsewhere closes the results; my list is underneath.
  await page.getByRole('heading', { level: 1, name: 'My list' }).click()
  await expect(results(page)).toHaveCount(0)
  await expect(myList(page).getByRole('listitem')).toHaveCount(1)
  await expect(myList(page)).toContainText('Arrival')
  await expect(page.getByText('Movies: 1')).toBeVisible()
  await expect(page.getByText('Your list is empty')).toHaveCount(0)
})

test('preview shows details and adds with a chosen status', async ({ page }) => {
  await signInAs(page, 'statusMenu')
  await page.goto('/')
  await search(page).fill('spirited')
  await row(page, 'Spirited Away').click()

  const dialog = page.getByRole('dialog', { name: 'Spirited Away' })
  await expect(dialog).toBeVisible()
  await expect(dialog).toContainText('千と千尋の神隠し')
  await expect(dialog.getByText('2001 · 2h 5m · Hayao Miyazaki')).toBeVisible()
  await expect(dialog).toContainText('Animation')
  await expect(dialog).toContainText('★ 8.5')
  await expect(dialog).not.toContainText('Japan') // countries are kept, but not shown in the preview
  await expect(dialog.getByRole('link', { name: 'Open on TMDB ↗' })).toHaveAttribute('href', 'https://www.themoviedb.org/movie/129')
  // One button only; the other statuses hide behind ▾.
  await expect(dialog.getByRole('button', { name: /^\+/ })).toHaveCount(0)

  // ▾ opens the status menu; Escape closes the menu first, not the dialog.
  const more = dialog.getByRole('button', { name: 'Add with another status' })
  await more.click()
  const menu = dialog.getByRole('menu', { name: 'Add with another status' })
  await expect(menu.getByRole('menuitem')).toHaveText(['Plan to watchdefault', 'Watched', 'Dropped'])
  await page.keyboard.press('Escape')
  await expect(menu).toHaveCount(0)
  await expect(dialog).toBeVisible()

  // Clicking outside the menu closes it too.
  await more.click()
  await expect(menu).toBeVisible()
  await dialog.getByRole('heading', { name: 'Spirited Away' }).click()
  await expect(menu).toHaveCount(0)

  await more.click()
  await menu.getByRole('menuitem', { name: 'Watched' }).click()
  await expect(dialog.getByText('In your list:')).toContainText('Watched')
  await expect(toast(page)).toHaveText('“Spirited Away” added to your list: Watched')
  await page.keyboard.press('Escape')
  await expect(dialog).toHaveCount(0)
  const item = myList(page).getByRole('listitem').filter({ hasText: 'Spirited Away' })
  await expect(item).toContainText('Watched')

  // The preview links to the full movie page, and closes itself on the way.
  await search(page).fill('spirited')
  await row(page, 'Spirited Away').click()
  await page.getByRole('dialog', { name: 'Spirited Away' }).getByRole('link', { name: 'Open the movie page →' }).click()
  await expect(page).toHaveURL(/\/movies\/129$/)
  await expect(page.getByRole('dialog')).toHaveCount(0)
  await expect(page.getByRole('heading', { level: 1, name: 'Spirited Away' })).toBeVisible()
})

test('"Add to my list" adds with the default status, Plan to watch', async ({ page }) => {
  await signInAs(page, 'defaultAdd')
  await page.goto('/')
  await search(page).fill('parasite')
  await row(page, 'Parasite').click()
  const dialog = page.getByRole('dialog', { name: 'Parasite' })
  await dialog.getByRole('button', { name: 'Add to my list' }).click()
  await expect(dialog.getByText('In your list:')).toContainText('Plan to watch')
  await expect(toast(page)).toHaveText('“Parasite” added to your list: Plan to watch')
  await expect(dialog.getByRole('button', { name: 'Add to my list' })).toHaveCount(0)
  await page.getByRole('button', { name: 'Close' }).click()
  await expect(dialog).toHaveCount(0)
  await expect(myList(page)).toContainText('Parasite')
})

test('keyboard: "/" focuses the search, arrows pick a result, Enter opens it, Escape closes', async ({ page }) => {
  await signInAs(page, 'searcher')
  await page.goto('/')
  await expect(search(page)).toBeVisible()
  await page.keyboard.press('/')
  await expect(search(page)).toBeFocused()
  await page.keyboard.type('parasite')
  await expect(row(page, 'Parasite')).toBeVisible()
  await page.keyboard.press('ArrowDown')
  await expect(row(page, 'Parasite')).toHaveAttribute('aria-selected', 'true')
  await page.keyboard.press('Enter')
  await expect(page.getByRole('dialog', { name: 'Parasite' })).toBeVisible()
  await page.keyboard.press('Escape')
  await expect(page.getByRole('dialog')).toHaveCount(0)

  // "/" does not steal the key while typing in a field.
  await search(page).fill('')
  await search(page).pressSequentially('a/b')
  await expect(search(page)).toHaveValue('a/b')
})

test('a movie someone else added shows up from the catalog, without anyone\'s status', async ({ page, playwright, baseURL }) => {
  // Another person adds Inception (through the API: this test is about what the next person sees).
  const owner = account('catalogOwner')
  const ownerApi = await playwright.request.newContext({ baseURL })
  try {
    const login = await ownerApi.post('/api/auth/login', { data: { email: owner.email, password: owner.password } })
    expect(login.status(), await login.text()).toBe(200)
    const added = await ownerApi.post('/api/list', { data: { tmdbId: 27205, status: 'completed' } })
    expect(added.status(), await added.text()).toBe(201)
  } finally {
    await ownerApi.dispose()
  }

  await signInAs(page, 'catalogReader')
  await page.goto('/')
  await expect(page.getByText('Your list is empty')).toBeVisible()
  await search(page).fill('inception')
  const catalog = group(page, 'In the Framepage catalog')
  await expect(catalog.getByRole('option').filter({ hasText: 'Inception' })).toBeVisible()
  await expect(catalog).not.toContainText('Watched')
  // Not repeated under TMDB: wait until TMDB has answered, then look.
  await expect(group(page, 'TMDB')).toContainText('Nothing more on TMDB.')
  await expect(group(page, 'TMDB')).not.toContainText('Inception')
  // And it is not in the reader's own list.
  await expect(group(page, 'In my list')).toHaveCount(0)
})

test('the Russian interface searches and shows Russian titles', async ({ page }) => {
  await signInAs(page, 'searchRu')
  expect((await page.request.patch('/api/me', { data: { locale: 'ru' } })).status()).toBe(200)
  await page.goto('/')
  await expect(page.getByRole('heading', { level: 1, name: 'Мой список' })).toBeVisible()
  await page.getByRole('combobox', { name: 'Поиск фильмов' }).fill('унесенные')
  const found = page.getByRole('listbox', { name: 'Результаты поиска' }).getByRole('option').filter({ hasText: 'Унесённые призраками' })
  await expect(found).toBeVisible()
  await found.click()
  const dialog = page.getByRole('dialog', { name: 'Унесённые призраками' })
  await expect(dialog.getByText('2001 · 2 ч 5 мин · Хаяо Миядзаки')).toBeVisible()
  await expect(dialog).toContainText('мультфильм')
  await expect(dialog.getByRole('link', { name: 'Открыть на TMDB ↗' })).toHaveAttribute('href', /language=ru-RU/)
  await dialog.getByRole('button', { name: 'Добавить в список' }).click()
  await expect(page.getByRole('status').filter({ hasText: 'добавлен в список: Хочу посмотреть' })).toBeVisible()
  await page.getByRole('button', { name: 'Закрыть' }).click()
  await expect(myList(page, 'Мой список')).toContainText('Унесённые призраками')
})

// Regression: a movie added from a Russian interface showed the Russian
// director's name and poster in the English interface.
test('names and posters follow the interface language after adding', async ({ page }) => {
  await signInAs(page, 'localized')
  expect((await page.request.patch('/api/me', { data: { locale: 'ru' } })).status()).toBe(200)
  const added = await page.request.post('/api/list', { data: { tmdbId: 157336, status: 'planning', lang: 'ru' } })
  expect(added.status(), await added.text()).toBe(201)
  await page.goto('/')
  const card = myList(page, 'Мой список').getByRole('link', { name: /Интерстеллар/ })
  await expect(card.locator('img')).toHaveAttribute('src', '/api/images/w342/interstellar-ru.jpg')

  expect((await page.request.patch('/api/me', { data: { locale: 'en' } })).status()).toBe(200)
  await page.reload()
  const enCard = myList(page).getByRole('link', { name: /Interstellar/ })
  await expect(enCard.locator('img')).toHaveAttribute('src', '/api/images/w342/interstellar.jpg')
  await enCard.click()
  await expect(page).toHaveURL(/\/movies\/157336$/)
  await expect(page.getByText('2014 · 2h 49m · Christopher Nolan')).toBeVisible()
})

test('posters come from our server; the browser never calls TMDB itself', async ({ page, baseURL }) => {
  const ours = new URL(baseURL ?? 'http://127.0.0.1:4080').host
  const elsewhere: string[] = []
  page.on('request', (r) => {
    const u = new URL(r.url())
    if (u.protocol.startsWith('http') && u.host !== ours) elsewhere.push(r.url())
  })
  await signInAs(page, 'searcher')
  await page.goto('/')
  await search(page).fill('interst')
  const poster = row(page, 'Interstellar').locator('img')
  await expect(poster).toHaveAttribute('src', '/api/images/w92/interstellar.jpg')
  await expect.poll(() => poster.evaluate((img: HTMLImageElement) => img.naturalWidth)).toBeGreaterThan(0)
  await row(page, 'Interstellar').click()
  const dialog = page.getByRole('dialog', { name: 'Interstellar' })
  await expect(dialog).toBeVisible()
  await expect(dialog.locator('img').first()).toHaveAttribute('src', /^\/api\/images\/w780\//)
  expect(elsewhere).toEqual([])
})

test('says so when adding fails, and the button works again', async ({ page }) => {
  await signInAs(page, 'searcher')
  await page.route('**/api/list', (route) =>
    route.request().method() === 'POST'
      ? route.fulfill({ status: 502, json: { error: { code: 'tmdb_unavailable', message: 'TMDB is not reachable right now' } } })
      : route.fallback(),
  )
  await page.goto('/')
  await search(page).fill('arrival')
  const add = row(page, 'Arrival').getByRole('button', { name: '+ Add' })
  await add.click()
  await expect(toast(page)).toHaveText('TMDB is not responding right now. Try again in a minute.')
  await expect(add).toBeEnabled()
  await expect(myList(page)).toHaveCount(0)
})

test('a preview that cannot be loaded says why', async ({ page }) => {
  await signInAs(page, 'searcher')
  await page.route('**/api/movies/tmdb/*', (route) =>
    route.fulfill({ status: 409, json: { error: { code: 'tmdb_key_missing', message: 'no TMDB key is set' } } }),
  )
  await page.goto('/')
  await search(page).fill('arrival')
  await row(page, 'Arrival').click()
  const dialog = page.getByRole('dialog')
  await expect(dialog.getByRole('alert')).toHaveText('No TMDB key is set. The administrator adds it in server settings.')
  await page.getByRole('button', { name: 'Close' }).click()
  await expect(dialog).toHaveCount(0)
})

test('the preview keeps focus inside, ignores "/" and returns focus to where it came from', async ({ page }) => {
  await signInAs(page, 'previewFocus')
  const added = await page.request.post('/api/list', { data: { tmdbId: 27205, status: 'planning', lang: 'en' } })
  expect(added.status()).toBe(201)
  await page.goto('/')
  const card = myList(page).getByRole('button', { name: /Inception/ })
  await card.focus()
  await page.keyboard.press('Enter')
  const dialog = page.getByRole('dialog', { name: 'Inception' })
  await expect(dialog).toBeVisible()
  await expect(dialog.getByRole('button', { name: 'Close' })).toBeFocused()

  // Tab and Shift+Tab never reach the page behind the dialog. (At the end of
  // the dialog the browser may pass focus through its own interface, which the
  // page sees as <body>; the next Tab comes back to the dialog.)
  const inDialogOrBody = () => page.evaluate(() => document.activeElement === document.body || !!document.activeElement?.closest('dialog'))
  for (const key of ['Tab', 'Tab', 'Tab', 'Tab', 'Tab', 'Tab', 'Shift+Tab', 'Shift+Tab', 'Shift+Tab', 'Shift+Tab', 'Shift+Tab', 'Shift+Tab']) {
    await page.keyboard.press(key)
    expect(await inDialogOrBody()).toBe(true)
  }
  await expect(search(page)).not.toBeFocused()
  await dialog.getByRole('button', { name: 'Close' }).focus()
  // "/" does not pull focus to the search field behind the dialog.
  await page.keyboard.press('/')
  await expect(search(page)).not.toBeFocused()
  expect(await inDialogOrBody()).toBe(true)

  await page.keyboard.press('Escape')
  await expect(dialog).toHaveCount(0)
  await expect(card).toBeFocused()
})

test('closing a preview opened from a search result focuses the search field', async ({ page }) => {
  await signInAs(page, 'searcher')
  await page.goto('/')
  await search(page).fill('arrival')
  await row(page, 'Arrival').click()
  const dialog = page.getByRole('dialog', { name: 'Arrival' })
  await expect(dialog).toBeVisible()
  await dialog.getByRole('button', { name: 'Close' }).click()
  await expect(dialog).toHaveCount(0)
  await expect(search(page)).toBeFocused()
})

test('Arrow keys and Enter never use TMDB results that are not on screen', async ({ page }) => {
  await signInAs(page, 'searcher')
  let release!: () => void
  const gate = new Promise<void>((resolve) => (release = resolve))
  await page.route('**/api/search/tmdb?*', async (route) => {
    if (new URL(route.request().url()).searchParams.get('q') === 'zeta') {
      return route.fulfill({
        json: { available: true, results: [{ tmdbId: 900001, title: 'Phantom Result', originalTitle: 'Phantom Result', year: 2020, posterPath: '', status: null }] },
      })
    }
    await gate // the second search stays "loading"
    return route.fulfill({ json: { available: true, results: [] } })
  })
  await page.goto('/')
  await search(page).fill('zeta')
  await expect(row(page, 'Phantom Result')).toBeVisible()

  await search(page).fill('zetb')
  await expect(group(page, 'TMDB')).toContainText('Searching TMDB…')
  await expect(row(page, 'Phantom Result')).toHaveCount(0)
  await page.keyboard.press('ArrowDown')
  await page.keyboard.press('Enter')
  await expect(page.getByRole('dialog')).toHaveCount(0)
  release()
  await expect(group(page, 'TMDB')).toContainText('Nothing found.')
})
