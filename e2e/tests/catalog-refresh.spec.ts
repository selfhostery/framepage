import { expect, test, type Page } from '@playwright/test'
import { movieId, seriesPath } from './env'

// The catalog refresh as the administrator sees it: the panel above the Catalog
// tabs and the "refresh now" button on a row. Tests start as the shared
// administrator (global.setup.ts). The panel's answers are made up with
// page.route, so a test doesn't depend on what the shared catalog holds.

const status = {
  keySet: true,
  running: false,
  dueNow: 12,
  dueIn24Hours: 140,
  dueIn7Days: 820,
  failed: 0,
  lastRound: null as unknown,
}

async function panelAnswers(page: Page, answer: Record<string, unknown>) {
  await page.route('**/api/admin/refresh', (route) => route.fulfill({ json: { ...status, ...answer } }))
}

test('the panel shows what is due and the last round', async ({ page }) => {
  await panelAnswers(page, {
    failed: 3,
    lastRound: { startedAt: '2026-12-07T14:05:00Z', finishedAt: '2026-12-07T14:07:00Z', refreshed: 37, failed: 3, stoppedBy: null },
  })
  await page.goto('/catalog')
  const panel = page.getByRole('region', { name: 'Catalog refresh' })
  await expect(panel).toContainText('Due now: 12 · next 24 hours: 140 · next 7 days: 820')
  await expect(panel).toContainText(/Last round: .+ — 37 refreshed, 3 failed/)
  await expect(panel).toContainText('3 titles failed their last refresh; their rows say why.')
  await expect(panel.getByRole('button', { name: 'Run now' })).toBeEnabled()
  // The panel is on every tab.
  await page.goto('/catalog/series')
  await expect(page.getByRole('region', { name: 'Catalog refresh' })).toBeVisible()
  await page.goto('/catalog/people')
  await expect(page.getByRole('region', { name: 'Catalog refresh' })).toBeVisible()
})

test('the panel says how the catalog is refreshed, folded away at first', async ({ page }) => {
  await page.goto('/catalog')
  const panel = page.getByRole('region', { name: 'Catalog refresh' })
  const text = panel.getByText('Other series (between seasons, announced, in production): weekly.')
  await expect(text).toBeHidden()
  await panel.getByText('How the catalog is refreshed').click()
  await expect(text).toBeVisible()
})

test('Run now starts a round and the panel follows it', async ({ page }) => {
  let running = false
  let runs = 0
  await page.route('**/api/admin/refresh/run', (route) => {
    runs++
    running = true
    return route.fulfill({ status: 202, json: { ...status, running: false } })
  })
  await page.route('**/api/admin/refresh', (route) => route.fulfill({ json: { ...status, running } }))
  await page.goto('/catalog')
  const panel = page.getByRole('region', { name: 'Catalog refresh' })
  await expect(panel).not.toContainText('Refreshing…')
  await panel.getByRole('button', { name: 'Run now' }).click()
  await expect(page.getByText('The refresh has started')).toBeVisible()
  expect(runs).toBe(1)
  // The next ask shows the round running, and Run now waits.
  await expect(panel).toContainText('Refreshing…', { timeout: 10_000 })
  await expect(panel.getByRole('button', { name: 'Run now' })).toBeDisabled()
  // It is over: the panel finds out by itself.
  running = false
  await expect(panel).not.toContainText('Refreshing…', { timeout: 10_000 })
  await expect(panel.getByRole('button', { name: 'Run now' })).toBeEnabled()
})

test('without a TMDB key movies and series are paused, books and manga go on', async ({ page }) => {
  await panelAnswers(page, {
    keySet: false,
    lastRound: { startedAt: '2026-12-07T14:05:00Z', finishedAt: '2026-12-07T14:07:00Z', refreshed: 3, failed: 0, stoppedBy: null },
  })
  await page.goto('/catalog')
  const panel = page.getByRole('region', { name: 'Catalog refresh' })
  await expect(panel).toContainText('Movies and series are paused: there is no TMDB key. Books and manga are refreshed all the same.')
  await expect(panel).toContainText('3 refreshed')
  await expect(panel.getByRole('button', { name: 'Run now' })).toBeEnabled()
  await panel.getByRole('link', { name: 'Server settings →' }).click()
  await expect(page.getByRole('heading', { level: 1, name: 'Server settings' })).toBeVisible()
})

