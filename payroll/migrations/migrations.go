// Package migrations holds payroll's database schema as goose migrations,
// applied at start-up by pg.Migrate.
package migrations

import "embed"

// FS holds the migration files.
//
//go:embed *.sql
var FS embed.FS
