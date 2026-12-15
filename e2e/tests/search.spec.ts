import { expect, test, type Page } from '@playwright/test'
import { SIGNED_OUT, account, movieId, moviePath, personPath } from './env'
import { signInAs } from './fixtures'

// Search under the header field: its results open the title's page; adding to my movies.
//
// The server has a (fake) TMDB key from the start (global.setup.ts); the only
// spec that removes it, tmdb-key.spec.ts, runs after this one.
//
// A library belongs to its account, and tests run in parallel, so every test that
// ADDS a movie signs in as an account of its own (ACCOUNT_KEYS in env.ts). The
// tests that only look share 'searcher', whose list stays empty. The shared
// CATALOG is another matter: a movie is in it as soon as anyone opens or adds
// it, so a result may come from the catalog or from TMDB depending on what the
// other tests did. The results are one list either way, so assertions don't
// depend on where a row came from, unless the test set that up itself.

const search = (page: Page) => page.getByRole('combobox', { name: 'Search movies' })
const results = (page: Page) => page.getByRole('listbox', { name: 'Search results' })
const row = (page: Page, title: string) => results(page).getByRole('option').filter({ hasText: title })
const myMovies = (page: Page, name = 'My movies') => page.getByRole('list', { name })
const toast = (page: Page) => page.getByRole('status').filter({ hasText: 'added to your library' })

// The edges are the same everywhere: under 600 px the hint is short, the "/" is gone and the padding is tight;
// under 420 px the logo has no name. At exactly 600 and 420 px the other side applies.
test.describe('the edges of the phone layout', () => {
  const edges = [
    { width: 599, phone: true, name: true },
    { width: 600, phone: false, name: true },
    { width: 419, phone: true, name: false },
    { width: 420, phone: true, name: true },
  ]
  for (const { width, phone, name } of edges) {
    test(`at ${width}px`, async ({ page }) => {
      await page.setViewportSize({ width, height: 844 })
      await signInAs(page, 'searcher')
      await page.goto('/')
      const input = page.getByRole('combobox')
      await expect(input).toBeVisible()
      const hint = await input.getAttribute('placeholder')
      expect(hint === 'Search').toBe(phone)
      expect(await input.evaluate((el) => getComputedStyle(el).paddingRight)).toBe(phone ? '8px' : '40px')
      await expect(page.locator('header kbd')).toBeVisible({ visible: !phone })
      await expect(page.locator('header').getByText('Framepage')).toBeVisible({ visible: name && width < 600 })
    })
  }
})

// On a phone the hint of the field is short, so that it fits whole beside the logo and the avatar.
for (const locale of ['ru-RU', 'en-US']) {
  test.describe(`the hint of the field on a phone, ${locale}`, () => {
    test.use({ locale })
    for (const width of [360, 390, 430]) {
      for (const scheme of ['light', 'dark'] as const) {
        test(`fits whole at ${width}px, ${scheme}`, async ({ page }) => {
          await page.setViewportSize({ width, height: 844 })
          await page.emulateMedia({ colorScheme: scheme })
          await signInAs(page, 'searcher')
          await page.goto('/')
          const input = page.getByRole('combobox')
          await expect(input).toBeVisible()
          // The hint measured in the field's own font against the room the field has for it.
          const { need, room, hint } = await input.evaluate((el: HTMLInputElement) => {
            const cs = getComputedStyle(el)
            const ctx = document.createElement('canvas').getContext('2d')!
            ctx.font = cs.font
            const room = el.clientWidth - parseFloat(cs.paddingLeft) - parseFloat(cs.paddingRight)
            return { need: ctx.measureText(el.placeholder).width, room, hint: el.placeholder }
          })
          expect(hint.length, 'the phone has a short hint').toBeLessThan(20)
          expect(need, `"${hint}" needs ${need}px, the field has ${room}px`).toBeLessThanOrEqual(room)
        })
      }
    }
  })
}

