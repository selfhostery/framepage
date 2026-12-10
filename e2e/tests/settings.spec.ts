import { expect, test, type Page, type Route } from '@playwright/test'
import { SIGNED_OUT } from './env'
import { signInAs, signInWithForm } from './fixtures'

/** Plays only the saving of the account (PATCH /api/me); reading it (GET) goes to the server. */
const routePatchMe = (page: Page, handler: (route: Route) => unknown) =>
  page.route('**/api/me', (route) => (route.request().method() === 'PATCH' ? handler(route) : route.fallback()))

// Account settings: the name, the language and the theme, stored in the account.
//
// They are per account, so tests that SAVE them never use the shared
// administrator (other tests run with it, in parallel): each one has its own
// account, registered by global.setup.ts (see ACCOUNT_KEYS in env.ts).
// The first block only looks, or plays the server's answers with page.route,
// so it can use the shared administrator.

const html = (page: Page) => page.locator('html')
const menuButton = (page: Page) => page.getByRole('button', { name: /Account menu|Меню аккаунта/ })
// Each section has its own "Saved" note.
const profileSaved = (page: Page) => page.getByRole('region', { name: 'Profile' }).getByRole('status')
const preferencesSaved = (page: Page, name = 'Preferences') => page.getByRole('region', { name }).getByRole('status')
// The radio buttons are hidden behind their labels, so people (and tests) click the label.
const chooseTheme = (page: Page, name: 'System' | 'Light' | 'Dark') => page.getByText(name, { exact: true }).click()
const background = (page: Page) => html(page).evaluate((el) => getComputedStyle(el).backgroundColor)

