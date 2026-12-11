package api

import (
	"context"
	"time"
)

// ActiveDeal is the main API's view of a deal from the deals service.
type ActiveDeal struct {
	ID              int64     `json:"id"`
	OfferID         int64     `json:"offer_id"`
	DiscountPercent int       `json:"discount_percent"`
	Label           string    `json:"label"`
	EndsAt          time.Time `json:"ends_at"`
}

// DealSet is the active deals, indexed by offer.
type DealSet map[int64]ActiveDeal

// activeDeals asks the deals service what is discounted right now.
//
// If the deals service is slow or down we return an empty set and ok=false:
// the store keeps working at base prices instead of failing. That is a
// business decision too: never block a sale because a discount lookup failed.
func (s *Server) activeDeals(ctx context.Context) (deals DealSet, ok bool) {
	var body struct {
		Deals []ActiveDeal `json:"deals"`
	}
	if err := s.deals.GetJSON(ctx, "/deals/active", &body); err != nil {
		s.log.Warn("deals unavailable, using base prices", "err", err)
		return DealSet{}, false
	}
	set := make(DealSet, len(body.Deals))
	for _, d := range body.Deals {
		// Defensive: ignore anything out of range rather than trusting it blindly.
		if d.DiscountPercent < 1 || d.DiscountPercent > 90 {
			continue
		}
		if cur, dup := set[d.OfferID]; !dup || d.DiscountPercent > cur.DiscountPercent {
			set[d.OfferID] = d
		}
	}
	return set, true
}

// arrays turns the set into two parallel arrays for SQL (see catalog.go).
func (d DealSet) arrays() (offerIDs []int64, percents []int32) {
	offerIDs, percents = make([]int64, 0, len(d)), make([]int32, 0, len(d))
	for id, deal := range d {
		offerIDs = append(offerIDs, id)
		percents = append(percents, int32(deal.DiscountPercent))
	}
	return offerIDs, percents
}

// DiscountedCents is the one place a discount is applied to a price.
// Integer maths, rounded down (in the buyer's favour), never floats.
// The SQL in catalog.go uses the same formula: price * (100 - pct) / 100.
func DiscountedCents(priceCents, discountPercent int) int {
	return priceCents * (100 - discountPercent) / 100
}
