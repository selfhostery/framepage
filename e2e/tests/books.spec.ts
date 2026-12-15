import { expect as baseExpect, test, type Page } from '@playwright/test'
import { signInAs } from './fixtures'
import type { AccountKey } from './env'

// Books: the library type, the Books tab of the search (Open Library's fake), the book
// page, My books, Continue watching on Home, an author's page and the administrator's
// catalog. A book is a work on Open Library; the fake has The Shining (Stephen King),
// Stories of Your Life and Others (Ted Chiang), Sapiens, Sword Art Online 1 (a light
// novel), Good Omens (two authors) and more (internal/openlibrary/openlibraryfake).
// Books are off for a new account: every test turns them on for its own account. Tests
// start as the shared administrator only in the catalog's tests.

// Open Library's requests of the server wait their turn on one limiter (a request a second after a burst of
// three), and every test of this file imports books and authors: what waits for it gets a long time.
const expect = baseExpect.configure({ timeout: 30_000 })
test.beforeEach(() => test.setTimeout(120_000))

const JSON_HEADERS = { 'Content-Type': 'application/json' }
const TYPES = ['movie', 'series', 'book']

interface Found {
  id: string
  title: string
}

/** Signs in as the account with books turned on (or off), whatever an earlier run left. */
async function signIn(page: Page, key: AccountKey, types = TYPES) {
  await signInAs(page, key)
  const res = await page.request.patch('/api/me', { data: { libraryTypes: types, locale: 'en' }, headers: JSON_HEADERS })
  expect(res.status(), await res.text()).toBe(200)
}

/** The first book Open Library's fake finds for the words: its public id (a book opens, and is imported, by it). */
async function find(page: Page, q: string): Promise<Found> {
  const res = await page.request.get(`/api/search/books?q=${encodeURIComponent(q)}&lang=en`)
  expect(res.status(), await res.text()).toBe(200)
  const body = (await res.json()) as { books: Found[] }
  expect(body.books.length, `Open Library's fake knows nothing of "${q}"`).toBeGreaterThan(0)
  return body.books[0]!
}

/** Puts a book in the library (status as the code: planning, watching, paused, completed, dropped), with a rating when given. */
async function add(page: Page, id: string, status: string, rating?: number) {
  const res = await page.request.post('/api/library?lang=en', { data: { id, status }, headers: JSON_HEADERS })
  // 200: already there, from an earlier run on a stand still up.
  expect([200, 201], await res.text()).toContain(res.status())
  if (res.status() === 200 || rating !== undefined) {
    const patch = await page.request.patch(`/api/library/${id}`, { data: rating === undefined ? { status } : { status, rating }, headers: JSON_HEADERS })
    expect(patch.status(), await patch.text()).toBe(200)
  }
}

/** Takes the book out of the library, if it is there (a rerun on a reused stand starts the same). */
async function remove(page: Page, id: string) {
  const res = await page.request.delete(`/api/library/${id}`, { headers: JSON_HEADERS })
  expect([200, 404], await res.text()).toContain(res.status())
}

const mine = (page: Page) => page.getByRole('region', { name: 'Mine' })
const search = (page: Page) => page.getByRole('combobox', { name: 'Search movies, series, books and people', exact: true })
const typeTabs = (page: Page) => page.getByRole('group', { name: 'What to search' })
const statusFilter = (page: Page) => page.getByRole('group', { name: 'Filter by status' })
const categoryFilter = (page: Page) => page.getByRole('group', { name: /^(Filter by category|Фильтр по категории)$/ })
const cards = (page: Page) => page.getByRole('list', { name: 'My books' }).getByRole('listitem')
const sidebar = (page: Page) => page.getByRole('navigation', { name: 'Main navigation' })

