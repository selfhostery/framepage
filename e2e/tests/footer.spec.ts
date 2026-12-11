import { expect, test, type Locator, type Page } from '@playwright/test'
import { SIGNED_OUT, seriesPath } from './env'
import { gotoMovie, signInAs } from './fixtures'

// The footer (DESIGN.md, Footer): "Powered by Framepage" with the server's
// version, and TMDB's attribution, always (their data stays in the catalog even
// without a key). Here the key is set (global.setup.ts); the footer without a
// key and after deleting it are in tmdb-key.spec.ts.

const INTERSTELLAR = 157336
const SEVERANCE = 95396
const NOTICE = 'This product uses the TMDB API but is not endorsed or certified by TMDB.'

const footer = (page: Page) => page.getByRole('contentinfo')

async function serverVersion(page: Page): Promise<string> {
  const res = await page.request.get('/api/health')
  return ((await res.json()) as { version: string }).version
}

async function expectPoweredBy(f: Locator) {
  const link = f.getByRole('link', { name: 'Powered by Framepage' })
  await expect(link).toHaveAttribute('href', 'https://github.com/selfhostery/framepage')
  await expect(link).toHaveAttribute('target', '_blank')
  await expect(link).toHaveAttribute('rel', 'noopener noreferrer')
}

async function expectTMDB(f: Locator) {
  const link = f.getByRole('link', { name: 'The Movie Database (TMDB)' })
  await expect(link).toHaveAttribute('href', 'https://www.themoviedb.org')
  await expect(link).toHaveAttribute('rel', 'noopener noreferrer')
  await expect(link.getByRole('img')).toBeVisible()
  await expect(f.getByText(NOTICE)).toBeVisible()
}

test('every page ends with Powered by Framepage, the version and TMDB’s attribution', async ({ page }) => {
  const version = await serverVersion(page)
  await page.goto('/')
  await expect(page.getByRole('heading', { level: 1, name: 'Home' })).toBeVisible()
  const f = footer(page)
  await expectPoweredBy(f)
  await expect(f).toContainText(`Version ${version}`)
  await expectTMDB(f)

  // The same footer on another page; it sits under the content, not fixed.
  await gotoMovie(page, INTERSTELLAR)
  await expect(page.getByRole('heading', { level: 1, name: 'Interstellar' })).toBeVisible()
  await expectTMDB(footer(page))
  expect(await f.evaluate((el) => getComputedStyle(el).position)).toBe('static')
})

test('a regular user sees the same footer', async ({ page }) => {
  await signInAs(page, 'footerUser')
  const version = await serverVersion(page)
  await page.goto('/')
  const f = footer(page)
  await expectPoweredBy(f)
  await expect(f).toContainText(`Version ${version}`)
  await expectTMDB(f)
})

test.describe('signed out', () => {
  test.use({ storageState: SIGNED_OUT })

  test('the sign-in page has the footer too, without the version', async ({ page }) => {
    await page.goto('/login')
    await expect(page.getByRole('heading', { name: 'Sign in' })).toBeVisible()
    const f = footer(page)
    await expectPoweredBy(f)
    await expectTMDB(f)
    await expect(f).not.toContainText('Version')
  })

  test.describe('in Russian', () => {
    test.use({ locale: 'ru-RU' })

    test('the footer is in Russian', async ({ page }) => {
      await page.goto('/login')
      const f = footer(page)
      await expect(f.getByRole('link', { name: 'Работает на Framepage' })).toBeVisible()
      await expect(f.getByText('Этот продукт использует API TMDB, но не одобрен и не сертифицирован TMDB.')).toBeVisible()
    })
  })
})

test('on a short page the footer sits at the bottom, also on a phone', async ({ page }) => {
  await signInAs(page, 'footerUser') // its library stays empty: a short page
  for (const width of [390, 1280]) {
    await page.setViewportSize({ width, height: 844 })
    await page.goto('/movies')
    await expect(page.getByRole('heading', { name: 'Your library is empty' })).toBeVisible()
    const f = (await footer(page).boundingBox())!
    expect(f.y + f.height, `${width}: the footer ends where the window does`).toBeGreaterThanOrEqual(843)
    expect(await page.evaluate(() => document.documentElement.scrollHeight), `${width}: nothing to scroll`).toBeLessThanOrEqual(844)
    if (width === 390) {
      const bar = (await page.getByRole('navigation', { name: 'Quick navigation' }).boundingBox())!
      const link = (await footer(page).getByRole('link', { name: 'Powered by Framepage' }).boundingBox())!
      expect(link.y + link.height, 'its last line is above the bottom bar').toBeLessThanOrEqual(bar.y)
      expect(bar.y - (link.y + link.height), 'and close to it').toBeLessThan(80)
    }
  }
})

test('on a phone the footer is not hidden behind the bottom bar or the action bar', async ({ page }) => {
  await page.setViewportSize({ width: 390, height: 844 })
  const pages = [
    { open: () => page.goto('/movies'), bar: null },
    { open: () => gotoMovie(page, INTERSTELLAR), bar: 'My movie' },
    { open: () => page.goto(seriesPath(SEVERANCE)), bar: 'My series' },
  ]
  for (const { open, bar } of pages) {
    await open()
    await expect(footer(page).getByText(NOTICE)).toBeVisible()
    if (bar) await expect(page.getByRole('toolbar', { name: bar })).toBeVisible()
    // Only the page's usual space between the content and the footer: no extra room for the bar there.
    // The page ends with its last visible part: no empty spacer after it.
    const gap = await page.evaluate(() => {
      const root = document.querySelector('main > *')!
      const parts = [...root.children].filter((el) => el.getAttribute('aria-hidden') !== 'true' && el.getBoundingClientRect().height > 0)
      return root.getBoundingClientRect().bottom - Math.max(...parts.map((el) => el.getBoundingClientRect().bottom))
    })
    expect(gap, 'empty space at the end of the page').toBeLessThan(8)
    await page.evaluate(() => window.scrollTo(0, document.documentElement.scrollHeight))
    // Whatever is fixed at the bottom (the bottom bar, and the movie's action bar above it).
    const covered = await page.evaluate(() =>
      Math.min(
        ...[...document.querySelectorAll('nav, [role="toolbar"]')]
          .filter((el) => getComputedStyle(el).position === 'fixed' && el.getBoundingClientRect().height > 0)
          .map((el) => el.getBoundingClientRect().top),
      ),
    )
    expect(covered).toBeLessThan(844) // something is fixed there
    const link = (await footer(page).getByRole('link', { name: 'Powered by Framepage' }).boundingBox())!
    expect(link.y + link.height, 'the last line of the footer is above the bars').toBeLessThanOrEqual(covered)
  }
  // Both links are easy to tap (DESIGN.md: 44 px).
  for (const name of ['Powered by Framepage', 'The Movie Database (TMDB)']) {
    const b = (await footer(page).getByRole('link', { name }).boundingBox())!
    expect(b.height, name).toBeGreaterThanOrEqual(44)
  }
})
