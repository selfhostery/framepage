# Development

How to build and run Framepage from source. For now the project is the server with its database and accounts (first-run setup, sign-in), the start of the web app, and tests.

**The recommended way to work on Framepage is with Docker**: nothing else to install, the same environment on every computer, the server restarts and the web app refreshes by themselves when you change the code. Running it with Go installed on your computer still works and is described below, but Docker is the default for development.

## With Docker (recommended)

You need [Docker](https://docs.docker.com/get-started/get-docker/) with Compose (Docker Desktop on Windows and macOS).

```sh
docker compose up        # first start builds the image and installs packages
```

Then open **http://127.0.0.1:5173** — the web app. Two services run:

| Service | Address | What it is |
|---|---|---|
| `web` | `127.0.0.1:5173` | the web app from the Vite dev server; it passes `/api` requests to `server` |
| `server` | `127.0.0.1:4080` | the Go API (and the last built web app, see [The web app](#the-web-app)) |

- The web app **updates in the browser as you save** (hot reload): changes to `web/src` appear without reloading the page.
- The server **rebuilds and restarts by itself** when you change the application code: Go files and SQL migrations in `cmd/` and `internal/`, or `go.mod`/`go.sum` ([air](https://github.com/air-verse/air) watches them). Test files (`*_test.go`) don't trigger a restart; run the tests instead.
- Logs, including a line for every request, appear in the same terminal.
- Stop with Ctrl+C, or `docker compose down` from another terminal.
- The development database lives in the Docker volume `data` (mounted at `/data`), not in your working copy, and survives restarts. To start from an empty database: `docker compose down -v` (deletes the volumes).
- Run commands inside the same environment:

```sh
docker compose run --rm server go test ./...
docker compose run --rm server go vet ./...
docker compose run --rm web npm run lint
docker compose run --rm web npm run typecheck
```

The web packages (`web/node_modules`) live in a Docker volume, not in your working copy: they are built for Linux, and a volume is much faster than a folder shared from Windows or macOS. On start the `web` service runs `npm ci`, which installs exactly what `package-lock.json` lists and refuses to start if it doesn't match `package.json`. To add or upgrade a package:

```sh
docker compose stop web
docker compose run --rm web npm install <package>@<version>   # updates package.json and package-lock.json
docker compose up -d web
```

Commit both `package.json` and `package-lock.json`.

What's where: `compose.yaml` (both services, ports, mounted source, data volume, Go caches and the web packages), `Dockerfile.dev` (Go toolchain plus air), `.air.toml` (what to rebuild and how). The image doesn't contain the code: your working copy is mounted into it.

This setup is for development only. An image for running Framepage on a server comes later.

## With Go on your computer (alternative)

If you prefer not to use Docker, you need **Go 1.27+** and, for the web app, **Node.js 26+**. There is no automatic restart here: stop and start the server yourself after changes.

```sh
go run ./cmd/framepage
```

The server starts on `http://127.0.0.1:4080`. Check that it answers:

```sh
curl http://127.0.0.1:4080/api/health
# {"status":"ok","version":"dev"}
```

Stop it with Ctrl+C. The database is created in `data/` next to where you started the server.

To build a binary:

```sh
go build -o bin/ ./cmd/framepage
./bin/framepage
```

The web app runs separately with hot reload; it passes `/api` to the server on `127.0.0.1:4080`:

```sh
cd web
npm install
npm run dev      # http://127.0.0.1:5173
```

## The web app

`web/` is a React app in TypeScript, built with [Vite](https://vite.dev/), styled with [Tailwind CSS](https://tailwindcss.com/) and the Framepage palette ("Graphite + amber", tokens in `web/src/index.css`). Server data is loaded with [TanStack Query](https://tanstack.com/query). The Noto Sans font is bundled, not loaded from Google.

- **In development** the Vite dev server serves the app with hot reload and passes `/api` to the Go server.
- **For release** `npm run build` writes the app to `web/dist`, and the Go binary **embeds** it: one program serves both the web app and the API. Any address that isn't `/api` or a real file gets `index.html`, so the app's own page addresses work; content-hashed files in `assets/` are cached by browsers for a year.

Until the web app is built, `web/dist` holds only a placeholder and the server answers `/` with a JSON error `web_not_built`. The app is embedded when the Go binary is built, so after `npm run build` rebuild and restart the server: in Docker `docker compose restart server` (air rebuilds on start); without Docker, run `go run` / `go build` again.

| Command (in `web/`) | What it does |
|---|---|
| `npm run dev` | dev server with hot reload |
| `npm run build` | type-checks and builds `web/dist` |
| `npm run lint` | ESLint |
| `npm run typecheck` | TypeScript |

Package versions are pinned exactly in `web/package.json`; `package-lock.json` is committed.

### Languages and themes

- **Languages:** English and Russian, with [i18next](https://www.i18next.com/) and react-i18next. Texts live in `web/src/i18n/en.ts` (the source of keys) and `ru.ts`; TypeScript reports a key missing from `ru.ts` and a mistyped key in `t('…')`. Keys are flat strings like `health.ok`. The language is the user's last choice, else the browser's language, else English; `<html lang>` follows it.
- **Themes:** system, light or dark (`web/src/lib/theme.ts`). The choice sets `data-theme` on `<html>`; without it the colors follow the system. A small synchronous script in `web/index.html` applies the saved choice before anything is drawn, so the page doesn't flash the other theme (it uses the same storage key as `theme.ts`).
- For now both are chosen in the page header and kept in this browser (`localStorage`); they move to the account settings once accounts exist.

## Configuration

Environment variables, all optional:

| Variable | Default | Meaning |
|---|---|---|
| `FRAMEPAGE_ADDR` | `127.0.0.1:4080` | address to listen on |
| `FRAMEPAGE_DATA_DIR` | `data` | folder for the database (`framepage.db`); created if missing; must not contain `?` (the server refuses to start). In Docker it is `/data`, a volume |

## Logs

The server logs to the console it was started from. How much it logs depends on the build:

| Build | Version | Log level |
|---|---|---|
| development: `go run`, plain `go build` | `dev` | **debug** — everything, including a line for every request |
| release: built with a version (the Docker image, later) | e.g. `v0.1.0` | **info** — start, stop and problems |

A release build sets the version like this:

```sh
go build -ldflags "-X framepage/internal/version.Version=v0.1.0" -o bin/ ./cmd/framepage
```

## API

| Request | Answer |
|---|---|
| `GET /api/health` | 200 `{"status": "ok", "version": "…"}`; 503 `db_unavailable` when the database doesn't answer |
| `GET /api/setup` | 200 `{"needsSetup": true}` while no administrator exists, `false` afterwards |
| `POST /api/setup` `{"email", "password"}` | 201 the new user (below) and a session cookie: creates the administrator and signs in. Works once; afterwards 409 `already_set_up` (even for an invalid body). 422 `validation_failed` |
| `POST /api/auth/login` `{"email", "password"}` | 200 the user and a session cookie. 401 `invalid_credentials` — the same answer for an unknown e-mail and a wrong password. 422 `validation_failed` when a field is empty |
| `POST /api/auth/logout` | 204; ends this browser's session on the server and clears the cookie (other sessions stay). Works signed out too |
| `GET /api/auth/me` | 200 the current user; 401 `unauthenticated` without a valid session |
| any other `/api/…` path | 404 `{"error": {"code": "not_found", "message": "…"}}` |
| any other path | the web app (`index.html` or a file from `web/dist`); only GET and HEAD, otherwise 405 `method_not_allowed`; 404 `web_not_built` before the app is built. Errors are JSON, as in the API |

A **user** is `{"id": 1, "email": "…", "displayName": "", "role": "admin"}`; `role` is `admin` or `user`, `displayName` is `""` until a name is set. The password hash never leaves the server.

Errors for every endpoint:

| Status | `error.code` | When |
|---|---|---|
| 400 | `bad_request` | the body isn't a single valid JSON object, is empty, has an unknown field, or is larger than 1 MiB |
| 401 | `unauthenticated` | the endpoint needs a signed-in user |
| 403 | `cross_site` | a state-changing request that looks cross-site (see [Accounts and security](#accounts-and-security)) |
| 415 | `json_required` | a state-changing request whose `Content-Type` isn't `application/json` |
| 422 | `validation_failed` | `error.fields` maps each wrong field to a code: `required`, `too_long`, `too_short`, `invalid` (not an e-mail) or `weak` (password rules) |

## Accounts and security

- **The first account is the administrator.** On a fresh database `GET /api/setup` says `needsSetup`, and `POST /api/setup` creates the administrator. The check "no users yet" and the insert are one SQL statement, so two simultaneous setups can't create two administrators.
- **E-mail** is the account name. It is trimmed and lower-cased, and must have one `@`, text before it, a dot in the domain, no spaces, at most 254 characters.
- **Passwords** are 10–256 characters with a lower-case letter, an upper-case letter, a digit and a symbol (any alphabet). They are hashed with **argon2id** (19 MiB of memory, 2 passes, 1 thread — the OWASP minimum) into a self-describing string, so the parameters can be raised later and old hashes still verify. Signing in with an unknown e-mail runs a dummy hash check, so it takes as long as with a wrong password, and the answer is the same. At most one hash per CPU core (at least 2) is computed at a time; further sign-ins wait in line, so a flood of requests can't exhaust memory. After the first run `POST /api/setup` answers 409 before validating or hashing anything.
- **Sessions:** signing in sets the cookie `framepage_session` — `HttpOnly`, `SameSite=Lax`, `Path=/`, 30 days, and `Secure` when the request came over HTTPS (directly or `X-Forwarded-Proto: https` from a proxy). The cookie holds a random 256-bit token; the database stores only its **SHA-256**, so session tokens can't be taken from a copy of the database and replayed. (A copy still holds the password hashes, which an attacker could try to guess offline — argon2id makes that slow.) The user and their role are read from the database on every request. Signing out deletes that session on the server.
- **CSRF:** `POST`, `PUT`, `PATCH` and `DELETE` requests under `/api` are refused when the browser says the request is cross-site (`Sec-Fetch-Site: cross-site` or `same-site`), when an `Origin` header names another host than the request's, or when the body isn't `Content-Type: application/json` (a plain HTML form can't send that). Together with `SameSite=Lax` this closes the usual cross-site tricks. Clients other than browsers just send JSON. A proxy in front of the server must keep the browser's `Host` header (the Vite dev server does: `changeOrigin: false` in `web/vite.config.ts`), otherwise `Origin` and `Host` differ and every change is refused.

## Database

Framepage keeps its data in **SQLite**: one file, `framepage.db` in the data folder, with its `-wal` and `-shm` companions. It runs in WAL mode (readers never wait for the writer) with foreign keys on. The driver is [modernc.org/sqlite](https://pkg.go.dev/modernc.org/sqlite), written in pure Go, so no C compiler is needed.

**Migrations** change the database structure step by step. They are SQL files in `internal/store/migrations`, named `NNNN_description.sql`, built into the binary, and applied by [goose](https://github.com/pressly/goose) when the server starts — each once, in order, in its own transaction. goose records what is applied in the `goose_db_version` table.

To change the structure, add a new file with the next number:

```sql
-- +goose Up
CREATE TABLE example (...) STRICT;
```

Never edit a migration that has already been applied: someone's database already ran it. Tables are `STRICT`, so SQLite checks column types.

What is in the database — every table, column and link, with a diagram — is described in [Database](database.md). Update it in the same pull request as the migration.

## Checks and tests

There are three kinds of tests, in this order of importance:

1. **UI tests** (Playwright, a real Chromium) — what a person does in the web app, click by click.
2. **API tests** (Go `httptest`) — every endpoint: status codes, headers, JSON, errors.
3. **Unit tests** — small pieces of tricky logic.

### Go checks and tests

```sh
gofmt -l .      # must print nothing
go vet ./...
go test ./...   # all Go tests
```

In Docker: `docker compose run --rm server <command>`. For the web app (in `web/`, or with `docker compose run --rm web`): `npm run lint`, `npm run typecheck`.

Go tests live next to the code they test (`internal/**/*_test.go`) and use only the standard library:

- **API tests** start the real HTTP handler on a local port with `net/http/httptest`, with a real SQLite database in a temporary folder, and check status codes, headers and JSON bodies.
- **Database tests** open a fresh database in a temporary folder: migrations run once, WAL and foreign keys are on.
- **Web app serving** is tested against a small in-memory build (`testing/fstest`): pages get `index.html`, assets are cached, `/api` is not swallowed.
- **Unit tests** cover small pieces of logic, such as reading settings, choosing the log level, password hashing and the validation rules.
- API tests that need a signed-in user use a small client with its own cookie jar and a server clock the test can move forward (to expire sessions).

### UI tests

UI tests (`e2e/tests/*.spec.ts`) drive a real browser against a real server: the built web app embedded in the Go binary — the way users will run it — with an empty database. They use [Playwright](https://playwright.dev/).

**With Docker** (recommended), stop any test stand left from an earlier run, then run everything, then clean up:

```sh
docker compose -f compose.test.yaml down
docker compose -f compose.test.yaml run --rm e2e
docker compose -f compose.test.yaml down
```

The first `down` matters: `run --rm e2e` reuses a test server that is still running, and that server holds the code and web build from when it started, so the tests could pass against old code.

`compose.test.yaml` is a separate test stand that never touches the development services or their data:

1. `web-build` builds the web app into `web/dist`;
2. `server` builds and starts the Go server with it embedded and an empty database (inside the container, so every run starts clean), and reports when it answers;
3. `e2e` runs the tests in the official Playwright image, which already has the browsers.

The first run takes about a minute (packages, Go build); later runs about half a minute. A failed test leaves a report in `e2e/playwright-report/` and a trace in `e2e/test-results/`; open the trace with `npx playwright show-trace <file>` or at [trace.playwright.dev](https://trace.playwright.dev/).

**Without Docker:** build the web app, start a server with its own empty database, then run the tests against it:

```sh
cd web && npm ci && npm run build && cd ..
# in its own terminal; a separate data folder keeps your development database out of the tests
FRAMEPAGE_DATA_DIR=./tmp/e2e-data go run ./cmd/framepage      # PowerShell: $env:FRAMEPAGE_DATA_DIR="./tmp/e2e-data"; go run ./cmd/framepage
cd e2e
npm ci
npx playwright install chromium
npx playwright test                    # BASE_URL=http://… to test another address
```

Stop the server with Ctrl+C and delete `tmp/e2e-data` afterwards, so the next run starts with an empty database again (`tmp/` is ignored by git).

Writing UI tests:

- Every test starts in a fresh browser: English, light system theme, nothing saved. Change it with `test.use({ locale: 'ru-RU' })` or `colorScheme: 'dark'`.
- Find elements the way a person does: `getByRole`, `getByLabel`, `getByText`; `data-testid` only where there is no accessible name.
- Simulate server problems with `page.route(...)` rather than breaking the server.
