// Command api is the main, public-facing Lootline service.
package main

import (
	"lootline/internal/api"
	"lootline/internal/platform/app"
	"lootline/migrations"
)

func main() {
	app.Run(app.Options{
		Name:          "api",
		AddrEnv:       "API_ADDR",
		DefaultAddr:   ":8080",
		DBName:        "lootline_api",
		DBPasswordEnv: "API_DB_PASSWORD",
		Migrations:    migrations.For("api"),
		Routes:        api.Routes,
	})
}
