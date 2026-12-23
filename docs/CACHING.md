# Redis caching

`cache.Tasks.Get` stores JSON for single-task reads under an owner-and-task key with a short TTL. Lists use SQL directly because filtering and paging multiply cache keys. A cache miss triggers a database lookup. Singleflight coalesces misses per process and generation. A detached, time-bounded load continues for other waiters after a caller cancels.

After a successful update or delete, a short Redis script changes the cache generation and deletes the old value atomically. A second script stores a fetched value only when its generation is current. Redis cache errors fall back to PostgreSQL. The separate Redis rate limiter may already have rejected the request during a full Redis outage. If an invalidation fails, the old value can remain through its TTL.

Caching is useful for repeated reads and adds memory, invalidation, and failure-mode costs. Scrape `task_cache_lookups_total` to measure whether it helps. Use a dedicated Redis instance or namespace per deployment so database identity keys never overlap.
