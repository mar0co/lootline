package api

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"lootline/internal/platform/httpx"
)

var (
	validPlatforms = setOf("steam", "xbox", "playstation", "nintendo", "ea-app", "ubisoft", "gog", "epic")
	validRegions   = setOf("global", "europe", "north-america", "united-kingdom")

	// User input chooses a sort by NAME; the SQL comes only from this
	// whitelist. Never paste request values into SQL text.
	sortClauses = map[string]string{
		"popular": "p.rating_count DESC, p.id",
		// Keys sold in the last 30 days; popularity breaks ties (and decides
		// the order on a fresh install with no sales yet).
		"best_selling": `(SELECT count(*) FROM product_keys k JOIN offers o3 ON o3.id = k.offer_id
		                  WHERE o3.product_id = p.id AND k.status = 'sold' AND k.sold_at > now() - interval '30 days') DESC,
		                 p.rating_count DESC, p.id`,
		"price_asc":    "b.price_cents ASC, p.rating_count DESC, p.id",
		"price_desc":   "b.price_cents DESC, p.id",
		"release_desc": "p.release_date DESC NULLS LAST, p.id",
		// Games with few ratings go last, so 3 perfect scores can't top the list.
		"rating_desc": "(p.rating_count >= 100) DESC, p.rating DESC NULLS LAST, p.rating_count DESC, p.id",
		"name_asc":    "p.name ASC, p.id",
		// Search results: names starting with the query first, then closest
		// trigram match, then most popular.
		"relevance": "(p.name ILIKE @prefix::text) DESC, word_similarity(@q::text, p.name) DESC, p.rating_count DESC, p.id",
	}
)

const (
	defaultPageSize = 24
	maxPageSize     = 60
	// How alike the query must be to some part of a game name (0..1) to count
	// as a typo match. 0.3 catches "wticher" -> "Witcher" without matching noise.
	similarityThreshold = 0.3
)

type ProductQuery struct {
	Q        string
	Platform string
	Region   string
	Sort     string
	MinPrice int // cents, 0 = no limit
	MaxPrice int // cents, 0 = no limit
	Page     int
	PageSize int
	Slugs    []string // internal only (homepage banners): restrict to these products
}

func parseProductQuery(v url.Values) (ProductQuery, error) {
	q := ProductQuery{
		Q:        strings.TrimSpace(v.Get("q")),
		Platform: v.Get("platform"),
		Region:   v.Get("region"),
		Sort:     v.Get("sort"),
		Page:     1,
		PageSize: defaultPageSize,
	}
	for _, text := range []string{q.Q, q.Platform, q.Region} {
		if !utf8.ValidString(text) || strings.ContainsRune(text, 0) {
			return q, errors.New("invalid characters")
		}
	}
	if len(q.Q) > 100 {
		return q, errors.New("q is too long")
	}
	if q.Platform != "" && !validPlatforms[q.Platform] {
		return q, fmt.Errorf("unknown platform %q", q.Platform)
	}
	if q.Region != "" && !validRegions[q.Region] {
		return q, fmt.Errorf("unknown region %q", q.Region)
	}
	if q.Sort == "" {
		q.Sort = "popular"
		if q.Q != "" {
			q.Sort = "relevance"
		}
	}
	if _, ok := sortClauses[q.Sort]; !ok {
		return q, fmt.Errorf("unknown sort %q", q.Sort)
	}
	ints := []struct {
		name     string
		dst      *int
		min, max int
	}{
		{"min_price", &q.MinPrice, 0, 1_000_000},
		{"max_price", &q.MaxPrice, 0, 1_000_000},
		{"page", &q.Page, 1, 10_000},
		{"page_size", &q.PageSize, 1, maxPageSize},
	}
	for _, f := range ints {
		raw := v.Get(f.name)
		if raw == "" {
			continue
		}
		n, err := strconv.Atoi(raw)
		if err != nil || n < f.min || n > f.max {
			return q, fmt.Errorf("%s must be a number between %d and %d", f.name, f.min, f.max)
		}
		*f.dst = n
	}
	return q, nil
}

type ProductCard struct {
	ID                 int64    `json:"id"`
	Slug               string   `json:"slug"`
	Name               string   `json:"name"`
	CoverURL           string   `json:"cover_url"`
	Genres             []string `json:"genres"`
	ReleaseDate        string   `json:"release_date,omitempty"`
	Rating             *float64 `json:"rating"`
	Platforms          []string `json:"platforms"`
	PriceCents         int      `json:"price_cents"`          // cheapest in-stock offer, after deals
	OriginalPriceCents int      `json:"original_price_cents"` // that offer before the deal
	DiscountPercent    int      `json:"discount_percent"`
}

type ProductPage struct {
	Items          []ProductCard `json:"items"`
	Total          int           `json:"total"`
	Page           int           `json:"page"`
	PageSize       int           `json:"page_size"`
	DealsAvailable bool          `json:"deals_available"`
}

