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
| `FRAMEPAGE_LOG_LEVEL` | `info` | `debug`, `info`, `warn` or `error` |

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