test('typing shows results right under the field, in one list', async ({ page }) => {
  await signInAs(page, 'searcher')
  await page.goto('/')
  await search(page).fill('interst')
  await expect(results(page)).toBeVisible()
  await expect(row(page, 'Interstellar')).toBeVisible()
  await expect(row(page, 'Interstellar')).toContainText('2014')
  // The best match on top; nothing says where a movie comes from.
  await expect(results(page).getByRole('group', { name: 'Top result' })).toContainText('Interstellar')
  await expect(results(page)).not.toContainText('Searching…')
  await expect(results(page)).not.toContainText('TMDB')
  await expect(row(page, 'Interstellar').getByRole('link')).toHaveAttribute('href', moviePath(157336)) // a real link, but not a stop for Tab
  await expect(page).toHaveURL(/\/$/) // still on the same page

  await search(page).fill('nothing like this at all')
  await expect(results(page)).toContainText('Nothing found.')

  await page.keyboard.press('Escape')
  await expect(results(page)).toHaveCount(0)
})

test('adding from the results puts the movie into my movies', async ({ page }) => {
  await signInAs(page, 'adder')
  await page.goto('/movies')
  await expect(page.getByText('Your library is empty')).toBeVisible()
  await search(page).fill('arrival')
  await row(page, 'Arrival').getByRole('button', { name: '+ Add' }).click()
  await expect(toast(page)).toHaveText('“Arrival” added to your library: Plan to watch')

  // Now the row shows its status instead of the button.
  const mine = row(page, 'Arrival')
  await expect(mine).toHaveCount(1)
  await expect(mine).toContainText('Plan to watch')
  await expect(mine.getByRole('button', { name: '+ Add' })).toHaveCount(0)

  // Clicking elsewhere closes the results; my movies is underneath.
  // (far from the results, which open under the field at the left of the page)
  await page.getByRole('main').click({ position: { x: 900, y: 20 } })
  await expect(results(page)).toHaveCount(0)
  await expect(myMovies(page).getByRole('listitem')).toHaveCount(1)
  await expect(myMovies(page)).toContainText('Arrival')
  await expect(page.getByText('Movies: 1')).toBeVisible()
  await expect(page.getByText('Your library is empty')).toHaveCount(0)
})

test('a click on a result opens the movie page, closes the results and adds with a chosen status there', async ({ page }) => {
  await signInAs(page, 'statusMenu')
  await page.goto('/')
  await search(page).fill('spirited')
  await row(page, 'Spirited Away').click()

  await expect(page).toHaveURL(new RegExp(`${moviePath(129)}$`))
  await expect(page.getByRole('heading', { level: 1, name: 'Spirited Away' })).toBeVisible()
  await expect(page.getByRole('dialog')).toHaveCount(0)
  await expect(results(page)).toHaveCount(0)
  await expect(search(page)).toHaveAttribute('aria-expanded', 'false')
  await expect(search(page)).not.toBeFocused()

  const mine = page.getByRole('region', { name: 'Mine' })
  await mine.getByRole('button', { name: 'Add with another status' }).click()
  await mine.getByRole('menuitem', { name: /Watched/ }).click()
  await expect(toast(page)).toHaveText('“Spirited Away” added to your library: Watched')
  await expect(mine.getByRole('button', { name: /^Status / })).toContainText('Watched')
})

test('"Add to library" on the page adds with the default status, Plan to watch', async ({ page }) => {
  await signInAs(page, 'defaultAdd')
  await page.goto('/')
  await search(page).fill('parasite')
  await row(page, 'Parasite').click()
  await expect(page.getByRole('heading', { level: 1, name: 'Parasite' })).toBeVisible()
  const mine = page.getByRole('region', { name: 'Mine' })
  await mine.getByRole('button', { name: 'Add to library' }).click()
  await expect(toast(page)).toHaveText('“Parasite” added to your library: Plan to watch')
  await expect(mine.getByRole('button', { name: /^Status / })).toContainText('Plan to watch')
  await expect(mine.getByRole('button', { name: 'Add to library' })).toHaveCount(0)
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
  await expect(page).toHaveURL(new RegExp(`${moviePath(496243)}$`))
  await expect(page.getByRole('heading', { level: 1, name: 'Parasite' })).toBeVisible()
  await expect(results(page)).toHaveCount(0)
  await expect(search(page)).not.toBeFocused()

  // "/" does not steal the key while typing in a field.
  await search(page).fill('')
  await search(page).pressSequentially('a/b')
  await expect(search(page)).toHaveValue('a/b')
})

