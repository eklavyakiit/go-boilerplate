# Request lifecycle

```mermaid
sequenceDiagram
    participant C as Client
    participant H as Handler
    participant S as Service
    participant P as PostgreSQL
    participant R as Redis
    C->>H: POST /api/v1/tasks/{id}/reminders
    H->>S: Tasks.Schedule(owner, id, run_at)
    S->>P: Commit job and outbox row
    H-->>C: 202 and job Location
    P->>R: Worker publishes due outbox event
    R->>P: Worker commits processing outcome
    P-->>R: Worker acknowledges message
```

1. **Registration.** `routes.New` selects `handlers.Auth.Register`. Both Redis limits run, then `utils.DecodeJSON` checks the request. `services.Auth.Register` normalizes email and uses bcrypt. `repository.Store.Register` inserts the user and maps a uniqueness conflict to 409.
2. **Login.** `handlers.Auth.Login` calls `services.Auth.Login`. The service uses `UserByEmail`, compares the stored or dummy bcrypt digest, signs an access token, and passes a refresh digest to `StartSession`.
3. **Task creation.** `middleware.Authenticate` puts a verified subject in context. `handlers.Tasks.CreateTask` passes it and the payload to `services.Tasks.Create`. `repository.Store.CreateTask` locks an idempotency row, creates the task, and stores the response in one transaction.
4. **Cache hit.** `handlers.Tasks.GetTask` reaches `services.Tasks.Get` and `cache.Tasks.Get`. The owner and task form the key. Valid cached JSON bypasses the SQL lookup.
5. **Cache miss.** The same method uses singleflight to call `repository.Store.Task` and caches the result only if the generation is current.
6. **Update.** `handlers.Tasks.Update` distinguishes PUT and PATCH. `services.Tasks.Update` validates fields and calls `Store.UpdateTask`. After SQL succeeds, `cache.Tasks.Invalidate` changes the generation and deletes the value.
7. **Reminder.** `handlers.Tasks.Schedule` invokes `services.Tasks.Schedule`. `Store.Schedule` writes the job and outbox together. `jobs.Worker.publish` publishes due work, `consume` reads it, and `process` calls `Store.ExecuteJob` before acknowledging.
8. **Failed authentication.** `middleware.Authenticate` rejects a missing or invalid bearer token before the handler. `utils.WriteError` sends a generic 401 with the request ID.
9. **Database failure.** `repository.dbError` maps expected SQL outcomes and wraps other failures with sanitized operation details. `utils.WriteError` logs those details and returns a generic error.
10. **Shutdown.** In `cmd/api/main.go`, `run` receives SIGTERM and calls `http.Server.Shutdown` with a separate timed context before closing connections. The worker stops its publisher and consumer and waits for the pool. Canceled transactions leave unacknowledged work recoverable.
