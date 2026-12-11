// Package api is the main, public-facing service. The browser only ever talks
// to this service (through Caddy at /api/*); content and deals are internal.
package api

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"lootline/internal/platform/app"
	"lootline/internal/platform/config"
	"lootline/internal/platform/httpx"
	"lootline/internal/platform/keycrypt"
)

type Server struct {
	db      *pgxpool.Pool
	log     *slog.Logger
	pingDB  func(context.Context) error
	content *Upstream
	deals   *Upstream

	keys            *keycrypt.Box   // decrypts game keys for their buyers
	payments        PaymentProvider // simulated in this project
	reservationTTL  time.Duration   // how long checkout holds keys for an unpaid order
	loginLimit      *limiter        // login attempts per account, from one IP
	loginEmailLimit *limiter        // login attempts per account, from anywhere
	loginIPLimit    *limiter        // login attempts per IP
	registerLimit   *limiter        // sign-ups per IP
	orderLimit      *limiter        // new orders per account
	payLimit        *limiter        // payment attempts per account

	checkout userLocks     // one order or payment at a time per account
	paySlots chan struct{} // how many payments may run at once
}

// Routes builds the main API's HTTP handler.
func Routes(d app.Deps) http.Handler {
	timeout := config.Duration("UPSTREAM_TIMEOUT", 300*time.Millisecond)
	box, err := keycrypt.New(config.String("KEY_ENCRYPTION_KEY", ""))
	if err != nil {
		d.Log.Error("cannot start without a valid KEY_ENCRYPTION_KEY", "err", err)
		os.Exit(1)
	}
	s := &Server{
		db:      d.DB,
		log:     d.Log,
		pingDB:  d.DB.Ping,
		content: NewUpstream("content", config.String("CONTENT_URL", "http://localhost:8081"), timeout),
		deals:   NewUpstream("deals", config.String("DEALS_URL", "http://localhost:8082"), timeout),
		keys:    box,
		// Long enough to feel like a real payment step in the demo.
		payments:       simulatedProvider{delay: 600 * time.Millisecond},
		reservationTTL: config.Duration("RESERVATION_TTL", 15*time.Minute),
	}
	s.initLimits()
	return s.routes()
}

func (s *Server) initLimits() {
	s.loginLimit = newLimiter(10, 15*time.Minute)
	s.loginEmailLimit = newLimiter(100, 15*time.Minute)
	s.orderLimit = newLimiter(30, 15*time.Minute)
	s.payLimit = newLimiter(30, 15*time.Minute)
	s.paySlots = make(chan struct{}, 3) // well below the pool size (10)
	s.loginIPLimit = newLimiter(50, 15*time.Minute)
	s.registerLimit = newLimiter(10, time.Hour)
}

func (s *Server) routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/health", s.health)
	mux.HandleFunc("GET /api/products", s.handleListProducts)
	mux.HandleFunc("GET /api/products/{slug}", s.handleGetProduct)
	mux.HandleFunc("GET /api/homepage", s.handleHomepage)

	mux.HandleFunc("POST /api/auth/register", s.handleRegister)
	mux.HandleFunc("POST /api/auth/login", s.handleLogin)
	mux.HandleFunc("POST /api/auth/logout", s.handleLogout)
	mux.HandleFunc("GET /api/auth/me", s.authed(s.handleMe))

	mux.HandleFunc("POST /api/cart/quote", s.handleQuote) // guests can see prices too
	mux.HandleFunc("POST /api/orders", s.authed(s.handleCreateOrder))
	mux.HandleFunc("GET /api/orders", s.authed(s.handleListOrders))
	mux.HandleFunc("GET /api/orders/{id}", s.authed(s.handleGetOrder))
	mux.HandleFunc("POST /api/orders/{id}/pay", s.authed(s.handlePay))

	mux.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) {
		httpx.WriteError(w, http.StatusNotFound, "not_found", "no such endpoint")
	})
	return withTimeout(requestTimeout, sameOrigin(noStore(mux)))
}

// noStore keeps personal API responses (orders, keys, the logged-in user) out
// of browser and proxy caches. Public endpoints set their own Cache-Control.
func noStore(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		next.ServeHTTP(w, r)
	})
}

// health checks the database and both internal services in parallel.
// The API counts as healthy as long as its own database works: if content or
// deals are down the site still works, just "degraded" (fewer homepage blocks,
// no discounts), which is exactly the behaviour we want to show off.
func (s *Server) health(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), time.Second)
	defer cancel()

	checks := map[string]func(context.Context) error{
		"database": s.pingDB,
		"content":  func(ctx context.Context) error { return s.content.GetJSON(ctx, "/health", nil) },
		"deals":    func(ctx context.Context) error { return s.deals.GetJSON(ctx, "/health", nil) },
	}

	var (
		mu      sync.Mutex
		wg      sync.WaitGroup
		results = make(map[string]string, len(checks))
	)
	for name, check := range checks {
		wg.Add(1)
		go func() {
			defer wg.Done()
			status := "ok"
			if err := check(ctx); err != nil {
				status = "down"
				s.log.Warn("health check failed", "dependency", name, "err", err)
			}
			mu.Lock()
			results[name] = status
			mu.Unlock()
		}()
	}
	wg.Wait()

	overall, code := "ok", http.StatusOK
	switch {
	case results["database"] != "ok":
		overall, code = "down", http.StatusServiceUnavailable
	case results["content"] != "ok" || results["deals"] != "ok":
		overall = "degraded"
	}
	httpx.WriteJSON(w, code, map[string]any{"status": overall, "checks": results})
}
