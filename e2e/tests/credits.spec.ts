import { expect, test, type Page } from '@playwright/test'
import { movieId, moviePath, type AccountKey } from './env'
import { gotoMovie, signInAs } from './fixtures'

// The cast and the makers on the movie page, and the full list /movies/:id/credits.
// The fake TMDB's credits are written in internal/tmdb/tmdbfake/credits.go: Interstellar
// has 14 actors, 12 people in the crew; Christopher Nolan is its director, screenwriter and
// producer. Nothing here changes data, but every test still signs in as an account of its own.

const INTERSTELLAR = 157336
const creditsPath = `${moviePath(INTERSTELLAR)}/credits`

async function start(page: Page, key: AccountKey, path?: string) {
  await signInAs(page, key)
  await gotoMovie(page, INTERSTELLAR)
  if (path) await page.goto(path)
}

const CAST: [string, string][] = [
  ['Matthew McConaughey', 'Cooper'],
  ['Anne Hathaway', 'Brand'],
  ['Jessica Chastain', 'Murph'],
  ['Mackenzie Foy', 'Young Murph'],
  ['Michael Caine', 'Professor Brand'],
  ['Casey Affleck', 'Tom (adult)'],
  ['Matt Damon', 'Dr. Mann'],
  ['Wes Bentley', 'Doyle'],
  ['David Gyasi', 'Romilly'],
  ['Topher Grace', 'Getty'],
  ['John Lithgow', 'Donald'],
  ['Ellen Burstyn', 'Murph (old)'],
  ['Bill Irwin', 'TARS (voice)'],
  ['Timothée Chalamet', 'Tom (teen)'],
]

test('the movie page shows the first 12 actors, then a card with the rest', async ({ page }) => {
  await start(page, 'creditsRow', moviePath(INTERSTELLAR))
  const region = page.getByRole('region', { name: 'Cast' })
  const cards = page.getByRole('list', { name: 'Cast' }).getByRole('listitem')
  await expect(cards).toHaveCount(13)
  for (const [i, [name, character]] of CAST.slice(0, 12).entries()) {
    await expect(cards.nth(i)).toContainText(name)
    await expect(cards.nth(i)).toContainText(character)
  }
  // The photo comes from our image cache and is decorative.
  await expect(cards.first().locator('img')).toHaveAttribute('src', '/api/images/w185/mcconaughey.jpg')
  await expect(cards.first().locator('img')).toHaveAttribute('alt', '')
  await expect(cards.last()).toHaveText('2 more actors and 12 people in the crew →')

  // The two links lead to the full list, and every actor's card to the person.
  await expect(region.getByRole('link')).toHaveCount(14)
  await expect(cards.first().getByRole('link')).toHaveAttribute('href', /^\/people\/[0-9a-z]{10}$/)
  await expect(region.getByRole('link', { name: 'All cast and crew →' })).toHaveAttribute('href', creditsPath)
  await expect(cards.last().getByRole('link')).toHaveAttribute('href', creditsPath)
  await cards.last().getByRole('link').click()
  await expect(page).toHaveURL(new RegExp(`${creditsPath}$`))
  await expect(page.getByRole('heading', { level: 1, name: 'Cast and crew' })).toBeVisible()
})

test('the makers: one card per person with their jobs in order', async ({ page }) => {
  await start(page, 'creditsRow', moviePath(INTERSTELLAR))
  const region = page.getByRole('region', { name: 'Makers' })
  const cards = region.getByRole('list', { name: 'Makers' }).getByRole('listitem')
  await expect(cards).toHaveCount(7)
  const makers: [string, string][] = [
    ['Christopher Nolan', 'Director, screenplay, producer'],
    ['Jonathan Nolan', 'Screenplay'],
    ['Hans Zimmer', 'Composer'],
    ['Hoyte van Hoytema', 'Director of photography'],
    ['Emma Thomas', 'Producer'],
    ['Lynda Obst', 'Producer'],
  ]
  for (const [i, [name, jobs]] of makers.entries()) {
    await expect(cards.nth(i)).toContainText(name)
    await expect(cards.nth(i)).toContainText(jobs)
  }
  await expect(region.getByText('Christopher Nolan')).toHaveCount(1)
  await expect(cards.last()).toHaveText('6 more people in the crew →')
  await expect(region.getByRole('link', { name: 'Full crew →' })).toHaveAttribute('href', creditsPath)
  await expect(cards.last().getByRole('link')).toHaveAttribute('href', creditsPath)
})

