// UI tests of the desktop app over WebDriver: tauri-driver starts the built
// app (APP_PATH) and hands the commands to the platform's driver
// (msedgedriver for WebView2 on Windows, WebKitWebDriver on Linux).
// They need a fresh Framepage server at FRAMEPAGE_URL (no account yet), its
// fake TMDB and Plex at TMDB_FAKE_URL, and a first run of the app (no settings
// saved). Screenshots go to e2e/screenshots. How to run them: docs/desktop.md.
// The tray icon and the notifications are out of WebDriver's reach: on Linux
// the tests are the D-Bus desktop they show on (dbus-fakes.mjs), on Windows
// they act on the windows themselves (windows.ps1) and take screenshots.
import assert from 'node:assert/strict'
import { execFileSync, spawn } from 'node:child_process'
import { randomBytes } from 'node:crypto'
import { existsSync, mkdirSync, readFileSync } from 'node:fs'
import { homedir } from 'node:os'
import { join } from 'node:path'
import { after, afterEach, before, test } from 'node:test'
import { setTimeout as sleep } from 'node:timers/promises'
import { remote } from 'webdriverio'
import { api } from './server.mjs'

const APP = process.env.APP_PATH
const SERVER = new URL(process.env.FRAMEPAGE_URL ?? 'http://127.0.0.1:4080').origin
const SHOTS = process.env.SCREENSHOTS ?? join(import.meta.dirname, 'screenshots')
const DRIVER_PORT = 4444
// An address that answers, but not as Framepage: tauri-driver itself.
const NOT_FRAMEPAGE = `http://127.0.0.1:${DRIVER_PORT}`
const FAKE = process.env.TMDB_FAKE_URL
const linux = process.platform === 'linux'
const windows = process.platform === 'win32'
// The Linux run's update key and server (run-linux.sh, updates.mjs).
const UPDATE_KEY = process.env.UPDATE_KEY

if (!APP) throw new Error('APP_PATH must name the built app')
mkdirSync(SHOTS, { recursive: true })

// The account the tests sign in with: made through the API on the fresh
// server; the password is new on every run.
const account = { email: `desktop-${Date.now()}@example.com`, password: `Pw-${randomBytes(12).toString('base64url')}-7a` }

let driver
let app
// The test account's own session on the server (not the app's), for the API.
let server
// Linux: the notification server and the tray on the session bus.
let desktop
// Linux: the update server.
let updates

async function startApp() {
  app = await remote({
    hostname: '127.0.0.1',
    port: DRIVER_PORT,
    logLevel: 'warn',
    connectionRetryCount: 5,
    capabilities: {
      'tauri:options': { application: APP },
      // WebDriver classic: tauri-driver doesn't speak WebDriver BiDi.
      'wdio:enforceWebDriverClassic': true,
    },
  })
  return app
}

async function stopApp() {
  if (app) await app.deleteSession().catch(() => {})
  app = undefined
}

const shot = (name) => app.saveScreenshot(join(SHOTS, `${name}.png`))
const onServer = async () => (await app.getUrl()).startsWith(SERVER)
const waitForServer = () =>
  app.waitUntil(onServer, { timeout: 30_000, timeoutMsg: `the window never opened ${SERVER}` })
const home = () => app.$('h1=Home')

