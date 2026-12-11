// Package seeddata embeds the game snapshot produced by cmd/igdb-import,
// so the seed command needs no IGDB credentials and works offline.
package seeddata

import (
	_ "embed"
	"encoding/json"

	"lootline/internal/seed"
)

//go:embed games.json
var gamesJSON []byte

func Games() ([]seed.Game, error) {
	var games []seed.Game
	err := json.Unmarshal(gamesJSON, &games)
	return games, err
}
