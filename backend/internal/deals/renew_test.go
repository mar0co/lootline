package deals

import (
	"testing"
	"time"

	"lootline/internal/platform/dbtest"
	"lootline/migrations"
)

func TestRenewBringsBackEndedDealsAfterAPause(t *testing.T) {
	pool := dbtest.Pool(t, migrations.For("deals"))
	dbtest.Exec(t, pool, "TRUNCATE deals RESTART IDENTITY")

	now := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)
	insert := `INSERT INTO deals (offer_id, discount_percent, label, starts_at, ends_at) VALUES ($1, 25, 'Flash deal', $2, $3)`
	dbtest.Exec(t, pool, insert, 1, now.Add(-5*time.Hour), now.Add(-2*time.Hour))    // ended 2h ago: comes back
	dbtest.Exec(t, pool, insert, 1, now.Add(-50*time.Hour), now.Add(-40*time.Hour))  // older deal, same offer: ignored
	dbtest.Exec(t, pool, insert, 2, now.Add(-5*time.Hour), now.Add(-10*time.Minute)) // just ended: full price for a while
	dbtest.Exec(t, pool, insert, 3, now.Add(-5*time.Hour), now.Add(time.Hour))       // still running
	dbtest.Exec(t, pool, insert, 3, now.Add(-99*time.Hour), now.Add(-90*time.Hour))  // ended, but offer 3 already has one

	if n, err := renew(t.Context(), pool, now); err != nil || n != 1 {
		t.Fatalf("want 1 deal renewed, got %d (%v)", n, err)
	}
	var offer int64
	var start, end time.Time
	if err := pool.QueryRow(t.Context(), `SELECT offer_id, starts_at, ends_at FROM deals ORDER BY id DESC LIMIT 1`).Scan(&offer, &start, &end); err != nil {
		t.Fatal(err)
	}
	if offer != 1 || !start.Equal(now) || end.Sub(start) != 3*time.Hour {
		t.Fatalf("want offer 1 renewed for 3h from now, got offer %d %v to %v", offer, start, end)
	}
	if n, err := renew(t.Context(), pool, now); err != nil || n != 0 {
		t.Fatalf("running it again must not stack deals: got %d (%v)", n, err)
	}
}
