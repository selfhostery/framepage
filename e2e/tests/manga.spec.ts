import { expect as baseExpect, test, type Page } from '@playwright/test'
import { signInAs } from './fixtures'
import type { AccountKey } from './env'

// Manga: the library type, the Manga tab of the search (AniList's fake), the manga page,
// My manga, Continue watching on Home, a maker's page and the administrator's catalog.
// A manga is an entry on AniList; the fake has Vagabond Tide (Rei Kanzaki, still coming
// out), Iron Lotus (a manhwa, 201 chapters, Min Seo-jun and Park Ha-eun), Last Letter (a
// one-shot), Le Rivage, Northern Ink and more (internal/anilist/anilistfake). Manga are
// off for a new account: every test turns them on for its own account. The catalog is
// shared by tests running in parallel, so no test counts what others may change.

// AniList's requests of the server wait their turn on one limiter, and every test of this
// file imports manga and makers: what waits for it gets a long time.
const expect = baseExpect.configure({ timeout: 30_000 })
test.beforeEach(() => test.setTimeout(120_000))

const JSON_HEADERS = { 'Content-Type': 'application/json' }
const TYPES = ['movie', 'series', 'manga']

interface Found {
  id: string
  title: string
}

/** Signs in as the account with manga turned on (or off), whatever an earlier run left. */
async function signIn(page: Page, key: AccountKey, types = TYPES) {
  await signInAs(page, key)
  const res = await page.request.patch('/api/me', { data: { libraryTypes: types, locale: 'en' }, headers: JSON_HEADERS })
  expect(res.status(), await res.text()).toBe(200)
}

/** The first manga AniList's fake finds for the words: its public id (a manga opens, and is imported, by it). */
async function find(page: Page, q: string): Promise<Found> {
  const res = await page.request.get(`/api/search/manga?q=${encodeURIComponent(q)}&lang=en`)
  expect(res.status(), await res.text()).toBe(200)
  const body = (await res.json()) as { manga: Found[] }
  expect(body.manga.length, `AniList's fake knows nothing of "${q}"`).toBeGreaterThan(0)
  return body.manga[0]!
}

/** Puts a manga in the library (status as the code: planning, watching, paused, completed, dropped), with a rating when given. */
async function add(page: Page, id: string, status: string, rating?: number) {
  const res = await page.request.post('/api/library?lang=en', { data: { id, status }, headers: JSON_HEADERS })
  // 200: already there, from an earlier run on a stand still up.
  expect([200, 201], await res.text()).toContain(res.status())
  if (res.status() === 200 || rating !== undefined) {
    const patch = await page.request.patch(`/api/library/${id}`, { data: rating === undefined ? { status } : { status, rating }, headers: JSON_HEADERS })
    expect(patch.status(), await patch.text()).toBe(200)
  }
}

/** Takes the manga out of the library, if it is there (a rerun on a reused stand starts the same). */
async function remove(page: Page, id: string) {
  const res = await page.request.delete(`/api/library/${id}`, { headers: JSON_HEADERS })
  expect([200, 404], await res.text()).toContain(res.status())
}

const mine = (page: Page) => page.getByRole('region', { name: 'Mine' })
const search = (page: Page) => page.getByRole('combobox', { name: 'Search movies, series, books, manga and people', exact: true })
const typeTabs = (page: Page) => page.getByRole('group', { name: 'What to search' })
const statusFilter = (page: Page) => page.getByRole('group', { name: 'Filter by status' })
const categoryFilter = (page: Page) => page.getByRole('group', { name: /^(Filter by category|Фильтр по категории)$/ })
const cards = (page: Page) => page.getByRole('list', { name: 'My manga' }).getByRole('listitem')
const sidebar = (page: Page) => page.getByRole('navigation', { name: 'Main navigation' })

