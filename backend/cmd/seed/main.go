// Command seed fills all three databases with the demo marketplace.
//
//	go run ./cmd/seed            # refuses if data already exists
//	go run ./cmd/seed -reset     # wipe seeded tables and start over
//	go run ./cmd/seed -if-empty  # do nothing if already seeded (used by Docker)
//	go run ./cmd/seed -restock   # only add keys to offers that are running out
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"time"

	"lootline/internal/platform/config"
	"lootline/internal/platform/database"
	"lootline/internal/platform/keycrypt"
	"lootline/internal/seed"
	"lootline/migrations"
	"lootline/seeddata"

	"github.com/jackc/pgx/v5/pgxpool"
)

func main() {
	reset := flag.Bool("reset", false, "replace existing seeded data")
	ifEmpty := flag.Bool("if-empty", false, "exit quietly when the catalog already has products")
	restock := flag.Bool("restock", false, "add keys to offers that are running out, and change nothing else")
	flag.Parse()
	config.LoadDotEnv(".env", "../.env")

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	if err := run(ctx, *reset, *ifEmpty, *restock); err != nil {
		fmt.Fprintln(os.Stderr, "seed:", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, reset, ifEmpty, restock bool) error {
	games, err := seeddata.Games()
	if err != nil {
		return fmt.Errorf("read seeddata/games.json: %w", err)
	}
	if len(games) == 0 {
		return errors.New("seeddata/games.json is empty: run `go run ./cmd/igdb-import` first")
	}
	box, err := keycrypt.New(config.String("KEY_ENCRYPTION_KEY", ""))
	if err != nil {
		return err
	}

	apiDB, err := open(ctx, "lootline_api", "API_DB_PASSWORD", "api")
	if err != nil {
		return err
	}
	defer apiDB.Close()
	if restock {
		added, err := seed.Restock(ctx, apiDB, box, 5)
		if err == nil {
			fmt.Printf("added %d keys\n", added)
		}
		return err
	}
	contentDB, err := open(ctx, "lootline_content", "CONTENT_DB_PASSWORD", "content")
	if err != nil {
		return err
	}
	defer contentDB.Close()
	dealsDB, err := open(ctx, "lootline_deals", "DEALS_DB_PASSWORD", "deals")
	if err != nil {
		return err
	}
	defer dealsDB.Close()

	var existing int
	if err := apiDB.QueryRow(ctx, "SELECT count(*) FROM products").Scan(&existing); err != nil {
		return err
	}
	if existing > 0 && !reset {
		if ifEmpty {
			fmt.Printf("catalog already has %d products, nothing to do\n", existing)
			return nil
		}
		return fmt.Errorf("catalog already has %d products; use -reset to replace it", existing)
	}

	plan := seed.Generate(games, time.Now(), 42)
	keys, err := seed.WriteAPI(ctx, apiDB, games, plan, box)
	if err != nil {
		return fmt.Errorf("api database: %w", err)
	}
	if err := seed.WriteContent(ctx, contentDB, plan); err != nil {
		return fmt.Errorf("content database: %w", err)
	}
	if err := seed.WriteDeals(ctx, dealsDB, plan); err != nil {
		return fmt.Errorf("deals database: %w", err)
	}
	fmt.Printf("seeded %d products, %d sellers, %d offers, %d keys, %d banners, %d deals\n",
		len(games), len(plan.Sellers), len(plan.Offers), keys, len(plan.Banners), len(plan.Deals))
	return nil
}

// open connects as the service's own user and makes sure its schema exists,
// so seeding works even before the services have started once.
func open(ctx context.Context, dbName, passwordEnv, service string) (*pgxpool.Pool, error) {
	pool, err := database.Connect(ctx, database.URLFromEnv(dbName, passwordEnv))
	if err != nil {
		return nil, fmt.Errorf("%s: %w", dbName, err)
	}
	if err := database.Migrate(ctx, pool, migrations.For(service)); err != nil {
		pool.Close()
		return nil, fmt.Errorf("%s: %w", dbName, err)
	}
	return pool, nil
}
