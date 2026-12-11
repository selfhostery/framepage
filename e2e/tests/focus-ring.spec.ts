import { expect, test, type Locator, type Page } from '@playwright/test'
import { movieId, seriesPath } from './env'
import { gotoMovie, signInAs } from './fixtures'

// The keyboard focus ring (web/src/index.css, the --focus token): navy in the light
// theme, amber in the dark one, never amber on white. Reached with Tab, so that
// :focus-visible applies as it does for a person.

const NAVY = 'rgb(7, 26, 51)'
const AMBER = 'rgb(255, 185, 31)'

/** Presses Tab until the target has the focus (a page has a few dozen stops at most). */
async function tabTo(page: Page, target: Locator) {
  await page.evaluate(() => (document.activeElement as HTMLElement | null)?.blur())
  for (let i = 0; i < 150; i++) {
    await page.keyboard.press('Tab')
    if (await target.evaluate((el) => el === document.activeElement)) return
  }
  throw new Error('the keyboard never reached the element')
}

const outline = (el: Locator) =>
  el.evaluate((node) => {
    const s = getComputedStyle(node)
    return { color: s.outlineColor, width: s.outlineWidth, style: s.outlineStyle }
  })

for (const [scheme, color] of [['light', NAVY], ['dark', AMBER]] as const) {
  test.describe(`${scheme} theme`, () => {
    test.beforeEach(async ({ page }) => {
      await page.emulateMedia({ colorScheme: scheme })
    })

    test('a fold-away, a link and a button have a 2 px ring in the theme colour', async ({ page }) => {
      await page.goto('/catalog')
      const summary = page.getByText('How the catalog is refreshed')
      await expect(summary).toBeVisible()
      const link = page.getByRole('link').first()
      const button = page.getByRole('button', { name: /Account menu/ })
      for (const target of [link, summary, button]) {
        await tabTo(page, target)
        expect(await outline(target)).toEqual({ color, width: '2px', style: 'solid' })
      }
    })

    test('a text field shows its ring as a border and a halo of the theme colour', async ({ page }) => {
      await page.goto('/settings/profile')
      const field = page.getByLabel('Name')
      await expect(field).toBeVisible()
      await tabTo(page, field)
      const look = await field.evaluate((el) => {
        const s = getComputedStyle(el)
        return { border: s.borderTopColor, shadow: s.boxShadow }
      })
      expect(look.border).toBe(color)
      expect(look.shadow).not.toBe('none')
    })
  })
}

test('on the navy movie hero the ring is amber also in the light theme', async ({ page }) => {
  await page.emulateMedia({ colorScheme: 'light' })
  await gotoMovie(page, 329865)
  const hero = page.locator('.bg-brand').first()
  const target = hero.getByRole('button').first()
  await expect(target).toBeVisible()
  await tabTo(page, target)
  expect((await outline(target)).color).toBe(AMBER)
})

/** The ring of whatever has the focus now. */
const activeOutline = (page: Page) =>
  page.evaluate(() => {
    const s = getComputedStyle(document.activeElement as Element)
    return { color: s.outlineColor, width: s.outlineWidth }
  })

test('the poster picker, opened from the navy hero, has the navy ring in the light theme', async ({ page }) => {
  await page.emulateMedia({ colorScheme: 'light' })
  await signInAs(page, 'focusRing')
  const added = await page.request.post('/api/library?lang=en', { data: { id: movieId(157336), status: 'planning' } })
  expect(added.status(), await added.text()).toBeLessThan(300)
  await gotoMovie(page, 157336)
  await page.getByRole('button', { name: 'Change poster' }).click()
  const dialog = page.getByRole('dialog')
  await expect(dialog).toBeVisible()
  // The posters load after the dialog opens; until then Close is its only control.
  await expect(dialog.getByRole('button', { name: 'View full poster' }).first()).toBeVisible()
  await page.keyboard.press('Tab')
  expect(await dialog.evaluate((d) => d.contains(document.activeElement))).toBe(true)
  expect((await activeOutline(page)).color).toBe(NAVY)
})

test('the toast is dark in the light theme and its ring is amber', async ({ page }) => {
  await page.emulateMedia({ colorScheme: 'light' })
  await signInAs(page, 'focusRing')
  const res = await page.request.post('/api/library?lang=en', { data: { id: movieId(496243), status: 'planning' } })
  expect(res.status(), await res.text()).toBeLessThan(300)
  await gotoMovie(page, 496243)
  await page.getByRole('region', { name: 'Mine' }).getByRole('button', { name: 'Remove from library' }).click()
  const undo = page.getByRole('status').getByRole('button', { name: 'Undo' })
  await expect(undo).toBeVisible()
  await tabTo(page, undo)
  expect((await outline(undo)).color).toBe(AMBER)
})

test('the trailer player is on a dark ground and its ring is amber in the light theme', async ({ page }) => {
  await page.emulateMedia({ colorScheme: 'light' })
  await page.route('**/*youtube-nocookie.com/**', (route) => route.abort())
  await gotoMovie(page, 157336)
  await page.getByRole('button', { name: 'Watch the trailer' }).click()
  const dialog = page.getByRole('dialog')
  await expect(dialog).toBeVisible()
  await page.keyboard.press('Tab')
  expect(await dialog.evaluate((d) => d.contains(document.activeElement))).toBe(true)
  expect((await activeOutline(page)).color).toBe(AMBER)
})

test('the theme chips keep a gap between the selected chip and the light ring', async ({ page }) => {
  await page.emulateMedia({ colorScheme: 'light' })
  await page.goto('/settings/preferences')
  const radio = page.getByRole('radio').first()
  await expect(radio).toBeAttached()
  await tabTo(page, radio)
  const chip = await radio.locator('xpath=..').evaluate((n) => {
    const s = getComputedStyle(n)
    return { color: s.outlineColor, width: s.outlineWidth, offset: s.outlineOffset }
  })
  expect(chip).toEqual({ color: NAVY, width: '2px', offset: '2px' })
})

// Inside a box that clips (overflow) the ring is drawn inward, so it is not cut off.
for (const scheme of ['light', 'dark'] as const) {
  test(`${scheme} theme: season tabs and rating cards draw the ring inward`, async ({ page }) => {
    await page.emulateMedia({ colorScheme: scheme })
    const offset = (el: Locator) => el.evaluate((n) => parseFloat(getComputedStyle(n).outlineOffset))

    await page.goto(`${seriesPath(63)}/seasons/1`)
    const tab = page.getByRole('navigation', { name: 'Seasons' }).getByRole('link').first()
    await tabTo(page, tab)
    expect(await offset(tab)).toBeLessThan(0)

    await gotoMovie(page, 157336)
    const card = page.getByRole('link', { name: /^TMDB \d/ })
    await tabTo(page, card)
    expect(await offset(card)).toBeLessThan(0)
  })
}
