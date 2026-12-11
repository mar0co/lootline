// Package app is the shared startup sequence of all three services:
// load settings, connect to the service's own database, apply its
// migrations, then serve HTTP until asked to stop.
package app

import (
	"context"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"

	"github.com/jackc/pgx/v5/pgxpool"

	"lootline/internal/platform/config"
	"lootline/internal/platform/database"
	"lootline/internal/platform/httpx"
)

// Deps are the things a service's routes need.
type Deps struct {
	DB  *pgxpool.Pool
	Log *slog.Logger
}

// Options describe one service.
type Options struct {
	Name          string // "api", "content", "deals"
	AddrEnv       string // env var with the listen address, e.g. API_ADDR
	DefaultAddr   string // e.g. ":8080"
	DBName        string // database and user name, e.g. lootline_api
	DBPasswordEnv string // env var with that user's password
	Migrations    fs.FS
	Routes        func(Deps) http.Handler
	Background    func(context.Context, Deps) // optional: runs alongside the server until shutdown
}

// Run starts the service and exits the process with status 1 on a fatal error.
func Run(o Options) {
	// Local development: read the repo's .env (running from backend/ it is ../.env).
	config.LoadDotEnv(".env", "../.env")

	log := slog.New(slog.NewJSONHandler(os.Stdout, nil)).With("service", o.Name)
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	err := run(ctx, o, log)
	stop()
	if err != nil {
		log.Error("fatal", "err", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, o Options, log *slog.Logger) error {
	pool, err := database.Connect(ctx, database.URLFromEnv(o.DBName, o.DBPasswordEnv))
	if err != nil {
		return err
	}
	defer pool.Close()

	if err := database.Migrate(ctx, pool, o.Migrations); err != nil {
		return err
	}
	log.Info("migrations applied")

	deps := Deps{DB: pool, Log: log}
	if o.Background != nil {
		go o.Background(ctx, deps)
	}
	handler := httpx.Chain(o.Routes(deps), httpx.Recover(log), httpx.Logger(log))
	return httpx.Serve(ctx, config.String(o.AddrEnv, o.DefaultAddr), handler, log)
}