before(async () => {
  const setup = await fetch(`${SERVER}/api/setup`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(account),
  })
  assert.equal(setup.status, 201, `the server must be fresh (POST /api/setup answered ${setup.status})`)
  // The library's types chosen, so signing in leads to Home, not to the web
  // app's first question about them.
  const cookie = setup.headers.getSetCookie().map((c) => c.split(';')[0]).join('; ')
  const me = await fetch(`${SERVER}/api/me`, {
    method: 'PATCH',
    headers: { 'Content-Type': 'application/json', Cookie: cookie },
    body: JSON.stringify({ libraryTypes: ['movie', 'series'], locale: 'en' }),
  })
  assert.equal(me.status, 200, `PATCH /api/me answered ${me.status}`)
  server = api(SERVER, cookie)
  // The fake TMDB's key, so the titles read from Plex come to the catalog.
  if (FAKE) await server.tmdbKey(FAKE)
  if (linux) desktop = await (await import('./dbus-fakes.mjs')).startFakes()
  if (UPDATE_KEY) updates = await (await import('./updates.mjs')).startUpdates({ port: Number(process.env.UPDATE_PORT), key: UPDATE_KEY })

  const args = process.env.NATIVE_DRIVER ? ['--native-driver', process.env.NATIVE_DRIVER] : []
  driver = spawn('tauri-driver', args, { stdio: ['ignore', 'inherit', 'inherit'] })
  driver.on('error', (err) => console.error('tauri-driver:', err))
  for (let i = 0; i < 50; i++) {
    if (await fetch(`http://127.0.0.1:${DRIVER_PORT}/status`).then(() => true, () => false)) return
    await sleep(200)
  }
  throw new Error('tauri-driver did not start')
})

afterEach(async (t) => {
  if (app && !t.passed) await shot(`failed-${t.name.replace(/[^a-z0-9]+/gi, '-')}`).catch(() => {})
})

after(async () => {
  await stopApp()
  driver?.kill()
  desktop?.stop()
  updates?.stop()
})

test('the first start asks for the server’s address', async () => {
  await startApp()
  const input = await app.$('#address')
  await input.waitForDisplayed({ timeout: 30_000 })
  assert.equal(await app.$('h1').getText(), 'Connect to your server')
  assert.equal(await app.$('label=Server address').isDisplayed(), true)
  // A first start has nowhere to go back to.
  assert.equal(await app.$('#cancel').isDisplayed(), false)
  await shot('01-address-screen')
})

test('an empty address, a silent one and one that isn’t Framepage are refused', async () => {
  const input = await app.$('#address')
  const connect = await app.$('button=Connect')
  const error = await app.$('#error')

  await input.clearValue()
  await connect.click()
  await error.waitForDisplayed()
  assert.equal(await error.getText(), 'Enter the address of your server.')

  await input.setValue('http://127.0.0.1:9')
  // Plain http is allowed, with a warning.
  assert.match(await app.$('#note').getText(), /plain http/)
  await connect.click()
  await app.waitUntil(async () => (await error.getText()).startsWith('The server doesn’t answer'), { timeout: 20_000 })

  await input.setValue(NOT_FRAMEPAGE)
  await connect.click()
  await app.waitUntil(async () => (await error.getText()) === 'This address answers, but it isn’t a Framepage server.', {
    timeout: 20_000,
  })
  assert.equal(await input.getAttribute('aria-invalid'), 'true')
  await shot('02-not-framepage')
})

test('the server opens in the window, and one signs in there with the web app', async () => {
  await app.$('#address').setValue(SERVER)
  await app.$('button=Connect').click()
  await waitForServer()

  const email = await app.$('aria/E-mail')
  await email.waitForDisplayed({ timeout: 30_000 })
  await signIn()
  await shot('03-signed-in')
})

async function signIn() {
  await app.$('aria/E-mail').setValue(account.email)
  await app.$('aria/Password').setValue(account.password)
  await app.$('button=Sign in').click()
  await (await home()).waitForDisplayed({ timeout: 30_000 })
}

/** Home, signed in: on Windows a new start has a new web view profile (see below) and signs in again. */
async function signedIn() {
  await waitForServer()
  const email = await app.$('aria/E-mail')
  const homePage = await home()
  const shown = (e) => e.isDisplayed().catch(() => false)
  await app.waitUntil(async () => (await shown(email)) || (await shown(homePage)), { timeout: 30_000 })
  if (await shown(email)) await signIn()
}

// Clicks a link the page didn't have, as a person would (a click, so no
// popup blocker stands in the way of target="_blank").
async function clickLink(href, target) {
  await app.execute(
    (href, target) => {
      const a = document.createElement('a')
      a.id = 'e2e-link'
      a.href = href
      a.textContent = 'e2e link'
      if (target) a.target = target
      a.style.cssText = 'position:fixed;top:0;left:0;z-index:99999;padding:8px;background:#fff'
      document.body.append(a)
    },
    href,
    target,
  )
  await app.$('#e2e-link').click()
  await app.execute(() => document.getElementById('e2e-link')?.remove())
}

