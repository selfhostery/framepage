import { expect, test, type Page } from '@playwright/test'
import { movieId, moviePath, seriesPath, type AccountKey } from './env'
import { gotoMovie, signInAs } from './fixtures'

// The cast and crew section (tabs) on the movie page, and the full list /movies/:id/credits.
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

const section = (page: Page) => page.getByRole('region', { name: 'Cast & crew' })

test('Main: the director first with his jobs, then the first actors, then a card with the rest', async ({ page }) => {
  await start(page, 'creditsRow', moviePath(INTERSTELLAR))
  const region = section(page)
  await expect(region.getByRole('heading', { level: 2 })).toHaveText('Cast & crew')
  await expect(region).toContainText('26 credits')
  const tabs = region.getByRole('tablist').getByRole('tab')
  await expect(tabs).toHaveText(['Main', 'Cast 14', 'Crew 12'])
  await expect(tabs.first()).toHaveAttribute('aria-selected', 'true')
  const panel = region.getByRole('tabpanel')
  await expect(panel).toHaveAccessibleName('Main')

  const cards = region.getByRole('list', { name: 'Main' }).getByRole('listitem')
  await expect(cards).toHaveCount(11)
  await expect(cards.first()).toContainText('Christopher Nolan')
  await expect(cards.first()).toContainText('Director, screenplay, producer')
  for (const [i, [name, character]] of CAST.slice(0, 9).entries()) {
    await expect(cards.nth(i + 1)).toContainText(name)
    await expect(cards.nth(i + 1)).toContainText(character)
  }
  await expect(cards).not.toContainText(['Topher Grace'])
  // The photo comes from our image cache and is decorative.
  await expect(cards.nth(1).locator('img')).toHaveAttribute('src', '/api/images/w185/mcconaughey.jpg')
  await expect(cards.nth(1).locator('img')).toHaveAttribute('alt', '')
  await expect(cards.last()).toHaveText('All 26 →')

  // The cards lead to the people, the last card and the text link to the full list.
  await expect(cards.first().getByRole('link')).toHaveAttribute('href', /^\/people\/[0-9a-z]{10}$/)
  await expect(cards.last().getByRole('link')).toHaveAttribute('href', creditsPath)
  await expect(region.getByRole('link', { name: 'Full cast and crew →' })).toHaveAttribute('href', creditsPath)
  await cards.last().getByRole('link').click()
  await expect(page).toHaveURL(new RegExp(`${creditsPath}$`))
  await expect(page.getByRole('heading', { level: 1, name: 'Cast and crew' })).toBeVisible()
})

test('Cast: the full list is asked for only when the tab is opened, then all actors in billing order', async ({ page }) => {
  await signInAs(page, 'creditsCastTab')
  const asked: string[] = []
  page.on('request', (r) => {
    if (r.url().includes('/credits')) asked.push(r.url())
  })
  await gotoMovie(page, INTERSTELLAR)
  await page.goto(moviePath(INTERSTELLAR))
  const region = section(page)
  await expect(region.getByRole('list', { name: 'Main' })).toBeVisible()
  expect(asked).toEqual([])

  await region.getByRole('tab', { name: /^Cast/ }).click()
  await expect(region.getByRole('tab', { name: /^Cast/ })).toHaveAttribute('aria-selected', 'true')
  await expect(region.getByRole('tabpanel')).toHaveAccessibleName(/^Cast/)
  const cards = region.getByRole('list', { name: 'Cast' }).getByRole('listitem')
  await expect(cards).toHaveCount(15) // more than the 12 that come with the movie
  for (const [i, [name, character]] of CAST.entries()) {
    await expect(cards.nth(i)).toContainText(name)
    await expect(cards.nth(i)).toContainText(character)
  }
  await expect(cards.last()).toHaveText('All 14 actors →')
  await expect(cards.last().getByRole('link')).toHaveAttribute('href', creditsPath)
  expect(asked).toHaveLength(1)

  // Back and forth doesn't ask again.
  await region.getByRole('tab', { name: 'Main' }).click()
  await region.getByRole('tab', { name: /^Cast/ }).click()
  await expect(cards).toHaveCount(15)
  expect(asked).toHaveLength(1)
})

test('Cast: the full list failing shows a retry line, the first actors stay', async ({ page }) => {
  await signInAs(page, 'creditsCastTab')
  let fail = true
  await page.route('**/api/movies/*/credits?*', (route) => (fail ? route.fulfill({ status: 503, json: { error: { code: 'tmdb_unavailable' } } }) : route.continue()))
  await page.goto(moviePath(INTERSTELLAR))
  const region = section(page)
  await region.getByRole('tab', { name: /^Cast/ }).click()
  await expect(region.getByRole('alert')).toBeVisible()
  await expect(region.getByRole('list', { name: 'Cast' }).getByRole('listitem')).toHaveCount(13)
  fail = false
  await region.getByRole('button', { name: 'Retry' }).click()
  await expect(region.getByRole('list', { name: 'Cast' }).getByRole('listitem')).toHaveCount(15)
  await expect(region.getByRole('alert')).toHaveCount(0)
})

