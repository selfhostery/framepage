import { expect, test, type Page } from '@playwright/test'
import { SIGNED_OUT, seriesPath } from './env'
import { gotoMovie, signInAs, signInWithForm } from './fixtures'

// German, the third interface language: chosen in the settings and saved in
// the account, found from the browser's language, and the catalog's own texts
// in German (the fake TMDB answers in German). Each test that saves something
// has its own account (ACCOUNT_KEYS in env.ts).

const INTERSTELLAR = 157336
const SPIRITED_AWAY = 129
const SEVERANCE = 95396

const html = (page: Page) => page.locator('html')

test('Deutsch is chosen in the settings, switches the interface, stays after a reload and follows the account', async ({ page, browser }) => {
  const a = await signInAs(page, 'german')
  await page.goto('/settings/preferences')
  // Each language is named in itself.
  await expect(page.getByLabel('Language').locator('option')).toHaveText(['As in the browser (English)', 'English', 'Русский', 'Deutsch'])

  await page.getByLabel('Language').selectOption('de')
  await expect(html(page)).toHaveAttribute('lang', 'de')
  await expect(page.getByRole('heading', { level: 1, name: 'Einstellungen' })).toBeVisible()
  await expect(page.getByLabel('Sprache', { exact: true })).toHaveValue('de')
  await expect(page.getByText('Dunkel', { exact: true })).toBeVisible()
  await expect(page.getByRole('region', { name: 'Sprache & Design' }).getByRole('status')).toHaveText('✓ Gespeichert')

  // Saved in the account, not only in this browser.
  const me = (await (await page.request.get('/api/me')).json()) as { preferences: { locale: string } }
  expect(me.preferences.locale).toBe('de')

  await page.reload()
  await expect(html(page)).toHaveAttribute('lang', 'de')
  await expect(page.getByRole('heading', { level: 1, name: 'Einstellungen' })).toBeVisible()

  // Another device: a browser in English signs in by the form and gets German.
  const other = await browser.newContext({ storageState: SIGNED_OUT, locale: 'en-US' })
  const device = await other.newPage()
  await device.goto('/login')
  await expect(device.getByRole('heading', { name: 'Sign in' })).toBeVisible()
  await signInWithForm(device, a.email, a.password)
  await expect(html(device)).toHaveAttribute('lang', 'de')
  await expect(device.getByRole('heading', { level: 1, name: 'Start' })).toBeVisible()
  await other.close()
})

for (const locale of ['de-DE', 'de-AT', 'de-CH']) {
  test.describe(`a browser in ${locale}`, () => {
    test.use({ locale, storageState: SIGNED_OUT })

    test('shows the sign-in page in German', async ({ page }) => {
      await page.goto('/login')
      await expect(html(page)).toHaveAttribute('lang', 'de')
      await expect(page.getByRole('heading', { name: 'Anmelden' })).toBeVisible()
      await expect(page.getByLabel('Passwort', { exact: true })).toBeVisible()
      await expect(page.getByRole('button', { name: 'Anmelden' })).toBeVisible()
    })
  })
}

