import { defineConfig, devices } from '@playwright/test'
import { ADMIN_STATE } from './tests/env'

// UI tests drive a real browser against a real Framepage server: the built
// web app embedded into the Go binary, with a fresh database. In Docker the
// test stand starts that server for you (see docs/development.md); without
// Docker, start one yourself and point BASE_URL at it. The server is fresh, so
// the first test (global.setup.ts) is its first run.
const baseURL = process.env.BASE_URL ?? 'http://127.0.0.1:4080'

const TMDB_KEY_SPEC = /(tmdb|mdblist)-key\.spec\.ts/
const ADMIN_VIEW_SPEC = /admin-view\.spec\.ts/

export default defineConfig({
  testDir: './tests',
  fullyParallel: true,
  forbidOnly: !!process.env.CI,
  retries: 0,
  reporter: [['list'], ['html', { open: 'never' }]],
  use: {
    baseURL,
    // Every test starts with English and the system theme; tests that need
    // something else set it themselves.
    locale: 'en-US',
    colorScheme: 'light',
    trace: 'retain-on-failure',
  },
  projects: [
    // Creates the administrator through the first-run screen, once, and saves its session.
    { name: 'setup', testMatch: /global\.setup\.ts/, use: { ...devices['Desktop Chrome'] } },
    {
      // The administrator's view is a choice of the ONE administrator every
      // test signs in as: this spec switches it, so it runs on its own, before
      // all the others, and leaves it on.
      name: 'admin-view',
      testMatch: ADMIN_VIEW_SPEC,
      use: { ...devices['Desktop Chrome'], storageState: ADMIN_STATE },
      dependencies: ['setup'],
    },
    {
      name: 'chromium',
      // Tests start signed in as that administrator; a test that needs a visitor
      // who is not signed in says so: test.use({ storageState: SIGNED_OUT }).
      use: { ...devices['Desktop Chrome'], storageState: ADMIN_STATE },
      testIgnore: [TMDB_KEY_SPEC, ADMIN_VIEW_SPEC],
      dependencies: ['admin-view'],
    },
    {
      // The server's TMDB and MDBList keys are ONE setting each: the setup project
      // saves a working one for every other test, and these specs delete and
      // replace them. So they run on their own, after all of them have finished (and is skipped if one
      // of them failed: fix that first).
      name: 'tmdb-key',
      testMatch: TMDB_KEY_SPEC,
      use: { ...devices['Desktop Chrome'], storageState: ADMIN_STATE },
      dependencies: ['chromium'],
    },
  ],
})
