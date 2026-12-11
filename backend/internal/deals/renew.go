package deals

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"lootline/internal/platform/app"
	"lootline/internal/platform/config"
)

// In a real shop someone plans new deals every day. This demo has nobody doing
// that, so without renewal the homepage would run out of deals a few days after
// seeding. Renewal only ever INSERTs a new deal: the old one really ends (its
// countdown hits zero and the price goes back up), then it returns later.

// renewAfter is how long an offer stays at full price before its deal returns.
const renewAfter = time.Hour

// renew starts a new deal, as long as the previous one, for every offer whose
// latest deal ended at least renewAfter ago. It returns how many it started.
func renew(ctx context.Context, db *pgxpool.Pool, now time.Time) (int64, error) {
	tag, err := db.Exec(ctx, `
		INSERT INTO deals (offer_id, discount_percent, label, starts_at, ends_at)
		SELECT offer_id, discount_percent, label, $1::timestamptz, $1::timestamptz + (ends_at - starts_at)
		FROM (SELECT DISTINCT ON (offer_id) * FROM deals ORDER BY offer_id, ends_at DESC) latest
		WHERE ends_at <= $2`, now, now.Add(-renewAfter))
	if err != nil {
		return 0, err
	}
	return tag.RowsAffected(), nil
}

// RenewLoop renews deals every few minutes until ctx ends. It does nothing
// unless DEALS_AUTO_RENEW=true.
func RenewLoop(ctx context.Context, d app.Deps) {
	if config.String("DEALS_AUTO_RENEW", "") != "true" {
		return
	}
	tick := time.NewTicker(5 * time.Minute)
	defer tick.Stop()
	for {
		if n, err := renew(ctx, d.DB, time.Now()); err != nil {
			d.Log.Warn("renew deals", "err", err)
		} else if n > 0 {
			d.Log.Info("deals renewed", "count", n)
		}
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}
