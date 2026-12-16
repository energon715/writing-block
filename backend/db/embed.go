package dbfiles

import "embed"

// Migrations embeds all SQL goose migrations so the standalone migrate runner
// can initialize a fresh database without mounting source files in production.
//
//go:embed migrations/*.sql
var Migrations embed.FS
