import { expect, test, type Page } from '@playwright/test'
import { gotoMovie, signInAs, startOwnSession } from './fixtures'
import { ADMIN, TMDB_FAKE_URL, account, movieId, seriesPath, type AccountKey } from './env'

// Settings → Media servers: connecting Plex, the library sync and what is not
// matched. The stand's plex.tv and Plex servers are the fake Plex
// (FRAMEPAGE_PLEX_TV_URL in compose.test.yaml): it takes the code on the
// first check, as if the owner account entered it on plex.tv/link (or the
// account /fake/plex/sign-in-as chose). The owner owns "Example Home" (three
// libraries), opens "Example Friend" (one library), and has a Plex Home with
// two more profiles: Kid, and Teen with a PIN. A Plex profile belongs to one
// Framepage user, so the tests that connect one free it first; the others
// draw answers the test makes up.

const JSON_HEADERS = { 'Content-Type': 'application/json' }

/** Signs in and disconnects the Plex accounts the user connected. */
async function freshAccount(page: Page, key: AccountKey) {
  await signInAs(page, key)
  const res = await page.request.get('/api/me/media')
  const { accounts } = (await res.json()) as { accounts: { id: number }[] }
  for (const a of accounts) {
    const del = await page.request.delete(`/api/me/media/server-accounts/${a.id}`, { headers: JSON_HEADERS })
    expect(del.status()).toBe(204)
  }
}

const section = (page: Page) => page.getByRole('region', { name: 'Media servers' })

const NOW = '2026-12-08T09:00:00.000Z'

/** The Plex profile ids of the fake's Plex Home (plexfake). */
const OWNER_PROFILE = 31337001

/** As if this plex.tv account entered the next codes on plex.tv/link. */
async function codeEnteredBy(page: Page, account: 'owner' | 'friend' | 'kid') {
  expect((await page.request.post(`${TMDB_FAKE_URL}/fake/plex/sign-in-as`, { data: { account } })).status()).toBe(204)
}

/** The steps of connecting Plex, on the settings page. */
const steps = (page: Page) => section(page).getByRole('region', { name: 'Connect Plex' })

/** Opens the steps and presses "Code entered" once the code shows; the fake takes the code at that check. */
async function openCodeStep(page: Page) {
  await section(page).getByRole('button', { name: 'Connect Plex' }).click()
  await expect(steps(page).getByLabel('Code')).toHaveText(/^[A-Z0-9]{4}$/)
  await steps(page).getByRole('button', { name: 'Code entered' }).click()
}

/** A sign-in the test answers itself: its id, code and life in seconds (the server's clock is the test's). */
const madeUpPin = (id: string, code: string, expiresIn = 900) => ({
  status: 201,
  json: { id, code, linkUrl: 'https://plex.tv/link', expiresAt: new Date(Date.now() + expiresIn * 1000).toISOString(), expiresIn },
})
const NOT_YET = { json: { state: 'waiting', accountId: null, profiles: null } }

/** A made-up answer of the import page: one movie tab with nothing in it, but what is given. */
const importPage = (over: object) => ({
  types: [{ type: 'movie', ready: 0 }],
  unmatched: 0,
  type: 'movie',
  filter: 'new',
  categories: [],
  counts: { new: 0, different: 0, same: 0 },
  categoryCounts: { live_action: 0, animation: 0, anime: 0, documentary: 0 },
  matching: 0,
  ignored: 0,
  noKey: 0,
  waiting: 0,
  items: [],
  ...over,
})

