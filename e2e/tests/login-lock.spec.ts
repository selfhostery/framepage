import { expect, test } from '@playwright/test'
import { SIGNED_OUT, account, newPassword } from './env'
import { signInWithForm } from './fixtures'

// Sign-in protection: five wrong passwords lock the e-mail (the default limit).
//
// ADDRESS BUDGET. The server also counts failed sign-ins per client address,
// with 4 times the e-mail limit (20 by default), and EVERY test of the suite
// comes from the same address (the e2e container). Twenty failures within 15
// minutes would lock sign-in for all tests at once. Failed sign-ins in the
// whole suite, with the limit at its default of 5:
//   - auth.spec.ts: wrong password (1) and the Russian sign-in page (1)
//   - this file: 5 on the "lockout" account (the 6th and later attempts are
//     refused without counting)
//   - accounts.spec.ts: a used reset link (1), the deleted account's sign-in (1)
//     and a blocked account's wrong password (1)
// = 10 of 20. Keep the total well under 20 when adding failed sign-ins; the
// address limit itself is covered by API tests (Go), never by a UI test.
// The administrator's setting is not changed here (nor by security-admin.spec.ts
// for real): the limit is global, so changing it would break the count above.

test.use({ storageState: SIGNED_OUT })

test('five wrong passwords lock sign-in, even for the right password', async ({ page }) => {
  const a = account('lockout')
  await page.goto('/login')
  for (let i = 0; i < 5; i++) {
    await signInWithForm(page, a.email, newPassword())
    await expect(page.getByRole('alert')).toHaveText('Wrong e-mail or password.')
  }

  // The sixth attempt is refused with the right password as well, and says how long to wait.
  await signInWithForm(page, a.email, a.password)
  await expect(page.getByRole('alert')).toHaveText('Too many failed attempts. Try again in 15 min.')
  await expect(page.getByRole('heading', { name: 'Sign in' })).toBeVisible()
  expect((await page.request.get('/api/me')).status()).toBe(401)

  // The same answer from the API, with the wait in seconds.
  const res = await page.request.post('/api/auth/login', { data: { email: a.email, password: a.password } })
  expect(res.status()).toBe(429)
  const retryAfter = Number(res.headers()['retry-after'])
  expect(retryAfter).toBeGreaterThan(14 * 60)
  expect(retryAfter).toBeLessThanOrEqual(15 * 60)
  const body = (await res.json()) as { error: { code: string; retryAfter: number } }
  expect(body.error).toMatchObject({ code: 'too_many_attempts', retryAfter })
})

test('the lock message shows whole minutes, rounded up', async ({ page }) => {
  // Plays the server's answer: a real lock would cost failed attempts from the shared address.
  await page.route('**/api/auth/login', (route) =>
    route.fulfill({
      status: 429,
      headers: { 'Retry-After': '61' },
      json: { error: { code: 'too_many_attempts', message: 'too many failed attempts', retryAfter: 61 } },
    }),
  )
  await page.goto('/login')
  await signInWithForm(page, 'someone@example.com', newPassword())
  await expect(page.getByRole('alert')).toHaveText('Too many failed attempts. Try again in 2 min.')
})

test.describe('in Russian', () => {
  test.use({ locale: 'ru-RU' })

  test('the lock message is in Russian', async ({ page }) => {
    await page.route('**/api/auth/login', (route) =>
      route.fulfill({
        status: 429,
        headers: { 'Retry-After': '900' },
        json: { error: { code: 'too_many_attempts', message: 'too many failed attempts', retryAfter: 900 } },
      }),
    )
    await page.goto('/login')
    await page.getByLabel('Email').fill('someone@example.com')
    await page.getByLabel('Пароль').fill(newPassword())
    await page.getByRole('button', { name: 'Войти' }).click()
    await expect(page.getByRole('alert')).toHaveText('Слишком много неудачных попыток. Попробуйте через 15 мин.')
  })
})