test('Books is turned on in Settings → Library, stays on after saving and reloading, and gets its menu item', async ({ page }) => {
  await signIn(page, 'bookSettings', ['movie', 'series'])
  await page.setViewportSize({ width: 1280, height: 800 })
  await page.goto('/settings/library')
  const library = page.getByRole('region', { name: 'Library' })
  const books = page.getByRole('checkbox', { name: 'Books', exact: true })
  await expect(books).toBeEnabled()
  await expect(books).not.toBeChecked()
  // Manga is the one type that is still "Soon".
  await expect(page.getByRole('checkbox', { name: 'Manga Soon', exact: true })).toBeDisabled()
  await expect(sidebar(page).getByRole('link', { name: 'Books' })).toHaveCount(0)

  await books.check()
  await expect(library.getByRole('status')).toHaveText('✓ Saved')
  await expect(sidebar(page).getByRole('link', { name: 'Books', exact: true })).toHaveAttribute('href', '/books')
  // The server has it, so the page keeps it after a reload; movies and series are still on.
  expect(((await (await page.request.get('/api/me')).json()) as { libraryTypes: string[] }).libraryTypes).toEqual(TYPES)
  await page.reload()
  await expect(page.getByRole('checkbox', { name: 'Books', exact: true })).toBeChecked()
  await expect(page.getByRole('checkbox', { name: 'Movies', exact: true })).toBeChecked()
  await expect(page.getByRole('checkbox', { name: 'TV Series', exact: true })).toBeChecked()

  await sidebar(page).getByRole('link', { name: 'Books', exact: true }).click()
  await expect(page).toHaveURL(/\/books$/)
  await expect(page.getByRole('heading', { level: 1, name: 'My books' })).toBeVisible()
  await expect(sidebar(page).getByRole('link', { name: 'Books', exact: true })).toHaveAttribute('aria-current', 'page')
  // The search names books: in My books books alone, elsewhere every type.
  const field = page.getByRole('combobox', { name: 'Search movies, series, books and people', exact: true })
  await expect(field).toHaveAttribute('placeholder', 'Find a book or an author…')
  await page.goto('/')
  await expect(field).toHaveAttribute('placeholder', 'Find a movie, series, book or person…')
  // An empty library's Welcome names books and their statuses too.
  const welcome = page.getByRole('region', { name: 'Welcome to Framepage' })
  await expect(welcome).toContainText('Find a movie, a series or a book')
  await expect(welcome).toContainText('for a book, Want to read, Reading or Read')

  // Turned off again, the menu item goes.
  await page.goto('/settings/library')
  await page.getByRole('checkbox', { name: 'Books', exact: true }).uncheck()
  await expect(library.getByRole('status')).toHaveText('✓ Saved')
  await expect(sidebar(page).getByRole('link', { name: 'Books' })).toHaveCount(0)
})

test('with books turned off /books says so and turns them on', async ({ page }) => {
  await signIn(page, 'bookTypeOff', ['movie', 'series'])
  await page.goto('/books')
  await expect(page.getByRole('heading', { level: 1, name: 'Books aren’t in your library' })).toBeVisible()
  await page.getByRole('button', { name: 'Add books to my library' }).click()
  await expect(page.getByRole('heading', { level: 1, name: 'My books' })).toBeVisible()
  await expect(page.getByRole('heading', { level: 2, name: 'No books yet' })).toBeVisible()
})

test('All and Books ask Open Library once per phrase, after a pause; a book opens its page', async ({ page }) => {
  await signIn(page, 'bookSearch')
  const shining = await find(page, 'shining')
  await remove(page, shining.id)
  const asked: string[] = []
  await page.route('**/api/search/books?*', (route) => {
    asked.push(new URL(route.request().url()).searchParams.get('q') ?? '')
    return route.continue()
  })
  await page.setViewportSize({ width: 1280, height: 800 })
  await page.goto('/')

  // All: typing letter by letter asks Open Library for the whole phrase only.
  await search(page).pressSequentially('shining', { delay: 40 })
  await expect(typeTabs(page).getByRole('button')).toHaveText(['All', 'Movies', 'Series', 'Books', 'People'])
  await expect(page.getByRole('group', { name: 'Books' }).getByRole('option', { name: /The Shining/ }).or(page.getByRole('group', { name: 'Top result' }).getByRole('option', { name: /The Shining/ }))).toBeVisible()
  await expect.poll(() => asked).toEqual(['shining'])

  // Books: the same answer, so no second request.
  await typeTabs(page).getByRole('button', { name: 'Books' }).click()
  await expect(typeTabs(page).getByRole('button', { name: 'Books' })).toHaveAttribute('aria-pressed', 'true')
  const row = page.getByRole('option', { name: /The Shining/ })
  await expect(row).toBeVisible()
  await expect(row).toContainText('Stephen King')
  await expect(row).toContainText('1977')
  await expect(row).toContainText('Book')
  expect(asked).toEqual(['shining'])

  // "+ Add" puts it in the library as Want to read.
  await row.getByRole('button', { name: '+ Add' }).click()
  await expect(row.getByText('Want to read')).toBeVisible()
  await expect(page.getByRole('status').filter({ hasText: 'added to your library: Want to read' })).toBeVisible()

  // The title opens the book page.
  await row.getByRole('link').click()
  await expect(page).toHaveURL(new RegExp(`/books/${shining.id}$`))
  await expect(page.getByRole('heading', { level: 1, name: 'The Shining' })).toBeVisible()
})

