import { expect, test, type Page } from '@playwright/test'
import { movieId, type AccountKey } from './env'
import { gotoMovie, signInAs } from './fixtures'

// The movie page's layout (DESIGN.md, "The movie page"): the hero with a
// backdrop, with a blurred poster or with neither; the left rail on a wide
// screen (sticky while it fits the window); the reading order on a narrow one; the phone's action bar.
// Interstellar has a backdrop, a poster and a franchise; Parasite has a poster
// and no backdrop. The libraries belong to accounts, so the bar's tests each have one.

const INTERSTELLAR = 157336
const PARASITE = 496243

const hero = (page: Page) => page.locator('section[data-hero]')
const mine = (page: Page) => page.getByRole('region', { name: 'Mine' })
const bar = (page: Page) => page.getByRole('toolbar', { name: 'My movie' })
const noOverflow = (page: Page) => page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)

/** Where a locator sits on the page (not the window), whatever the scroll. */
async function box(page: Page, locator: ReturnType<Page['locator']>) {
  const b = (await locator.boundingBox())!
  const scroll = await page.evaluate(() => window.scrollY)
  return { x: b.x, y: b.y + scroll, w: b.width, h: b.height, bottom: b.y + scroll + b.height }
}

test('with a backdrop: it fills the content column edge to edge, and the poster and title sit over it', async ({ page }) => {
  await page.setViewportSize({ width: 1280, height: 900 })
  await gotoMovie(page, INTERSTELLAR)
  const h = hero(page)
  await expect(h).toHaveAttribute('data-hero', 'backdrop')
  await expect(h.locator('img[src="/api/images/w1280/interstellar-bg.jpg"]')).toHaveCount(1)
  // The hero is as wide as the column beside the sidebar (the top bar spans it too), wider than the page's 1152 px.
  const top = (await page.getByRole('banner').boundingBox())!
  const hb = (await h.boundingBox())!
  expect(Math.abs(hb.x - top.x)).toBeLessThan(1.5)
  expect(Math.abs(hb.width - top.width)).toBeLessThan(1.5)
  // It starts right under the top bar and the poster (260 px, as wide as the rail) and the title are in its lower part.
  expect(hb.y).toBeLessThan(top.y + top.height + 2)
  const poster = (await h.getByRole('group', { name: 'Poster' }).boundingBox())!
  expect(Math.abs(poster.width - 260)).toBeLessThan(2)
  const title = (await h.getByRole('heading', { level: 1, name: 'Interstellar' }).boundingBox())!
  expect(poster.y).toBeGreaterThan(hb.y + 100)
  expect(title.x).toBeGreaterThanOrEqual(poster.x + poster.width)
  expect(poster.y + poster.height).toBeLessThanOrEqual(hb.y + hb.height)
  // The hero uses the page's columns: the poster over the rail, the title over the main column.
  const rail = (await page.getByRole('region', { name: 'Mine' }).boundingBox())!
  const overview = (await page.getByRole('heading', { name: 'Overview' }).boundingBox())!
  expect(Math.abs(poster.x - rail.x)).toBeLessThan(2)
  expect(Math.abs(title.x - overview.x)).toBeLessThan(2)
  // No ratings in the hero any more; the trailer is a button that opens our own player, not a link out to TMDB.
  await expect(h.getByRole('list', { name: 'Ratings' })).toHaveCount(0)
  await expect(page.getByRole('link', { name: /trailer/i })).toHaveCount(0)
  await expect(h.getByRole('button', { name: 'Watch the trailer' })).toHaveCount(1)
})

test('on a phone the poster is small', async ({ page }) => {
  await page.setViewportSize({ width: 390, height: 844 })
  await gotoMovie(page, INTERSTELLAR)
  const poster = (await hero(page).getByRole('group', { name: 'Poster' }).boundingBox())!
  expect(Math.abs(poster.width - 100)).toBeLessThan(2)
  // The overlay button is icon-only on a phone, but keeps its name.
  await expect(hero(page).getByRole('heading', { level: 1, name: 'Interstellar' })).toBeVisible()
})

test('without a backdrop the blurred poster is the ground', async ({ page }) => {
  await page.setViewportSize({ width: 1280, height: 900 })
  await gotoMovie(page, PARASITE)
  const h = hero(page)
  await expect(h).toHaveAttribute('data-hero', 'poster')
  await expect(h.locator('img[src*="/api/images/w1280/"]')).toHaveCount(0)
  const ground = h.locator('img[src^="/api/images/w342/parasite"]').first()
  await expect(ground).toHaveCount(1)
  expect(await ground.evaluate((el) => getComputedStyle(el).filter)).toContain('blur(48px)')
  // Lower than the one with a backdrop.
  const low = (await h.boundingBox())!.height
  await gotoMovie(page, INTERSTELLAR)
  await expect(hero(page)).toHaveAttribute('data-hero', 'backdrop')
  expect(low).toBeLessThan((await hero(page).boundingBox())!.height)
})

