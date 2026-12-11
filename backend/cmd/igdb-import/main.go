// Command igdb-import downloads real game data from IGDB into
// seeddata/games.json. Run it once (from backend/) and commit the file:
//
//	go run ./cmd/igdb-import
//
// Needs IGDB_CLIENT_ID and IGDB_CLIENT_SECRET in the repo's .env.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"time"

	"lootline/internal/igdb"
	"lootline/internal/platform/config"
)

func main() {
	out := flag.String("out", "seeddata/games.json", "where to write the snapshot")
	popular := flag.Int("popular", 180, "how many all-time popular games")
	recent := flag.Int("recent", 60, "how many popular games from the last two years")
	flag.Parse()

	config.LoadDotEnv(".env", "../.env")
	id, secret := config.String("IGDB_CLIENT_ID", ""), config.String("IGDB_CLIENT_SECRET", "")
	if id == "" || secret == "" {
		fail(fmt.Errorf("set IGDB_CLIENT_ID and IGDB_CLIENT_SECRET in .env"))
	}

	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	games, err := igdb.New(id, secret).FetchCatalog(ctx, *popular, *recent, time.Now())
	if err != nil {
		fail(err)
	}

	data, err := json.MarshalIndent(games, "", "  ")
	if err != nil {
		fail(err)
	}
	if err := os.WriteFile(*out, append(data, '\n'), 0o644); err != nil {
		fail(err)
	}
	fmt.Printf("wrote %d games to %s\n", len(games), *out)
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "igdb-import:", err)
	os.Exit(1)
}
