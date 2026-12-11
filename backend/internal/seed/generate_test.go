package seed

import (
	"fmt"
	"reflect"
	"testing"
	"time"
)

var now = time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)

func fixtureGames(n int) []Game {
	var games []Game
	families := [][]string{{"pc"}, {"pc", "playstation", "xbox"}, {"nintendo"}, {"playstation"}}
	for i := 0; i < n; i++ {
		games = append(games, Game{
			IGDBID: int64(i + 1), Name: fmt.Sprintf("Game %d", i), Slug: fmt.Sprintf("game-%d", i),
			CoverImageID: "co1", ArtworkImageIDs: []string{"ar1"}, Genres: []string{"RPG"},
			ReleaseDate: fmt.Sprintf("%d-03-01", 2010+i%17), Platforms: families[i%len(families)],
			RatingCount: 1000 - i,
		})
	}
	return games
}

func TestGenerateIsDeterministic(t *testing.T) {
	a := Generate(fixtureGames(40), now, 42)
	b := Generate(fixtureGames(40), now, 42)
	if !reflect.DeepEqual(a, b) {
		t.Fatal("same input and seed must give the same plan (stable offer IDs across environments)")
	}
}

func TestGeneratedOffersAreValid(t *testing.T) {
	games := fixtureGames(80)
	p := Generate(games, now, 42)

	type key struct {
		product, seller  int64
		platform, region string
	}
	seen := map[key]bool{}
	productsWithOffers := map[int64]bool{}
	for i, o := range p.Offers {
		if o.ID != int64(i+1) {
			t.Fatalf("offer IDs must be 1..n in order, got %d at %d", o.ID, i)
		}
		k := key{o.ProductID, o.SellerID, o.Platform, o.Region}
		if seen[k] {
			t.Fatalf("duplicate offer %+v violates the UNIQUE constraint", k)
		}
		seen[k] = true
		if o.PriceCents < 99 || o.ProductID < 1 || int(o.ProductID) > len(games) {
			t.Fatalf("bad offer %+v", o)
		}
		if o.SellerID < 1 || int(o.SellerID) > len(p.Sellers) {
			t.Fatalf("offer points at unknown seller %+v", o)
		}
		productsWithOffers[o.ProductID] = true
	}
	if len(productsWithOffers) != len(games) {
		t.Fatalf("%d of %d games got offers", len(productsWithOffers), len(games))
	}
}

func TestGeneratedDeals(t *testing.T) {
	p := Generate(fixtureGames(80), now, 42)
	offers := map[int64]Offer{}
	for _, o := range p.Offers {
		offers[o.ID] = o
	}
	expired := 0
	for _, d := range p.Deals {
		o, ok := offers[d.OfferID]
		if !ok || o.Keys == 0 {
			t.Fatalf("deal %+v must point at an in-stock offer", d)
		}
		if !d.EndsAt.After(d.StartsAt) || d.DiscountPercent < 1 || d.DiscountPercent > 90 {
			t.Fatalf("invalid deal %+v", d)
		}
		if d.EndsAt.Before(now) {
			expired++
		}
	}
	if expired != 3 || len(p.Deals) < 20 {
		t.Fatalf("got %d deals, %d expired; want >= 20 and exactly 3 expired", len(p.Deals), expired)
	}
}

func TestNewerGamesCostMore(t *testing.T) {
	old := Game{ReleaseDate: "2012-01-01"}
	recent := Game{ReleaseDate: "2026-09-01"}
	for seed := uint64(0); seed < 20; seed++ {
		po := Generate([]Game{{Platforms: []string{"pc"}, ReleaseDate: old.ReleaseDate}}, now, seed)
		pr := Generate([]Game{{Platforms: []string{"pc"}, ReleaseDate: recent.ReleaseDate}}, now, seed)
		if po.Offers[0].PriceCents >= pr.Offers[0].PriceCents {
			t.Fatalf("seed %d: old game %d >= new game %d", seed, po.Offers[0].PriceCents, pr.Offers[0].PriceCents)
		}
	}
}