test('Manga is turned on in Settings → Library, stays on after saving and reloading, and gets its menu item', async ({ page }) => {
  await signIn(page, 'mangaSettings', ['movie', 'series'])
  await page.setViewportSize({ width: 1280, height: 800 })
  await page.goto('/settings/library')
  const library = page.getByRole('region', { name: 'Library' })
  const manga = page.getByRole('checkbox', { name: 'Manga', exact: true })
  await expect(manga).toBeEnabled()
  await expect(manga).not.toBeChecked()
  await expect(page.getByText('Soon', { exact: true })).toHaveCount(0)
  await expect(sidebar(page).getByRole('link', { name: 'Manga' })).toHaveCount(0)

  await manga.check()
  await expect(library.getByRole('status')).toHaveText('✓ Saved')
  await expect(sidebar(page).getByRole('link', { name: 'Manga', exact: true })).toHaveAttribute('href', '/manga')
  // The server has it, so the page keeps it after a reload; movies and series are still on.
  expect(((await (await page.request.get('/api/me')).json()) as { libraryTypes: string[] }).libraryTypes).toEqual(TYPES)
  await page.reload()
  await expect(page.getByRole('checkbox', { name: 'Manga', exact: true })).toBeChecked()
  await expect(page.getByRole('checkbox', { name: 'Movies', exact: true })).toBeChecked()

  await sidebar(page).getByRole('link', { name: 'Manga', exact: true }).click()
  await expect(page).toHaveURL(/\/manga$/)
  await expect(page.getByRole('heading', { level: 1, name: 'My manga' })).toBeVisible()
  await expect(sidebar(page).getByRole('link', { name: 'Manga', exact: true })).toHaveAttribute('aria-current', 'page')
  // The search names manga: in My manga manga alone, elsewhere every type; its name lists manga everywhere.
  const field = page.getByRole('combobox', { name: 'Search movies, series, books, manga and people', exact: true })
  await expect(field).toHaveAttribute('placeholder', 'Find a manga or a mangaka…')
  await page.goto('/')
  await expect(field).toHaveAttribute('placeholder', 'Find a movie, series, book, manga or person…')
  // An empty library's Welcome names manga and their statuses too.
  const welcome = page.getByRole('region', { name: 'Welcome to Framepage' })
  await expect(welcome).toContainText('Find a movie, a series or a manga')
  await expect(welcome).toContainText('for a manga, Want to read, Reading or Read')

  // Turned off again, the menu item goes, and the search no longer names manga.
  await page.goto('/settings/library')
  await page.getByRole('checkbox', { name: 'Manga', exact: true }).uncheck()
  await expect(library.getByRole('status')).toHaveText('✓ Saved')
  await expect(sidebar(page).getByRole('link', { name: 'Manga' })).toHaveCount(0)
  await expect(page.getByRole('combobox', { name: 'Search movies, series, books and people', exact: true })).toHaveAttribute('placeholder', 'Find a movie, series, book or person…')
})

test('with manga turned off /manga says so and turns them on', async ({ page }) => {
  await signIn(page, 'mangaTypeOff', ['movie', 'series'])
  await page.goto('/manga')
  await expect(page.getByRole('heading', { level: 1, name: 'Manga aren’t in your library' })).toBeVisible()
  await page.getByRole('button', { name: 'Add manga to my library' }).click()
  await expect(page.getByRole('heading', { level: 1, name: 'My manga' })).toBeVisible()
  await expect(page.getByRole('heading', { level: 2, name: 'No manga yet' })).toBeVisible()
})

test('All and Manga ask AniList once per phrase, after a pause; a manga opens its page', async ({ page }) => {
  await signIn(page, 'mangaSearch')
  const vagabond = await find(page, 'vagabond')
  await remove(page, vagabond.id)
  const asked: string[] = []
  await page.route('**/api/search/manga?*', (route) => {
    asked.push(new URL(route.request().url()).searchParams.get('q') ?? '')
    return route.continue()
  })
  await page.setViewportSize({ width: 1280, height: 800 })
  await page.goto('/')

  // All: typing letter by letter asks AniList for the whole phrase only.
  await search(page).pressSequentially('vagabond', { delay: 40 })
  await expect(typeTabs(page).getByRole('button')).toHaveText(['All', 'Movies', 'Series', 'Books', 'Manga', 'People'])
  const row = page.getByRole('option', { name: /Vagabond Tide/ })
  await expect(row).toBeVisible()
  await expect.poll(() => asked).toEqual(['vagabond'])

  // Manga: the same answer, so no second request.
  await typeTabs(page).getByRole('button', { name: 'Manga' }).click()
  await expect(typeTabs(page).getByRole('button', { name: 'Manga' })).toHaveAttribute('aria-pressed', 'true')
  await expect(row).toBeVisible()
  await expect(row).toContainText('Rei Kanzaki')
  await expect(row).toContainText('1999')
  await expect(row).toContainText('Manga')
  expect(asked).toEqual(['vagabond'])

  // "+ Add" puts it in the library as Want to read.
  await row.getByRole('button', { name: '+ Add' }).click()
  await expect(row.getByText('Want to read')).toBeVisible()
  await expect(page.getByRole('status').filter({ hasText: 'added to your library: Want to read' })).toBeVisible()

  // The title opens the manga page.
  await row.getByRole('link').click()
  await expect(page).toHaveURL(new RegExp(`/manga/${vagabond.id}$`))
  await expect(page.getByRole('heading', { level: 1, name: 'Vagabond Tide' })).toBeVisible()

  // A maker is found as a person, a mangaka.
  await search(page).fill('kanzaki')
  await typeTabs(page).getByRole('button', { name: 'People' }).click()
  const maker = page.getByRole('option', { name: /Rei Kanzaki/ })
  await expect(maker).toBeVisible()
  await expect(maker).toContainText('Mangaka')
  await expect(maker).not.toContainText('Writing')
})

