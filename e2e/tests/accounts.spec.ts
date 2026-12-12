import { expect, test, type Page } from '@playwright/test'
import { ADMIN, account, newPassword, type AccountKey } from './env'
import { signInAs, signInWithForm } from './fixtures'

// The administrator's list of accounts: a password reset link and deleting an
// account. Tests start as the shared administrator; every test works on an
// account of its own (env.ts), since a reset or a deletion changes it for good.

/** Opens Accounts from the navigation and narrows the list to one account. */
async function openAccounts(page: Page, email: string) {
  await page.goto('/')
  await page.getByRole('navigation', { name: 'Main navigation' }).getByRole('link', { name: 'Accounts' }).click()
  await expect(page).toHaveURL(/\/accounts$/)
  await expect(page.getByRole('heading', { level: 1, name: 'Accounts' })).toBeVisible()
  await page.getByRole('searchbox', { name: 'Search by e-mail or name' }).fill(email)
  await expect(page.getByText('1 account', { exact: true })).toBeVisible()
}

const row = (page: Page, email: string) => page.getByRole('list', { name: 'Accounts' }).getByRole('listitem').filter({ hasText: email })

test('the list shows every account with its dates, and the administrator can’t delete themselves', async ({ page }) => {
  const a = account('accountsList')
  await openAccounts(page, a.email)
  const r = row(page, a.email)
  await expect(r).toContainText('Joined')
  await expect(r).toContainText('last signed in')
  await expect(r).toContainText('0 titles in the library')
  await expect(r.getByRole('button', { name: `Delete ${a.email}` })).toBeEnabled()

  await page.getByRole('searchbox', { name: 'Search by e-mail or name' }).fill(ADMIN.email)
  const me = row(page, ADMIN.email)
  await expect(me).toContainText('Administrator')
  await expect(me).toContainText('You')
  await expect(me).toContainText('You can’t delete your own account.')
  await expect(me.getByRole('button', { name: `Delete ${ADMIN.email}` })).toBeDisabled()

  await page.getByRole('searchbox', { name: 'Search by e-mail or name' }).fill('nobody-like-this')
  await expect(page.getByText('No one matches the search.')).toBeVisible()
})