test('Crew: the key makers first, then a department by its pill', async ({ page }) => {
  await signInAs(page, 'creditsCrewTab')
  await page.goto(moviePath(INTERSTELLAR))
  const region = section(page)
  await region.getByRole('tab', { name: /^Crew/ }).click()
  const cards = region.getByRole('list', { name: 'Crew' }).getByRole('listitem')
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
  await expect(cards.last()).toHaveText('All crew: 12 →')
  await expect(cards.last().getByRole('link')).toHaveAttribute('href', creditsPath)

  // The departments come with the full list.
  const pills = region.getByRole('group', { name: 'Department' }).getByRole('button')
  await expect(pills.first()).toHaveText('Key')
  await expect(pills.first()).toHaveAttribute('aria-pressed', 'true')
  await expect(pills).toHaveText(['Key', 'Directing 1', 'Writing 2', /^Production \d+$/, /^Sound and music \d+$/, /^Camera \d+$/, /^Editing \d+$/, /^Art \d+$/, /^Costume & make-up \d+$/, /^Visual effects \d+$/])
  await region.getByRole('button', { name: /^Production/ }).click()
  await expect(region.getByRole('button', { name: /^Production/ })).toHaveAttribute('aria-pressed', 'true')
  await expect(pills.first()).toHaveAttribute('aria-pressed', 'false')
  await expect(cards.first()).toContainText('Emma Thomas')
  await expect(cards.first()).toContainText('Producer')
  await expect(region.getByRole('listitem').filter({ hasText: 'Hans Zimmer' })).toHaveCount(0)
  await expect(cards.last()).toHaveText('All crew: 12 →')
  await region.getByRole('button', { name: 'Key' }).click()
  await expect(cards).toHaveCount(7)
})

test('the tabs move with the arrow keys, Home and End', async ({ page }) => {
  await start(page, 'creditsTabKeys', moviePath(INTERSTELLAR))
  const region = section(page)
  const main = region.getByRole('tab', { name: 'Main' })
  const cast = region.getByRole('tab', { name: /^Cast/ })
  const crew = region.getByRole('tab', { name: /^Crew/ })
  await main.focus()
  await page.keyboard.press('ArrowRight')
  await expect(cast).toBeFocused()
  await expect(cast).toHaveAttribute('aria-selected', 'true')
  await page.keyboard.press('End')
  await expect(crew).toBeFocused()
  await expect(crew).toHaveAttribute('aria-selected', 'true')
  await expect(region.getByRole('tabpanel')).toHaveAccessibleName(/^Crew/)
  await page.keyboard.press('ArrowRight')
  await expect(main).toBeFocused()
  await page.keyboard.press('ArrowLeft')
  await expect(crew).toBeFocused()
  await page.keyboard.press('Home')
  await expect(main).toBeFocused()
  await expect(main).toHaveAttribute('tabindex', '0')
  await expect(cast).toHaveAttribute('tabindex', '-1')
})