// What the app handed to the system's browser, when the run records it
// (the Linux run's stand-in for xdg-open, e2e/run-linux.sh).
const opened = () =>
  process.env.OPENED_LOG && existsSync(process.env.OPENED_LOG) ? readFileSync(process.env.OPENED_LOG, 'utf8') : null

test('other sites open in the browser, never in the app', async () => {
  const before = await app.getUrl()
  await clickLink('https://example.com/same-window')
  await app.execute(() => {
    location.href = 'https://example.com/script'
  })
  await sleep(2000)
  assert.equal(await app.getUrl(), before)
  assert.equal((await app.getWindowHandles()).length, 1)
  if (process.env.OPENED_LOG) {
    for (const path of ['same-window', 'script']) {
      assert.match(opened() ?? '', new RegExp(`https://example\\.com/${path}`))
    }
  }
})

// A new window asked for by the page (window.open, as a target="_blank" link
// does): WebDriver's own click on such a link is the automation's business and
// never reaches the app. Under WebKitWebDriver every new window is, so this
// runs only on Windows (WebView2).
test(
  'a new window: another site in the browser, the server in this window',
  { skip: process.platform === 'linux' && 'WebKitWebDriver handles new windows itself' },
  async () => {
    const before = await app.getUrl()
    await app.execute(() => {
      window.open('https://example.com/new-window', '_blank')
    })
    await sleep(2000)
    assert.equal(await app.getUrl(), before)
    assert.equal((await app.getWindowHandles()).length, 1)

    await app.execute((url) => {
      window.open(url, '_blank')
    }, `${SERVER}/movies`)
    await app.waitUntil(async () => new URL(await app.getUrl()).pathname === '/movies', { timeout: 10_000 })
    assert.equal((await app.getWindowHandles()).length, 1)
  },
)

test('the server’s pages can’t call the app', async (t) => {
  // No Tauri API is put on the pages (withGlobalTauri is off).
  assert.equal(await app.execute(() => typeof window.__TAURI__), 'undefined')
  const results = await app.execute(async () => {
    const ipc = window.__TAURI_INTERNALS__
    if (!ipc) return ['no ipc']
    const calls = [
      ipc.invoke('connect', { address: 'https://example.com' }),
      ipc.invoke('screen_state'),
      ipc.invoke('plugin:opener|open_url', { url: 'https://example.com' }),
      ipc.invoke('plugin:notification|notify', { options: { title: 'x' } }),
      ipc.invoke('plugin:autostart|enable'),
      ipc.invoke('plugin:updater|check'),
    ]
    return (await Promise.allSettled(calls)).map((x) => x.status)
  })
  t.diagnostic(`IPC from the server's page: ${results.join(', ')}`)
  // Tauri's IPC is on every page, but no capability lets a remote one use it.
  if (results[0] !== 'no ipc') assert.deepEqual(results, ['rejected', 'rejected', 'rejected', 'rejected', 'rejected', 'rejected'])
})

test('changing the server shows the one in use; Cancel and Escape go back to it', async () => {
  // The menu's Change server… opens this page; WebDriver can't press a native menu.
  const page = process.platform === 'win32' ? 'http://tauri.localhost/index.html' : 'tauri://localhost/index.html'
  const open = async () => {
    await app.url(page)
    const input = await app.$('#address')
    await input.waitForDisplayed({ timeout: 10_000 })
    await app.waitUntil(async () => (await input.getValue()) === SERVER, { timeout: 5000 })
  }
  const back = async () => {
    await waitForServer()
    await (await home()).waitForDisplayed({ timeout: 30_000 })
  }
  await open()
  await shot('04-change-server')
  await app.$('button=Cancel').click()
  await back()
  await open()
  await app.keys('Escape')
  await back()
})

