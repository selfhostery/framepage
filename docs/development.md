# Development

How to build Framepage from source, run it and run the tests.

## Requirements

- **Go 1.27+**
- **Node.js 24+** — only to build the web app and run UI tests; Framepage itself doesn't need it.

## Build and run

```sh
npm run setup     # web and test dependencies, Chromium for UI tests
npm run build     # builds the web app and bin/framepage with it embedded
./bin/framepage   # http://127.0.0.1:4080
```

While working on the code, run the server and the web app separately; the web app reloads on every change:

```sh
npm run dev:server   # Go API on 127.0.0.1:4080
npm run dev:web      # Vite on http://127.0.0.1:5173, /api is passed to Go
```

## Configuration

Environment variables, all optional:

| Variable | Default | Meaning |
|---|---|---|
| `FRAMEPAGE_ADDR` | `127.0.0.1:4080` | address to listen on |
| `FRAMEPAGE_DATA_DIR` | `data` | folder for the database |
| `FRAMEPAGE_LOG_LEVEL` | `info` | `debug`, `info`, `warn` or `error` |
| `FRAMEPAGE_TMDB_API_URL` | `https://api.themoviedb.org/3` | TMDB API; tests point it at a fake |

## Tests

```sh
npm run check        # gofmt, go vet, ESLint, TypeScript
npm test             # everything: Go tests, then UI tests
npm run test:api     # Go tests only
npm run test:e2e     # builds the web app, then runs the UI tests
npm run test:e2e:ui  # the same in Playwright's interactive window
```

- **UI tests** (`e2e/tests/*.spec.ts`) drive a real Chromium against the real server with a fresh database (`e2e/.data/`).
- **Go tests** live next to the code (`internal/**/*_test.go`). `testutil.New(t)` starts an isolated server: the real handler, SQLite in a temporary folder, the fake TMDB.
- **TMDB is never called in tests.** `internal/tmdb/tmdbfake` answers like the real API; `cmd/tmdbfake` runs it on its own port for the UI tests.
