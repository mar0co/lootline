package content

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"lootline/internal/platform/dbtest"
	"lootline/migrations"
)

var now = time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)

func get(t *testing.T, h *handler, path string, dst any) {
	t.Helper()
	rec := httptest.NewRecorder()
	h.routes().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
	if rec.Code != 200 {
		t.Fatalf("%s: %d %s", path, rec.Code, rec.Body)
	}
	if err := json.Unmarshal(rec.Body.Bytes(), dst); err != nil {
		t.Fatal(err)
	}
}

func TestHomepageLayoutIsOrderedAndSkipsDisabledBlocks(t *testing.T) {
	pool := dbtest.Pool(t, migrations.For("content"))
	dbtest.Exec(t, pool, "TRUNCATE homepage_blocks RESTART IDENTITY")
	dbtest.Exec(t, pool, `INSERT INTO homepage_blocks (position, block_type, title, config, enabled) VALUES
		(3, 'product_rail', 'Top rated', '{"sort":"rating_desc"}', true),
		(1, 'banner_carousel', '', '{}', true),
		(2, 'deals', 'Hidden', '{}', false)`)

	var body struct{ Blocks []Block }
	get(t, newHandler(pool, func() time.Time { return now }), "/homepage", &body)

	if len(body.Blocks) != 2 || body.Blocks[0].Type != "banner_carousel" || body.Blocks[1].Type != "product_rail" {
		t.Fatalf("blocks = %+v", body.Blocks)
	}
	var cfg map[string]string
	if err := json.Unmarshal(body.Blocks[1].Config, &cfg); err != nil || cfg["sort"] != "rating_desc" {
		t.Fatalf("config not passed through as JSON: %s", body.Blocks[1].Config)
	}
}

func TestActiveBannersRespectSchedule(t *testing.T) {
	pool := dbtest.Pool(t, migrations.For("content"))
	dbtest.Exec(t, pool, "TRUNCATE banners RESTART IDENTITY")
	insert := `INSERT INTO banners (title, image_url, link_url, position, starts_at, ends_at, active) VALUES ($1, 'x', '/', $2, $3, $4, $5)`
	dbtest.Exec(t, pool, insert, "always", 2, nil, nil, true)
	dbtest.Exec(t, pool, insert, "running", 1, now.Add(-time.Hour), now.Add(time.Hour), true)
	dbtest.Exec(t, pool, insert, "ended", 0, now.Add(-2*time.Hour), now.Add(-time.Hour), true)
	dbtest.Exec(t, pool, insert, "scheduled", 0, now.Add(time.Hour), nil, true)
	dbtest.Exec(t, pool, insert, "switched off", 0, nil, nil, false)

	var body struct{ Banners []Banner }
	get(t, newHandler(pool, func() time.Time { return now }), "/banners/active", &body)

	if len(body.Banners) != 2 || body.Banners[0].Title != "running" || body.Banners[1].Title != "always" {
		t.Fatalf("banners = %+v", body.Banners)
	}
}
