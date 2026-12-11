// Command deals is the internal time-limited discounts service.
package main

import (
	"lootline/internal/deals"
	"lootline/internal/platform/app"
	"lootline/migrations"
)

func main() {
	app.Run(app.Options{
		Name:          "deals",
		AddrEnv:       "DEALS_ADDR",
		DefaultAddr:   ":8082",
		DBName:        "lootline_deals",
		DBPasswordEnv: "DEALS_DB_PASSWORD",
		Migrations:    migrations.For("deals"),
		Routes:        deals.Routes,
		Background:    deals.RenewLoop,
	})
}
