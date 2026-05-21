package migrations

import "embed"

// FS contains SQL migration files used by the application at startup.
//
//go:embed sql/*.sql
var FS embed.FS
