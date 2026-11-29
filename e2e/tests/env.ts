import { createHash, randomBytes } from 'node:crypto'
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
export const ACCOUNT_KEYS = [
  'name',
  'clearName',
  'language',
  'theme',
  'colors',
  'systemDark',
  'lockout',
  // search.spec.ts. A list belongs to its account, so every test that adds a
  // movie has an account of its own; the others only look, and share 'searcher'
  // (its list stays empty).
  'searcher',
  'adder',
  'statusMenu',
  'defaultAdd',
  'catalogOwner',
  'catalogReader',
  'searchRu',
  'localized',
  'previewFocus',
  // movie.spec.ts: the movie page. Each test adds, rates or removes movies in its own list.
  'movieDetails',
  'movieStatus',
  'movieRating',
  'movieRatingPlanned',
  'movieKeys',
  'movieRemove',
  'movieAddAgain',
  'movieDirect',
  'movieRussian',
  'movieErrors',
  'movieUndo',
  'movieLoading',
  'movieMenuKeys',
  'movieGone',
  'movieToast',
  'movieLeave',
  'movieUndoConflict',
  'movieLeaveFail',
  'movieTab',
  // list.spec.ts: status filters and sorting. Each test has its own list.
  'listCounts',
  'listFilter',
  'listSorts',
  'listBoth',
  'listReload',
  'listBack',
  'listNothing',
  'listEmpty',
  'listChange',
  'listRussian',
  'listNarrow',
  'listLoading',
  // poster.spec.ts: the personal poster. Each test has its own list and its own choices.
  'posterChange',
  'posterUndo',
  'posterDefault',
  'posterViewer',
  'posterEscape',
  'posterHero',
  'posterNotInList',
  'posterAsks',
  'posterLanguage',
  'posterRussian',
  'posterSeparate',
  'posterRemove',
  'posterPrivate',
  'posterOther',
  'posterFocus',
  'posterSaveFails',
  'posterUndoFails',
  'posterUndoLanguage',
  'posterOrder',
  'posterUndoQueued',
  'posterLeft',
  'posterLeftFails',
  'posterPickerFresh',
  'posterUndoScope',
  'posterClosedFails',
  'posterReopenFails',
  'posterLoadFails',
  'posterNoDefault',
  'posterHasDefault',
] as const
export type AccountKey = (typeof ACCOUNT_KEYS)[number]
export type Account = { email: string; password: string }

export const ACCOUNTS_FILE = join(AUTH_DIR, 'accounts.json')

/** A registered test account (see ACCOUNT_KEYS). */
export function account(key: AccountKey): Account {
  const all = JSON.parse(readFileSync(ACCOUNTS_FILE, 'utf8')) as Record<AccountKey, Account>
  return all[key]
}

/** Where the fake TMDB runs (compose.test.yaml starts it; `go run ./cmd/tmdbfake` does the same by hand). */
export const TMDB_FAKE_URL = process.env.TMDB_FAKE_URL ?? 'http://127.0.0.1:18081'

export interface TMDBKeys {
  /** An API Read Access Token the fake accepts. */
  token: string
  /** An API Key the fake accepts. */
  apiKey: string
  /** The shape of a key, but the fake says no (401). */
  rejected: string
  /** The fake answers 503, as if TMDB were down. */
  broken: string
  /** The fake answers 429. */
  busy: string
}

/**
 * The keys the fake TMDB knows. They are derived by the fake at run time and
 * never written in the code, so the fake tells us (GET /fake/keys).
 */
export async function tmdbKeys(): Promise<TMDBKeys> {
  const res = await fetch(`${TMDB_FAKE_URL}/fake/keys`)
  if (!res.ok) throw new Error(`fake TMDB: GET /fake/keys answered ${res.status}`)
  return (await res.json()) as TMDBKeys
}

/**
 * A movie's public id, the one its page's address uses: the first 50 bits of
 * SHA-256("framepage:v1:tmdb:movie:<tmdbId>") in lower-case Crockford base32
 * (internal/publicid). Worked out here on its own, so the tests also check that
 * the server's ids follow the formula.
 */
export function movieId(tmdbId: number): string {
  const sum = createHash('sha256').update(`framepage:v1:tmdb:movie:${tmdbId}`).digest()
  const bits = sum.readBigUInt64BE(0) >> 14n
  const alphabet = '0123456789abcdefghjkmnpqrstvwxyz'
  let id = ''
  for (let i = 9; i >= 0; i--) id += alphabet[Number((bits >> BigInt(5 * i)) & 31n)]
  return id
}

/** The address of a movie's page. */
export const moviePath = (tmdbId: number) => `/movies/${movieId(tmdbId)}`
