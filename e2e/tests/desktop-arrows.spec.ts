import { expect, test, type Page } from '@playwright/test'

// Back and forward in the top bar: only in the desktop app's window (Tauri
// marks its pages with window.isTauri; docs/desktop.md), never in a browser.
// Tests start as the shared administrator, who only looks.

test.use({ viewport: { width: 1280, height: 800 } })

const arrow = (page: Page, name: 'Back' | 'Forward') => page.getByRole('banner').getByRole('button', { name, exact: true })

test('a browser has no arrows in the top bar', async ({ page }) => {
  await page.goto('/')
  await expect(page.getByRole('combobox', { name: 'Search movies' })).toBeVisible()
  await expect(arrow(page, 'Back')).toHaveCount(0)
  await expect(arrow(page, 'Forward')).toHaveCount(0)
  expect(await page.evaluate(() => 'isTauri' in window)).toBe(false)
})

// WebView2 has the Navigation API, which tells whether there is a page to go
// to; a web view without it (WebKitGTK) falls back to React Router's own index.
for (const api of ['Navigation API', 'React Router index'] as const) {
  test(`in the desktop app: back and forward left of the search, dimmed with nowhere to go (${api})`, async ({ context }) => {
    // A new tab, so its history starts with the first page.
    const page = await context.newPage()
    await page.addInitScript((withApi) => {
      Object.defineProperty(window, 'isTauri', { value: true })
      if (!withApi) Object.defineProperty(window, 'navigation', { value: undefined })
    }, api === 'Navigation API')
    await page.goto('/')
    const back = arrow(page, 'Back')
    const forward = arrow(page, 'Forward')
    await expect(back).toBeVisible()
    await expect(back).toHaveAttribute('title', 'Back')
    await expect(back).toBeDisabled()
    await expect(forward).toBeDisabled()
    // Left of the search, in its row.
    const [b, f, search] = await Promise.all([back.boundingBox(), forward.boundingBox(), page.getByRole('combobox', { name: 'Search movies' }).boundingBox()])
    expect(b!.x + b!.width).toBeLessThanOrEqual(f!.x + 1)
    expect(f!.x + f!.width).toBeLessThanOrEqual(search!.x)
    expect(Math.abs(b!.y + b!.height / 2 - (search!.y + search!.height / 2))).toBeLessThan(4)
    if (api === 'Navigation API') await page.screenshot({ path: 'test-results/desktop-arrows.png' })

    await page.getByRole('navigation', { name: 'Main navigation' }).getByRole('group', { name: 'Library' }).getByRole('link', { name: 'Movies', exact: true }).click()
    await expect(page).toHaveURL(/\/movies$/)
    await expect(back).toBeEnabled()
    await expect(forward).toBeDisabled()

    await back.click()
    await expect(page).toHaveURL(/\/$/)
    await expect(back).toBeDisabled()
    await expect(forward).toBeEnabled()

    await forward.click()
    await expect(page).toHaveURL(/\/movies$/)
    await expect(forward).toBeDisabled()

    // Back, then somewhere new: nothing is ahead any more.
    await back.click()
    await expect(page).toHaveURL(/\/$/)
    await page.getByRole('navigation', { name: 'Main navigation' }).getByRole('group', { name: 'Library' }).getByRole('link', { name: 'TV Series' }).click()
    await expect(page).toHaveURL(/\/series$/)
    await expect(back).toBeEnabled()
    await expect(forward).toBeDisabled()
    await page.close()
  })
}

test('in the desktop app on a phone-sized window the search keeps its room: no arrows', async ({ context }) => {
  const page = await context.newPage()
  await page.setViewportSize({ width: 390, height: 800 })
  await page.addInitScript(() => Object.defineProperty(window, 'isTauri', { value: true }))
  await page.goto('/')
  await expect(page.getByRole('banner')).toBeVisible()
  await expect(arrow(page, 'Back')).toBeHidden()
  await expect(arrow(page, 'Forward')).toBeHidden()
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(true)
  await page.close()
})

test('in the desktop app the keyboard focus stays on an arrow that reaches the end of the history', async ({ context }) => {
  const page = await context.newPage()
  await page.addInitScript(() => Object.defineProperty(window, 'isTauri', { value: true }))
  await page.goto('/')
  await page.getByRole('navigation', { name: 'Main navigation' }).getByRole('group', { name: 'Library' }).getByRole('link', { name: 'Movies', exact: true }).click()
  await expect(page).toHaveURL(/\/movies$/)
  const back = arrow(page, 'Back')
  await back.focus()
  await page.keyboard.press('Enter')
  await expect(page).toHaveURL(/\/$/)
  // Dimmed, announced as unavailable, and still focused.
  await expect(back).toHaveAttribute('aria-disabled', 'true')
  await expect(back).toBeFocused()
  // Pressed again, it does nothing.
  await page.keyboard.press('Enter')
  await page.waitForTimeout(300)
  await expect(page).toHaveURL(/\/$/)
  await expect(back).toBeFocused()
  await page.close()
})
