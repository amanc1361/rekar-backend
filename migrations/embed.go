package migrations

import "embed"

//go:embed sql/*.up.sql
var FS embed.FS
