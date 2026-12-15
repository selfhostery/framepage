import { expect, test, type Page } from '@playwright/test'
import { moviePath, seriesPath, movieId, type AccountKey } from './env'
import { signInAs } from './fixtures'

// The library types: "What will your library hold?" before anything else for an
// account that hasn't answered it, Settings → Library, and a type turned off
// leaving what is the user's own (the menu, Home, the sync screen; its library
// kept) but not the catalog: search, a title's page, where "Add to library"
// turns the type on first. Each test signs in as an account of its own: the
// choice is per account. The first administrator's question is in
// global.setup.ts and first-run.spec.ts, sign-up's in registration.spec.ts.

const INTERSTELLAR = 157336
const INCEPTION = 27205
const SEVERANCE = 95396
const JSON_HEADERS = { 'Content-Type': 'application/json' }

const seriesId = (tmdbId: number) => seriesPath(tmdbId).replace('/series/', '')
const step = (page: Page) => page.getByRole('heading', { name: 'What will your library hold?' })
const box = (page: Page, name: string) => page.getByRole('checkbox', { name, exact: true })
const sidebar = (page: Page) => page.getByRole('navigation', { name: 'Main navigation' })
const librarySettings = (page: Page) => page.getByRole('region', { name: 'Library' })
const mine = (page: Page) => page.getByRole('region', { name: 'Mine' })
const question = (page: Page) => page.getByRole('dialog')

async function add(page: Page, id: string, status: string) {
  const res = await page.request.post('/api/library?lang=en', { data: { id, status }, headers: JSON_HEADERS })
  expect(res.status(), await res.text()).toBe(201)
}

async function libraryTypes(page: Page): Promise<string[]> {
  return ((await (await page.request.get('/api/me')).json()) as { libraryTypes: string[] }).libraryTypes
}

/** Signs in with the account's choice reset to both types (a rerun on a reused stand starts the same). */
async function both(page: Page, key: AccountKey) {
  await signInAs(page, key)
  const res = await page.request.patch('/api/me', { data: { libraryTypes: ['movie', 'series'], locale: 'en' } })
  expect(res.status(), await res.text()).toBe(200)
}

/** Takes the title out of the library, if it is there (a rerun on a reused stand starts the same). */
async function removeIfThere(page: Page, id: string) {
  const res = await page.request.delete(`/api/library/${id}`, { headers: JSON_HEADERS })
  expect([200, 404], await res.text()).toContain(res.status())
}

test('a new account is asked what its library will hold first, with the keyboard, and lands where it was going', async ({ page }) => {
  await signInAs(page, 'libStep')
  await page.goto('/series')
  await expect(step(page)).toBeVisible()
  // Nothing of the app yet.
  await expect(sidebar(page)).toHaveCount(0)
  await expect(box(page, 'Movies')).toBeChecked()
  await expect(box(page, 'TV Series')).toBeChecked()
  // Books can be turned on (off to begin with); Manga is not built yet.
  await expect(box(page, 'Manga Soon')).toBeDisabled()
  await expect(box(page, 'Manga Soon')).not.toBeChecked()
  await expect(box(page, 'Books')).toBeEnabled()
  await expect(box(page, 'Books')).not.toBeChecked()
  await expect(page.getByText('You can change this later in Settings → Library.')).toBeVisible()

  // The keyboard: Space turns Movies off; TV Series, the last one on, can't be turned off.
  await box(page, 'Movies').focus()
  await page.keyboard.press('Space')
  await expect(box(page, 'Movies')).not.toBeChecked()
  await expect(box(page, 'TV Series')).toBeDisabled()
  await expect(box(page, 'TV Series')).toHaveAccessibleDescription('At least one type stays on.')
  await page.keyboard.press('Space')
  await expect(box(page, 'Movies')).toBeChecked()
  await expect(box(page, 'TV Series')).toBeEnabled()
  await page.keyboard.press('Tab')
  await expect(box(page, 'TV Series')).toBeFocused()
  await page.keyboard.press('Space')
  await expect(box(page, 'TV Series')).not.toBeChecked()
  // Continue (Enter on the button) saves it and opens the address asked for: series are off now.
  await page.getByRole('button', { name: 'Continue' }).focus()
  await page.keyboard.press('Enter')
  const off = page.getByRole('heading', { level: 1, name: 'Series aren’t in your library' })
  await expect(off).toBeVisible()
  await expect(page).toHaveURL('/series')
  const me = (await (await page.request.get('/api/me')).json()) as { libraryTypes: string[]; libraryTypesChosen: boolean }
  expect(me).toMatchObject({ libraryTypes: ['movie'], libraryTypesChosen: true })

  // Asked once: not again after a reload.
  await page.reload()
  await expect(off).toBeVisible()
  await expect(step(page)).toHaveCount(0)

  // The page's button turns series on, as the setting does: the address is My series now.
  await page.getByRole('button', { name: 'Add series to my library' }).click()
  await expect(page.getByRole('heading', { level: 1, name: 'My series' })).toBeVisible()
  await expect(page).toHaveURL('/series')
  await expect(sidebar(page).getByRole('link', { name: 'TV Series' })).toBeVisible()
  expect(await libraryTypes(page)).toEqual(['movie', 'series'])
})