test('the manga page: makers with their jobs, years, facts, tags, description, links; add with a status, change it and the rating, remove with Undo', async ({ page }) => {
  await signIn(page, 'mangaPage')
  const vagabond = await find(page, 'vagabond')
  await remove(page, vagabond.id)
  await page.setViewportSize({ width: 1280, height: 800 })
  await page.goto(`/manga/${vagabond.id}`)

  await expect(page.getByRole('heading', { level: 1, name: 'Vagabond Tide' })).toBeVisible()
  const hero = page.getByRole('region').filter({ has: page.getByRole('heading', { level: 1 }) }).first()
  await expect(hero.getByRole('link', { name: 'Rei Kanzaki' })).toHaveAttribute('href', /^\/people\/[0-9a-z]{10}$/)
  await expect(hero).toContainText('(Story & Art)')
  // The original title, and the romaji as a third line; still coming out.
  await expect(hero).toContainText('流れの潮')
  await expect(hero).toContainText('Nagare no Shio')
  await expect(hero).toContainText('1999–')
  await expect(hero).not.toContainText('1999–20')
  await expect(hero).toContainText('Releasing')
  await expect(hero).toContainText('Manga')
  // Genres, then tags; a spoiler tag is never shown.
  await expect(hero).toContainText('Action')
  await expect(hero).toContainText('Swordplay')
  await expect(hero).toContainText('Seinen')
  await expect(hero).not.toContainText('Tragedy')
  await expect(page.getByRole('heading', { level: 2, name: 'About' })).toBeVisible()
  await expect(page.getByText('A wandering swordsman follows the tide.')).toBeVisible()
  await expect(page.getByText('A story of the sea.')).toBeVisible()
  const al = page.getByRole('link', { name: 'Open on AniList' })
  await expect(al).toHaveAttribute('href', /anilist\.co\/manga\/910001$/)
  await expect(al).toHaveAttribute('target', '_blank')

  // Not in the library: the manga's statuses are offered, named for reading.
  await expect(mine(page)).toContainText('This manga isn’t in your library.')
  await mine(page).getByRole('button', { name: 'Add with another status' }).click()
  await expect(page.getByRole('menuitem')).toHaveText(['Want to readdefault', 'Reading', 'Paused', 'Read', 'Dropped'])
  await page.getByRole('menuitem', { name: 'Reading' }).click()
  await expect(mine(page).getByRole('button', { name: /^Status Reading/ })).toBeVisible()
  await expect(page.getByRole('status').filter({ hasText: 'added to your library: Reading' })).toBeVisible()

  // Rating: half stars, by keyboard (End is the top).
  const rating = mine(page).getByRole('slider')
  await rating.focus()
  await page.keyboard.press('End')
  await expect.poll(async () => ((await (await page.request.get(`/api/manga/${vagabond.id}?lang=en`)).json()) as { entry: { rating: number } }).entry.rating).toBe(10)
  await page.keyboard.press('ArrowLeft')
  await expect.poll(async () => ((await (await page.request.get(`/api/manga/${vagabond.id}?lang=en`)).json()) as { entry: { rating: number } }).entry.rating).toBe(9.5)

  // Status: the list names them for reading, with hints.
  await mine(page).getByRole('button', { name: /^Status / }).click()
  const list = mine(page).getByRole('listbox', { name: 'Status' })
  await expect(list.getByRole('option')).toHaveText([/^Want to read/, /^Reading/, /^Paused/, /^Read/, /^Dropped/])
  await list.getByRole('option', { name: /^Read\b/ }).click()
  await expect(mine(page).getByRole('button', { name: /^Status Read\b/ })).toBeVisible()

  // Back to Want to read: the rating it had is removed after a question.
  await mine(page).getByRole('button', { name: /^Status / }).click()
  await mine(page).getByRole('option', { name: /^Want to read/ }).click()
  const question = page.getByRole('dialog', { name: 'Remove your rating?' })
  await expect(question).toContainText('“Vagabond Tide” will move to Want to read, and your rating of 9.5 will be removed.')
  await question.getByRole('button', { name: 'Remove rating' }).click()
  await expect(mine(page).getByRole('button', { name: /^Status Want to read/ })).toBeVisible()
  await expect(mine(page).getByRole('slider')).toHaveCount(0)
  await expect(mine(page)).toContainText('You can rate it once you’ve read it.')

  // Remove, then Undo brings it back as it was.
  await mine(page).getByRole('button', { name: 'Remove from library' }).click()
  await expect(mine(page)).toContainText('This manga isn’t in your library.')
  await page.getByRole('status').filter({ hasText: '“Vagabond Tide” removed from your library' }).getByRole('button', { name: 'Undo' }).click()
  await expect(mine(page).getByRole('button', { name: /^Status Want to read/ })).toBeVisible()
})

