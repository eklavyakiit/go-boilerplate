# Concurrency and reliability

HTTP serves independent requests concurrently. Request deadlines propagate from middleware to SQL and Redis. Shared pools are safe for concurrent use. The task cache's singleflight group bounds repeated work per process. Cache generations make writes from in-flight loads conditional.

Task creation serializes each owner, operation, and idempotency key through PostgreSQL. Matching normalized payloads replay the original response. Different payloads return 409. The operation and saved response commit together. The same key remains a replay key for the original creation even after the task changes or is deleted. A deployment should choose a retention window and periodically prune expired sessions and old idempotency records.

Refresh rotation takes a transaction-scoped lock per family. The outbox publisher locks only one due row at a time and skips rows held by other publishers. Worker cancellation stops channel sends and reads. Database job locks and attempt checks make duplicate deliveries safe. No process-local mutex can protect work shared across replicas.