test('a round stopped by TMDB says why', async ({ page }) => {
  await panelAnswers(page, {
    lastRound: { startedAt: '2026-12-07T14:05:00Z', finishedAt: '2026-12-07T14:07:00Z', refreshed: 5, failed: 1, stoppedBy: 'tmdb_rate_limited' },
  })
  await page.goto('/catalog')
  const panel = page.getByRole('region', { name: 'Catalog refresh' })
  await expect(panel).toContainText('Stopped: TMDB asked to slow down. The next round tries again.')
  await expect(panel.getByRole('link', { name: 'Server settings →' })).toHaveCount(0)
})

test('a round that stopped books says Open Library is in trouble', async ({ page }) => {
  await panelAnswers(page, {
    lastRound: { startedAt: '2026-12-07T14:05:00Z', finishedAt: '2026-12-07T14:07:00Z', refreshed: 5, failed: 0, stoppedBy: 'openlibrary_unavailable' },
  })
  await page.goto('/catalog')
  const panel = page.getByRole('region', { name: 'Catalog refresh' })
  await expect(panel).toContainText('Books stopped: Open Library isn’t answering. The next round tries again.')
})

test('a rejected key links to server settings', async ({ page }) => {
  await panelAnswers(page, {
    lastRound: { startedAt: '2026-12-07T14:05:00Z', finishedAt: '2026-12-07T14:05:01Z', refreshed: 0, failed: 1, stoppedBy: 'tmdb_key_rejected' },
  })
  await page.goto('/catalog')
  const panel = page.getByRole('region', { name: 'Catalog refresh' })
  await expect(panel).toContainText('Stopped: TMDB doesn’t accept the key.')
  await expect(panel.getByRole('link', { name: 'Server settings →' })).toBeVisible()
})

test('a running round is shown as since its start', async ({ page }) => {
  await panelAnswers(page, {
    running: true,
    lastRound: { startedAt: '2026-12-07T14:05:00Z', finishedAt: null, refreshed: 4, failed: 0, stoppedBy: null },
  })
  await page.goto('/catalog')
  const panel = page.getByRole('region', { name: 'Catalog refresh' })
  await expect(panel).toContainText(/Last round: since .+ — 4 refreshed, 0 failed/)
  await expect(panel).toContainText('Refreshing…')
})

// A movie of the shared catalog, found through the search.
async function openRow(page: Page) {
  const opened = await page.request.get(`/api/movies/${movieId(329865)}?lang=en`)
  expect(opened.status(), await opened.text()).toBe(200)
  await page.goto('/catalog')
  // The filtered answer must be in before the row is used: it would replace a later mock.
  const filtered = page.waitForResponse((r) => r.url().includes('/api/admin/catalog?') && r.url().includes('q=arrival'))
  await page.getByRole('searchbox', { name: 'Search the catalog' }).fill('arrival')
  await filtered
  const row =page.getByRole('list', { name: 'Catalog' }).getByRole('listitem').filter({ hasText: 'Arrival' })
  await expect(row).toHaveCount(1)
  return row
}

test('a row shows when the title is refreshed next, and refreshes it on demand', async ({ page }) => {
  const row = await openRow(page)
  await expect(row).toContainText('Next:')
  await row.getByRole('button', { name: 'Refresh from TMDB now' }).click()
  // The answer replaces the row: refreshed today, the next time in the future.
  await expect(row).toContainText('Updated')
  await expect(row).not.toContainText('Not found on TMDB')
  await expect(row).toContainText(/Next: (today|tomorrow|[A-Z][a-z]{2} \d)/)
  await expect(row.getByRole('button', { name: 'Refresh from TMDB now' })).toBeEnabled()
})

