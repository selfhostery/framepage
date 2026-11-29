import { expect, test as setup } from '@playwright/test'
import { mkdir, writeFile } from 'node:fs/promises'
import { dirname } from 'node:path'
import { ADMIN, ADMIN_STATE } from './env'
import { fillAccountForm, signInWithForm } from './fixtures'

// Runs once, before the other tests. The stand starts ONE fresh server per run,
// so this is the real first run: the administrator is created through the first-run
// screen, and the signed-in session is saved for every test that needs one
// (they start with it, see playwright.config.ts). Tests that need a visitor
// who is not signed in say so with `test.use({ storageState: SIGNED_OUT })`.

setup('first run: create the administrator and keep the session', async ({ page }) => {
  await page.goto('/')
  const setupForm = page.getByRole('heading', { name: 'Create the administrator' })
  const signInForm = page.getByRole('heading', { name: 'Sign in' })
  await expect(setupForm.or(signInForm)).toBeVisible()

  if (await setupForm.isVisible()) {
    await fillAccountForm(page, ADMIN.email, ADMIN.password)
    await page.getByRole('button', { name: 'Create and sign in' }).click()
  } else {
    // Not a fresh server (a stand that was reused): sign in as the same administrator.
    await signInWithForm(page, ADMIN.email, ADMIN.password)
  }
  await expect(page.getByRole('heading', { level: 1, name: 'Framepage' })).toBeVisible()

  // Only the cookies: the page's own storage (language, theme) must not leak into other tests.
  const { cookies } = await page.context().storageState()
  await mkdir(dirname(ADMIN_STATE), { recursive: true })
  await writeFile(ADMIN_STATE, JSON.stringify({ cookies, origins: [] }))
})
