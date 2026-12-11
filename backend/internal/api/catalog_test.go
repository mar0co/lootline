package api

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"lootline/internal/platform/dbtest"
	"lootline/migrations"
)

func TestParseProductQuery(t *testing.T) {
	ok := []string{"", "q=witcher", "platform=steam&region=europe&sort=price_asc&min_price=100&max_price=5000&page=2&page_size=12"}
	for _, raw := range ok {
		v, _ := url.ParseQuery(raw)
		if _, err := parseProductQuery(v); err != nil {
			t.Errorf("%q: unexpected error %v", raw, err)
		}
	}
	bad := []string{"platform=psp", "region=mars", "sort=1%3BDROP%20TABLE%20products", "page=0", "page_size=500", "min_price=-1", "max_price=abc"}
	for _, raw := range bad {
		v, _ := url.ParseQuery(raw)
		if _, err := parseProductQuery(v); err == nil {
			t.Errorf("%q: expected an error", raw)
		}
	}
	v, _ := url.ParseQuery("q=elden")
	if q, _ := parseProductQuery(v); q.Sort != "relevance" {
		t.Errorf("a search should default to relevance sort, got %q", q.Sort)
	}
}

func TestDiscountedCents(t *testing.T) {
	cases := []struct{ price, pct, want int }{{1000, 20, 800}, {999, 15, 849}, {99, 50, 49}, {1234, 0, 1234}}
	for _, c := range cases {
		if got := DiscountedCents(c.price, c.pct); got != c.want {
			t.Errorf("DiscountedCents(%d, %d) = %d, want %d", c.price, c.pct, got, c.want)
		}
	}
}

