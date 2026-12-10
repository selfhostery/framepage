import { expect, test, type Page } from '@playwright/test'
import { gotoMovie, signInAs, startOwnSession } from './fixtures'
import { ADMIN, TMDB_FAKE_URL, account, movieId, seriesPath, type AccountKey } from './env'

// Settings → Media servers: connecting Plex, the library sync and what is not
// matched. The stand's plex.tv and Plex servers are the fake Plex
// (FRAMEPAGE_PLEX_TV_URL in compose.test.yaml): it allows a sign-in on the
// first check, for its owner account, who owns "Example Home" (three
// libraries) and opens "Example Friend" (one library). Only one test connects
// it (a Plex account belongs to one Framepage user); the others draw answers
// the test makes up.

const JSON_HEADERS = { 'Content-Type': 'application/json' }

/** Signs in and disconnects the Plex accounts the user connected (an administrator's links stay: only an answer changes them). */
async function freshAccount(page: Page, key: AccountKey) {
  await signInAs(page, key)
  const res = await page.request.get('/api/me/media')
  const { accounts } = (await res.json()) as { accounts: { id: number; link: string }[] }
  for (const a of accounts.filter((a) => a.link === 'self')) {
    const del = await page.request.delete(`/api/me/media/accounts/${a.id}`, { headers: JSON_HEADERS })
    expect(del.status()).toBe(204)
  }
}

const section = (page: Page) => page.getByRole('region', { name: 'Media servers' })

const NOW = '2026-12-08T09:00:00.000Z'