test.describe('in Russian', () => {
  // A new account has no language of its own: the browser's is used.
  test.use({ locale: 'ru-RU' })

  test('the question fits a phone', async ({ page }) => {
    await page.setViewportSize({ width: 390, height: 844 })
    await signInAs(page, 'libStepPhone')
    await page.goto('/')
    await expect(page.getByRole('heading', { name: 'Что будет в вашей библиотеке?' })).toBeVisible()
    await expect(box(page, 'Манга Скоро')).toBeDisabled()
    await expect(page.getByText('Это можно изменить позже в Настройках → Библиотека.')).toBeVisible()
    // Nothing sticks out sideways.
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(true)
    await page.getByRole('button', { name: 'Продолжить' }).click()
    await expect(page.getByRole('heading', { level: 1, name: 'Главная' })).toBeAttached()
  })
})

test('series turned off leave the menu and Home but not the search, and come back with the library as it was', async ({ page }) => {
  await both(page, 'libSeriesOff')
  await add(page, movieId(INTERSTELLAR), 'watching')
  await add(page, seriesId(SEVERANCE), 'watching')

  await page.goto('/')
  const watching = page.getByRole('region', { name: 'Continue watching' })
  await expect(watching.getByRole('list', { name: 'TV Series' })).toContainText('Severance')
  await expect(sidebar(page).getByRole('link', { name: 'TV Series' })).toBeVisible()

  // Settings → Library, from the account menu.
  await page.getByRole('button', { name: 'Account menu' }).click()
  await page.getByRole('menuitem', { name: 'Settings' }).click()
  await page.getByRole('navigation', { name: 'Settings sections' }).getByRole('link', { name: 'Library' }).click()
  await expect(page).toHaveURL('/settings/library')
  await expect(librarySettings(page)).toContainText('What your library holds')
  await box(page, 'TV Series').uncheck()
  await expect(librarySettings(page).getByRole('status')).toHaveText('✓ Saved')
  await expect(box(page, 'Movies')).toBeDisabled()

  // The menu and Home have no series now.
  await expect(sidebar(page).getByRole('link', { name: 'TV Series' })).toHaveCount(0)
  await expect(sidebar(page).getByRole('link', { name: 'Movies' })).toBeVisible()
  // Manga is never in the menu (no library holds it yet), and Books is off.
  await expect(sidebar(page).getByRole('group', { name: 'Library' }).getByRole('button', { name: 'Manga Soon' })).toHaveCount(0)
  await sidebar(page).getByRole('link', { name: 'Home' }).click()
  await expect(watching.getByRole('list', { name: 'Movies' })).toContainText('Interstellar')
  await expect(watching.getByRole('list', { name: 'TV Series' })).toHaveCount(0)

  // The search is of the whole catalog: series too, with every tab; no "+ Add" for a series.
  const search = page.getByRole('combobox', { name: 'Search movies, series, books and people', exact: true })
  await search.fill('severance')
  const results = page.getByRole('listbox', { name: 'Search results' })
  await expect(results.getByRole('option').first()).toContainText('Severance')
  await expect(results.getByRole('option').first().getByRole('button', { name: '+ Add' })).toHaveCount(0)
  await expect(page.getByRole('group', { name: 'What to search' }).getByRole('button')).toHaveText(['All', 'Movies', 'Series', 'Books', 'People'])
  await page.getByRole('group', { name: 'What to search' }).getByRole('button', { name: 'Series' }).click()
  await expect(results.getByRole('option').first()).toContainText('Severance')
  await search.press('Escape')

  // The old address says so, with a way to turn series on.
  await page.goto('/series')
  await expect(page.getByRole('heading', { level: 1, name: 'Series aren’t in your library' })).toBeVisible()
  await expect(page.getByText('Anything you added before is kept.')).toBeVisible()
  await expect(page.getByRole('button', { name: 'Add series to my library' })).toBeVisible()

  // A series' own page opens as usual; Mine shows the kept entry to read only, no ticks.
  await page.goto(seriesPath(SEVERANCE))
  await expect(page.getByRole('heading', { level: 1, name: 'Severance' })).toBeVisible()
  await expect(mine(page)).toContainText('In your library')
  await expect(mine(page)).toContainText('Watching')
  await expect(mine(page)).toContainText('Series are turned off in your library.')
  await expect(mine(page)).not.toContainText('isn’t in your library')
  await expect(mine(page).getByRole('button', { name: 'Turn series on' })).toBeVisible()
  await expect(mine(page).getByRole('button', { name: 'Add to library' })).toHaveCount(0)
  await expect(mine(page).getByRole('button', { name: /^Status / })).toHaveCount(0)
  await expect(page.getByRole('button', { name: /^Mark S\d+ E\d+ watched$/ })).toHaveCount(0)
  await page.goto(seriesPath(SEVERANCE) + '/seasons/1')
  await expect(page.getByRole('heading', { level: 1 })).toContainText('Season 1')
  await expect(page.getByText(/^\d+ of \d+ watched$/)).toBeVisible()
  await expect(page.getByRole('button', { name: 'Watched: S1 E1' })).toHaveCount(0)
  await expect(page.getByRole('button', { name: 'Mark season watched' })).toHaveCount(0)
  await expect(page.getByText('Series are turned off in your library.')).toBeVisible()
  await expect(page.getByRole('button', { name: 'Turn series on' })).toBeVisible()
  await expect(page.getByRole('button', { name: 'Add to library' })).toHaveCount(0)
  // The server refuses it as well.
  const tick = await page.request.put(`/api${seriesPath(SEVERANCE)}/seasons/1/episodes/1/watched`, { headers: JSON_HEADERS })
  expect(tick.status()).toBe(422)

  // On again: everything is there.
  await page.goto('/settings/library')
  await box(page, 'TV Series').check()
  await expect(librarySettings(page).getByRole('status')).toHaveText('✓ Saved')
  await sidebar(page).getByRole('link', { name: 'TV Series' }).click()
  await expect(page).toHaveURL('/series')
  await expect(page.getByRole('main')).toContainText('Severance')
  await sidebar(page).getByRole('link', { name: 'Home' }).click()
  await expect(watching.getByRole('list', { name: 'TV Series' })).toContainText('Severance')
})