test.describe('on the shared administrator (nothing is saved)', () => {
  test('the settings open from the account menu', async ({ page }) => {
    await page.goto('/')
    await menuButton(page).click()
    await page.getByRole('menuitem', { name: 'Settings', exact: true }).click()
    // On a computer the settings open on Profile.
    await expect(page).toHaveURL('/settings/profile')
    await expect(page.getByRole('heading', { level: 1, name: 'Settings' })).toBeVisible()
    await expect(page.getByRole('region', { name: 'Profile' })).toBeVisible()
    await expect(page.getByLabel('Name')).toBeVisible()
    await expect(page.getByRole('region', { name: 'Preferences' })).toHaveCount(0)
    await page.getByRole('navigation', { name: 'Settings sections' }).getByRole('link', { name: 'Preferences' }).click()
    await expect(page).toHaveURL('/settings/preferences')
    await expect(page.getByRole('region', { name: 'Preferences' })).toBeVisible()
    await expect(page.getByLabel('Language')).toBeVisible()
    await expect(page.getByRole('radio')).toHaveCount(3)

    // The menu closes after the choice, and the way back is the logo.
    await expect(page.getByRole('menu')).toHaveCount(0)
    await page.getByRole('link', { name: 'Framepage', exact: true }).click()
    await expect(page).toHaveURL('/')
  })

  test('the settings page needs a signed-in user', async ({ browser }) => {
    const context = await browser.newContext({ storageState: SIGNED_OUT })
    const page = await context.newPage()
    await page.goto('/settings')
    await expect(page.getByRole('heading', { name: 'Sign in' })).toBeVisible()
    await expect(page).toHaveURL(/\/login\?next=%2Fsettings$/)
    await context.close()
  })

  test('a name that is too long shows an error next to the field and is not sent', async ({ page }) => {
    let sent = false
    await routePatchMe(page, (route) => {
      sent = true
      return route.abort()
    })
    await page.goto('/settings/profile')
    const name = page.getByLabel('Name')
    const save = page.getByRole('button', { name: 'Save' })
    await expect(save).toBeDisabled()

    await name.fill('a'.repeat(65))
    await save.click()
    await expect(page.getByText('At most 64 characters.')).toBeVisible()
    await expect(name).toBeFocused()
    await expect(name).toHaveAccessibleDescription(/At most 64 characters\./)
    expect(sent).toBe(false)

    // Typing again takes the complaint away.
    await name.fill('a'.repeat(64))
    await expect(page.getByText('At most 64 characters.')).toHaveCount(0)
  })

  test('the complaint of the server about the name is shown next to the field too', async ({ page }) => {
    await routePatchMe(page, (route) =>
      route.fulfill({
        status: 422,
        json: { error: { code: 'validation_failed', message: 'some fields are invalid', fields: { displayName: 'too_long' } } },
      }),
    )
    await page.goto('/settings/profile')
    await page.getByLabel('Name').fill('Anna')
    await page.getByRole('button', { name: 'Save' }).click()
    await expect(page.getByText('At most 64 characters.')).toBeVisible()
    await expect(page.getByRole('alert')).toHaveCount(0)

    await page.getByLabel('Name').fill('Anne')
    await expect(page.getByText('At most 64 characters.')).toHaveCount(0)
  })

  test('if saving the theme fails, the old theme comes back and the error is shown', async ({ page }) => {
    await routePatchMe(page, (route) =>
      route.fulfill({ status: 500, json: { error: { code: 'internal', message: 'internal server error' } } }),
    )
    await page.goto('/settings/preferences')
    await expect(page.getByRole('radio', { name: 'System' })).toBeChecked()

    await chooseTheme(page, 'Dark')
    await expect(page.getByRole('alert')).toHaveText('Something went wrong. Try again.')
    await expect(page.getByRole('radio', { name: 'System' })).toBeChecked()
    await expect(html(page)).not.toHaveAttribute('data-theme')
  })

  test('two choices saved one after another: the newer shows while waiting, and if both fail the saved theme comes back', async ({ page }) => {
    // Hold every save until the test lets it fail.
    const held: Array<() => Promise<void>> = []
    await routePatchMe(page, (route) => {
      held.push(() => route.fulfill({ status: 500, json: { error: { code: 'internal', message: 'internal server error' } } }))
    })
    await page.goto('/settings/preferences')
    await expect(page.getByRole('radio', { name: 'System' })).toBeChecked()

    await chooseTheme(page, 'Dark')
    await chooseTheme(page, 'Light')
    await expect(page.getByRole('radio', { name: 'Light' })).toBeChecked()
    await expect(html(page)).toHaveAttribute('data-theme', 'light')

    // Saves go one after another: let each fail as it arrives.
    for (let i = 0; i < 2; i++) {
      await expect.poll(() => held.length).toBeGreaterThan(0)
      await held.shift()!()
    }
    await expect(page.getByRole('radio', { name: 'System' })).toBeChecked()
    await expect(html(page)).not.toHaveAttribute('data-theme')
  })

  test('a save still waiting in line is not sent after signing out', async ({ page }) => {
    let patches = 0
    const held: Array<() => Promise<void>> = []
    await routePatchMe(page, (route) => {
      patches++
      held.push(() => route.fulfill({ status: 500, json: { error: { code: 'internal', message: 'internal server error' } } }))
    })
    // Sign-out is made up too: the shared administrator session must stay valid.
    await page.route('**/api/auth/logout', (route) => route.fulfill({ status: 204 }))
    await page.goto('/settings/preferences')
    await chooseTheme(page, 'Dark') // sent at once
    await chooseTheme(page, 'Light') // waits in line behind it
    await expect.poll(() => patches).toBe(1)

    await page.getByRole('button', { name: 'Account menu' }).click()
    await page.getByRole('menuitem', { name: 'Sign out' }).click()
    await expect(page.getByRole('heading', { name: 'Sign in' })).toBeVisible()

    await held.shift()!()
    // Give the queued save every chance to go out; it must not.
    await page.waitForTimeout(500)
    expect(patches).toBe(1)
  })

  test('choosing the language the interface already shows saves it in the account', async ({ page }) => {
    let sent: unknown
    await routePatchMe(page, async (route) => {
      sent = route.request().postDataJSON()
      const me = await (await page.request.get('/api/me')).json()
      await route.fulfill({ json: { ...me, preferences: { ...me.preferences, locale: 'en' } } })
    })
    await page.goto('/settings/preferences')
    await expect(page.getByLabel('Language')).toHaveValue('')
    await page.getByLabel('Language').selectOption('en')
    await expect(preferencesSaved(page)).toHaveText('✓ Saved')
    expect(sent).toEqual({ locale: 'en' })
  })

  test('if saving the language fails, the old language comes back', async ({ page }) => {
    await routePatchMe(page, (route) =>
      route.fulfill({ status: 500, json: { error: { code: 'internal', message: 'internal server error' } } }),
    )
    await page.goto('/settings/preferences')
    await page.getByLabel('Language').selectOption('ru')
    await expect(page.getByRole('alert')).toBeVisible()
    await expect(html(page)).toHaveAttribute('lang', 'en')
    await expect(page.getByLabel('Language')).toHaveValue('')
    await expect(page.getByRole('heading', { level: 1, name: 'Settings' })).toBeVisible()
  })
})

