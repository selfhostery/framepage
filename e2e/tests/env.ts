import { randomBytes } from 'node:crypto'
import { existsSync, mkdirSync, readFileSync, writeFileSync } from 'node:fs'
import { dirname, join } from 'node:path'
import { fileURLToPath } from 'node:url'

// Accounts and files shared by the config and the tests. Made-up example data
// only; passwords are generated at run time, never written in the code.

const AUTH_DIR = join(dirname(fileURLToPath(import.meta.url)), '..', '.auth')

/** A new random password that meets the server's rules (upper, lower, digit, symbol, 10+). */
export function newPassword(): string {
  return `Pw-${randomBytes(9).toString('base64url')}-7a`
}

const ADMIN_PASSWORD_FILE = join(AUTH_DIR, 'admin-password')

/**
 * The test administrator's password: made up the first time and kept in
 * e2e/.auth (git-ignored), so a reused stand can still sign in.
 */
function adminPassword(): string {
  if (!existsSync(ADMIN_PASSWORD_FILE)) {
    mkdirSync(AUTH_DIR, { recursive: true })
    writeFileSync(ADMIN_PASSWORD_FILE, newPassword())
  }
  return readFileSync(ADMIN_PASSWORD_FILE, 'utf8').trim()
}

/** The administrator that global.setup.ts creates through the first-run screen. */
export const ADMIN = {
  email: 'admin@example.com',
  get password() {
    return adminPassword()
  },
}

/** Where global.setup.ts saves the administrator's session; other tests start with it. */
export const ADMIN_STATE = join(AUTH_DIR, 'admin.json')

/** Use in a spec (`test.use({ storageState: SIGNED_OUT })`) to start as a visitor who is not signed in. */
export const SIGNED_OUT = { cookies: [], origins: [] }

/**
 * Accounts for tests that change their own account's name, language or theme.
 * Those choices are stored per account, so a test that changes them must not
 * use the shared administrator: every such test names its own account here.
 * global.setup.ts registers all of them, once, before any test runs (it holds
 * registration open only for that moment), and saves their passwords in
 * e2e/.auth (git-ignored); tests sign in with `signInAs` from fixtures.ts.
 */
export const ACCOUNT_KEYS = ['name', 'clearName', 'language', 'theme', 'colors', 'systemDark', 'lockout'] as const
export type AccountKey = (typeof ACCOUNT_KEYS)[number]
export type Account = { email: string; password: string }

export const ACCOUNTS_FILE = join(AUTH_DIR, 'accounts.json')

/** A registered test account (see ACCOUNT_KEYS). */
export function account(key: AccountKey): Account {
  const all = JSON.parse(readFileSync(ACCOUNTS_FILE, 'utf8')) as Record<AccountKey, Account>
  return all[key]
}
