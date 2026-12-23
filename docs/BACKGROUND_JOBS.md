# Background jobs

A reminder transaction creates both a `jobs` row and its `job_outbox` record. A publisher selects a due row with `FOR UPDATE SKIP LOCKED`, publishes the ID and attempt number to Redis Streams, and postpones republishing for two minutes. The outbox survives until the job reaches a terminal state, so a lost Redis entry can be republished from PostgreSQL.

The consumer creates a group, claims abandoned pending messages with XAUTOCLAIM, reads new messages, and feeds a bounded channel. A configurable pool processes messages. PostgreSQL locks the job row and checks the attempt number before applying a transition. Workers acknowledge and delete stream entries only after the SQL commit. A transient delivery error schedules exponential backoff. The fifth failed attempt leaves a dead-letter record in PostgreSQL with status `dead`.

Transport is at least once. The state transition tolerates duplicates and old attempts. The demo records success in SQL and logs the outcome after commit. The log itself can be missed if the process stops after commit. Before integrating an external provider, pass an idempotency key to that provider or persist a separate notification effect. No email or SMS is sent by the scaffold.

A signal cancels polls and in-flight operations. The worker waits for goroutines to exit. Canceled or interrupted operations can be recovered by another worker. Scrape worker metrics on a private interface by setting `WORKER_METRICS_ADDR`.
