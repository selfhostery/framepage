import { expect, test, type Page } from '@playwright/test'

// The administrator sets how many failed attempts lock sign-in. The limit is
// ONE setting for the whole server, shared by every test running in parallel
// (see the address budget in login-lock.spec.ts), so these tests never change
// it for real: they either send values the server refuses, save the value
// that is already set (5), or play the server's answers with page.route.
// What a changed limit does to sign-in is covered by the API tests (Go).

const section = (page: Page) => page.getByRole('region', { name: 'Sign-in protection' })
const field = (page: Page) => section(page).getByLabel('Failed attempts before a lock')
const save = (page: Page) => section(page).getByRole('button', { name: 'Save' })

async function openServerSettings(page: Page) {
  await page.goto('/server')
  await expect(page.getByRole('heading', { level: 1, name: 'Server settings' })).toBeVisible()
  await expect(field(page)).toBeVisible()
}

test('the default is 5, with an explanation that follows what is typed', async ({ page }) => {
  await openServerSettings(page)
  await expect(field(page)).toHaveValue('5')
  await expect(section(page)).toContainText(
    'After 5 failed attempts in a row, sign-in for that e-mail is locked for 15 minutes. One device or network gets at most 20 failed attempts across all e-mails.',
  )
  // The numbers follow what is typed (a valid limit), before anything is saved.
  await field(page).fill('7')
  await expect(section(page)).toContainText('After 7 failed attempts in a row')
  await expect(section(page)).toContainText('at most 28 failed attempts')
  await field(page).fill('99') // not a valid limit: the saved one stays in the hint
  await expect(section(page)).toContainText('After 5 failed attempts in a row')
  await expect(section(page)).toContainText('at most 20 failed attempts')
})

test('saving works against the real server and survives a reload', async ({ page }) => {
  // The value that is already set: the round trip is real, nobody else is affected.
  await openServerSettings(page)
  await save(page).click()
  await expect(section(page).getByRole('status')).toHaveText('✓ Saved')
  await page.reload()
  await expect(field(page)).toHaveValue('5')
})

test('a value out of range is explained and not saved', async ({ page }) => {
  await openServerSettings(page)
  for (const bad of ['2', '21', '5.5']) {
    await field(page).fill(bad)
    await save(page).click()
    await expect(section(page).getByText('Enter a whole number from 3 to 20.')).toBeVisible()
  }
  await field(page).fill('')
  await save(page).click()
  await expect(section(page).getByText('Fill this in.')).toBeVisible()
  await page.reload()
  await expect(field(page)).toHaveValue('5')
})

test('the administrator changes the limit; nothing is sent while typing', async ({ page }) => {
  // A server that holds the setting for this test only.
  let saved = 5
  const puts: unknown[] = []
  await page.route('**/api/admin/security', async (route) => {
    if (route.request().method() === 'PUT') {
      const body = route.request().postDataJSON() as { maxLoginAttempts: number }
      puts.push(body)
      saved = body.maxLoginAttempts
    }
    await route.fulfill({ json: { maxLoginAttempts: saved } })
  })

  await openServerSettings(page)
  await field(page).fill('12')
  await expect(section(page)).toContainText('After 12 failed attempts in a row')
  await page.waitForTimeout(500)
  expect(puts).toEqual([]) // only the button saves

  await save(page).click()
  await expect(section(page).getByRole('status')).toHaveText('✓ Saved')
  expect(puts).toEqual([{ maxLoginAttempts: 12 }])
  await page.reload()
  await expect(field(page)).toHaveValue('12')
  await expect(section(page)).toContainText('at most 48 failed attempts')
})

test('a refusal from the server is shown next to the field', async ({ page }) => {
  await page.route('**/api/admin/security', async (route) => {
    if (route.request().method() === 'PUT') {
      await route.fulfill({
        status: 422,
        json: { error: { code: 'validation_failed', message: 'some fields are invalid', fields: { maxLoginAttempts: 'invalid' } } },
      })
      return
    }
    await route.fulfill({ json: { maxLoginAttempts: 5 } })
  })
  await openServerSettings(page)
  await field(page).fill('8')
  await save(page).click()
  await expect(section(page).getByText('Enter a whole number from 3 to 20.')).toBeVisible()
  await expect(section(page).getByRole('status')).toHaveCount(0)
})

test('when the saved limit cannot be loaded, the section says so and offers to retry', async ({ page }) => {
  let fail = true
  await page.route('**/api/admin/security', (route) =>
    fail
      ? route.fulfill({ status: 500, json: { error: { code: 'internal', message: 'internal server error' } } })
      : route.fulfill({ json: { maxLoginAttempts: 5 } }),
  )
  await page.goto('/server')
  const section = page.getByRole('region', { name: 'Sign-in protection' })
  const retry = section.getByRole('button', { name: 'Try again' })
  await expect(retry).toBeVisible()
  await expect(section.getByRole('alert')).toBeVisible()
  await expect(section.getByRole('spinbutton')).toHaveCount(0)
  fail = false
  await retry.click()
  await expect(section.getByRole('spinbutton')).toHaveValue('5')
})