test('a movie someone else added shows up from the catalog, without anyone\'s status', async ({ page, playwright, baseURL }) => {
  // Another person adds Inception (through the API: this test is about what the next person sees).
  const owner = account('catalogOwner')
  const ownerApi = await playwright.request.newContext({ baseURL, storageState: SIGNED_OUT })
  try {
    const login = await ownerApi.post('/api/auth/login', { data: { email: owner.email, password: owner.password } })
    expect(login.status(), await login.text()).toBe(200)
    const added = await ownerApi.post('/api/library', { data: { id: movieId(27205), status: 'completed' } })
    expect(added.status(), await added.text()).toBe(201)
  } finally {
    await ownerApi.dispose()
  }

  await signInAs(page, 'catalogReader')
  await page.goto('/movies')
  await expect(page.getByText('Your library is empty')).toBeVisible()
  await search(page).fill('inception')
  await expect(row(page, 'Inception')).toBeVisible()
  // Once TMDB has answered too, it is still there once, without the owner's status.
  await expect(results(page)).not.toContainText('Searching…')
  await expect(row(page, 'Inception')).toHaveCount(1)
  await expect(row(page, 'Inception')).not.toContainText('Watched')
  await expect(row(page, 'Inception').getByRole('button', { name: '+ Add' })).toBeVisible()
})

test('the Russian interface searches and shows Russian titles', async ({ page }) => {
  await signInAs(page, 'searchRu')
  expect((await page.request.patch('/api/me', { data: { locale: 'ru' } })).status()).toBe(200)
  await page.goto('/')
  await expect(page.getByRole('heading', { level: 1, name: 'Главная' })).toBeVisible()
  await page.getByRole('combobox', { name: 'Поиск фильмов' }).fill('унесенные')
  const found = page.getByRole('listbox', { name: 'Результаты поиска' }).getByRole('option').filter({ hasText: 'Унесённые призраками' })
  await expect(found).toBeVisible()
  await found.click()
  await expect(page.getByRole('heading', { level: 1, name: 'Унесённые призраками' })).toBeVisible()
  await page.getByRole('region', { name: 'Моё' }).getByRole('button', { name: 'Добавить в библиотеку' }).click()
  await expect(page.getByRole('status').filter({ hasText: 'добавлен в библиотеку: Хочу посмотреть' })).toBeVisible()
  await page.goto('/movies')
  await expect(myMovies(page, 'Мои фильмы')).toContainText('Унесённые призраками')
})

// Regression: a movie added from a Russian interface showed the Russian
// director's name and poster in the English interface.
test('names and posters follow the interface language after adding', async ({ page }) => {
  await signInAs(page, 'localized')
  expect((await page.request.patch('/api/me', { data: { locale: 'ru' } })).status()).toBe(200)
  const added = await page.request.post('/api/library?lang=ru', { data: { id: movieId(157336), status: 'planning' } })
  expect(added.status(), await added.text()).toBe(201)
  await page.goto('/movies')
  const card = myMovies(page, 'Мои фильмы').getByRole('link', { name: /Интерстеллар/ })
  await expect(card.locator('img')).toHaveAttribute('src', '/api/images/w342/interstellar-ru.jpg')

  expect((await page.request.patch('/api/me', { data: { locale: 'en' } })).status()).toBe(200)
  await page.reload()
  const enCard = myMovies(page).getByRole('link', { name: /Interstellar/ })
  await expect(enCard.locator('img')).toHaveAttribute('src', '/api/images/w342/interstellar.jpg')
  await enCard.click()
  await expect(page).toHaveURL(new RegExp(`${moviePath(157336)}$`))
  await expect(page.getByText('2014 · PG-13 · 2h 49m · Christopher Nolan')).toBeVisible()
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
  await expect(page.getByRole('heading', { level: 1, name: 'Interstellar' })).toBeVisible()
  await expect(page.locator('img[src^="/api/images/"]').first()).toBeVisible()
  expect(elsewhere).toEqual([])
})

