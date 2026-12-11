package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"lootline/internal/platform/httpx"
)

// The homepage is assembled from blocks:
//
//  1. the content service says WHICH blocks to show and in what order;
//  2. each block's data comes from the service that owns it:
//     banner_carousel -> content service (banners)
//     deals           -> deals service (discounts) + our catalog (game, price)
//     best_sellers    -> this service (sales in our database)
//     product_rail    -> this service (catalog query from the block's config)
//  3. blocks load in parallel; a block whose service fails or times out is
//     left out, and the rest of the page still renders.
//
// The frontend only maps a block "type" to a component. Nothing about the
// homepage content is hardcoded there.

type blockDef struct {
	Type   string          `json:"type"`
	Title  string          `json:"title"`
	Config json.RawMessage `json:"config"`
}

type blockConfig struct {
	Limit         int    `json:"limit"`
	Sort          string `json:"sort"`
	MaxPriceCents int    `json:"max_price_cents"`
	Platform      string `json:"platform"`
}

type HomepageBlock struct {
	Type      string `json:"type"`
	Title     string `json:"title,omitempty"`
	SeeAllURL string `json:"see_all_url,omitempty"`
	Items     any    `json:"items"`
}

type Homepage struct {
	Blocks []HomepageBlock `json:"blocks"`
	// Degraded is true when some block could not be loaded (or the layout
	// itself came from the fallback). Useful for monitoring and for tests.
	Degraded bool `json:"degraded"`
}

type Banner struct {
	ID       int64  `json:"id"`
	Title    string `json:"title"`
	Subtitle string `json:"subtitle"`
	ImageURL string `json:"image_url"`
	LinkURL  string `json:"link_url"`
	CTALabel string `json:"cta_label"`
	// Filled in by this service for banners that link to a product: content
	// owns the words and the image, the catalog owns the price.
	Product *ProductCard `json:"product,omitempty"`
}

type DealCard struct {
	OfferID            int64     `json:"offer_id"`
	Slug               string    `json:"slug"`
	Name               string    `json:"name"`
	CoverURL           string    `json:"cover_url"`
	Platform           string    `json:"platform"`
	Region             string    `json:"region"`
	PriceCents         int       `json:"price_cents"`
	OriginalPriceCents int       `json:"original_price_cents"`
	DiscountPercent    int       `json:"discount_percent"`
	Label              string    `json:"label"`
	EndsAt             time.Time `json:"ends_at"`
}

// If the content service is down we do not know the editor's layout, so we
// show what this service can produce on its own. The page shrinks, it does not break.
var fallbackLayout = []blockDef{
	{Type: "best_sellers", Title: "Best sellers", Config: json.RawMessage(`{"limit": 12}`)},
	{Type: "product_rail", Title: "Top rated", Config: json.RawMessage(`{"sort": "rating_desc", "limit": 12}`)},
}

const (
	homepageBudget   = 1500 * time.Millisecond // the whole page, worst case
	defaultBlockSize = 12
	maxBlockSize     = 24
)

func (s *Server) handleHomepage(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), homepageBudget)
	defer cancel()
	page := s.buildHomepage(ctx)
	// Browsers may reuse the homepage for 30s; deals countdowns run client-side.
	w.Header().Set("Cache-Control", "public, max-age=30")
	httpx.WriteJSON(w, http.StatusOK, page)
}

func (s *Server) buildHomepage(ctx context.Context) Homepage {
	// Layout and deals are independent: fetch both at the same time.
	var (
		layout  struct{ Blocks []blockDef }
		layoutE error
		deals   DealSet
		dealsOK bool
		wg      sync.WaitGroup
	)
	wg.Add(2)
	go func() { defer wg.Done(); layoutE = s.content.GetJSON(ctx, "/homepage", &layout) }()
	go func() { defer wg.Done(); deals, dealsOK = s.activeDeals(ctx) }()
	wg.Wait()

	page := Homepage{Blocks: []HomepageBlock{}}
	if layoutE != nil || len(layout.Blocks) == 0 {
		s.log.Warn("homepage layout unavailable, using fallback", "err", layoutE)
		layout.Blocks = fallbackLayout
		page.Degraded = true
	}

	results := make([]*HomepageBlock, len(layout.Blocks))
	errs := make([]error, len(layout.Blocks))
	for i, def := range layout.Blocks {
		wg.Add(1)
		go func() {
			defer wg.Done()
			results[i], errs[i] = s.resolveBlock(ctx, def, deals, dealsOK)
		}()
	}
	wg.Wait()

	for i, b := range results {
		if errs[i] != nil {
			s.log.Warn("homepage block skipped", "type", layout.Blocks[i].Type, "err", errs[i])
			page.Degraded = true
			continue
		}
		if b != nil { // nil = nothing to show (e.g. no active deals): skip quietly
			page.Blocks = append(page.Blocks, *b)
		}
	}
	return page
}

