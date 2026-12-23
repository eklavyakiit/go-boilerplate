package migrations

import "embed"

// Files supplies versioned migrations to the API binary's migrate subcommand.
//
//go:embed *.sql
var Files embed.FS
