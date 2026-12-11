// Package deals is the internal service that owns time-limited discounts.
// It is not reachable from the internet; only the main API calls it.
package deals

import (
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"lootline/internal/platform/app"
	"lootline/internal/platform/httpx"
)

type Deal struct {
	ID              int64     `json:"id"`
	OfferID         int64     `json:"offer_id"`
	DiscountPercent int       `json:"discount_percent"`
	Label           string    `json:"label"`
	StartsAt        time.Time `json:"starts_at"`
	EndsAt          time.Time `json:"ends_at"`
}

type handler struct {
	db  *pgxpool.Pool
	now func() time.Time
}

func Routes(d app.Deps) http.Handler {
	return newHandler(d.DB, time.Now).routes()
}

func newHandler(db *pgxpool.Pool, now func() time.Time) *handler {
	return &handler{db: db, now: now}
}

func (h *handler) routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", httpx.HealthHandler("deals", h.db.Ping))
	mux.HandleFunc("GET /deals/active", h.active)
	return mux
}

// active returns every deal running right now, soonest-ending first.
// "Right now" is decided here, by the service that owns deals, so an expired
// deal can never be applied by anyone.
func (h *handler) active(w http.ResponseWriter, r *http.Request) {
	rows, err := h.db.Query(r.Context(), `
		SELECT id, offer_id, discount_percent, label, starts_at, ends_at
		FROM deals
		WHERE starts_at <= $1 AND ends_at > $1
		ORDER BY ends_at, id`, h.now())
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "internal", "could not load deals")
		return
	}
	deals, err := pgx.CollectRows(rows, pgx.RowToStructByPos[Deal])
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "internal", "could not load deals")
		return
	}
	if deals == nil {
		deals = []Deal{}
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"deals": deals})
}