test('the book page: authors, description, subjects, links; add with a status, change it and the rating, remove with Undo', async ({ page }) => {
  await signIn(page, 'bookPage')
  const shining = await find(page, 'shining')
  await remove(page, shining.id)
  await page.setViewportSize({ width: 1280, height: 800 })
  await page.goto(`/books/${shining.id}`)

  await expect(page.getByRole('heading', { level: 1, name: 'The Shining' })).toBeVisible()
  const hero = page.getByRole('region').filter({ has: page.getByRole('heading', { level: 1 }) }).first()
  await expect(hero.getByRole('link', { name: 'Stephen King' })).toHaveAttribute('href', /^\/people\/[0-9a-z]{10}$/)
  await expect(hero).toContainText('1977')
  await expect(hero).toContainText('Fiction')
  // At most the subjects worth showing (no marks of lists and records).
  await expect(hero).toContainText('Haunted hotels')
  await expect(hero).not.toContainText('nyt:')
  await expect(hero).not.toContainText('Protected DAISY')
  // The description loses the editors' tail.
  await expect(page.getByRole('heading', { level: 2, name: 'About the book' })).toBeVisible()
  await expect(page.getByText('Jack Torrance becomes the winter caretaker of the Overlook Hotel.')).toBeVisible()
  await expect(page.getByText('Also contained in')).toHaveCount(0)
  const ol = page.getByRole('link', { name: 'Open on Open Library' })
  await expect(ol).toHaveAttribute('href', /openlibrary\.org\/works\/OL81633W/)
  await expect(ol).toHaveAttribute('target', '_blank')

  // Not in the library: the books' own statuses are offered.
  await expect(mine(page)).toContainText('This book isn’t in your library.')
  await mine(page).getByRole('button', { name: 'Add with another status' }).click()
  await expect(page.getByRole('menuitem')).toHaveText(['Want to readdefault', 'Reading', 'Paused', 'Read', 'Dropped'])
  await page.getByRole('menuitem', { name: 'Reading' }).click()
  await expect(mine(page).getByRole('button', { name: /^Status Reading/ })).toBeVisible()
  await expect(page.getByRole('status').filter({ hasText: 'added to your library: Reading' })).toBeVisible()

  // Rating: half stars, by keyboard (End is the top).
  const rating = mine(page).getByRole('slider')
  await rating.focus()
  await page.keyboard.press('End')
  await expect.poll(async () => ((await (await page.request.get(`/api/books/${shining.id}?lang=en`)).json()) as { entry: { rating: number } }).entry.rating).toBe(10)
  await page.keyboard.press('ArrowLeft')
  await expect.poll(async () => ((await (await page.request.get(`/api/books/${shining.id}?lang=en`)).json()) as { entry: { rating: number } }).entry.rating).toBe(9.5)

  // Status: the list names them for reading, with hints.
  await mine(page).getByRole('button', { name: /^Status / }).click()
  const list = mine(page).getByRole('listbox', { name: 'Status' })
  await expect(list.getByRole('option')).toHaveText([/^Want to read/, /^Reading/, /^Paused/, /^Read/, /^Dropped/])
  await list.getByRole('option', { name: /^Read\b/ }).click()
  await expect(mine(page).getByRole('button', { name: /^Status Read\b/ })).toBeVisible()
  await expect(mine(page).getByRole('slider')).toBeVisible()

  // Back to Want to read: no rating then; the rating it had is removed after a question.
  await mine(page).getByRole('button', { name: /^Status / }).click()
  await mine(page).getByRole('option', { name: /^Want to read/ }).click()
  const question = page.getByRole('dialog', { name: 'Remove your rating?' })
  await expect(question).toContainText('“The Shining” will move to Want to read, and your rating of 9.5 will be removed.')
  await question.getByRole('button', { name: 'Remove rating' }).click()
  await expect(mine(page).getByRole('button', { name: /^Status Want to read/ })).toBeVisible()
  await expect(mine(page).getByRole('slider')).toHaveCount(0)
  await expect(mine(page)).toContainText('You can rate it once you’ve read it.')
  // The server refuses a rating on a book that is only wanted.
  const refused = await page.request.patch(`/api/library/${shining.id}`, { data: { rating: 5 }, headers: JSON_HEADERS })
  expect(refused.status()).toBeGreaterThanOrEqual(400)

  // Remove, then Undo brings it back as it was.
  await mine(page).getByRole('button', { name: 'Remove from library' }).click()
  await expect(mine(page)).toContainText('This book isn’t in your library.')
  await page.getByRole('status').filter({ hasText: '“The Shining” removed from your library' }).getByRole('button', { name: 'Undo' }).click()
  await expect(mine(page).getByRole('button', { name: /^Status Want to read/ })).toBeVisible()
})