test('"Add to library" on a series of a type turned off asks, then turns series on and adds it', async ({ page }) => {
  await both(page, 'libAddSeries')
  await removeIfThere(page, seriesId(SEVERANCE))
  expect((await page.request.patch('/api/me', { data: { libraryTypes: ['movie'] } })).status()).toBe(200)
  await page.goto(seriesPath(SEVERANCE))
  await expect(page.getByRole('heading', { level: 1, name: 'Severance' })).toBeVisible()

  // Cancel changes nothing.
  await mine(page).getByRole('button', { name: 'Add to library' }).click()
  await expect(question(page).getByRole('heading', { name: 'Add series to your library?' })).toBeVisible()
  await expect(question(page)).toContainText('Adding “Severance” turns them on: My series appears in the menu')
  await question(page).getByRole('button', { name: 'Cancel' }).click()
  await expect(question(page)).toHaveCount(0)
  expect(await libraryTypes(page)).toEqual(['movie'])

  // Add: the type is on, the series is in the library with Plan to watch, and its controls are back.
  await mine(page).getByRole('button', { name: 'Add to library' }).click()
  await question(page).getByRole('button', { name: 'Add', exact: true }).click()
  await expect(page.getByRole('status').filter({ hasText: 'added' })).toHaveText('“Severance” added to your library: Plan to watch')
  await expect(mine(page).getByRole('button', { name: /^Status Plan to watch/ })).toBeVisible()
  await expect(sidebar(page).getByRole('link', { name: 'TV Series' })).toBeVisible()
  expect(await libraryTypes(page)).toEqual(['movie', 'series'])
  const entry = await page.request.get(`/api/series/${seriesId(SEVERANCE)}?lang=en`)
  expect(((await entry.json()) as { entry: { status: string } | null }).entry).toMatchObject({ status: 'planning' })
})