test('says so when adding fails, and the button works again', async ({ page }) => {
  await signInAs(page, 'searcher')
  await page.route('**/api/library?*', (route) =>
    route.request().method() === 'POST'
      ? route.fulfill({ status: 502, json: { error: { code: 'tmdb_unavailable', message: 'TMDB is not reachable right now' } } })
      : route.fallback(),
  )
  await page.goto('/movies')
  await search(page).fill('arrival')
  const add = row(page, 'Arrival').getByRole('button', { name: '+ Add' })
  await add.click()
  await expect(page.getByRole('status').filter({ hasText: 'Movie data' })).toHaveText('Movie data can’t be loaded right now. Try again in a minute; if that doesn’t help, tell the server’s administrator.')
  await expect(add).toBeEnabled()
  await expect(myMovies(page)).toHaveCount(0)
})

test('a result is a real link: Ctrl+click opens a new tab and leaves the results; "+ Add" is not inside the link', async ({ page, context }) => {
  await signInAs(page, 'searcher')
  await page.goto('/')
  await search(page).fill('spirited')
  const link = row(page, 'Spirited Away').getByRole('link')
  await expect(link).toHaveAttribute('href', moviePath(129))
  await expect(link.getByRole('button')).toHaveCount(0)
  const opened = context.waitForEvent('page')
  await link.click({ modifiers: ['ControlOrMeta'] })
  const tab = await opened
  await tab.waitForURL(new RegExp(`${moviePath(129)}$`))
  await expect(tab.getByRole('heading', { level: 1, name: 'Spirited Away' })).toBeVisible()
  await tab.close()
  await expect(page).toHaveURL(/\/$/)
  await expect(results(page)).toBeVisible()
})

test('a movie that cannot be loaded says so neutrally and points to the administrator', async ({ page }) => {
  await signInAs(page, 'searcher')
  await page.route('**/api/movies/*', (route) =>
    route.fulfill({ status: 409, json: { error: { code: 'tmdb_key_missing', message: 'no TMDB key is set' } } }),
  )
  await page.goto('/')
  await search(page).fill('arrival')
  await row(page, 'Arrival').click()
  await expect(page).toHaveURL(new RegExp(`${moviePath(329865)}$`))
  await expect(page.getByRole('alert')).toHaveText('Movies can’t be loaded: the server isn’t set up for that yet. Tell the server’s administrator.')
  await expect(page.getByRole('button', { name: 'Retry' })).toBeVisible()
})

test('a movie the catalog may lack: its page waits for the import, then shows the movie', async ({ page }) => {
  await signInAs(page, 'searcher')
  // The import is held until the loading state has been seen.
  let release!: () => void
  const gate = new Promise<void>((r) => (release = r))
  await page.route('**/api/movies/*', async (route) => {
    await gate
    await route.continue()
  })
  await page.goto('/')
  await search(page).fill('free solo')
  await row(page, 'Free Solo').click()
  await expect(page).toHaveURL(new RegExp(`${moviePath(515042)}$`))
  await expect(page.getByRole('status').filter({ hasText: 'Loading the movie…' })).toBeVisible()
  release()
  await expect(page.getByRole('heading', { level: 1, name: 'Free Solo' })).toBeVisible()
  await expect(results(page)).toHaveCount(0)
})

