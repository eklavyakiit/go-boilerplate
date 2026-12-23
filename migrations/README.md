# Migrations

Versioned up and down SQL is embedded in the API binary. Apply pending changes with `go run ./cmd/api migrate up`. The initial down migration removes all application tables and their data.
