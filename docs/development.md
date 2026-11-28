# Development

How to build and run Framepage from source. For now the project is just the server; the web app, the database and the tests are coming next.

## Requirements

- **Go 1.27+**

## Run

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

## Checks

```sh
gofmt -l .      # must print nothing
go vet ./...
```