test('a finished manga has its years, counts and makers; a one-shot says so', async ({ page }) => {
  await signInAs(page, 'searcher')
  await page.setViewportSize({ width: 1280, height: 800 })
  const iron = await find(page, 'iron lotus')
  await page.goto(`/manga/${iron.id}`)
  const hero = page.getByRole('region').filter({ has: page.getByRole('heading', { level: 1 }) }).first()
  await expect(page.getByRole('heading', { level: 1, name: 'Iron Lotus' })).toBeVisible()
  await expect(hero.getByRole('link', { name: 'Min Seo-jun' })).toBeVisible()
  await expect(hero.getByRole('link', { name: 'Park Ha-eun' })).toBeVisible()
  await expect(hero).toContainText('Min Seo-jun (Story)')
  await expect(hero).toContainText('Park Ha-eun (Art)')
  // An assistant is not a maker.
  await expect(hero).not.toContainText('Kim Assistant')
  await expect(hero).toContainText('2018–2023')
  await expect(hero).toContainText('201 chapters · 14 volumes')
  await expect(hero).toContainText('Finished')
  await expect(hero).toContainText('Manhwa')
  // The manga is not in the library of this account, and manga are off there: Mine offers to add them.
  await expect(mine(page)).toContainText('This manga isn’t in your library.')
  await expect(mine(page).getByRole('button', { name: 'Add to library', exact: true })).toBeVisible()

  const last = await find(page, 'last letter')
  await page.goto(`/manga/${last.id}`)
  await expect(page.getByRole('heading', { level: 1, name: 'Last Letter' })).toBeVisible()
  await expect(hero).toContainText('One-shot')
  await expect(hero).toContainText('2021')
  await expect(hero).not.toContainText('2021–')
  await expect(hero).toContainText('1 chapter')
})

test('a manga that does not exist, and a bad address', async ({ page }) => {
  await signInAs(page, 'searcher')
  await page.goto('/manga/not-an-id')
  await expect(page.getByText('There is no such manga.')).toBeVisible()
  // Well-formed, but no such manga on AniList (a book's id is not a manga's).
  await page.route('**/api/manga/*', (route) => route.fulfill({ status: 404, json: { error: { code: 'manga_not_found', message: 'no such manga' } } }))
  await page.goto('/manga/0vbhpjwbbk')
  await expect(page.getByText('There is no such manga.')).toBeVisible()
  await page.unrouteAll({ behavior: 'wait' })
  // AniList in trouble: its own message, with Retry.
  await page.route('**/api/manga/*', (route) => route.fulfill({ status: 502, json: { error: { code: 'anilist_unavailable', message: 'down' } } }))
  await page.goto('/manga/0vbhpjwbbk')
  await expect(page.getByText('The manga can’t be loaded right now.')).toBeVisible()
  await expect(page.getByRole('button', { name: 'Retry' })).toBeVisible()
  await page.unrouteAll({ behavior: 'wait' })
  // AniList asking to slow down has words of its own.
  await page.route('**/api/manga/*', (route) => route.fulfill({ status: 429, json: { error: { code: 'anilist_rate_limited', message: 'slow down' } } }))
  await page.goto('/manga/0vbhpjwbbk')
  await expect(page.getByText('AniList asks us to wait a little. Try again in a minute.')).toBeVisible()
  await page.unrouteAll({ behavior: 'wait' })
})

