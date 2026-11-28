# AGENTS.md

How AI coding agents (Claude Code, Codex, Cursor and others) work in this repository. People are welcome to read it too.

Framepage is a self-hosted personal log of the movies you watch — later series, anime, books and manga. See [README.md](README.md) for what it is and where it is going.

> The code is being published step by step. This file grows with it: commands, the code map and conventions are added together with the parts they describe.

## Rules

1. **Docs follow the code.** A change that affects what the project does, how it is run or how it is built updates the matching docs in the same pull request.
   - [README.md](README.md) stays **short and written for people**: what Framepage is, why, its status and plans. Details go to `docs/`, and README only links to them.
   - This file is updated whenever the way of working changes.
2. **Tests are part of the work.** A feature is finished only with its tests, and only when the whole suite passes. Priority: UI tests → API tests → unit tests where the logic is tricky. Tests never call real outside services; they use fakes.
3. **One API for every client.** The web app, and later Android, a Telegram bot and AI assistants, all go through the same API and the same rules. Permissions are decided on the server, never only in a client.
4. **Speed is a requirement.** Opening a page never waits on an outside service. External calls happen only on an explicit user action or in the background.
5. **Nothing secret or personal in the repository.** No API keys, tokens, passwords, databases or data folders, real e-mail addresses, server names or IP addresses — not in code, tests, docs or commit messages.
6. **Stay in scope.** Do what the task asks. Put other ideas in the pull request description or an issue instead of building them.

## Commands

Run from the repository root. Setup and details: [docs/development.md](docs/development.md).

| Command | What it does |
|---|---|
| `npm run setup` | installs web and test dependencies and Chromium for Playwright |
| `npm run dev:server` / `npm run dev:web` | Go API on :4080 / Vite with hot reload on :5173 |
| `npm run build` | builds `web/dist` and `bin/framepage` with the web app embedded |
| `npm run check` | gofmt, go vet, ESLint, TypeScript (web and tests) |
| `npm test` | `go test ./...`, then the Playwright suite |

Before opening a pull request: `npm run check` is clean and `npm test` passes.

## Code map

```
cmd/framepage/          server entry point
cmd/tmdbfake/           fake TMDB on its own port, for UI tests
internal/config/        settings from environment variables
internal/server/        HTTP: REST API under /api, JSON errors, middleware, web app fallback
internal/store/         SQLite: open, migrations (migrations/NNNN_name.sql), queries
internal/tmdb/tmdbfake/ fake TMDB used by all tests
internal/testutil/      isolated server for API tests (real handler, temporary SQLite, fake TMDB)
internal/version/       build version
web/                    React app (Vite); web/dist is embedded into the binary
e2e/                    Playwright UI tests
```

## Conventions

**Go**
- Prefer popular, well-maintained libraries over writing our own when they cover what we need (database migrations: [goose](https://github.com/pressly/goose)). HTTP routing uses `net/http` with Go 1.22 patterns.
- API errors are `{"error": {"code", "message"}}` with a stable `code`.
- Migrations: add a new numbered file starting with `-- +goose Up`; never edit one that has been applied.
- `gofmt` is mandatory; comments explain *why*.

**Web**
- TypeScript strict; TanStack Query for server data.
- Every user-visible string goes through i18n: add the key to `web/src/i18n/en.ts` (the source of keys) and `ru.ts`.
- Tailwind with the design tokens in `web/src/index.css`; light and dark themes must both work.

**Tests**
- Playwright tests import `test` and `expect` from `e2e/tests/fixtures.ts` and prepare their own data.
- Go API tests start an isolated server with `testutil.New(t)`.
- Tests never call the real TMDB; `internal/tmdb/tmdbfake` answers instead.

## Pull requests

- Every change reaches `main` through a pull request; nothing is pushed to `main` directly.
- One pull request is one step that makes sense on its own. Its description says what changed and why, in plain English.
- Commit messages: a short summary line, then what and why.
- Before opening a pull request: the checks and the full test suite pass, and the docs are up to date.