test('a reset link: the user sets a new password, is signed out everywhere and signs in with it', async ({ page, browser }) => {
  const key: AccountKey = 'accountsReset'
  // The user is signed in on another device; the reset must end that session.
  const device = await browser.newContext({ storageState: { cookies: [], origins: [] } })
  const devicePage = await device.newPage()
  const a = await signInAs(devicePage, key)
  await devicePage.goto('/')
  await expect(devicePage.getByRole('navigation', { name: 'Main navigation' })).toBeVisible()

  // The administrator makes the link and copies it. The test stand is plain
  // http on a host name, where browsers have no clipboard: use a stand-in that
  // remembers the text.
  await page.addInitScript(() => {
    let copied = ''
    Object.defineProperty(navigator, 'clipboard', {
      configurable: true,
      value: { writeText: (text: string) => ((copied = text), Promise.resolve()), readText: () => Promise.resolve(copied) },
    })
  })
  await openAccounts(page, a.email)
  await row(page, a.email).getByRole('button', { name: `Reset the password of ${a.email}` }).click()
  const dialog = page.getByRole('dialog', { name: `New password for ${a.email}` })
  await expect(dialog).toContainText('A link made earlier stops working.')
  await dialog.getByRole('button', { name: 'Make a link' }).click()
  await expect(dialog).toContainText('The link is shown only now.')
  const link = (await dialog.getByLabel('Password reset link').textContent()) ?? ''
  expect(link).toMatch(/\/reset-password#[\w-]{40,}$/)
  await dialog.getByRole('button', { name: 'Copy' }).click()
  await expect(dialog.getByRole('button', { name: '✓ Copied' })).toBeVisible()
  expect(await page.evaluate(() => navigator.clipboard.readText())).toBe(link)
  await dialog.getByRole('button', { name: 'Done' }).click()
  await expect(dialog).toBeHidden()

  // The user opens it signed out, on a fresh browser.
  const visitor = await browser.newContext({ storageState: { cookies: [], origins: [] } })
  const v = await visitor.newPage()
  await v.goto(link)
  await expect(v.getByRole('heading', { name: 'Set a new password' })).toBeVisible()
  await expect(v.getByText(`For ${a.email}`)).toBeVisible()
  // The usual password rules.
  await v.getByLabel('New password').fill('short')
  await v.getByLabel('Repeat password').fill('short')
  await v.getByRole('button', { name: 'Save the password' }).click()
  await expect(v.getByLabel('New password')).toBeFocused()
  const fresh = newPassword()
  await v.getByLabel('New password').fill(fresh)
  await v.getByLabel('Repeat password').fill(fresh)
  await v.getByRole('button', { name: 'Save the password' }).click()
  await expect(v.getByRole('heading', { name: 'Password changed' })).toBeVisible()

  // Signed out on the other device.
  await devicePage.reload()
  await expect(devicePage.getByRole('heading', { name: 'Sign in' })).toBeVisible()
  await device.close()

  // Signing in with the new password works.
  await v.getByRole('link', { name: 'Sign in' }).click()
  await signInWithForm(v, a.email, fresh)
  await expect(v.getByRole('navigation', { name: 'Main navigation' })).toBeVisible()

  // The link works once. (A link that doesn't work counts as a failed sign-in
  // from this address: see the budget in login-lock.spec.ts.)
  await v.goto(link)
  await expect(v.getByRole('heading', { name: 'This link doesn’t work' })).toBeVisible()
  await visitor.close()
})

test('deleting an account asks first, then the account is gone', async ({ page, browser }) => {
  const a = account('accountsDelete')
  await openAccounts(page, a.email)
  const del = row(page, a.email).getByRole('button', { name: `Delete ${a.email}` })

  // Cancel keeps it.
  await del.click()
  const ask = page.getByRole('dialog', { name: `Delete ${a.email}?` })
  await expect(ask).toContainText('This can’t be undone.')
  await ask.getByRole('button', { name: 'Cancel' }).click()
  await expect(ask).toBeHidden()
  await expect(row(page, a.email)).toBeVisible()

  await del.click()
  await ask.getByRole('button', { name: 'Delete account' }).click()
  await expect(page.getByText(`${a.email} is deleted`)).toBeVisible()
  await expect(page.getByText('No one matches the search.')).toBeVisible()

  // Its sign-in no longer works (one failed sign-in: see the budget in login-lock.spec.ts).
  const visitor = await browser.newContext({ storageState: { cookies: [], origins: [] } })
  const v = await visitor.newPage()
  await v.goto('/login')
  await signInWithForm(v, a.email, a.password)
  await expect(v.getByRole('alert')).toHaveText('Wrong e-mail or password.')
  await visitor.close()
})

test('blocking asks first, signs the user out, and the sign-in says so only with the right password; unblocking lets them in', async ({ page, browser }) => {
  const key: AccountKey = 'accountsBlock'
  // The user is signed in in another browser.
  const device = await browser.newContext({ storageState: { cookies: [], origins: [] } })
  const devicePage = await device.newPage()
  const a = await signInAs(devicePage, key)
  await devicePage.goto('/')
  await expect(devicePage.getByRole('navigation', { name: 'Main navigation' })).toBeVisible()

  await openAccounts(page, a.email)
  // An administrator has no Block button.
  await page.getByRole('searchbox', { name: 'Search by e-mail or name' }).fill(ADMIN.email)
  await expect(row(page, ADMIN.email)).toBeVisible()
  await expect(row(page, ADMIN.email).getByRole('button', { name: /^Block / })).toHaveCount(0)
  await page.getByRole('searchbox', { name: 'Search by e-mail or name' }).fill(a.email)
  await expect(page.getByText('1 account', { exact: true })).toBeVisible()

  // Cancel keeps the account as it was.
  const block = row(page, a.email).getByRole('button', { name: `Block ${a.email}` })
  await block.click()
  const ask = page.getByRole('dialog', { name: `Block ${a.email}?` })
  await expect(ask).toContainText('The library, ratings and history are kept.')
  await ask.getByRole('button', { name: 'Cancel' }).click()
  await expect(ask).toBeHidden()
  await expect(block).toBeFocused()
  await expect(row(page, a.email)).not.toContainText('Blocked')

  await block.click()
  await ask.getByRole('button', { name: 'Block account' }).click()
  await expect(page.getByText(`${a.email} is blocked`)).toBeVisible()
  await expect(row(page, a.email)).toContainText('Blocked')
  await expect(row(page, a.email)).toContainText('blocked ')
  await expect(row(page, a.email).getByRole('button', { name: `Unblock ${a.email}` })).toBeVisible()

  // The user's next action sends them to sign in.
  await devicePage.reload()
  await expect(devicePage.getByRole('heading', { name: 'Sign in' })).toBeVisible()

  // A wrong password gets the usual answer; the right one says the account is blocked.
  await signInWithForm(devicePage, a.email, newPassword())
  await expect(devicePage.getByRole('alert')).toHaveText('Wrong e-mail or password.')
  await signInWithForm(devicePage, a.email, a.password)
  await expect(devicePage.getByRole('alert')).toHaveText('Your account is blocked. Contact the administrator.')
  await expect(devicePage.getByRole('heading', { name: 'Sign in' })).toBeVisible()

  // Unblocking: the same sign-in works.
  await row(page, a.email).getByRole('button', { name: `Unblock ${a.email}` }).click()
  await expect(page.getByText(`${a.email} is unblocked`)).toBeVisible()
  await expect(row(page, a.email)).not.toContainText('Blocked')
  await signInWithForm(devicePage, a.email, a.password)
  await expect(devicePage.getByRole('navigation', { name: 'Main navigation' })).toBeVisible()
  await device.close()
})

test.describe('on a phone, in Russian', () => {
  test.use({ locale: 'ru-RU' })

  test('no horizontal scrolling at 390 px on the accounts page, the row buttons wrap and the dialog fits', async ({ page }) => {
    const a = account('accountsList')
    await page.setViewportSize({ width: 390, height: 844 })
    await page.goto('/accounts')
    await expect(page.getByRole('heading', { level: 1, name: 'Аккаунты' })).toBeVisible()
    await page.getByRole('searchbox', { name: 'Поиск по e-mail или имени' }).fill(a.email)
    const r = page.getByRole('list', { name: 'Аккаунты' }).getByRole('listitem').filter({ hasText: a.email })
    await expect(r.getByRole('button', { name: `Удалить ${a.email}` })).toBeVisible()
    const fits = () => page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)
    expect(await fits()).toBe(true)
    // Every button stays inside its card.
    const card = (await r.boundingBox())!
    for (const b of await r.getByRole('button').all()) {
      const box = (await b.boundingBox())!
      expect(box.x + box.width).toBeLessThanOrEqual(card.x + card.width + 0.5)
    }
    await r.getByRole('button', { name: `Заблокировать ${a.email}` }).click()
    const dialog = page.getByRole('dialog')
    await expect(dialog).toBeVisible()
    expect(await fits()).toBe(true)
    const d = (await dialog.boundingBox())!
    expect(d.x).toBeGreaterThanOrEqual(0)
    expect(d.x + d.width).toBeLessThanOrEqual(390)
  })
})
