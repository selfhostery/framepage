# AGENTS.md

How AI coding agents (Claude Code, Codex, Cursor and others) work in this repository. People are welcome to read it too.

Framepage is a self-hosted personal log of the movies you watch — later series, anime, books and manga. See [README.md](README.md) for what it is and where it is going.

> The code is being published step by step. This file grows with it: commands, the code map and conventions are added together with the parts they describe.

## Rules

1. **Docs follow the code.** A change that affects what the project does, how it is run or how it is built updates the matching docs in the same pull request.
   - [README.md](README.md) stays **short and written for people**: what Framepage is, why, its status. Details go to `docs/`, and README only links to them.
   - This file is updated whenever the way of working changes.
2. **Tests are part of the work.** A feature is finished only with its tests, and only when the whole suite passes. Priority: UI tests → API tests → unit tests where the logic is tricky. Tests never call real outside services; they use fakes.
3. **One API for every client.** The web app, and later Android, a Telegram bot and AI assistants, all go through the same API and the same rules. Permissions are decided on the server, never only in a client.
4. **Speed is a requirement.** Opening a page never waits on an outside service. External calls happen only on an explicit user action or in the background. The one exception: the first time anyone opens a movie the shared catalog doesn't have yet, a series it doesn't have yet (with all its seasons; also when one of its seasons is opened first), or a person's page whose details it doesn't have yet (a person may be in the catalog from a movie's credits before their page is ever opened), it is imported from TMDB before it is shown, so every page is drawn from our own data; after that it never waits again.
5. **Nothing secret or personal in the repository.** No API keys, tokens, passwords, databases or data folders, real e-mail addresses, server names or IP addresses — not in code, tests, docs or commit messages.
6. **Stay in scope.** Do what the task asks. Put other ideas in the pull request description or an issue instead of building them.
7. **Prefer well-maintained libraries.** When a popular, actively maintained package does what we need, use it instead of writing our own.
8. **Screens follow [DESIGN.md](DESIGN.md).** Read it before building or changing any screen: its tokens, components and size classes, and its check at phone, tablet and desktop widths in both themes. A change of look starts in DESIGN.md, not in a component.
9. **Use the terms of [GLOSSARY.md](GLOSSARY.md)** in code, docs and pull requests, and do not drift to synonyms. **GLOSSARY.md changes only with the owner's approval**: adding, rewording or removing a term needs the owner's agreement on the exact text first; propose it, do not edit the glossary on your own. When a term is renamed, the code, the API, the database and the docs are renamed with it.

## Principles

- **Private libraries, shared catalog.** Each user's statuses, ratings and history are theirs alone. Data about a title is stored once per server and shared, and never shows who added it.
- **Fast.** Pages read only the local database. Outside services (TMDB, Plex and the like) are called in the background or on an explicit action, never while a page opens. The one exception is the first open of a movie the catalog doesn't have yet, or of a person's page whose details it doesn't have yet. That open waits for the import, so every page is drawn from our own data.
- **Simple to host.** One program with a built-in database.
- **Ready for every type of title.** A title has a type (`movie`, `series`, `book` and `manga`) and one or more categories of its type's set (for movies and series: live action, animation, anime, documentary, see [docs/title-categories.md](docs/title-categories.md)). Anime is a category of movie or series, not a type of its own. Things only one type has (seasons and episodes, volumes and chapters, editions) are added with that type, without changing the core.

## Commands

Run from the repository root. Details: [docs/development.md](docs/development.md).

**Develop with Docker** — it is the recommended way. Running with Go installed locally still works as an alternative.

| Command | What it does |
|---|---|
| `docker compose up` | **recommended:** web app on `127.0.0.1:5173` (Vite, hot reload) and the Go API on `127.0.0.1:4080`; the API is rebuilt and restarted when application code in `cmd/`, `internal/` or `go.mod`/`go.sum` changes (not on test-file changes) |
| `docker compose run --rm server <command>` | runs a command (e.g. `go test ./...`) in the same Docker environment |
| `go run ./cmd/framepage` | alternative without Docker: starts the server on `127.0.0.1:4080` with Go installed locally |
| `go build -o bin/ ./cmd/framepage` | builds `bin/framepage` (embeds whatever is in `web/dist`) |
| `docker build -t framepage .` → `scripts/image-smoke-test.sh framepage` | builds the self-hosting image (`Dockerfile`) and checks that it starts and works ([self-hosting.md](docs/self-hosting.md)) |
| `docker compose run --rm web npm run lint` / `npm run typecheck` / `npm run build` | web app checks and build (in `web/`) |
| `docker compose -f compose.test.yaml down` → `run --rm e2e` → `down` | UI tests (Playwright) on a separate test stand; the first `down` makes sure the test server is built from the current code |
| `docker compose -f android/compose.yaml run --rm android ./gradlew assembleDebug lintDebug testDebugUnitTest` | the Android app: debug APK, Android lint and its tests on the JVM, in Docker ([android.md](docs/android.md)) |
| `docker compose -f desktop/compose.yaml run --rm desktop` | the desktop app for Windows, built for Linux to check its logic, and its UI tests over WebDriver under Xvfb against a fresh server (`down` before and after, as for the UI tests; [desktop.md](docs/desktop.md)); the Windows installers are built only on GitHub Actions |
| `gofmt -l .` | lists files that need formatting (must print nothing) |
| `go vet ./...` | static checks |
| `go test ./...` | all tests |

Before opening a pull request: `gofmt -l .` prints nothing, `go vet ./...` is clean and `go test ./...` passes (in Docker: `docker compose run --rm server <command>`); for web changes, `npm run lint` and `npm run typecheck` pass as well (`docker compose run --rm web <command>`); the UI tests pass on a fresh test stand (`docker compose -f compose.test.yaml down`, then `docker compose -f compose.test.yaml run --rm e2e`); for Android changes, `assembleDebug lintDebug testDebugUnitTest` passes (the command above); for desktop changes, the desktop app's Rust and UI tests pass (the command above and [desktop.md](docs/desktop.md#building-and-testing)).

## Code map

```
cmd/framepage/      server entry point: settings, HTTP server, clean shutdown; `framepage healthcheck` for the image's HEALTHCHECK
cmd/tmdbfake/       runs the fake TMDB, under `/mdblist` the fake MDBList, under `/openlibrary` and `/openlibrary-covers` the fake Open Library, under `/anilist` and `/anilist-images` the fake AniList and under `/plextv`, `/plex`, `/fake/plex` the fake Plex, as a server (the UI test stand starts it)
internal/config/    settings from environment variables
internal/auth/      password hashing (argon2id), session tokens and personal access tokens
internal/server/    HTTP: routes, the MCP endpoint `/mcp` (token check, scopes, Origin check), JSON responses and errors, middleware, sessions (the cookie of the web app, the device sessions of apps with their Bearer key), accounts, registration, the user's own profile, preferences, library types (and what a type turned off hides: the user's lists, suggestions, MCP tools, and changes of its titles in the library) and password change, personal access tokens, the user's media servers (connecting Plex with a code and the Plex Home profile, "Sync now", the items that are not matched, the libraries to read, the import from Plex in `plex_import.go`), sign-in protection, the server's TMDB and MDBList keys, movie search, opening a movie, the administrator's view of the catalog and of its refresh, the administrator's user management (the list of accounts, password reset links, deleting an account), the library (add, change, remove, restore, filter and sort), posters and the user's own poster choice, a series and its seasons
internal/catalog/   the movie service: the ranked search over the shared catalog, TMDB, Open Library and AniList (titles and people, `search.go`), opening a movie by its public id (importing a new movie into the catalog), the whole catalog for the administrator, add to a user's library, change, remove and restore a library entry, the library with its status filter, counts and sorting, the posters a user can pick, a movie's cast and crew (the makers rule, departments), a person's page (the import on first open, the filmography by job), franchises (a movie's collection, imported with the movie, read from the database only), the facts about a movie (budget, box office, studios, releases by country; imported with the movie), its videos (YouTube trailers, teasers and clips, the main trailer rule, the list by type; imported with the movie), TV series (the import of a series with its seasons and episodes on first open, its credits from all seasons and the credits of each season and episode; `series.go`; a user's progress per episode, the statuses that follow it and up next; `progress.go`), the catalog refresh (every title fetched from TMDB again when its time comes, in the background; `refresh.go`), the ratings job (IMDb, Rotten Tomatoes and Metacritic from MDBList, in the background), asking TMDB for the matching of media server items (`match.go`), the the import from Plex (`plex_import.go`: Plex compared with the library, the import, the first read's titles), suggestions from the media servers and the bell (`suggest.go`: what Plex would change, made after every poll, accepted or declined by the user) (the HTTP handlers only call it)
internal/mcptools/  the MCP tools for AI assistants (search, movie, library; write tools only for a token with write access); they call internal/catalog, no HTTP; docs/mcp.md
internal/images/    local copies of TMDB posters and people's photos, Open Library's book covers and authors' photos, AniList's manga covers and people's pictures, and YouTube video thumbnails: downloaded once into the data folder, then served from there (only the poster picker shows posters straight from TMDB's image server)
internal/publicid/  the public ids of movies, people, franchises and series (/movies/n8q90q3jgz), the one id of a movie or a person in the API and in addresses: a reversible encoding of the source, the type and the source's own id, so an id can be turned back into the TMDB id
internal/secret/    AES-256-GCM encryption of secrets at rest (key file `secret.key` in the data folder)
internal/anilist/   AniList GraphQL client (a manga, a person with their manga, the search; one request every two seconds, people before the background, a 429 stops it for `Retry-After`); `anilistfake/` is the fake all tests use, served under `/anilist` by `cmd/tmdbfake` (docs/manga.md)
internal/openlibrary/ Open Library API client (search, works, authors, an author's works; one request a second); `openlibraryfake/` is the fake all tests use, served under `/openlibrary` by `cmd/tmdbfake` (docs/books.md)
internal/mdblist/   MDBList API client (key check, the ratings of movies by TMDB id; `mdblistfake/` is the fake MDBList tests use, served under `/mdblist` by `cmd/tmdbfake`)
internal/mediaserver/ what Framepage needs from a media server (the Source interface and its types: libraries, items with external ids, an account's watch state, plays) and the rule for addresses (https, plain http only to the user's own networks; its HTTP client); `plex/` is the Plex Media Server client (guids, the choice of connections, app.plex.tv links), `plex/plexfake/` the fake Plex (plex.tv and two servers) tests use; docs/media-servers.md
internal/media/     connecting users' Plex accounts: the code sign-in and the choice of a Plex Home profile (kept in memory with the token of the account that entered the code, never stored), reading the servers an account can open (the address that answers as that server, its libraries) and storing them with the tokens sealed, disconnecting; the sync (`sync.go`: the hourly loop and "Sync now", reading every library in pages, matching the items to TMDB); the five-minute poll of what each account watched, started and rated, the plays of the server's history, the hourly check of what was removed and the daily check that reads everything again (`watch.go`); docs/media-servers.md
internal/plextv/    plex.tv client: PIN sign-in with a code for plex.tv/link, the account, its servers with tokens and connections, the Plex Home profiles and the switch to one
internal/tmdb/      TMDB API client (key format detection and check, movie search, details and posters, a series with all its seasons, finding a title by its IMDb or TVDB id, a person by their IMDb or Wikidata id); `tmdbfake/` is the fake TMDB all tests use (API and posters)
internal/store/     SQLite: open, migrations (migrations/NNNN_name.sql from 0001_base.sql on, run by goose), accounts (with their library types, the administrator's list, blocking, deleting and password reset links), personal access tokens, settings, linked media server accounts with their servers and libraries (`media.go`), the libraries a user chose to read and the items ignored (`media_choices.go`), the import page's data and the import's transaction (`plex_import.go`), what is on the servers with its match to TMDB (`media_server_items.go`), what each account did with them and the watch history (`media_watch.go`), the suggestions, removals and notifications (`suggestions.go`) and the sync screen's list of them (`suggestion_list.go`), the problems of media servers in the bell (`media_problems.go`), the shared catalog with its search index, its refresh queue and the categories of titles (each title type's set — for movies and series live action, animation, anime, documentary —, the rule and the administrator's choice), people and credits (a person's filmography snapshot), franchises (a collection's movies snapshot), series with their seasons and episodes, users' libraries and their own poster choices
internal/version/   build version
api/openapi.yaml    the API: every endpoint, request, answer and error (OpenAPI 3.1)
web/                React + TypeScript app (Vite, Tailwind); web/dist is embedded into the binary (web/embed.go)
web/src/pages/      one file per screen (first run, sign-in, sign-up, "What will your library hold?", a type turned off, Home with Continue watching, My movies, the movie page, a person's page, a franchise's page, my series, a series, a season, an episode, the account settings in sections, the import page of a Plex account (libraries, the read, the import, what is not matched), the sync screen with Plex's suggestions, server settings, the administrator's catalog and users, setting a new password with a reset link)
web/src/components/ shared parts (the shell's navigation: sidebar, icon rail, bottom bar and drawer, back and forward in the desktop app (`HistoryArrows.tsx`); search, poster, toast, the "Add to library" button, the status dropdown, the star rating, the movie page's hero, poster viewer and picker, the password reset link dialog, the catalog refresh panel, the media servers section of the settings (`MediaServersSection.tsx`; a server's problem box in `MediaServerProblem.tsx`, its texts and *Check again* in `lib/serverProblems.ts`; the choice of libraries to read in `PlexLibraries.tsx`) with the steps of connecting Plex: the code, its checks and countdown, "Who are you?" (`PlexConnect.tsx`), the password change of the settings' Security section (`PasswordSection.tsx`), the library types' cards of "What will your library hold?" and Settings → Library (`LibraryTypesPicker.tsx`), "Add to library" for a title of a type turned off, which turns the type on (`TypeOffAdd.tsx`), Mine card, Plex's rating, progress and watch history on a title's page (`WatchBits.tsx`), the suggestions from Plex on a title's page (`SuggestionBits.tsx`) and the bell in the top bar (`BellMenu.tsx`), phone action bar, ratings card, facts card and franchise strip, the footer); components/ui has the shadcn/ui-based basic pieces (button, form fields, the ⓘ with a note `InfoTip.tsx`)
web/src/api/        server calls as TanStack Query hooks
web/src/lib/        `utils.ts` (`cn()`), helpers: theme, validation, error texts, safe redirects, status texts, the context behind the toast, rating format, giving the focus back when a dialog closes (`focusReturn.ts`), copying to the clipboard also without https (`copy.ts`), the look of a menu's current item (`navStyles.ts`), marking a series' next episode with Undo (`markNext.ts`), merging the late books into the search results (`searchView.ts`)
web/src/assets/     TMDB's logo for the footer's attribution, as TMDB supplies it (their terms: unchanged)
e2e/                UI tests (Playwright); compose.test.yaml runs them against a fresh server
android/            the Android app (Kotlin, Jetpack Compose); its build environment in android/Dockerfile and android/compose.yaml; code map, decisions and plan in docs/android.md
android/app/src/main/…/framepage/ data/ (the server's address, settings on the phone), data/api/ (Retrofit client, answer types, errors, the Bearer key), data/session/ (the session and its key sealed with the Android Keystore), platform/ (Custom Tabs, the per-app language), ui/ (screens with their ViewModels: connect, sign-in, shell, home, library, search, title (shared by the movie and series pages), movie, series, settings, librarytypes, admin (the administration: Users, the catalog, the categories of a title, Server settings), people (Cast & crew, the full lists, a person's page), theme)
android/app/src/test/ the app's tests on the JVM (Robolectric for the Compose UI tests); testing/ has the fake server and the app with fakes
desktop/            the desktop app for Windows (Tauri 2): a window with the web app of the user's server, its one screen of its own the server's address (ui/), the Rust shell in src-tauri/ (the window and its navigation rule, the address check, the settings, the menu, the tray with the bell's count, the bell read with the window's session and its notifications, the start with Windows), the UI tests over WebDriver in e2e/; the Linux build environment in desktop/Dockerfile and desktop/compose.yaml; decisions, code map and tests in docs/desktop.md
compose.yaml        local development with Docker (with Dockerfile.dev and .air.toml)
compose.plex.yaml   a throwaway test Plex for work on media servers (scripts/plex-test-media.sh fills it); docs/media-servers.md
Dockerfile          the self-hosting image; docs/self-hosting.md and docs/compose.example.yaml are its guide, scripts/image-smoke-test.sh its check
```

## Conventions

**Go**
- HTTP routing uses `net/http` with Go 1.22 patterns.
- Every error response is JSON: `{"error": {"code", "message"}}`. `code` is stable and machine-readable; clients translate it. Validation errors are 422 `validation_failed` with `fields: {name: code}` (`required`, `too_short`, `too_long`, `invalid`, `weak`, `taken`, `not_allowed` — a valid value the current state doesn't accept).
- The API is described in `api/openapi.yaml`, not in prose docs. Adding or changing an endpoint, a status code, a field or an error code changes the spec in the same pull request. The API tests check the answers they get against it (except the catch-all 404 and the CSRF guard's answers for methods a path doesn't have), so a change no test exercises, such as a new request field, still needs the spec updated by hand and an API test.
- New endpoints: wrap anything that needs an account in `requireAccount` (administrators only: `requireAdmin`) and take the account from `currentAccount(r)`; the role comes from the database on every request, never from the client. Request bodies are JSON read with `decodeJSON` (unknown fields are refused); state-changing requests pass the CSRF guard in `guardCrossSite`. Passwords go only through `internal/auth`, and session tokens are stored only as their SHA-256. Details: [docs/development.md](docs/development.md#accounts-and-security).
- MCP tools call `internal/catalog`, never the store directly; a tool change updates [docs/mcp.md](docs/mcp.md).
- `gofmt` is mandatory; comments explain *why*.
- Only `internal/store` talks to the database. Migrations: a new numbered file in `internal/store/migrations` starting with `-- +goose Up` (only when SQL can't do it, a Go migration registered in `migrations()`). `0001_base.sql` is the whole schema as of v0.4.0, when the earlier migrations were folded into it; a database made before that is refused (`store.ErrOldDatabase`) and must be made anew. From v0.4.0 on migrations are only added: never edit one that has been merged into `main`; tables are `STRICT`. Every migration updates `docs/database.md` (diagram, tables, example rows) in the same pull request.

**Web**
- TypeScript strict; server data through TanStack Query hooks in `web/src/api/`.
- Colors and fonts come from the tokens in `web/src/index.css` (Tailwind classes like `bg-surface`, `text-muted`); light and dark must both work.
- Every user-visible text goes through i18next: `t('key')` from `useTranslation()`. Add the key to `web/src/i18n/en.ts` (the source of keys) **and** `ru.ts` and `de.ts`; keys are flat strings (`group.name`).
- Package versions are pinned exactly; take the latest stable release that is at least two weeks old.
- `.tsx` component files export only components (React Fast Refresh); helpers go to `web/src/api/` or `web/src/lib/`.
- Closing a dialog, a sheet or a menu gives the keyboard focus back to what opened it. A radix-ui `Dialog.Trigger` or menu trigger does that itself, as long as it is not drawn anew or disabled by the save (don't `key` it by the data it changes); anything else uses `web/src/lib/focusReturn.ts` (details: [docs/development.md](docs/development.md#the-web-app)).

**Tests**
- Tests sit next to the code (`*_test.go`). Every endpoint gets an API test: start the real handler with `httptest.NewServer(server.New(...))` and a real SQLite database in `t.TempDir()`, and check the status, headers and JSON body, including error cases.
- UI tests (`e2e/tests`) cover what a person does in the web app; every user-visible feature gets one. Find elements by role, label or text; simulate server problems with `page.route`.
- Settings are read through `config.LoadFrom(getenv)`, so tests pass a map instead of touching the real environment.

## Security

- Vulnerabilities are reported privately ([SECURITY.md](SECURITY.md)), never in public issues.
- GitHub secret scanning with push protection is on: a push containing a token or key that GitHub recognizes is refused. It knows many formats, not all, so it is a safety net only: never commit secrets (see the rules above).
- Dependabot opens pull requests for vulnerable dependencies; they go through the same review as any other pull request.

## Pull requests

- Every change reaches `main` through a pull request; nothing is pushed to `main` directly. GitHub enforces it with two rulesets on `main`:
  - **for everyone, including administrators:** no direct pushes, no force pushes, `main` can't be deleted, linear history, every review conversation resolved, **squash merge only** (other branches may be merged any way), and every CI check passed (**Go: lint**, **Go: unit tests**, **Go: API tests**, **Go: MCP tests**, **Web: lint**, **Web: build**, **UI tests**);
  - **the owner's approval:** one approving review from a code owner ([.github/CODEOWNERS](.github/CODEOWNERS)); a new commit dismisses the approval. Repository administrators may bypass only this one, and only when merging a pull request (`gh pr merge <N> --squash --admin`) — that is how the owner's own pull requests are merged, since GitHub doesn't let authors approve their own.
- One pull request is one step that makes sense on its own. Its description says what changed and why, in plain English.
- Commit messages: one short summary line; the details go in the pull request description.
- Before opening a pull request: the checks and the full test suite pass, and the docs are up to date.
- **CI** ([.github/workflows/ci.yml](.github/workflows/ci.yml)) runs the same checks and tests on every pull request, one check per kind: **Go: lint** (`gofmt`, `go vet`), **Go: unit tests**, **Go: API tests**, **Go: MCP tests**, **Web: lint** (ESLint), **Web: build** (type check and Vite build) and **UI tests**. All seven must pass before a pull request can be merged (required checks on `main`; renaming a job means updating the ruleset). GitHub shows each as `CI / <name> (pull_request)`: the part in brackets is the event that started the run (`push` for `main`). A pull request that changes only Markdown files (`*.md`, anywhere) skips all the checks, the Android and desktop jobs and **Image: build and start**: a job skipped by its `if` counts as passed, so such a pull request can still be merged; any other changed file (`api/openapi.yaml` and `docs/compose.example.yaml` included) runs the seven checks and the image job, and every push to `main` runs the seven checks and the image job; the Android job and **Desktop: Windows build and test** (the Windows installers as the run's artifact, and the UI tests of the installed app, [docs/desktop.md](docs/desktop.md#on-github-actions); it runs only when `desktop/` or the workflow changed) keep their own path filters, for a push to `main` too (compared with the commit `main` had before). If change detection itself fails, the checks run rather than skip. A change of `main` publishes the self-hosting image as `edge` ([.github/workflows/image.yml](.github/workflows/image.yml)). A tag `vX.Y.Z` is one version of everything: it runs [.github/workflows/android-release.yml](.github/workflows/android-release.yml) (the signed Android release APK attached to the tag's GitHub release, [docs/android.md](docs/android.md#releases)) and publishes the image as `X.Y.Z`, `X.Y`, `X` and `latest` ([docs/development.md](docs/development.md#releases)). Details: [docs/development.md](docs/development.md#checks-and-tests).
- [CodeRabbit](https://coderabbit.ai/) reviews every pull request automatically, using this file as its guidelines; its settings are in [.coderabbit.yaml](.coderabbit.yaml) (set to report only real problems, not style or unlikely edge cases). Read its comments and either fix them or reply why not. Its pre-merge checks flag missing doc updates (warning) and secrets or personal data (error).

## Agent skills

### Issue tracker

Issues live in GitHub Issues of selfhostery/framepage (`gh` CLI). See `docs/agents/issue-tracker.md`.

### Triage labels

The default five labels: `needs-triage`, `needs-info`, `ready-for-agent`, `ready-for-human`, `wontfix`. See `docs/agents/triage-labels.md`.

### Domain docs

Single-context: one `GLOSSARY.md` at the repo root and ADRs in `docs/adr/`. See `docs/agents/domain.md`.