test('a row of cards scrolls with the keyboard', async ({ page }) => {
  await start(page, 'creditsRow', moviePath(INTERSTELLAR))
  await page.setViewportSize({ width: 600, height: 900 })
  const row = page.getByRole('list', { name: 'Cast' })
  await row.focus()
  await expect(row).toBeFocused()
  expect(await row.evaluate((el) => el.scrollWidth > el.clientWidth)).toBe(true)
  for (let i = 0; i < 12; i++) await page.keyboard.press('ArrowRight')
  await expect.poll(() => row.evaluate((el) => el.scrollLeft)).toBeGreaterThan(0)
})

test('the full list: all actors in billing order, the crew by department', async ({ page }) => {
  await start(page, 'creditsList', creditsPath)
  await expect(page.getByRole('link', { name: '← Interstellar (2014)' })).toHaveAttribute('href', moviePath(INTERSTELLAR))
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('Cast and crew')

  const cast = page.getByRole('region', { name: /^Cast/ })
  await expect(cast.getByRole('heading', { level: 2 })).toHaveText('Cast 14')
  const rows = cast.getByRole('listitem')
  await expect(rows).toHaveCount(14)
  for (const [i, [name, character]] of CAST.entries()) {
    await expect(rows.nth(i)).toContainText(name)
    await expect(rows.nth(i)).toContainText(character)
  }
  await expect(rows.first().locator('img')).toHaveAttribute('src', '/api/images/w185/mcconaughey.jpg')

  const crew = page.getByRole('region', { name: /^Crew/ })
  await expect(crew.getByRole('heading', { level: 2 })).toHaveText('Crew 12')
  await expect(crew.getByRole('heading', { level: 3 })).toHaveText([
    'Directing',
    'Writing',
    'Production',
    'Sound and music',
    'Camera',
    'Editing',
    'Art',
    'Costume & make-up',
    'Visual effects',
  ])
  // Nolan is in three departments, once in each, with the jobs he has there.
  const production = crew.getByRole('listitem').filter({ hasText: 'Producer' })
  await expect(production).toContainText(['Emma Thomas', 'Lynda Obst', 'Thomas Tull', 'Kip Thorne', 'Christopher Nolan'])
  await expect(crew.getByRole('listitem').filter({ hasText: 'Christopher Nolan' })).toHaveCount(3)
  await expect(crew.getByRole('listitem').filter({ hasText: 'Director of photography' })).toContainText('Hoyte van Hoytema')
  // A person TMDB has no photo for shows their initials.
  const franklin = crew.getByRole('listitem').filter({ hasText: 'Paul Franklin' })
  await expect(franklin).toContainText('Visual effects supervisor')
  await expect(franklin.locator('img')).toHaveCount(0)
  await expect(franklin).toContainText('PF')

  await page.getByRole('link', { name: '← Interstellar (2014)' }).click()
  await expect(page).toHaveURL(new RegExp(`${moviePath(INTERSTELLAR)}$`))
  await expect(page.getByRole('heading', { level: 1, name: 'Interstellar' })).toBeVisible()
})

