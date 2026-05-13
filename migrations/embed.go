package migrations

import "embed"

// FS holds all SQL migration files, consumed by golang-migrate's iofs source.
//
//go:embed *.sql
var FS embed.FS