test('My manga: the counts, the category and status filters, and the sorting; makers under the title', async ({ page }) => {
  await signIn(page, 'mangaList')
  const vagabond = await find(page, 'vagabond')
  const iron = await find(page, 'iron lotus')
  const last = await find(page, 'last letter')
  await add(page, vagabond.id, 'watching', 8)
  await add(page, iron.id, 'completed', 9.5)
  await add(page, last.id, 'planning')
  await page.goto('/manga')

  await expect(page.getByRole('heading', { level: 1, name: 'My manga' })).toBeVisible()
  await expect(cards(page)).toHaveCount(3)
  await expect(cards(page).filter({ hasText: 'Iron Lotus' })).toContainText('Min Seo-jun, Park Ha-eun')
  await expect(cards(page).filter({ hasText: 'Last Letter' })).toContainText('Rei Kanzaki')
  await expect(statusFilter(page).getByRole('button')).toHaveText(['All3', 'Want to read1', 'Reading1', 'Paused0', 'Read1', 'Dropped0'])
  await expect(categoryFilter(page).getByRole('button')).toHaveText(['All3', 'Manga2', 'Manhwa1', 'Manhua0', 'Manfra0', 'OEL manga0'])

  await categoryFilter(page).getByRole('button', { name: /^Manhwa/ }).click()
  await expect(page).toHaveURL(/\/manga\?category=manhwa$/)
  await expect(cards(page)).toHaveText([/^Iron Lotus/])
  await expect(cards(page).first()).toContainText('Read')
  await expect(cards(page).first()).toContainText('9.5')
  await expect(statusFilter(page).getByRole('button')).toHaveText(['All1', 'Want to read0', 'Reading0', 'Paused0', 'Read1', 'Dropped0'])
  await categoryFilter(page).getByRole('button', { name: /^All/ }).click()

  await statusFilter(page).getByRole('button', { name: /^Reading/ }).click()
  await expect(page).toHaveURL(/\/manga\?status=watching$/)
  await expect(cards(page)).toHaveText([/^Vagabond Tide/])
  await page.reload()
  await expect(cards(page)).toHaveText([/^Vagabond Tide/])
  await statusFilter(page).getByRole('button', { name: /^All/ }).click()

  // Sorting: by my rating the rated ones come first, the best first; by year the newest first.
  await page.getByLabel('Sort').selectOption({ label: 'By my rating' })
  await expect(page).toHaveURL(/sort=rating$/)
  await expect(cards(page)).toHaveText([/^Iron Lotus/, /^Vagabond Tide/, /^Last Letter/])
  await page.getByLabel('Sort').selectOption({ label: 'By year' })
  await expect(page).toHaveURL(/sort=year$/)
  await expect(cards(page)).toHaveText([/^Last Letter/, /^Iron Lotus/, /^Vagabond Tide/])
  await page.getByLabel('Sort').selectOption({ label: 'By title' })
  await expect(cards(page)).toHaveCount(3)

  // A card opens the manga.
  await cards(page).filter({ hasText: 'Iron Lotus' }).getByRole('link').click()
  await expect(page).toHaveURL(new RegExp(`/manga/${iron.id}$`))
})

test('Continue watching has the manga being read, with the status in words', async ({ page }) => {
  await signIn(page, 'mangaHome')
  const vagabond = await find(page, 'vagabond')
  const iron = await find(page, 'iron lotus')
  const last = await find(page, 'last letter')
  await add(page, vagabond.id, 'watching')
  await add(page, iron.id, 'completed')
  await add(page, last.id, 'planning')
  await page.goto('/')
  const watching = page.getByRole('region', { name: 'Continue watching' })
  const manga = watching.getByRole('list', { name: 'Manga' }).getByRole('listitem')
  await expect(manga).toHaveCount(1)
  await expect(manga.first()).toContainText('Vagabond Tide')
  await expect(manga.first()).toContainText('Rei Kanzaki')
  await expect(manga.first()).toContainText('Reading')
  await manga.first().getByRole('link').click()
  await expect(page).toHaveURL(new RegExp(`/manga/${vagabond.id}$`))
  // Nothing being read: the block goes, and the note offers My manga.
  await page.request.patch(`/api/library/${vagabond.id}`, { data: { status: 'completed' }, headers: JSON_HEADERS })
  await page.goto('/')
  await expect(watching).toContainText('Nothing in progress.')
  await watching.getByRole('link', { name: 'My manga' }).click()
  await expect(page).toHaveURL(/\/manga$/)
})

