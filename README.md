# go-boilerplate

A Go scaffold with separate API and worker commands. The API serves `GET /healthz`. The worker starts and waits for a shutdown signal until you add a job consumer. The scaffold uses the Go standard library.

## Run locally

Install Go 1.27.2 or newer. In separate terminals, run:

```sh
go run ./cmd/api
go run ./cmd/worker
```

Open `http://localhost:8080/healthz` to check the API. Use Ctrl+C to stop either process. Set `HTTP_PORT` or `SHUTDOWN_TIMEOUT` in the environment to override the API defaults. The Go binary reads process environment variables. Docker Compose reads the root `.env` file.

## Run with Docker Compose

Copy `.env.example` to `.env` if you want to change the Compose defaults. Then run:

```sh
docker compose up --build
```

The API is published on `127.0.0.1:8080` by default. Change `API_PORT` in `.env` to select a different host port. Stop and remove the containers with `docker compose down`.

## Checks

```sh
go mod tidy -diff
go vet ./...
go test ./...
go build ./cmd/...
```

CI also runs the race detector and builds the Docker images.

## Layout

- `cmd/api` and `cmd/worker` contain the process entry points.
- `internal` contains configuration, HTTP routes and handlers, and directories for application packages.
- `migrations` is reserved for database migrations.
- `tests` contains cross-package tests. Keep package-specific unit tests next to the code they cover.
