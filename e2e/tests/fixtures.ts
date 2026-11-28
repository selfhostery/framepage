import { test as base, expect, type APIRequestContext } from '@playwright/test'

// Shared fixtures for UI tests. All tests import `test` and `expect` from here,
// so helpers (create a user via the API, sign in, seed movies…) live in one place.
//
// The server and its database are shared by all tests in a run, so every test
// must create its own data (unique names) and never rely on what others did.

interface Fixtures {
  /** Calls the Framepage REST API directly, e.g. to prepare data quickly. */
  api: APIRequestContext
  /** Unique suffix for names created by this test. */
  uid: string
}

export const test = base.extend<Fixtures>({
  api: async ({ playwright, baseURL }, use) => {
    const ctx = await playwright.request.newContext({ baseURL })
    await use(ctx)
    await ctx.dispose()
  },
  uid: async ({}, use, testInfo) => {
    await use(`${testInfo.workerIndex}-${Date.now().toString(36)}`)
  },
})

export { expect }