func (s *Server) resolveBlock(ctx context.Context, def blockDef, deals DealSet, dealsOK bool) (*HomepageBlock, error) {
	cfg := blockConfig{Limit: defaultBlockSize}
	if len(def.Config) > 0 {
		if err := json.Unmarshal(def.Config, &cfg); err != nil {
			return nil, fmt.Errorf("bad config: %w", err)
		}
	}
	cfg.Limit = min(max(cfg.Limit, 1), maxBlockSize)
	block := &HomepageBlock{Type: def.Type, Title: def.Title}

	switch def.Type {
	case "banner_carousel":
		var body struct{ Banners []Banner }
		if err := s.content.GetJSON(ctx, "/banners/active", &body); err != nil {
			return nil, err
		}
		if len(body.Banners) == 0 {
			return nil, nil
		}
		s.attachBannerProducts(ctx, body.Banners, deals, dealsOK)
		block.Items = body.Banners

	case "deals":
		if !dealsOK {
			return nil, fmt.Errorf("deals service unavailable")
		}
		cards, err := s.dealCards(ctx, deals, cfg.Limit)
		if err != nil || len(cards) == 0 {
			return nil, err
		}
		block.Items = cards

	case "best_sellers", "product_rail":
		q := ProductQuery{Sort: cfg.Sort, MaxPrice: cfg.MaxPriceCents, Platform: cfg.Platform, Page: 1, PageSize: cfg.Limit}
		if def.Type == "best_sellers" {
			q.Sort = "best_selling"
		}
		if q.Sort == "" {
			q.Sort = "popular"
		}
		if _, ok := sortClauses[q.Sort]; !ok || (q.Platform != "" && !validPlatforms[q.Platform]) {
			return nil, fmt.Errorf("bad config %s", def.Config)
		}
		products, err := s.listProductsWithDeals(ctx, q, deals, dealsOK)
		if err != nil || len(products.Items) == 0 {
			return nil, err
		}
		block.Items = products.Items
		block.SeeAllURL = storeURL(q)

	default:
		// A block type this version doesn't know (added in content first,
		// code later): skip it rather than fail the page.
		return nil, nil
	}
	return block, nil
}

// attachBannerProducts adds live price and cover art to banners that point at
// a product page. If that lookup fails the banners still show, just without prices.
func (s *Server) attachBannerProducts(ctx context.Context, banners []Banner, deals DealSet, dealsOK bool) {
	var slugs []string
	for _, b := range banners {
		if slug, ok := strings.CutPrefix(b.LinkURL, "/product/"); ok && slug != "" {
			slugs = append(slugs, slug)
		}
	}
	if len(slugs) == 0 {
		return
	}
	page, err := s.listProductsWithDeals(ctx, ProductQuery{Sort: "popular", Page: 1, PageSize: len(slugs), Slugs: slugs}, deals, dealsOK)
	if err != nil {
		s.log.Warn("banner prices unavailable", "err", err)
		return
	}
	bySlug := make(map[string]ProductCard, len(page.Items))
	for _, p := range page.Items {
		bySlug[p.Slug] = p
	}
	for i := range banners {
		if p, ok := bySlug[strings.TrimPrefix(banners[i].LinkURL, "/product/")]; ok {
			banners[i].Product = &p
		}
	}
}

// dealCards joins the active deals (deals service) with game and price data
// (our database). Out-of-stock offers are dropped: no point advertising them.
func (s *Server) dealCards(ctx context.Context, deals DealSet, limit int) ([]DealCard, error) {
	ids, _ := deals.arrays()
	rows, err := s.db.Query(ctx, `
		SELECT o.id, p.slug, p.name, COALESCE(p.cover_url, ''), o.platform, o.region, o.price_cents
		FROM offers o JOIN products p ON p.id = o.product_id
		WHERE o.id = ANY($1)
		  AND EXISTS (SELECT 1 FROM product_keys k WHERE k.offer_id = o.id AND `+keyIsAvailable+`)`, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	cards := []DealCard{}
	for rows.Next() {
		var c DealCard
		if err := rows.Scan(&c.OfferID, &c.Slug, &c.Name, &c.CoverURL, &c.Platform, &c.Region, &c.OriginalPriceCents); err != nil {
			return nil, err
		}
		d := deals[c.OfferID]
		c.DiscountPercent, c.Label, c.EndsAt = d.DiscountPercent, d.Label, d.EndsAt
		c.PriceCents = DiscountedCents(c.OriginalPriceCents, d.DiscountPercent)
		cards = append(cards, c)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	// "Deals ending soon": soonest end first.
	sort.Slice(cards, func(i, j int) bool {
		if !cards[i].EndsAt.Equal(cards[j].EndsAt) {
			return cards[i].EndsAt.Before(cards[j].EndsAt)
		}
		return cards[i].OfferID < cards[j].OfferID
	})
	if len(cards) > limit {
		cards = cards[:limit]
	}
	return cards, nil
}

// storeURL is the "See all" link: the same query, as a store page URL.
func storeURL(q ProductQuery) string {
	v := url.Values{}
	if q.Sort != "" && q.Sort != "popular" {
		v.Set("sort", q.Sort)
	}
	if q.MaxPrice > 0 {
		v.Set("max_price", strconv.Itoa(q.MaxPrice))
	}
	if q.Platform != "" {
		v.Set("platform", q.Platform)
	}
	if len(v) == 0 {
		return "/store"
	}
	return "/store?" + v.Encode()
}
