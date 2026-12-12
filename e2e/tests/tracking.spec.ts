import { expect, test, type Page } from '@playwright/test'
import { moviePath, seriesPath, movieId, type AccountKey } from './env'
import { signInAs } from './fixtures'

// The tracked types: "What do you want to track?" before anything else for an
// account that hasn't answered it, Settings → Tracking, and a type turned off
// leaving the menu, the search and Home (its library kept). Each test signs in as
// an account of its own: the choice is per account. The first administrator's
// question is in global.setup.ts and first-run.spec.ts, sign-up's in
// registration.spec.ts.

const INTERSTELLAR = 157336
const SEVERANCE = 95396
const JSON_HEADERS = { 'Content-Type': 'application/json' }

const seriesId = (tmdbId: number) => seriesPath(tmdbId).replace('/series/', '')
const step = (page: Page) => page.getByRole('heading', { name: 'What do you want to track?' })
const box = (page: Page, name: string) => page.getByRole('checkbox', { name, exact: true })
const sidebar = (page: Page) => page.getByRole('navigation', { name: 'Main navigation' })
const tracking = (page: Page) => page.getByRole('region', { name: 'Tracking' })

async function add(page: Page, id: string, status: string) {
  const res = await page.request.post('/api/library?lang=en', { data: { id, status }, headers: JSON_HEADERS })
  expect(res.status(), await res.text()).toBe(201)
}

/** Signs in with the account's choice reset to both types (a rerun on a reused stand starts the same). */
async function both(page: Page, key: AccountKey) {
  await signInAs(page, key)
  const res = await page.request.patch('/api/me', { data: { trackedTypes: ['movie', 'series'], locale: 'en' } })
  expect(res.status(), await res.text()).toBe(200)
}

test('a new account is asked what to track first, with the keyboard, and lands where it was going', async ({ page }) => {
  await signInAs(page, 'trackStep')
  await page.goto('/series')
  await expect(step(page)).toBeVisible()
  // Nothing of the app yet.
  await expect(sidebar(page)).toHaveCount(0)
  await expect(box(page, 'Movies')).toBeChecked()
  await expect(box(page, 'TV Series')).toBeChecked()
  for (const later of ['Manga Soon', 'Books Soon']) {
    await expect(box(page, later)).toBeDisabled()
    await expect(box(page, later)).not.toBeChecked()
  }
  await expect(page.getByText('You can change this later in Settings → Tracking.')).toBeVisible()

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
  await expect(page.getByRole('heading', { level: 1, name: 'Series are turned off' })).toBeVisible()
  await expect(page).toHaveURL('/series')
  const me = (await (await page.request.get('/api/me')).json()) as { trackedTypes: string[]; trackedTypesChosen: boolean }
  expect(me).toMatchObject({ trackedTypes: ['movie'], trackedTypesChosen: true })

  // Asked once: not again after a reload.
  await page.reload()
  await expect(page.getByRole('heading', { level: 1, name: 'Series are turned off' })).toBeVisible()
  await expect(step(page)).toHaveCount(0)
})

test.describe('in Russian', () => {
  // A new account has no language of its own: the browser's is used.
  test.use({ locale: 'ru-RU' })

  test('the question fits a phone', async ({ page }) => {
    await page.setViewportSize({ width: 390, height: 844 })
    await signInAs(page, 'trackStepPhone')
    await page.goto('/')
    await expect(page.getByRole('heading', { name: 'Что вы хотите отслеживать?' })).toBeVisible()
    await expect(box(page, 'Манга Скоро')).toBeDisabled()
    await expect(page.getByText('Это можно изменить позже в Настройках → Отслеживание.')).toBeVisible()
    // Nothing sticks out sideways.
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(true)
    await page.getByRole('button', { name: 'Продолжить' }).click()
    await expect(page.getByRole('heading', { level: 1, name: 'Главная' })).toBeAttached()
  })
})

