import { expect, test, type Page } from '@playwright/test'
import { signInAs } from './fixtures'
import { TMDB_FAKE_URL, type AccountKey } from './env'

// Settings → Media servers: connecting Plex, the library sync and what is not
// matched. The stand's plex.tv and Plex servers are the fake Plex
// (FRAMEPAGE_PLEX_TV_URL in compose.test.yaml): it allows a sign-in on the
// first check, for its owner account, who owns "Example Home" (three
// libraries) and opens "Example Friend" (one library). Only one test connects
// it (a Plex account belongs to one Framepage user); the others draw answers
// the test makes up.

const JSON_HEADERS = { 'Content-Type': 'application/json' }

/** Signs in and disconnects whatever an earlier run of the test connected. */
async function freshAccount(page: Page, key: AccountKey) {
  await signInAs(page, key)
  const res = await page.request.get('/api/me/media')
  const { accounts } = (await res.json()) as { accounts: { id: number }[] }
  for (const a of accounts) {
    const del = await page.request.delete(`/api/me/media/accounts/${a.id}`, { headers: JSON_HEADERS })
    expect(del.status()).toBe(204)
  }
}

const section = (page: Page) => page.getByRole('region', { name: 'Media servers' })

const NOW = '2026-12-08T09:00:00.000Z'