test.describe('on a phone', () => {
  test.use({ viewport: { width: 390, height: 844 } })

  test('the results are as wide as the screen: tabs do not overlap and the title is not hidden by "+ Add"', async ({ page }) => {
    await signInAs(page, 'searcher')
    await page.goto('/')
    await search(page).fill('spirited')
    await expect(row(page, 'Spirited Away')).toBeVisible()
    const list = (await results(page).boundingBox())!
    expect(list.x).toBeGreaterThanOrEqual(0)
    expect(list.x + list.width).toBeLessThanOrEqual(390)
    expect(list.width).toBeGreaterThan(350)
    const tabs = await page.getByRole('group', { name: 'What to search' }).getByRole('button').evaluateAll((els) => els.map((e) => e.getBoundingClientRect()))
    for (let i = 1; i < tabs.length; i++) expect(tabs[i].left).toBeGreaterThanOrEqual(tabs[i - 1].right - 0.5)
    const title = row(page, 'Spirited Away').getByText('Spirited Away', { exact: true })
    const add = row(page, 'Spirited Away').getByRole('button', { name: '+ Add' })
    const t = (await title.boundingBox())!
    const a = (await add.boundingBox())!
    expect(t.width).toBeGreaterThan(80)
    expect(t.x + t.width).toBeLessThanOrEqual(a.x)
  })

  test('a tap or Enter on a result opens the page and closes the results', async ({ page }) => {
    await signInAs(page, 'searcher')
    await page.goto('/')
    await search(page).fill('spirited')
    await row(page, 'Spirited Away').click()
    await expect(page).toHaveURL(new RegExp(`${moviePath(129)}$`))
    await expect(page.getByRole('heading', { level: 1, name: 'Spirited Away' })).toBeVisible()
    await expect(results(page)).toHaveCount(0)
    await expect(search(page)).toHaveAttribute('aria-expanded', 'false')
    await expect(search(page)).not.toBeFocused()
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(true)

    await search(page).fill('interstellar')
    await expect(row(page, 'Interstellar')).toBeVisible()
    await search(page).press('ArrowDown')
    await search(page).press('Enter')
    await expect(page).toHaveURL(new RegExp(`${moviePath(157336)}$`))
    await expect(page.getByRole('heading', { level: 1, name: 'Interstellar' })).toBeVisible()
    await expect(results(page)).toHaveCount(0)
    await expect(search(page)).not.toBeFocused()
  })
})

// Answers of the search for the tests that set them up: a movie, a book and the shape of an answer.
const fakeMovie = (tmdbId: number, title: string) => ({ id: movieId(tmdbId), type: 'movie', title, originalTitle: title, year: 2020, posterPath: '', entry: null })
const fakeBook = (id: string, title: string) => ({ id, type: 'book', title, originalTitle: title, year: 1990, posterPath: '', entry: null, authors: ['Someone'] })
const answer = (items: object[], tmdb = 'ok') => ({ top: null, sections: items.length ? [{ type: 'movie', items, more: false }] : [], tmdb })

test('Arrow keys and Enter never use results that are not on screen', async ({ page }) => {
  await signInAs(page, 'searcher')
  let release!: () => void
  const gate = new Promise<void>((resolve) => (release = resolve))
  await page.route('**/api/search/sections?*', async (route) => {
    if (new URL(route.request().url()).searchParams.get('q') === 'zeta') {
      return route.fulfill({ json: answer([fakeMovie(900001, 'Phantom Result')]) })
    }
    await gate // the second search stays "loading"
    return route.fulfill({ json: answer([]) })
  })
  await page.goto('/')
  await search(page).fill('zeta')
  await expect(row(page, 'Phantom Result')).toBeVisible()

  await search(page).fill('zetb')
  await expect(results(page)).toContainText('Searching…')
  await page.keyboard.press('ArrowDown')
  await page.keyboard.press('Enter')
  await expect(page).toHaveURL(/\/$/)
  release()
  await expect(results(page)).toContainText('Nothing found.')
})

