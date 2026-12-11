package deals

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"lootline/internal/platform/dbtest"
	"lootline/migrations"
)

func TestActiveDealsIgnoresExpiredAndFutureDeals(t *testing.T) {
	pool := dbtest.Pool(t, migrations.For("deals"))
	dbtest.Exec(t, pool, "TRUNCATE deals RESTART IDENTITY")

	now := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)
	insert := `INSERT INTO deals (offer_id, discount_percent, label, starts_at, ends_at) VALUES ($1, $2, '', $3, $4)`
	dbtest.Exec(t, pool, insert, 1, 20, now.Add(-time.Hour), now.Add(time.Hour))     // active
	dbtest.Exec(t, pool, insert, 2, 30, now.Add(-48*time.Hour), now.Add(-time.Hour)) // expired
	dbtest.Exec(t, pool, insert, 3, 40, now.Add(time.Hour), now.Add(2*time.Hour))    // not started
	dbtest.Exec(t, pool, insert, 4, 50, now.Add(-time.Hour), now)                    // ends exactly now: over

	rec := httptest.NewRecorder()
	newHandler(pool, func() time.Time { return now }).routes().
		ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/deals/active", nil))

	var body struct{ Deals []Deal }
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil || rec.Code != 200 {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	if len(body.Deals) != 1 || body.Deals[0].OfferID != 1 || body.Deals[0].DiscountPercent != 20 {
		t.Fatalf("want only the active deal for offer 1, got %+v", body.Deals)
	}
}
