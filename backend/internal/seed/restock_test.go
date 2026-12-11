package seed

import (
	"bytes"
	"encoding/base64"
	"testing"

	"lootline/internal/platform/dbtest"
	"lootline/internal/platform/keycrypt"
	"lootline/migrations"
)

func TestRestockOnlyTopsUpOffersThatRanLow(t *testing.T) {
	pool := dbtest.Pool(t, migrations.For("api"))
	dbtest.Exec(t, pool, `TRUNCATE users, orders, product_keys, offers, sellers, products RESTART IDENTITY CASCADE`)
	dbtest.Exec(t, pool, `INSERT INTO products (id, slug, name) VALUES (1, 'game', 'Game')`)
	dbtest.Exec(t, pool, `INSERT INTO sellers (id, name, rating) VALUES (1, 'KeyHarbor', 4.8)`)
	dbtest.Exec(t, pool, `INSERT INTO offers (id, product_id, seller_id, platform, region, price_cents)
		VALUES
		(1, 1, 1, 'steam', 'global', 1000), (2, 1, 1, 'xbox', 'global', 1000), (3, 1, 1, 'nintendo', 'global', 1000)`)
	// Offer 1: one sold, one left. Offer 2: plenty left. Offer 3: always sold out.
	dbtest.Exec(t, pool, `INSERT INTO product_keys (offer_id, code_ciphertext, status, sold_at)
		VALUES (1, '\x00', 'sold', now()), (1, '\x00', 'available', NULL)`)
	dbtest.Exec(t, pool, `INSERT INTO product_keys (offer_id, code_ciphertext) SELECT 2, '\x00' FROM generate_series(1, 8)`)

	box, err := keycrypt.New(base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{7}, 32)))
	if err != nil {
		t.Fatal(err)
	}
	for run, want := range []int{4, 0} { // running it again adds nothing
		if added, err := Restock(t.Context(), pool, box, 5); err != nil || added != want {
			t.Fatalf("run %d: added %d (%v), want %d", run, added, err, want)
		}
	}
	var n int
	pool.QueryRow(t.Context(), `SELECT count(*) FROM product_keys WHERE offer_id = 3`).Scan(&n)
	if n != 0 {
		t.Fatal("a sold-out offer was restocked")
	}
}