test('the catalog is in German: texts from TMDB, dates, numbers, the age rating and the TMDB link', async ({ page }) => {
  await signInAs(page, 'germanCatalog')
  expect((await page.request.patch('/api/me', { data: { locale: 'de' } })).status()).toBe(200)
  // The app takes the account's language (and keeps it in this browser) before the movie opens.
  await page.goto('/')
  await expect(html(page)).toHaveAttribute('lang', 'de')
  const asked: string[] = []
  page.on('request', (r) => {
    if (/\/api\/movies\/[^/?]+\?/.test(r.url())) asked.push(new URL(r.url()).searchParams.get('lang') ?? '')
  })

  await gotoMovie(page, SPIRITED_AWAY)
  await expect(page.getByRole('heading', { level: 1, name: 'Chihiros Reise ins Zauberland' })).toBeVisible()
  await expect(page.getByText('Ein Mädchen arbeitet in einem Badehaus der Geister, um seine Eltern zu retten.')).toBeVisible()
  // The page asks the API in German.
  expect(asked, asked.join(', ')).toEqual(['de'])

  await gotoMovie(page, INTERSTELLAR)
  await expect(page.getByText('Forscher reisen durch ein Wurmloch, um eine neue Heimat zu finden.')).toBeVisible()
  // The German age rating, and the runtime in German.
  const badge = page.getByRole('img', { name: 'Altersfreigabe in Deutschland: 12' })
  await expect(badge).toHaveText('12')
  await expect(page.getByText('2014 · 12 · 2 Std. 49 Min. · Christopher Nolan')).toBeVisible()
  // German nouns keep their capital in a list of jobs.
  await expect(page.getByText('Regie, Drehbuch, Produktion').first()).toBeVisible()
  const card = page.getByRole('complementary', { name: 'Über den Film' })
  await expect(card).toContainText('Erscheinungsdatum')
  await expect(card).toContainText('5. November 2014')
  await expect(card).toContainText('USA, Vereinigtes Königreich')
  await expect(card).toContainText('Englisch')
  await expect(card).toContainText('165 Mio. $')
  await expect(page.getByRole('link', { name: /^TMDB 8,4, / }).first()).toHaveAttribute('href', 'https://www.themoviedb.org/movie/157336?language=de-DE')

  // Adding it: the toast and the status speak German.
  // The longer German label fits the card on a desktop: the arrow stays inside it.
  const mine = page.getByRole('region', { name: 'Meins' })
  for (const width of [1024, 1280]) {
    await page.setViewportSize({ width, height: 800 })
    await expect(mine.getByRole('button', { name: 'Mit anderem Status hinzufügen' })).toBeVisible()
    const card = (await mine.boundingBox())!
    const arrow = (await mine.getByRole('button', { name: 'Mit anderem Status hinzufügen' }).boundingBox())!
    expect(arrow.x + arrow.width, `at ${width}`).toBeLessThanOrEqual(card.x + card.width)
  }
  await mine.getByRole('button', { name: 'Zur Bibliothek hinzufügen' }).click()
  await expect(page.getByText('„Interstellar“ zur Bibliothek hinzugefügt: Will ich sehen')).toBeVisible()
})

test('a series in German: seasons, episodes and their plural forms', async ({ page }) => {
  await signInAs(page, 'germanCatalog')
  expect((await page.request.patch('/api/me', { data: { locale: 'de' } })).status()).toBe(200)
  await page.goto(seriesPath(SEVERANCE))
  await expect(page.getByRole('heading', { level: 1, name: 'Severance' })).toBeVisible()
  await expect(page.getByText('Büroangestellte, deren Erinnerungen in zwei Hälften geteilt sind.')).toBeVisible()
  // The German age rating; one season, one episode and many of them.
  await expect(page.getByText('2022– · 16 · 2 Staffeln · Apple TV+')).toBeVisible()
  await expect(page.getByText('2 Staffeln · 5 Folgen')).toBeVisible()
  const seasons = page.getByRole('region', { name: 'Staffeln' })
  await expect(seasons.getByRole('link', { name: 'Staffel 1 2022 · 3 Folgen' })).toBeVisible()
  await expect(seasons.getByRole('link', { name: 'Specials 2022 · 1 Folge' })).toBeVisible()
})

test('on a phone the season button wraps its German label instead of widening the page', async ({ page }) => {
  await signInAs(page, 'germanSeason')
  expect((await page.request.patch('/api/me', { data: { locale: 'de' } })).status()).toBe(200)
  const fits = () => page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)
  await page.setViewportSize({ width: 390, height: 844 })
  await page.goto(`${seriesPath(SEVERANCE)}/seasons/1`)
  await page.getByRole('button', { name: 'Ganze Staffel gesehen' }).click()
  const unmark = page.getByRole('button', { name: 'Als ungesehen markieren' })
  for (const width of [390, 360]) {
    await page.setViewportSize({ width, height: 844 })
    await expect(unmark).toBeVisible()
    expect(await fits(), `at ${width}`).toBe(true)
  }
  await unmark.click()
  await expect(page.getByRole('button', { name: 'Ganze Staffel gesehen' })).toBeVisible()
  expect(await fits()).toBe(true)
})