// msedgedriver gives every session a new, empty WebView2 profile, so on
// Windows the next start can show only that the server opens at once (its
// sign-in page); WebKitWebDriver keeps the app's own profile, with the cookie.
const keepsProfile = process.platform !== 'win32'

test(`the next start opens the server at once${keepsProfile ? ', still signed in' : ''}`, async () => {
  await stopApp()
  await startApp()
  await waitForServer()
  if (keepsProfile) await (await home()).waitForDisplayed({ timeout: 30_000 })
  else await (await app.$('aria/E-mail')).waitForDisplayed({ timeout: 30_000 })
  await shot('05-next-start')
})

const path = async () => new URL(await app.getUrl()).pathname
const waitForPath = (want) =>
  app.waitUntil(async () => (await path()) === want, { timeout: 15_000, timeoutMsg: `the window never showed ${want}` })

test('back and forward in the web app’s top bar', async () => {
  await signedIn()
  const back = await app.$('aria/Back')
  const forward = await app.$('aria/Forward')
  await back.waitForDisplayed({ timeout: 10_000 })
  // My movies in the navigation (the sidebar, or the rail in a narrow window).
  const movies = await app.$$('a[href="/movies"]').find((link) => link.isDisplayed())
  await movies.click()
  await waitForPath('/movies')
  const dimmed = async (arrow) => (await arrow.getAttribute('aria-disabled')) === 'true'
  assert.equal(await dimmed(back), false)
  assert.equal(await dimmed(forward), true)
  await back.click()
  await waitForPath('/')
  await app.waitUntil(async () => !(await dimmed(forward)), { timeout: 5000, timeoutMsg: 'Forward stayed dimmed' })
  await shot('06-history-arrows')
  await forward.click()
  await waitForPath('/movies')
  assert.equal(await dimmed(forward), true)
})

// Windows: what the tests do outside WebDriver (windows.ps1).
const win = (...args) =>
  execFileSync('powershell', ['-NoProfile', '-ExecutionPolicy', 'Bypass', '-File', join(import.meta.dirname, 'windows.ps1'), ...args], {
    encoding: 'utf8',
  }).trim()
const screen = (name) => win('screenshot', join(SHOTS, `${name}.png`))
const windowIs = (state) =>
  app.waitUntil(async () => win('visible') === state, { timeout: 15_000, timeoutMsg: `the window never was ${state}` })

const autostartEntry = join(homedir(), '.config', 'autostart', 'Framepage.desktop')

const UPDATE_ITEM = 'Update to 9.9.9'

// The update server has 9.9.9 from the start: each start of the app looked
// (two by now), found it and offers it, and installed nothing.
test('an update is offered, told about once, and nothing is installed by itself', { skip: !UPDATE_KEY && 'the update server of the Linux run' }, async () => {
  await app.waitUntil(async () => desktop.registered(), { timeout: 15_000, timeoutMsg: 'no tray icon registered' })
  await app.waitUntil(async () => (await desktop.menuItems())[0]?.label === UPDATE_ITEM, {
    timeout: 30_000,
    timeoutMsg: 'the tray menu never offered the update',
  })
  const told = desktop.notifications().filter((n) => n.summary === 'Framepage 9.9.9 is available')
  assert.equal(told.length, 1, 'told about 9.9.9 once, not on every start')
  assert.equal(told[0].body, 'To install it, choose “Update to 9.9.9” in the menu of the window or of the tray icon.')
  const asked = updates.asked()
  assert.ok(asked.filter((p) => p === '/latest.json').length >= 2, `looked at each start: ${asked}`)
  assert.equal(asked.includes(updates.file), false, 'the update was downloaded without being asked to')
  assert.equal(await onServer(), true)
})