// The listing query, step by step:
//
//	active_deals  the deals we just got from the deals service, as a table
//	priced        every in-stock offer (matching platform/region) with its price after deals
//	best          the cheapest such offer per product ("from €X" on the card)
//	final SELECT  join products, apply search and price filters, sort, paginate
//
// Doing the deal maths inside SQL means sorting and filtering by price use
// the price the buyer actually pays, not the pre-discount price.
const listProductsSQL = `
WITH active_deals AS (
	SELECT * FROM unnest(@deal_offer_ids::bigint[], @deal_percents::int[]) AS d(offer_id, discount_percent)
),
priced AS (
	SELECT o.id, o.product_id,
	       o.price_cents AS base_cents,
	       COALESCE(d.discount_percent, 0) AS discount_percent,
	       o.price_cents * (100 - COALESCE(d.discount_percent, 0)) / 100 AS price_cents
	FROM offers o
	LEFT JOIN active_deals d ON d.offer_id = o.id
	WHERE (@platform::text = '' OR o.platform = @platform::text)
	  AND (@region::text = '' OR o.region = @region::text)
	  AND EXISTS (SELECT 1 FROM product_keys k WHERE k.offer_id = o.id AND ` + keyIsAvailable + `)
),
best AS (
	SELECT DISTINCT ON (product_id) product_id, price_cents, base_cents, discount_percent
	FROM priced
	ORDER BY product_id, price_cents, id
)
SELECT p.id, p.slug, p.name, COALESCE(p.cover_url, ''), p.genres, p.release_date, p.rating::float8,
       ARRAY(SELECT DISTINCT o2.platform FROM offers o2 WHERE o2.product_id = p.id ORDER BY 1),
       b.price_cents, b.base_cents, b.discount_percent,
       count(*) OVER () AS total
FROM products p
JOIN best b ON b.product_id = p.id
WHERE (@q::text = ''
       OR p.name ILIKE @contains::text
       OR (length(@q::text) >= 3 AND word_similarity(@q::text, p.name) >= @threshold::float4))
  AND (@min_price::int = 0 OR b.price_cents >= @min_price::int)
  AND (@max_price::int = 0 OR b.price_cents <= @max_price::int)
  AND (cardinality(@slugs::text[]) = 0 OR p.slug = ANY(@slugs::text[]))
ORDER BY %s
LIMIT @limit OFFSET @offset`

func (s *Server) listProducts(ctx context.Context, q ProductQuery) (ProductPage, error) {
	deals, dealsOK := s.activeDeals(ctx)
	return s.listProductsWithDeals(ctx, q, deals, dealsOK)
}

// listProductsWithDeals lets the homepage fetch deals once and reuse them
// for every product rail, instead of asking the deals service per block.
func (s *Server) listProductsWithDeals(ctx context.Context, q ProductQuery, deals DealSet, dealsOK bool) (ProductPage, error) {
	offerIDs, percents := deals.arrays()

	slugs := q.Slugs
	if slugs == nil {
		slugs = []string{} // an empty array, not NULL: NULL would match nothing
	}
	sql := fmt.Sprintf(listProductsSQL, sortClauses[q.Sort])
	rows, err := s.db.Query(ctx, sql, pgx.NamedArgs{
		"deal_offer_ids": offerIDs,
		"deal_percents":  percents,
		"platform":       q.Platform,
		"region":         q.Region,
		"q":              q.Q,
		"contains":       "%" + escapeLike(q.Q) + "%",
		"prefix":         escapeLike(q.Q) + "%",
		"threshold":      similarityThreshold,
		"min_price":      q.MinPrice,
		"max_price":      q.MaxPrice,
		"limit":          q.PageSize,
		"offset":         (q.Page - 1) * q.PageSize,
		"slugs":          slugs,
	})
	if err != nil {
		return ProductPage{}, err
	}
	defer rows.Close()

	page := ProductPage{Items: []ProductCard{}, Page: q.Page, PageSize: q.PageSize, DealsAvailable: dealsOK}
	for rows.Next() {
		var c ProductCard
		var release *time.Time
		if err := rows.Scan(&c.ID, &c.Slug, &c.Name, &c.CoverURL, &c.Genres, &release, &c.Rating,
			&c.Platforms, &c.PriceCents, &c.OriginalPriceCents, &c.DiscountPercent, &page.Total); err != nil {
			return ProductPage{}, err
		}
		if release != nil {
			c.ReleaseDate = release.Format(time.DateOnly)
		}
		page.Items = append(page.Items, c)
	}
	return page, rows.Err()
}

func (s *Server) handleListProducts(w http.ResponseWriter, r *http.Request) {
	q, err := parseProductQuery(r.URL.Query())
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid_query", err.Error())
		return
	}
	page, err := s.listProducts(r.Context(), q)
	if err != nil {
		s.log.Error("list products", "err", err)
		httpx.WriteError(w, http.StatusInternalServerError, "internal", "could not load products")
		return
	}
	httpx.WriteJSON(w, http.StatusOK, page)
}

