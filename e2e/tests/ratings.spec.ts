import { expect, test, type Page } from '@playwright/test'
import { gotoMovie, signInAs } from './fixtures'

// The movie page's Ratings card (one line per source). TMDB's own vote comes with the
// movie; IMDb, Rotten Tomatoes and Metacritic come from MDBList (the fake one),
// fetched by a background job that wakes up when a movie is imported. So a
// movie's tiles may take a moment to appear: the tests reload until they do.
//
// What the fake MDBList knows (internal/mdblist/mdblistfake): Interstellar has
// every source, Inception only IMDb, Arrival nothing. The server's MDBList key
// is saved by global.setup.ts.
//
// The tests only read, so they use the shared administrator, except the
// Russian one, which changes its account's language.

const INTERSTELLAR = 157336
const INCEPTION = 27205
const ARRIVAL = 329865

const tiles = (page: Page) => page.getByRole('list', { name: /^(Ratings|Оценки|Bewertungen)$/ })

/** Opens the movie and reloads until the tiles from MDBList are there (the job is in the background). */
async function openWithRatings(page: Page, tmdbId: number, imdbTile: string | RegExp) {
  await gotoMovie(page, tmdbId)
  await expect(async () => {
    await page.reload()
    await expect(tiles(page).getByRole('link', { name: imdbTile })).toBeVisible({ timeout: 1_000 })
  }).toPass({ timeout: 30_000, intervals: [500, 1_000, 2_000] })
}

test('a movie with every source shows TMDB, IMDb, Rotten Tomatoes and Metacritic', async ({ page }) => {
  await openWithRatings(page, INTERSTELLAR, /^IMDb 8\.7/)
  const row = tiles(page)
  await expect(row.getByRole('listitem')).toHaveCount(4)

  const tmdb = row.getByRole('link', { name: 'TMDB 8.4, 37.2K votes' })
  await expect(tmdb).toHaveAttribute('href', 'https://www.themoviedb.org/movie/157336')
  const imdb = row.getByRole('link', { name: 'IMDb 8.7, 2.2M votes' })
  await expect(imdb).toHaveAttribute('href', 'https://www.imdb.com/title/tt0816692/')
  const rt = row.getByRole('link', { name: 'Rotten Tomatoes 73%, 400 critics; 86%, 250K viewers' })
  await expect(rt).toHaveAttribute('href', 'https://www.rottentomatoes.com/m/interstellar_2014')
  const mc = row.getByRole('link', { name: 'Metacritic 74, 46 critics; 8.6, 4K users' })
  await expect(mc).toHaveAttribute('href', 'https://www.metacritic.com/movie/interstellar')

  // What a person sees in a tile: the big value and the small line under it.
  await expect(imdb).toContainText('8.7')
  await expect(imdb).toContainText('2.2M votes')
  // Rotten Tomatoes and Metacritic: two values, each with who gave it.
  await expect(rt).toContainText('73%400 critics86%250K viewers')
  await expect(mc).toContainText('7446 critics8.64K users')

  // Every tile opens in a new tab, without handing over the page.
  for (const link of [tmdb, imdb, rt, mc]) {
    await expect(link).toHaveAttribute('target', '_blank')
    await expect(link).toHaveAttribute('rel', 'noopener noreferrer')
    expect((await link.boundingBox())!.height).toBeGreaterThanOrEqual(44)
  }
  // TMDB is in a tile now: no separate link, and no duplicate fact in the facts card.
  await expect(page.getByRole('link', { name: 'Open on TMDB ↗' })).toHaveCount(0)
  await expect(page.getByRole('complementary', { name: 'About the movie' })).not.toContainText('TMDB rating')
})

test('a movie only IMDb knows shows just TMDB and IMDb', async ({ page }) => {
  // TMDB gave no IMDb id for it; MDBList's fills the link.
  await openWithRatings(page, INCEPTION, /^IMDb 8\.8/)
  const row = tiles(page)
  await expect(row.getByRole('listitem')).toHaveCount(2)
  await expect(row.getByRole('link', { name: 'TMDB 8.4, 37.5K votes' })).toBeVisible()
  await expect(row.getByRole('link', { name: 'IMDb 8.8, 2.5M votes' })).toHaveAttribute('href', 'https://www.imdb.com/title/tt1375666/')
  await expect(row.getByText('Rotten Tomatoes')).toHaveCount(0)
  await expect(row.getByText('Metacritic')).toHaveCount(0)
})