test('books from Open Library come later and fill their section below, without moving what is shown', async ({ page }) => {
  await signInAs(page, 'bookSearcher')
  expect((await page.request.patch('/api/me', { data: { libraryTypes: ['movie', 'series', 'book'] } })).status()).toBe(200)
  let release!: () => void
  const gate = new Promise<void>((resolve) => (release = resolve))
  await page.route('**/api/search/sections?*', (route) =>
    route.fulfill({
      json: {
        top: fakeMovie(900011, 'Omega'),
        sections: [
          { type: 'book', items: [fakeBook('7c2wqz1k01', 'Omega Book Saved')], more: false },
          { type: 'person', items: [{ type: 'person', id: 'm1t2swwg01', name: 'Omega Person', originalName: null, photoPath: '', knownFor: 'Acting', onlyBooks: false, knownWorks: ['Omega'] }], more: false },
        ],
        tmdb: 'ok',
      },
    }),
  )
  await page.route('**/api/search/books?*', async (route) => {
    await gate
    // The catalog's book is in Open Library's answer too: it must not show twice.
    return route.fulfill({
      json: {
        openLibrary: 'ok',
        books: [fakeBook('7c2wqz1k02', 'Omega Book Found'), fakeBook('7c2wqz1k01', 'Omega Book Saved'), fakeBook('7c2wqz1k03', 'Omega Book Two'), fakeBook('7c2wqz1k04', 'Omega Book Three'), fakeBook('7c2wqz1k05', 'Omega Book Four')],
        authors: [{ type: 'person', id: 'm1t2swwg02', name: 'Omega Author', originalName: null, photoPath: '', knownFor: 'Writing', onlyBooks: true, knownWorks: ['Omega Book Found'] }],
      },
    })
  })
  await page.goto('/')
  await search(page).fill('omega')
  // A section that shows everything it found has no "All … →".
  await expect(results(page).getByRole('option')).toHaveText([/Omega/, /Omega Book Saved/, /Omega Person/])
  await expect(results(page)).toContainText('Searching…')
  release()
  // Four books are shown and there are more: now Books has its link; People shows both, so none.
  await expect(results(page).getByRole('option')).toHaveText([/Omega/, /Omega Book Saved/, /Omega Book Found/, /Omega Book Two/, /Omega Book Three/, /All books/, /Omega Person/, /Omega Author/])
  await expect(results(page)).not.toContainText('Searching…')
  await expect(row(page, 'Omega Author')).toContainText('Author · Omega Book Found')

  // "All books →" opens the Books tab.
  await results(page).getByRole('option', { name: 'All books →' }).click()
  await expect(page.getByRole('group', { name: 'What to search' }).getByRole('button', { name: 'Books' })).toHaveAttribute('aria-pressed', 'true')
})

test('Open Library asking to slow down says so in its own words', async ({ page }) => {
  await signInAs(page, 'searcher')
  await page.route('**/api/search/sections?*', (route) => route.fulfill({ json: answer([fakeMovie(900021, 'Tau Saved')]) }))
  await page.route('**/api/search/books?*', (route) => route.fulfill({ json: { openLibrary: 'busy', books: [], authors: [] } }))
  await page.goto('/')
  await search(page).fill('tau')
  await expect(row(page, 'Tau Saved')).toBeVisible()
  await expect(results(page)).toContainText('Open Library asks us to wait a little, so books from it may be missing. Try again in a minute.')
  await expect(results(page)).not.toContainText('Not everything could be searched')
})

test('when part of the search fails, what was found is still shown', async ({ page }) => {
  await signInAs(page, 'searcher')
  await page.route('**/api/search/sections?*', (route) => route.fulfill({ json: answer([fakeMovie(900021, 'Sigma Saved')], 'failed') }))
  await page.goto('/')
  await search(page).fill('sigma')
  await expect(row(page, 'Sigma Saved')).toBeVisible()
  await expect(results(page)).toContainText('Not everything could be searched right now.')
  await expect(results(page)).not.toContainText('TMDB')
})

