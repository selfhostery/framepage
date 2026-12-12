import { expect, test } from '@playwright/test'
import { account } from './env'

// A ghost button inside a card must show hover and pressed states: its ground
// differs from the card's own ground (the card is `surface`, so a hover of
// `surface` would be invisible). Both themes.

for (const scheme of ['light', 'dark'] as const) {
  test(`ghost buttons in an account card change their ground on hover and press (${scheme})`, async ({ page }) => {
    const a = account('accountsList')
    await page.emulateMedia({ colorScheme: scheme })
    await page.goto('/')
    await page.getByRole('navigation', { name: 'Main navigation' }).getByRole('link', { name: 'Accounts' }).click()
    await page.getByRole('searchbox', { name: 'Search by e-mail or name' }).fill(a.email)
    await expect(page.getByText('1 account', { exact: true })).toBeVisible()
    await page.waitForLoadState('networkidle')
    const card = page.getByRole('list', { name: 'Accounts' }).getByRole('listitem').filter({ hasText: a.email })
    const button = card.getByRole('button', { name: `Block ${a.email}` })
    await expect(button).toBeVisible()

    const ground = (el: typeof button) => el.evaluate((n) => getComputedStyle(n).backgroundColor)
    // The colour once the 150 ms transition is over: the same value twice, 250 ms apart.
    const settled = async (el: typeof button) => {
      let last = ''
      await expect
        .poll(async () => {
          const now = await ground(el)
          const same = now === last
          last = now
          return same
        }, { intervals: [250] })
        .toBe(true)
      return last
    }
    const cardGround = await ground(page.getByRole('list', { name: 'Accounts' })) // the list paints the card ground; the li is transparent
    await page.mouse.move(0, 0)
    await expect.poll(() => ground(button)).toBe('rgba(0, 0, 0, 0)')
    const rest = await ground(button)
    expect(await button.evaluate((n) => getComputedStyle(n).cursor)).toBe('pointer')

    await button.hover()
    const hover = await settled(button)
    expect(hover).not.toBe(rest)
    expect(hover).not.toBe(cardGround)

    await page.mouse.down()
    try {
      const pressed = await settled(button)
      expect(pressed).not.toBe(hover)
      expect(pressed).not.toBe(cardGround)
      expect(pressed).not.toBe(rest)
    } finally {
      await page.mouse.up()
    }
  })
}