test('a book that does not exist, and a bad address', async ({ page }) => {
  await signInAs(page, 'searcher')
  await page.goto('/books/not-an-id')
  await expect(page.getByText('There is no such book.')).toBeVisible()
  // Well-formed, but no such work on Open Library (a movie's id is not a book's).
  await page.route('**/api/books/*', (route) => route.fulfill({ status: 404, json: { error: { code: 'book_not_found', message: 'no such book' } } }))
  await page.goto('/books/0vbhpjwbbk')
  await expect(page.getByText('There is no such book.')).toBeVisible()
  await page.unrouteAll({ behavior: 'wait' })
  // Open Library in trouble: its own message, with Retry.
  await page.route('**/api/books/*', (route) => route.fulfill({ status: 502, json: { error: { code: 'openlibrary_unavailable', message: 'down' } } }))
  await page.goto('/books/0vbhpjwbbk')
  await expect(page.getByText('The book can’t be loaded right now.')).toBeVisible()
  await expect(page.getByRole('button', { name: 'Retry' })).toBeVisible()
  await page.unrouteAll({ behavior: 'wait' })
  // Open Library asking to slow down has words of its own.
  await page.route('**/api/books/*', (route) => route.fulfill({ status: 429, json: { error: { code: 'openlibrary_rate_limited', message: 'slow down' } } }))
  await page.goto('/books/0vbhpjwbbk')
  await expect(page.getByText('Open Library asks us to wait a little. Try again in a minute.')).toBeVisible()
  await page.unrouteAll({ behavior: 'wait' })
})