test('one person with several jobs in a department is one row', async ({ page }) => {
  await start(page, 'creditsJobs')
  expect((await page.request.patch('/api/me', { data: { locale: 'en' } })).status()).toBe(200) // a repeated run starts in Russian
  const nolan = { id: 'm1t2swwg3y', name: 'Christopher Nolan', profilePath: null }
  await page.route('**/api/movies/*/credits?*', (route) =>
    route.fulfill({
      json: {
        cast: [],
        departments: [
          { department: 'Production', people: [{ person: nolan, jobs: ['Producer', 'Executive Producer', 'Gaffer'] }] },
          { department: 'Writing', people: [{ person: nolan, jobs: ['Screenplay', 'Writer'] }] },
          { department: 'Stunts', people: [{ person: nolan, jobs: ['Stunt Coordinator'] }] },
        ],
      },
    }),
  )
  await page.goto(creditsPath)
  let rows = page.getByRole('region', { name: /^Crew/ }).getByRole('listitem')
  await expect(rows).toHaveCount(3)
  await expect(rows.nth(0)).toContainText('Producer, executive producer, Gaffer')
  await expect(rows.nth(1)).toContainText('Screenplay, writer')
  await expect(page.getByRole('heading', { level: 3 })).toHaveText(['Production', 'Writing', 'Stunts'])
  // The crew count is people, not rows.
  await expect(page.getByRole('heading', { level: 2, name: /^Crew/ })).toHaveText('Crew 1')
  // No cast: a line says so, the page doesn't break.
  await expect(page.getByText('No actors listed.')).toBeVisible()

  // In Russian, Screenplay and Writer are the same word: written once.
  expect((await page.request.patch('/api/me', { data: { locale: 'ru' } })).status()).toBe(200)
  await page.reload()
  rows = page.getByRole('region', { name: /^Съёмочная группа/ }).getByRole('listitem')
  await expect(rows.nth(0)).toContainText('Продюсер, исполнительный продюсер, Gaffer')
  await expect(rows.nth(1)).toHaveText(/Сценарий$/)
  await expect(rows.nth(2)).toContainText('Stunt Coordinator')
})

test('on a narrow screen the lists are tabs, with the arrow keys', async ({ page }) => {
  await page.setViewportSize({ width: 390, height: 844 })
  await start(page, 'creditsNarrow', creditsPath)
  const tabs = page.getByRole('tablist', { name: 'Lists' })
  const castTab = tabs.getByRole('tab', { name: /^Cast/ })
  const crewTab = tabs.getByRole('tab', { name: /^Crew/ })
  await expect(castTab).toHaveAttribute('aria-selected', 'true')
  await expect(castTab).toHaveText('Cast 14')
  await expect(crewTab).toHaveText('Crew 12')
  const panel = page.getByRole('tabpanel')
  await expect(panel).toHaveAccessibleName(/^Cast/)
  await expect(panel.getByRole('listitem')).toHaveCount(14)
  await expect(page.getByRole('heading', { level: 3 })).toHaveCount(0)

  await crewTab.click()
  await expect(crewTab).toHaveAttribute('aria-selected', 'true')
  await expect(panel).toHaveAccessibleName(/^Crew/)
  await expect(panel.getByRole('heading', { level: 3 }).first()).toHaveText('Directing')
  await expect(panel).not.toContainText('Matthew McConaughey')

  // Arrows move between the tabs, and the focus goes along; the focus only enters the selected one.
  await castTab.focus()
  await page.keyboard.press('ArrowRight')
  await expect(crewTab).toBeFocused()
  await expect(crewTab).toHaveAttribute('aria-selected', 'true')
  await page.keyboard.press('ArrowRight')
  await expect(castTab).toBeFocused()
  await expect(panel).toContainText('Matthew McConaughey')
  await page.keyboard.press('ArrowLeft')
  await expect(crewTab).toBeFocused()
  await page.keyboard.press('Home')
  await expect(castTab).toBeFocused()
  await page.keyboard.press('End')
  await expect(crewTab).toBeFocused()
  await expect(crewTab).toHaveAttribute('tabindex', '0')
  await expect(castTab).toHaveAttribute('tabindex', '-1')

  // The page doesn't scroll sideways.
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(true)

  // Widening the window gives the two columns back.
  await page.setViewportSize({ width: 1100, height: 800 })
  await expect(tabs).toHaveCount(0)
  await expect(page.getByRole('region', { name: /^Cast/ })).toBeVisible()
  await expect(page.getByRole('region', { name: /^Crew/ })).toBeVisible()
})