test('with no pictures at all the hero is a calm ground and the title', async ({ page }) => {
  await page.route(/\/api\/movies\/[0-9a-z]{10}\?/, async (route) => {
    const res = await route.fetch()
    const m = (await res.json()) as Record<string, unknown>
    await route.fulfill({ response: res, json: { ...m, posterPath: null, backdropPath: null } })
  })
  await gotoMovie(page, PARASITE)
  const h = hero(page)
  await expect(h).toHaveAttribute('data-hero', 'plain')
  await expect(h.getByRole('heading', { level: 1, name: 'Parasite' })).toBeVisible()
  await expect(h.locator('img')).toHaveCount(0)
  await expect(h.getByRole('group', { name: 'Poster' })).toHaveCount(0)
  expect(await noOverflow(page)).toBe(true)
})

test('the left rail stays in view beside the main column while the page scrolls', async ({ page }) => {
  // Tall enough for the whole rail: it stays only while it fits the window.
  await page.setViewportSize({ width: 1280, height: 1000 })
  await gotoMovie(page, INTERSTELLAR)
  const rail = mine(page).locator('xpath=..')
  expect(await rail.evaluate((el) => getComputedStyle(el).position)).toBe('sticky')
  const credits = page.getByRole('region', { name: 'Cast & crew' })
  const r = await box(page, rail)
  const c = await box(page, credits)
  expect(Math.abs(r.w - 262)).toBeLessThan(12)
  expect(c.x).toBeGreaterThanOrEqual(r.x + r.w)
  // Mine, then Ratings, then the facts, in that order.
  const order = [await box(page, mine(page)), await box(page, page.getByRole('list', { name: 'Ratings' })), await box(page, page.getByRole('complementary', { name: 'About the movie' }))]
  expect(order[1]!.y).toBeGreaterThanOrEqual(order[0]!.bottom)
  expect(order[2]!.y).toBeGreaterThanOrEqual(order[1]!.bottom)
  // Past the hero, the rail is still at the top of the window, under the top bar.
  const past = (await box(page, hero(page))).bottom + 200
  expect(await page.evaluate(() => document.documentElement.scrollHeight - window.innerHeight)).toBeGreaterThan(past)
  await page.evaluate((y) => window.scrollTo(0, y), past)
  const top = (await mine(page).boundingBox())!.y
  expect(top).toBeGreaterThan(40)
  expect(top).toBeLessThan(110)
})

test('a rail taller than the window scrolls with the page, without a scroll of its own', async ({ page }) => {
  await page.setViewportSize({ width: 1280, height: 600 })
  await gotoMovie(page, INTERSTELLAR)
  const rail = mine(page).locator('xpath=..')
  const facts = page.getByRole('complementary', { name: 'About the movie' })
  await expect(facts).toBeVisible()
  await expect.poll(() => rail.evaluate((el) => getComputedStyle(el).position)).toBe('static')
  expect(await rail.evaluate((el) => el.scrollHeight <= el.clientHeight)).toBe(true)
  // Scrolling the page brings the bottom of the facts into the window.
  const f = await box(page, facts)
  await page.evaluate((y) => window.scrollTo(0, y), f.bottom - 580)
  const now = (await facts.boundingBox())!
  expect(now.y + now.height).toBeLessThanOrEqual(600)
  // A taller window: the rail fits and stays again.
  await page.setViewportSize({ width: 1280, height: 1400 })
  await expect.poll(() => rail.evaluate((el) => getComputedStyle(el).position)).toBe('sticky')
})

test('on a phone the order is: hero, ratings, overview, cast and crew, franchise, mine, facts', async ({ page }) => {
  await page.setViewportSize({ width: 390, height: 844 })
  await gotoMovie(page, INTERSTELLAR)
  await expect(page.getByTestId('franchise-strip')).toBeVisible()
  const parts = [
    hero(page),
    page.getByRole('list', { name: 'Ratings' }),
    page.getByRole('region', { name: 'Overview' }),
    page.getByRole('region', { name: 'Cast & crew' }),
    page.getByTestId('franchise-strip'),
    mine(page),
    page.getByRole('complementary', { name: 'About the movie' }),
  ]
  const boxes = []
  for (const p of parts) boxes.push(await box(page, p))
  for (let i = 1; i < boxes.length; i++) expect(boxes[i]!.y, `part ${i} is below part ${i - 1}`).toBeGreaterThanOrEqual(boxes[i - 1]!.bottom - 1)
  // The ratings come right after the hero.
  expect(boxes[1]!.y - boxes[0]!.bottom).toBeLessThan(60)
})

