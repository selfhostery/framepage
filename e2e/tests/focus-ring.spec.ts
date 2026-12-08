import { expect, test, type Locator, type Page } from '@playwright/test'
import { gotoMovie } from './fixtures'

// The keyboard focus ring (web/src/index.css, the --focus token): navy in the light
// theme, amber in the dark one, never amber on white. Reached with Tab, so that
// :focus-visible applies as it does for a person.

const NAVY = 'rgb(7, 26, 51)'
const AMBER = 'rgb(255, 185, 31)'

/** Presses Tab until the target has the focus (a page has a few dozen stops at most). */
async function tabTo(page: Page, target: Locator) {
  await page.evaluate(() => (document.activeElement as HTMLElement | null)?.blur())
  for (let i = 0; i < 80; i++) {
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
      await page.goto('/settings')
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