test.describe('media servers', () => {
  // The tests that connect the fake Plex share one Plex account, so none runs beside another.
  test.describe.configure({ mode: 'serial' })

  test('connect Plex, see the servers and libraries you can open, sync them, see what is not matched, disconnect', async ({ page }) => {
    await freshAccount(page, 'plexConnect')
    // Solaris loses its year and ids in Plex, so the sync can't tell which
    // Solaris it is; the home video never had ids.
    const fixed = await page.request.post(`${TMDB_FAKE_URL}/fake/plex/match`, {
      data: { server: 'home', key: '6', guid: '', guids: [], year: 0 },
    })
    expect(fixed.status()).toBe(204)
    await page.goto('/settings/media')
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
    await expect(page.getByRole('heading', { level: 2, name: 'Not matched' })).toBeVisible()
    await expect(page.getByRole('heading', { level: 3, name: /^Example Home · Movies/ })).toBeVisible()
    await expect(page.getByRole('navigation', { name: 'Settings sections' }).getByRole('link', { name: 'Media servers' })).toHaveAttribute('aria-current', 'page')
    const movies = page.getByRole('region', { name: /^Example Home · Movies/ })
    const items = movies.getByRole('listitem')
    await expect(items).toHaveCount(2)
    await expect(items.nth(0)).toContainText('Framepage Home Video (2019)')
    await expect(items.nth(0)).toContainText('Plex has no ids for it')
    await expect(items.nth(0)).toContainText('/media/movies/Framepage Home Video (2019)/Framepage Home Video.mkv')
    await expect(items.nth(1)).toContainText('Solaris')
    await expect(items.nth(1)).toContainText('No year, 2 candidates: Solaris (1972), Solaris (2002)')
    await expect(items.nth(1)).toContainText('like “Solaris (1972)”')
    await page.getByRole('link', { name: '← Media servers' }).click()
    await expect(page).toHaveURL(/\/settings\/media$/)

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
        firstRead: null,
        error: null,
        servers: [server(11, 'Example Remote', null), server(12, 'Example Cabin', 'address_not_allowed'), server(13, 'Example Garage', 'unreachable', true)],
      },
      { id: 2, kind: 'plex', name: 'old_login', link: 'self', state: 'accepted', linkedAt: NOW, checkedAt: NOW, syncedAt: null, firstRead: null, error: 'token_invalid', servers: [] },
    ]
    await page.route('**/api/me/media', (route) => route.fulfill({ json: { accounts, syncing: false, unmatched: 0 } }))
    await page.goto('/settings/media')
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
    await page.goto('/settings/media')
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
    await page.goto('/settings/media')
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

  // "On your server" (the Mine card and My list). These connect the fake Plex too, so they
  // never run beside the test above: the tests of this file run one after another.
  const ARRIVAL = 329865 // on Example Home
  const INCEPTION = 27205 // on Example Home
  const ALADDIN = 812 // on no server
  const PARASITE = 496243 // on Example Friend
  const SEVERANCE = 95396 // a series on Example Home

  /** Signs the account in to the fake Plex (it allows the PIN on the first check) and waits for the first sync. */
  async function connectPlex(page: Page) {
    // A Plex nobody used: what earlier tests played would come as the first connection's suggestions.
    expect((await page.request.post(`${TMDB_FAKE_URL}/fake/plex/forget`, { data: {} })).status()).toBe(204)
    const pin = await page.request.post('/api/me/media/plex/pin', { headers: JSON_HEADERS })
    expect(pin.status()).toBe(201)
    const { id } = (await pin.json()) as { id: string }
    const linked = await page.request.post(`/api/me/media/plex/pin/${id}`, { headers: JSON_HEADERS })
    expect(((await linked.json()) as { state: string }).state).toBe('linked')
    await untilSynced(page)
  }

  async function untilSynced(page: Page) {
    await expect
      .poll(
        async () => {
          const body = (await (await page.request.get('/api/me/media')).json()) as { syncing: boolean; accounts: { syncedAt: string | null }[] }
          return !body.syncing && body.accounts[0]?.syncedAt != null
        },
        { timeout: 30_000 },
      )
      .toBe(true)
  }

  async function syncAgain(page: Page) {
    const asked = await page.request.post('/api/me/media/sync', { headers: JSON_HEADERS })
    expect(asked.status()).toBe(202)
    await untilSynced(page)
  }

  async function addToList(page: Page, tmdbId: number, status: string, series = false) {
    const id = series ? seriesPath(tmdbId).replace('/series/', '') : movieId(tmdbId)
    const res = await page.request.post('/api/list?lang=en', { data: { id, status }, headers: JSON_HEADERS })
    expect([200, 201, 409]).toContain(res.status())
  }

  const mineOf = (page: Page) => page.getByRole('region', { name: 'Mine' })

  test('a title on your server says so, opens in Plex, and a title elsewhere or an unknown one does not', async ({ page, context }) => {
    await freshAccount(page, 'plexBadge')
    await connectPlex(page)

    await gotoMovie(page, ARRIVAL)
    const link = mineOf(page).getByRole('link', { name: /^On your server/ })
    await expect(link).toBeVisible()
    // The address opens the item on the owner's server in Plex's web app, in a new tab.
    await expect(link).toHaveAttribute('href', /\/plexapp\/desktop\/#!\/server\/[0-9a-f]+\/details\?key=%2Flibrary%2Fmetadata%2F1$/)
    await expect(link).toHaveAttribute('target', '_blank')
    await expect(link).toHaveAccessibleName('On your server (opens “Example Home” in the Plex web app, in a new tab)')
    const opened = context.waitForEvent('page')
    await link.click()
    await expect(await opened).toHaveURL(/\/plexapp\/desktop\/#!\/server\//)

    // Not in the list yet or in it: the label is there either way, above the status.
    await expect(mineOf(page).getByText('This movie isn’t in your list.')).toBeVisible()
    await addToList(page, ARRIVAL, 'planning')
    await page.reload()
    await expect(mineOf(page).getByRole('link', { name: /^On your server/ })).toBeVisible()
    await expect(mineOf(page).getByRole('button', { name: /Plan to watch/ })).toBeVisible()
    // Removing it from the list: the focus goes to "Add to my list", not to the label above it.
    const remove = mineOf(page).getByRole('button', { name: 'Remove from my list' })
    await remove.focus()
    await page.keyboard.press('Enter')
    await expect(remove).toHaveCount(0)
    await expect(mineOf(page).getByRole('button', { name: 'Add to my list', exact: true })).toBeFocused()
    await addToList(page, ARRIVAL, 'planning')
    await page.reload()

    // A movie that is on none of the user's servers has no label.
    await gotoMovie(page, ALADDIN)
    await expect(mineOf(page).getByText('This movie isn’t in your list.')).toBeVisible()
    await expect(mineOf(page).getByText('On your server')).toHaveCount(0)

    // A series is on a server as a whole.
    await page.goto(seriesPath(SEVERANCE))
    await expect(mineOf(page).getByRole('link', { name: /^On your server/ })).toHaveAttribute('href', /\/details\?key=%2Flibrary%2Fmetadata%2F17$/)

    // The phone: the label fits the card, and the page doesn't scroll sideways.
    await page.setViewportSize({ width: 375, height: 812 })
    await gotoMovie(page, ARRIVAL)
    await expect(mineOf(page).getByRole('link', { name: /^On your server/ })).toBeVisible()
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(true)
    // The dark theme.
    await page.emulateMedia({ colorScheme: 'dark' })
    await expect(mineOf(page).getByRole('link', { name: /^On your server/ })).toBeVisible()
  })

  test('with several servers the label opens a short list of their names, by keyboard too', async ({ page }) => {
    await freshAccount(page, 'plexBadge')
    // The friend's server has Arrival too (its one movie, Parasite, is Arrival there for now).
    const said = (guid: string, guids: string[]) => page.request.post(`${TMDB_FAKE_URL}/fake/plex/match`, { data: { server: 'other', key: '1', guid, guids } })
    expect((await said('plex://movie/5d776b83fb0d55001f56a04b', ['tmdb://329865'])).status()).toBe(204)
    try {
      await connectPlex(page)
      await gotoMovie(page, ARRIVAL)
      const mine = mineOf(page)
      // One button, not a link: it opens a list.
      await expect(mine.getByRole('link', { name: /^On your server/ })).toHaveCount(0)
      const button = mine.getByRole('button', { name: 'On your server' })
      await expect(button).toHaveAttribute('aria-expanded', 'false')
      await button.focus()
      await page.keyboard.press('Enter')
      await expect(button).toHaveAttribute('aria-expanded', 'true')
      const servers = mine.getByRole('list', { name: 'Servers that have it' })
      await expect(servers.getByRole('listitem')).toHaveCount(2)
      const names = servers.getByRole('link')
      await expect(names.nth(0)).toContainText('Example Friend')
      await expect(names.nth(1)).toContainText('Example Home')
      await expect(names.nth(0)).toHaveAttribute('href', /\/plexapp\/desktop\/#!\/server\/[0-9a-f]+\/details\?key=/)
      expect(await names.nth(0).getAttribute('href')).not.toBe(await names.nth(1).getAttribute('href'))
      await expect(names.nth(1)).toHaveAttribute('target', '_blank')
      // Tab goes through the names; Escape closes the list and the focus is back on the button.
      await page.keyboard.press('Tab')
      await expect(names.nth(0)).toBeFocused()
      await page.keyboard.press('Escape')
      await expect(servers).toHaveCount(0)
      await expect(button).toBeFocused()
      await expect(button).toHaveAttribute('aria-expanded', 'false')
      // A click opens it again.
      await button.click()
      await expect(servers).toBeVisible()
      // The phone (the page lays out again, and the list starts closed).
      await page.setViewportSize({ width: 375, height: 812 })
      await mine.getByRole('button', { name: 'On your server' }).click()
      await expect(servers).toBeVisible()
      expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(true)
    } finally {
      await said('plex://movie/5d776ae2594b2b001e6dbc45', ['imdb://tt6751668', 'tmdb://496243', 'tvdb://4390'])
    }
  })

  test('My list and My series filter by on my server, with the status counts following', async ({ page }) => {
    await freshAccount(page, 'plexBadge')
    await connectPlex(page)
    await addToList(page, ARRIVAL, 'planning')
    await addToList(page, INCEPTION, 'completed')
    await addToList(page, ALADDIN, 'planning')
    await addToList(page, PARASITE, 'dropped')
    await addToList(page, SEVERANCE, 'watching', true)

    await page.goto('/')
    const filter = page.getByRole('group', { name: 'On your servers' })
    const list = page.getByRole('list', { name: 'My list' })
    const pills = page.getByRole('group', { name: 'Filter by status' })
    await expect(filter.getByRole('button', { name: 'Any server', exact: true })).toHaveAttribute('aria-pressed', 'true')
    await expect(list.getByRole('listitem')).toHaveCount(4)
    // The mark on the posters of what is on a server (the words are for screen readers).
    await expect(list.getByRole('listitem').filter({ hasText: 'Arrival' }).getByText('On your server')).toHaveCount(1)
    await expect(list.getByRole('listitem').filter({ hasText: 'Aladdin' }).getByText('On your server')).toHaveCount(0)

    // By keyboard: focus the button, press Space.
    await filter.getByRole('button', { name: 'On my server', exact: true }).focus()
    await page.keyboard.press('Space')
    await expect(page).toHaveURL(/[?&]server=yes\b/)
    await expect(filter.getByRole('button', { name: 'On my server', exact: true })).toHaveAttribute('aria-pressed', 'true')
    // Arrival, Inception and Parasite (the friend's server is shared with the owner).
    await expect(list.getByRole('listitem')).toHaveCount(3)
    await expect(list.getByRole('listitem').filter({ hasText: 'Aladdin' })).toHaveCount(0)
    await expect(pills.getByRole('button', { name: /^All\s*3$/ })).toBeVisible()
    await expect(pills.getByRole('button', { name: /^Dropped\s*1$/ })).toBeVisible()
    await expect(pills.getByRole('button', { name: /^Plan to watch\s*1$/ })).toBeVisible()
    // The kinds count what the filter leaves too (Aladdin, an animation, is off the servers).
    const kinds = page.getByRole('group', { name: 'Filter by kind' })
    await expect(kinds.getByRole('button', { name: /^All\s*3$/ })).toBeVisible()
    await expect(kinds.getByRole('button', { name: /^Animation\s*0$/ })).toBeVisible()

    // With a status too.
    await pills.getByRole('button', { name: /^Watched/ }).click()
    await expect(list.getByRole('listitem')).toHaveCount(1)
    await expect(list.getByRole('listitem')).toContainText('Inception')

    // The other way round: the status stays, nothing watched is off the servers; the counts follow the filter.
    await filter.getByRole('button', { name: 'Not on my server' }).click()
    await expect(page).toHaveURL(/[?&]server=no&status=completed\b|[?&]status=completed&server=no\b/)
    await expect(page.getByText('Nothing here yet')).toBeVisible()
    await pills.getByRole('button', { name: /^All/ }).click()
    await expect(list.getByRole('listitem')).toHaveCount(1)
    await expect(list.getByRole('listitem')).toContainText('Aladdin')
    await expect(pills.getByRole('button', { name: /^All\s*1$/ })).toBeVisible()
    await expect(pills.getByRole('button', { name: /^Watched\s*0$/ })).toBeVisible()

    // The choice is in the address: a reload keeps it; "Any server" brings everything back.
    await page.reload()
    await expect(filter.getByRole('button', { name: 'Not on my server' })).toHaveAttribute('aria-pressed', 'true')
    await expect(list.getByRole('listitem')).toHaveCount(1)
    await filter.getByRole('button', { name: 'Any server', exact: true }).click()
    await expect(page).not.toHaveURL(/server=/)
    await expect(list.getByRole('listitem')).toHaveCount(4)

    // The series list has it too.
    await page.goto('/series')
    const seriesFilter = page.getByRole('group', { name: 'On your servers' })
    await seriesFilter.getByRole('button', { name: 'On my server', exact: true }).click()
    await expect(page).toHaveURL(/[?&]server=yes\b/)
    const series = page.getByRole('list', { name: 'My series' })
    await expect(series.getByRole('listitem')).toHaveCount(1)
    await expect(series.getByText('On your server')).toHaveCount(1)
    await seriesFilter.getByRole('button', { name: 'Not on my server' }).click()
    await expect(page.getByText('Nothing here for this server filter')).toBeVisible()

    // The phone: the filters wrap, nothing scrolls sideways.
    await page.setViewportSize({ width: 375, height: 812 })
    await page.goto('/')
    await expect(filter.getByRole('button', { name: 'On my server', exact: true })).toBeVisible()
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(true)
  })

  /** The server filter fits a 390 px phone: the group and every button inside the screen. */
  async function expectFilterFits(page: Page, groupName: string) {
    const group = page.getByRole('group', { name: groupName })
    await expect(group).toBeVisible()
    const boxes = await Promise.all([group, ...(await group.getByRole('button').all())].map((l) => l.boundingBox()))
    for (const b of boxes) {
      expect(b).not.toBeNull()
      expect(b!.x).toBeGreaterThanOrEqual(0)
      expect(b!.x + b!.width).toBeLessThanOrEqual(390)
    }
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(true)
  }

  test('on a 390 px phone the server filter fits in My list and My series', async ({ page }) => {
    await freshAccount(page, 'plexBadge')
    await connectPlex(page)
    await addToList(page, ARRIVAL, 'planning')
    await addToList(page, SEVERANCE, 'watching', true)
    await page.setViewportSize({ width: 390, height: 844 })
    for (const path of ['/', '/series']) {
      await page.goto(path)
      await expectFilterFits(page, 'On your servers')
      await page.getByRole('group', { name: 'On your servers' }).getByRole('button', { name: 'Not on my server' }).click()
      await expectFilterFits(page, 'On your servers')
    }
  })

  test('without a server there is no filter and no label', async ({ page }) => {
    await freshAccount(page, 'plexBadgeNone')
    await addToList(page, ARRIVAL, 'planning')
    await page.goto('/')
    await expect(page.getByRole('list', { name: 'My list' }).getByRole('listitem')).toHaveCount(1)
    await expect(page.getByRole('group', { name: 'On your servers' })).toHaveCount(0)
    await expect(page.getByText('On your server')).toHaveCount(0)
    await gotoMovie(page, ARRIVAL)
    await expect(mineOf(page).getByText('On your server')).toHaveCount(0)
  })

  // What you did in Plex, as information: Plex's rating beside yours, the progress and the history line.
  const INTERSTELLAR = 157336 // Example Home's key 5

  test('a play and a rating in Plex show on the movie page after "Sync now", and your own rating stays', async ({ page }) => {
    await freshAccount(page, 'plexBadge')
    await connectPlex(page)
    await addToList(page, INTERSTELLAR, 'completed')
    const rated = await page.request.patch(`/api/list/${movieId(INTERSTELLAR)}`, { data: { rating: 6 }, headers: JSON_HEADERS })
    expect(rated.status()).toBe(200)

    // In Plex: Interstellar played to the end on 12 March 2025 and rated 8; Inception stopped at 40 %.
    const played = Date.UTC(2025, 2, 12, 12, 0) / 1000
    const fake = (control: string, data: object) => page.request.post(`${TMDB_FAKE_URL}/fake/plex/${control}`, { data })
    expect((await fake('play', { server: 'home', account: 'owner', key: '5', at: played })).status()).toBe(204)
    expect((await fake('rate', { server: 'home', account: 'owner', key: '5', rating: 8, at: played + 60 })).status()).toBe(204)
    expect((await fake('play', { server: 'home', account: 'owner', key: '4', progress: 0.4, at: played + 3600 })).status()).toBe(204)

    // "Sync now" in the settings reads it at once.
    await page.goto('/settings/media')
    const s = section(page)
    await s.getByRole('button', { name: 'Sync now' }).click()
    await expect(s.getByRole('button', { name: 'Sync now' })).toBeEnabled({ timeout: 20_000 })
    await untilSynced(page)

    await gotoMovie(page, INTERSTELLAR)
    const mine = mineOf(page)
    await expect(mine.getByText('Your rating in Plex: 8 (Example Home)')).toBeAttached()
    await expect(mine.getByText(/^Plex ★ 8$/)).toBeVisible()
    const history = mine.getByRole('button', { name: /^Watched March 12, 2025 on Example Home/ })
    await expect(history).toHaveAttribute('aria-expanded', 'false')
    // The plays unfold, by keyboard too.
    await history.focus()
    await page.keyboard.press('Enter')
    await expect(history).toHaveAttribute('aria-expanded', 'true')
    await expect(mine.getByRole('list', { name: 'Watch history' }).getByRole('listitem').first()).toHaveText('March 12, 2025 · Example Home')
    // Framepage's own rating and status did not change.
    const movie = (await (await page.request.get(`/api/movies/${movieId(INTERSTELLAR)}`)).json()) as { entry: { status: string; rating: number | null } }
    expect(movie.entry).toMatchObject({ status: 'completed', rating: 6 })

    // A movie in progress: the percentage and where it stopped.
    await gotoMovie(page, INCEPTION)
    await expect(mineOf(page).getByText('In Plex: 40% · stopped at 0:48 of 2:00')).toBeVisible()
    await expect(mineOf(page).getByRole('progressbar', { name: 'Progress in Plex' })).toHaveAttribute('aria-valuenow', '40')

    // The phone and the dark theme: it fits, nothing scrolls sideways.
    await page.setViewportSize({ width: 375, height: 812 })
    await page.emulateMedia({ colorScheme: 'dark' })
    await gotoMovie(page, INTERSTELLAR)
    await expect(mineOf(page).getByText(/^Plex ★ 8$/)).toBeVisible()
    await expect(mineOf(page).getByRole('button', { name: /^Watched March 12, 2025 on Example Home/ })).toBeVisible()
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(true)
  })

  test.describe('in Russian', () => {
    test.use({ locale: 'ru-RU' })

    test('the label and the filter read in Russian', async ({ page }) => {
      await freshAccount(page, 'plexBadge')
      await connectPlex(page)
      await addToList(page, ARRIVAL, 'planning')
      await addToList(page, SEVERANCE, 'watching', true)
      await gotoMovie(page, ARRIVAL)
      await expect(page.getByRole('link', { name: /^Есть у вас/ })).toBeVisible()
      await page.setViewportSize({ width: 390, height: 844 })
      await page.goto('/')
      await expectFilterFits(page, 'Есть у вас')
      await page.goto('/series')
      await expectFilterFits(page, 'Есть у вас')
      await page.goto('/')
      const filter = page.getByRole('group', { name: 'Есть у вас' })
      await expect(filter.getByRole('button', { name: 'Любой сервер' })).toBeVisible()
      await filter.getByRole('button', { name: 'Нет на моём сервере' }).click()
      await expect(filter.getByRole('button', { name: 'Нет на моём сервере' })).toHaveAttribute('aria-pressed', 'true')
      await expect(page).toHaveURL(/[?&]server=no\b/)
      await filter.getByRole('button', { name: 'На моём сервере', exact: true }).click()
      await expect(page).toHaveURL(/[?&]server=yes\b/)
      await expect(page.getByRole('list', { name: 'Мой список' }).getByText('Есть у вас').first()).toBeAttached()
    })
  })

  const TOTAL_RECALL = 861 // Example Home's key 7; no other test plays it

  test('a play and ratings in Plex come as suggestions in the bell and on the movie page; only Accept changes the list', async ({ page }) => {
    await freshAccount(page, 'plexBadge')
    await connectPlex(page)
    const fake = (control: string, data: object) => page.request.post(`${TMDB_FAKE_URL}/fake/plex/${control}`, { data })
    const waiting = async () => ((await (await page.request.get('/api/me/notifications')).json()) as { count: number }).count
    const suggestionsOf = async () => ((await (await page.request.get(`/api/movies/${movieId(TOTAL_RECALL)}`)).json()) as { suggestions: unknown[] }).suggestions
    const entry = async () => ((await (await page.request.get(`/api/movies/${movieId(TOTAL_RECALL)}`)).json()) as { entry: { status: string; rating: number | null } | null }).entry
    const syncNow = async () => {
      await page.goto('/settings/media')
      const s = section(page)
      await s.getByRole('button', { name: 'Sync now' }).click()
      await expect(s.getByRole('button', { name: 'Sync now' })).toBeEnabled({ timeout: 20_000 })
      await untilSynced(page)
    }
    // Total Recall played to the end in Plex.
    const at = Date.UTC(2026, 5, 1, 20, 0) / 1000
    expect((await fake('play', { server: 'home', account: 'owner', key: '7', at })).status()).toBe(204)
    await syncNow()

    // The bell in the top bar counts it (with what earlier tests left in Plex), and its list opens the movie.
    const bellNamed = (count: number) => page.getByRole('banner').getByRole('button', { name: count === 0 ? 'Notifications' : `Notifications, ${count} waiting`, exact: true })
    // The import job brings Total Recall into the catalog right after the sync.
    await expect.poll(async () => (await suggestionsOf()).length, { timeout: 15_000 }).toBeGreaterThan(0)
    const count = await waiting()
    await page.reload()
    const bell = bellNamed(count)
    await expect(bell).toBeVisible()
    await bell.click()
    const list = page.getByRole('dialog', { name: 'Waiting for you' })
    await expect(list.getByText(/^Plex: \d+ titles? with suggestions$/)).toBeVisible()
    await list.getByRole('link', { name: /^Total Recall/ }).click()
    await expect(page).toHaveURL(new RegExp(`/movies/${movieId(TOTAL_RECALL)}$`))
    await expect(list).toBeHidden()

    // Nothing changed by itself: the suggestion waits in Mine.
    expect(await entry()).toBeNull()
    const mine = mineOf(page)
    const suggestion = mine.getByRole('group', { name: 'Suggestion from Plex' })
    await expect(suggestion).toContainText('You watched it on Example Home. Add it as Watched?')
    await suggestion.getByRole('button', { name: 'Accept' }).click()
    await expect(page.getByText('Accepted.')).toBeVisible()
    await expect(suggestion).toHaveCount(0)
    await expect.poll(entry).toMatchObject({ status: 'completed', rating: null })
    const left = await waiting()
    expect(left).toBeLessThan(count)
    await expect(bellNamed(left)).toBeVisible()

    // Rated 8 in Plex: "Copy?". No thanks, and a new sync doesn't bring it back.
    expect((await fake('rate', { server: 'home', account: 'owner', key: '7', rating: 8, at: at + 60 })).status()).toBe(204)
    await syncNow()
    await gotoMovie(page, TOTAL_RECALL)
    await expect(suggestion).toContainText('In Plex you rated it 8. Copy?')
    await suggestion.getByRole('button', { name: 'No thanks' }).click()
    await expect(page.getByText('Declined. It comes back only if something new happens in Plex.')).toBeVisible()
    await expect(suggestion).toHaveCount(0)
    await syncNow()
    await gotoMovie(page, TOTAL_RECALL)
    await expect(mine.getByText(/^Plex ★ 8$/)).toBeVisible()
    await expect(suggestion).toHaveCount(0)
    expect((await entry())?.rating).toBeNull()

    // Something new in Plex (rated 9): it comes back, and Accept copies it, by keyboard too.
    expect((await fake('rate', { server: 'home', account: 'owner', key: '7', rating: 9, at: at + 120 })).status()).toBe(204)
    await syncNow()
    await gotoMovie(page, TOTAL_RECALL)
    await expect(suggestion).toContainText('In Plex you rated it 9. Copy?')
    await suggestion.getByRole('button', { name: 'Accept' }).focus()
    await page.keyboard.press('Enter')
    await expect(suggestion).toHaveCount(0)
    await expect.poll(entry).toMatchObject({ status: 'completed', rating: 9 })
    // The focus stays in the card.
    expect(await page.evaluate(() => document.activeElement?.closest('section')?.getAttribute('aria-labelledby'))).toBe('movie-mine')

    // The phone in the dark theme: the bell is in the top bar, the suggestion in Mine; nothing scrolls sideways.
    expect((await fake('rate', { server: 'home', account: 'owner', key: '7', rating: 7, at: at + 180 })).status()).toBe(204)
    await syncNow()
    await page.setViewportSize({ width: 375, height: 812 })
    await page.emulateMedia({ colorScheme: 'dark' })
    await gotoMovie(page, TOTAL_RECALL)
    await expect(suggestion).toContainText('In Plex you rated it 7, here 9. Update yours?')
    await suggestion.scrollIntoViewIfNeeded()
    await expect(suggestion.getByRole('button', { name: 'No thanks' })).toBeInViewport()
    const phoneBell = page.getByRole('banner').getByRole('button', { name: /^Notifications, \d+ waiting$/ })
    await expect(phoneBell).toBeVisible()
    await phoneBell.click()
    const box = await page.getByRole('dialog', { name: 'Waiting for you' }).boundingBox()
    expect(box && box.x >= 0 && box.x + box.width <= 375).toBe(true)
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(true)
    await page.keyboard.press('Escape')
    await expect(phoneBell).toBeFocused()
  })

  test('episodes watched in Plex come as one suggestion on the series page; Accept ticks them', async ({ page }) => {
    await freshAccount(page, 'plexBadge')
    await connectPlex(page)
    const id = seriesPath(SEVERANCE).replace('/series/', '')
    await addToList(page, SEVERANCE, 'planning', true)
    const planned = await page.request.patch(`/api/list/${id}`, { data: { status: 'planning' }, headers: JSON_HEADERS })
    expect(planned.status()).toBe(200)
    type SeriesBody = { entry: { status: string } | null; progress: { watched: number } | null; suggestions: unknown[] }
    const series = async () => (await (await page.request.get(`/api/series/${id}`)).json()) as SeriesBody

    // Episode 1 of season 1 played to the end in Plex.
    const at = Date.UTC(2026, 5, 2, 20, 0) / 1000
    expect((await page.request.post(`${TMDB_FAKE_URL}/fake/plex/play`, { data: { server: 'home', account: 'owner', key: '18', at } })).status()).toBe(204)
    await syncAgain(page)
    await expect.poll(async () => (await series()).suggestions.length, { timeout: 15_000 }).toBeGreaterThan(0)

    // Nothing changed by itself.
    const before = await series()
    expect(before.entry?.status).toBe('planning')
    expect(before.progress?.watched ?? 0).toBe(0)
    await page.goto(seriesPath(SEVERANCE))
    const suggestion = mineOf(page).getByRole('group', { name: 'Suggestion from Plex' })
    await expect(suggestion).toContainText('Plan to watch → Watching, tick episode 1 of season 1?')
    await suggestion.getByRole('button', { name: 'Accept' }).click()
    await expect(page.getByText('Accepted.')).toBeVisible()
    await expect(suggestion).toHaveCount(0)
    await expect.poll(async () => {
      const s = await series()
      return `${s.entry?.status} ${s.progress?.watched}`
    }).toBe('watching 1')
  })

  test('the first connection: its progress, the bell says it is ready, the sync screen applies the ticked rows and declines the rest', async ({ page }) => {
    test.setTimeout(120_000)
    // The tests before connect the same Plex account as another user: free it.
    await freshAccount(page, 'plexBadge')
    await freshAccount(page, 'plexSync')
    const fake = (control: string, data: object) => page.request.post(`${TMDB_FAKE_URL}/fake/plex/${control}`, { data })
    expect((await fake('forget', {})).status()).toBe(204)
    // What the account did in Plex before it was connected.
    const at = Date.UTC(2026, 6, 1, 20, 0) / 1000
    expect((await fake('play', { server: 'home', account: 'owner', key: '1', at })).status()).toBe(204) // Arrival, watched
    expect((await fake('rate', { server: 'home', account: 'owner', key: '1', rating: 8, at: at + 60 })).status()).toBe(204)
    expect((await fake('play', { server: 'home', account: 'owner', key: '4', progress: 0.4, at: at + 120 })).status()).toBe(204) // Inception, started
    expect((await fake('play', { server: 'home', account: 'owner', key: '5', at: at + 180 })).status()).toBe(204) // Interstellar
    expect((await fake('play', { server: 'home', account: 'owner', key: '18', at: at + 240 })).status()).toBe(204) // Severance 1×1

    // Connected: the settings show the first read while it runs (the fake answers slowly meanwhile, so the read lasts long enough to be seen).
    expect((await fake('slow', { delay: 1500 })).status()).toBe(204)
    try {
      const pin = await page.request.post('/api/me/media/plex/pin', { headers: JSON_HEADERS })
      const { id } = (await pin.json()) as { id: string }
      const linked = await page.request.post(`/api/me/media/plex/pin/${id}`, { headers: JSON_HEADERS })
      expect(linked.status(), await linked.text()).toBe(200)
      await page.goto('/settings/media')
      const reading = section(page).getByRole('group', { name: 'First read' })
      await expect(reading).toBeVisible({ timeout: 10_000 })
      await expect(reading.getByRole('progressbar')).toBeVisible()
      await expect(reading).toContainText('the bell tells you when the suggestions are ready')
      await expect(reading.getByText(/^(Reading Plex(: [\d,]+ of [\d,]+|…)|Matching to the catalog…|Reading what you watched and rated…|Preparing suggestions: \d+ of \d+ titles)$/)).toBeVisible()
    } finally {
      expect((await fake('slow', { delay: 0 })).status()).toBe(204)
    }
    await expect(section(page).getByRole('group', { name: 'First read' })).toBeHidden({ timeout: 60_000 })
    await expect(section(page).getByText('4 titles have suggestions from Plex.')).toBeVisible()

    // The bell says it is ready and opens the sync screen.
    const bell = page.getByRole('banner').getByRole('button', { name: /^Notifications, \d+ waiting$/ })
    await bell.click()
    const list = page.getByRole('dialog', { name: 'Waiting for you' })
    await expect(list.getByText('4 titles have suggestions from your first sync. Review them.')).toBeVisible()
    await expect(list.getByText(/^Plex: \d+ titles? with suggestions$/)).toHaveCount(0)
    await list.getByRole('link', { name: /^Your Plex is read/ }).click()
    await expect(page).toHaveURL(/\/media\/sync$/)
    await expect(page.getByRole('heading', { name: 'Sync with Plex', level: 1 })).toBeVisible()
    await expect(page.getByText('Rows you leave unticked are declined')).toBeVisible()
    await expect(page.getByText('5 of 5 suggestions shown · 4 titles')).toBeVisible()

    // One row per suggestion, in groups; nothing ticked.
    const row = (name: RegExp) => page.getByRole('checkbox', { name })
    const arrival = row(/^Arrival \(2016\) Not in your list Watched /)
    const arrivalRating = row(/^Arrival \(2016\) Rating: none 8 /)
    const inception = row(/^Inception \(2010\) Not in your list Watching /)
    const severance = row(/^Severance \(2022\) Series Not in your list Watching , tick episode 1 of season 1 /)
    for (const r of [arrival, arrivalRating, inception, severance, row(/^Interstellar/)]) await expect(r).not.toBeChecked()
    await expect(page.getByRole('heading', { name: /^Add to your list/ })).toBeVisible()
    await expect(page.getByRole('heading', { name: /^Ratings/ })).toBeVisible()
    await expect(page.getByText('A rating needs the title in your list: tick its row above too, or copy the rating once it is there.')).toBeVisible()
    // A movie started in Plex says how far.
    await expect(inception).toHaveAccessibleName(/Started Jul 1, 2026 · 40% in Plex$/)
    const bar = page.getByText('Nothing selected')
    await expect(bar).toBeVisible()
    await expect(page.getByText('5 unticked will be declined')).toBeVisible()

    // Filters: series, a search, a library.
    await page.getByRole('group', { name: 'Type' }).getByRole('button', { name: 'Series' }).click()
    await expect(severance).toBeVisible()
    await expect(arrival).toHaveCount(0)
    await expect(page.getByText('1 of 5 suggestions shown · 4 titles')).toBeVisible()
    await page.getByRole('group', { name: 'Type' }).getByRole('button', { name: 'All' }).click()
    await page.getByLabel('Search titles').fill('incep')
    await expect(inception).toBeVisible()
    await expect(arrival).toHaveCount(0)
    await page.getByLabel('Search titles').fill('')
    await page.getByRole('combobox', { name: 'Library' }).selectOption({ label: 'Example Home · TV Shows' })
    await expect(severance).toBeVisible()
    await expect(inception).toHaveCount(0)
    await page.getByRole('combobox', { name: 'Library' }).selectOption({ label: 'All libraries' })
    await expect(arrival).toBeVisible()

    // A tick the filters hide is said, and Clear all takes it away too.
    await arrival.check()
    await page.getByRole('group', { name: 'Type' }).getByRole('button', { name: 'Series' }).click()
    await expect(arrival).toHaveCount(0)
    await expect(page.getByText('Add 1', { exact: true })).toBeVisible()
    await expect(page.getByText(/including 1 hidden by the filters$/)).toBeVisible()
    await page.getByRole('button', { name: 'Clear all' }).click()
    await expect(page.getByText('Nothing selected')).toBeVisible()
    await page.getByRole('group', { name: 'Type' }).getByRole('button', { name: 'All' }).click()
    await expect(arrival).not.toBeChecked()

    // The group's tick, Select all and Clear all.
    const ratings = page.getByRole('checkbox', { name: /^Ratings/ })
    await ratings.check()
    await expect(arrivalRating).toBeChecked()
    await expect(page.getByText('Ratings 1', { exact: true })).toBeVisible()
    await page.getByRole('button', { name: 'Select all' }).click()
    for (const r of [arrival, arrivalRating, inception, severance]) await expect(r).toBeChecked()
    await expect(page.getByText('Add 4, ratings 1', { exact: true })).toBeVisible()
    await page.getByRole('button', { name: 'Clear all' }).click()
    await expect(arrival).not.toBeChecked()
    await expect(bar).toBeVisible()

    // By keyboard: Space ticks a row, Tab moves to the next one (Arrival is the group's last; Inception is above).
    await arrival.focus()
    await page.keyboard.press('Space')
    await expect(arrival).toBeChecked()
    await page.keyboard.press('Shift+Tab')
    await expect(inception).toBeFocused()
    await page.keyboard.press('Tab')
    await page.keyboard.press('Tab')
    await expect(page.getByRole('checkbox', { name: /^Ratings/ })).toBeFocused()
    await arrivalRating.click()
    await expect(page.getByText('Add 1, ratings 1', { exact: true })).toBeVisible()
    await expect(page.getByText('3 unticked will be declined')).toBeVisible()

    // Sync: the ticked rows go to the list, the others are declined.
    await page.getByRole('button', { name: 'Sync', exact: true }).click()
    await expect(page.getByText('Synced: added 1, rated 1, 3 declined.')).toBeVisible()
    await expect(page.getByRole('heading', { name: 'Nothing is waiting' })).toBeVisible()
    const movie = async (tmdb: number) =>
      (await (await page.request.get(`/api/movies/${movieId(tmdb)}`)).json()) as { entry: { status: string; rating: number | null } | null; suggestions: unknown[] }
    expect((await movie(ARRIVAL)).entry).toMatchObject({ status: 'completed', rating: 8 })
    expect(await movie(INCEPTION)).toMatchObject({ entry: null, suggestions: [] })
    expect(((await (await page.request.get('/api/me/notifications')).json()) as { count: number }).count).toBe(0)

    // Later: from the bell; what is left unticked stays. Interstellar comes back with a new play.
    expect((await fake('play', { server: 'home', account: 'owner', key: '7', at: at + 3600 })).status()).toBe(204) // Total Recall
    expect((await fake('play', { server: 'home', account: 'owner', key: '5', at: at + 3660 })).status()).toBe(204)
    expect((await fake('play', { server: 'home', account: 'owner', key: '18', at: at + 3690 })).status()).toBe(204) // Severance 1×1 again
    await syncAgain(page)
    await expect.poll(async () => ((await (await page.request.get('/api/me/notifications')).json()) as { count: number }).count, { timeout: 15_000 }).toBe(3)
    await page.goto('/')
    await bell.click()
    await list.getByRole('link', { name: /^Plex: 3 titles with suggestions/ }).click()
    await expect(page).toHaveURL(/\/media\/sync$/)
    await expect(page.getByText('rows you leave unticked stay here until you decide')).toBeVisible()
    await expect(page.getByText('Unticked rows stay open')).toBeVisible()
    await expect(page.getByRole('button', { name: 'Sync', exact: true })).toBeDisabled()
    await row(/^Total Recall/).check()
    await row(/^Severance/).check()
    // Episode 2 is watched meanwhile: Severance's row changes, and the one shown is not applied.
    expect((await fake('play', { server: 'home', account: 'owner', key: '19', at: at + 3720 })).status()).toBe(204)
    await syncAgain(page)
    await page.getByRole('button', { name: 'Sync', exact: true }).click()
    await expect(page.getByText('Synced: added 1. 1 suggestion changed meanwhile: have another look.')).toBeVisible()
    await expect(page.getByRole('status').filter({ hasText: 'Not applied' })).toHaveText(/: Severance\. They are marked below\./)
    await expect(row(/^Severance \(2022\) Series Changed meanwhile: not applied Not in your list Watching , tick episodes /)).not.toBeChecked()
    await expect(row(/^Interstellar/)).toBeVisible()
    await expect(row(/^Total Recall/)).toHaveCount(0)
    await page.getByRole('button', { name: 'Got it' }).click()
    await expect(page.getByText(/^Not applied/)).toHaveCount(0)

    // Decline (the ticked rows) and Decline all (after a question).
    await page.getByRole('button', { name: 'Decline all' }).click()
    const ask = page.getByRole('alertdialog', { name: 'Decline all 2 suggestions?' }).or(page.getByRole('dialog', { name: 'Decline all 2 suggestions?' }))
    await expect(ask).toBeVisible()
    await ask.getByRole('button', { name: 'Decline all' }).click()
    await expect(page.getByText('All suggestions declined.')).toBeVisible()
    await expect(page.getByRole('heading', { name: 'Nothing is waiting' })).toBeVisible()

    // A phone in the dark theme: the rows and the bottom line fit, nothing scrolls sideways.
    expect((await fake('play', { server: 'home', account: 'owner', key: '4', at: at + 7200 })).status()).toBe(204) // Inception, finished
    await syncAgain(page)
    await expect.poll(async () => ((await (await page.request.get('/api/me/notifications')).json()) as { count: number }).count, { timeout: 15_000 }).toBe(1)
    await page.setViewportSize({ width: 390, height: 844 })
    await page.emulateMedia({ colorScheme: 'dark' })
    await page.goto('/media/sync')
    await expect(row(/^Inception/)).toBeVisible()
    await row(/^Inception/).check()
    await expect(page.getByRole('button', { name: 'Decline', exact: true })).toBeInViewport()
    await expect(page.getByRole('button', { name: 'Sync', exact: true })).toBeInViewport()
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(true)
    await page.getByRole('button', { name: 'Decline', exact: true }).click()
    await expect(page.getByText('Declined 1. It comes back only if something new happens in Plex.')).toBeVisible()
    await expect(page.getByRole('heading', { name: 'Nothing is waiting' })).toBeVisible()
  })

  test('an administrator offers a Plex account on their server; the user accepts it in the bell, declines or turns it off in the settings', async ({ page }) => {
    test.setTimeout(150_000)
    const fake = (control: string, data: object) => page.request.post(`${TMDB_FAKE_URL}/fake/plex/${control}`, { data })
    const friend = 'account31337002'
    const taker = account('plexLinkAccept').email
    const decliner = account('plexLinkDecline').email
    // The owner's Plex account is free again (the tests before connect it).
    for (const key of ['plexSync', 'plexBadge', 'plexConnect'] as const) await freshAccount(page, key)
    const asAdmin = async () => {
      await startOwnSession(page, ADMIN.email, ADMIN.password)
    }
    await asAdmin()
    // The administrator connects the Plex account that owns Example Home.
    await connectPlex(page)
    try {
      // What the friend did on Example Home: Arrival to the end, Inception started.
      const at = Date.UTC(2026, 7, 1, 20, 0) / 1000
      expect((await fake('play', { server: 'home', account: 'friend', key: '1', at })).status()).toBe(204)
      expect((await fake('play', { server: 'home', account: 'friend', key: '4', progress: 0.4, at: at + 60 })).status()).toBe(204)

      // Administration → Media servers.
      await page.goto('/')
      await page.getByRole('group', { name: 'Administration' }).getByRole('link', { name: 'Media servers' }).click()
      await expect(page).toHaveURL(/\/media-servers$/)
      await expect(page.getByRole('heading', { level: 1, name: 'Media servers' })).toBeVisible()
      const home = page.getByRole('region', { name: /^Example Home/ })
      await expect(home.getByText('Online')).toBeVisible()
      await expect(page.getByRole('region', { name: /^Example Friend/ })).toHaveCount(0)
      await expect(home.getByRole('list', { name: 'Libraries of Example Home' }).getByRole('listitem')).toHaveCount(3)
      await expect(home.getByText('Owner owner (you)')).toBeVisible()

      // Sync now runs the administrator's sync and the page follows it; by keyboard, the focus stays on the button.
      const asked = page.waitForResponse((r) => r.url().endsWith('/sync') && r.status() === 202)
      await home.getByRole('button', { name: 'Sync now' }).focus()
      await page.keyboard.press('Enter')
      await asked
      const syncButton = home.getByRole('button', { name: /^(Sync now|Syncing…)$/ })
      await expect(home.getByRole('button', { name: 'Sync now' })).toBeEnabled({ timeout: 20_000 })
      await expect(syncButton).toBeFocused()
      await expect(home.getByText(/^Last sync /)).toBeVisible()

      // Not matched, in every library of the server.
      await home.getByRole('link', { name: /^Not matched: \d+ items?$/ }).click()
      await expect(page).toHaveURL(/\/media-servers\/unmatched$/)
      await expect(page.getByRole('heading', { level: 1, name: 'Not matched' })).toBeVisible()
      await expect(page.getByText('Items on your servers that Framepage couldn’t link to a movie or series, in every library.')).toBeVisible()
      await expect(page.getByRole('region', { name: /^Example Home · Movies/ })).toContainText('Framepage Home Video (2019)')
      await page.getByRole('link', { name: '← Media servers' }).click()
      await expect(page).toHaveURL(/\/media-servers$/)

      // The accounts on the server: the owner can't be offered; the friend and the Plex Home user can.
      const row = (name: string) => home.getByRole('row', { name: new RegExp(`^${name} `) })
      await expect(row('owner')).toContainText('Can’t be offered')
      await expect(row(friend)).toContainText('Not linked')
      await expect(row('Kid')).toContainText('Plex Home')

      // An offer by keyboard: the user is chosen, Tab to "Offer link", Enter.
      const pick = page.getByLabel(`Framepage user for ${friend}`)
      // The administrator has their own link: they are not offered one.
      await expect(pick.locator('option', { hasText: ADMIN.email })).toHaveCount(0)
      await pick.selectOption({ label: taker })
      await pick.focus()
      await page.keyboard.press('Tab')
      await expect(row(friend).getByRole('button', { name: 'Offer link' })).toBeFocused()
      await page.keyboard.press('Enter')
      await expect(page.getByText(`Link offered to ${taker}. It waits in their bell.`)).toBeVisible()
      await expect(row(friend)).toContainText('Offered')
      // The focus goes to what took the button's place: the offer may be withdrawn, and sent again.
      const withdraw = row(friend).getByRole('button', { name: 'Withdraw offer' })
      await expect(withdraw).toBeFocused()
      await page.keyboard.press('Enter')
      await expect(page.getByText(`Offer to ${taker} withdrawn.`)).toBeVisible()
      await expect(row(friend)).toContainText('Not linked')
      await pick.selectOption({ label: taker })
      await row(friend).getByRole('button', { name: 'Offer link' }).click()
      await expect(withdraw).toBeVisible()
      await page.getByLabel('Framepage user for Kid').selectOption({ label: decliner })
      await row('Kid').getByRole('button', { name: 'Offer link' }).click()
      await expect(row('Kid')).toContainText('Offered')

      // The user sees the offer in the bell; nothing is read before it is accepted.
      await signInAs(page, 'plexLinkAccept')
      expect(((await (await page.request.get('/api/movies/' + movieId(ARRIVAL))).json()) as { suggestions: unknown[] }).suggestions).toEqual([])
      await page.goto('/')
      // An ordinary user has no Administration → Media servers, and its address leads home.
      await expect(page.getByRole('navigation', { name: 'Main navigation' }).getByRole('link', { name: 'Media servers' })).toHaveCount(0)
      expect((await page.request.get('/api/admin/media/servers')).status()).toBe(403)
      const bell = page.getByRole('banner').getByRole('button', { name: 'Notifications, 1 waiting', exact: true })
      await bell.click()
      const list = page.getByRole('dialog', { name: 'Waiting for you' })
      const offer = list.getByRole('group', { name: /offers to link a Plex account$/ })
      await expect(offer).toContainText(`${friend} on Example Home would count as yours: its plays would come to you as suggestions.`)
      await offer.getByRole('button', { name: 'Accept' }).click()
      await expect(page.getByText(`Link accepted. Framepage starts reading ${friend}.`)).toBeVisible()
      await expect(list).toBeHidden()

      // The settings show it accepted; the first read brings the finished play only, through the sync screen.
      await page.goto('/settings/media')
      const links = page.getByRole('region', { name: 'Links from an administrator' })
      const link = links.getByRole('listitem', { name: `${friend} on Example Home` })
      await expect(link.getByText('Accepted', { exact: true })).toBeVisible()
      await expect(link).toContainText(`Framepage reads the plays of this account on Example Home.`)
      await expect(link.getByRole('button', { name: 'Turn off' })).toBeVisible()
      await expect
        .poll(async () => ((await (await page.request.get('/api/me/notifications')).json()) as { notifications: { kind: string }[] }).notifications.map((n) => n.kind), { timeout: 30_000 })
        .toEqual(['sync_ready'])
      await page.goto('/')
      await page.getByRole('banner').getByRole('button', { name: /^Notifications, \d+ waiting$/ }).click()
      await list.getByRole('link', { name: /^Your Plex is read/ }).click()
      await expect(page).toHaveURL(/\/media\/sync$/)
      // Only plays are read for an administrator's link: the text says so.
      await expect(page.getByText('Your first sync: everything you watched in Plex.')).toBeVisible()
      await expect(page.getByRole('checkbox', { name: /^Arrival \(2016\) Not in your list Watched / })).toBeVisible()
      await expect(page.getByRole('checkbox', { name: /^Inception/ })).toHaveCount(0)

      // Turned off: nothing is read any more; the link may be accepted again.
      await page.goto('/settings/media')
      await link.getByRole('button', { name: 'Turn off' }).click()
      await expect(page.getByText(`Turned off. Framepage no longer reads ${friend}.`)).toBeVisible()
      await expect(link.getByText('Declined', { exact: true })).toBeVisible()
      await expect(link.getByRole('button', { name: 'Accept' })).toBeFocused()

      // The other user declines in the bell.
      await signInAs(page, 'plexLinkDecline')
      await page.goto('/settings/media')
      await expect(page.getByRole('region', { name: 'Links from an administrator' }).getByText('Waiting for you')).toBeVisible()
      await page.getByRole('banner').getByRole('button', { name: 'Notifications, 1 waiting', exact: true }).click()
      await list.getByRole('group', { name: /offers to link a Plex account$/ }).getByRole('button', { name: 'Decline' }).click()
      await expect(page.getByText('Declined. The administrator can’t offer it again.')).toBeVisible()
      const kid = page.getByRole('region', { name: 'Links from an administrator' }).getByRole('listitem', { name: 'Kid on Example Home' })
      await expect(kid.getByText('Declined', { exact: true })).toBeVisible()
      await expect(kid).toContainText('the administrator can’t offer it again. You can still accept it.')

      // The administrator sees both answers; a declined link can't be offered again.
      await asAdmin()
      await page.goto('/media-servers')
      await expect(row(friend)).toContainText('Declined')
      await expect(row('Kid')).toContainText('Declined')
      await expect(row('Kid')).toContainText('Can’t be offered again')
      await expect(row('Kid').getByRole('button')).toHaveCount(0)

      // The user accepts the declined link later, in the settings, by keyboard.
      await signInAs(page, 'plexLinkDecline')
      await page.goto('/settings/media')
      await kid.getByRole('button', { name: 'Accept' }).focus()
      await page.keyboard.press('Enter')
      await expect(kid.getByText('Accepted', { exact: true })).toBeVisible()
      await expect(kid.getByRole('button', { name: 'Turn off' })).toBeFocused()
      await asAdmin()
      await page.goto('/media-servers')
      await expect(row('Kid')).toContainText('Accepted')

      // A blocked user's link is marked so on the administrator's page.
      const servers = (await (await page.request.get('/api/admin/media/servers')).json()) as { servers: { accounts: { name: string; user: { id: number } | null }[] }[] }
      const kidUser = servers.servers[0].accounts.find((a) => a.name === 'Kid')?.user?.id
      expect(kidUser).toBeDefined()
      expect((await page.request.post(`/api/admin/users/${kidUser}/block`, { headers: JSON_HEADERS })).status()).toBe(204)
      await page.reload()
      await expect(row('Kid').getByText('Blocked', { exact: true })).toBeVisible()
      expect((await page.request.post(`/api/admin/users/${kidUser}/unblock`, { headers: JSON_HEADERS })).status()).toBe(204)
      await page.reload()
      await expect(row('Kid').getByText('Blocked', { exact: true })).toHaveCount(0)

      // A phone: the table becomes stacked rows, nothing scrolls sideways.
      await page.setViewportSize({ width: 390, height: 844 })
      await page.reload()
      await expect(row(friend)).toBeVisible()
      await expect(home.getByRole('button', { name: 'Sync now' })).toBeInViewport()
      expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(true)
      await signInAs(page, 'plexLinkDecline')
      await page.goto('/settings/media')
      await expect(kid.getByRole('button', { name: 'Turn off' })).toBeVisible()
      expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(true)
    } finally {
      // The administrator's Plex goes, so the other tests' administrator has no server.
      await asAdmin()
      const res = await page.request.get('/api/me/media')
      for (const a of ((await res.json()) as { accounts: { id: number }[] }).accounts) {
        expect((await page.request.delete(`/api/me/media/accounts/${a.id}`, { headers: JSON_HEADERS })).status()).toBe(204)
      }
    }
  })

  test('an administrator who disconnects Plex is warned; the links on their server pause for the users and resume when they connect again', async ({ page }) => {
    test.setTimeout(120_000)
    // The test before leaves the Plex Home user's link accepted by this user, and the administrator's Plex disconnected.
    const asAdmin = () => startOwnSession(page, ADMIN.email, ADMIN.password)
    const kidLink = () => page.getByRole('region', { name: 'Links from an administrator' }).getByRole('listitem', { name: 'Kid on Example Home' })
    const bellButton = () => page.getByRole('banner').getByRole('button', { name: /^Notifications(, \d+ waiting)?$/ })
    const list = page.getByRole('dialog', { name: 'Waiting for you' })
    await asAdmin()
    await connectPlex(page)
    try {
      // Connected: the user's link is read as usual.
      await signInAs(page, 'plexLinkDecline')
      await page.goto('/settings/media')
      await expect(kidLink().getByText('Accepted', { exact: true })).toBeVisible()
      await expect(kidLink().getByText('Paused', { exact: true })).toHaveCount(0)

      // The administrator is told who stops getting plays before disconnecting.
      await asAdmin()
      await page.goto('/settings/media')
      await section(page).getByRole('button', { name: 'Disconnect' }).click()
      const confirm = page.getByRole('dialog', { name: 'Disconnect owner?' })
      await expect(confirm).toContainText('1 user gets plays through your servers: their reading pauses until you connect this Plex account again.')
      await confirm.getByRole('button', { name: 'Disconnect' }).click()
      await expect(page.getByText('Plex disconnected')).toBeVisible()

      // The user: the link is paused in the settings, and the bell says why.
      await signInAs(page, 'plexLinkDecline')
      await page.goto('/settings/media')
      await expect(kidLink().getByText('Paused', { exact: true })).toBeVisible()
      await expect(kidLink()).toContainText('Paused: the server’s owner disconnected Plex. It resumes by itself when they connect it again')
      await bellButton().click()
      const paused = list.getByRole('link', { name: /^Plex link paused/ })
      await expect(paused).toContainText('The owner of Example Home disconnected Plex, so Kid isn’t read. It resumes by itself when they connect it again.')
      await paused.click()
      await expect(page).toHaveURL(/\/settings\/media$/)

      // The same Plex account again: the link resumes by itself, and the bell's notification goes.
      await asAdmin()
      await connectPlex(page)
      await signInAs(page, 'plexLinkDecline')
      await page.goto('/settings/media')
      await expect(kidLink().getByText('Accepted', { exact: true })).toBeVisible()
      await expect(kidLink().getByText('Paused', { exact: true })).toHaveCount(0)
      await bellButton().click()
      await expect(list.getByRole('link', { name: /^Plex link paused/ })).toHaveCount(0)
    } finally {
      await asAdmin()
      const res = await page.request.get('/api/me/media')
      for (const a of ((await res.json()) as { accounts: { id: number }[] }).accounts) {
        expect((await page.request.delete(`/api/me/media/accounts/${a.id}`, { headers: JSON_HEADERS })).status()).toBe(204)
      }
    }
  })

  test('a Plex sign-in that was refused and a server down for a day wait in the bell and open the settings', async ({ page }) => {
    await signInAs(page, 'plexProblems')
    const bell = {
      count: 2,
      suggestions: { titles: 0, recent: [] },
      notifications: [
        { id: 1, kind: 'plex_signin', createdAt: NOW, offer: null, server: null, account: 'old_login' },
        { id: 2, kind: 'server_down', createdAt: NOW, offer: null, server: 'Example Garage', account: null },
      ],
    }
    await page.route('**/api/me/notifications*', (route) => route.fulfill({ json: bell }))
    await page.goto('/')
    await page.getByRole('banner').getByRole('button', { name: 'Notifications, 2 waiting', exact: true }).click()
    const list = page.getByRole('dialog', { name: 'Waiting for you' })
    await expect(list.getByRole('link', { name: /^Plex signed you out/ })).toContainText('Plex no longer accepts Framepage’s sign-in for old_login. Connect it again in your settings.')
    const down = list.getByRole('link', { name: /^Example Garage can’t be reached/ })
    await expect(down).toContainText('Framepage hasn’t reached this server for more than a day. It keeps trying by itself.')
    // By keyboard: the item opens the settings' Media servers section at once.
    await down.focus()
    await page.keyboard.press('Enter')
    await expect(page).toHaveURL(/\/settings\/media$/)
    await expect(page.getByRole('region', { name: 'Media servers' })).toBeVisible()
    await expect(page.getByRole('navigation', { name: 'Settings sections' }).getByRole('link', { name: 'Media servers' })).toHaveAttribute('aria-current', 'page')
  })
})
