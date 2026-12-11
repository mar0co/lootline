package api

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"lootline/internal/platform/dbtest"
)

const testLayout = `{"blocks":[
	{"type":"banner_carousel","title":"","config":{}},
	{"type":"deals","title":"Deals ending soon","config":{"limit":8}},
	{"type":"best_sellers","title":"Best sellers","config":{"limit":12}},
	{"type":"product_rail","title":"Under €11","config":{"sort":"price_asc","max_price_cents":1100}},
	{"type":"video_wall","title":"Added later","config":{}}
]}`

const testBanners = `{"banners":[{"id":1,"title":"The Witcher 3","subtitle":"RPG","image_url":"x","link_url":"/product/the-witcher-3","cta_label":"Shop now"}]}`

// fakeContent serves the layout and banners, or fails with status.
func withContent(t *testing.T, f catalogFixture, status int) catalogFixture {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(status)
		switch r.URL.Path {
		case "/homepage":
			io.WriteString(w, testLayout)
		case "/banners/active":
			io.WriteString(w, testBanners)
		}
	}))
	t.Cleanup(srv.Close)
	f.server.content = NewUpstream("content", srv.URL, 200*time.Millisecond)
	return f
}

type homepageResponse struct {
	Blocks []struct {
		Type      string          `json:"type"`
		Title     string          `json:"title"`
		SeeAllURL string          `json:"see_all_url"`
		Items     json.RawMessage `json:"items"`
	} `json:"blocks"`
	Degraded bool `json:"degraded"`
}

func (h homepageResponse) types() string {
	var out []string
	for _, b := range h.Blocks {
		out = append(out, b.Type)
	}
	return strings.Join(out, ",")
}

func TestHomepageAssemblesBlocksFromEveryService(t *testing.T) {
	f := withContent(t, newCatalogFixture(t, witcherDeal, 200), 200)
	var page homepageResponse
	f.get(t, "/api/homepage", &page)

	// Layout order kept; the unknown "video_wall" block is skipped, not an error.
	if page.types() != "banner_carousel,deals,best_sellers,product_rail" || page.Degraded {
		t.Fatalf("blocks = %s degraded=%v", page.types(), page.Degraded)
	}
	var banners []Banner
	json.Unmarshal(page.Blocks[0].Items, &banners)
	if banners[0].Product == nil || banners[0].Product.PriceCents != 1000 {
		t.Fatalf("banner should carry the live (discounted) price: %+v", banners[0].Product)
	}
	var deals []DealCard
	json.Unmarshal(page.Blocks[1].Items, &deals)
	if len(deals) != 1 || deals[0].Slug != "the-witcher-3" || deals[0].PriceCents != 1000 || deals[0].OriginalPriceCents != 2000 {
		t.Fatalf("deal cards = %+v", deals)
	}
	var cheap []ProductCard
	json.Unmarshal(page.Blocks[3].Items, &cheap)
	if len(cheap) != 1 || cheap[0].Name != "The Witcher 3: Wild Hunt" || page.Blocks[3].SeeAllURL != "/store?max_price=1100&sort=price_asc" {
		t.Fatalf("rail = %+v see all %q", cheap, page.Blocks[3].SeeAllURL)
	}
}

func TestBestSellersComeFromRecentSales(t *testing.T) {
	f := withContent(t, newCatalogFixture(t, witcherDeal, 200), 200)
	bestSellers := func() string {
		var page homepageResponse
		f.get(t, "/api/homepage", &page)
		var items []ProductCard
		json.Unmarshal(page.Blocks[2].Items, &items)
		return names(ProductPage{Items: items})
	}
	// No sales yet: popularity decides (Witcher has more ratings).
	if got := bestSellers(); got != "The Witcher 3: Wild Hunt | Elden Ring" {
		t.Fatalf("before sales: %s", got)
	}
	// Two Elden Ring keys sold recently, one Witcher key sold long ago.
	dbtest.Exec(t, f.server.db, `INSERT INTO product_keys (offer_id, code_ciphertext, status, sold_at) VALUES
		(3, '\x00', 'sold', now() - interval '1 day'),
		(3, '\x00', 'sold', now() - interval '2 days'),
		(1, '\x00', 'sold', now() - interval '90 days')`)
	if got := bestSellers(); got != "Elden Ring | The Witcher 3: Wild Hunt" {
		t.Fatalf("after sales: %s", got)
	}
}

func TestHomepageSurvivesDealsServiceOutage(t *testing.T) {
	f := withContent(t, newCatalogFixture(t, `down`, 500), 200)
	var page homepageResponse
	f.get(t, "/api/homepage", &page)
	// The deals block is gone. So is "Under €11": without the 50% deal the
	// Witcher costs €15, nothing is under €11, and empty rails are hidden.
	if page.types() != "banner_carousel,best_sellers" || !page.Degraded {
		t.Fatalf("deals block should be dropped, rest kept: %s degraded=%v", page.types(), page.Degraded)
	}
}

func TestHomepageFallsBackWhenContentServiceIsDown(t *testing.T) {
	f := withContent(t, newCatalogFixture(t, witcherDeal, 200), 500)
	var page homepageResponse
	if code := f.get(t, "/api/homepage", &page); code != 200 {
		t.Fatalf("status %d", code)
	}
	if page.types() != "best_sellers,product_rail" || !page.Degraded {
		t.Fatalf("want fallback layout, got %s degraded=%v", page.types(), page.Degraded)
	}
}
