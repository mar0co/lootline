// Package content is the internal service that owns homepage content:
// banners and the homepage layout (which blocks appear, in which order).
// It is not reachable from the internet; only the main API calls it.
package content

import (
	"encoding/json"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"lootline/internal/platform/app"
	"lootline/internal/platform/httpx"
)

type Block struct {
	ID       int64           `json:"id"`
	Position int             `json:"position"`
	Type     string          `json:"type"`
	Title    string          `json:"title"`
	Config   json.RawMessage `json:"config"`
}

type Banner struct {
	ID       int64  `json:"id"`
	Title    string `json:"title"`
	Subtitle string `json:"subtitle"`
	ImageURL string `json:"image_url"`
	LinkURL  string `json:"link_url"`
	CTALabel string `json:"cta_label"`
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
	mux.HandleFunc("GET /health", httpx.HealthHandler("content", h.db.Ping))
	mux.HandleFunc("GET /homepage", h.homepage)
	mux.HandleFunc("GET /banners/active", h.activeBanners)
	return mux
}

// homepage returns the layout: enabled blocks in display order. Reordering
// or disabling a block is a row change here; no frontend deploy needed.
func (h *handler) homepage(w http.ResponseWriter, r *http.Request) {
	rows, err := h.db.Query(r.Context(), `
		SELECT id, position, block_type, title, config
		FROM homepage_blocks
		WHERE enabled
		ORDER BY position, id`)
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "internal", "could not load layout")
		return
	}
	blocks, err := pgx.CollectRows(rows, pgx.RowToStructByPos[Block])
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "internal", "could not load layout")
		return
	}
	if blocks == nil {
		blocks = []Block{}
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"blocks": blocks})
}

// activeBanners returns banners that are switched on and inside their
// optional start/end window (so a campaign banner can be scheduled ahead).
func (h *handler) activeBanners(w http.ResponseWriter, r *http.Request) {
	rows, err := h.db.Query(r.Context(), `
		SELECT id, title, subtitle, image_url, link_url, cta_label
		FROM banners
		WHERE active
		  AND (starts_at IS NULL OR starts_at <= $1)
		  AND (ends_at IS NULL OR ends_at > $1)
		ORDER BY position, id`, h.now())
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "internal", "could not load banners")
		return
	}
	banners, err := pgx.CollectRows(rows, pgx.RowToStructByPos[Banner])
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "internal", "could not load banners")
		return
	}
	if banners == nil {
		banners = []Banner{}
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"banners": banners})
}