test('on a phone the tabs wrap, the row scrolls and the page does not', async ({ page }) => {
  await page.setViewportSize({ width: 360, height: 800 })
  await start(page, 'creditsPhone', moviePath(INTERSTELLAR))
  const region = section(page)
  await expect(region.getByRole('tab')).toHaveCount(3)
  const row = region.getByRole('list', { name: 'Main' })
  expect(await row.evaluate((el) => el.scrollWidth > el.clientWidth)).toBe(true)
  await row.focus()
  for (let i = 0; i < 12; i++) await page.keyboard.press('ArrowRight')
  await expect.poll(() => row.evaluate((el) => el.scrollLeft)).toBeGreaterThan(0)
  await region.getByRole('tab', { name: /^Crew/ }).click()
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(true)
  const box = await region.boundingBox()
  expect(box!.x + box!.width).toBeLessThanOrEqual(360)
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

  const region = page.getByRole('region', { name: 'Актёры и съёмочная группа' })
  await expect(region).toContainText('26 в титрах')
  await expect(region.getByRole('tab')).toHaveText(['Главное', 'Актёры 14', 'Съёмочная группа 12'])
  const cards = region.getByRole('list', { name: 'Главное' }).getByRole('listitem')
  await expect(cards.first()).toContainText('Кристофер Нолан')
  await expect(cards.first()).toContainText('Режиссёр, сценарий, продюсер')
  await expect(cards.nth(1)).toContainText('Мэттью МакКонахи')
  await expect(cards.nth(1)).toContainText('Купер')
  await expect(cards.last()).toHaveText('Все 26 →')
  await expect(region.getByRole('link', { name: 'Полный список актёров и съёмочной группы →' })).toBeVisible()

  await region.getByRole('tab', { name: /^Актёры/ }).click()
  await expect(region.getByRole('list', { name: 'Актёры' }).getByRole('listitem').last()).toHaveText('Все 14 актёров →')
  await region.getByRole('tab', { name: /^Съёмочная группа/ }).click()
  await expect(region.getByRole('button', { name: 'Ключевые' })).toHaveAttribute('aria-pressed', 'true')
  await expect(region.getByRole('button', { name: /^Режиссура/ })).toBeVisible()
  await expect(region.getByRole('list', { name: 'Съёмочная группа' }).getByRole('listitem').last()).toHaveText('Вся группа: 12 →')
  await region.getByRole('tab', { name: 'Главное' }).click()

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

test('a movie without credits has no cast and crew section', async ({ page }) => {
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
  await expect(page.getByRole('complementary', { name: 'About the movie' })).toBeVisible()
  await expect(section(page)).toHaveCount(0)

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
  await expect(section(page)).toHaveCount(0)
  await page.getByRole('link', { name: 'All cast and crew →' }).click()
  await expect(page).toHaveURL(creditsPath)
})

test('the full list of an unknown movie says there is no such movie', async ({ page }) => {
  await signInAs(page, 'creditsGone')
  await page.goto(`/movies/${movieId(999999999)}/credits`)
  await expect(page.getByRole('alert')).toHaveText('There is no such movie.')
})

// A series has the same section over all its seasons, with its creators first on Main
// (internal/tmdb/tmdbfake/series.go: Severance has two actors; Ben Stiller directs and
// produces, Dan Erickson created and writes it).
const SEVERANCE = 95396
const seriesCreditsPath = () => `${seriesPath(SEVERANCE)}/credits`

test('a series: Main with its creator and the actors with their episodes, Crew by department', async ({ page }) => {
  await signInAs(page, 'creditsSeries')
  const asked: string[] = []
  page.on('request', (r) => {
    if (r.url().includes('/credits')) asked.push(r.url())
  })
  await page.goto(seriesPath(SEVERANCE))
  const region = section(page)
  await expect(region).toContainText('4 credits')
  await expect(region.getByRole('tablist').getByRole('tab')).toHaveText(['Main', 'Cast 2', 'Crew 2'])
  const cards = region.getByRole('list', { name: 'Main' }).getByRole('listitem')
  await expect(cards).toHaveCount(4)
  await expect(cards.first()).toContainText('Dan Erickson')
  await expect(cards.first()).toContainText('Creator')
  await expect(cards.nth(1)).toContainText('Mark Scout · 19 episodes')
  await expect(cards.nth(2)).toContainText('Helly R. / Helena Eagan · 19 episodes')
  await expect(cards.last()).toHaveText('All 4 →')
  await expect(cards.last().getByRole('link')).toHaveAttribute('href', seriesCreditsPath())
  expect(asked).toEqual([])

  await region.getByRole('tab', { name: /^Crew/ }).click()
  await region.getByRole('button', { name: /^Directing/ }).click()
  const crew = region.getByRole('list', { name: /^Crew/ }).getByRole('listitem')
  await expect(crew.first()).toContainText('Ben Stiller')
  await expect(crew.first()).toContainText('Director')
  expect(asked).toHaveLength(1)
  expect(asked[0]).toContain('/api/series/')

  await region.getByRole('link', { name: 'Full cast and crew →' }).click()
  await expect(page).toHaveURL(new RegExp(`${seriesCreditsPath()}$`))
})

test('the full list of a series: the actors with their episodes, the crew by department, the way back', async ({ page }) => {
  await signInAs(page, 'creditsSeriesList')
  await page.goto(seriesCreditsPath())
  await expect(page.getByRole('heading', { level: 1, name: 'Cast and crew' })).toBeVisible()
  await expect(page.getByText('Severance (2022)', { exact: true })).toBeVisible()
  const cast = page.getByRole('region', { name: /^Cast/ }).getByRole('listitem')
  await expect(cast).toHaveCount(2)
  await expect(cast.nth(1)).toContainText('Helly R. / Helena Eagan · 19 episodes')
  const crew = page.getByRole('region', { name: /^Crew/ })
  await expect(crew.getByRole('heading', { level: 3 })).toHaveText(['Directing', 'Writing', 'Production'])
  await expect(crew.getByRole('listitem').filter({ hasText: 'Dan Erickson' })).toContainText('Creator')
  await page.getByRole('link', { name: '← Severance (2022)' }).click()
  await expect(page).toHaveURL(new RegExp(`${seriesPath(SEVERANCE)}$`))
  await expect(page.getByRole('heading', { level: 1, name: 'Severance' })).toBeVisible()
})

test('the full list of an unknown series says there is no such series', async ({ page }) => {
  await signInAs(page, 'creditsGone')
  // A movie's id is not a series' id: the server knows no such series.
  await page.goto(`/series/${movieId(999999999)}/credits`)
  await expect(page.getByRole('alert')).toHaveText('There is no such series.')
})
