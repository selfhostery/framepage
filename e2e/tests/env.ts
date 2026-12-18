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
export const ACCOUNT_KEYS = [
  'navToast',
  'navAccount',
  'name',
  'clearName',
  'language',
  'theme',
  'colors',
  'systemDark',
  'lockout',
  // settings-sections.spec.ts: changes its own password.
  'passwordChange',
  // search.spec.ts. A library belongs to its account, so every test that adds a
  // movie has an account of its own; the others only look, and share 'searcher'
  // (its library stays empty).
  'searcher',
  'adder',
  'statusMenu',
  'defaultAdd',
  'catalogOwner',
  'catalogReader',
  'searchRu',
  'localized',
  'bookSearcher',
  'personSearcher',
  // movie.spec.ts: the movie page. Each test adds, rates or removes movies in its own library.
  'movieDetails',
  'movieStatus',
  'movieRating',
  'movieRatingPlanned',
  'movieKeys',
  'movieRemove',
  'focusRing',
  'movieAddAgain',
  'movieDirect',
  'movieOpenNew',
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
  // library.spec.ts: status filters and sorting. Each test has its own library.
  'libraryCounts',
  'libraryFilter',
  'librarySorts',
  'libraryBoth',
  'libraryReload',
  'libraryBack',
  'libraryNothing',
  'libraryWatching',
  'libraryEmpty',
  'libraryChange',
  'libraryRussian',
  'libraryNarrow',
  'libraryLoading',
  // poster.spec.ts: the personal poster. Each test has its own library and its own choices.
  'posterChange',
  'posterUndo',
  'posterDefault',
  'posterViewer',
  'posterEscape',
  'posterHero',
  'posterNotInLibrary',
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
  // credits.spec.ts: cast and crew on the movie page and in the full list (they only read; each test still has its own account).
  'creditsRow',
  'creditsCastTab',
  'creditsCrewTab',
  'creditsTabKeys',
  'creditsPhone',
  'creditsList',
  'creditsNarrow',
  'creditsRussian',
  'creditsEmpty',
  'creditsJobs',
  'creditsGone',
  'creditsSeries',
  'creditsSeriesList',
  // people.spec.ts: a person's page. Statuses are in the account's own library, so each test has its own.
  'personFromCast',
  'personFromMakers',
  'personFromList',
  'personChips',
  'personNotInCatalog',
  'personRussian',
  'personDied',
  'personErrors',
  'personBio',
  // tokens.spec.ts: the access tokens belong to the account, so each test has its own.
  'tokensEmpty',
  'tokensCreate',
  'tokensWrite',
  'tokensValidation',
  'tokensServerError',
  'tokensWorks',
  'tokensRevoke',
  'tokensRussian',
  'tokensLimit',
  // franchise.spec.ts: the franchise strip and page. Statuses are in the account's own library, so each test has its own.
  'franchiseStrip',
  'franchiseNone',
  'franchisePage',
  'franchisePart',
  'franchiseRussian',
  'franchiseErrors',
  'franchiseNarrow',
  // scroll.spec.ts: the scroll position on navigation; the library's statuses are the account's own.
  'scrollPages',
  'scrollFilter',
  'scrollSlow',
  'scrollKeys',
  // ratings.spec.ts: the ratings tiles. The Russian and German ones change their own language.
  'ratingsRussian',
  'ratingsGerman',
  // german.spec.ts: the German interface; each changes its own language, the last two their library.
  'german',
  'germanCatalog',
  'germanSeason',
  // movie-facts.spec.ts: the Russian one changes its own language.
  'factsRussian',
  // movie-layout.spec.ts: the phone's action bar changes the account's own library.
  'layoutBarSpace',
  'layoutBarStatus',
  'layoutBarPlan',
  'layoutBarRate',
  'layoutBarAdd',
  // videos.spec.ts: the trailer button, the player overlay, the videos row and the videos page (the Russian ones change their own language).
  'videosHero',
  'videosRussian',
  'videosRow',
  'videosPage',
  'videosPageRussian',
  'videosNone',
  'videosPhone',
  'videosOverflow',
  'seriesPage',
  'seriesSeason',
  'seriesList',
  'seriesPhone',
  'seriesSearch',
  'seriesOpen',
  'seriesOpenNew',
  'seriesAddMenu',
  'seriesPhoneAdd',
  // categories.spec.ts
  'categoriesList',
  'categoriesSeries',
  'categoriesUser',
  'categoriesOldLink',
  'categoriesChips',
  // dialog-focus.spec.ts
  'focusMovie',
  'focusAdd',
  'focusAddPlain',
  'focusSeries',
  'focusTokens',
  'focusRemove',
  // users.spec.ts: the administrator resets the password of one, blocks another and deletes a third.
  'accountsList',
  'accountsReset',
  'accountsDelete',
  'accountsBlock',
  // footer.spec.ts: a regular user sees the footer too.
  'footerUser',
  // media-servers.spec.ts: connects the fake Plex; the others only see answers the test makes up.
  'plexConnect',
  'plexProblems',
  'plexUnmatchedKinds',
  'plexNoKey',
  'plexWaiting',
  'plexDialog',
  'plexFailed',
  // media-servers.spec.ts, "On your server": one connects the fake Plex, the other has no server.
  'plexBadge',
  'plexBadgeNone',
  // media-servers.spec.ts, the sync screen: connects the fake Plex for the first time.
  'plexSync',
  // media-servers.spec.ts: a Plex Home profile with a PIN, and an account without a Plex Home.
  'plexTeen',
  'plexFriend',
  // media-servers.spec.ts: the answer of the profile's choice is lost, the profile is connected anyway.
  'plexKid',
  // media-servers.spec.ts: the import page, from the first read to an import.
  'plexImport',
  // home.spec.ts: Home's Continue watching. Each test has its own library.
  'homeWelcome',
  'homeNothing',
  'homeWatching',
  'homeOldLinks',
  'homeNav',
  'homePhone',
  'homeUndoFails',
  'homeKeyboard',
  'homeKeyboardLast',
  'homeOffer',
  // next-episode-link.spec.ts: the next episode's link on Home, My series and the series page.
  'nextLink',
  'nextLinkPhone',
  'seriesOffer',
  'seriesBack',
  'seriesEpisodeToast',
  // library-types.spec.ts: the library types. The libStep* ones haven't answered "What
  // will your library hold?" yet (UNCHOSEN_KEYS); the others change their own choice.
  'libStep',
  'libStepPhone',
  'libSeriesOff',
  'libMoviesOff',
  'libLastType',
  'libPhone',
  'libStepLocale',
  'libSync',
  'libTexts',
  'libAddSeries',
  'libKept',
  // season-people.spec.ts: the people of a season and of an episode, series in a filmography.
  'seasonPeople',
  'seasonPeopleRu',
  'seasonPeopleNarrow',
  'seasonSpecials',
  'episodePeople',
  'episodeNoGuests',
  // episode.spec.ts: an episode's page.
  'episodePage',
  'episodeNav',
  'episodePeoplePage',
  'episodeUnknown',
  'episodeTypeOff',
  'episodePhone',
  'episodePeopleFail',
  'episodeUpcoming',
  'personSeries',
  // books.spec.ts: books are turned on per account, and the library is the account's own.
  'bookSettings',
  'bookTypeOff',
  'bookSearch',
  'bookPage',
  'bookList',
  'bookHome',
  'bookPerson',
  'bookRussian',
  'bookPhone',
  // manga.spec.ts: the same for manga (AniList's fake).
  'mangaSettings',
  'mangaTypeOff',
  'mangaSearch',
  'mangaPage',
  'mangaList',
  'mangaHome',
  'mangaPerson',
  'mangaRussian',
  'mangaPhone',
] as const

