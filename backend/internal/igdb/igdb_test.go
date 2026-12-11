package igdb

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// A fake Twitch + IGDB server: checks we authenticate correctly and send the
// right headers, without needing real credentials or network access.
func TestFetchCatalog(t *testing.T) {
	var queries []string
	mux := http.NewServeMux()
	mux.HandleFunc("POST /token", func(w http.ResponseWriter, r *http.Request) {
		r.ParseForm()
		if r.Form.Get("client_id") != "id" || r.Form.Get("client_secret") != "secret" || r.Form.Get("grant_type") != "client_credentials" {
			http.Error(w, "bad credentials", http.StatusUnauthorized)
			return
		}
		io.WriteString(w, `{"access_token":"tok","expires_in":5000000,"token_type":"bearer"}`)
	})
	mux.HandleFunc("POST /v4/games", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Client-ID") != "id" || r.Header.Get("Authorization") != "Bearer tok" {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		body, _ := io.ReadAll(r.Body)
		queries = append(queries, string(body))
		io.WriteString(w, `[
		  {"id":1942,"name":"The Witcher 3","slug":"the-witcher-3","summary":" Geralt. ","cover":{"image_id":"co1"},
		   "artworks":[{"image_id":"ar1"}],"genres":[{"name":"RPG"}],"first_release_date":1431993600,
		   "platforms":[6,48,167,130,999],"total_rating":92.456,"total_rating_count":3000},
		  {"id":2,"name":"No Cover","slug":"no-cover","platforms":[6]},
		  {"id":3,"name":"Retro Only","slug":"retro","cover":{"image_id":"co3"},"platforms":[999]}
		]`)
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	c := New("id", "secret")
	c.TokenURL, c.APIURL = srv.URL+"/token", srv.URL+"/v4"

	games, err := c.FetchCatalog(context.Background(), 10, 5, time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	if len(queries) != 2 || !strings.Contains(queries[0], "limit 10;") || !strings.Contains(queries[1], "limit 5;") {
		t.Fatalf("unexpected queries: %q", queries)
	}
	// Both queries returned the same games: duplicates and unusable games are dropped.
	if len(games) != 1 {
		t.Fatalf("got %d games, want 1: %+v", len(games), games)
	}
	g := games[0]
	if g.Summary != "Geralt." || g.ReleaseDate != "2015-05-19" || g.Rating != 92.45 {
		t.Errorf("bad conversion: %+v", g)
	}
	if strings.Join(g.Platforms, ",") != "pc,playstation,nintendo" {
		t.Errorf("platforms = %v (PS4+PS5 must collapse to one family, unknown ids dropped)", g.Platforms)
	}
}

func TestBadCredentials(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "no", http.StatusBadRequest)
	}))
	defer srv.Close()
	c := New("id", "wrong")
	c.TokenURL, c.APIURL = srv.URL, srv.URL
	if _, err := c.FetchCatalog(context.Background(), 1, 1, time.Now()); err == nil || !strings.Contains(err.Error(), "IGDB_CLIENT_ID") {
		t.Fatalf("want a helpful credentials error, got %v", err)
	}
}