func TestEscapeLike(t *testing.T) {
	if got := escapeLike(`100%_off\`); got != `100\%\_off\\` {
		t.Errorf("got %q", got)
	}
}

// ---- integration tests (need TEST_DATABASE_URL) ----

type catalogFixture struct {
	server    *Server
	deals     *httptest.Server
	fakeDeals *fakeDeals
}

// fakeDeals is a stand-in deals service whose answer a test can change midway
// (a deal ends, the service goes down).
type fakeDeals struct {
	mu     sync.Mutex
	body   string
	status int
}

func (d *fakeDeals) set(body string, status int) {
	d.mu.Lock()
	d.body, d.status = body, status
	d.mu.Unlock()
}

func (d *fakeDeals) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	d.mu.Lock()
	body, status := d.body, d.status
	d.mu.Unlock()
	w.WriteHeader(status)
	io.WriteString(w, body)
}

// newCatalogFixture loads a tiny catalog:
//
//	1 The Witcher 3: Wild Hunt  offer 1 steam/global €20 (deal 50% => €10), offer 2 playstation/europe €15
//	2 Elden Ring                offer 3 steam/global €12
//	3 Sold Out Game             offer 4 steam/global €5 (no keys)
func newCatalogFixture(t *testing.T, dealsJSON string, dealsStatus int) catalogFixture {
	t.Helper()
	pool := dbtest.Pool(t, migrations.For("api"))
	dbtest.Exec(t, pool, `TRUNCATE product_keys, offers, sellers, products RESTART IDENTITY CASCADE`)
	dbtest.Exec(t, pool, `INSERT INTO products (id, slug, name, rating_count, release_date) VALUES
		(1, 'the-witcher-3', 'The Witcher 3: Wild Hunt', 3000, '2015-05-19'),
		(2, 'elden-ring', 'Elden Ring', 2500, '2022-02-25'),
		(3, 'sold-out', 'Sold Out Game', 10, '2020-01-01')`)
	dbtest.Exec(t, pool, `INSERT INTO sellers (id, name, rating) VALUES (1, 'KeyHarbor', 4.8), (2, 'LootDepot', 4.5)`)
	dbtest.Exec(t, pool, `INSERT INTO offers (id, product_id, seller_id, platform, region, price_cents) VALUES
		(1, 1, 1, 'steam', 'global', 2000),
		(2, 1, 2, 'playstation', 'europe', 1500),
		(3, 2, 1, 'steam', 'global', 1200),
		(4, 3, 1, 'steam', 'global', 500)`)
	dbtest.Exec(t, pool, `INSERT INTO product_keys (offer_id, code_ciphertext)
		SELECT o, '\x00'::bytea FROM unnest(ARRAY[1, 1, 2, 3]) AS o`)

	fake := &fakeDeals{body: dealsJSON, status: dealsStatus}
	deals := httptest.NewServer(fake)
	t.Cleanup(deals.Close)

	return catalogFixture{
		deals:     deals,
		fakeDeals: fake,
		server: &Server{
			db:    pool,
			log:   slog.New(slog.NewTextHandler(io.Discard, nil)),
			deals: NewUpstream("deals", deals.URL, 200*time.Millisecond),
		},
	}
}

const witcherDeal = `{"deals":[{"id":1,"offer_id":1,"discount_percent":50,"label":"Flash deal","ends_at":"2030-01-01T00:00:00Z"}]}`

func (f catalogFixture) get(t *testing.T, path string, dst any) int {
	t.Helper()
	rec := httptest.NewRecorder()
	f.server.routes().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
	if dst != nil && rec.Code == 200 {
		if err := json.Unmarshal(rec.Body.Bytes(), dst); err != nil {
			t.Fatalf("decode %s: %v", rec.Body.String(), err)
		}
	}
	return rec.Code
}

func names(p ProductPage) string {
	var out []string
	for _, it := range p.Items {
		out = append(out, it.Name)
	}
	return strings.Join(out, " | ")
}

func TestSearchToleratesTyposAndPartialNames(t *testing.T) {
	f := newCatalogFixture(t, witcherDeal, 200)
	cases := map[string]string{
		"wticher":      "The Witcher 3: Wild Hunt", // typo
		"witch":        "The Witcher 3: Wild Hunt", // partial word
		"WILD HUNT":    "The Witcher 3: Wild Hunt", // case and middle of name
		"eldn ring":    "Elden Ring",               // typo with a space
		"zzzzqqqq":     "",                         // nonsense finds nothing
		"sold out gam": "",                         // matches, but no stock => hidden
	}
	for q, want := range cases {
		var page ProductPage
		f.get(t, "/api/products?q="+url.QueryEscape(q), &page)
		got := ""
		if len(page.Items) > 0 {
			got = page.Items[0].Name
		}
		if got != want {
			t.Errorf("q=%q: first result %q, want %q (all: %s)", q, got, want, names(page))
		}
	}
}

func TestDealsChangePriceAndSortOrder(t *testing.T) {
	f := newCatalogFixture(t, witcherDeal, 200)
	var page ProductPage
	f.get(t, "/api/products?sort=price_asc", &page)

	// Witcher's cheapest offer is €20 -50% = €10, which now beats Elden Ring's €12.
	if names(page) != "The Witcher 3: Wild Hunt | Elden Ring" {
		t.Fatalf("order = %s", names(page))
	}
	w := page.Items[0]
	if w.PriceCents != 1000 || w.OriginalPriceCents != 2000 || w.DiscountPercent != 50 || !page.DealsAvailable {
		t.Fatalf("witcher card = %+v", w)
	}
	if strings.Join(w.Platforms, ",") != "playstation,steam" {
		t.Errorf("platforms = %v", w.Platforms)
	}
}

func TestDealsServiceDownFallsBackToBasePrices(t *testing.T) {
	f := newCatalogFixture(t, `oops`, 500)
	var page ProductPage
	if code := f.get(t, "/api/products?sort=price_asc", &page); code != 200 {
		t.Fatalf("status %d: the store must keep working without the deals service", code)
	}
	// No deal: Elden Ring €12 is cheapest; Witcher's best is the €15 PlayStation offer.
	if names(page) != "Elden Ring | The Witcher 3: Wild Hunt" || page.Items[1].PriceCents != 1500 || page.DealsAvailable {
		t.Fatalf("got %s %+v", names(page), page)
	}
}

func TestFiltersAndPagination(t *testing.T) {
	f := newCatalogFixture(t, witcherDeal, 200)
	var page ProductPage
	f.get(t, "/api/products?platform=playstation", &page)
	if names(page) != "The Witcher 3: Wild Hunt" || page.Items[0].PriceCents != 1500 {
		t.Fatalf("platform filter: %s %+v", names(page), page.Items)
	}
	f.get(t, "/api/products?max_price=1100", &page)
	if names(page) != "The Witcher 3: Wild Hunt" {
		t.Fatalf("max_price uses the discounted price: %s", names(page))
	}
	f.get(t, "/api/products?page_size=1&page=2", &page)
	if page.Total != 2 || len(page.Items) != 1 || page.Items[0].Name != "Elden Ring" {
		t.Fatalf("pagination: total=%d %s", page.Total, names(page))
	}
}

func TestProductDetail(t *testing.T) {
	f := newCatalogFixture(t, witcherDeal, 200)
	var p ProductDetail
	if code := f.get(t, "/api/products/the-witcher-3", &p); code != 200 {
		t.Fatalf("status %d", code)
	}
	if len(p.Offers) != 2 {
		t.Fatalf("offers = %+v", p.Offers)
	}
	first := p.Offers[0]
	if first.ID != 1 || first.PriceCents != 1000 || first.Deal == nil || first.Stock != 2 || first.Seller.Name != "KeyHarbor" {
		t.Fatalf("cheapest offer should be first with its deal: %+v", first)
	}
	if code := f.get(t, "/api/products/does-not-exist", nil); code != 404 {
		t.Fatalf("unknown slug: status %d", code)
	}
}
