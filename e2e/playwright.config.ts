import { defineConfig, devices } from '@playwright/test'

// UI tests drive a real browser against a real Framepage server: the built
// web app embedded into the Go binary, with a fresh database. In Docker the
// test stand starts that server for you (see docs/development.md); without
// Docker, start one yourself and point BASE_URL at it.
const baseURL = process.env.BASE_URL ?? 'http://127.0.0.1:4080'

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
  projects: [{ name: 'chromium', use: { ...devices['Desktop Chrome'] } }],
})
