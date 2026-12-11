package database

import (
	"context"
	"os"
	"testing"
	"testing/fstest"
	"time"
)

// These are integration tests: they need a real, disposable Postgres database.
// Locally: TEST_DATABASE_URL=postgres://...  (see README); in CI a Postgres
// service container provides it. Without it the tests are skipped, not failed.
func testDatabaseURL(t *testing.T) string {
	t.Helper()
	u := os.Getenv("TEST_DATABASE_URL")
	if u == "" {
		t.Skip("TEST_DATABASE_URL not set; skipping database integration test")
	}
	return u
}

func TestMigrateAppliesOnceAndRollsBackFailures(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	pool, err := Connect(ctx, testDatabaseURL(t))
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()

	cleanup := func() {
		pool.Exec(ctx, "DROP TABLE IF EXISTS migtest_items, migtest_broken")
		pool.Exec(ctx, "DELETE FROM schema_migrations WHERE version LIKE 'migtest_%'")
	}
	cleanup()
	t.Cleanup(cleanup)

	good := fstest.MapFS{
		"migtest_0001.sql": {Data: []byte("CREATE TABLE migtest_items (id int PRIMARY KEY); INSERT INTO migtest_items VALUES (1);")},
	}
	// Running twice must be a no-op the second time (the INSERT would otherwise fail on the primary key).
	for i := 0; i < 2; i++ {
		if err := Migrate(ctx, pool, good); err != nil {
			t.Fatalf("run %d: %v", i+1, err)
		}
	}

	broken := fstest.MapFS{
		"migtest_0001.sql": good["migtest_0001.sql"],
		"migtest_0002.sql": {Data: []byte("CREATE TABLE migtest_broken (id int); SELECT * FROM no_such_table;")},
	}
	if err := Migrate(ctx, pool, broken); err == nil {
		t.Fatal("expected the broken migration to fail")
	}

	var exists bool
	pool.QueryRow(ctx, "SELECT to_regclass('migtest_broken') IS NOT NULL").Scan(&exists)
	if exists {
		t.Error("a failed migration must not leave partial changes behind")
	}
	var recorded bool
	pool.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM schema_migrations WHERE version = 'migtest_0002.sql')").Scan(&recorded)
	if recorded {
		t.Error("a failed migration must not be recorded as applied")
	}
}
