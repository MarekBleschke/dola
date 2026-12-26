// Package migrations embeds the numbered SQL scripts that carry a database from
// one schema version to the next. See README.md for how to write one.
package migrations

import "embed"

// Scripts holds every NNNN-<slug>.sql file in this directory.
//
//go:embed *.sql
var Scripts embed.FS