test('series turned off leave the menu, the search and Home, and come back with the library as it was', async ({ page }) => {
  await both(page, 'trackSeriesOff')
  await add(page, movieId(INTERSTELLAR), 'watching')
  await add(page, seriesId(SEVERANCE), 'watching')

  await page.goto('/')
  const watching = page.getByRole('region', { name: 'Continue watching' })
  await expect(watching.getByRole('list', { name: 'TV Series' })).toContainText('Severance')
  await expect(sidebar(page).getByRole('link', { name: 'TV Series' })).toBeVisible()

  // Settings → Tracking, from the account menu.
  await page.getByRole('button', { name: 'Account menu' }).click()
  await page.getByRole('menuitem', { name: 'Settings' }).click()
  await page.getByRole('navigation', { name: 'Settings sections' }).getByRole('link', { name: 'Tracking' }).click()
  await expect(page).toHaveURL('/settings/tracking')
  await box(page, 'TV Series').uncheck()
  await expect(tracking(page).getByRole('status')).toHaveText('✓ Saved')
  await expect(box(page, 'Movies')).toBeDisabled()

  // The menu, Home and the search have no series now.
  await expect(sidebar(page).getByRole('link', { name: 'TV Series' })).toHaveCount(0)
  await expect(sidebar(page).getByRole('link', { name: 'Movies' })).toBeVisible()
  // Manga and Books stay as they were: "Soon".
  await expect(sidebar(page).getByRole('button', { name: 'Manga Soon' })).toBeDisabled()
  await sidebar(page).getByRole('link', { name: 'Home' }).click()
  await expect(watching.getByRole('list', { name: 'Movies' })).toContainText('Interstellar')
  await expect(watching.getByRole('list', { name: 'TV Series' })).toHaveCount(0)
  const search = page.getByRole('combobox', { name: 'Search movies', exact: true })
  await expect(search).toHaveAttribute('placeholder', 'Find a movie…')
  await search.fill('severance')
  await expect(page.getByText('Nothing found.')).toBeVisible()
  await expect(page.getByRole('group', { name: 'What to search' })).toHaveCount(0)
  await search.fill('interstellar')
  await expect(page.getByRole('listbox', { name: 'Search results' }).getByRole('option').first()).toContainText('Interstellar')
  await search.press('Escape')

  // The old address says so and leads to the setting.
  await page.goto('/series')
  await expect(page.getByRole('heading', { level: 1, name: 'Series are turned off' })).toBeVisible()
  await page.getByRole('link', { name: 'Open Tracking settings' }).click()
  await expect(page).toHaveURL('/settings/tracking')

  // A series' own page still opens, without Mine: the library can't change for it.
  await page.goto(seriesPath(SEVERANCE))
  await expect(page.getByRole('heading', { level: 1, name: 'Severance' })).toBeVisible()
  await expect(page.getByText("You don't track series.")).toBeVisible()
  await expect(page.getByRole('button', { name: 'Add to library' })).toHaveCount(0)
  await expect(page.getByRole('button', { name: /^S\d+ E\d+ watched$/ })).toHaveCount(0)
  await page.goto(seriesPath(SEVERANCE) + '/seasons/1')
  await expect(page.getByRole('heading', { level: 1 })).toContainText('Season 1')
  await expect(page.getByRole('button', { name: 'Watched: S1 E1' })).toHaveCount(0)
  await expect(page.getByRole('button', { name: 'Mark season watched' })).toHaveCount(0)
  await page.getByRole('link', { name: 'Turn them on in Settings → Tracking' }).click()
  await expect(page).toHaveURL('/settings/tracking')
  // The server refuses it as well.
  const tick = await page.request.put(`/api${seriesPath(SEVERANCE)}/seasons/1/episodes/1/watched`, { headers: JSON_HEADERS })
  expect(tick.status()).toBe(422)

  // On again: everything is there.
  await box(page, 'TV Series').check()
  await expect(tracking(page).getByRole('status')).toHaveText('✓ Saved')
  await sidebar(page).getByRole('link', { name: 'TV Series' }).click()
  await expect(page).toHaveURL('/series')
  await expect(page.getByRole('main')).toContainText('Severance')
  await sidebar(page).getByRole('link', { name: 'Home' }).click()
  await expect(watching.getByRole('list', { name: 'TV Series' })).toContainText('Severance')
})

