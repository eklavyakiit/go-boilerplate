# Architecture

```mermaid
flowchart LR
    Client --> API["cmd/api"]
    API --> Mux["ServeMux and middleware"]
    Mux --> Handler["HTTP handlers"]
    Handler --> Service["Auth and task services"]
    Service --> Store["Repository"]
    Store --> PG[("PostgreSQL")]
    Service --> Cache[("Redis cache")]
    PG --> Publisher["Outbox publisher"]
    Publisher --> Stream[("Redis Stream")]
    Stream --> Worker["cmd/worker"]
    Worker --> PG
```

The API and worker share one module, schema, and repository package. Each binary constructs its own clients. Handlers translate HTTP to service calls, services enforce domain rules, and repositories execute owner-scoped SQL and transactions. Dependencies move toward persistence through consumer-defined interfaces. Startup validates configuration, pings dependencies, and cleans up clients on exit.

`internal/models` contains wire models and typed inputs. `internal/utils` contains JSON, error mapping, and logging. `internal/config` reads environment variables. `internal/routes` registers the versioned HTTP surface. PostgreSQL is authoritative. Redis holds cache, counters, and delivery transport. The API's readiness probe checks both stores because protected requests require Redis-backed throttling.
