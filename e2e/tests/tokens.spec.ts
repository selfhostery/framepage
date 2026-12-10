import { expect, test, type Page } from '@playwright/test'
import { signInAs } from './fixtures'
import type { AccountKey } from './env'

// Settings → Access tokens. Tokens belong to the account, so every test has its
// own (see ACCOUNT_KEYS in env.ts). Repeated runs on one stand reuse the
// accounts, so a test starts by deleting whatever tokens its account has.
// A token is always read from the page or the API at run time, never written here.

const JSON_HEADERS = { 'Content-Type': 'application/json' }

async function freshAccount(page: Page, key: AccountKey) {
  await signInAs(page, key)
  const res = await page.request.get('/api/me/tokens')
  const { tokens } = (await res.json()) as { tokens: { id: number }[] }
  for (const k of tokens) {
    const del = await page.request.delete(`/api/me/tokens/${k.id}`, { headers: JSON_HEADERS })
    expect(del.status()).toBe(204)
  }
}

const section = (page: Page, name = 'Access tokens') => page.getByRole('region', { name })

/** Opens the form, fills the name and creates the token with the form's defaults unless told otherwise. */
async function createToken(page: Page, name: string, options: { write?: boolean; expiry?: string } = {}) {
  const s = section(page)
  await s.getByRole('button', { name: '+ New token' }).click()
  await s.getByLabel('Name').fill(name)
  if (options.write) await s.getByRole('radio', { name: /Read and change/ }).check()
  if (options.expiry) await s.getByLabel('Expires').selectOption({ label: options.expiry })
  await s.getByRole('button', { name: 'Create token' }).click()
}

const shownToken = async (page: Page) => (await section(page).getByLabel('The token').textContent()) ?? ''

const mcp = (page: Page, token: string) =>
  page.request.post('/mcp', {
    data: { jsonrpc: '2.0', id: 1, method: 'tools/list' },
    headers: { Authorization: `Bearer ${token}`, 'Content-Type': 'application/json', Accept: 'application/json, text/event-stream' },
  })