test('Russian: headings, jobs and characters are translated', async ({ page }) => {
  await signInAs(page, 'creditsRussian')
  expect((await page.request.patch('/api/me', { data: { locale: 'ru' } })).status()).toBe(200)
  await gotoMovie(page, INTERSTELLAR)

  const cast = page.getByRole('region', { name: 'В ролях' })
  const cards = cast.getByRole('listitem')
  await expect(cards.first()).toContainText('Мэттью МакКонахи')
  await expect(cards.first()).toContainText('Купер')
  await expect(cards.last()).toHaveText('Ещё 2 актёра и 12 человек в группе →')
  await expect(cast.getByRole('link', { name: 'Все актёры и съёмочная группа →' })).toBeVisible()

  const makers = page.getByRole('region', { name: 'Создатели' })
  await expect(makers.getByRole('listitem').first()).toContainText('Кристофер Нолан')
  await expect(makers.getByRole('listitem').first()).toContainText('Режиссёр, сценарий, продюсер')
  await expect(makers.getByRole('listitem').last()).toHaveText('Ещё 6 человек в съёмочной группе →')
  await expect(makers.getByRole('link', { name: 'Вся съёмочная группа →' })).toBeVisible()

  await cards.last().getByRole('link').click()
  await expect(page.getByRole('heading', { level: 1, name: 'Актёры и съёмочная группа' })).toBeVisible()
  await expect(page.getByRole('link', { name: '← Интерстеллар (2014)' })).toBeVisible()
  await expect(page.getByRole('region', { name: /^В ролях/ }).getByRole('listitem').nth(1)).toContainText('Брэнд')
  await expect(page.getByRole('region', { name: /^Съёмочная группа/ }).getByRole('heading', { level: 3 })).toHaveText([
    'Режиссура',
    'Сценарий',
    'Продюсеры',
    'Звук и музыка',
    'Оператор',
    'Монтаж',
    'Художники',
    'Костюмы и грим',
    'Визуальные эффекты',
  ])
  await expect(page.getByRole('listitem').filter({ hasText: 'Ханс Циммер' })).toContainText('Композитор')
})

test('a movie without credits has no cast and makers sections', async ({ page }) => {
  await signInAs(page, 'creditsEmpty')
  await gotoMovie(page, INTERSTELLAR)
  // A movie imported before credits were kept has none until the background task fills them in.
  await page.route(`**/api/movies/${movieId(INTERSTELLAR)}?*`, async (route) => {
    const res = await route.fetch()
    const movie = (await res.json()) as Record<string, unknown>
    await route.fulfill({ response: res, json: { ...movie, cast: [], makers: [], castCount: 0, crewCount: 0 } })
  })
  await page.route('**/api/movies/*/credits?*', (route) => route.fulfill({ json: { cast: [], departments: [] } }))
  await page.goto(moviePath(INTERSTELLAR))
  await expect(page.getByRole('heading', { level: 1, name: 'Interstellar' })).toBeVisible()
  await expect(page.getByRole('region', { name: 'About' })).toBeVisible()
  await expect(page.getByRole('region', { name: 'Cast' })).toHaveCount(0)
  await expect(page.getByRole('region', { name: 'Makers' })).toHaveCount(0)

  await expect(page.getByRole('link', { name: 'All cast and crew →' })).toHaveCount(0)

  await page.goto(creditsPath)
  await expect(page.getByText('There is no cast or crew list for this movie yet.')).toBeVisible()
})

test('a movie with only crew outside the key jobs still links to the full list', async ({ page }) => {
  await signInAs(page, 'creditsEmpty')
  await page.route(`**/api/movies/${movieId(INTERSTELLAR)}?*`, async (route) => {
    const res = await route.fetch()
    const movie = (await res.json()) as Record<string, unknown>
    await route.fulfill({ response: res, json: { ...movie, cast: [], makers: [], castCount: 0, crewCount: 1 } })
  })
  await page.goto(moviePath(INTERSTELLAR))
  await expect(page.getByRole('heading', { level: 1, name: 'Interstellar' })).toBeVisible()
  await expect(page.getByRole('region', { name: 'Cast' })).toHaveCount(0)
  await page.getByRole('link', { name: 'All cast and crew →' }).click()
  await expect(page).toHaveURL(creditsPath)
})

test('the full list of an unknown movie says there is no such movie', async ({ page }) => {
  await signInAs(page, 'creditsGone')
  await page.goto(`/movies/${movieId(999999999)}/credits`)
  await expect(page.getByRole('alert')).toHaveText('There is no such movie.')
})
