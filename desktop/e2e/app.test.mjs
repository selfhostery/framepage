// UI tests of the desktop app over WebDriver: tauri-driver starts the built
// app (APP_PATH) and hands the commands to the platform's driver
// (msedgedriver for WebView2 on Windows, WebKitWebDriver on Linux).
// They need a fresh Framepage server at FRAMEPAGE_URL (no account yet) and a
// first run of the app (no settings saved). Screenshots go to e2e/screenshots.
// How to run them: docs/desktop.md.
import assert from 'node:assert/strict'
import { spawn } from 'node:child_process'
import { randomBytes } from 'node:crypto'
import { existsSync, mkdirSync, readdirSync, readFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { after, afterEach, before, test } from 'node:test'
import { setTimeout as sleep } from 'node:timers/promises'
import { remote } from 'webdriverio'

const APP = process.env.APP_PATH
const SERVER = new URL(process.env.FRAMEPAGE_URL ?? 'http://127.0.0.1:4080').origin
const SHOTS = process.env.SCREENSHOTS ?? join(import.meta.dirname, 'screenshots')
const DRIVER_PORT = 4444
const PROFILE = join(tmpdir(), `framepage-e2e-profile-${process.pid}`)
// An address that answers, but not as Framepage: tauri-driver itself.
const NOT_FRAMEPAGE = `http://127.0.0.1:${DRIVER_PORT}`

if (!APP) throw new Error('APP_PATH must name the built app')
mkdirSync(SHOTS, { recursive: true })

// The account the tests sign in with: made through the API on the fresh
// server; the password is new on every run.
const account = { email: `desktop-${Date.now()}@example.com`, password: `Pw-${randomBytes(12).toString('base64url')}-7a` }

let driver
let app

async function startApp() {
  app = await remote({
    hostname: '127.0.0.1',
    port: DRIVER_PORT,
    logLevel: 'warn',
    connectionRetryCount: 5,
    capabilities: {
      // On Windows msedgedriver gives every session a new WebView2 profile
      // unless it is named: one for the whole run, so the next start keeps
      // the cookie, as for a person.
      'tauri:options': process.platform === 'win32' ? { application: APP, args: [`--user-data-dir=${PROFILE}`] } : { application: APP },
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
  await email.setValue(account.email)
  await app.$('aria/Password').setValue(account.password)
  await app.$('button=Sign in').click()
  await (await home()).waitForDisplayed({ timeout: 30_000 })
  await shot('03-signed-in')
})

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
  const results = await app.execute(async () => {
    const ipc = window.__TAURI_INTERNALS__
    if (!ipc) return ['no ipc']
    const calls = [
      ipc.invoke('connect', { address: 'https://example.com' }),
      ipc.invoke('screen_state'),
      ipc.invoke('plugin:opener|open_url', { url: 'https://example.com' }),
    ]
    return (await Promise.allSettled(calls)).map((x) => x.status)
  })
  t.diagnostic(`IPC from the server's page: ${results.join(', ')}`)
  // Tauri's IPC is on every page, but no capability lets a remote one use it.
  if (results[0] !== 'no ipc') assert.deepEqual(results, ['rejected', 'rejected', 'rejected'])
})

test('changing the server shows the one in use, and Cancel goes back to it', async () => {
  // The menu's Change server… opens this page; WebDriver can't press a native menu.
  const page = process.platform === 'win32' ? 'http://tauri.localhost/index.html' : 'tauri://localhost/index.html'
  await app.url(page)
  const input = await app.$('#address')
  await input.waitForDisplayed({ timeout: 10_000 })
  await app.waitUntil(async () => (await input.getValue()) === SERVER, { timeout: 5000 })
  await shot('04-change-server')
  await app.$('button=Cancel').click()
  await waitForServer()
  await (await home()).waitForDisplayed({ timeout: 30_000 })
})

test('the next start opens the server at once, still signed in', async (t) => {
  // WebView2 (Chromium) writes cookies to disk every 30 seconds, and ending
  // the session kills the app rather than closing it as a person does.
  if (process.platform === 'win32') {
    await sleep(31_000)
    const list = (dir) => (existsSync(dir) ? readdirSync(dir, { recursive: true }).filter((f) => /Cookies$|DevToolsActivePort$/.test(f)) : 'none')
    t.diagnostic(`profile ${PROFILE}: ${JSON.stringify(list(PROFILE))}`)
    const own = join(process.env.LOCALAPPDATA ?? '', 'io.github.selfhostery.framepage')
    t.diagnostic(`app data ${own}: ${JSON.stringify(list(own))}`)
    await app.closeWindow().catch((e) => t.diagnostic(`close window: ${e.message}`))
    await sleep(3000)
  }
  await stopApp()
  await startApp()
  await waitForServer()
  await (await home()).waitForDisplayed({ timeout: 30_000 })
  await shot('05-next-start')
})
