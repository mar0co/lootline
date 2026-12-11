// Package database opens Postgres connection pools and applies migrations.
package database

import (
	"context"
	"fmt"
	"net/url"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"lootline/internal/platform/config"
)

// URLFromEnv builds a connection URL for one service's own database.
//
// Every service has its own database AND its own Postgres user (see
// deploy/postgres/init-databases.sh), so a bug in one service cannot read or
// change another service's tables. DATABASE_URL, when set, overrides everything
// (handy for tests). url.UserPassword escapes special characters in passwords.
func URLFromEnv(dbName, passwordEnv string) string {
	if u := config.String("DATABASE_URL", ""); u != "" {
		return u
	}
	u := url.URL{
		Scheme:   "postgres",
		User:     url.UserPassword(dbName, config.String(passwordEnv, "")),
		Host:     fmt.Sprintf("%s:%s", config.String("DB_HOST", "localhost"), config.String("DB_PORT", "5432")),
		Path:     "/" + dbName,
		RawQuery: "sslmode=" + config.String("DB_SSLMODE", "disable"),
	}
	return u.String()
}

// Connect opens a connection pool and waits until Postgres answers.
// Containers start in parallel, so the database may need a few seconds;
// retrying here is simpler and more reliable than ordering startup perfectly.
func Connect(ctx context.Context, dsn string) (*pgxpool.Pool, error) {
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		return nil, fmt.Errorf("parse database url: %w", err)
	}
	cfg.MaxConns = int32(config.Int("DB_MAX_CONNS", 10))

	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("create pool: %w", err)
	}

	const attempts = 20
	for i := 1; ; i++ {
		pingCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
		err = pool.Ping(pingCtx)
		cancel()
		if err == nil {
			return pool, nil
		}
		if i == attempts {
			pool.Close()
			return nil, fmt.Errorf("database not reachable after %d attempts: %w", attempts, err)
		}
		select {
		case <-ctx.Done():
			pool.Close()
			return nil, ctx.Err()
		case <-time.After(time.Second):
		}
	}
}
