# go-boilerplate

A Task Management REST API you can run, study, and reuse. The API and worker are two processes in one Go module. They use `net/http`, pgxpool and raw PostgreSQL SQL, Redis, signed JWT access tokens, bcrypt, structured slog logs, and Prometheus.

## Start locally

Install Docker with Compose v2. Copy the environment template on a fresh checkout and set `POSTGRES_PASSWORD` and `JWT_SECRET` to separate random secrets. Use URL-safe characters for the Compose password because it is substituted into a database URL. Keep `.env` private.

On a Unix shell:

```sh
cp .env.example .env
printf '\nPOSTGRES_PASSWORD=%s\nJWT_SECRET=%s\n' "$(openssl rand -hex 24)" "$(openssl rand -hex 32)" >> .env
docker compose up --build
```

On PowerShell:

```powershell
Copy-Item .env.example .env
function New-LocalSecret {
    $bytes = New-Object byte[] 32
    $rng = [Security.Cryptography.RandomNumberGenerator]::Create()
    try { $rng.GetBytes($bytes) } finally { $rng.Dispose() }
    [BitConverter]::ToString($bytes).Replace('-', '').ToLowerInvariant()
}
Add-Content .env ("POSTGRES_PASSWORD=" + (New-LocalSecret))
Add-Content .env ("JWT_SECRET=" + (New-LocalSecret))
docker compose up --build
```

Compose starts PostgreSQL and Redis, applies migrations, and then starts the API and worker. Check [readiness locally](http://localhost:8080/ready). The [development API browser](http://localhost:8080/docs/) loads Swagger UI from a CDN and serves the [OpenAPI specification](docs/openapi.yaml) from this repository. Use development-only accounts there.

For native Go, install the version in `go.mod`, set `DATABASE_URL`, `REDIS_URL`, and `JWT_SECRET` as process environment variables, and run the commands below. Start the API and worker in separate terminals. The Go processes read their own environment, while Compose reads `.env`.

```sh
go run ./cmd/api migrate up
go run ./cmd/api
go run ./cmd/worker
```

Use `docker compose logs -f api worker` for logs, `docker compose run --rm migrate` to apply pending migrations, and `docker compose down` to stop. To reset expendable local data, run `docker compose down --volumes`, which deletes both persisted data volumes.

## API

| Method | Path | Purpose |
| --- | --- | --- |
| GET | `/`, `/health`, `/ready`, `/metrics` | Identity, liveness, dependency readiness, metrics |
| POST | `/api/v1/auth/register`, `/api/v1/auth/login` | Register and start a session |
| POST | `/api/v1/auth/refresh`, `/api/v1/auth/logout` | Rotate or revoke a refresh family |
| GET | `/api/v1/users/me` | Current profile |
| GET, POST | `/api/v1/tasks` | List or create tasks |
| GET, PUT, PATCH, DELETE | `/api/v1/tasks/{id}` | Read, replace, edit, or delete an owned task |
| POST | `/api/v1/tasks/{id}/reminders` | Schedule a reminder |
| GET | `/api/v1/jobs/{id}` | Read an owned reminder's status |

Send `Content-Type: application/json` with request bodies and `Authorization: Bearer <access_token>` for protected endpoints. Use `Idempotency-Key` on task creation. PUT requires all editable fields. PATCH changes supplied fields, so `{"completed":true}` marks a task complete. List queries support `completed`, `search`, `sort`, `limit`, and `offset`. An owned resource and a missing resource resolve through the same owner-scoped SQL query. A request from a different owner receives 404.

```sh
base=http://localhost:8080/api/v1
credentials='{"email":"learner@example.test","password":"a-long-local-test-password"}'
curl --fail-with-body -H 'Content-Type: application/json' -d "$credentials" "$base/auth/register"
login=$(curl --fail-with-body -H 'Content-Type: application/json' -d "$credentials" "$base/auth/login")
token=$(printf '%s' "$login" | jq -r .access_token)
curl --fail-with-body -H "Authorization: Bearer $token" -H 'Content-Type: application/json' \
  -H 'Idempotency-Key: lesson-1' -d '{"title":"Learn Go"}' "$base/tasks"
```

```powershell
$base = 'http://localhost:8080/api/v1'
$credentials = @{ email = 'learner@example.test'; password = 'a-long-local-test-password' } | ConvertTo-Json
Invoke-RestMethod -Method Post -Uri "$base/auth/register" -ContentType 'application/json' -Body $credentials
$session = Invoke-RestMethod -Method Post -Uri "$base/auth/login" -ContentType 'application/json' -Body $credentials
$headers = @{ Authorization = "Bearer $($session.access_token)"; 'Idempotency-Key' = 'lesson-1' }
$task = Invoke-RestMethod -Method Post -Uri "$base/tasks" -Headers $headers -ContentType 'application/json' -Body '{"title":"Learn Go"}'
Invoke-RestMethod -Method Patch -Uri "$base/tasks/$($task.id)" -Headers $headers -ContentType 'application/json' -Body '{"completed":true}'
$reminder = @{ run_at = [DateTimeOffset]::UtcNow.AddMinutes(1).ToString('o') } | ConvertTo-Json
Invoke-RestMethod -Method Post -Uri "$base/tasks/$($task.id)/reminders" -Headers $headers -ContentType 'application/json' -Body $reminder
```

## Architecture and operations

`cmd/api` wires middleware, routes, handlers, services, and repositories. `cmd/worker` consumes Redis Streams. SQL migrations define users, tasks, refresh families, idempotency records, jobs, and their outbox. PostgreSQL owns durable state. The Redis task cache uses owner-scoped keys, expiration, singleflight, and invalidation. A reminder commits its job and outbox row together. Workers acknowledge delivery after the database transaction commits.

Start with the [study guide](docs/STUDY_GUIDE.md), then follow [request lifecycle traces](docs/REQUEST_LIFECYCLE.md). See [testing](docs/TESTING.md) for PostgreSQL, Redis, race, and load checks and [deployment](docs/DEPLOYMENT.md) for the Render reference and manual release steps. GitHub Actions verifies tests, formatting, dependencies, and container startup.

Delivery ends with a SQL job state transition and a structured log. There is no external notification provider. Access tokens remain valid until expiration following logout. Redis rate-limit failure returns 503, and cache invalidation failure can leave a stale entry until its TTL. See [design decisions](docs/DESIGN_DECISIONS.md) for operational trade-offs.