test('movies turned off leave the menu and Home; their address says so', async ({ page }) => {
  await both(page, 'trackMoviesOff')
  await add(page, movieId(INTERSTELLAR), 'watching')
  await add(page, seriesId(SEVERANCE), 'watching')
  await page.goto('/settings/tracking')
  await box(page, 'Movies').uncheck()
  await expect(tracking(page).getByRole('status')).toHaveText('✓ Saved')
  await expect(sidebar(page).getByRole('link', { name: 'Movies' })).toHaveCount(0)
  await expect(page.getByRole('combobox', { name: 'Search series', exact: true })).toHaveAttribute('placeholder', 'Find a series…')

  await page.goto('/')
  const watching = page.getByRole('region', { name: 'Continue watching' })
  await expect(watching.getByRole('list', { name: 'TV Series' })).toContainText('Severance')
  await expect(watching.getByRole('list', { name: 'Movies' })).toHaveCount(0)
  await page.goto('/movies')
  await expect(page.getByRole('heading', { level: 1, name: 'Movies are turned off' })).toBeVisible()

  // A movie's page without Mine and without a poster of one's own; adding is refused.
  await page.goto(moviePath(INTERSTELLAR))
  await expect(page.getByRole('heading', { level: 1, name: 'Interstellar' })).toBeVisible()
  await expect(page.getByText("You don't track movies.")).toBeVisible()
  await expect(page.getByRole('button', { name: 'Change poster' })).toHaveCount(0)
  await expect(page.getByRole('button', { name: 'Add to library' })).toHaveCount(0)
  const adding = await page.request.post('/api/library', { data: { id: movieId(27205), status: 'planning' }, headers: JSON_HEADERS })
  expect(adding.status()).toBe(422)
})

test('the last type stays on, in the settings and on the server', async ({ page }) => {
  await both(page, 'trackLastType')
  await page.goto('/settings/tracking')
  await expect(box(page, 'Movies')).toBeEnabled()
  await box(page, 'Movies').uncheck()
  await expect(tracking(page).getByRole('status')).toHaveText('✓ Saved')
  await expect(box(page, 'TV Series')).toBeChecked()
  await expect(box(page, 'TV Series')).toBeDisabled()
  await expect(box(page, 'TV Series')).toHaveAccessibleDescription('At least one type stays on.')
  // Manga and Books can't be turned on yet.
  await expect(box(page, 'Manga Soon')).toBeDisabled()
  await expect(box(page, 'Books Soon')).toBeDisabled()

  const none = await page.request.patch('/api/me', { data: { trackedTypes: [] } })
  expect(none.status()).toBe(422)
  expect(await none.json()).toMatchObject({ error: { code: 'validation_failed', fields: { trackedTypes: 'required' } } })
  const manga = await page.request.patch('/api/me', { data: { trackedTypes: ['manga'] } })
  expect(manga.status()).toBe(422)
  await page.reload()
  await expect(box(page, 'TV Series')).toBeChecked()
  await expect(box(page, 'Movies')).not.toBeChecked()
})