/** Accounts global.setup.ts leaves at "What will your library hold?"; every other one has answered it. */
export const UNCHOSEN_KEYS: readonly AccountKey[] = ['libStep', 'libStepPhone', 'libStepLocale']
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
  /** A key the fake MDBList (the fake TMDB's /mdblist) accepts. */
  mdblist: string
  /** The shape of an MDBList key, but the fake says no (403). */
  mdblistRejected: string
  /** The fake MDBList answers 503. */
  mdblistBroken: string
  /** The fake MDBList answers 429. */
  mdblistBusy: string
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
 * The public ids (internal/publicid) of the fake TMDB's movies, and of a few
 * made-up ones, by TMDB id. Written out, not worked out, so the tests also
 * check that the server gives these ids.
 */
const MOVIE_IDS: Record<number, string> = {
  157336: 'xcj9jr33w0', // Interstellar
  27205: '2cdmka5azc', // Inception
  329865: 'b50xmhwfa9', // Arrival
  861: '5a3ffx4twm', // Total Recall (1990)
  129: 'qxs1ta3ak5', // Spirited Away
  496243: '3bn3kfpfsq', // Parasite
  812: '2degjzvsrp', // Aladdin: animation
  515042: 'ew1n253ra0', // Free Solo: documentary
  8885: '9fvahahy4s', // Waltz with Bashir: animation and documentary
  9000101: '7yb0npcnfk', // Stargazers: Beyond, a part of the fake collection that only its page leads to
  999999999: '0vbhpjwbbk', // well-formed, but the fake TMDB doesn't know it
  900001: '5fqbn4mwnx', // made-up search results of the mocked searches
  900011: '6zqs05k3nn',
  900012: 'qzwzqwaxc1',
  900021: 'bb86yb894e',
  900031: 'fjwq1jvm72',
  900032: 'tv31fswyms',
}

