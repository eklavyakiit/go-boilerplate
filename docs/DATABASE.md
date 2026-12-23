# PostgreSQL

`internal/database.Open` owns pool configuration and the startup ping. It configures UTC at the connection layer. SQL uses placeholders for request values, including search. Only the allowlisted sort expression is interpolated. Rows and pools are closed by their owners.

| Table | Role |
| --- | --- |
| users | Unique normalized email and bcrypt digest |
| tasks | Owner-scoped task state and creation index |
| refresh_sessions | Opaque token digests and family rotation state |
| jobs | Reminder schedule, attempts, and terminal state |
| job_outbox | Due publication records tied to jobs |
| idempotency_keys | Owner, operation, key, payload fingerprint, and response |

The migrations use foreign keys, constraints, and indexes. The jobs foreign key includes both owner and task ID. `pgx.BeginFunc` rolls back on error and commits on success. PostgreSQL's default read committed isolation combines with row locks, a unique key, and explicit conflict handling to serialize the critical writes. Apply migrations once per release with `api migrate up`; the migration driver coordinates competing runners. Keep forward migrations compatible with running application versions. The initial down migration drops the schema tables and their data.
