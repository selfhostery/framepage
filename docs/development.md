# Development

How to build and run Framepage from source. For now the project is the server and its tests; the database and the web app are coming next.

**The recommended way to work on Framepage is with Docker**: nothing else to install, the same environment on every computer, and the server restarts by itself when you change the application code. Running it with Go installed on your computer still works and is described below, but Docker is the default for development.

## With Docker (recommended)

You need [Docker](https://docs.docker.com/get-started/get-docker/) with Compose (Docker Desktop on Windows and macOS).

```sh
docker compose up        # first start builds the image; then http://127.0.0.1:4080
```

- The server **rebuilds and restarts by itself** when you change the application code: Go files in `cmd/` and `internal/`, or `go.mod`/`go.sum` ([air](https://github.com/air-verse/air) watches them). Test files (`*_test.go`) don't trigger a restart; run the tests instead.
- Logs, including a line for every request, appear in the same terminal.
- Stop with Ctrl+C, or `docker compose down` from another terminal.
- Run commands inside the same environment:

```sh
docker compose run --rm server go test ./...
docker compose run --rm server go vet ./...
```

What's where: `compose.yaml` (the service, port, mounted source and Go caches), `Dockerfile.dev` (Go toolchain plus air), `.air.toml` (what to rebuild and how). The image doesn't contain the code: your working copy is mounted into it.

This setup is for development only. An image for running Framepage on a server comes later.

## With Go on your computer (alternative)

If you prefer not to use Docker, you need **Go 1.27+**. There is no automatic restart here: stop and start the server yourself after changes.

```sh
go run ./cmd/framepage
```

The server starts on `http://127.0.0.1:4080`. Check that it answers:

```sh
curl http://127.0.0.1:4080/api/health
# {"status":"ok","version":"dev"}
```

Stop it with Ctrl+C.

To build a binary:

```sh
go build -o bin/ ./cmd/framepage
./bin/framepage
```

## Configuration

Environment variables, all optional:

| Variable | Default | Meaning |
|---|---|---|
| `FRAMEPAGE_ADDR` | `127.0.0.1:4080` | address to listen on |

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
| `GET /api/health` | 200 `{"status": "ok", "version": "…"}` |
| anything else | 404 `{"error": {"code": "not_found", "message": "…"}}` |

## Checks and tests

```sh
gofmt -l .      # must print nothing
go vet ./...
go test ./...   # all tests
```

Tests live next to the code they test (`internal/**/*_test.go`) and use only the standard library:

- **API tests** start the real HTTP handler on a local port with `net/http/httptest` and check status codes, headers and JSON bodies.
- **Unit tests** cover small pieces of logic, such as reading settings and choosing the log level.
