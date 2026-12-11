package seed

import (
	"context"
	"crypto/rand"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"lootline/internal/platform/keycrypt"
)

// Each Write* function replaces one service's seeded data inside a single
// transaction: either the whole new catalog appears, or nothing changes.
// COPY is Postgres' bulk-load protocol, far faster than one INSERT per key.

func WriteAPI(ctx context.Context, pool *pgxpool.Pool, games []Game, p Plan, box *keycrypt.Box) (keys int, err error) {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback(ctx)

	if _, err := tx.Exec(ctx, `TRUNCATE product_keys, offers, sellers, products RESTART IDENTITY CASCADE`); err != nil {
		return 0, err
	}

	productRows := make([][]any, len(games))
	for i, g := range games {
		var release any
		if t, err := time.Parse(time.DateOnly, g.ReleaseDate); err == nil {
			release = t
		}
		var rating any
		if g.Rating > 0 {
			rating = g.Rating
		}
		genres := g.Genres
		if genres == nil {
			genres = []string{}
		}
		productRows[i] = []any{
			int64(i + 1), g.Slug, g.Name, g.Summary,
			ImageURL("cover_big", g.CoverImageID), nullIfEmpty(ImageURL("1080p", g.HeroImageID())),
			g.IGDBID, genres, release, rating, g.RatingCount,
		}
	}
	if err := copyRows(ctx, tx, "products",
		[]string{"id", "slug", "name", "description", "cover_url", "hero_url", "igdb_id", "genres", "release_date", "rating", "rating_count"},
		productRows); err != nil {
		return 0, err
	}

	sellerRows := make([][]any, len(p.Sellers))
	for i, s := range p.Sellers {
		sellerRows[i] = []any{s.ID, s.Name, s.Rating}
	}
	if err := copyRows(ctx, tx, "sellers", []string{"id", "name", "rating"}, sellerRows); err != nil {
		return 0, err
	}

	offerRows := make([][]any, len(p.Offers))
	var keyRows [][]any
	for i, o := range p.Offers {
		offerRows[i] = []any{o.ID, o.ProductID, o.SellerID, o.Platform, o.Region, o.PriceCents}
		for k := 0; k < o.Keys; k++ {
			keyRows = append(keyRows, []any{o.ID, box.Seal([]byte(newKeyCode()))})
		}
	}
	if err := copyRows(ctx, tx, "offers", []string{"id", "product_id", "seller_id", "platform", "region", "price_cents"}, offerRows); err != nil {
		return 0, err
	}
	if err := copyRows(ctx, tx, "product_keys", []string{"offer_id", "code_ciphertext"}, keyRows); err != nil {
		return 0, err
	}

	// We chose the ids ourselves, so move the id sequences past them;
	// otherwise the next normal INSERT would collide with id 1.
	for _, table := range []string{"products", "sellers", "offers"} {
		if _, err := tx.Exec(ctx, fmt.Sprintf(
			`SELECT setval(pg_get_serial_sequence('%[1]s', 'id'), GREATEST((SELECT max(id) FROM %[1]s), 1))`, table)); err != nil {
			return 0, err
		}
	}
	return len(keyRows), tx.Commit(ctx)
}

// Restock adds keys to every offer that is down to fewer than `min`, and leaves
// orders, accounts and prices alone. Offers seeded as sold out stay sold out.
func Restock(ctx context.Context, pool *pgxpool.Pool, box *keycrypt.Box, min int) (added int, err error) {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback(ctx)
	rows, err := tx.Query(ctx, `
		SELECT offer_id, count(*) FILTER (WHERE status = 'available' OR (status = 'reserved' AND reserved_until < now()))
		FROM product_keys GROUP BY offer_id`)
	if err != nil {
		return 0, err
	}
	var keyRows [][]any
	var offer int64
	var left int
	if _, err := pgx.ForEachRow(rows, []any{&offer, &left}, func() error {
		for range min - left {
			keyRows = append(keyRows, []any{offer, box.Seal([]byte(newKeyCode()))})
		}
		return nil
	}); err != nil {
		return 0, err
	}
	if err := copyRows(ctx, tx, "product_keys", []string{"offer_id", "code_ciphertext"}, keyRows); err != nil {
		return 0, err
	}
	return len(keyRows), tx.Commit(ctx)
}

func WriteContent(ctx context.Context, pool *pgxpool.Pool, p Plan) error {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, `TRUNCATE banners, homepage_blocks RESTART IDENTITY`); err != nil {
		return err
	}
	for _, b := range p.Banners {
		if _, err := tx.Exec(ctx,
			`INSERT INTO banners (title, subtitle, image_url, link_url, cta_label, position) VALUES ($1,$2,$3,$4,$5,$6)`,
			b.Title, b.Subtitle, b.ImageURL, b.LinkURL, b.CTALabel, b.Position); err != nil {
			return err
		}
	}
	for _, bl := range p.Blocks {
		if _, err := tx.Exec(ctx,
			`INSERT INTO homepage_blocks (position, block_type, title, config) VALUES ($1,$2,$3,$4::jsonb)`,
			bl.Position, bl.Type, bl.Title, bl.Config); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

func WriteDeals(ctx context.Context, pool *pgxpool.Pool, p Plan) error {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, `TRUNCATE deals RESTART IDENTITY`); err != nil {
		return err
	}
	rows := make([][]any, len(p.Deals))
	for i, d := range p.Deals {
		rows[i] = []any{d.OfferID, d.DiscountPercent, d.Label, d.StartsAt, d.EndsAt}
	}
	if err := copyRows(ctx, tx, "deals", []string{"offer_id", "discount_percent", "label", "starts_at", "ends_at"}, rows); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func copyRows(ctx context.Context, tx pgx.Tx, table string, cols []string, rows [][]any) error {
	_, err := tx.CopyFrom(ctx, pgx.Identifier{table}, cols, pgx.CopyFromRows(rows))
	if err != nil {
		return fmt.Errorf("copy into %s: %w", table, err)
	}
	return nil
}

// newKeyCode makes a fake key in the familiar XXXXX-XXXXX-XXXXX format.
func newKeyCode() string {
	t := rand.Text() // 26 random base32 characters (A-Z, 2-7)
	return t[0:5] + "-" + t[5:10] + "-" + t[10:15]
}

func nullIfEmpty(s string) any {
	if s == "" {
		return nil
	}
	return s
}
