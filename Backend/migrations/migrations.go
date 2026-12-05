// Package migrations embeds the SQL schema files so the API binary can apply
// them itself. Files are applied in file-name order, so name new ones with the
// next number, e.g. 0002_add_something.sql.
package migrations

import "embed"

// Migrations are forward-only: never edit a file that has been released, add a
// new one instead. Each file runs in its own transaction.
//
// Files holds every *.sql migration shipped with the API.
//
//go:embed *.sql
var Files embed.FS
