# Design decisions

| Choice | Reason and trade-off |
| --- | --- |
| net/http and ServeMux | Method patterns, path values, context, and lifecycle are visible. A framework can reduce repetition in a much larger HTTP surface. |
| PostgreSQL and parameterized SQL | Constraints and transactions demonstrate actual concurrency semantics. Raw SQL makes lock behavior visible and requires handwritten row mapping. |
| Constructor injection and layers | Transport, policies, and persistence can change independently. Interfaces live at the boundaries that unit tests or feature coordination need. |
| Redis cache and rate limiter | Hot reads and distributed counters benefit from Redis. Both API limiters fail closed when Redis is unavailable. The cache has a fallback after admission. |
| Short-lived JWTs and rotating opaque refresh tokens | Stateless request verification keeps API replicas independent. Immediate user-wide access-token revocation would require state or shorter token lifetimes. |
| Separate worker and outbox | Background work scales independently, and reminders survive an unavailable broker. Outbox polling and at-least-once delivery add operational cost. |
| Idempotency and graceful shutdown | Clients can retry uncertain creates, and rolling stops preserve in-flight data consistency. Retention and drain deadlines require deployment policy. |

The basic fundamentals are request parsing, ownership, relational integrity, explicit timeouts, and repeatable tests. Caching, distributed limits, metrics, and queues become valuable as workload and deployment shape require them. The search query scans candidate rows and list pagination uses offset. Large data sets warrant measured index or cursor changes. Deploy behind TLS, restrict Redis to the private network, and configure trusted proxy CIDRs only for proxies that sanitize or append forwarding data. By default only the socket peer determines the rate key, so traffic behind an unconfigured proxy shares a limit.
