# Deployment

Use two services from one image, a private PostgreSQL database, and a private Redis-compatible service with Streams and XAUTOCLAIM. The public API should sit behind HTTPS termination. Give both processes private access to the data stores. Size PostgreSQL connections across all replicas using `DB_POOL_MAX`. Use durable Redis persistence with an appropriate memory limit. The PostgreSQL outbox also allows recovery when Redis loses an entry.

## Render reference

`render.yaml` defines a Docker web service, a Docker background worker, managed PostgreSQL, and Key Value. The web service uses Render's `PORT` automatically and checks `/ready`. It runs `api migrate up` before deploying. The worker starts as a separate service. The Blueprint requests paid plans. Review current prices, disk, regions, and pre-deploy feature availability before creating resources. [Render Blueprint reference](https://render.com/docs/blueprint-spec)

1. Push a commit and wait for GitHub Actions to pass. Connect the repository and select `render.yaml` in Render.
2. Review and confirm the selected paid services. Put the API, worker, database, and Key Value instance in the same region and use internal connection strings.
3. Let the Blueprint generate the JWT secret. When setting it manually, generate a random value of at least 32 bytes and store it as a secret. Set `APP_ENV=production`. Use separate credentials per environment. Optionally configure `METRICS_TOKEN` for restricted API scraping and `CORS_ORIGINS` for actual browser origins.
4. Inspect the web pre-deploy migration logs, then verify `GET /health` and `GET /ready` over HTTPS. Create a test user and task, schedule a reminder, and verify the returned job status and worker log.
5. For horizontal rate limits by client IP behind Render or another proxy, configure only the actual trusted proxy CIDRs and verify the forwarded chain from a test client. An empty list ignores forwarded addresses and uses the peer.

If a migration fails, inspect the migration output and the database migration state. A dirty migration requires operator review and a repair plan before forcing a version. If readiness fails, check the internal URLs, service region, firewall settings, database TLS policy, and schema state. Review worker outbox logs if reminders remain queued.

For another platform, build the supplied Dockerfile from a CI-approved commit, publish the image to an authenticated registry, run its migration subcommand once with `DATABASE_URL`, then deploy the image twice with the API default command and `/usr/local/bin/worker`. Keep secrets in platform configuration or GitHub Secrets for a registry workflow.

Roll back application images by redeploying the prior image digest. Prefer additive schema changes while old and new binaries overlap. Take PostgreSQL backups before destructive migrations. `api migrate down-one` is for a reviewed rollback or an expendable database. The initial down migration deletes all application tables. For the API and worker, allow enough platform shutdown time for in-flight work and SQL rollback.
