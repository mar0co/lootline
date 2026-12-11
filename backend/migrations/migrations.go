// Package migrations embeds each service's SQL migrations into its binary,
// so a deployed service carries its own schema and applies it on startup.
package migrations

import (
	"embed"
	"io/fs"
)

//go:embed api/*.sql content/*.sql deals/*.sql
var all embed.FS

// For returns the migrations folder of one service ("api", "content", "deals").
func For(service string) fs.FS {
	sub, err := fs.Sub(all, service)
	if err != nil {
		panic(err)
	}
	return sub
}