type ProductDetail struct {
	ID             int64       `json:"id"`
	Slug           string      `json:"slug"`
	Name           string      `json:"name"`
	Description    string      `json:"description"`
	CoverURL       string      `json:"cover_url"`
	HeroURL        string      `json:"hero_url"`
	Genres         []string    `json:"genres"`
	ReleaseDate    string      `json:"release_date,omitempty"`
	Rating         *float64    `json:"rating"`
	RatingCount    int         `json:"rating_count"`
	Offers         []OfferView `json:"offers"`
	DealsAvailable bool        `json:"deals_available"`
}

type OfferView struct {
	ID                 int64      `json:"id"`
	Seller             SellerView `json:"seller"`
	Platform           string     `json:"platform"`
	Region             string     `json:"region"`
	PriceCents         int        `json:"price_cents"`
	OriginalPriceCents int        `json:"original_price_cents"`
	DiscountPercent    int        `json:"discount_percent"`
	Deal               *DealView  `json:"deal,omitempty"`
	Stock              int        `json:"stock"`
}

type SellerView struct {
	Name   string  `json:"name"`
	Rating float64 `json:"rating"`
}

type DealView struct {
	Label  string    `json:"label"`
	EndsAt time.Time `json:"ends_at"`
}

func (s *Server) handleGetProduct(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	var p ProductDetail
	var release *time.Time
	err := s.db.QueryRow(ctx, `
		SELECT id, slug, name, description, COALESCE(cover_url, ''), COALESCE(hero_url, ''),
		       genres, release_date, rating::float8, rating_count
		FROM products WHERE slug = $1`, r.PathValue("slug"),
	).Scan(&p.ID, &p.Slug, &p.Name, &p.Description, &p.CoverURL, &p.HeroURL, &p.Genres, &release, &p.Rating, &p.RatingCount)
	if errors.Is(err, pgx.ErrNoRows) {
		httpx.WriteError(w, http.StatusNotFound, "not_found", "product not found")
		return
	}
	if err != nil {
		s.serverError(w, "get product", err)
		return
	}
	if release != nil {
		p.ReleaseDate = release.Format(time.DateOnly)
	}

	rows, err := s.db.Query(ctx, `
		SELECT o.id, s.name, s.rating::float8, o.platform, o.region, o.price_cents,
		       (SELECT count(*) FROM product_keys k WHERE k.offer_id = o.id AND `+keyIsAvailable+`)
		FROM offers o JOIN sellers s ON s.id = o.seller_id
		WHERE o.product_id = $1`, p.ID)
	if err != nil {
		s.log.Error("get offers", "err", err)
		httpx.WriteError(w, http.StatusInternalServerError, "internal", "could not load offers")
		return
	}
	defer rows.Close()

	deals, dealsOK := s.activeDeals(ctx)
	p.DealsAvailable = dealsOK
	p.Offers = []OfferView{}
	for rows.Next() {
		var o OfferView
		if err := rows.Scan(&o.ID, &o.Seller.Name, &o.Seller.Rating, &o.Platform, &o.Region, &o.OriginalPriceCents, &o.Stock); err != nil {
			s.log.Error("scan offer", "err", err)
			httpx.WriteError(w, http.StatusInternalServerError, "internal", "could not load offers")
			return
		}
		o.PriceCents = o.OriginalPriceCents
		if d, ok := deals[o.ID]; ok {
			o.DiscountPercent = d.DiscountPercent
			o.PriceCents = DiscountedCents(o.OriginalPriceCents, d.DiscountPercent)
			o.Deal = &DealView{Label: d.Label, EndsAt: d.EndsAt}
		}
		p.Offers = append(p.Offers, o)
	}
	if err := rows.Err(); err != nil {
		s.log.Error("read offers", "err", err)
		httpx.WriteError(w, http.StatusInternalServerError, "internal", "could not load offers")
		return
	}
	// In-stock offers first, cheapest first: the top row is the one to buy.
	sort.SliceStable(p.Offers, func(i, j int) bool {
		a, b := p.Offers[i], p.Offers[j]
		if (a.Stock > 0) != (b.Stock > 0) {
			return a.Stock > 0
		}
		if a.PriceCents != b.PriceCents {
			return a.PriceCents < b.PriceCents
		}
		return a.ID < b.ID
	})
	httpx.WriteJSON(w, http.StatusOK, p)
}

// escapeLike makes user input literal inside a LIKE pattern, so a search
// for "100%" does not mean "100 followed by anything".
func escapeLike(s string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(s)
}

func setOf(items ...string) map[string]bool {
	m := make(map[string]bool, len(items))
	for _, it := range items {
		m[it] = true
	}
	return m
}