test('the tray icon: its menu; Start with Windows is off until turned on', { skip: !linux && 'the D-Bus tray of the Linux run' }, async () => {
  await app.waitUntil(async () => desktop.registered(), { timeout: 15_000, timeoutMsg: 'no tray icon registered' })
  assert.equal(await desktop.tooltip(), 'Framepage')
  // The update's item comes first while an update is offered (the test before).
  const own = (items) => (UPDATE_KEY ? items.slice(2) : items)
  const items = await desktop.menuItems()
  assert.deepEqual(
    items.map((i) => i.label),
    [...(UPDATE_KEY ? [UPDATE_ITEM, '-'] : []), 'Open Framepage', 'Start with Windows', '-', 'Quit'],
  )
  assert.equal(own(items)[1].checked, false)
  assert.equal(existsSync(autostartEntry), false)

  await desktop.choose('Start with Windows')
  await app.waitUntil(async () => existsSync(autostartEntry), { timeout: 5000, timeoutMsg: 'no autostart entry' })
  assert.match(readFileSync(autostartEntry, 'utf8'), /--autostart/)
  await app.waitUntil(async () => own(await desktop.menuItems())[1].checked, { timeout: 5000, timeoutMsg: 'not checked' })
  await desktop.choose('Start with Windows')
  await app.waitUntil(async () => !existsSync(autostartEntry), { timeout: 5000, timeoutMsg: 'the autostart entry stayed' })
  await app.waitUntil(async () => !own(await desktop.menuItems())[1].checked, { timeout: 5000, timeoutMsg: 'still checked' })

  // A click on the icon and Open Framepage keep the window where it is.
  await desktop.activate()
  await desktop.choose('Open Framepage')
  await sleep(500)
  assert.equal(await onServer(), true)
})

// Chosen in the menu, the update is downloaded and its signature checked; the
// stand-in is no AppImage, so installing it fails: the app says so and runs
// on as it was, the update still offered.
test('the update is downloaded only when chosen in the menu', { skip: !UPDATE_KEY && 'the update server of the Linux run' }, async () => {
  const from = desktop.notifications().length
  await desktop.choose(UPDATE_ITEM)
  await app.waitUntil(async () => updates.asked().includes(updates.file), { timeout: 15_000, timeoutMsg: 'the update was not downloaded' })
  let failed
  await app.waitUntil(
    async () => {
      failed = desktop.notifications().slice(from).find((n) => n.summary === 'Framepage couldn’t update')
      return Boolean(failed)
    },
    { timeout: 15_000, timeoutMsg: 'no notification of the failed update' },
  )
  assert.equal(failed.body, 'Nothing was changed. Try again later from the menu.')
  await app.waitUntil(async () => (await desktop.menuItems())[0]?.label === UPDATE_ITEM, {
    timeout: 10_000,
    timeoutMsg: 'the update is no longer offered',
  })
  assert.equal(await onServer(), true)
})

test(
  'the close button hides the window in the tray; the tray icon and a new start show it',
  { skip: !windows && 'Windows: the window is closed with WM_CLOSE (no window manager under Xvfb)' },
  async () => {
    assert.equal(win('visible'), 'shown')
    win('close')
    await windowIs('hidden')
    // The app runs on: the page answers.
    assert.equal(await onServer(), true)
    win('promote-tray')
    await sleep(1500)
    screen('07-in-the-tray')
    win('tray-click')
    await windowIs('shown')
    win('close')
    await windowIs('hidden')
    // Started again (the Start menu): no second app, the one that runs shows its window.
    spawn(APP, [], { detached: true, stdio: 'ignore' }).unref()
    await windowIs('shown')
    await sleep(2000)
    assert.equal(execFileSync('powershell', ['-NoProfile', '-Command', '@(Get-Process Framepage).Count'], { encoding: 'utf8' }).trim(), '1')
  },
)