test.describe('with their own account', () => {
  test.use({ storageState: SIGNED_OUT })

  test('the name is shown in the account menu, stays after a reload and on another device', async ({ page, browser }) => {
    const a = await signInAs(page, 'name')
    await page.goto('/settings/profile')
    await expect(page.getByLabel('Name')).toHaveValue('')
    await expect(page.getByRole('region', { name: 'Profile' }).getByText(a.email, { exact: true })).toBeVisible()

    await page.getByLabel('Name').fill('  Anna Test  ')
    await page.getByRole('button', { name: 'Save' }).click()
    await expect(profileSaved(page)).toHaveText('✓ Saved')
    await expect(page.getByLabel('Name')).toHaveValue('Anna Test')

    await menuButton(page).click()
    const menu = page.getByRole('menu')
    await expect(menu.getByText('Anna Test', { exact: true })).toBeVisible()
    await expect(menu.getByText(a.email, { exact: true })).toBeVisible()
    await expect(menu.getByText('user', { exact: true })).toBeVisible()
    await expect(page.getByRole('link', { name: 'Server settings' })).toHaveCount(0)
    await page.keyboard.press('Escape')

    await page.reload()
    await expect(page.getByLabel('Name')).toHaveValue('Anna Test')
    await menuButton(page).click()
    await expect(page.getByRole('menu').getByText('Anna Test', { exact: true })).toBeVisible()

    // Another device: a new browser that signs in by the form.
    const other = await browser.newContext({ storageState: SIGNED_OUT })
    const device = await other.newPage()
    await device.goto('/login')
    await signInWithForm(device, a.email, a.password)
    await menuButton(device).click()
    await expect(device.getByRole('menu').getByText('Anna Test', { exact: true })).toBeVisible()
    await other.close()
  })

  test('clearing the name shows the e-mail again', async ({ page }) => {
    const a = await signInAs(page, 'clearName')
    const preset = await page.request.patch('/api/me', { data: { displayName: 'Old Name' } })
    expect(preset.ok()).toBe(true)

    await page.goto('/settings/profile')
    await expect(page.getByLabel('Name')).toHaveValue('Old Name')
    await menuButton(page).click()
    await expect(page.getByRole('menu').getByText('Old Name', { exact: true })).toBeVisible()
    await page.keyboard.press('Escape')

    await page.getByLabel('Name').fill('   ')
    await page.getByRole('button', { name: 'Save' }).click()
    await expect(profileSaved(page)).toHaveText('✓ Saved')
    await expect(page.getByLabel('Name')).toHaveValue('')

    await menuButton(page).click()
    const menu = page.getByRole('menu')
    await expect(menu.getByText(a.email, { exact: true })).toHaveCount(1)
    await expect(menu.getByText('Old Name')).toHaveCount(0)
    await page.reload()
    await menuButton(page).click()
    await expect(page.getByRole('menu').getByText('Old Name')).toHaveCount(0)
  })

  test('the language switches the interface, stays after a reload and follows the account to another device', async ({ page, browser }) => {
    const a = await signInAs(page, 'language')
    await page.goto('/settings/preferences')
    await expect(html(page)).toHaveAttribute('lang', 'en')
    // No language chosen yet: "as in the browser" is its own option.
    await expect(page.getByLabel('Language')).toHaveValue('')
    await expect(page.getByLabel('Language').locator('option:checked')).toHaveText('As in the browser (English)')

    await page.getByLabel('Language').selectOption('ru')
    await expect(html(page)).toHaveAttribute('lang', 'ru')
    await expect(page.getByRole('heading', { level: 1, name: 'Настройки' })).toBeVisible()
    await expect(page.getByLabel('Язык')).toHaveValue('ru')
    await expect(page.getByRole('radio', { name: 'Тёмная' })).toBeVisible()
    await expect(preferencesSaved(page, 'Предпочтения')).toHaveText('✓ Сохранено')

    // Saved in the account, not only in this browser.
    const me = (await (await page.request.get('/api/me')).json()) as { preferences: { locale: string } }
    expect(me.preferences.locale).toBe('ru')

    await page.reload()
    await expect(html(page)).toHaveAttribute('lang', 'ru')
    await expect(page.getByRole('heading', { level: 1, name: 'Настройки' })).toBeVisible()

    // Another device: a new browser in English signs in by the form and gets Russian.
    const other = await browser.newContext({ storageState: SIGNED_OUT, locale: 'en-US' })
    const device = await other.newPage()
    await device.goto('/login')
    await expect(device.getByRole('heading', { name: 'Sign in' })).toBeVisible()
    await signInWithForm(device, a.email, a.password)
    await expect(html(device)).toHaveAttribute('lang', 'ru')
    await expect(device.getByRole('heading', { level: 1, name: 'Мой список' })).toBeVisible()
    await other.close()

    // And back.
    await page.getByLabel('Язык').selectOption('en')
    await expect(html(page)).toHaveAttribute('lang', 'en')
    await expect(page.getByRole('heading', { level: 1, name: 'Settings' })).toBeVisible()
    await expect(preferencesSaved(page)).toHaveText('✓ Saved')
    await page.reload()
    await expect(html(page)).toHaveAttribute('lang', 'en')
  })

  test('the theme is applied at once, stays after a reload and follows the account to another device', async ({ page, browser }) => {
    const a = await signInAs(page, 'theme')
    await page.goto('/settings/preferences')
    await expect(page.getByRole('radio', { name: 'System' })).toBeChecked()
    await expect(html(page)).not.toHaveAttribute('data-theme')

    await chooseTheme(page, 'Dark')
    await expect(html(page)).toHaveAttribute('data-theme', 'dark')
    await expect(preferencesSaved(page)).toHaveText('✓ Saved')
    const me = (await (await page.request.get('/api/me')).json()) as { preferences: { theme: string } }
    expect(me.preferences.theme).toBe('dark')

    await page.reload()
    await expect(page.getByRole('radio', { name: 'Dark' })).toBeChecked()
    await expect(html(page)).toHaveAttribute('data-theme', 'dark')

    // Another device: after signing in by the form, the account's theme is applied and remembered there.
    const other = await browser.newContext({ storageState: SIGNED_OUT })
    const device = await other.newPage()
    await device.goto('/login')
    await expect(html(device)).not.toHaveAttribute('data-theme')
    await signInWithForm(device, a.email, a.password)
    await expect(html(device)).toHaveAttribute('data-theme', 'dark')
    await expect.poll(() => device.evaluate(() => localStorage.getItem('framepage.theme'))).toBe('dark')

    // Signed out, the sign-in page keeps the last theme of this browser.
    await menuButton(device).click()
    await device.getByRole('menuitem', { name: 'Sign out' }).click()
    await expect(device.getByRole('heading', { name: 'Sign in' })).toBeVisible()
    await expect(html(device)).toHaveAttribute('data-theme', 'dark')
    await other.close()

    await chooseTheme(page, 'System')
    await expect(html(page)).not.toHaveAttribute('data-theme')
    await expect(preferencesSaved(page)).toHaveText('✓ Saved')
    await page.reload()
    await expect(page.getByRole('radio', { name: 'System' })).toBeChecked()
  })

  test('the theme changes the colors', async ({ page }) => {
    await signInAs(page, 'colors')
    await page.goto('/settings/preferences')
    // System: no data-theme, and the browser here prefers light.
    await expect(html(page)).not.toHaveAttribute('data-theme')
    const light = await background(page)

    await chooseTheme(page, 'Dark')
    await expect(html(page)).toHaveAttribute('data-theme', 'dark')
    expect(await background(page)).not.toBe(light)

    await chooseTheme(page, 'System')
    await expect(html(page)).not.toHaveAttribute('data-theme')
    expect(await background(page)).toBe(light)
  })

  test.describe('with a dark system theme', () => {
    test.use({ colorScheme: 'dark' })

    test('"System" follows it, "Light" overrides it', async ({ page }) => {
      await signInAs(page, 'systemDark')
      await page.goto('/settings/preferences')
      const dark = await background(page)

      await chooseTheme(page, 'Light')
      await expect(html(page)).toHaveAttribute('data-theme', 'light')
      expect(await background(page)).not.toBe(dark)
      await chooseTheme(page, 'System')
      await expect(html(page)).not.toHaveAttribute('data-theme')
      expect(await background(page)).toBe(dark)
    })
  })
})
