// Package migrations embeds the SQL migrations shipped with this build.
package migrations

import "embed"

// The wildcard matches embed.go even before the first SQL file is added.
// Only numbered SQL files participate in versioning.
//
//go:embed *
var Files embed.FS