test.describe('media servers', () => {
  test('connect Plex, see the servers and libraries you can open, sync them, see what is not matched, disconnect', async ({ page }) => {
    await freshAccount(page, 'plexConnect')
    // Solaris loses its year and ids in Plex, so the sync can't tell which
    // Solaris it is; the home video never had ids.
    const fixed = await page.request.post(`${TMDB_FAKE_URL}/fake/plex/match`, {
      data: { server: 'home', key: '6', guid: '', guids: [], year: 0 },
    })
    expect(fixed.status()).toBe(204)
    await page.goto('/settings')
    const s = section(page)
    await expect(s.getByText('Sign-in happens on plex.tv in a new tab.')).toBeVisible()

    // plex.tv's sign-in opens in a new tab; the dialog waits until it is allowed.
    const opened = page.waitForEvent('popup')
    await s.getByRole('button', { name: 'Connect Plex' }).click()
    const tab = await opened
    await expect(tab).toHaveURL(/\/plexapp\/auth#\?clientID=framepage-[0-9a-f]+&code=/)
    await tab.close()
    await expect(page.getByRole('dialog', { name: 'Sign in to Plex' })).toBeHidden()
    await expect(page.getByText('Plex connected.')).toBeVisible()
    // The first sync starts by itself and the settings follow it.
    await expect(s.getByText(/^Last sync /).first()).toBeVisible({ timeout: 20_000 })

    const check = async () => {
      await expect(s.getByRole('heading', { name: 'Plex account owner' })).toBeVisible()
      const servers = s.getByRole('list', { name: 'Servers and libraries you can open' })
      const home = servers.getByRole('listitem', { name: 'Example Home' })
      await expect(home.getByText('Your server')).toBeVisible()
      await expect(home.getByText('http · local address')).toBeVisible()
      await expect(home.getByText(/^Last sync /)).toBeVisible()
      await expect(home.getByRole('list', { name: 'Libraries you can open on Example Home' }).getByRole('listitem')).toHaveText([
        'Family Movies2 movies',
        'Movies8 movies',
        'TV Shows2 series',
      ])
      // Shared with the owner: only the library the friend shares.
      const friend = servers.getByRole('listitem', { name: "Example Friend" })
      await expect(friend.getByText('Shared with you')).toBeVisible()
      await expect(friend.getByRole('list', { name: /Libraries you can open/ }).getByRole('listitem')).toHaveText(['Movies1 movie'])
      await expect(s.getByRole('button', { name: 'Connect Plex' })).toHaveCount(0)
      await expect(s.getByText('2 items in your libraries aren’t matched to the catalog.')).toBeVisible()
    }
    await check()
    // Drawn from Framepage's own data after a reload, too.
    await page.reload()
    await check()

    // "Sync now" asks the server and follows the sync until it ends.
    const asked = page.waitForResponse((r) => r.url().endsWith('/api/me/media/sync') && r.status() === 202)
    await s.getByRole('button', { name: 'Sync now' }).click()
    await asked
    await expect(s.getByRole('button', { name: 'Sync now' })).toBeEnabled({ timeout: 20_000 })
    await expect(s.getByText(/^Last sync /).first()).toBeVisible()

    // What is not matched, by server and library, with why and what to do.
    await s.getByRole('link', { name: 'View' }).click()
    await expect(page).toHaveURL(/\/settings\/media\/unmatched$/)
    await expect(page.getByRole('heading', { level: 1, name: 'Not matched' })).toBeVisible()
    const movies = page.getByRole('region', { name: /^Example Home · Movies/ })
    const items = movies.getByRole('listitem')
    await expect(items).toHaveCount(2)
    await expect(items.nth(0)).toContainText('Framepage Home Video (2019)')
    await expect(items.nth(0)).toContainText('Plex has no ids for it')
    await expect(items.nth(0)).toContainText('/media/movies/Framepage Home Video (2019)/Framepage Home Video.mkv')
    await expect(items.nth(1)).toContainText('Solaris')
    await expect(items.nth(1)).toContainText('No year, 2 candidates: Solaris (1972), Solaris (2002)')
    await expect(items.nth(1)).toContainText('like “Solaris (1972)”')
    await page.getByRole('link', { name: '← Settings' }).click()
    await expect(page).toHaveURL(/\/settings$/)

    await s.getByRole('button', { name: 'Disconnect' }).click()
    const confirm = page.getByRole('dialog', { name: 'Disconnect owner?' })
    await expect(confirm).toContainText('Your list, ratings and watch history stay.')
    await confirm.getByRole('button', { name: 'Disconnect' }).click()
    await expect(page.getByText('Plex disconnected.')).toBeVisible()
    await expect(s.getByRole('button', { name: 'Connect Plex' })).toBeVisible()
    await expect(s.getByRole('heading', { name: 'Plex account owner' })).toHaveCount(0)
  })

  test('what to do about an item without ids depends on whether it is a movie or a series', async ({ page }) => {
    await freshAccount(page, 'plexUnmatchedKinds')
    const item = (id: number, type: 'movie' | 'show', title: string, library: { key: string; title: string }) => ({
      id,
      server: { id: 1, name: 'Example Home' },
      library,
      type,
      title,
      year: 2019,
      file: type === 'movie' ? `/media/${title}.mkv` : null,
      imdbId: null,
      tvdbId: null,
      reason: 'no_ids',
      candidates: [],
    })
    const items = [
      item(1, 'movie', 'Our Holiday', { key: '1', title: 'Movies' }),
      item(2, 'show', 'Backyard Chronicles', { key: '2', title: 'TV Shows' }),
    ]
    await page.route('**/api/me/media', (route) => route.fulfill({ json: { accounts: [], syncing: false, unmatched: 2 } }))
    await page.route('**/api/me/media/unmatched', (route) => route.fulfill({ json: { items, pending: 0 } }))
    await page.goto('/settings/media/unmatched')
    const movie = page.getByRole('region', { name: /^Example Home · Movies/ }).getByRole('listitem')
    await expect(movie).toContainText('Plex has no ids for it')
    await expect(movie).toContainText('Home videos can stay unmatched.')
    const show = page.getByRole('region', { name: /^Example Home · TV Shows/ }).getByRole('listitem')
    await expect(show).toContainText('Plex has no ids for it')
    await expect(show).toContainText('TMDB has no series by this title')
    await expect(show).not.toContainText('Home videos')
  })

  test('problems with a server or the sign-in are shown with what to do', async ({ page }) => {
    await freshAccount(page, 'plexProblems')
    const server = (id: number, name: string, error: string | null, owned = false) => ({
      id,
      kind: 'plex',
      name,
      owned,
      connection: error ? null : { secure: true, type: 'remote' },
      checkedAt: NOW,
      syncedAt: error ? null : NOW,
      error,
      libraries: error ? [] : [{ key: '1', title: 'Films', type: 'movie', items: 1204, syncedAt: NOW }],
    })
    const accounts = [
      {
        id: 1,
        kind: 'plex',
        name: 'cabin',
        link: 'self',
        state: 'accepted',
        linkedAt: NOW,
        checkedAt: NOW,
        syncedAt: NOW,
        error: null,
        servers: [server(11, 'Example Remote', null), server(12, 'Example Cabin', 'address_not_allowed'), server(13, 'Example Garage', 'unreachable', true)],
      },
      { id: 2, kind: 'plex', name: 'old_login', link: 'self', state: 'accepted', linkedAt: NOW, checkedAt: NOW, syncedAt: null, error: 'token_invalid', servers: [] },
    ]
    await page.route('**/api/me/media', (route) => route.fulfill({ json: { accounts, syncing: false, unmatched: 0 } }))
    await page.goto('/settings')
    const s = section(page)

    const servers = s.getByRole('list', { name: 'Servers and libraries you can open' }).first()
    const remote = servers.getByRole('listitem', { name: 'Example Remote' })
    await expect(remote.getByText('https · remote address')).toBeVisible()
    await expect(remote.getByText('1,204 movies')).toBeVisible()
    const cabin = servers.getByRole('listitem', { name: 'Example Cabin' })
    await expect(cabin.getByText('Can’t connect')).toBeVisible()
    await expect(cabin.getByText('This server answers only over plain http on a public address')).toBeVisible()
    await expect(cabin.getByText(/never over the internet/)).toBeVisible()
    await expect(servers.getByRole('listitem', { name: 'Example Garage' }).getByText('The server doesn’t answer')).toBeVisible()
    await expect(s.getByRole('button', { name: 'Check again' })).toBeVisible()

    await expect(s.getByText('Plex sign-in expired')).toBeVisible()
    await expect(s.getByRole('button', { name: 'Sign in again' })).toBeVisible()
  })

  test('the sign-in dialog waits for plex.tv and closes with Escape', async ({ page }) => {
    await freshAccount(page, 'plexDialog')
    await page.route('**/api/me/media/plex/pin', (route) =>
      route.fulfill({ status: 201, json: { id: 'abc', authUrl: 'about:blank', expiresAt: NOW } }),
    )
    let checks = 0
    await page.route('**/api/me/media/plex/pin/abc', (route) => {
      checks++
      return route.fulfill({ json: { state: 'waiting', accountId: null } })
    })
    await page.goto('/settings')
    const connect = section(page).getByRole('button', { name: 'Connect Plex' })
    await connect.focus()
    const opened = page.waitForEvent('popup')
    await page.keyboard.press('Enter')
    await (await opened).close()

    const dialog = page.getByRole('dialog', { name: 'Sign in to Plex' })
    await expect(dialog.getByText('Waiting for you to allow Framepage on plex.tv…')).toBeVisible()
    await expect(dialog.getByRole('link', { name: 'open plex.tv again' })).toBeVisible()
    await dialog.getByRole('button', { name: 'I’ve allowed it' }).click()
    await expect.poll(() => checks).toBeGreaterThan(0)
    await expect(dialog).toBeVisible()

    await page.keyboard.press('Escape')
    await expect(dialog).toBeHidden()
    await expect(connect).toBeFocused()
  })

  test('after the sign-in failed, the old plex.tv page is no longer offered', async ({ page }) => {
    await freshAccount(page, 'plexFailed')
    await page.route('**/api/me/media/plex/pin', (route) =>
      route.fulfill({ status: 201, json: { id: 'abc', authUrl: 'about:blank', expiresAt: NOW } }),
    )
    let answer = { status: 200, json: { state: 'waiting', accountId: null } as object }
    await page.route('**/api/me/media/plex/pin/abc', (route) => route.fulfill(answer))
    await page.goto('/settings')
    const opened = page.waitForEvent('popup')
    await section(page).getByRole('button', { name: 'Connect Plex' }).click()
    await (await opened).close()
    const dialog = page.getByRole('dialog', { name: 'Sign in to Plex' })
    const again = dialog.getByRole('link', { name: 'open plex.tv again' })
    await expect(again).toBeVisible()

    answer = { status: 502, json: { error: { code: 'plex_unavailable', message: 'plex.tv is unavailable' } } }
    await dialog.getByRole('button', { name: 'I’ve allowed it' }).click()
    await expect(dialog.getByRole('alert')).toHaveText('plex.tv doesn’t answer right now. Try again in a minute.')
    await expect(again).toBeHidden()

    answer = { status: 410, json: { error: { code: 'pin_expired', message: 'The sign-in expired' } } }
    await dialog.getByRole('button', { name: 'I’ve allowed it' }).click()
    await expect(dialog.getByRole('button', { name: 'Start again' })).toBeVisible()
    await expect(again).toBeHidden()
  })
})