test('a maker’s page: the manga with the roles, the AniList link, no TMDB link, no empty filmography', async ({ page }) => {
  await signIn(page, 'mangaPerson')
  const vagabond = await find(page, 'vagabond')
  await add(page, vagabond.id, 'completed')
  const manga = (await (await page.request.get(`/api/manga/${vagabond.id}?lang=en`)).json()) as { creators: { person: { id: string } }[] }
  await page.goto(`/people/${manga.creators[0]!.person.id}`)

  await expect(page.getByRole('heading', { level: 1, name: 'Rei Kanzaki' })).toBeVisible()
  // A maker known only from manga is a mangaka, not a screenwriter.
  await expect(page.getByText('Mangaka', { exact: true })).toBeVisible()
  await expect(page.getByText('Writing', { exact: true })).toHaveCount(0)
  await expect(page.getByText('November 3, 1960')).toBeVisible()
  const list = page.getByRole('region', { name: 'Manga' })
  await expect(list.getByRole('heading', { level: 2 })).toContainText('Manga')
  await expect(list.getByRole('link', { name: /Last Letter/ })).toHaveAttribute('href', /^\/manga\/[0-9a-z]{10}$/)
  const mineRow = list.getByRole('link', { name: /Vagabond Tide/ })
  await expect(mineRow).toContainText('1999')
  await expect(mineRow).toContainText('Story & Art')
  await expect(mineRow).toContainText('Read')
  await expect(page.getByRole('link', { name: /^AniList/ })).toHaveAttribute('href', /anilist\.co\/staff\/920001$/)
  // TMDB doesn't know her: no link, and no empty filmography.
  await expect(page.getByRole('link', { name: /^TMDB/ })).toHaveCount(0)
  await expect(page.getByText('No movies listed for this person.')).toHaveCount(0)
  await expect(page.getByRole('region', { name: 'Actor' })).toHaveCount(0)
  // The library counts manga on a line of their own.
  await expect(page.getByText('1 manga · 1 read')).toBeVisible()
  await expect(page.getByText(/movies? (and|or) series/)).toHaveCount(0)
  // A manga of the list opens its page.
  await mineRow.click()
  await expect(page).toHaveURL(new RegExp(`/manga/${vagabond.id}$`))
  await expect(page.getByRole('heading', { level: 1, name: 'Vagabond Tide' })).toBeVisible()
})