test('My books: the counts, the category and status filters, and the sorting; authors under the title', async ({ page }) => {
  await signIn(page, 'bookList')
  const shining = await find(page, 'shining')
  const sapiens = await find(page, 'sapiens')
  const sao = await find(page, 'sword art')
  await add(page, shining.id, 'watching', 8)
  await add(page, sapiens.id, 'completed', 9.5)
  await add(page, sao.id, 'planning')
  await page.goto('/books')

  await expect(page.getByRole('heading', { level: 1, name: 'My books' })).toBeVisible()
  await expect(cards(page)).toHaveCount(3)
  await expect(cards(page).first()).toContainText('Sword Art Online 1: Aincrad')
  await expect(cards(page).first()).toContainText('Reki Kawahara')
  await expect(statusFilter(page).getByRole('button')).toHaveText(['All3', 'Want to read1', 'Reading1', 'Paused0', 'Read1', 'Dropped0'])
  await expect(categoryFilter(page).getByRole('button')).toHaveText(['All3', 'Fiction1', 'Non-fiction1', 'Light novel1'])

  await categoryFilter(page).getByRole('button', { name: /^Non-fiction/ }).click()
  await expect(page).toHaveURL(/\/books\?category=non_fiction$/)
  await expect(cards(page)).toHaveText([/^Sapiens/])
  await expect(cards(page).first()).toContainText('Yuval Noah Harari')
  await expect(cards(page).first()).toContainText('Read')
  await expect(cards(page).first()).toContainText('9.5')
  await expect(statusFilter(page).getByRole('button')).toHaveText(['All1', 'Want to read0', 'Reading0', 'Paused0', 'Read1', 'Dropped0'])
  await categoryFilter(page).getByRole('button', { name: /^All/ }).click()

  await statusFilter(page).getByRole('button', { name: /^Reading/ }).click()
  await expect(page).toHaveURL(/\/books\?status=watching$/)
  await expect(cards(page)).toHaveText([/^The Shining/])
  await page.reload()
  await expect(cards(page)).toHaveText([/^The Shining/])
  await statusFilter(page).getByRole('button', { name: /^All/ }).click()

  // Sorting: by my rating the rated ones come first, the best first.
  await page.getByLabel('Sort').selectOption({ label: 'By my rating' })
  await expect(page).toHaveURL(/sort=rating$/)
  await expect(cards(page)).toHaveText([/^Sapiens/, /^The Shining/, /^Sword Art/])
  await page.getByLabel('Sort').selectOption({ label: 'By year' })
  await expect(page).toHaveURL(/sort=year$/)
  await expect(cards(page)).toHaveText([/^Sapiens/, /^Sword Art/, /^The Shining/])
  await page.getByLabel('Sort').selectOption({ label: 'By title' })
  await expect(cards(page)).toHaveCount(3)

  // A card opens the book.
  await cards(page).filter({ hasText: 'Sapiens' }).getByRole('link').click()
  await expect(page).toHaveURL(new RegExp(`/books/${sapiens.id}$`))
})

test('Continue watching has the books being read, with the status in words', async ({ page }) => {
  await signIn(page, 'bookHome')
  const shining = await find(page, 'shining')
  const sapiens = await find(page, 'sapiens')
  const sao = await find(page, 'sword art')
  await add(page, shining.id, 'watching')
  await add(page, sapiens.id, 'completed')
  await add(page, sao.id, 'planning')
  await page.goto('/')
  const watching = page.getByRole('region', { name: 'Continue watching' })
  const books = watching.getByRole('list', { name: 'Books' }).getByRole('listitem')
  await expect(books).toHaveCount(1)
  await expect(books.first()).toContainText('The Shining')
  await expect(books.first()).toContainText('Stephen King')
  await expect(books.first()).toContainText('Reading')
  await books.first().getByRole('link').click()
  await expect(page).toHaveURL(new RegExp(`/books/${shining.id}$`))
  // Nothing being read: the block goes, and the note offers My books.
  await page.request.patch(`/api/library/${shining.id}`, { data: { status: 'completed' }, headers: JSON_HEADERS })
  await page.goto('/')
  await expect(watching).toContainText('Nothing in progress.')
  await watching.getByRole('link', { name: 'My books' }).click()
  await expect(page).toHaveURL(/\/books$/)
})

