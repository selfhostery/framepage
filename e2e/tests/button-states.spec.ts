import { expect, test } from '@playwright/test'
import { account } from './env'

// A ghost button inside a card must show hover and pressed states: its ground
// differs from the card's own ground (the card is `surface`, so a hover of
// `surface` would be invisible). Both themes.

for (const scheme of ['light', 'dark'] as const) {
  test(`ghost buttons in a user card change their ground on hover and press (${scheme})`, async ({ page }) => {
    const a = account('usersList')
    await page.emulateMedia({ colorScheme: scheme })
    await page.goto('/')
    await page.getByRole('navigation', { name: 'Main navigation' }).getByRole('link', { name: 'Users' }).click()
    await page.getByRole('searchbox', { name: 'Search by e-mail or name' }).fill(a.email)
    await expect(page.getByText('1 user', { exact: true })).toBeVisible()
    await page.waitForLoadState('networkidle')
    const card = page.getByRole('list', { name: 'Users' }).getByRole('listitem').filter({ hasText: a.email })
    const button = card.getByRole('button', { name: `Block ${a.email}` })
    await expect(button).toBeVisible()

    const ground = (el: typeof button) => el.evaluate((n) => getComputedStyle(n).backgroundColor)
    const cardGround = await ground(page.getByRole('list', { name: 'Users' })) // the list paints the card ground; the li is transparent
    await page.mouse.move(0, 0)
    await expect.poll(() => ground(button)).toBe('rgba(0, 0, 0, 0)')
    const rest = await ground(button)
    expect(await button.evaluate((n) => getComputedStyle(n).cursor)).toBe('pointer')

    await button.hover()
    await expect.poll(() => ground(button)).not.toBe(rest)
    const hover = await ground(button)
    expect(hover).not.toBe(cardGround)

    await page.mouse.down()
    try {
      await expect.poll(() => ground(button)).not.toBe(hover)
      expect(await ground(button)).not.toBe(cardGround)
      expect(await ground(button)).not.toBe(rest)
    } finally {
      await page.mouse.up()
    }
  })
}