test.describe('access tokens', () => {
  test('a new account has none, and the screen says what they are for', async ({ page }) => {
    await freshAccount(page, 'tokensEmpty')
    await page.goto('/settings/api')
    const s = section(page)
    await expect(s.getByRole('heading', { level: 2, name: 'Access tokens' })).toBeVisible()
    await expect(s.getByText('No tokens yet.')).toBeVisible()
    await expect(s.getByText(/AI assistant .* through MCP/)).toBeVisible()
    await expect(s.getByRole('list', { name: 'Your tokens' })).toHaveCount(0)
  })

  test('a token with the defaults is shown once, then listed', async ({ page }) => {
    // The test stand is plain http on a host name, where browsers have no clipboard: use a stand-in that remembers the text.
    await page.addInitScript(() => {
      let copied = ''
      Object.defineProperty(navigator, 'clipboard', {
        configurable: true,
        value: { writeText: (text: string) => ((copied = text), Promise.resolve()), readText: () => Promise.resolve(copied) },
      })
    })
    await freshAccount(page, 'tokensCreate')
    await page.goto('/settings/api')
    const s = section(page)
    await s.getByRole('button', { name: '+ New token' }).click()
    // The defaults: read only, 90 days.
    await expect(s.getByRole('radio', { name: /Read only/ })).toBeChecked()
    await expect(s.getByLabel('Expires')).toHaveValue('90')
    await s.getByLabel('Name').fill('  Claude Code on the laptop  ')
    await s.getByRole('button', { name: 'Create token' }).click()

    const box = s.getByRole('group', { name: /Token .Claude Code on the laptop. is ready/ })
    await expect(box).toBeVisible()
    await expect(box).toContainText('It will not be shown again')
    const token = await shownToken(page)
    expect(token).toMatch(/^fpat_\S+$/)

    // Copy puts the token on the clipboard.
    await box.getByRole('button', { name: 'Copy' }).click()
    await expect(box.getByRole('button', { name: /Copied/ })).toBeVisible()
    expect(await page.evaluate(() => navigator.clipboard.readText())).toBe(token)

    // The command carries this address, never the token.
    const command = (await box.locator('pre').textContent()) ?? ''
    expect(command).toContain(`--transport http framepage ${new URL(page.url()).origin}/mcp`)
    expect(command).toContain('read -rs FRAMEPAGE_TOKEN')
    expect(command).toContain('Bearer $FRAMEPAGE_TOKEN')
    expect(command).not.toContain(token)
    await expect(box).toContainText('.mcp.json')

    await box.getByRole('button', { name: 'Done, I copied it' }).click()
    await expect(box).toHaveCount(0)
    await expect(page.locator('body')).not.toContainText(token)

    const row = s.getByRole('listitem').filter({ hasText: 'Claude Code on the laptop' })
    await expect(row).toContainText('Read only')
    await expect(row).toContainText(/expires [A-Z][a-z]{2} \d{1,2}, \d{4}/)
    await expect(row).toContainText('Never used')
    await expect(s.getByText('No tokens yet.')).toHaveCount(0)

    // Nowhere after a reload either.
    await page.reload()
    await expect(section(page).getByRole('listitem').filter({ hasText: 'Claude Code on the laptop' })).toBeVisible()
    expect(await page.content()).not.toContain(token)
  })

  test('read and change, never expiring', async ({ page }) => {
    await freshAccount(page, 'tokensWrite')
    await page.goto('/settings/api')
    await createToken(page, 'Cursor at work', { write: true, expiry: 'Never' })
    // No Clipboard API on a plain http address (as the stand's): Copy falls back to copying the selected token.
    expect(await page.evaluate(() => 'clipboard' in navigator)).toBe(false)
    const token = await shownToken(page)
    await section(page).getByRole('button', { name: 'Copy' }).click()
    await expect(section(page).getByRole('button', { name: /Copied/ })).toBeVisible()
    expect(await page.evaluate(() => window.getSelection()?.toString())).toBe(token)
    await section(page).getByRole('button', { name: 'Done, I copied it' }).click()
    const row = section(page).getByRole('listitem').filter({ hasText: 'Cursor at work' })
    await expect(row).toContainText('Read and change')
    await expect(row).toContainText('never expires')
    const { tokens } = (await (await page.request.get('/api/me/tokens')).json()) as { tokens: { scopes: string[]; expiresAt: string | null }[] }
    expect(tokens[0].scopes).toEqual(['read', 'write'])
    expect(tokens[0].expiresAt).toBeNull()
  })

  test('the name is required and at most 100 characters', async ({ page }) => {
    await freshAccount(page, 'tokensValidation')
    await page.goto('/settings/api')
    const s = section(page)
    await s.getByRole('button', { name: '+ New token' }).click()
    const name = s.getByLabel('Name')

    await s.getByRole('button', { name: 'Create token' }).click()
    await expect(s.getByText('Fill this in.')).toBeVisible()
    await expect(name).toBeFocused()
    await name.fill('   ')
    await s.getByRole('button', { name: 'Create token' }).click()
    await expect(s.getByText('Fill this in.')).toBeVisible()

    await name.fill('a'.repeat(101))
    await s.getByRole('button', { name: 'Create token' }).click()
    await expect(s.getByText('At most 100 characters.')).toBeVisible()
    await expect(name).toHaveAccessibleDescription(/At most 100 characters\./)

    // Typing again takes the complaint away; 100 is fine.
    await name.fill('a'.repeat(100))
    await expect(s.getByText('At most 100 characters.')).toHaveCount(0)
    await s.getByRole('button', { name: 'Create token' }).click()
    await expect(s.getByRole('button', { name: 'Done, I copied it' })).toBeVisible()
  })

  test('the server’s complaint about the name shows at the field', async ({ page }) => {
    await freshAccount(page, 'tokensServerError')
    await page.route('**/api/me/tokens', (route) =>
      route.request().method() === 'POST'
        ? route.fulfill({ status: 422, json: { error: { code: 'validation_failed', message: 'some fields are invalid', fields: { name: 'too_long' } } } })
        : route.continue(),
    )
    await page.goto('/settings/api')
    await createToken(page, 'Something')
    await expect(section(page).getByText('At most 100 characters.')).toBeVisible()
  })

  test('the token works at /mcp, and using it is shown in the list', async ({ page }) => {
    await freshAccount(page, 'tokensWorks')
    await page.goto('/settings/api')
    await createToken(page, 'Works')
    const token = await shownToken(page)
    await section(page).getByRole('button', { name: 'Done, I copied it' }).click()

    const res = await mcp(page, token)
    expect(res.status(), await res.text()).toBe(200)
    const body = (await res.json()) as { result: { tools: unknown[] } }
    expect(body.result.tools).toHaveLength(3)

    await page.reload()
    const row = section(page).getByRole('listitem').filter({ hasText: 'Works' })
    await expect(row).toContainText(/last used/)
    await expect(row).not.toContainText('Never used')
  })

  test('deleting asks first, then the token stops working', async ({ page }) => {
    await freshAccount(page, 'tokensRevoke')
    await page.goto('/settings/api')
    await createToken(page, 'Short lived')
    const token = await shownToken(page)
    await section(page).getByRole('button', { name: 'Done, I copied it' }).click()
    const s = section(page)
    const del = s.getByRole('button', { name: /Delete token .Short lived./ })

    await del.click()
    const dialog = page.getByRole('dialog', { name: /Revoke .Short lived.\?/ })
    await expect(dialog).toContainText('Assistants using it stop working at once.')
    await dialog.getByRole('button', { name: 'Cancel' }).click()
    await expect(dialog).toHaveCount(0)
    await expect(del).toBeVisible()
    expect((await mcp(page, token)).status()).toBe(200)

    await del.click()
    await page.getByRole('dialog').getByRole('button', { name: 'Revoke' }).click()
    await expect(s.getByText('Short lived')).toHaveCount(0)
    await expect(s.getByText('No tokens yet.')).toBeVisible()
    expect((await mcp(page, token)).status()).toBe(401)
  })

  test('an expired token is marked', async ({ page }) => {
    await page.route('**/api/me/tokens', (route) =>
      route.fulfill({
        json: {
          tokens: [
            { id: 1, name: 'Old one', scopes: ['read'], createdAt: '2026-01-02T10:00:00.000Z', expiresAt: '2026-02-01T10:00:00.000Z', lastUsedAt: null, expired: true },
          ],
        },
      }),
    )
    await page.goto('/settings/api')
    const row = section(page).getByRole('listitem').filter({ hasText: 'Old one' })
    await expect(row.getByText('Expired', { exact: true })).toBeVisible()
    await expect(row).toContainText('expired Feb 1, 2026')
  })

  test('the screen speaks Russian when the account does', async ({ page }) => {
    await freshAccount(page, 'tokensRussian')
    // The language is saved in the account and the account is reused: start from English.
    expect((await page.request.patch('/api/me', { data: { locale: 'en' } })).status()).toBe(200)
    await page.goto('/settings/preferences')
    await page.getByLabel('Language').selectOption('ru')
    await page.getByRole('navigation', { name: 'Разделы настроек' }).getByRole('link', { name: 'API и MCP' }).click()
    const s = section(page, 'Токены доступа')
    await expect(s.getByRole('heading', { level: 2, name: 'Токены доступа' })).toBeVisible()
    await expect(s.getByText('Токенов пока нет.')).toBeVisible()
    await s.getByRole('button', { name: '+ Новый токен' }).click()
    await expect(s.getByLabel('Название')).toBeVisible()
    await expect(s.getByRole('radio', { name: /Только смотреть/ })).toBeChecked()
    await expect(s.getByLabel('Срок действия')).toBeVisible()
    await s.getByLabel('Название').fill('Ноутбук')
    await s.getByRole('button', { name: 'Создать токен' }).click()
    await expect(s.getByText(/Скопируйте его сейчас/)).toBeVisible()
    await s.getByRole('button', { name: 'Готово, скопировал' }).click()
    await expect(s.getByRole('listitem').filter({ hasText: 'Ноутбук' })).toContainText('Ещё не использован')
    await expect(s.getByRole('button', { name: 'Удалить токен «Ноутбук»' })).toBeVisible()
  })

  test('the 26th token is refused with a clear message', async ({ page }) => {
    await freshAccount(page, 'tokensLimit')
    for (let i = 1; i <= 25; i++) {
      const res = await page.request.post('/api/me/tokens', { data: { name: `Token ${i}`, scopes: ['read'], expiresInDays: 30 } })
      expect(res.status(), await res.text()).toBe(201)
    }
    await page.goto('/settings/api')
    await createToken(page, 'One too many')
    await expect(section(page).getByRole('alert')).toContainText('25 access tokens already')
    await expect(section(page).getByRole('alert')).toContainText('Delete an old one first')
  })
})