/** A movie's public id, by its TMDB id (one of those listed above). */
export function movieId(tmdbId: number): string {
  const id = MOVIE_IDS[tmdbId]
  if (!id) throw new Error(`no public id known for TMDB movie ${tmdbId}; add it to MOVIE_IDS in env.ts`)
  return id
}

/** The address of a movie's page. */
export const moviePath = (tmdbId: number) => `/movies/${movieId(tmdbId)}`

/** The public ids of a few of the fake TMDB's people, by TMDB id (see MOVIE_IDS). */
const PERSON_IDS: Record<number, string> = {
  525: 'm1t2swwg3y', // Christopher Nolan
  3895: '96b1fmehk3', // Michael Caine
  1129: 'twyymkdgpr', // Jóhann Jóhannsson, who has a deathday
  947: 'f3e24ah9kk', // Hans Zimmer
  287: '4z4axvte7q', // Brad Pitt
}

/** The address of a person's page, by TMDB id. */
export function personPath(tmdbId: number): string {
  const id = PERSON_IDS[tmdbId]
  if (!id) throw new Error(`no public id known for TMDB person ${tmdbId}; add it to PERSON_IDS in env.ts`)
  return `/people/${id}`
}

/** The address of the page of the fake TMDB's one collection (franchise): Inception, Interstellar, Arrival, Stargazers: Beyond and one movie without a date. */
export const FRANCHISE_PATH = '/franchises/vr7cqy208s'

/** The public ids of the fake TMDB's series, by TMDB id (see internal/tmdb/tmdbfake/series.go). */
const SERIES_IDS: Record<number, string> = {
  95396: '16zwwjexbr', // Severance: Specials, two seasons, still returning
  456: 'wa8kssb15t', // The Simpsons: 18 seasons
  1429: 'ffsg93jjwy', // Attack on Titan: one episode, ended
  63: 'x65h570dan', // Upcoming: its second episode airs in 2099
}

/** The address of a series' page, by TMDB id. */
export function seriesPath(tmdbId: number): string {
  const id = SERIES_IDS[tmdbId]
  if (!id) throw new Error(`no public id known for TMDB series ${tmdbId}; add it to SERIES_IDS in env.ts`)
  return `/series/${id}`
}