test('an author’s page: the books, the Open Library link, no TMDB link, no empty filmography; a tied author has both', async ({ page }) => {
  await signIn(page, 'bookPerson')
  const shining = await find(page, 'shining')
  await add(page, shining.id, 'completed')
  const book = (await (await page.request.get(`/api/books/${shining.id}?lang=en`)).json()) as { authors: { id: string }[] }
  await page.goto(`/people/${book.authors[0]!.id}`)

  await expect(page.getByRole('heading', { level: 1, name: 'Stephen King' })).toBeVisible()
  // An author known only from books is an author, not a screenwriter.
  await expect(page.getByText('Author', { exact: true })).toBeVisible()
  await expect(page.getByText('Writing', { exact: true })).toHaveCount(0)
  const books = page.getByRole('region', { name: 'Books' })
  await expect(books.getByRole('heading', { level: 2 })).toContainText('Books')
  await expect(books.getByRole('link', { name: /Carrie/ })).toHaveAttribute('href', /^\/books\/[0-9a-z]{10}$/)
  await expect(books.getByRole('link', { name: /Misery/ })).toBeVisible()
  const mineRow = books.getByRole('link', { name: /The Shining/ })
  await expect(mineRow).toContainText('1977')
  await expect(mineRow).toContainText('Read')
  await expect(page.getByRole('link', { name: /^Open Library/ })).toHaveAttribute('href', /openlibrary\.org\/authors\/OL19981A/)
  // TMDB doesn't know him: no link, and no empty filmography.
  await expect(page.getByRole('link', { name: /^TMDB/ })).toHaveCount(0)
  await expect(page.getByText('No movies listed for this person.')).toHaveCount(0)
  await expect(page.getByRole('region', { name: 'Actor' })).toHaveCount(0)
  // The library counts books on a line of their own; no line for movies and series he has none of.
  await expect(page.getByText('1 book · 1 read')).toBeVisible()
  await expect(page.getByText(/movies? (and|or) series/)).toHaveCount(0)
  // A book of the list opens its page.
  await mineRow.click()
  await expect(page).toHaveURL(new RegExp(`/books/${shining.id}$`))
  await expect(page.getByRole('heading', { level: 1, name: 'The Shining' })).toBeVisible()

  // Ted Chiang is a person on TMDB too: his page has both the filmography and the books.
  const stories = await find(page, 'stories of your life')
  const chiang = (await (await page.request.get(`/api/books/${stories.id}?lang=en`)).json()) as { authors: { id: string }[] }
  await page.goto(`/people/${chiang.authors[0]!.id}`)
  await expect(page.getByRole('heading', { level: 1, name: 'Ted Chiang' })).toBeVisible()
  await expect(page.getByRole('region', { name: 'Books' }).getByRole('link', { name: /Stories of Your Life and Others/ })).toBeVisible()
  await expect(page.getByRole('link', { name: /^Open Library/ })).toBeVisible()
  await expect(page.getByRole('link', { name: /^TMDB/ })).toBeVisible()
})