test.describe('the administrator’s catalog', () => {
  test('the Manga tab lists the catalog’s manga with a category filter; refresh works', async ({ page }) => {
    await page.setViewportSize({ width: 1280, height: 800 })
    // Iron Lotus: opening it puts it in the catalog.
    const iron = await find(page, 'iron lotus')
    expect((await page.request.get(`/api/manga/${iron.id}?lang=en`)).status()).toBe(200)
    await page.goto('/catalog/manga')

    await expect(page.getByRole('heading', { level: 1, name: 'Catalog · Manga' })).toBeVisible()
    // The manga's own explanation (no key needed), and the refresh panel is the whole catalog's.
    const how = page.getByRole('region', { name: 'How the catalog fills up' })
    await expect(how).toContainText('one catalog of manga')
    await expect(how).toContainText('Makers come with the manga.')
    await expect(how).not.toContainText('TMDB key')
    await expect(page.getByRole('region', { name: 'Catalog refresh' })).toBeVisible()
    await expect(sidebar(page).getByRole('link', { name: /^Manga \d+$/ })).toHaveAttribute('aria-current', 'page')
    await page.getByRole('searchbox', { name: 'Search the catalog' }).fill('iron lotus')
    const rows = page.getByRole('list', { name: 'Catalog' }).getByRole('listitem')
    await expect(rows).toHaveCount(1)
    await expect(rows.first().getByRole('link', { name: 'Iron Lotus' })).toHaveAttribute('href', `/manga/${iron.id}`)
    await expect(rows.first()).toContainText('2018')
    await expect(rows.first()).toContainText('Manhwa')
    await expect(rows.first()).toContainText(/Next: /)
    await expect(page.getByText(/^Manga: \d+$/)).toBeVisible()

    // The category filter of manga.
    await expect(categoryFilter(page).getByRole('button')).toHaveText(['All', 'Manga', 'Manhwa', 'Manhua', 'Manfra', 'OEL manga'])
    await categoryFilter(page).getByRole('button', { name: 'Manga', exact: true }).click()
    await expect(rows).toHaveCount(0)
    await categoryFilter(page).getByRole('button', { name: 'Manhwa', exact: true }).click()
    await expect(rows).toHaveCount(1)

    // Refresh now: from AniList, the row stays.
    const refresh = rows.first().getByRole('button', { name: 'Refresh from AniList now' })
    await refresh.click()
    await expect(refresh).toBeEnabled()
    await expect(rows.first()).toContainText('Updated ')
    await expect(rows.first()).not.toContainText('⚠')

    // The administrator edits the categories on the manga's page, like a movie's. Northern Ink: no other test lists it,
    // so a list open in another test never holds the change.
    const northern = await find(page, 'northern ink')
    await page.goto(`/manga/${northern.id}`)
    await page.getByRole('button', { name: 'Edit categories' }).click()
    const dialog = page.getByRole('dialog', { name: 'Categories' })
    await expect(dialog.getByRole('checkbox')).toHaveCount(5)
    await expect(dialog.getByRole('checkbox', { name: /^OEL manga/ })).toBeChecked()
    await dialog.getByRole('checkbox', { name: /^Manhua/ }).check()
    await dialog.getByRole('button', { name: 'Save' }).click()
    await expect(page.getByText('Categories set by hand')).toBeVisible()
    await expect(page.getByRole('list', { name: 'Category' })).toContainText('Manhua')
    // Back to automatic, so the manga is as other tests expect it.
    await page.getByRole('button', { name: 'Edit categories' }).click()
    await page.getByRole('dialog', { name: 'Categories' }).getByRole('button', { name: 'Back to automatic' }).click()
    await expect(page.getByText('Categories set by hand')).toHaveCount(0)
    await expect(page.getByRole('list', { name: 'Category' })).not.toContainText('Manhua')
  })

  test('the People tab shows how many manga a person made', async ({ page }) => {
    const iron = await find(page, 'iron lotus')
    expect((await page.request.get(`/api/manga/${iron.id}?lang=en`)).status()).toBe(200)
    await page.goto('/catalog/people')
    await page.getByRole('searchbox', { name: 'Search people' }).fill('Park Ha-eun')
    const row = page.getByRole('list', { name: 'People' }).getByRole('listitem').filter({ hasText: 'Park Ha-eun' })
    await expect(row).toHaveCount(1)
    await expect(row).toContainText(/\d+ manga in the catalog/)
    await expect(row).toContainText('0 movies in the catalog')
    await expect(row).toContainText('Mangaka')
    await expect(row).not.toContainText('Writing')
  })

  test('a regular user has no catalog', async ({ page }) => {
    await signInAs(page, 'searcher')
    await page.goto('/catalog/manga')
    await expect(page).toHaveURL(/\/$/)
  })
})