test.describe('media servers', () => {
  // The tests that connect the fake Plex share one Plex account, so none runs beside another.
  test.describe.configure({ mode: 'serial' })

  test('connect Plex, choose the libraries it reads, see the servers and libraries, sync them, see what is not matched, disconnect', async ({ page }) => {
    await freshAccount(page, 'plexConnect')
    // Solaris loses its year and ids in Plex, so the sync can't tell which
    // Solaris it is; the home video never had ids.
    const fixed = await page.request.post(`${TMDB_FAKE_URL}/fake/plex/match`, {
      data: { server: 'home', key: '6', guid: '', guids: [], year: 0 },
    })
    expect(fixed.status()).toBe(204)
    await page.goto('/settings/media')
    const s = section(page)
    await expect(s.getByText('You get a short code to enter on plex.tv/link.')).toBeVisible()

    // A short code to enter on plex.tv/link, in steps on the page; the page
    // asks every ten seconds until it was entered. The owner's Plex Home has
    // other profiles, so the user then says who they are.
    await s.getByRole('button', { name: 'Connect Plex' }).click()
    const who = steps(page)
    await expect(s.getByRole('button', { name: 'Connect Plex' })).toHaveCount(0)
    await expect(who.getByText('Open plex.tv/link and enter this code')).toBeVisible()
    await expect(who.getByLabel('Code')).toHaveText(/^[A-Z0-9]{4}$/)
    await expect(who.getByRole('link', { name: 'Open plex.tv/link' })).toHaveAttribute('href', 'https://plex.tv/link')
    await expect(who.getByRole('list', { name: 'Steps' }).getByRole('listitem')).toHaveText(['1Code', '2Profile'])
    // Nobody pressed anything: the automatic check finds the code entered.
    await expect(who.getByText('Code entered.')).toBeVisible({ timeout: 14_000 })
    await expect(who.getByRole('heading', { name: 'Who are you?' })).toBeVisible()
    await expect(who.getByRole('listitem').and(who.locator('[aria-current="step"]'))).toHaveText('2Profile')
    // The step done shows a check instead of its number.
    const chain = who.getByRole('list', { name: 'Steps' }).getByRole('listitem')
    await expect(chain.nth(0)).toHaveText('Code')
    await expect(chain.nth(0).locator('svg')).toHaveCount(1)
    await expect(chain.nth(1).locator('svg')).toHaveCount(0)
    await expect(chain).toHaveCount(2)
    const profiles = who.getByRole('group', { name: 'Plex profiles' })
    await expect(profiles.getByRole('radio')).toHaveCount(3)
    await expect(profiles.getByText('Managed')).toHaveCount(2)
    await profiles.getByRole('radio', { name: /^Owner/ }).check()
    // A profile without a PIN connects at once, and connecting doesn't wait
    // for the servers: the fake's servers answer late meanwhile, as addresses
    // that don't answer do, and the first sync reads them in the background.
    // A new account goes on to its import page at once.
    const fake = (control: string, data: object) => page.request.post(`${TMDB_FAKE_URL}/fake/plex/${control}`, { data })
    expect((await fake('slow', { delay: 4000 })).status()).toBe(204)
    try {
      await who.getByRole('button', { name: 'Connect' }).click()
      await expect(page).toHaveURL(/\/media\/import\/\d+$/, { timeout: 3000 })
      await expect(page.getByRole('heading', { level: 1, name: 'Import from Plex' })).toBeVisible()
      await expect(page.getByRole('status').filter({ hasText: 'Plex connected.' })).toBeVisible()
      // Right after it: the servers are checked before their libraries can be chosen.
      await expect(page.getByRole('group', { name: 'First read' }).getByText('Checking your Plex servers…')).toBeVisible()
      // No real percentage yet: an animated, marked-as-indeterminate bar, and it keeps moving.
      const waiting = page.getByRole('group', { name: 'First read' }).getByRole('progressbar')
      await expect(waiting).toHaveAttribute('aria-busy', 'true')
      await expect(waiting).toHaveAttribute('aria-valuetext', 'Checking your Plex servers…')
      await expect(waiting).not.toHaveAttribute('aria-valuenow')
      await expect(waiting.locator('.indeterminate-bar')).toHaveCSS('animation-name', 'indeterminate-run')
      await page.emulateMedia({ reducedMotion: 'reduce' })
      await expect(waiting.locator('.indeterminate-bar')).toHaveCSS('animation-name', 'indeterminate-pulse')
      await expect(waiting).toBeVisible()
      await page.emulateMedia({ reducedMotion: 'no-preference' })
    } finally {
      expect((await fake('slow', { delay: 0 })).status()).toBe(204)
    }

    // Step 1: which libraries Framepage reads. Music and Photos are listed grey and off, with why.
    await expect(page.getByRole('list', { name: 'Steps' }).getByRole('listitem')).toHaveText(['1Libraries', '2Reading', '3Import'])
    const home = page.getByRole('list', { name: 'Plex libraries on Example Home' })
    await expect(home).toBeVisible({ timeout: 30_000 })
    await expect(home.getByRole('listitem').first()).toHaveText('Example Home · your server')
    await expect(page.getByRole('list', { name: 'Plex libraries on Example Friend' }).getByRole('listitem').first()).toHaveText('Example Friend · shared with you')
    for (const name of ['Movies', 'Family Movies', 'TV Shows']) await expect(home.getByRole('switch', { name: `Read Example Home · ${name}` })).toBeChecked()
    for (const name of ['Music', 'Photos']) {
      await expect(home.getByRole('switch', { name: `Read Example Home · ${name}` })).not.toBeChecked()
      await expect(home.getByRole('switch', { name: `Read Example Home · ${name}` })).toBeDisabled()
    }
    await expect(home.getByRole('listitem').filter({ hasText: 'Music' })).toContainText('1,240 tracks · Framepage doesn’t track music')
    await expect(home.getByRole('listitem').filter({ hasText: 'TV Shows' })).toContainText('2 series · 7 episodes')
    await home.getByRole('button', { name: 'Why Example Home · Music is off' }).click()
    await expect(page.getByRole('tooltip')).toContainText('It doesn’t track music or photo libraries, so it never reads them.')
    await page.keyboard.press('Escape')
    // Family Movies stays off: what is in it is never read.
    await home.getByRole('switch', { name: 'Read Example Home · Family Movies' }).click()
    await expect(page.getByText('3 of 4 libraries')).toBeVisible()
    await page.getByRole('button', { name: 'Read 3 libraries' }).click()
    // Steps 2 and 3: the read, then the tabs: the types of titles and what isn't matched.
    const tabs = page.getByRole('tablist', { name: 'What to import' }).getByRole('tab')
    await expect(tabs).toHaveText([/^Movies \d+$/, /^Series \d+$/, /^Not matched \d+$/], { timeout: 60_000 })
    await expect(page.getByRole('list', { name: 'Steps' }).locator('[aria-current="step"]')).toHaveText('3Import')
    await page.getByRole('link', { name: 'Settings · Media servers' }).click()
    await expect(page).toHaveURL(/\/settings\/media$/)

    const check = async () => {
      await expect(s.getByRole('heading', { name: 'Plex account Owner' })).toBeVisible()
      const servers = s.getByRole('list', { name: 'Plex servers and libraries you can open' })
      const home = servers.getByRole('listitem', { name: 'Example Home' })
      await expect(home.getByText('Your server')).toBeVisible()
      await expect(home.getByText('http · local address')).toBeVisible()
      await expect(home.getByText(/^Last sync /)).toBeVisible()
      // Every library, the ones Framepage reads with what it stored.
      await expect(home.getByRole('list', { name: 'Plex libraries you can open on Example Home' }).getByRole('listitem')).toHaveText(
        ['Family MoviesNot read', 'Movies8 movies', "MusicFramepage doesn’t track music", "PhotosFramepage doesn’t track photos", 'TV Shows2 series'],
        { timeout: 40_000 },
      )
      // Shared with the owner: only the library the friend shares.
      const friend = servers.getByRole('listitem', { name: "Example Friend" })
      await expect(friend.getByText('Shared with you')).toBeVisible()
      await expect(friend.getByRole('list', { name: /Plex libraries you can open/ }).getByRole('listitem')).toHaveText(['Movies1 movie'])
      await expect(s.getByRole('button', { name: 'Connect Plex' })).toHaveCount(0)
      await expect(s.getByRole('link', { name: 'Import from Plex' })).toBeVisible()
      await expect(s.getByText('2 items in your Plex libraries aren’t matched to the catalog.')).toBeVisible()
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

    // What is not matched: the import page's tab Not matched, with where it is in Plex, why and what to do.
    await s.getByRole('link', { name: 'Review unmatched' }).click()
    await expect(page).toHaveURL(/\/media\/import\/\d+\?filter=unmatched$/)
    await expect(page.getByRole('tab', { name: 'Not matched 2' })).toHaveAttribute('aria-selected', 'true')
    await expect(page.getByRole('group', { name: 'Show' })).toHaveCount(0)
    const items = page.getByRole('list', { name: 'Not matched' }).getByRole('listitem')
    await expect(items).toHaveCount(2)
    const video = items.filter({ hasText: 'Framepage Home Video' })
    await expect(video).toContainText('Movies on Example Home')
    await expect(video).toContainText('No ids')
    await expect(video).toContainText('Plex has no ids for it')
    await expect(video).toContainText('/media/movies/Framepage Home Video (2019)/Framepage Home Video.mkv')
    const solaris = page.getByRole('listitem', { name: 'Solaris' })
    await expect(solaris).toContainText('No year, 2 candidates: Solaris (1972), Solaris (2002)')
    await expect(solaris).toContainText('like “Solaris (1972)”')
    await expect(solaris).toContainText('Then press Read again here.')
    await page.getByRole('link', { name: 'Settings · Media servers' }).click()
    await expect(page).toHaveURL(/\/settings\/media$/)

    await s.getByRole('button', { name: 'Disconnect' }).click()
    const confirm = page.getByRole('dialog', { name: 'Disconnect Owner?' })
    await expect(confirm).toContainText('Your library, ratings and watch history stay.')
    await confirm.getByRole('button', { name: 'Disconnect' }).click()
    await expect(page.getByText('Plex disconnected.')).toBeVisible()
    await expect(s.getByRole('button', { name: 'Connect Plex' })).toBeVisible()
    await expect(s.getByRole('heading', { name: 'Plex account Owner' })).toHaveCount(0)
  })

  test('what to do about an item without ids depends on whether it is a movie or a series (on the import page)', async ({ page }) => {
    await freshAccount(page, 'plexUnmatchedKinds')
    // Made-up answers: an account ready to import, and a library with a movie and a series that aren't matched.
    const item = (id: number, type: 'movie' | 'series', title: string) => ({
      id,
      type,
      title,
      year: 2019,
      state: 'unmatched',
      titleId: null,
      categories: [],
      posterPath: '',
      library: { server: { id: 1, name: 'Example Home' }, title: 'Home' },
      plex: null,
      mine: null,
      defaultStatus: null,
      conflict: false,
      heldBack: false,
      episodesToTick: 0,
      reason: 'no_ids',
      candidates: [],
      file: type === 'movie' ? `/media/${title}.mkv` : null,
      ignored: false,
    })
    const account = { id: 7, kind: 'plex', name: 'Example', linkedAt: NOW, checkedAt: NOW, syncedAt: NOW, phase: 'ready', firstRead: null, error: null, servers: [] }
    await page.route('**/api/me/media', (route) => route.fulfill({ json: { accounts: [account], syncing: false, unmatched: 2 } }))
    await page.route('**/api/me/media/server-accounts/7/import?*', (route) =>
      route.fulfill({
        json: {
          ...importPage({ types: [{ type: 'movie', ready: 0 }, { type: 'series', ready: 0 }], unmatched: 2, type: null, filter: 'unmatched', matching: 2 }),
          items: [item(1, 'movie', 'Our Holiday'), item(2, 'series', 'Backyard Chronicles')],
        },
      }),
    )
    await page.goto('/settings/media')
    await section(page).getByRole('link', { name: 'Review unmatched' }).click()
    await expect(page).toHaveURL(/\/media\/import\/7\?filter=unmatched$/)
    const movie = page.getByRole('listitem', { name: 'Our Holiday (2019)' })
    await expect(movie).toContainText('Home on Example Home')
    await expect(movie).toContainText('Plex has no ids for it')
    await expect(movie).toContainText('Home videos can stay unmatched.')
    await expect(movie).toContainText('/media/Our Holiday.mkv')
    const show = page.getByRole('listitem', { name: 'Backyard Chronicles (2019)' })
    await expect(show).toContainText('Plex has no ids for it')
    await expect(show).toContainText('TMDB has no series by this title')
    await expect(show).not.toContainText('Home videos')
  })

  test('without a TMDB key the import page says how many titles wait for it instead of "Nothing new": the administrator gets a link to the key', async ({ page }) => {
    // Made-up answers: Plex is read, its titles are matched, the server has no TMDB key to get them.
    const account = { id: 7, kind: 'plex', name: 'Example', linkedAt: NOW, checkedAt: NOW, syncedAt: NOW, phase: 'ready', firstRead: null, error: null, servers: [] }
    const answers = async (p: Page) => {
      await p.route('**/api/me/media', (route) => route.fulfill({ json: { accounts: [account], syncing: false, unmatched: 0 } }))
      await p.route('**/api/me/media/server-accounts/7/import?*', (route) =>
        route.fulfill({ json: importPage({ noKey: 12 }) }),
      )
    }
    const block = page.getByRole('status').filter({ hasText: 'Framepage can’t get 12 titles from TMDB: the TMDB key isn’t set.' })

    // The administrator (the admin view on): the link to the server settings, where the key is set.
    await page.route('**/api/me', async (route) => {
      const res = await route.fetch()
      const me = (await res.json()) as { preferences: object }
      await route.fulfill({ response: res, json: { ...me, preferences: { ...me.preferences, adminView: true } } })
    })
    await answers(page)
    await page.goto('/media/import/7')
    await expect(block).toBeVisible()
    await expect(block).toContainText('Once it’s set, Read again here gets them.')
    await expect(block.getByRole('link', { name: 'Set the key →' })).toHaveAttribute('href', '/server')
    await expect(block).not.toContainText('Ask your administrator')
    await expect(page.getByText('Nothing to import here until the TMDB key is set.')).toBeVisible()
    await expect(page.getByText('Nothing new here: everything is in Framepage already.')).toHaveCount(0)
    await page.unrouteAll({ behavior: 'wait' })

    // A user: whom to ask, no link.
    await signInAs(page, 'plexNoKey')
    await answers(page)
    await page.goto('/media/import/7')
    await expect(block).toBeVisible()
    await expect(block).toContainText('Ask your administrator to set it. Once it’s set, Read again here gets them.')
    await expect(block.getByRole('link')).toHaveCount(0)
    await expect(page.getByText('Nothing new here: everything is in Framepage already.')).toHaveCount(0)
  })

  test('with a TMDB key, titles not fetched yet are counted with "Read again" instead of "Nothing new", and Read again gets them', async ({ page }) => {
    await signInAs(page, 'plexWaiting')
    const account = { id: 7, kind: 'plex', name: 'Example', linkedAt: NOW, checkedAt: NOW, syncedAt: NOW, phase: 'ready', firstRead: null, error: null, servers: [] }
    const media = { accounts: [account], syncing: false, unmatched: 0 }
    let waiting = 5
    let synced = 0
    await page.route('**/api/me/media', (route) => route.fulfill({ json: media }))
    await page.route('**/api/me/media/sync', (route) => {
      synced++
      waiting = 0 // the read got them
      return route.fulfill({ status: 202, json: media })
    })
    await page.route('**/api/me/media/server-accounts/7/import?*', (route) =>
      route.fulfill({ json: importPage({ waiting }) }),
    )
    await page.goto('/media/import/7')
    const hint = page.getByRole('status').filter({ hasText: '5 titles aren’t fetched yet: press Read again to get them.' })
    await expect(hint).toBeVisible()
    await expect(page.getByText('Nothing here yet: press Read again to get the titles.')).toBeVisible()
    await expect(page.getByText('Nothing new here: everything is in Framepage already.')).toHaveCount(0)
    await expect(page.getByText('the TMDB key isn’t set')).toHaveCount(0)

    await page.getByRole('button', { name: 'Read again' }).click()
    await expect(hint).toHaveCount(0)
    await expect(page.getByText('Nothing new here: everything is in Framepage already.')).toBeVisible()
    expect(synced).toBe(1)
    await page.unrouteAll({ behavior: 'wait' })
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
      libraries: error ? [] : [{ key: '1', title: 'Films', type: 'movie', read: true, supported: true, size: 1204, episodes: null, items: 1204, syncedAt: NOW }],
    })
    const accounts = [
      {
        id: 1,
        kind: 'plex',
        name: 'cabin',
        phase: 'ready',
        linkedAt: NOW,
        checkedAt: NOW,
        syncedAt: NOW,
        firstRead: null,
        error: null,
        servers: [server(11, 'Example Remote', null), server(12, 'Example Cabin', 'address_not_allowed'), server(13, 'Example Garage', 'unreachable', true)],
      },
      { id: 2, kind: 'plex', name: 'old_login', phase: 'ready', linkedAt: NOW, checkedAt: NOW, syncedAt: null, firstRead: null, error: 'token_invalid', servers: [] },
    ]
    await page.route('**/api/me/media', (route) => route.fulfill({ json: { accounts, syncing: false, unmatched: 0 } }))
    await page.goto('/settings/media')
    const s = section(page)

    const servers = s.getByRole('list', { name: 'Plex servers and libraries you can open' }).first()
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
    await expect(s.getByRole('button', { name: 'Connect again' })).toBeVisible()
  })

  test('"Check again" answers at once and shows the check until the background sync ends', async ({ page }) => {
    await freshAccount(page, 'plexProblems')
    const account = (error: string | null, syncedAt: string | null) => ({
      id: 1,
      kind: 'plex',
      name: 'cabin',
      phase: 'ready',
      linkedAt: NOW,
      checkedAt: NOW,
      syncedAt,
      firstRead: null,
      error: null,
      servers: [
        {
          id: 11,
          kind: 'plex',
          name: 'Example Garage',
          owned: true,
          connection: error ? null : { secure: true, type: 'remote' },
          checkedAt: NOW,
          syncedAt,
          error,
          libraries: error ? [] : [{ key: '1', title: 'Films', type: 'movie', read: true, supported: true, size: 3, episodes: null, items: 3, syncedAt }],
        },
      ],
    })
    let state = { accounts: [account('unreachable', null)], syncing: false, unmatched: 0 }
    await page.route('**/api/me/media', (route) => route.fulfill({ json: state }))
    let asked = 0
    await page.route('**/api/me/media/server-accounts/1/refresh', (route) => {
      asked++
      state = { ...state, syncing: true }
      return route.fulfill({ status: 202, json: state })
    })
    await page.goto('/settings/media')
    const s = section(page)
    await expect(s.getByText('The server doesn’t answer')).toBeVisible()
    await s.getByRole('button', { name: 'Check again' }).click()
    // The answer came at once; the check runs in the background and the button says so.
    await expect(s.getByRole('button', { name: 'Checking…' })).toBeDisabled()
    expect(asked).toBe(1)
    // The sync ends: the settings show what it read.
    state = { accounts: [account(null, NOW)], syncing: false, unmatched: 0 }
    await expect(s.getByText('3 movies')).toBeVisible({ timeout: 15_000 })
    await expect(s.getByRole('button', { name: /^(Check again|Checking…)$/ })).toHaveCount(0)
  })

  /** A library of Example Home as GET /api/me/media gives it. */
  const library = (key: string, title: string, type: string, read: boolean, typeOff = false) => ({
    key,
    title,
    type,
    read,
    supported: type === 'movie' || type === 'show',
    typeOff,
    size: 3,
    episodes: type === 'show' ? 7 : null,
    items: read ? 3 : 0,
    syncedAt: read ? NOW : null,
  })
  const homeServer = (libraries: object[]) => ({
    id: 11,
    kind: 'plex',
    name: 'Example Home',
    owned: true,
    connection: { secure: true, type: 'remote' },
    checkedAt: NOW,
    syncedAt: NOW,
    error: null,
    libraries,
  })

  test('a library of a type turned off in Framepage is grey with a link that turns it on; once the type is on it can be chosen, and stays off', async ({ page }) => {
    await freshAccount(page, 'plexProblems')
    let seriesOff = true
    const state = () => ({
      accounts: [
        {
          id: 1,
          kind: 'plex',
          name: 'cabin',
          phase: 'ready',
          linkedAt: NOW,
          checkedAt: NOW,
          syncedAt: NOW,
          firstRead: null,
          error: null,
          servers: [homeServer([library('1', 'Movies', 'movie', true), library('3', 'TV Shows', 'show', false, seriesOff), library('4', 'Music', 'artist', false)])],
        },
      ],
      syncing: false,
      unmatched: 0,
    })
    await page.route('**/api/me/media', (route) => route.fulfill({ json: state() }))
    let chosen: unknown = null
    await page.route('**/api/me/media/server-accounts/1/libraries', (route) => {
      chosen = route.request().postDataJSON()
      return route.fulfill({ json: state() })
    })
    await page.goto('/settings/media')
    const s = section(page)
    await expect(s.getByRole('listitem', { name: 'Example Home' }).getByText('Series are turned off in Framepage')).toBeVisible()

    await s.getByRole('button', { name: 'Choose libraries' }).click()
    const dialog = page.getByRole('dialog', { name: 'Which libraries should Framepage read?' })
    const tv = dialog.getByRole('switch', { name: 'Read TV Shows' })
    await expect(tv).not.toBeChecked()
    await expect(tv).toBeDisabled()
    await expect(dialog.getByRole('listitem').filter({ hasText: 'TV Shows' })).toContainText('3 series · 7 episodes · Series are turned off in Framepage')
    const turnOn = dialog.getByRole('link', { name: 'Turn on series' })
    await expect(turnOn).toHaveText('Turn on')
    await expect(turnOn).toHaveAttribute('href', '/settings/library')
    await expect(dialog.getByRole('switch', { name: 'Read Movies' })).toBeChecked()
    await turnOn.click()
    await expect(page).toHaveURL(/\/settings\/library$/)
    await expect(dialog).toHaveCount(0)

    // Series turned on: TV Shows can be chosen, but stays off until it is.
    seriesOff = false
    await page.goto('/settings/media')
    await expect(s.getByRole('listitem', { name: 'Example Home' }).getByText('Movies', { exact: true })).toBeVisible()
    await expect(s.getByRole('listitem', { name: 'Example Home' }).getByText('Series are turned off in Framepage')).toHaveCount(0)
    await s.getByRole('button', { name: 'Choose libraries' }).click()
    await expect(tv).toBeEnabled()
    await expect(tv).not.toBeChecked()
    await expect(dialog.getByRole('link', { name: 'Turn on series' })).toHaveCount(0)
    await tv.click()
    await dialog.getByRole('button', { name: 'Save' }).click()
    await expect(dialog).toHaveCount(0)
    expect(chosen).toEqual({ libraries: [{ server: 11, key: '1' }, { server: 11, key: '3' }] })
  })

  test('the first choice counts only the libraries that can be read; a server that does not answer can be checked again, and what it reads shows at once', async ({ page }) => {
    await freshAccount(page, 'plexProblems')
    const garage = (answers: boolean) => ({
      id: 12,
      kind: 'plex',
      name: 'Example Garage',
      owned: false,
      connection: answers ? { secure: true, type: 'remote' } : null,
      checkedAt: NOW,
      syncedAt: null,
      error: answers ? null : 'unreachable',
      libraries: answers ? [{ ...library('7', 'Films', 'movie', false), syncedAt: null, items: 0 }] : [],
    })
    const account = (answers: boolean) => ({
      id: 1,
      kind: 'plex',
      name: 'cabin',
      phase: 'choose',
      linkedAt: NOW,
      checkedAt: NOW,
      syncedAt: null,
      firstRead: null,
      error: null,
      servers: [homeServer([library('1', 'Movies', 'movie', false), library('3', 'TV Shows', 'show', false, true), library('4', 'Music', 'artist', false)]), garage(answers)],
    })
    let state = { accounts: [account(false)], syncing: false, unmatched: 0 }
    await page.route('**/api/me/media', (route) => route.fulfill({ json: state }))
    let asked = 0
    await page.route('**/api/me/media/server-accounts/1/refresh', (route) => {
      asked++
      state = { ...state, syncing: true }
      return route.fulfill({ status: 202, json: state })
    })
    await page.goto('/media/import/1')

    // Only Movies can be read: TV Shows' type is off, Music isn't tracked.
    const home = page.getByRole('list', { name: 'Plex libraries on Example Home' })
    await expect(home.getByRole('switch', { name: 'Read Movies' })).toBeChecked()
    await expect(home.getByRole('switch', { name: 'Read TV Shows' })).not.toBeChecked()
    await expect(home.getByRole('switch', { name: 'Read TV Shows' })).toBeDisabled()
    await expect(home.getByRole('link', { name: 'Turn on series' })).toBeVisible()
    await expect(page.getByText('1 of 1 libraries')).toBeVisible()
    await expect(page.getByRole('button', { name: 'Read 1 library' })).toBeEnabled()

    // The server that doesn't answer says so, with Check again.
    const garageProblem = page.getByRole('region', { name: 'Example Garage · shared with you' })
    await expect(garageProblem.getByText('The server doesn’t answer')).toBeVisible()
    await expect(page.getByText('Plex lists no libraries Framepage can read on your servers.')).toHaveCount(0)
    await garageProblem.getByRole('button', { name: 'Check again' }).click()
    await expect(garageProblem.getByRole('button', { name: 'Checking…' })).toBeDisabled()
    expect(asked).toBe(1)

    // The check ends: its library shows on the open page, on like the others of a first choice.
    state = { accounts: [account(true)], syncing: false, unmatched: 0 }
    const friend = page.getByRole('list', { name: 'Plex libraries on Example Garage' })
    await expect(friend.getByRole('switch', { name: 'Read Example Garage · Films' })).toBeChecked({ timeout: 15_000 })
    await expect(garageProblem).toHaveCount(0)
    await expect(page.getByText('2 of 2 libraries')).toBeVisible()
    await expect(page.getByRole('button', { name: 'Read 2 libraries' })).toBeEnabled()
  })

  test('a library read already when its type is turned off says so everywhere, and can still be turned off', async ({ page }) => {
    await freshAccount(page, 'plexProblems')
    // Movies turned off after Movies was read: it is still read, but has no tab.
    const state = {
      accounts: [
        {
          id: 1,
          kind: 'plex',
          name: 'cabin',
          phase: 'ready',
          linkedAt: NOW,
          checkedAt: NOW,
          syncedAt: NOW,
          firstRead: null,
          error: null,
          servers: [homeServer([library('1', 'Movies', 'movie', true, true), library('3', 'TV Shows', 'show', false), library('4', 'Music', 'artist', false)])],
        },
      ],
      syncing: false,
      unmatched: 0,
    }
    await page.route('**/api/me/media', (route) => route.fulfill({ json: state }))
    await page.route('**/api/me/media/server-accounts/1/import?**', (route) =>
      route.fulfill({ json: importPage({ types: [], type: null }) }),
    )

    // The import page: no "reads no library", but why there is nothing, with Turn on.
    await page.goto('/media/import/1')
    await expect(page.getByText('Movies are turned off in Framepage.')).toBeVisible()
    await expect(page.getByText('Framepage still reads these libraries: turned on again, their titles are here.')).toBeVisible()
    await expect(page.getByRole('link', { name: 'Turn on movies' })).toHaveAttribute('href', '/settings/library')
    await expect(page.getByText('Framepage reads no library of this account. Choose some under Libraries.')).toHaveCount(0)

    // Libraries · 1, as the dialog shows it on: on, with the note, and it can be turned off.
    await page.getByRole('button', { name: 'Libraries · 1' }).click()
    const dialog = page.getByRole('dialog', { name: 'Which libraries should Framepage read?' })
    const movies = dialog.getByRole('switch', { name: 'Read Movies' })
    await expect(movies).toBeChecked()
    await expect(movies).toBeEnabled()
    await expect(dialog.getByRole('listitem').filter({ hasText: 'Movies' })).toContainText('Movies are turned off in Framepage')
    await expect(dialog.getByRole('link', { name: 'Turn on movies' })).toBeVisible()
    await movies.click()
    await expect(movies).not.toBeChecked()
    await expect(movies).toBeEnabled()

    // The server card says so too.
    await page.goto('/settings/media')
    await expect(section(page).getByRole('listitem', { name: 'Example Home' }).getByText('Movies are turned off in Framepage')).toBeVisible()
  })

  test('the code step: checks every ten seconds, Code entered, the countdown by the code, a new code under a veil and Cancel', async ({ page }) => {
    await freshAccount(page, 'plexDialog')
    // The page's clock is the test's, and an hour behind the server's: the
    // countdown comes from the server's expiresIn, not from that clock. It
    // runs, and the test moves it forward to the next check or past the
    // expiry. (Paused, it would hold the app's own timers too.)
    await page.clock.install({ time: Date.now() - 60 * 60_000 })
    const codes = ['X7KQ', 'M4PZ', 'R2DW']
    let started = 0
    // A held answer stands for a slow plex.tv, for the start and for the checks.
    let startHold: Promise<void> | null = null
    let startRelease = () => {}
    await page.route('**/api/me/media/plex/pin', async (route) => {
      const n = started++
      if (startHold) await startHold
      return route.fulfill(madeUpPin(`pin${n}`, codes[n]))
    })
    const checks: string[] = []
    let hold: Promise<void> | null = null
    let release = () => {}
    await page.route('**/api/me/media/plex/pin/*', async (route) => {
      checks.push(route.request().url().split('/').pop()!)
      if (hold) await hold
      return route.fulfill(NOT_YET)
    })
    await page.goto('/settings/media')
    const connect = section(page).getByRole('button', { name: 'Connect Plex' })
    await connect.focus()
    startHold = new Promise((resolve) => (startRelease = resolve))
    await page.keyboard.press('Enter')

    const step = steps(page)
    const panel = step.getByTestId('plex-code-panel')
    const code = step.getByLabel('Code')
    const entered = step.getByRole('button', { name: 'Code entered' })
    // The whole step's height: the same while a code is got, waits, is checked and expired.
    const height = async () => (await step.boundingBox())!.height

    // The first code: a placeholder of the code's size under a veil, and Code entered can't be pressed yet.
    await expect(step.getByRole('status').filter({ hasText: 'Getting a code from plex.tv…' })).toBeVisible()
    await expect(panel).toHaveAttribute('aria-busy', 'true')
    await expect(entered).toBeDisabled()
    await expect(code).toHaveCount(0)
    const placeholder = await height()
    startHold = null
    startRelease()
    await expect(code).toHaveText('X7KQ')
    await expect(panel).not.toHaveAttribute('aria-busy')
    await expect(entered).toBeEnabled()
    expect(await height()).toBe(placeholder)

    await expect(step.getByText('Open plex.tv/link and enter this code')).toBeVisible()
    // The code's countdown, under the code, by the server's expiresIn: never more than 15:00.
    const expires = step.getByText(/^Expires in /)
    await expect(expires).toHaveText(/^Expires in (15:00|14:\d\d)$/)
    const codeBox = (await code.boundingBox())!
    const expiresBox = (await expires.boundingBox())!
    expect(expiresBox.y).toBeGreaterThanOrEqual(codeBox.y + codeBox.height)
    expect(expiresBox.y).toBeLessThan(codeBox.y + codeBox.height + 16)
    expect(Math.abs(expiresBox.x - codeBox.x)).toBeLessThan(2)
    const every = step.getByText(/^Checking every 10 seconds… next check in ([1-9]|10) s$/)
    const now = step.getByText('Checking now…')
    await expect(every).toBeVisible()
    await expect(now).toBeHidden()
    const waiting = await height()

    // The automatic check, ten seconds later, says "Checking now…" in the same
    // place, and doesn't press the button.
    hold = new Promise((resolve) => (release = resolve))
    await page.clock.fastForward(10_000)
    await expect.poll(() => checks.length).toBe(1)
    await expect(now).toBeVisible()
    await expect(every).toBeHidden()
    expect(await height()).toBe(waiting)
    await expect(entered).toBeEnabled()
    await expect(step.getByRole('button', { name: 'Connecting to Plex…' })).toHaveCount(0)
    // A quick answer: "Checking now…" still stays 1.5 s after the check started, then the next countdown.
    const answered = page.waitForResponse('**/api/me/media/plex/pin/pin0')
    hold = null
    release()
    await answered
    await expect(now).toBeVisible()
    await page.clock.fastForward(1500)
    await expect(now).toBeHidden()
    // Ten seconds from the start of one check to the start of the next: the 1.5 s are part of them.
    await expect(step.getByText(/^Checking every 10 seconds… next check in [1-9] s$/)).toBeVisible()
    expect(await height()).toBe(waiting)
    await expect(step.getByText('Not entered yet — we keep checking.')).toHaveCount(0)
    const first = checks.length
    await page.clock.fastForward(8500)
    await expect.poll(() => checks.length).toBe(first + 1)
    await page.clock.fastForward(1500)
    await expect(every).toBeVisible()

    // Code entered asks at once and says so; not entered yet: the page keeps checking.
    hold = new Promise((resolve) => (release = resolve))
    const before = checks.length
    await entered.click()
    await expect(step.getByRole('button', { name: 'Connecting to Plex…' })).toBeDisabled()
    await expect.poll(() => checks.length).toBe(before + 1)
    hold = null
    release()
    await expect(step.getByRole('status').filter({ hasText: 'Not entered yet — we keep checking.' })).toBeVisible()
    await expect(entered).toBeEnabled()
    const afterPress = checks.length
    await page.clock.fastForward(1500)
    await page.clock.fastForward(10_000)
    await expect.poll(() => checks.length).toBeGreaterThan(afterPress)

    // The countdown: the last minute is read out once; when the code expires,
    // the panel says so in the code's place with Get a new code, the checks
    // stop, and the step keeps its height.
    await page.clock.fastForward('10:00')
    await expect(expires).toHaveText(/^Expires in 4:\d\d$/)
    await expect(step.getByRole('status').filter({ hasText: 'The code expires in a minute.' })).toHaveCount(0)
    await page.clock.fastForward('04:05')
    await expect(step.getByRole('status').filter({ hasText: 'The code expires in a minute.' })).toHaveCount(1)
    await page.clock.fastForward('01:00')
    await expect(step.getByRole('status').filter({ hasText: 'The code expired.' })).toHaveCount(1)
    await expect(panel.getByText('The code expired.')).toBeVisible()
    await expect(code).toHaveAttribute('aria-disabled', 'true')
    await expect(entered).toBeDisabled()
    await expect(step.getByRole('button', { name: 'Copy code' })).toHaveCount(0)
    await expect(step.getByRole('button', { name: 'Get a new code' })).toHaveCount(1)
    await expect(expires).toBeHidden()
    await expect(every).toBeHidden()
    expect(await height()).toBe(waiting)
    const asked = checks.length
    await page.clock.fastForward(30_000)
    await page.waitForTimeout(300)
    expect(checks.length).toBe(asked)

    // A new code: the panel stays in its place and size under a veil, the old
    // code under it, until the new code comes with a new countdown.
    startHold = new Promise((resolve) => (startRelease = resolve))
    await step.getByRole('button', { name: 'Get a new code' }).click()
    await expect(step.getByRole('status').filter({ hasText: 'Getting a new code…' })).toBeVisible()
    await expect(panel).toHaveAttribute('aria-busy', 'true')
    await expect(code).toHaveText('X7KQ')
    expect(await height()).toBe(waiting)
    await expect(step.getByRole('button', { name: 'Get a new code' })).toBeDisabled()
    startHold = null
    startRelease()
    await expect(code).toHaveText('M4PZ')
    await expect(panel).not.toHaveAttribute('aria-busy')
    await expect(step.getByText('Getting a new code…')).toHaveCount(0)
    await expect(code).not.toHaveAttribute('aria-disabled')
    await expect(expires).toHaveText(/^Expires in (15:00|14:\d\d)$/)
    expect(await height()).toBe(waiting)
    await page.clock.fastForward(10_000)
    await expect.poll(() => checks.at(-1)).toBe('pin1')

    // A new code also while the old one still works: the old one is given up.
    await page.clock.fastForward(1500)
    startHold = new Promise((resolve) => (startRelease = resolve))
    await step.getByRole('button', { name: 'Get a new code' }).click()
    await expect(step.getByRole('status').filter({ hasText: 'Getting a new code…' })).toBeVisible()
    await expect(code).toHaveText('M4PZ')
    await expect(entered).toBeDisabled()
    expect(await height()).toBe(waiting)
    startHold = null
    startRelease()
    await expect(code).toHaveText('R2DW')
    await expect(entered).toBeEnabled()
    expect(await height()).toBe(waiting)
    await page.clock.fastForward(10_000)
    await expect.poll(() => checks.at(-1)).toBe('pin2')
    expect(started).toBe(3)

    // Cancel collapses the steps and gives the focus back to Connect Plex.
    await step.getByRole('button', { name: 'Cancel' }).click()
    await expect(step).toHaveCount(0)
    await expect(connect).toBeFocused()
  })

  test('the note for a Plex Home opens by a press, the mouse and the keyboard', async ({ page }) => {
    await freshAccount(page, 'plexDialog')
    await page.route('**/api/me/media/plex/pin', (route) => route.fulfill(madeUpPin('abc', 'X7KQ')))
    await page.route('**/api/me/media/plex/pin/abc', (route) => route.fulfill(NOT_YET))
    await page.goto('/settings/media')
    await section(page).getByRole('button', { name: 'Connect Plex' }).click()
    const step = steps(page)
    await expect(step.getByLabel('Code')).toHaveText('X7KQ')

    // The note for those whose profile is in someone else's Plex Home: a press opens and closes it.
    const info = step.getByRole('button', { name: 'Watching in someone else’s Plex Home? Read this first' })
    const note = page.getByRole('tooltip')
    await expect(note).toHaveCount(0)
    await info.click()
    await expect(note).toContainText(
      'Send this code and the link plex.tv/link to the owner of that Plex Home. They open the link while signed in to their own account and enter the code. Then pick your profile in the next step.',
    )
    await expect(note).not.toContainText('Your own Plex')
    const noteLink = note.locator('a', { hasText: 'plex.tv/link' })
    await expect(noteLink).toHaveAttribute('href', 'https://plex.tv/link')
    await expect(noteLink).toHaveAttribute('target', '_blank')
    await expect(noteLink).toHaveAttribute('rel', 'noopener noreferrer')
    await expect(info).toHaveAttribute('aria-expanded', 'true')
    await expect(info).toHaveAttribute('aria-describedby', (await note.getAttribute('id'))!)
    // It stays when the pointer leaves; another press closes it.
    await page.mouse.move(0, 0)
    await expect(note).toBeVisible()
    await info.click()
    await expect(note).toHaveCount(0)
    await expect(info).toHaveAttribute('aria-expanded', 'false')
    // A press elsewhere closes it too.
    await info.click()
    await expect(note).toBeVisible()
    await step.getByText('Open plex.tv/link and enter this code').click()
    await expect(note).toHaveCount(0)
    // The mouse over it opens it, and leaving closes it.
    await info.hover()
    await expect(note).toBeVisible()
    await page.mouse.move(0, 0)
    await expect(note).toHaveCount(0)
    // The keyboard: the focus opens it, Escape closes it and the focus stays, Tab away closes it.
    await step.getByRole('link', { name: 'Open plex.tv/link' }).focus()
    await page.keyboard.press('Tab')
    await expect(info).toBeFocused()
    await expect(note).toBeVisible()
    await page.keyboard.press('Escape')
    await expect(note).toHaveCount(0)
    await expect(info).toBeFocused()
    await expect(step).toBeVisible()
    // The note has a link of its own: Tab goes into it, Escape from there gives the focus back to the button.
    await page.keyboard.press('Shift+Tab')
    await page.keyboard.press('Tab')
    await expect(note).toBeVisible()
    await page.keyboard.press('Tab')
    await expect(noteLink).toBeFocused()
    await expect(note).toBeVisible()
    await page.keyboard.press('Escape')
    await expect(note).toHaveCount(0)
    await expect(info).toBeFocused()
    // Tab out of the link goes on after the button; Shift+Tab goes back to before it.
    await page.keyboard.press('Shift+Tab')
    await page.keyboard.press('Tab')
    await page.keyboard.press('Tab')
    await expect(noteLink).toBeFocused()
    await page.keyboard.press('Tab')
    await expect(note).toHaveCount(0)
    await expect(info).not.toBeFocused()
    await expect(step.getByRole('link', { name: 'Open plex.tv/link' })).not.toBeFocused()
    await info.focus()
    await page.keyboard.press('Tab')
    await expect(noteLink).toBeFocused()
    await page.keyboard.press('Shift+Tab')
    await expect(note).toHaveCount(0)
    await expect(step.getByRole('link', { name: 'Open plex.tv/link' })).toBeFocused()
  })

  test('on a 390 px phone the steps are one column and the note fits', async ({ page }) => {
    await freshAccount(page, 'plexDialog')
    await page.setViewportSize({ width: 390, height: 844 })
    await page.clock.install()
    await page.route('**/api/me/media/plex/pin', (route) => route.fulfill(madeUpPin('abc', 'X7KQ')))
    await page.route('**/api/me/media/plex/pin/abc', (route) => route.fulfill(NOT_YET))
    await page.goto('/settings/media')
    await section(page).getByRole('button', { name: 'Connect Plex' }).click()
    const step = steps(page)
    await expect(step.getByLabel('Code')).toHaveText('X7KQ')
    const fits = () => page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)
    expect(await fits()).toBe(true)
    // On a phone the chain gives way to one line.
    await expect(step.getByText('Step 1 of 2 · Code')).toBeVisible()
    await expect(step.getByRole('list', { name: 'Steps' })).toBeHidden()
    const box = (await step.boundingBox())!
    expect(box.x).toBeGreaterThanOrEqual(0)
    expect(box.x + box.width).toBeLessThanOrEqual(390)
    // A tap opens the note, inside the screen; another closes it.
    const info = step.getByRole('button', { name: /Read this first$/ })
    await info.click()
    const note = page.getByRole('tooltip')
    await expect(note).toBeVisible()
    const n = (await note.boundingBox())!
    expect(n.x).toBeGreaterThanOrEqual(0)
    expect(n.x + n.width).toBeLessThanOrEqual(390)
    await info.click()
    await expect(note).toHaveCount(0)
    // Expired, the step keeps its height: the code's place says so, with Get a new code.
    const waiting = box.height
    await page.clock.fastForward('15:00')
    await expect(step.getByTestId('plex-code-panel').getByText('The code expired.')).toBeVisible()
    await expect(step.getByRole('button', { name: 'Get a new code' })).toBeVisible()
    expect((await step.boundingBox())!.height).toBe(waiting)
    expect(await fits()).toBe(true)
    await step.getByRole('button', { name: 'Cancel' }).click()
    await expect(step).toHaveCount(0)
  })

  test('after the sign-in failed, the old code is no longer shown', async ({ page }) => {
    await freshAccount(page, 'plexFailed')
    let id = 'abc'
    let startAnswer: { status: number; json: object } | null = null
    await page.route('**/api/me/media/plex/pin', (route) => route.fulfill(startAnswer ?? madeUpPin(id, 'X7KQ')))
    let answer = { status: 200, ...NOT_YET } as { status: number; json: object }
    await page.route('**/api/me/media/plex/pin/*', (route) => route.fulfill(answer))
    await page.goto('/settings/media')
    await section(page).getByRole('button', { name: 'Connect Plex' }).click()
    const step = steps(page)
    const code = step.getByLabel('Code')
    await expect(code).toBeVisible()

    answer = { status: 502, json: { error: { code: 'plex_unavailable', message: 'plex.tv is unavailable' } } }
    await step.getByRole('button', { name: 'Code entered' }).click()
    await expect(step.getByRole('alert')).toHaveText('plex.tv doesn’t answer right now. Try again in a minute.')
    // A passing error: the code still works.
    await expect(code).toBeVisible()
    await expect(code).not.toHaveAttribute('aria-disabled')

    // plex.tv says the code expired: it fades and a new one is offered.
    answer = { status: 410, json: { error: { code: 'pin_expired', message: 'The sign-in expired' } } }
    await step.getByRole('button', { name: 'Code entered' }).click()
    await expect(step.getByRole('status').filter({ hasText: 'The code expired.' })).toBeVisible()
    await expect(code).toHaveAttribute('aria-disabled', 'true')
    await expect(step.getByRole('alert')).toHaveCount(0)

    // The server no longer knows the sign-in (a restart): the old code goes.
    id = 'def'
    answer = { status: 404, json: { error: { code: 'pin_not_found', message: 'No such sign-in' } } }
    await step.getByRole('button', { name: 'Get a new code' }).click()
    await expect(code).not.toHaveAttribute('aria-disabled')
    await step.getByRole('button', { name: 'Code entered' }).click()
    await expect(step.getByRole('alert')).toBeVisible()
    await expect(code).toBeHidden()
    await expect(step.getByRole('button', { name: 'Start again' })).toBeVisible()

    // plex.tv doesn't give a new code: no veil, the error, and Start again.
    startAnswer = { status: 502, json: { error: { code: 'plex_unavailable', message: 'plex.tv is unavailable' } } }
    await step.getByRole('button', { name: 'Start again' }).click()
    await expect(step.getByRole('alert')).toHaveText('plex.tv doesn’t answer right now. Try again in a minute.')
    await expect(step.locator('[aria-busy]')).toHaveCount(0)
    await expect(code).toBeHidden()
    await expect(step.getByRole('button', { name: 'Start again' })).toBeEnabled()
  })

  test('a Plex Home profile with a PIN: a wrong PIN is told, the right one connects it, and no other user can take it', async ({ page }) => {
    await freshAccount(page, 'plexTeen')
    const tokens = (await (await page.request.get(`${TMDB_FAKE_URL}/fake/plex/tokens`)).json()) as { teenPin: string }
    const wrong = String((Number(tokens.teenPin) + 1) % 10_000).padStart(4, '0')
    await page.goto('/settings/media')
    await openCodeStep(page)
    const who = steps(page)
    await expect(who.getByText('This Plex account has several profiles.')).toBeVisible()
    const profiles = who.getByRole('group', { name: 'Plex profiles' })
    const connect = who.getByRole('button', { name: 'Connect' })
    await expect(connect).toBeDisabled()
    // The PIN is asked only after Connect, in a step of its own; Back returns to the profiles.
    await profiles.getByRole('radio', { name: /^Teen/ }).check()
    const pin = who.getByLabel('PIN of Teen')
    await expect(pin).toHaveCount(0)
    await connect.click()
    await expect(who.getByText('The profile Teen has a PIN. Enter it to connect the profile.')).toBeVisible()
    await expect(pin).toBeFocused()
    await expect(profiles).toBeHidden()
    await expect(connect).toBeDisabled()
    await who.getByRole('button', { name: 'Back' }).click()
    await expect(pin).toHaveCount(0)
    await expect(profiles.getByRole('radio', { name: /^Teen/ })).toBeChecked()
    await connect.click()
    await pin.fill(wrong)
    await connect.click()
    await expect(who.getByText('Wrong PIN. Try again.')).toBeVisible()
    await pin.fill(tokens.teenPin)
    await connect.click()
    // Connected: its import page, where the libraries Teen can open on the owner's server are chosen once its servers are read.
    await expect(page).toHaveURL(/\/media\/import\/\d+$/)
    await expect(page.getByText('Plex account Teen')).toBeVisible()
    const home = page.getByRole('list', { name: 'Plex libraries on Example Home' })
    await expect(home.getByRole('listitem').first()).toHaveText('Example Home · shared with you', { timeout: 30_000 })

    // Another user can't connect the same profile.
    await freshAccount(page, 'plexFailed')
    await page.goto('/settings/media')
    await openCodeStep(page)
    await profiles.getByRole('radio', { name: /^Teen/ }).check()
    await connect.click()
    await who.getByLabel('PIN of Teen').fill(tokens.teenPin)
    await connect.click()
    // The sign-in ends: a new code is needed to try another profile.
    const ended = steps(page)
    await expect(ended.getByLabel('Code')).toHaveCount(0)
    await expect(ended.getByRole('alert')).toHaveText('This Plex profile is already connected to another Framepage account.')
    await expect(ended.getByRole('button', { name: 'Start again' })).toBeVisible()
  })

  test('an account without a Plex Home is connected at once, and can be disconnected', async ({ page }) => {
    await freshAccount(page, 'plexFriend')
    await codeEnteredBy(page, 'friend')
    try {
      await page.goto('/settings/media')
      await openCodeStep(page)
      // No profile to choose: its import page opens at once.
      await expect(page).toHaveURL(/\/media\/import\/\d+$/)
      await expect(page.getByText('Plex account friend')).toBeVisible()
      await page.getByRole('link', { name: 'Settings · Media servers' }).click()
      const s = section(page)
      await expect(s.getByRole('heading', { name: 'Plex account friend' })).toBeVisible()
      await s.getByRole('button', { name: 'Disconnect' }).click()
      await page.getByRole('dialog', { name: 'Disconnect friend?' }).getByRole('button', { name: 'Disconnect' }).click()
      await expect(page.getByText('Plex disconnected.')).toBeVisible()
      await expect(s.getByRole('button', { name: 'Connect Plex' })).toBeVisible()
    } finally {
      await codeEnteredBy(page, 'owner')
    }
  })

  test('when the answer of the profile choice is lost, the page finds the connected profile instead of an error', async ({ page }) => {
    await freshAccount(page, 'plexKid')
    // The server connects the profile, but its answer never reaches the browser (a proxy's timeout, a dropped connection).
    let chosen = 0
    let release = () => {}
    const hold = new Promise<void>((resolve) => (release = resolve))
    await page.route('**/api/me/media/plex/pin/*/profile', async (route) => {
      chosen++
      await hold
      const res = await route.fetch()
      expect(res.status()).toBe(200)
      await route.abort('connectionreset')
    })
    await page.goto('/settings/media')
    await openCodeStep(page)
    const who = steps(page)
    await who.getByRole('group', { name: 'Plex profiles' }).getByRole('radio', { name: /^Kid/ }).check()
    await who.getByRole('button', { name: 'Connect' }).click()
    // While it connects, the button says so.
    await expect(who.getByRole('button', { name: 'Connecting to Plex…' })).toBeDisabled()
    release()
    await expect(page).toHaveURL(/\/media\/import\/\d+$/)
    await expect(page.getByText('Plex account Kid')).toBeVisible()
    expect(chosen).toBe(1)
    // Free the Kid profile again.
    await freshAccount(page, 'plexKid')
  })

  test('an administrator has no Media servers screen of their own: Plex is connected in their settings', async ({ page }) => {
    await startOwnSession(page, ADMIN.email, ADMIN.password)
    await page.goto('/')
    await expect(page.locator('a[href="/media-servers"]')).toHaveCount(0)
    await page.goto('/media-servers')
    await expect(page).not.toHaveURL(/\/media-servers/)
    await page.goto('/settings/media')
    await expect(section(page).getByRole('button', { name: 'Connect Plex' }).or(section(page).getByRole('heading', { name: /^Plex account / }))).toBeVisible()
  })

  // "On your server" (the Mine card and My movies). These connect the fake Plex too, so they
  // never run beside the test above: the tests of this file run one after another.
  const ARRIVAL = 329865 // on Example Home
  const INCEPTION = 27205 // on Example Home
  const ALADDIN = 812 // on no server
  const PARASITE = 496243 // on Example Friend
  const SEVERANCE = 95396 // a series on Example Home

  /** Connects the owner's profile of the fake Plex (it takes the code on the first check) and waits for the first sync. */
  async function connectPlex(page: Page) {
    // A Plex nobody used: what earlier tests played would come as the first connection's suggestions.
    expect((await page.request.post(`${TMDB_FAKE_URL}/fake/plex/forget`, { data: {} })).status()).toBe(204)
    const pin = await page.request.post('/api/me/media/plex/pin', { headers: JSON_HEADERS })
    expect(pin.status()).toBe(201)
    const { id } = (await pin.json()) as { id: string }
    const entered = await page.request.post(`/api/me/media/plex/pin/${id}`, { headers: JSON_HEADERS })
    expect(((await entered.json()) as { state: string }).state).toBe('choose_profile')
    const linked = await page.request.post(`/api/me/media/plex/pin/${id}/profile`, { headers: JSON_HEADERS, data: { profileId: OWNER_PROFILE } })
    expect(((await linked.json()) as { state: string }).state).toBe('linked')
    await chooseEveryLibrary(page)
  }

  type MediaAnswer = {
    syncing: boolean
    accounts: {
      id: number
      phase: string
      checkedAt: string | null
      servers: { id: number; error: string | null; libraries: { key: string; supported: boolean }[] }[]
    }[]
  }

  /**
   * Once the account's servers are read, chooses every library Framepage can
   * read, waits for their first read and opens the import page (its notice
   * in the bell goes).
   */
  async function chooseEveryLibrary(page: Page) {
    const media = async () => (await (await page.request.get('/api/me/media')).json()) as MediaAnswer
    await expect.poll(async () => (await media()).accounts[0]?.checkedAt != null, { timeout: 30_000 }).toBe(true)
    const account = (await media()).accounts[0]
    const libraries = account.servers.flatMap((s) => (s.error === null ? s.libraries.filter((l) => l.supported).map((l) => ({ server: s.id, key: l.key })) : []))
    const chosen = await page.request.put(`/api/me/media/server-accounts/${account.id}/libraries`, { headers: JSON_HEADERS, data: { libraries } })
    expect(chosen.status(), await chosen.text()).toBe(200)
    await expect
      .poll(
        async () => {
          const m = await media()
          return !m.syncing && m.accounts[0]?.phase === 'ready'
        },
        { timeout: 60_000 },
      )
      .toBe(true)
    const opened = await page.request.get(`/api/me/media/server-accounts/${account.id}/import`)
    expect(opened.status(), await opened.text()).toBe(200)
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

  async function addToLibrary(page: Page, tmdbId: number, status: string, series = false) {
    const id = series ? seriesPath(tmdbId).replace('/series/', '') : movieId(tmdbId)
    const res = await page.request.post('/api/library?lang=en', { data: { id, status }, headers: JSON_HEADERS })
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

    // Not in the library yet or in it: the label is there either way, above the status.
    await expect(mineOf(page).getByText('This movie isn’t in your library.')).toBeVisible()
    await addToLibrary(page, ARRIVAL, 'planning')
    await page.reload()
    await expect(mineOf(page).getByRole('link', { name: /^On your server/ })).toBeVisible()
    await expect(mineOf(page).getByRole('button', { name: /Plan to watch/ })).toBeVisible()
    // Removing it from the library: the focus goes to "Add to library", not to the label above it.
    const remove = mineOf(page).getByRole('button', { name: 'Remove from library' })
    await remove.focus()
    await page.keyboard.press('Enter')
    await expect(remove).toHaveCount(0)
    await expect(mineOf(page).getByRole('button', { name: 'Add to library', exact: true })).toBeFocused()
    await addToLibrary(page, ARRIVAL, 'planning')
    await page.reload()

    // A movie that is on none of the user's servers has no label.
    await gotoMovie(page, ALADDIN)
    await expect(mineOf(page).getByText('This movie isn’t in your library.')).toBeVisible()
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
      // Clicked only in the phone layout: before the browser reports the new width, the button is the wide layout's, about to be replaced.
      await expect(page.getByRole('toolbar', { name: 'My movie' })).toBeVisible()
      await mine.getByRole('button', { name: 'On your server' }).click()
      await expect(servers).toBeVisible()
      expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(true)
    } finally {
      await said('plex://movie/5d776ae2594b2b001e6dbc45', ['imdb://tt6751668', 'tmdb://496243', 'tvdb://4390'])
    }
  })

  test('My movies and My series filter by on my server, with the status counts following', async ({ page }) => {
    await freshAccount(page, 'plexBadge')
    await connectPlex(page)
    await addToLibrary(page, ARRIVAL, 'planning')
    await addToLibrary(page, INCEPTION, 'completed')
    await addToLibrary(page, ALADDIN, 'planning')
    await addToLibrary(page, PARASITE, 'dropped')
    await addToLibrary(page, SEVERANCE, 'watching', true)

    await page.goto('/movies')
    const filter = page.getByRole('group', { name: 'On your servers' })
    const list = page.getByRole('list', { name: 'My movies' })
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
    // The categories count what the filter leaves too (Aladdin, an animation, is off the servers).
    const categories = page.getByRole('group', { name: 'Filter by category' })
    await expect(categories.getByRole('button', { name: /^All\s*3$/ })).toBeVisible()
    await expect(categories.getByRole('button', { name: /^Animation\s*0$/ })).toBeVisible()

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
    await page.goto('/movies')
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

  test('on a 390 px phone the server filter fits in My movies and My series', async ({ page }) => {
    await freshAccount(page, 'plexBadge')
    await connectPlex(page)
    await addToLibrary(page, ARRIVAL, 'planning')
    await addToLibrary(page, SEVERANCE, 'watching', true)
    await page.setViewportSize({ width: 390, height: 844 })
    for (const path of ['/movies', '/series']) {
      await page.goto(path)
      await expectFilterFits(page, 'On your servers')
      await page.getByRole('group', { name: 'On your servers' }).getByRole('button', { name: 'Not on my server' }).click()
      await expectFilterFits(page, 'On your servers')
    }
  })

  test('without a server there is no filter and no label', async ({ page }) => {
    await freshAccount(page, 'plexBadgeNone')
    await addToLibrary(page, ARRIVAL, 'planning')
    await page.goto('/movies')
    await expect(page.getByRole('list', { name: 'My movies' }).getByRole('listitem')).toHaveCount(1)
    await expect(page.getByRole('group', { name: 'On your servers' })).toHaveCount(0)
    await expect(page.getByText('On your server')).toHaveCount(0)
    await gotoMovie(page, ARRIVAL)
    await expect(mineOf(page).getByText('On your server')).toHaveCount(0)
  })

  // What you did in Plex, as information: Plex's rating beside yours, the progress and the history line.
  const INTERSTELLAR = 157336 // Example Home's key 5

  test('Home shows how far a movie being watched got in Plex', async ({ page }) => {
    await freshAccount(page, 'plexBadge')
    await connectPlex(page)
    // The account is shared with other Plex tests: whatever its library held, both are Watching now.
    for (const id of [INCEPTION, INTERSTELLAR]) {
      await addToLibrary(page, id, 'watching')
      const set = await page.request.patch(`/api/library/${movieId(id)}`, { data: { status: 'watching' }, headers: JSON_HEADERS })
      expect(set.status()).toBe(200)
    }
    // In Plex: Inception stopped at 40 %; Interstellar not started.
    const at = Date.UTC(2025, 2, 12, 12, 0) / 1000
    expect((await page.request.post(`${TMDB_FAKE_URL}/fake/plex/play`, { data: { server: 'home', account: 'owner', key: '4', progress: 0.4, at } })).status()).toBe(204)
    await syncAgain(page)
    await expect
      .poll(async () => {
        const body = (await (await page.request.get('/api/library?status=watching')).json()) as { items: { id: string; serverProgress: { percent: number } | null }[] }
        return body.items.find((i) => i.id === movieId(INCEPTION))?.serverProgress?.percent ?? null
      }, { timeout: 30_000 })
      .toBe(40)

    await page.goto('/')
    const movies = page.getByRole('region', { name: 'Continue watching' }).getByRole('list', { name: 'Movies' })
    const inception = movies.getByRole('listitem').filter({ hasText: 'Inception' })
    await expect(inception).toContainText('In Plex: 40%')
    await expect(inception.getByRole('progressbar', { name: 'Progress in Plex' })).toHaveAttribute('aria-valuenow', '40')
    await expect(movies.getByRole('listitem').filter({ hasText: 'Interstellar' }).getByRole('progressbar')).toHaveCount(0)

    // The next tests add these movies with statuses of their own.
    for (const id of [INCEPTION, INTERSTELLAR]) {
      expect((await page.request.delete(`/api/library/${movieId(id)}`, { headers: JSON_HEADERS })).status()).toBe(200)
    }
  })

  test('a play and a rating in Plex show on the movie page after "Sync now", and your own rating stays', async ({ page }) => {
    await freshAccount(page, 'plexBadge')
    await connectPlex(page)
    await addToLibrary(page, INTERSTELLAR, 'completed')
    const rated = await page.request.patch(`/api/library/${movieId(INTERSTELLAR)}`, { data: { rating: 6 }, headers: JSON_HEADERS })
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

    test('the steps of connecting Plex read in Russian', async ({ page }) => {
      await freshAccount(page, 'plexDialog')
      // The page's clock an hour ahead: the code still lives its 15 minutes.
      await page.clock.install({ time: Date.now() + 60 * 60_000 })
      await page.route('**/api/me/media/plex/pin', (route) => route.fulfill(madeUpPin('abc', 'X7KQ')))
      await page.route('**/api/me/media/plex/pin/abc', (route) => route.fulfill(NOT_YET))
      await page.goto('/settings/media')
      const s = page.getByRole('region', { name: 'Медиасерверы' })
      await s.getByRole('button', { name: 'Подключить Plex' }).click()
      const step = s.getByRole('region', { name: 'Подключение Plex' })
      await expect(step.getByText('Откройте plex.tv/link и введите этот код')).toBeVisible()
      await expect(step.getByText(/^Действует ещё (15:00|14:\d\d)$/)).toBeVisible()
      await expect(step.getByText(/^Проверяем каждые 10 секунд… следующая проверка через ([1-9]|10) с$/)).toBeVisible()
      await step.getByRole('button', { name: 'Смотрите в чужом Plex Home? Сначала прочитайте это' }).click()
      await expect(page.getByRole('tooltip')).toContainText('Отправьте этот код и ссылку plex.tv/link владельцу Plex Home')
      await step.getByRole('button', { name: 'Код введён' }).click()
      await expect(step.getByText('Код ещё не введён — продолжаем проверять.')).toBeVisible()
    })

    test('the label and the filter read in Russian', async ({ page }) => {
      await freshAccount(page, 'plexBadge')
      await connectPlex(page)
      await addToLibrary(page, ARRIVAL, 'planning')
      await addToLibrary(page, SEVERANCE, 'watching', true)
      await gotoMovie(page, ARRIVAL)
      await expect(page.getByRole('link', { name: /^Есть у вас/ })).toBeVisible()
      await page.setViewportSize({ width: 390, height: 844 })
      await page.goto('/movies')
      await expectFilterFits(page, 'Есть у вас')
      await page.goto('/series')
      await expectFilterFits(page, 'Есть у вас')
      await page.goto('/movies')
      const filter = page.getByRole('group', { name: 'Есть у вас' })
      await expect(filter.getByRole('button', { name: 'Любой сервер' })).toBeVisible()
      await filter.getByRole('button', { name: 'Нет на моём сервере' }).click()
      await expect(filter.getByRole('button', { name: 'Нет на моём сервере' })).toHaveAttribute('aria-pressed', 'true')
      await expect(page).toHaveURL(/[?&]server=no\b/)
      await filter.getByRole('button', { name: 'На моём сервере', exact: true }).click()
      await expect(page).toHaveURL(/[?&]server=yes\b/)
      await expect(page.getByRole('list', { name: 'Мои фильмы' }).getByText('Есть у вас').first()).toBeAttached()
    })
  })

  const TOTAL_RECALL = 861 // Example Home's key 7; no other test plays it

  test('a play and ratings in Plex come as suggestions in the bell and on the movie page; only Accept changes the library', async ({ page }) => {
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
    await addToLibrary(page, SEVERANCE, 'planning', true)
    const planned = await page.request.patch(`/api/library/${id}`, { data: { status: 'planning' }, headers: JSON_HEADERS })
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

  test('the first connection: its progress and the bell says the titles are ready to import; later plays come to the sync screen', async ({ page }) => {
    test.setTimeout(120_000)
    // The tests before connect the same Plex account as another user: free it.
    await freshAccount(page, 'plexBadge')
    await freshAccount(page, 'plexSync')
    const fake = (control: string, data: object) => page.request.post(`${TMDB_FAKE_URL}/fake/plex/${control}`, { data })
    expect((await fake('forget', {})).status()).toBe(204)
    // What the account did in Plex before it was connected: it waits on the import page.
    const at = Date.UTC(2026, 6, 1, 20, 0) / 1000
    expect((await fake('play', { server: 'home', account: 'owner', key: '8', at: at - 3600 })).status()).toBe(204) // Total Recall (2012), watched

    // Connected: the libraries are chosen on the import page, which then shows the read while it runs
    // (the fake answers slowly meanwhile, so the read lasts long enough to be seen).
    const pin = await page.request.post('/api/me/media/plex/pin', { headers: JSON_HEADERS })
    const { id } = (await pin.json()) as { id: string }
    const entered = await page.request.post(`/api/me/media/plex/pin/${id}`, { headers: JSON_HEADERS })
    expect(entered.status(), await entered.text()).toBe(200)
    const linked = await page.request.post(`/api/me/media/plex/pin/${id}/profile`, { headers: JSON_HEADERS, data: { profileId: OWNER_PROFILE } })
    expect(linked.status(), await linked.text()).toBe(200)
    const { accountId } = (await linked.json()) as { accountId: number }
    await page.goto(`/media/import/${accountId}`)
    // Nothing is read but the servers until the libraries are chosen.
    await expect(page.getByRole('button', { name: 'Read 4 libraries' })).toBeVisible({ timeout: 30_000 })
    expect((await fake('slow', { delay: 1500 })).status()).toBe(204)
    try {
      await page.getByRole('button', { name: 'Read 4 libraries' }).click()
      await expect(page.getByRole('heading', { name: 'Reading your Plex' })).toBeVisible()
      await expect(page.getByRole('list', { name: 'Steps' }).locator('[aria-current="step"]')).toHaveText('2Reading')
      const reading = page.getByRole('group', { name: 'First read' })
      await expect(reading.getByRole('progressbar')).toBeVisible()
      await expect(reading.getByRole('list', { name: 'Phases of the read' }).getByRole('listitem')).toHaveText([
        'Reading your libraries',
        'Matching to the catalog',
        'Reading what you watched and rated',
        'Getting posters and details',
      ])
      await expect(reading.getByText(/^(Checking your Plex servers…|Reading Plex(: [\d,]+ of [\d,]+|…)|Matching to the catalog…|Reading what you watched and rated…|Getting the details: \d+ of \d+ titles)$/)).toBeVisible()
      await expect(page.getByText('You can leave this page: the bell tells you when the import is ready.')).toBeVisible()
      // The settings show it too.
      await page.goto('/settings/media')
      await expect(section(page).getByRole('group', { name: 'First read' })).toContainText('the bell tells you when the titles are ready to import')
    } finally {
      expect((await fake('slow', { delay: 0 })).status()).toBe(204)
    }
    await expect(section(page).getByRole('group', { name: 'First read' })).toBeHidden({ timeout: 60_000 })

    // The bell says the titles are ready to import (none goes to the sync screen) and opens the import page.
    const bell = page.getByRole('banner').getByRole('button', { name: /^Notifications, \d+ waiting$/ })
    await bell.click()
    const list = page.getByRole('dialog', { name: 'Waiting for you' })
    await expect(list.getByRole('link', { name: /^Plex is read: Owner/ })).toContainText(/\d+ titles are ready to import\.$/)
    await expect(list.getByText(/^Plex: \d+ titles? with suggestions$/)).toHaveCount(0)
    await list.getByRole('link', { name: /^Plex is read/ }).click()
    await expect(page).toHaveURL(new RegExp(`/media/import/${accountId}$`))
    await expect(page.getByRole('tablist', { name: 'What to import' })).toBeVisible()
    // Opening the import page ends the notice.
    await expect.poll(async () => ((await (await page.request.get('/api/me/notifications')).json()) as { count: number }).count).toBe(0)

    // What happens in Plex later comes to the sync screen.
    expect((await fake('play', { server: 'home', account: 'owner', key: '1', at })).status()).toBe(204) // Arrival, watched
    expect((await fake('rate', { server: 'home', account: 'owner', key: '1', rating: 8, at: at + 60 })).status()).toBe(204)
    expect((await fake('play', { server: 'home', account: 'owner', key: '4', progress: 0.4, at: at + 120 })).status()).toBe(204) // Inception, started
    expect((await fake('play', { server: 'home', account: 'owner', key: '5', at: at + 180 })).status()).toBe(204) // Interstellar
    expect((await fake('play', { server: 'home', account: 'owner', key: '18', at: at + 240 })).status()).toBe(204) // Severance 1×1
    await syncAgain(page)
    await page.goto('/settings/media')
    await expect(section(page).getByText('4 titles have suggestions from Plex.')).toBeVisible()
    await bell.click()
    await list.getByRole('link', { name: /^Plex: 4 titles with suggestions/ }).click()
    await expect(page).toHaveURL(/\/media\/sync$/)
    await expect(page.getByRole('heading', { name: 'Sync with Plex', level: 1 })).toBeVisible()
    await expect(page.getByText('rows you leave unticked stay here until you decide')).toBeVisible()
    await expect(page.getByText('5 of 5 suggestions shown · 4 titles')).toBeVisible()

    // One row per suggestion, in groups; nothing ticked.
    const row = (name: RegExp) => page.getByRole('checkbox', { name })
    const arrival = row(/^Arrival \(2016\) Not in your library Watched /)
    const arrivalRating = row(/^Arrival \(2016\) Rating: none 8 /)
    const inception = row(/^Inception \(2010\) Not in your library Watching /)
    const severance = row(/^Severance \(2022\) Series Not in your library Watching , tick episode 1 of season 1 /)
    for (const r of [arrival, arrivalRating, inception, severance, row(/^Interstellar/)]) await expect(r).not.toBeChecked()
    await expect(page.getByRole('heading', { name: /^Add to your library/ })).toBeVisible()
    await expect(page.getByRole('heading', { name: /^Ratings/ })).toBeVisible()
    await expect(page.getByText('A rating needs the title in your library: tick its row above too, or copy the rating once it is there.')).toBeVisible()
    // A movie started in Plex says how far.
    await expect(inception).toHaveAccessibleName(/Started Jul 1, 2026 · 40% in Plex$/)
    const bar = page.getByText('Nothing selected')
    await expect(bar).toBeVisible()
    await expect(page.getByText('Unticked rows stay open')).toBeVisible()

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
    await page.getByRole('combobox', { name: 'Plex library' }).selectOption({ label: 'Example Home · TV Shows' })
    await expect(severance).toBeVisible()
    await expect(inception).toHaveCount(0)
    await page.getByRole('combobox', { name: 'Plex library' }).selectOption({ label: 'All Plex libraries' })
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

    // Sync: the ticked rows go to the library, the others stay; Decline all declines them.
    await page.getByRole('button', { name: 'Sync', exact: true }).click()
    await expect(page.getByText('Synced: added 1, rated 1.')).toBeVisible()
    await expect(page.getByText('3 of 3 suggestions shown · 3 titles')).toBeVisible()
    await page.getByRole('button', { name: 'Decline all' }).click()
    const askFirst = page.getByRole('alertdialog', { name: 'Decline all 3 suggestions?' }).or(page.getByRole('dialog', { name: 'Decline all 3 suggestions?' }))
    await askFirst.getByRole('button', { name: 'Decline all' }).click()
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
    await expect(row(/^Severance \(2022\) Series Changed meanwhile: not applied Not in your library Watching , tick episodes /)).not.toBeChecked()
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

  test('the import page compares Plex with the library by type; the user picks titles, statuses and ratings, imports them, ignores what is not matched', async ({ page }) => {
    test.setTimeout(180_000)
    // The tests before connect the same Plex account as another user: free it.
    await freshAccount(page, 'plexSync')
    await freshAccount(page, 'plexImport')
    const fake = (control: string, data: object) => page.request.post(`${TMDB_FAKE_URL}/fake/plex/${control}`, { data })
    expect((await fake('forget', {})).status()).toBe(204)
    // The friend's server has Arrival too (Plex says its movie is Arrival): one title in two libraries.
    expect((await fake('match', { server: 'other', key: '1', guid: 'plex://movie/5d776b83fb0d55001f56a04b', guids: [`tmdb://${ARRIVAL}`] })).status()).toBe(204)
    try {
      // What the account did in Plex before it was connected.
      const at = Date.UTC(2026, 6, 1, 20, 0) / 1000
      expect((await fake('play', { server: 'home', account: 'owner', key: '1', at })).status()).toBe(204) // Arrival, watched
      expect((await fake('rate', { server: 'home', account: 'owner', key: '1', rating: 8, at: at + 60 })).status()).toBe(204)
      // Arrival rated again later on the friend's server: the newest rating counts.
      expect((await fake('rate', { server: 'other', account: 'owner', key: '1', rating: 6, at: at + 300 })).status()).toBe(204)
      expect((await fake('play', { server: 'home', account: 'owner', key: '4', progress: 0.4, at: at + 120 })).status()).toBe(204) // Inception, started
      expect((await fake('play', { server: 'home', account: 'owner', key: '5', at: at + 180 })).status()).toBe(204) // Interstellar, watched
      expect((await fake('rate', { server: 'home', account: 'owner', key: '5', rating: 9, at: at + 200 })).status()).toBe(204)
      expect((await fake('play', { server: 'home', account: 'owner', key: '18', at: at + 240 })).status()).toBe(204) // Severance 1×1
      // What this test imports isn't in the library (a run before may have left it); Interstellar is, as Plan to watch.
      for (const id of [movieId(ARRIVAL), movieId(INCEPTION), movieId(157336), seriesPath(SEVERANCE).replace('/series/', '')]) {
        const res = await page.request.delete(`/api/library/${id}`, { headers: JSON_HEADERS })
        expect([200, 404]).toContain(res.status())
      }
      await addToLibrary(page, 157336, 'planning')

      const pin = await page.request.post('/api/me/media/plex/pin', { headers: JSON_HEADERS })
      const { id } = (await pin.json()) as { id: string }
      await page.request.post(`/api/me/media/plex/pin/${id}`, { headers: JSON_HEADERS })
      const linked = await page.request.post(`/api/me/media/plex/pin/${id}/profile`, { headers: JSON_HEADERS, data: { profileId: OWNER_PROFILE } })
      const { accountId } = (await linked.json()) as { accountId: number }
      await page.goto(`/media/import/${accountId}`)
      await page.getByRole('button', { name: 'Read 4 libraries' }).click({ timeout: 30_000 })
      // The tabs are Framepage's types and what isn't matched, not Plex's libraries; the first with something to import is open.
      const tabs = page.getByRole('tablist', { name: 'What to import' })
      await expect(tabs.getByRole('tab')).toHaveText([/^Movies \d+$/, /^Series 1$/, /^Not matched \d+$/], { timeout: 60_000 })
      const moviesTab = tabs.getByRole('tab', { name: /^Movies/ })
      const seriesTab = tabs.getByRole('tab', { name: /^Series/ })
      await expect(moviesTab).toHaveAttribute('aria-selected', 'true')
      // The tabs move with the arrow keys, as tabs do; the tab and the filter are in the address.
      await moviesTab.click()
      await page.keyboard.press('ArrowRight')
      await expect(seriesTab).toHaveAttribute('aria-selected', 'true')
      await expect(seriesTab).toBeFocused()
      await expect(page).toHaveURL(/[?&]type=series/)
      await page.keyboard.press('ArrowLeft')
      await expect(moviesTab).toHaveAttribute('aria-selected', 'true')
      await expect(page).toHaveURL(/[?&]type=movie/)

      // New: in Plex, not in the library. The defaults come from Plex; nothing is selected.
      const filters = page.getByRole('group', { name: 'Show' })
      await expect(filters.getByRole('button')).toHaveText([/^New \d+$/, /^Different \d+$/, /^Same \d+$/])
      await expect(filters.getByRole('button', { name: /^New/ })).toHaveAttribute('aria-pressed', 'true')
      const fresh = page.getByRole('list', { name: 'New titles' })
      // Arrival is in two libraries on two servers: one row, Plex's facts put together (watched on one, rated later on the other).
      const arrival = fresh.getByRole('listitem', { name: 'Arrival (2016)' })
      await expect(arrival).toHaveCount(1)
      await expect(arrival).toContainText('Live action')
      await expect(arrival).toContainText('Plex: watched Jul 1, 2026')
      await expect(arrival).toContainText('Not in library')
      await expect(arrival.getByRole('combobox', { name: 'Status for Arrival (2016)' })).toHaveValue('completed')
      await expect(arrival.getByRole('combobox', { name: 'Status for Arrival (2016)' }).locator('option:checked')).toHaveText('Watched — from Plex')
      const arrivalRating = arrival.getByRole('checkbox', { name: 'Import the rating 6 of Arrival (2016)' })
      await expect(arrivalRating).toBeChecked()
      await expect(arrival.getByRole('checkbox', { name: 'Select Arrival (2016)' })).not.toBeChecked()
      await expect(page.getByText('Nothing selected')).toBeVisible()
      const bar = page.getByRole('region', { name: 'Import' })
      const importButton = bar.getByRole('button', { name: /^Import( \d+ titles?)?$/ })
      await expect(importButton).toBeDisabled()

      // The categories: several at once, a title of any of them; their counts follow the filter.
      const cats = page.getByRole('group', { name: 'Filter by category' })
      await expect(cats.getByRole('button')).toHaveText(['All', /^Live action \d+$/, 'Animation 0', 'Anime 1', 'Documentary 0'])
      await expect(cats.getByRole('button', { name: 'All' })).toHaveAttribute('aria-pressed', 'true')
      await cats.getByRole('button', { name: /^Anime/ }).click()
      await expect(page).toHaveURL(/[?&]category=anime/)
      await expect(fresh.getByRole('listitem', { name: /\(\d{4}\)$/ })).toHaveCount(1)
      await expect(fresh.getByRole('listitem', { name: 'Spirited Away (2001)' })).toContainText('Anime')
      await expect(filters.getByRole('button', { name: /^New/ })).toHaveText('New 1')
      await cats.getByRole('button', { name: /^Live action/ }).click()
      await expect(cats.getByRole('button', { name: 'All' })).toHaveAttribute('aria-pressed', 'false')
      await expect(fresh.getByRole('listitem', { name: 'Spirited Away (2001)' })).toBeVisible()
      await expect(arrival).toBeVisible()
      // The categories are each type's own: another tab starts with all of them.
      await seriesTab.click()
      await expect(page).not.toHaveURL(/category=/)
      await expect(cats.getByRole('button', { name: 'All' })).toHaveAttribute('aria-pressed', 'true')
      await moviesTab.click()
      await expect(cats.getByRole('button', { name: 'All' })).toHaveAttribute('aria-pressed', 'true')
      await expect(arrival).toBeVisible()
      // The row is the title as Framepage has it, found by every name Plex gives it too (the friend's server calls it Parasite).
      const search = page.getByRole('searchbox', { name: 'Search by title' })
      await search.fill('Parasite')
      await expect(fresh.getByRole('listitem', { name: /\(\d{4}\)$/ })).toHaveText([/^Arrival/])
      await search.fill('')

      // A tick selects a row; changing a row's status selects it too.
      await arrival.getByRole('checkbox', { name: 'Select Arrival (2016)' }).check()
      const inception = fresh.getByRole('listitem', { name: 'Inception (2010)' })
      await expect(inception).toContainText('Plex: 40% watched')
      await inception.getByRole('combobox', { name: 'Status for Inception (2010)' }).selectOption('planning')
      await expect(inception.getByRole('checkbox', { name: 'Select Inception (2010)' })).toBeChecked()
      await expect(bar.getByText('2 selected', { exact: true })).toBeVisible()
      await expect(bar.getByText('add 2, 1 rating · Movies 2', { exact: true })).toBeVisible()
      await expect(tabs.getByRole('tab', { name: /^Movies \d+ 2 selected$/ })).toBeVisible()

      // The switches: without ratings none comes; without statuses new titles come as Plan to watch.
      await page.getByRole('switch', { name: 'Import ratings' }).click()
      await expect(arrivalRating).toBeDisabled()
      await expect(arrival).toContainText('Ratings are off')
      await expect(bar.getByText('add 2 · Movies 2', { exact: true })).toBeVisible()
      // The title's page and back: the picks and the switches are as they were.
      await arrival.getByRole('link', { name: 'Arrival' }).click()
      await expect(page).toHaveURL(new RegExp(`/movies/${movieId(ARRIVAL)}$`))
      await expect(page.getByRole('heading', { level: 1, name: 'Arrival' })).toBeVisible()
      await page.goBack()
      await expect(arrival.getByRole('checkbox', { name: 'Select Arrival (2016)' })).toBeChecked()
      await expect(inception.getByRole('combobox', { name: 'Status for Inception (2010)' })).toHaveValue('planning')
      await expect(page.getByRole('switch', { name: 'Import ratings' })).not.toBeChecked()
      await expect(bar.getByText('add 2 · Movies 2', { exact: true })).toBeVisible()
      await page.getByRole('switch', { name: 'Import ratings' }).click()
      await page.getByRole('switch', { name: 'Import statuses' }).click()
      await expect(arrival.getByRole('combobox', { name: 'Status for Arrival (2016)' })).toBeDisabled()
      await expect(arrival.getByRole('combobox', { name: 'Status for Arrival (2016)' })).toHaveValue('planning')
      await expect(arrival).toContainText('Statuses are off: added as Plan to watch')
      await expect(arrival).toContainText('Not with Plan to watch')
      await expect(bar.getByText('add 2 · Movies 2', { exact: true })).toBeVisible()
      await page.getByRole('switch', { name: 'Import statuses' }).click()
      await expect(bar.getByText('add 2, 1 rating · Movies 2', { exact: true })).toBeVisible()

      // Select all and Clear act on the rows shown; Clear all on everything.
      await page.getByRole('button', { name: /^Select all · \d+$/ }).click()
      await expect(fresh.getByRole('checkbox', { name: /^Select / })).not.toHaveCount(0)
      for (const box of await fresh.getByRole('checkbox', { name: /^Select / }).all()) await expect(box).toBeChecked()
      await page.getByRole('button', { name: 'Clear', exact: true }).click()
      await expect(bar.getByText('Nothing selected')).toBeVisible()
      await arrival.getByRole('checkbox', { name: 'Select Arrival (2016)' }).check()
      await inception.getByRole('combobox', { name: 'Status for Inception (2010)' }).selectOption('planning')

      // Different: in the library, and Plex knows more. Plex's status, never backwards.
      await filters.getByRole('button', { name: /^Different/ }).click()
      await expect(page).toHaveURL(/[?&]filter=different/)
      const inter = page.getByRole('list', { name: 'Different titles' }).getByRole('listitem', { name: 'Interstellar (2014)' })
      await expect(inter).toContainText('In library ·Plan to watch')
      await expect(inter.getByRole('combobox', { name: 'Status for Interstellar (2014)' })).toHaveValue('completed')
      await expect(inter.getByRole('checkbox', { name: 'Import the rating 9 of Interstellar (2014)' })).toBeChecked()
      await inter.getByRole('checkbox', { name: 'Select Interstellar (2014)' }).check()

      // A series: its episodes watched in Plex are ticked.
      await seriesTab.click()
      await filters.getByRole('button', { name: /^New/ }).click()
      const severance = page.getByRole('list', { name: 'New titles' }).getByRole('listitem', { name: 'Severance (2022)' })
      await expect(severance).toContainText(/Plex: 1 of (1 episode|[2-9]\d* episodes)/)
      await expect(severance.getByRole('combobox', { name: 'Status for Severance (2022)' })).toHaveValue('watching')
      await expect(severance).toContainText('Ticks 1 episode')
      await severance.getByRole('checkbox', { name: 'Select Severance (2022)' }).check()
      await expect(bar.getByText('4 selected', { exact: true })).toBeVisible()
      await expect(bar.getByText('add 3, update 1, 2 ratings · Movies 3, Series 1', { exact: true })).toBeVisible()

      // Import: what was picked goes to the library (Arrival once), the rest stays.
      await importButton.click()
      const done = page.getByRole('status').filter({ hasText: 'Imported 4 titles.' })
      await expect(done).toContainText(/^Imported 4 titles\.3 added to your library · 1 updated · 2 ratings · \d+ plays? (is|are) in your watch history\./)
      await expect(bar.getByText('Nothing selected')).toBeVisible()
      const movie = async (tmdb: number) => ((await (await page.request.get(`/api/movies/${movieId(tmdb)}`)).json()) as { entry: { status: string; rating: number | null } | null }).entry
      expect(await movie(ARRIVAL)).toMatchObject({ status: 'completed', rating: 6 })
      expect(await movie(INCEPTION)).toMatchObject({ status: 'planning', rating: null })
      expect(await movie(157336)).toMatchObject({ status: 'completed', rating: 9 })
      // Inception came as Plan to watch while Plex says Watching: it still differs, and the answer says so.
      await expect(done.getByRole('button', { name: 'They’re under Same now' })).toHaveCount(0)
      await done.getByRole('button', { name: '1 title still differs from Plex: see Different' }).click()
      await expect(moviesTab).toHaveAttribute('aria-selected', 'true')
      await expect(filters.getByRole('button', { name: /^Different/ })).toHaveAttribute('aria-pressed', 'true')
      await expect(page.getByRole('list', { name: 'Different titles' }).getByRole('listitem', { name: 'Inception (2010)' })).toContainText('Imported')
      await seriesTab.click()
      await filters.getByRole('button', { name: /^Same/ }).click()
      await expect(page.getByRole('list', { name: 'Same titles' }).getByRole('listitem', { name: 'Severance (2022)' })).toContainText('Imported')
      // Once everything imported matches Plex, the answer leads to Same.
      await moviesTab.click()
      await filters.getByRole('button', { name: /^Different/ }).click()
      await page.getByRole('list', { name: 'Different titles' }).getByRole('checkbox', { name: 'Select Inception (2010)' }).check()
      await bar.getByRole('button', { name: 'Import 1 title' }).click()
      await page.getByRole('status').filter({ hasText: 'Imported 1 title.' }).getByRole('button', { name: 'They’re under Same now' }).click()
      const same = page.getByRole('list', { name: 'Same titles' })
      await expect(same.getByRole('listitem', { name: 'Inception (2010)' })).toBeVisible()
      await expect(same.getByRole('listitem', { name: 'Arrival (2016)' })).toHaveCount(1)

      // Not matched: a tab of its own, of every type, with where each item is in Plex. Ignore hides an item, Show ignored brings it back.
      await tabs.getByRole('tab', { name: /^Not matched/ }).click()
      await expect(page).toHaveURL(/[?&]filter=unmatched/)
      await expect(filters).toHaveCount(0)
      await expect(cats).toHaveCount(0)
      const video = page.getByRole('listitem', { name: 'Framepage Home Video (2019)' })
      await expect(video).toContainText('Movies on Example Home')
      const unmatchedTab = tabs.getByRole('tab', { name: /^Not matched/ })
      const unmatched = Number((await unmatchedTab.textContent())?.match(/\d+/)?.[0])
      await video.getByRole('button', { name: 'Ignore Framepage Home Video' }).click()
      await expect(page.getByText('“Framepage Home Video” ignored.')).toBeVisible()
      await expect(video).toHaveCount(0)
      await expect(unmatchedTab).toHaveText(`Not matched ${unmatched - 1}`)
      await page.getByLabel('Show ignored · 1').check()
      await video.getByRole('button', { name: 'Show Framepage Home Video again' }).click()
      await expect(video.getByRole('button', { name: 'Ignore Framepage Home Video' })).toBeVisible()

      // The Libraries dialog: with no library of series read the Series tab goes, another tab opens; turned on, it is read, then it is back.
      await seriesTab.click()
      await page.getByRole('button', { name: 'Libraries · 4' }).click()
      const dialog = page.getByRole('dialog', { name: 'Which libraries should Framepage read?' })
      await dialog.getByRole('switch', { name: 'Read Example Home · TV Shows' }).click()
      await dialog.getByRole('button', { name: 'Save' }).click()
      await expect(dialog).toHaveCount(0)
      await expect(tabs.getByRole('tab')).toHaveText([/^Movies \d+$/, /^Not matched \d+$/])
      await expect(moviesTab).toHaveAttribute('aria-selected', 'true')
      // A link to the tab gone opens the first tab, and the type without a tab isn't even asked for.
      const refused: string[] = []
      page.on('response', (res) => {
        if (res.url().includes('/import?') && res.status() === 422) refused.push(res.url())
      })
      await page.goto(`/media/import/${accountId}?type=series`)
      await expect(moviesTab).toHaveAttribute('aria-selected', 'true')
      await expect(page).not.toHaveURL(/type=series/)
      expect(refused).toEqual([])
      await page.getByRole('button', { name: 'Libraries · 3' }).click()
      await dialog.getByRole('switch', { name: 'Read Example Home · TV Shows' }).click()
      await dialog.getByRole('button', { name: 'Save' }).click()
      await expect(page.getByText('Reading Example Home · TV Shows…')).toBeVisible()
      await expect(seriesTab).toBeVisible({ timeout: 60_000 })

      // A phone in the dark theme: the tabs, the categories, the rows and the bottom line fit, nothing scrolls sideways.
      await page.setViewportSize({ width: 390, height: 844 })
      await page.emulateMedia({ colorScheme: 'dark' })
      await page.reload()
      // The tab came back from the address.
      await expect(moviesTab).toHaveAttribute('aria-selected', 'true')
      await filters.getByRole('button', { name: /^New/ }).click()
      await expect(cats.getByRole('button', { name: /^Documentary/ })).toBeAttached()
      const totalRecall = page.getByRole('list', { name: 'New titles' }).getByRole('listitem', { name: 'Total Recall (1990)' })
      await totalRecall.getByRole('checkbox', { name: 'Select Total Recall (1990)' }).check()
      await expect(bar.getByText('1 selected', { exact: true })).toBeInViewport()
      await expect(page.getByRole('button', { name: 'Import 1 title' })).toBeInViewport()
      expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(true)
      // An account that isn't connected (or someone else's) says so and leads to the settings.
      await page.goto('/media/import/999999')
      await expect(page.getByText('This Plex account isn’t connected.')).toBeVisible()
      await expect(page.getByRole('link', { name: 'Open Media servers' })).toHaveAttribute('href', '/settings/media')
    } finally {
      // The friend's movie is Parasite again; free the owner's profile for the tests that connect it.
      await fake('match', { server: 'other', key: '1', guid: 'plex://movie/5d776ae2594b2b001e6dbc45', guids: ['imdb://tt6751668', 'tmdb://496243', 'tvdb://4390'] })
      await freshAccount(page, 'plexImport')
    }
  })

  test('a Plex sign-in that was refused and a server down for a day wait in the bell and open the settings', async ({ page }) => {
    await signInAs(page, 'plexProblems')
    const bell = {
      count: 3,
      suggestions: { titles: 0, recent: [] },
      notifications: [
        // Without the account's name (an account gone meanwhile) the title stays short.
        { id: 3, kind: 'import_ready', createdAt: NOW, server: null, account: null, accountId: null, titles: 2 },
        { id: 1, kind: 'plex_signin', createdAt: NOW, server: null, account: 'old_login' },
        { id: 2, kind: 'server_down', createdAt: NOW, server: 'Example Garage', account: null },
      ],
    }
    await page.route('**/api/me/notifications*', (route) => route.fulfill({ json: bell }))
    await page.goto('/')
    await page.getByRole('banner').getByRole('button', { name: 'Notifications, 3 waiting', exact: true }).click()
    const list = page.getByRole('dialog', { name: 'Waiting for you' })
    await expect(list.getByRole('link', { name: /^Plex is read/ })).toHaveAccessibleName('Plex is read 2 titles are ready to import.')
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
