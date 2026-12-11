import { expect, test, type Page } from '@playwright/test'
import { SIGNED_OUT, newPassword } from './env'
import { signInAs, signInWithForm } from './fixtures'

// The settings in sections: a menu on a computer, a list first on a phone,
// each section at its own address; and Security, where the user changes
// their own password.

const SECTIONS = ['Profile', 'Preferences', 'Tracking', 'Security', 'Media servers', 'API & MCP']
const sectionsMenu = (page: Page) => page.getByRole('navigation', { name: 'Settings sections' })
const noOverflow = (page: Page) => page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)

test.describe('on a computer', () => {
  test('the menu lists the sections; each has its address, the current one is marked, and Back returns', async ({ page }) => {
    await page.goto('/settings')
    await expect(page).toHaveURL('/settings/profile')
    const menu = sectionsMenu(page)
    await expect(menu.getByRole('link')).toHaveText(SECTIONS)
    await expect(menu.getByRole('link', { name: 'Profile' })).toHaveAttribute('aria-current', 'page')
    await expect(menu.locator('[aria-current]')).toHaveCount(1)

    const sections = [
      { name: 'Preferences', path: '/settings/preferences', region: 'Preferences' },
      { name: 'Security', path: '/settings/security', region: 'Change password' },
      { name: 'Media servers', path: '/settings/media', region: 'Media servers' },
      { name: 'API & MCP', path: '/settings/api', region: 'Access tokens' },
    ]
    for (const s of sections) {
      await menu.getByRole('link', { name: s.name }).click()
      await expect(page).toHaveURL(s.path)
      await expect(page.getByRole('region', { name: s.region })).toBeVisible()
      await expect(menu.getByRole('link', { name: s.name })).toHaveAttribute('aria-current', 'page')
      await expect(menu.locator('[aria-current]')).toHaveCount(1)
    }

    // The browser's Back goes through the sections again.
    await page.goBack()
    await expect(page).toHaveURL('/settings/media')
    await expect(menu.getByRole('link', { name: 'Media servers' })).toHaveAttribute('aria-current', 'page')
    await page.goBack()
    await expect(page).toHaveURL('/settings/security')
    await expect(page.getByRole('region', { name: 'Change password' })).toBeVisible()

    // Opened by its address, a section shows at once; an unknown one leads to the settings.
    await page.goto('/settings/api')
    await expect(page.getByRole('region', { name: 'Access tokens' })).toBeVisible()
    await page.goto('/settings/nothing-here')
    await expect(page).toHaveURL('/settings/profile')
  })

  test('the menu works with the keyboard', async ({ page }) => {
    await page.goto('/settings/profile')
    const security = sectionsMenu(page).getByRole('link', { name: 'Security' })
    await security.focus()
    await page.keyboard.press('Enter')
    await expect(page).toHaveURL('/settings/security')
    await expect(security).toHaveAttribute('aria-current', 'page')
    // Tab moves on to the next section.
    await security.focus()
    await page.keyboard.press('Tab')
    await expect(sectionsMenu(page).getByRole('link', { name: 'Media servers' })).toBeFocused()
    await page.keyboard.press('Enter')
    await expect(page).toHaveURL('/settings/media')
  })
})

test('a section keeps what was typed when the window crosses from computer to phone width and back', async ({ page }) => {
  await page.setViewportSize({ width: 1280, height: 800 })
  await page.goto('/settings/profile')
  const name = page.getByLabel('Name', { exact: true })
  await name.fill('Not saved yet')
  await page.setViewportSize({ width: 390, height: 844 })
  await expect(page.getByRole('link', { name: 'Back to Settings' })).toBeVisible()
  await expect(sectionsMenu(page)).toHaveCount(0)
  await expect(name).toHaveValue('Not saved yet')
  await page.setViewportSize({ width: 1280, height: 800 })
  await expect(sectionsMenu(page)).toBeVisible()
  await expect(name).toHaveValue('Not saved yet')
})

