# Testing

From the repository root, with the Go version in `go.mod`:

```sh
go fmt ./...
go vet ./...
go test ./...
go test -race ./...
go test -coverpkg=./... -coverprofile=coverage.out ./...
go build ./cmd/...
```

Race detection needs a compatible C compiler. The GitHub Actions Linux runner runs the race suite against service containers. Unit tests cover JWTs, client IP parsing, JSON validation, and health routing. Integration tests create and remove an isolated PostgreSQL schema and require a dedicated test Redis instance. The Redis instance must support Streams and XAUTOCLAIM. The suite exercises migrations, HTTP auth, ownership, concurrent idempotency, cache invalidation, scheduled delivery, retry, deduplication, and limiting.

For local integration runs, start disposable PostgreSQL and Redis and set `TEST_DATABASE_URL` and `TEST_REDIS_URL` in your test shell. PostgreSQL credentials need permission to create schemas. In development you can use private containers with loopback-only port mappings:

```sh
docker run --rm -d --name boilerplate-pg-test -e POSTGRES_PASSWORD=local-test-only -p 127.0.0.1:55432:5432 postgres:17-alpine
docker run --rm -d --name boilerplate-redis-test -p 127.0.0.1:56379:6379 redis:8-alpine
TEST_DATABASE_URL='postgres://postgres:local-test-only@127.0.0.1:55432/postgres?sslmode=disable' \
TEST_REDIS_URL='redis://127.0.0.1:56379/0' go test -v ./tests -run TestIntegration -count=1
docker stop boilerplate-pg-test boilerplate-redis-test
```

On PowerShell use `$env:TEST_DATABASE_URL = '…'` and `$env:TEST_REDIS_URL = '…'` before the Go command. A test run without those variables skips the integration suite.

The reproducible k6 script runs against a local stack by default:

```sh
k6 run tests/load.js
```

Set `BASE_URL` for a different authorized environment. Set `ACCESS_TOKEN` to target a task-list endpoint instead of liveness and increase the local rate limit if you want to measure application throughput rather than 429 responses. Report the environment and script parameters with any results.