let plexAccount
// What the notification server was handed (Linux), new since `from`.
const shownSince = (from) => desktop.notifications().slice(from)
const waitForNotification = async (from, summary) => {
  let found
  await app.waitUntil(
    async () => {
      found = shownSince(from).find((n) => summary.test(n.summary))
      return Boolean(found)
    },
    { timeout: 30_000, timeoutMsg: `no notification ${summary}: ${JSON.stringify(shownSince(from))}` },
  )
  return found
}
// Windows: the app's notifications that Windows keeps (in the notification center), their texts.
const toasts = () => win('toasts').split(/\r?\n/).filter(Boolean)
const waitForToast = async (text) => {
  await app.waitUntil(async () => toasts().some((t) => text.test(t)), {
    timeout: 30_000,
    timeoutMsg: `no Windows notification ${text}: ${JSON.stringify(toasts())}`,
  })
}
const waitForTooltip = (want) =>
  app.waitUntil(async () => (await desktop.tooltip()) === want, {
    timeout: 30_000,
    timeoutMsg: `the tooltip stayed ${JSON.stringify(want)}`,
  })

test('something new in the bell: the count on the tray icon and a notification', { skip: !FAKE && 'needs the fake Plex' }, async () => {
  const from = desktop?.notifications().length
  // A read of the bell with nothing in it first: the first read after a
  // sign-in only counts (on Windows the app has just signed in again).
  await app.url(`${SERVER}/`)
  await (await home()).waitForDisplayed({ timeout: 30_000 })
  await sleep(2000)
  plexAccount = await server.connectPlex()
  const { count } = await server.bell()
  // A page that loads reads the bell at once (else within a minute).
  await app.refresh()
  if (linux) {
    const n = await waitForNotification(from, /^Plex is read/)
    assert.match(n.body, /^\d+ titles? (is|are) ready to import\.$/)
    await waitForTooltip(`Framepage · ${count} waiting`)
    // The badge: amber in the icon's lower right corner (ARGB).
    const icon = await desktop.icon()
    const i = (Math.round(icon.height * 0.75) * icon.width + Math.round(icon.width * 0.56)) * 4
    assert.deepEqual([...icon.argb.subarray(i, i + 4)], [0xff, 0xff, 0xb9, 0x1f])
  } else {
    await waitForToast(/^Plex is read.* \| \d+ titles? (is|are) ready to import\./)
    screen('08-notification')
    win('action-center', join(SHOTS, '08-notification-center.png'))
  }
})

test('what waited before the start is not news; the count is', { skip: !FAKE && 'needs the fake Plex' }, async () => {
  const from = linux ? desktop.notifications().length : toasts().length
  await stopApp()
  await startApp()
  await signedIn()
  const { count } = await server.bell()
  assert.ok(count > 0)
  if (linux) {
    await waitForTooltip(`Framepage · ${count} waiting`)
    await sleep(3000)
    assert.deepEqual(shownSince(from), [])
  } else {
    await sleep(5000)
    assert.equal(toasts().length, from, 'a notification of what waited before')
    screen('09-no-notification-after-start')
  }
})

test('a click on a notification opens its page', { skip: !FAKE && 'needs the fake Plex' }, async () => {
  // Opening the import page ends "Plex is read"; then a play in Plex comes as a suggestion.
  await app.url(`${SERVER}/media/import/${plexAccount}`)
  await app.waitUntil(async () => !(await server.bell()).notifications.some((n) => n.kind === 'import_ready'), { timeout: 15_000 })
  const from = desktop?.notifications().length
  await server.playAndSync(FAKE)
  await app.url(`${SERVER}/`)
  if (linux) {
    const n = await waitForNotification(from, /^Plex: 1 title with suggestions$/)
    assert.match(n.body, /Arrival/)
    desktop.click(n.id)
    await waitForPath('/media/sync')
    await shot('10-notification-opened')
  } else {
    // A click on a toast is Windows' own; it is checked by hand (docs/desktop.md).
    await waitForToast(/^Plex: 1 title with suggestions \| .*Arrival/)
    screen('10-notification')
    win('action-center', join(SHOTS, '10-notification-center.png'))
  }
})

test('Quit in the tray’s menu ends the app', { skip: !linux && 'the D-Bus tray of the Linux run' }, async () => {
  await desktop.choose('Quit')
  await app.waitUntil(async () => app.getUrl().then(() => false, () => true), {
    timeout: 15_000,
    timeoutMsg: 'the app still answers',
  })
  app = undefined
})