test.describe('on a phone', () => {
  test.use({ viewport: { width: 390, height: 844 } })

  test('the list of sections first, a section with a way back, and the browser’s Back', async ({ page }) => {
    await page.goto('/settings')
    await expect(page).toHaveURL('/settings')
    await expect(page.getByRole('heading', { level: 1, name: 'Settings' })).toBeVisible()
    const list = sectionsMenu(page)
    await expect(list.getByRole('link')).toHaveText(SECTIONS)
    await expect(page.getByRole('region', { name: 'Profile' })).toHaveCount(0)
    expect(await noOverflow(page)).toBe(true)

    // A section, and back to the list.
    await list.getByRole('link', { name: 'Security' }).click()
    await expect(page).toHaveURL('/settings/security')
    await expect(page.getByRole('region', { name: 'Change password' })).toBeVisible()
    await expect(sectionsMenu(page)).toHaveCount(0)
    expect(await noOverflow(page)).toBe(true)
    await page.getByRole('link', { name: 'Back to Settings' }).click()
    await expect(page).toHaveURL('/settings')
    await expect(list.getByRole('link', { name: 'Security' })).toBeVisible()

    // The browser's Back from a section returns to the list too.
    await list.getByRole('link', { name: 'Media servers' }).click()
    await expect(page).toHaveURL('/settings/media')
    await expect(page.getByRole('region', { name: 'Media servers' })).toBeVisible()
    await page.goBack()
    await expect(page).toHaveURL('/settings')
    await expect(list).toBeVisible()

    // Opened by its address (as from the bell), the section still leads to the list.
    await page.goto('/settings/api')
    await expect(page.getByRole('region', { name: 'Access tokens' })).toBeVisible()
    await page.getByRole('link', { name: 'Back to Settings' }).click()
    await expect(page).toHaveURL('/settings')
    await expect(list).toBeVisible()

    // A trailing slash is the same section, with the same way back.
    await page.goto('/settings/security/')
    await expect(page.getByRole('region', { name: 'Change password' })).toBeVisible()
    await expect(page.getByRole('link', { name: 'Back to Settings' })).toBeVisible()
  })
})

test.describe('changing the password', () => {
  test.use({ storageState: SIGNED_OUT })

  test('a wrong current password is refused; the new one takes over, other devices are signed out', async ({ page, browser }) => {
    const a = await signInAs(page, 'passwordChange')
    // Another device signed in to the same account.
    const other = await browser.newContext({ storageState: SIGNED_OUT })
    const device = await other.newPage()
    await device.goto('/login')
    await signInWithForm(device, a.email, a.password)
    await expect(device.getByRole('heading', { level: 1, name: 'Home' })).toBeVisible()

    await page.goto('/settings/security')
    const region = page.getByRole('region', { name: 'Change password' })
    const current = region.getByLabel('Current password')
    const fresh = region.getByLabel('New password')
    const repeat = region.getByLabel('Repeat password')
    const submit = region.getByRole('button', { name: 'Change password' })

    // Checked here first: an empty form and a weak password are not sent.
    let sent = 0
    page.on('request', (r) => {
      if (r.url().endsWith('/api/me/password')) sent++
    })
    await submit.click()
    await expect(current).toHaveAccessibleDescription(/Fill this in\./)
    await expect(fresh).toHaveAccessibleDescription(/Fill this in\./)
    await expect(current).toBeFocused()
    await current.fill(a.password)
    const weak = 'a'.repeat(12) // long enough, but only lower-case letters
    await fresh.fill(weak)
    await repeat.fill(weak)
    await submit.click()
    await expect(region.getByText('The password doesn’t meet all the rules below.')).toBeVisible()
    await expect(fresh).toBeFocused()
    await expect(region.getByTestId('password-rules')).toBeVisible()
    expect(sent).toBe(0)

    // A wrong current password: the server says so next to the field.
    const next = newPassword()
    await current.fill(newPassword())
    await fresh.fill(next)
    await repeat.fill(next)
    await submit.click()
    await expect(region.getByText('The current password is wrong.')).toBeVisible()
    await expect(current).toBeFocused()
    await expect(current).toHaveAccessibleDescription(/The current password is wrong\./)

    // The right one: changed, the form is emptied, and this browser stays signed in.
    await current.fill(a.password)
    await submit.click()
    await expect(region.getByRole('status')).toHaveText('✓ Password changed. Your other devices are signed out.')
    await expect(current).toHaveValue('')
    await page.reload()
    await expect(page.getByRole('region', { name: 'Change password' })).toBeVisible()

    // The other device is signed out at its next step.
    await device.reload()
    await expect(device.getByRole('heading', { name: 'Sign in' })).toBeVisible()
    // The old password no longer signs in; the new one does.
    await signInWithForm(device, a.email, a.password)
    await expect(device.getByText('Wrong e-mail or password.')).toBeVisible()
    await signInWithForm(device, a.email, next)
    await expect(device.getByRole('heading', { level: 1, name: 'Home' })).toBeVisible()
    await other.close()
  })
})
