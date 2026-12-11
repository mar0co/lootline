// Package seed turns a snapshot of real games (from IGDB) into a believable
// marketplace: sellers, offers on several platforms and regions, prices,
// encrypted keys, homepage banners and time-limited deals.
//
// Generation is deterministic (fixed random seed), so every environment
// (your PC, CI, the homelab) gets the same catalog and the same offer IDs.
package seed

// Game is one entry of seeddata/games.json, written by cmd/igdb-import.
type Game struct {
	IGDBID             int64    `json:"igdb_id"`
	Name               string   `json:"name"`
	Slug               string   `json:"slug"`
	Summary            string   `json:"summary,omitempty"`
	CoverImageID       string   `json:"cover_image_id"`
	ArtworkImageIDs    []string `json:"artwork_image_ids,omitempty"`
	ScreenshotImageIDs []string `json:"screenshot_image_ids,omitempty"`
	Genres             []string `json:"genres,omitempty"`
	ReleaseDate        string   `json:"release_date,omitempty"` // YYYY-MM-DD
	Platforms          []string `json:"platforms"`              // pc, playstation, xbox, nintendo
	Rating             float64  `json:"rating,omitempty"`
	RatingCount        int      `json:"rating_count,omitempty"`
}

// ImageURL builds an IGDB image URL. Sizes: cover_big (264x374),
// 720p, 1080p, screenshot_big. IGDB serves the images; we only store ids.
func ImageURL(size, imageID string) string {
	if imageID == "" {
		return ""
	}
	return "https://images.igdb.com/igdb/image/upload/t_" + size + "/" + imageID + ".jpg"
}

// HeroImageID picks the best wide image for a game: artwork, else a screenshot.
func (g Game) HeroImageID() string {
	if len(g.ArtworkImageIDs) > 0 {
		return g.ArtworkImageIDs[0]
	}
	if len(g.ScreenshotImageIDs) > 0 {
		return g.ScreenshotImageIDs[0]
	}
	return ""
}