test.describe('in Russian', () => {
  test.use({ locale: 'ru-RU' })

  test('the statuses of a manga are named for reading; the makers’ jobs and the facts are in words', async ({ page }) => {
    await signInAs(page, 'mangaRussian')
    const res = await page.request.patch('/api/me', { data: { libraryTypes: TYPES }, headers: JSON_HEADERS })
    expect(res.status()).toBe(200)
    const iron = await find(page, 'iron lotus')
    await add(page, iron.id, 'watching')
    await page.goto('/manga')
    await expect(page.getByRole('heading', { level: 1, name: 'Моя манга' })).toBeVisible()
    // The search names manga: its name everywhere, the hint alone in My manga and every type elsewhere.
    const field = page.getByRole('combobox', { name: 'Поиск фильмов, сериалов, книг, манги и людей', exact: true })
    await expect(field).toHaveAttribute('placeholder', 'Найти мангу или мангаку…')
    await page.goto('/')
    await expect(field).toHaveAttribute('placeholder', 'Найти фильм, сериал, книгу, мангу или человека…')
    await page.goto('/manga')
    await expect(page.getByRole('group', { name: 'Фильтр по статусу' }).getByRole('button')).toHaveText(['Все1', 'Хочу прочитать0', 'Читаю1', 'Отложено0', 'Прочитано0', 'Брошено0'])
    await expect(categoryFilter(page).getByRole('button')).toHaveText(['Все1', 'Манга0', 'Манхва1', 'Маньхуа0', 'Манфра0', 'OEL-манга0'])
    await page.goto(`/manga/${iron.id}`)
    await expect(page.getByRole('region', { name: 'Моё' }).getByRole('button', { name: /^Статус Читаю/ })).toBeVisible()
    const hero = page.getByRole('region').filter({ has: page.getByRole('heading', { level: 1 }) }).first()
    await expect(hero).toContainText('Min Seo-jun (Сюжет)')
    await expect(hero).toContainText('Park Ha-eun (Рисунок)')
    await expect(hero).toContainText('201 глава · 14 томов')
    await expect(hero).toContainText('Завершена')
    // The maker's department reads «Мангака», not «Сценарий».
    await page.getByRole('link', { name: 'Min Seo-jun' }).first().click()
    await expect(page.getByRole('heading', { level: 1, name: 'Min Seo-jun' })).toBeVisible()
    await expect(page.getByText('Мангака', { exact: true })).toBeVisible()
    await expect(page.getByText('Сценарий', { exact: true })).toHaveCount(0)
  })
})

test('on a phone: Manga in the bottom bar, search with the Manga tab, the manga page and My manga', async ({ page }) => {
  await page.setViewportSize({ width: 390, height: 844 })
  await signIn(page, 'mangaPhone')
  const vagabond = await find(page, 'vagabond')
  await add(page, vagabond.id, 'watching')
  await page.goto('/')
  const bar = page.getByRole('navigation', { name: 'Quick navigation' })
  await expect(bar.getByRole('link')).toHaveText(['Home', 'Movies', 'Series', 'Manga'])
  await bar.getByRole('link', { name: 'Manga' }).click()
  await expect(page).toHaveURL(/\/manga$/)
  await expect(bar.getByRole('link', { name: 'Manga' })).toHaveAttribute('aria-current', 'page')
  await expect(cards(page)).toHaveCount(1)
  await cards(page).first().getByRole('link').click()
  await expect(page.getByRole('heading', { level: 1, name: 'Vagabond Tide' })).toBeVisible()
  await expect(mine(page).getByRole('button', { name: /^Status Reading/ })).toBeVisible()
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(true)

  // The action bar, as a movie's: the status, and Rate in a bottom sheet.
  const actions = page.getByRole('toolbar', { name: 'My manga' })
  await expect(actions.getByRole('button', { name: /^Status / })).toContainText('Reading')
  await actions.getByRole('button', { name: 'Rate' }).click()
  const sheet = page.getByRole('dialog', { name: 'My rating' })
  await sheet.getByTitle('8 out of 10', { exact: true }).click()
  await expect(sheet.getByRole('slider', { name: 'My rating' })).toHaveAttribute('aria-valuenow', '8')
  await sheet.getByRole('button', { name: 'Close' }).click()
  await expect(actions.getByRole('button', { name: 'Rate' })).toContainText('8')
  await expect(mine(page).getByRole('slider', { name: 'My rating' })).toHaveAttribute('aria-valuenow', '8')
  // A manga not in my library has "Add to library" in the bar.
  const last = await find(page, 'last letter')
  await remove(page, last.id)
  await page.goto(`/manga/${last.id}`)
  await expect(page.getByRole('heading', { level: 1, name: 'Last Letter' })).toBeVisible()
  await page.getByRole('toolbar', { name: 'My manga' }).getByRole('button', { name: 'Add to library', exact: true }).click()
  await expect(page.getByRole('toolbar', { name: 'My manga' }).getByRole('button', { name: /^Status / })).toContainText('Want to read')

  await search(page).fill('vagabond')
  await typeTabs(page).getByRole('button', { name: 'Manga' }).click()
  await expect(page.getByRole('option', { name: /Vagabond Tide/ })).toBeVisible()
})