test('a movie the library kept while movies are off shows its status and rating, and “Turn movies on” brings its controls back', async ({ page }) => {
  await both(page, 'libKept')
  await removeIfThere(page, movieId(INTERSTELLAR))
  await add(page, movieId(INTERSTELLAR), 'completed')
  const rated = await page.request.patch(`/api/library/${movieId(INTERSTELLAR)}`, { data: { rating: 8 }, headers: JSON_HEADERS })
  expect(rated.status(), await rated.text()).toBe(200)
  expect((await page.request.patch('/api/me', { data: { libraryTypes: ['series'] } })).status()).toBe(200)

  await page.goto(moviePath(INTERSTELLAR))
  await expect(page.getByRole('heading', { level: 1, name: 'Interstellar' })).toBeVisible()
  await expect(mine(page)).toContainText('In your library')
  await expect(mine(page)).toContainText('Watched')
  await expect(mine(page)).toContainText('Your rating 8')
  await expect(mine(page)).toContainText('Movies are turned off in your library.')
  await expect(mine(page)).not.toContainText('isn’t in your library')
  await expect(mine(page).getByRole('button', { name: 'Add to library' })).toHaveCount(0)
  await expect(mine(page).getByRole('button', { name: /^Status / })).toHaveCount(0)

  // On a phone the bar says the same, in short.
  await page.setViewportSize({ width: 390, height: 844 })
  const movieBar = page.getByRole('toolbar', { name: 'My movie' })
  await expect(movieBar).toContainText('Watched')
  await expect(movieBar.getByRole('button', { name: 'Turn movies on' })).toBeVisible()
  await expect(movieBar.getByRole('button', { name: 'Add to library' })).toHaveCount(0)
  await page.setViewportSize({ width: 1280, height: 800 })
  // The page lays out again only once the browser reports the new width; until then the button is the phone layout's, about to be replaced.
  await expect(movieBar).toHaveCount(0)

  // The button turns movies on and adds nothing: the entry as it was, now to edit.
  await mine(page).getByRole('button', { name: 'Turn movies on' }).focus()
  await page.keyboard.press('Enter')
  await expect(mine(page).getByRole('button', { name: /^Status Watched/ })).toBeFocused()
  await expect(sidebar(page).getByRole('link', { name: 'Movies' })).toBeVisible()
  expect(await libraryTypes(page)).toEqual(['movie', 'series'])
  const entry = await page.request.get(`/api/movies/${movieId(INTERSTELLAR)}?lang=en`)
  expect(((await entry.json()) as { entry: { status: string; rating: number } | null }).entry).toMatchObject({ status: 'completed', rating: 8 })
})

test('movies turned off leave the menu and Home; a movie added from its page turns them on', async ({ page }) => {
  await both(page, 'libMoviesOff')
  await removeIfThere(page, movieId(INCEPTION))
  await add(page, movieId(INTERSTELLAR), 'watching')
  await add(page, seriesId(SEVERANCE), 'watching')
  await page.goto('/settings/library')
  await box(page, 'Movies').uncheck()
  await expect(librarySettings(page).getByRole('status')).toHaveText('✓ Saved')
  await expect(sidebar(page).getByRole('link', { name: 'Movies' })).toHaveCount(0)
  await expect(page.getByRole('combobox', { name: 'Search movies, series, books and people', exact: true })).toHaveAttribute('placeholder', 'Find a movie, series, book or person…')

  await page.goto('/')
  const watching = page.getByRole('region', { name: 'Continue watching' })
  await expect(watching.getByRole('list', { name: 'TV Series' })).toContainText('Severance')
  await expect(watching.getByRole('list', { name: 'Movies' })).toHaveCount(0)
  await page.goto('/movies')
  await expect(page.getByRole('heading', { level: 1, name: 'Movies aren’t in your library' })).toBeVisible()

  // A movie's page without its controls and without a poster of one's own; the server refuses adding.
  const adding = await page.request.post('/api/library', { data: { id: movieId(INCEPTION), status: 'planning' }, headers: JSON_HEADERS })
  expect(adding.status()).toBe(422)
  await page.goto(moviePath(INCEPTION))
  await expect(page.getByRole('heading', { level: 1, name: 'Inception' })).toBeVisible()
  await expect(page.getByRole('button', { name: 'Change poster' })).toHaveCount(0)
  await expect(mine(page).getByRole('button', { name: 'Add with another status' })).toHaveCount(0)

  // "Add to library" asks first, then turns movies on and adds it.
  await mine(page).getByRole('button', { name: 'Add to library' }).click()
  await expect(question(page).getByRole('heading', { name: 'Add movies to your library?' })).toBeVisible()
  await question(page).getByRole('button', { name: 'Add', exact: true }).click()
  await expect(mine(page).getByRole('button', { name: /^Status Plan to watch/ })).toBeVisible()
  await expect(sidebar(page).getByRole('link', { name: 'Movies' })).toBeVisible()
  expect(await libraryTypes(page)).toEqual(['movie', 'series'])
  // What the library had of movies is back too.
  await sidebar(page).getByRole('link', { name: 'Movies' }).click()
  await expect(page.getByRole('main')).toContainText('Interstellar')
  await expect(page.getByRole('main')).toContainText('Inception')
})