test('a title TMDB no longer has shows the error in its row', async ({ page }) => {
  const row = await openRow(page)
  // The row as the server sends it, with the error and a time already past.
  const rows = await page.request.get('/api/admin/catalog?lang=en&q=arrival&offset=0&limit=1')
  const first = (await rows.json()).items[0]
  const failed = { ...first, refreshError: { code: 'not_found', at: '2026-12-05T10:00:00Z' }, nextRefreshAt: '2020-01-01T00:00:00Z' }
  await page.route('**/api/admin/catalog/*/refresh?*', (route) => route.fulfill({ json: failed }))
  await row.getByRole('button', { name: 'Refresh from TMDB now' }).click()
  await expect(row).toContainText('⚠ Not found on TMDB (')
  await expect(row).toContainText('Next: due now')
  await expect(row).not.toContainText('Updated')
})

test('the refresh button keeps its place when the row carries an error', async ({ page }) => {
  await page.setViewportSize({ width: 1280, height: 800 })
  const row = await openRow(page)
  const button = row.getByRole('button', { name: 'Refresh from TMDB now' })
  const before = await button.boundingBox()
  const rows = await page.request.get('/api/admin/catalog?lang=en&q=arrival&offset=0&limit=1')
  const first = (await rows.json()).items[0]
  const failed = { ...first, refreshError: { code: 'not_found', at: '2026-12-05T10:00:00Z' }, nextRefreshAt: '2020-01-01T00:00:00Z' }
  await page.route('**/api/admin/catalog/*/refresh?*', (route) => route.fulfill({ json: failed }))
  await button.click()
  await expect(row).toContainText('⚠ Not found on TMDB (')
  const after = await button.boundingBox()
  expect(after?.x).toBe(before?.x)
})

test('trouble with TMDB is a message and the row stays as it was', async ({ page }) => {
  const row = await openRow(page)
  const before = await row.innerText()
  await page.route('**/api/admin/catalog/*/refresh?*', (route) =>
    route.fulfill({ status: 429, json: { error: { code: 'tmdb_rate_limited', message: 'TMDB asks to slow down' } } }),
  )
  await row.getByRole('button', { name: 'Refresh from TMDB now' }).click()
  await expect(page.getByText('TMDB asks to slow down. Try again in a minute.')).toBeVisible()
  expect(await row.innerText()).toBe(before)
  await expect(row.getByRole('button', { name: 'Refresh from TMDB now' })).toBeEnabled()
})

test('TMDB not answering is told without a word about saving a key', async ({ page }) => {
  const row = await openRow(page)
  await page.route('**/api/admin/catalog/*/refresh?*', (route) =>
    route.fulfill({ status: 502, json: { error: { code: 'tmdb_unavailable', message: 'TMDB is not responding' } } }),
  )
  await row.getByRole('button', { name: 'Refresh from TMDB now' }).click()
  const toast = page.getByRole('status').filter({ hasText: 'TMDB isn’t responding right now. Try again in a minute.' })
  await expect(toast).toBeVisible()
  await expect(toast).not.toContainText('key')
})

test('a series row has the button too', async ({ page }) => {
  const opened = await page.request.get(`/api/series/${seriesPath(1429).split('/').pop()}?lang=en`)
  expect(opened.status(), await opened.text()).toBe(200)
  await page.goto('/catalog/series')
  await expect(page.getByRole('list', { name: 'Catalog' }).getByRole('listitem').first().getByRole('button', { name: 'Refresh from TMDB now' })).toBeVisible()
})

test('the phone keeps the row and the panel inside the screen', async ({ page }) => {
  await page.setViewportSize({ width: 390, height: 800 })
  await panelAnswers(page, { failed: 1, lastRound: { startedAt: '2026-12-07T14:05:00Z', finishedAt: '2026-12-07T14:07:00Z', refreshed: 5, failed: 1, stoppedBy: 'tmdb_unavailable' } })
  const row = await openRow(page)
  await expect(row.getByRole('button', { name: 'Refresh from TMDB now' })).toBeVisible()
  // The title keeps the width of the row; the dates go under it.
  const title = await row.getByRole('link', { name: 'Arrival' }).boundingBox()
  expect(title?.width ?? 0).toBeGreaterThan(150)
  const dates = await row.getByText(/^Added/).boundingBox()
  expect(dates?.y ?? 0).toBeGreaterThan((title?.y ?? 0) + (title?.height ?? 0))
  const wide = await page.evaluate(() => document.documentElement.scrollWidth > window.innerWidth)
  expect(wide).toBe(false)
})
