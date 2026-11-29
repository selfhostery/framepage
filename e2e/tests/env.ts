import { dirname, join } from 'node:path'
import { fileURLToPath } from 'node:url'

// Accounts and files shared by the config and the tests. Made-up example data only.

/** The administrator that global.setup.ts creates through the first-run screen. */
export const ADMIN = {
  email: 'admin@example.com',
  password: 'Admin-password-1',
} as const

/** Where global.setup.ts saves the administrator's session; other tests start with it. */
export const ADMIN_STATE = join(dirname(fileURLToPath(import.meta.url)), '..', '.auth', 'admin.json')

/** Use in a spec (`test.use({ storageState: SIGNED_OUT })`) to start as a visitor who is not signed in. */
export const SIGNED_OUT = { cookies: [], origins: [] }