test('the last type stays on, in the settings and on the server', async ({ page }) => {
  await both(page, 'libLastType')
  await page.goto('/settings/library')
  await expect(box(page, 'Movies')).toBeEnabled()
  await box(page, 'Movies').uncheck()
  await expect(librarySettings(page).getByRole('status')).toHaveText('✓ Saved')
  await expect(box(page, 'TV Series')).toBeChecked()
  await expect(box(page, 'TV Series')).toBeDisabled()
  await expect(box(page, 'TV Series')).toHaveAccessibleDescription('At least one type stays on.')
  // Manga can't be turned on yet.
  await expect(box(page, 'Manga Soon')).toBeDisabled()

  const none = await page.request.patch('/api/me', { data: { libraryTypes: [] } })
  expect(none.status()).toBe(422)
  expect(await none.json()).toMatchObject({ error: { code: 'validation_failed', fields: { libraryTypes: 'required' } } })
  const manga = await page.request.patch('/api/me', { data: { libraryTypes: ['manga'] } })
  expect(manga.status()).toBe(422)
  await page.reload()
  await expect(box(page, 'TV Series')).toBeChecked()
  await expect(box(page, 'Movies')).not.toBeChecked()
})

test('on a phone: Library in the list of settings, the bottom bar without the type turned off, and adding from the bar', async ({ page }) => {
  await page.setViewportSize({ width: 390, height: 844 })
  await both(page, 'libPhone')
  await removeIfThere(page, seriesId(SEVERANCE))
  await page.goto('/settings')
  const sections = page.getByRole('navigation', { name: 'Settings sections' })
  await expect(sections.getByRole('link')).toHaveText(['Profile', 'Preferences', 'Library', 'Security', 'Media servers', 'API & MCP'])
  await sections.getByRole('link', { name: 'Library' }).click()
  await expect(page).toHaveURL('/settings/library')
  await box(page, 'TV Series').uncheck()
  await expect(librarySettings(page).getByRole('status')).toHaveText('✓ Saved')

  const bar = page.getByRole('navigation', { name: 'Quick navigation' })
  await expect(bar.getByRole('link')).toHaveText(['Home', 'Movies'])
  await expect(bar.getByRole('button')).toHaveText(['Search', 'Menu'])
  await bar.getByRole('button', { name: 'Menu' }).click()
  const drawer = page.getByRole('dialog', { name: 'Menu' })
  await expect(drawer.getByRole('link', { name: 'TV Series' })).toHaveCount(0)
  await expect(drawer.getByRole('link', { name: 'Movies' })).toBeVisible()
  await page.keyboard.press('Escape')

  // A series' bar offers only to add it; adding asks, then turns series on.
  await page.goto(seriesPath(SEVERANCE))
  const seriesBar = page.getByRole('toolbar', { name: 'My series' })
  await seriesBar.getByRole('button', { name: 'Add to library' }).click()
  await question(page).getByRole('button', { name: 'Add', exact: true }).click()
  await expect(seriesBar.getByRole('button', { name: /^Status Plan to watch/ })).toBeVisible()
  await expect(bar.getByRole('link')).toHaveText(['Home', 'Movies', 'Series'])
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(true)
})

