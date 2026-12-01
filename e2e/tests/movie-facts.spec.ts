import { expect, test, type Page } from '@playwright/test'
import { gotoMovie, signInAs } from './fixtures'

// The facts about a movie in the page's left rail, and its age
// rating in the hero. Interstellar and Inception have facts in the fake TMDB;
// Parasite has none.

const INTERSTELLAR = 157336
const INCEPTION = 27205
const PARASITE = 496243

const facts = (page: Page, name = 'About the movie') => page.getByRole('complementary', { name })
const noOverflow = (page: Page) => page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)

test('the facts card shows what is known about the movie, in English', async ({ page }) => {
  await gotoMovie(page, INTERSTELLAR)
  const card = facts(page)
  await expect(card).toBeVisible()
  // The card has no visible heading, only an accessible name.
  await expect(card.getByRole('heading')).toHaveCount(0)
  const value = (label: string) => card.locator('div', { has: page.getByText(label, { exact: true }) }).last()
  // One date: TMDB's primary release date, no per-country line.
  await expect(value('Release date')).toHaveText('Release dateNovember 5, 2014')
  await expect(value('Countries')).toContainText('United States, United Kingdom')
  await expect(value('Original language')).toContainText('English')
  await expect(value('Studios')).toContainText('Legendary Pictures, Syncopy, Lynda Obst Productions')
  await expect(value('Budget')).toContainText('$165M')
  await expect(value('Box office')).toContainText('$701.7M')
  // The age rating sits in the hero after the year; the old "About" section is gone.
  const badge = page.getByRole('img', { name: 'Age rating in the United States: PG-13' })
  await expect(badge).toHaveText('PG-13')
  await expect(page.getByText('2014 · PG-13 · 2h 49m · Christopher Nolan')).toBeVisible()
  await expect(page.getByRole('region', { name: 'About' })).toHaveCount(0)
})

test('in Russian the card shows the Russian release, and the badge the Russian age rating', async ({ page }) => {
  await signInAs(page, 'factsRussian')
  expect((await page.request.patch('/api/me', { data: { locale: 'ru' } })).status()).toBe(200)
  await gotoMovie(page, INTERSTELLAR)
  const card = facts(page, 'О фильме')
  await expect(card).toContainText('Дата выхода')
  await expect(card).toContainText('5 ноября 2014')
  await expect(card).not.toContainText('в России —')
  await expect(card).toContainText('Страны')
  await expect(card).toContainText('США, Великобритания')
  await expect(card).toContainText('Язык оригинала')
  await expect(card).toContainText('английский')
  await expect(card).toContainText('Студии')
  await expect(card).toContainText('Бюджет')
  await expect(card).toContainText('165 млн $')
  await expect(card).toContainText('Сборы')
  const badge = page.getByRole('img', { name: 'Возрастной рейтинг в России: 12+' })
  await expect(badge).toHaveText('12+')
  await expect(badge).toHaveAttribute('title', 'Возрастной рейтинг в России')

  await gotoMovie(page, INCEPTION)
  await expect(facts(page, 'О фильме')).toContainText('15 июля 2010')
  await expect(page.getByRole('img', { name: 'Возрастной рейтинг в России: 16+' })).toHaveText('16+')
})

test('a movie with only a few facts shows only those rows, and none shows no card and no badge', async ({ page }) => {
  await gotoMovie(page, PARASITE)
  await expect(page.getByRole('heading', { level: 1, name: 'Parasite' })).toBeVisible()
  const card = facts(page)
  // Release date, country and language are known, the money, studios and age rating are not.
  await expect(card).toContainText('May 30, 2019')
  await expect(card).toContainText('South Korea')
  await expect(card).toContainText('Korean')
  for (const label of ['Studios', 'Budget', 'Box office']) await expect(card.getByText(label, { exact: true })).toHaveCount(0)
  await expect(page.getByRole('img', { name: /^Age rating/ })).toHaveCount(0)

  // Nothing at all: no card, and the sections take the whole width.
  await page.route(/\/api\/movies\/[0-9a-z]{10}\?/, async (route) => {
    const res = await route.fetch()
    const m = (await res.json()) as Record<string, unknown>
    await route.fulfill({
      response: res,
      json: { ...m, releaseDate: null, countries: [], originalLanguage: null, companies: [], budget: null, revenue: null, release: null },
    })
  })
  await page.reload()
  await expect(page.getByRole('heading', { level: 1, name: 'Parasite' })).toBeVisible()
  await expect(facts(page)).toHaveCount(0)
})

test('the card sits in the left rail under Mine and Ratings on a wide screen, and last on a narrow one', async ({ page }) => {
  await page.setViewportSize({ width: 1280, height: 900 })
  await gotoMovie(page, INTERSTELLAR)
  const mine = page.getByRole('region', { name: 'Mine' })
  await expect(mine).toBeVisible()
  const ratings = page.getByRole('list', { name: 'Ratings' })
  const wide = { card: (await facts(page).boundingBox())!, mine: (await mine.boundingBox())!, ratings: (await ratings.boundingBox())! }
  // The same column as Mine, below it and the ratings, content-sized, about 260 px wide.
  expect(Math.abs(wide.card.x - wide.mine.x)).toBeLessThan(2)
  expect(wide.card.y).toBeGreaterThanOrEqual(wide.mine.y + wide.mine.height)
  expect(wide.card.y).toBeGreaterThanOrEqual(wide.ratings.y + wide.ratings.height)
  expect(Math.abs(wide.card.width - 260)).toBeLessThan(10)
  expect(wide.card.x + wide.card.width).toBeLessThanOrEqual(1280)
  expect(await noOverflow(page)).toBe(true)

  await page.setViewportSize({ width: 360, height: 800 })
  const hero = page.getByRole('region', { name: 'Interstellar' })
  await expect(facts(page)).toBeVisible()
  const narrow = { hero: (await hero.boundingBox())!, card: (await facts(page).boundingBox())!, mine: (await mine.boundingBox())! }
  expect(narrow.mine.y).toBeGreaterThanOrEqual(narrow.hero.y + narrow.hero.height)
  expect(narrow.card.y).toBeGreaterThanOrEqual(narrow.mine.y + narrow.mine.height)
  expect(narrow.card.x + narrow.card.width).toBeLessThanOrEqual(360)
  expect(await noOverflow(page)).toBe(true)
})