test('a movie MDBList knows nothing about shows only TMDB', async ({ page }) => {
  await gotoMovie(page, ARRIVAL)
  // Give the job time to have asked about it: its answer for this movie is "nothing".
  await expect(async () => {
    const res = await page.request.get(`/api/movies/${new URL(page.url()).pathname.split('/').pop()}?lang=en`)
    const m = (await res.json()) as { ratings: { imdb: unknown } }
    expect(m.ratings.imdb).toBeNull()
  }).toPass({ timeout: 10_000 })
  const row = tiles(page)
  await expect(row.getByRole('listitem')).toHaveCount(1)
  await expect(row.getByRole('link', { name: /^TMDB 7\.6/ })).toBeVisible()
  await expect(row.getByText('IMDb')).toHaveCount(0)
})

test('the ratings card stays on the page on a phone and takes two columns on a tablet', async ({ page }) => {
  await page.setViewportSize({ width: 360, height: 800 })
  await openWithRatings(page, INTERSTELLAR, /^IMDb 8\.7/)
  const lines = () => tiles(page).getByRole('listitem').evaluateAll((els) => els.map((e) => e.getBoundingClientRect()))
  let boxes = await lines()
  expect(Math.max(...boxes.map((b) => b.right))).toBeLessThanOrEqual(360)
  // One line under another.
  expect(new Set(boxes.map((b) => Math.round(b.left))).size).toBe(1)

  await page.setViewportSize({ width: 768, height: 900 })
  boxes = await lines()
  expect(new Set(boxes.map((b) => Math.round(b.left))).size).toBe(2)
  expect(Math.max(...boxes.map((b) => b.right))).toBeLessThanOrEqual(768)
})

test('Russian: labels, plural forms and number formats', async ({ page }) => {
  await signInAs(page, 'ratingsRussian')
  expect((await page.request.patch('/api/me', { data: { locale: 'ru' } })).status()).toBe(200)
  await openWithRatings(page, INTERSTELLAR, /^IMDb 8,7/)
  const row = tiles(page)
  await expect(row.getByRole('link', { name: 'TMDB 8,4, 37,2 тыс. голосов' })).toHaveAttribute('href', 'https://www.themoviedb.org/movie/157336?language=ru-RU')
  await expect(row.getByRole('link', { name: 'IMDb 8,7, 2,2 млн голосов' })).toBeVisible()
  const rt = row.getByRole('link', { name: 'Rotten Tomatoes 73 %, 400 критиков; 86 %, 250 тыс. зрителей' })
  await expect(rt).toContainText('400 критиков')
  const mc = row.getByRole('link', { name: 'Metacritic 74, 46 критиков; 8,6, 4 тыс. пользователей' })
  await expect(mc).toContainText('4 тыс. пользователей')
})

test('German: labels, plural forms and number formats', async ({ page }) => {
  await signInAs(page, 'ratingsGerman')
  expect((await page.request.patch('/api/me', { data: { locale: 'de' } })).status()).toBe(200)
  await openWithRatings(page, INTERSTELLAR, /^IMDb 8,7/)
  const row = tiles(page)
  await expect(row.getByRole('link', { name: 'TMDB 8,4, 37.200 Stimmen' })).toHaveAttribute('href', 'https://www.themoviedb.org/movie/157336?language=de-DE')
  await expect(row.getByRole('link', { name: 'IMDb 8,7, 2,2 Mio. Stimmen' })).toBeVisible()
  await expect(row.getByRole('link', { name: 'Rotten Tomatoes 73 %, 400 Kritiker; 86 %, 250.000 Zuschauer' })).toBeVisible()
  await expect(row.getByRole('link', { name: 'Metacritic 74, 46 Kritiker; 8,6, 4.000 Nutzer' })).toBeVisible()
})

test('opening a movie never waits on MDBList: the page draws with the ratings it has', async ({ page }) => {
  // Whatever MDBList does, the movie answer is the catalog's own: a page that
  // holds the request back would not draw. Here MDBList is not even asked.
  await gotoMovie(page, ARRIVAL)
  await expect(page.getByRole('heading', { level: 1, name: 'Arrival' })).toBeVisible()
  const requests: string[] = []
  page.on('request', (r) => requests.push(r.url()))
  await page.reload()
  await expect(page.getByRole('heading', { level: 1, name: 'Arrival' })).toBeVisible()
  expect(requests.filter((u) => /mdblist/i.test(u))).toEqual([])
})