test('the question speaks the account’s language, not the browser’s', async ({ page }) => {
  await signInAs(page, 'libStepLocale')
  expect((await page.request.patch('/api/me', { data: { locale: 'ru' } })).status()).toBe(200)
  await page.goto('/')
  await expect(page.getByRole('heading', { name: 'Что будет в вашей библиотеке?' })).toBeVisible()
  await expect(page.getByText('Это можно изменить позже в Настройках → Библиотека.')).toBeVisible()
})

test('with one type Home’s texts name only it', async ({ page }) => {
  await signInAs(page, 'libTexts')
  expect((await page.request.patch('/api/me', { data: { libraryTypes: ['movie', 'series'], locale: 'en' } })).status()).toBe(200)
  for (const type of ['movie', 'series']) {
    const { items } = (await (await page.request.get(`/api/library?type=${type}`)).json()) as { items: { id: string }[] }
    for (const it of items) expect((await page.request.delete(`/api/library/${it.id}`, { headers: JSON_HEADERS })).status()).toBe(200)
  }
  expect((await page.request.patch('/api/me', { data: { libraryTypes: ['movie'] } })).status()).toBe(200)
  await page.goto('/')
  const welcome = page.getByRole('region', { name: 'Welcome to Framepage' })
  await expect(welcome).toContainText('Keep the movies you want to see and the ones you have seen in one place.')
  await expect(welcome.getByRole('heading', { level: 3 }).first()).toHaveText('Find a movie')
  await expect(page.getByRole('combobox', { name: 'Search movies, series, books and people', exact: true })).toBeVisible()

  // A movie planned, nothing watched: the note names movies only.
  await add(page, movieId(INTERSTELLAR), 'planning')
  await page.reload()
  await expect(page.getByText('Nothing in progress. Movies you are watching show up here.')).toBeVisible()

  // Series only, in Russian.
  expect((await page.request.delete(`/api/library/${movieId(INTERSTELLAR)}`, { headers: JSON_HEADERS })).status()).toBe(200)
  expect((await page.request.patch('/api/me', { data: { libraryTypes: ['series'], locale: 'ru' } })).status()).toBe(200)
  await page.goto('/')
  await expect(page.getByRole('region', { name: 'Добро пожаловать во Framepage' })).toContainText('Сериалы, которые хотите посмотреть')
  await expect(page.getByRole('combobox', { name: 'Поиск фильмов, сериалов, книг и людей', exact: true })).toBeVisible()
})

test('the sync screen offers only the libraries of the library types', async ({ page }) => {
  await both(page, 'libSync')
  const at = '2026-12-08T09:00:00.000Z'
  const library = (key: string, title: string, type: 'movie' | 'show') => ({ key, title, type, items: 10, syncedAt: at })
  const server = {
    id: 11,
    kind: 'plex',
    name: 'Example Home',
    owned: true,
    connection: { secure: true, type: 'local' },
    checkedAt: at,
    syncedAt: at,
    error: null,
    libraries: [library('1', 'Films', 'movie'), library('2', 'TV Shows', 'show')],
  }
  const accounts = [{ id: 1, kind: 'plex', name: 'owner', linkedAt: at, checkedAt: at, syncedAt: at, firstRead: null, error: null, servers: [server] }]
  await page.route('**/api/me/media', (route) => route.fulfill({ json: { accounts, syncing: false, unmatched: 0 } }))
  const row = {
    id: 1,
    version: 1,
    kind: 'library',
    status: 'completed',
    server: 'Example Home',
    eventAt: at,
    group: 'add',
    title: { id: movieId(INTERSTELLAR), type: 'movie', title: 'Interstellar', year: 2014, posterPath: '' },
    current: { status: null, rating: null },
    library: 'Films',
    removedAt: null,
    progress: null,
  }
  const screen = { asOf: at, first: false, reading: false, total: 1, titles: 1, matching: 0, groups: { add: 1, status: 0, episodes: 0, rating: 0 }, items: [row], next: null }
  await page.route('**/api/me/media/suggestions?*', (route) => route.fulfill({ json: screen }))
  const libraries = page.getByRole('combobox', { name: 'Plex library' }).getByRole('option')
  await page.goto('/media/sync')
  await expect(libraries).toHaveText(['All Plex libraries', 'Films', 'TV Shows'])

  expect((await page.request.patch('/api/me', { data: { libraryTypes: ['movie'] } })).status()).toBe(200)
  await page.reload()
  await expect(page.getByText('Interstellar').first()).toBeVisible()
  await expect(libraries).toHaveText(['All Plex libraries', 'Films'])
})