test.describe('the administrator’s catalog', () => {
  test('the Books tab lists the catalog’s books; categories are edited on the book’s page and refresh works', async ({ page }) => {
    await page.setViewportSize({ width: 1280, height: 800 })
    // Good Omens: nobody else's test looks at it. Opening it puts it in the catalog.
    const omens = await find(page, 'good omens')
    expect((await page.request.get(`/api/books/${omens.id}?lang=en`)).status()).toBe(200)
    await page.goto('/catalog/books')

    await expect(page.getByRole('heading', { level: 1, name: 'Catalog · Books' })).toBeVisible()
    // The books' own explanation (no TMDB key needed), and the refresh panel is the whole catalog's.
    const how = page.getByRole('region', { name: 'How the catalog fills up' })
    await expect(how).toContainText('one catalog of books')
    await expect(how).toContainText('Authors come with the books.')
    await expect(how).not.toContainText('TMDB key')
    await expect(page.getByRole('region', { name: 'Catalog refresh' })).toBeVisible()
    await expect(sidebar(page).getByRole('link', { name: /^Books \d+$/ })).toHaveAttribute('aria-current', 'page')
    await page.getByRole('searchbox', { name: 'Search the catalog' }).fill('good omens')
    const rows = page.getByRole('list', { name: 'Catalog' }).getByRole('listitem')
    await expect(rows).toHaveCount(1)
    await expect(rows.first().getByRole('link', { name: 'Good Omens' })).toHaveAttribute('href', `/books/${omens.id}`)
    await expect(rows.first()).toContainText('1990')
    await expect(rows.first()).toContainText('Fiction')
    await expect(rows.first()).toContainText(/Next: /)
    await expect(page.getByText(/^Books: \d+$/)).toBeVisible()

    // The category filter of books.
    await expect(categoryFilter(page).getByRole('button')).toHaveText(['All', 'Fiction', 'Non-fiction', 'Light novel'])
    await categoryFilter(page).getByRole('button', { name: 'Non-fiction' }).click()
    await expect(rows).toHaveCount(0)
    await categoryFilter(page).getByRole('button', { name: 'Fiction', exact: true }).click()
    await expect(rows).toHaveCount(1)

    // Refresh now: from Open Library, the row stays.
    const refresh = rows.first().getByRole('button', { name: 'Refresh from Open Library now' })
    await refresh.click()
    await expect(refresh).toBeEnabled()
    await expect(rows.first()).toContainText('Updated ')
    await expect(rows.first()).not.toContainText('⚠')

    // The administrator edits the categories on the book's page, like a movie's.
    await rows.first().getByRole('link', { name: 'Good Omens' }).click()
    await page.getByRole('button', { name: 'Edit categories' }).click()
    const dialog = page.getByRole('dialog', { name: 'Categories' })
    await expect(dialog.getByRole('checkbox')).toHaveCount(3)
    await expect(dialog.getByRole('checkbox', { name: /^Fiction/ })).toBeChecked()
    await dialog.getByRole('checkbox', { name: /^Non-fiction/ }).check()
    await dialog.getByRole('button', { name: 'Save' }).click()
    await expect(page.getByText('Categories set by hand')).toBeVisible()
    await expect(page.getByRole('list', { name: 'Category' })).toContainText('Non-fiction')
    // Back to automatic, so the book is as other tests expect it.
    await page.getByRole('button', { name: 'Edit categories' }).click()
    await page.getByRole('dialog', { name: 'Categories' }).getByRole('button', { name: 'Back to automatic' }).click()
    await expect(page.getByText('Categories set by hand')).toHaveCount(0)
    await expect(page.getByRole('list', { name: 'Category' })).not.toContainText('Non-fiction')
  })

  test('the People tab shows how many books a person wrote', async ({ page }) => {
    const omens = await find(page, 'good omens')
    expect((await page.request.get(`/api/books/${omens.id}?lang=en`)).status()).toBe(200)
    await page.goto('/catalog/people')
    await page.getByRole('searchbox', { name: 'Search people' }).fill('Pratchett')
    const row = page.getByRole('list', { name: 'People' }).getByRole('listitem').filter({ hasText: 'Terry Pratchett' })
    await expect(row).toHaveCount(1)
    await expect(row).toContainText(/\d+ books? in the catalog/)
    await expect(row).toContainText('0 movies in the catalog')
    // Known from a book only, not from a movie's credits.
    await expect(row).toContainText('only from books')
    await expect(row).toContainText('Author')
    await expect(row).not.toContainText('Writing')
  })

  test('a regular user has no catalog', async ({ page }) => {
    await signInAs(page, 'searcher')
    await page.goto('/catalog/books')
    await expect(page).toHaveURL(/\/$/)
  })
})

test.describe('in Russian', () => {
  test.use({ locale: 'ru-RU' })

  test('the statuses of a book are named for reading', async ({ page }) => {
    await signInAs(page, 'bookRussian')
    const res = await page.request.patch('/api/me', { data: { libraryTypes: TYPES }, headers: JSON_HEADERS })
    expect(res.status()).toBe(200)
    const shining = await find(page, 'shining')
    await add(page, shining.id, 'watching')
    await page.goto('/books')
    await expect(page.getByRole('heading', { level: 1, name: 'Мои книги' })).toBeVisible()
    await expect(page.getByRole('group', { name: 'Фильтр по статусу' }).getByRole('button')).toHaveText(['Все1', 'Хочу прочитать0', 'Читаю1', 'Отложено0', 'Прочитано0', 'Брошено0'])
    await expect(categoryFilter(page).getByRole('button')).toHaveText(['Все1', 'Художественная1', 'Нехудожественная0', 'Ранобэ0'])
    await page.goto(`/books/${shining.id}`)
    await expect(page.getByRole('region', { name: 'Моё' }).getByRole('button', { name: /^Статус Читаю/ })).toBeVisible()
    // The author's department reads «Автор», not «Сценарий».
    await page.getByRole('link', { name: 'Stephen King' }).first().click()
    await expect(page.getByRole('heading', { level: 1, name: 'Stephen King' })).toBeVisible()
    await expect(page.getByText('Автор', { exact: true })).toBeVisible()
    await expect(page.getByText('Сценарий', { exact: true })).toHaveCount(0)
  })
})

