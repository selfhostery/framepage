import { defineConfig, devices } from '@playwright/test'
import { mkdirSync, rmSync } from 'node:fs'
import { dirname, join, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'

// UI tests run against the real server (built web UI embedded in Go) with a
// fresh database and the fake TMDB API. Run from the repo root: `npm run test:e2e`
// (it builds the web UI first).

const here = dirname(fileURLToPath(import.meta.url))
const root = resolve(here, '..')

const APP_PORT = 18080
const TMDB_PORT = 18081

// One clean data folder per run. The config file is also loaded by workers;
// the env var makes sure only the main process wipes and creates it.
if (!process.env.FRAMEPAGE_E2E_DATA_DIR) {
  const dir = join(here, '.data')
  rmSync(dir, { recursive: true, force: true })
  mkdirSync(dir, { recursive: true })
  process.env.FRAMEPAGE_E2E_DATA_DIR = dir
}

export default defineConfig({
  testDir: './tests',
  fullyParallel: true,
  forbidOnly: !!process.env.CI,
  retries: process.env.CI ? 2 : 0,
  reporter: [['list'], ['html', { open: 'never' }]],
  use: {
    baseURL: `http://127.0.0.1:${APP_PORT}`,
    locale: 'en-US',
    trace: 'retain-on-failure',
    screenshot: 'only-on-failure',
  },
  projects: [{ name: 'chromium', use: { ...devices['Desktop Chrome'] } }],
  webServer: [
    {
      name: 'fake TMDB',
      command: 'go run ./cmd/tmdbfake',
      cwd: root,
      url: `http://127.0.0.1:${TMDB_PORT}/3/authentication`,
      env: { TMDBFAKE_ADDR: `127.0.0.1:${TMDB_PORT}` },
      // Playwright treats 401 (no key sent) as "up", which is what we want here
      reuseExistingServer: false,
      timeout: 120_000,
    },
    {
      name: 'framepage',
      command: 'go run ./cmd/framepage',
      cwd: root,
      url: `http://127.0.0.1:${APP_PORT}/api/health`,
      env: {
        FRAMEPAGE_ADDR: `127.0.0.1:${APP_PORT}`,
        FRAMEPAGE_DATA_DIR: process.env.FRAMEPAGE_E2E_DATA_DIR,
        FRAMEPAGE_TMDB_API_URL: `http://127.0.0.1:${TMDB_PORT}/3`,
        FRAMEPAGE_LOG_LEVEL: 'warn',
      },
      reuseExistingServer: false,
      timeout: 120_000,
    },
  ],
})
