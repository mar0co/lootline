// Package igdb fetches real game data (names, covers, artwork, genres,
// platforms) from the IGDB API. It is only used by cmd/igdb-import, which
// writes a snapshot file; the running services never call IGDB.
package igdb

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"lootline/internal/seed"
)

type Client struct {
	clientID, clientSecret string
	token                  string
	http                   *http.Client
	TokenURL               string
	APIURL                 string
}

func New(clientID, clientSecret string) *Client {
	return &Client{
		clientID: clientID, clientSecret: clientSecret,
		http:     &http.Client{Timeout: 20 * time.Second},
		TokenURL: "https://id.twitch.tv/oauth2/token",
		APIURL:   "https://api.igdb.com/v4",
	}
}

// authenticate gets an app access token with the "client credentials" OAuth
// flow: our app proves who it is with id + secret; no user login involved.
func (c *Client) authenticate(ctx context.Context) error {
	form := url.Values{
		"client_id":     {c.clientID},
		"client_secret": {c.clientSecret},
		"grant_type":    {"client_credentials"},
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.TokenURL, strings.NewReader(form.Encode()))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("twitch token: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("twitch token: status %d (check IGDB_CLIENT_ID / IGDB_CLIENT_SECRET)", resp.StatusCode)
	}
	var body struct {
		AccessToken string `json:"access_token"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil || body.AccessToken == "" {
		return fmt.Errorf("twitch token: unexpected response")
	}
	c.token = body.AccessToken
	return nil
}

// query sends one Apicalypse query (IGDB's query language) to an endpoint.
func (c *Client) query(ctx context.Context, endpoint, q string, dst any) error {
	if c.token == "" {
		if err := c.authenticate(ctx); err != nil {
			return err
		}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.APIURL+"/"+endpoint, strings.NewReader(q))
	if err != nil {
		return err
	}
	req.Header.Set("Client-ID", c.clientID)
	req.Header.Set("Authorization", "Bearer "+c.token)
	req.Header.Set("Accept", "application/json")
	resp, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("igdb %s: %w", endpoint, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		msg, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return fmt.Errorf("igdb %s: status %d: %s", endpoint, resp.StatusCode, msg)
	}
	return json.NewDecoder(resp.Body).Decode(dst)
}

type image struct {
	ImageID string `json:"image_id"`
}

type game struct {
	ID          int64   `json:"id"`
	Name        string  `json:"name"`
	Slug        string  `json:"slug"`
	Summary     string  `json:"summary"`
	Cover       *image  `json:"cover"`
	Artworks    []image `json:"artworks"`
	Screenshots []image `json:"screenshots"`
	Genres      []struct {
		Name string `json:"name"`
	} `json:"genres"`
	FirstReleaseDate int64   `json:"first_release_date"`
	Platforms        []int64 `json:"platforms"`
	TotalRating      float64 `json:"total_rating"`
	TotalRatingCount int     `json:"total_rating_count"`
}

// IGDB platform ids -> the platform families we sell keys for.
var platformFamilies = map[int64]string{
	6:   "pc",          // PC (Windows)
	48:  "playstation", // PS4
	167: "playstation", // PS5
	49:  "xbox",        // Xbox One
	169: "xbox",        // Xbox Series X|S
	130: "nintendo",    // Switch
	508: "nintendo",    // Switch 2
}

const fields = `fields name,slug,summary,cover.image_id,artworks.image_id,screenshots.image_id,` +
	`genres.name,first_release_date,platforms,total_rating,total_rating_count;`

const baseFilter = `cover != null & parent_game = null & version_parent = null & ` +
	`platforms = (6,48,167,49,169,130,508)`

// FetchCatalog returns the most-rated games of all time plus popular recent
// releases (so "New releases" on the homepage has something new in it).
func (c *Client) FetchCatalog(ctx context.Context, popular, recent int, now time.Time) ([]seed.Game, error) {
	queries := []string{
		fmt.Sprintf("%s where %s & total_rating_count > 150; sort total_rating_count desc; limit %d;",
			fields, baseFilter, popular),
		fmt.Sprintf("%s where %s & first_release_date > %d & first_release_date < %d & total_rating_count > 5; sort total_rating_count desc; limit %d;",
			fields, baseFilter, now.AddDate(-2, 0, 0).Unix(), now.Unix(), recent),
	}

	var out []seed.Game
	seen := map[string]bool{}
	for _, q := range queries {
		var raw []game
		if err := c.query(ctx, "games", q, &raw); err != nil {
			return nil, err
		}
		for _, g := range raw {
			sg, ok := toSnapshot(g)
			if ok && !seen[sg.Slug] {
				seen[sg.Slug] = true
				out = append(out, sg)
			}
		}
	}
	return out, nil
}

func toSnapshot(g game) (seed.Game, bool) {
	if g.Cover == nil || g.Cover.ImageID == "" || g.Slug == "" {
		return seed.Game{}, false
	}
	sg := seed.Game{
		IGDBID: g.ID, Name: g.Name, Slug: g.Slug, Summary: strings.TrimSpace(g.Summary),
		CoverImageID: g.Cover.ImageID,
		Rating:       float64(int(g.TotalRating*100)) / 100, RatingCount: g.TotalRatingCount,
	}
	for _, a := range g.Artworks {
		sg.ArtworkImageIDs = append(sg.ArtworkImageIDs, a.ImageID)
	}
	for i, s := range g.Screenshots {
		if i == 4 {
			break
		}
		sg.ScreenshotImageIDs = append(sg.ScreenshotImageIDs, s.ImageID)
	}
	for _, gen := range g.Genres {
		sg.Genres = append(sg.Genres, gen.Name)
	}
	if g.FirstReleaseDate > 0 {
		sg.ReleaseDate = time.Unix(g.FirstReleaseDate, 0).UTC().Format(time.DateOnly)
	}
	added := map[string]bool{}
	for _, p := range g.Platforms {
		if f, ok := platformFamilies[p]; ok && !added[f] {
			added[f] = true
			sg.Platforms = append(sg.Platforms, f)
		}
	}
	if len(sg.Platforms) == 0 {
		return seed.Game{}, false
	}
	return sg, true
}