test('on a phone: Tracking in the list of settings, and the bottom bar without the type turned off', async ({ page }) => {
  await page.setViewportSize({ width: 390, height: 844 })
  await both(page, 'trackPhone')
  await page.goto('/settings')
  const sections = page.getByRole('navigation', { name: 'Settings sections' })
  await expect(sections.getByRole('link')).toHaveText(['Profile', 'Preferences', 'Tracking', 'Security', 'Media servers', 'API & MCP'])
  await sections.getByRole('link', { name: 'Tracking' }).click()
  await expect(page).toHaveURL('/settings/tracking')
  await box(page, 'TV Series').uncheck()
  await expect(tracking(page).getByRole('status')).toHaveText('✓ Saved')

  const bar = page.getByRole('navigation', { name: 'Quick navigation' })
  await expect(bar.getByRole('link')).toHaveText(['Home', 'Movies'])
  await expect(bar.getByRole('button')).toHaveText(['Search', 'Menu'])
  // A series' page has no list controls in its bar now.
  await page.goto(seriesPath(SEVERANCE))
  await expect(page.getByText("You don't track series.")).toBeVisible()
  await expect(page.getByRole('toolbar', { name: 'My series' }).getByRole('button', { name: 'Add to library' })).toHaveCount(0)
  await bar.getByRole('button', { name: 'Menu' }).click()
  const drawer = page.getByRole('dialog', { name: 'Menu' })
  await expect(drawer.getByRole('link', { name: 'TV Series' })).toHaveCount(0)
  await expect(drawer.getByRole('link', { name: 'Movies' })).toBeVisible()
  await page.keyboard.press('Escape')
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(true)
})

test('the question speaks the account’s language, not the browser’s', async ({ page }) => {
  await signInAs(page, 'trackStepLocale')
  expect((await page.request.patch('/api/me', { data: { locale: 'ru' } })).status()).toBe(200)
  await page.goto('/')
  await expect(page.getByRole('heading', { name: 'Что вы хотите отслеживать?' })).toBeVisible()
  await expect(page.getByText('Это можно изменить позже в Настройках → Отслеживание.')).toBeVisible()
})

test('with one type the texts that name both name only it', async ({ page }) => {
  await signInAs(page, 'trackTexts')
  expect((await page.request.patch('/api/me', { data: { trackedTypes: ['movie', 'series'], locale: 'en' } })).status()).toBe(200)
  for (const type of ['movie', 'series']) {
    const { items } = (await (await page.request.get(`/api/library?type=${type}`)).json()) as { items: { id: string }[] }
    for (const it of items) expect((await page.request.delete(`/api/library/${it.id}`, { headers: JSON_HEADERS })).status()).toBe(200)
  }
  expect((await page.request.patch('/api/me', { data: { trackedTypes: ['movie'] } })).status()).toBe(200)
  await page.goto('/')
  const welcome = page.getByRole('region', { name: 'Welcome to Framepage' })
  await expect(welcome).toContainText('Keep the movies you want to see and the ones you have seen in one place.')
  await expect(welcome.getByRole('heading', { level: 3 }).first()).toHaveText('Find a movie')
  await expect(page.getByRole('combobox', { name: 'Search movies', exact: true })).toBeVisible()

  // A movie planned, nothing watched: the note names movies only.
  await add(page, movieId(INTERSTELLAR), 'planning')
  await page.reload()
  await expect(page.getByText('Nothing in progress. Movies you are watching show up here.')).toBeVisible()

  // Series only, in Russian.
  expect((await page.request.delete(`/api/library/${movieId(INTERSTELLAR)}`, { headers: JSON_HEADERS })).status()).toBe(200)
  expect((await page.request.patch('/api/me', { data: { trackedTypes: ['series'], locale: 'ru' } })).status()).toBe(200)
  await page.goto('/')
  await expect(page.getByRole('region', { name: 'Добро пожаловать во Framepage' })).toContainText('Сериалы, которые хотите посмотреть')
  await expect(page.getByRole('combobox', { name: 'Поиск сериалов', exact: true })).toBeVisible()
})

test('the sync screen offers only the libraries of the tracked types', async ({ page }) => {
  await both(page, 'trackSync')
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

  expect((await page.request.patch('/api/me', { data: { trackedTypes: ['movie'] } })).status()).toBe(200)
  await page.reload()
  await expect(page.getByText('Interstellar').first()).toBeVisible()
  await expect(libraries).toHaveText(['All Plex libraries', 'Films'])
})