test('opening a movie puts it in the shared catalog', async ({ page, playwright, baseURL }) => {
  // The reader only opens the page; then someone else finds it in the catalog.
  await signInAs(page, 'searcher')
  await page.goto('/')
  await search(page).fill('parasite')
  await row(page, 'Parasite').click()
  await expect(page.getByRole('heading', { level: 1, name: 'Parasite' })).toBeVisible()

  const other = account('catalogReader')
  const api = await playwright.request.newContext({ baseURL, storageState: SIGNED_OUT })
  try {
    expect((await api.post('/api/auth/login', { data: { email: other.email, password: other.password } })).status()).toBe(200)
    const found = await api.get('/api/search/sections?q=parasite&lang=en&type=movie')
    const body = (await found.json()) as { sections: { items: { id: string; entry: unknown }[] }[] }
    expect(body.sections[0]?.items).toContainEqual(expect.objectContaining({ id: movieId(496243), entry: null }))
  } finally {
    await api.dispose()
  }
  // Opening it doesn't put it in the reader's list.
  await page.goto('/movies')
  await expect(myMovies(page)).toHaveCount(0)
})

test('a person is found by their name and comes first; their row opens their page', async ({ page }) => {
  await signInAs(page, 'personSearcher')
  await page.goto('/')
  await search(page).fill('brad pitt')
  const top = results(page).getByRole('group', { name: 'Top result' })
  await expect(top.getByRole('option')).toHaveText(/Brad Pitt.*Person.*Actor/)
  await expect(results(page)).not.toContainText('Searching…')
  // Only the person: their films are not found by the name.
  await expect(results(page).getByRole('group', { name: 'Movies' })).toHaveCount(0)

  // The keyboard: the first row is the person, Enter opens their page.
  await search(page).press('ArrowDown')
  await expect(top.getByRole('option')).toHaveAttribute('aria-selected', 'true')
  await search(page).press('Enter')
  await expect(page).toHaveURL(new RegExp(`${personPath(287)}$`))
  await expect(page.getByRole('heading', { level: 1, name: 'Brad Pitt' })).toBeVisible()
})

test('All: a section per type, the exact match first; the Books and People tabs', async ({ page }) => {
  await signInAs(page, 'bookSearcher')
  expect((await page.request.patch('/api/me', { data: { libraryTypes: ['movie', 'series', 'book'], locale: 'en' } })).status()).toBe(200)
  await page.goto('/')
  await search(page).fill('rebecca')
  // Rebecca is a movie and a book: the movie is the top result, the book has its section.
  await expect(results(page).getByRole('group', { name: 'Top result' }).getByRole('option')).toHaveText(/Rebecca.*Movie.*1940/)
  const books = results(page).getByRole('group', { name: 'Books' })
  await expect(books.getByRole('option', { name: /Rebecca/ })).toContainText('Daphne du Maurier')
  // The one book is all there is: no "All books →".
  await expect(books.getByRole('option', { name: 'All books →' })).toHaveCount(0)

  const tabs = page.getByRole('group', { name: 'What to search' })
  await tabs.getByRole('button', { name: 'Books' }).click()
  await expect(tabs.getByRole('button', { name: 'Books' })).toHaveAttribute('aria-pressed', 'true')
  await expect(results(page).getByRole('group', { name: 'Top result' })).toHaveCount(0)
  await expect(results(page).getByRole('option', { name: /All books/ })).toHaveCount(0)
  await expect(row(page, 'Rebecca')).toContainText('Book')

  // People: the people only.
  await tabs.getByRole('button', { name: 'People' }).click()
  await search(page).fill('pitt')
  await expect(row(page, 'Brad Pitt')).toContainText('Actor')
  await expect(results(page).getByRole('option').filter({ hasText: /Movie|Series|Book/ })).toHaveCount(0)

  // A click on the book opens its page.
  await tabs.getByRole('button', { name: 'Books' }).click()
  await search(page).fill('rebecca')
  await row(page, 'Rebecca').getByRole('link').click()
  await expect(page).toHaveURL(/\/books\//)
  await expect(page.getByRole('heading', { level: 1, name: 'Rebecca' })).toBeVisible()
})
