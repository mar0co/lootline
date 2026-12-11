// Command content is the internal banners and homepage-layout service.
package main

import (
	"lootline/internal/content"
	"lootline/internal/platform/app"
	"lootline/migrations"
)

func main() {
	app.Run(app.Options{
		Name:          "content",
		AddrEnv:       "CONTENT_ADDR",
		DefaultAddr:   ":8081",
		DBName:        "lootline_content",
		DBPasswordEnv: "CONTENT_DB_PASSWORD",
		Migrations:    migrations.For("content"),
		Routes:        content.Routes,
	})
}