test('on a phone: Books in the bottom bar, search with the Books tab, the book page and My books', async ({ page }) => {
  await page.setViewportSize({ width: 390, height: 844 })
  await signIn(page, 'bookPhone')
  const shining = await find(page, 'shining')
  await add(page, shining.id, 'watching')
  await page.goto('/')
  const bar = page.getByRole('navigation', { name: 'Quick navigation' })
  await expect(bar.getByRole('link')).toHaveText(['Home', 'Movies', 'Series', 'Books'])
  await bar.getByRole('link', { name: 'Books' }).click()
  await expect(page).toHaveURL(/\/books$/)
  await expect(bar.getByRole('link', { name: 'Books' })).toHaveAttribute('aria-current', 'page')
  await expect(cards(page)).toHaveCount(1)
  await cards(page).first().getByRole('link').click()
  await expect(page.getByRole('heading', { level: 1, name: 'The Shining' })).toBeVisible()
  await expect(mine(page).getByRole('button', { name: /^Status Reading/ })).toBeVisible()
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(true)

  // The action bar, as a movie's: the status, and Rate in a bottom sheet.
  const actions = page.getByRole('toolbar', { name: 'My book' })
  await expect(actions.getByRole('button', { name: /^Status / })).toContainText('Reading')
  await actions.getByRole('button', { name: 'Rate' }).click()
  const sheet = page.getByRole('dialog', { name: 'My rating' })
  await sheet.getByTitle('8 out of 10', { exact: true }).click()
  await expect(sheet.getByRole('slider', { name: 'My rating' })).toHaveAttribute('aria-valuenow', '8')
  await sheet.getByRole('button', { name: 'Close' }).click()
  await expect(actions.getByRole('button', { name: 'Rate' })).toContainText('8')
  await expect(mine(page).getByRole('slider', { name: 'My rating' })).toHaveAttribute('aria-valuenow', '8')
  // A book not in my library has "Add to library" in the bar.
  const sapiens = await find(page, 'sapiens')
  await page.goto(`/books/${sapiens.id}`)
  await expect(page.getByRole('heading', { level: 1, name: 'Sapiens' })).toBeVisible()
  await page.getByRole('toolbar', { name: 'My book' }).getByRole('button', { name: 'Add to library', exact: true }).click()
  await expect(page.getByRole('toolbar', { name: 'My book' }).getByRole('button', { name: /^Status / })).toContainText('Want to read')

  await search(page).fill('sapiens')
  await typeTabs(page).getByRole('button', { name: 'Books' }).click()
  await expect(page.getByRole('option', { name: /Sapiens/ })).toBeVisible()
})

test('a manga in the catalog is left out of the search until the app has manga pages', async ({ page }) => {
  await signIn(page, 'bookSearch')
  // Import a manga: the main search then finds it in the catalog.
  const res = await page.request.get('/api/search/manga?q=nagare&lang=en')
  expect(res.status(), await res.text()).toBe(200)
  const manga = ((await res.json()) as { manga: Found[] }).manga[0]!
  expect((await page.request.get(`/api/manga/${manga.id}?lang=en`)).status()).toBe(200)
  const sections = await page.request.get('/api/search/sections?q=nagare&lang=en')
  expect(JSON.stringify(await sections.json())).toContain(manga.id)

  await page.setViewportSize({ width: 1280, height: 800 })
  await page.goto('/')
  await search(page).pressSequentially('nagare', { delay: 40 })
  await expect(page.getByText('Nothing found.')).toBeVisible()
  await expect(page.getByRole('option', { name: /Vagabond Tide/ })).toHaveCount(0)
})