test('no sideways scroll at 390, 768 and 1280', async ({ page }) => {
  for (const width of [390, 768, 1280]) {
    await page.setViewportSize({ width, height: 900 })
    await gotoMovie(page, INTERSTELLAR)
    await expect(page.getByTestId('franchise-strip')).toBeVisible()
    expect(await noOverflow(page), `${width}px`).toBe(true)
  }
})

async function start(page: Page, key: AccountKey, status?: string) {
  await signInAs(page, key)
  if (status) {
    const res = await page.request.post('/api/library?lang=en', { data: { id: movieId(INTERSTELLAR), status } })
    expect(res.status(), await res.text()).toBeLessThan(300)
  }
  await page.setViewportSize({ width: 390, height: 844 })
}

const saved = async (page: Page, action: () => Promise<void>) => {
  const done = page.waitForResponse((r) => r.request().method() === 'PATCH' && /\/api\/library\/[0-9a-z]{10}$/.test(new URL(r.url()).pathname) && r.ok())
  await action()
  await done
}

test('the action bar sits above the bottom bar, only on a phone, and covers nothing at the end of the page', async ({ page }) => {
  await start(page, 'layoutBarSpace', 'planning')
  await gotoMovie(page, INTERSTELLAR)
  await expect(bar(page)).toBeVisible()
  const nav = (await page.getByRole('navigation', { name: 'Quick navigation' }).boundingBox())!
  const b = (await bar(page).boundingBox())!
  expect(b.y + b.height).toBeLessThanOrEqual(nav.y + 1)
  await page.evaluate(() => window.scrollTo(0, document.documentElement.scrollHeight))
  const facts = (await page.getByRole('complementary', { name: 'About the movie' }).boundingBox())!
  expect(facts.y + facts.height).toBeLessThanOrEqual((await bar(page).boundingBox())!.y + 1)
  await page.setViewportSize({ width: 700, height: 844 })
  await expect(bar(page)).toHaveCount(0)
})

test('the action bar changes the status', async ({ page }) => {
  await start(page, 'layoutBarStatus', 'planning')
  await gotoMovie(page, INTERSTELLAR)
  const status = bar(page).getByRole('button', { name: /^Status / })
  await expect(status).toContainText('Plan to watch')
  await status.click()
  await saved(page, () => bar(page).getByRole('listbox', { name: 'Status' }).getByRole('option', { name: /Watched/ }).click())
  await expect(status).toContainText('Watched')
  await expect(mine(page).getByRole('button', { name: /^Status / })).toContainText('Watched')
  await page.reload()
  await expect(bar(page).getByRole('button', { name: /^Status / })).toContainText('Watched')
})

test('the action bar rates the movie through the sheet', async ({ page }) => {
  await start(page, 'layoutBarRate', 'completed')
  await gotoMovie(page, INTERSTELLAR)
  await bar(page).getByRole('button', { name: 'Rate' }).click()
  const sheet = page.getByRole('dialog', { name: 'My rating' })
  await expect(sheet).toBeVisible()
  await saved(page, () => sheet.getByTitle('7.5 out of 10', { exact: true }).click())
  await expect(sheet.getByRole('slider', { name: 'My rating' })).toHaveAttribute('aria-valuenow', '7.5')
  await sheet.getByRole('button', { name: 'Close' }).click()
  await expect(sheet).toHaveCount(0)
  await expect(mine(page).getByRole('slider', { name: 'My rating' })).toHaveAttribute('aria-valuenow', '7.5')
  await expect(bar(page).getByRole('button', { name: 'Rate' })).toContainText('7.5')
  await page.reload()
  await expect(mine(page).getByRole('slider', { name: 'My rating' })).toHaveAttribute('aria-valuetext', '7.5 out of 10')
})

test('a movie I only plan to watch cannot be rated: the sheet says so', async ({ page }) => {
  await start(page, 'layoutBarPlan', 'planning')
  await gotoMovie(page, INTERSTELLAR)
  await bar(page).getByRole('button', { name: 'Rate' }).click()
  const sheet = page.getByRole('dialog', { name: 'My rating' })
  await expect(sheet).toContainText('You can rate it once you’ve watched it.')
  await expect(sheet.getByRole('slider')).toHaveCount(0)
})

test('a movie that is not in my movies has "Add to library" in the bar', async ({ page }) => {
  await start(page, 'layoutBarAdd')
  await gotoMovie(page, INTERSTELLAR)
  await expect(bar(page).getByRole('button', { name: /^Status / })).toHaveCount(0)
  await bar(page).getByRole('button', { name: 'Add to library', exact: true }).click()
  await expect(page.getByRole('status')).toContainText('added to your library')
  await expect(bar(page).getByRole('button', { name: /^Status / })).toContainText('Plan to watch')
  await expect(bar(page).getByRole('button', { name: 'Rate' })).toBeVisible()
  await expect(mine(page).getByRole('button', { name: /^Status / })).toContainText('Plan to watch')
})
