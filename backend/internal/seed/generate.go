package seed

import (
	"math"
	"math/rand/v2"
	"sort"
	"time"
)

type Seller struct {
	ID     int64
	Name   string
	Rating float64
}

type Offer struct {
	ID         int64
	ProductID  int64 // = index in the games slice + 1
	SellerID   int64
	Platform   string
	Region     string
	PriceCents int
	Keys       int // how many keys to generate; 0 = sold out
}

type Deal struct {
	OfferID         int64
	DiscountPercent int
	Label           string
	StartsAt        time.Time
	EndsAt          time.Time
}

type Banner struct {
	Title, Subtitle, ImageURL, LinkURL, CTALabel string
	Position                                     int
}

type Block struct {
	Position int
	Type     string
	Title    string
	Config   string // JSON
}

// Plan is everything the seed writes. IDs are assigned here, not by the
// database, so deals (in another database) can point at offer IDs safely.
type Plan struct {
	Sellers []Seller
	Offers  []Offer
	Deals   []Deal
	Banners []Banner
	Blocks  []Block
}

var sellerNames = []string{
	"PixelVault", "KeyHarbor", "NordicKeys", "LootDepot", "GameNest", "CodeCrate",
	"BalticByte", "StarlightKeys", "RapidKeys", "QuestMarket", "IronPlay", "DigiCove",
}

type region struct {
	name   string
	weight float64
	factor float64 // regional price difference
}

var regions = []region{
	{"global", 0.50, 1.00},
	{"europe", 0.30, 0.96},
	{"north-america", 0.10, 1.04},
	{"united-kingdom", 0.10, 1.01},
}

// Generate builds the whole marketplace from the game snapshot.
func Generate(games []Game, now time.Time, seed uint64) Plan {
	r := rand.New(rand.NewPCG(seed, seed^0x9e3779b97f4a7c15))
	var p Plan

	for i, name := range sellerNames {
		p.Sellers = append(p.Sellers, Seller{
			ID: int64(i + 1), Name: name,
			Rating: math.Round((4.1+r.Float64()*0.89)*100) / 100,
		})
	}

	for gi, g := range games {
		base := basePriceCents(g, now, r)
		for _, platform := range storesFor(g.Platforms, r) {
			// 1-4 different sellers per platform; distinct sellers keep
			// (product, seller, platform, region) unique.
			sellers := r.Perm(len(p.Sellers))[:1+r.IntN(4)]
			for _, si := range sellers {
				region := pickRegion(r)
				factor := region.factor * (0.84 + r.Float64()*0.28)
				if platform == "playstation" || platform == "xbox" || platform == "nintendo" {
					factor *= 1.08 // console keys are usually a bit pricier
				}
				keys := 2 + r.IntN(11)
				if r.Float64() < 0.05 {
					keys = 0
				}
				p.Offers = append(p.Offers, Offer{
					ID:         int64(len(p.Offers) + 1),
					ProductID:  int64(gi + 1),
					SellerID:   int64(si + 1),
					Platform:   platform,
					Region:     region.name,
					PriceCents: max(99, int(float64(base)*factor)),
					Keys:       keys,
				})
			}
		}
	}

	p.Deals = generateDeals(games, p.Offers, now, r)
	p.Banners = generateBanners(games)
	p.Blocks = HomepageBlocks()
	return p
}

// basePriceCents: newer games cost more, like on a real key marketplace.
func basePriceCents(g Game, now time.Time, r *rand.Rand) int {
	age := 6.0
	if t, err := time.Parse(time.DateOnly, g.ReleaseDate); err == nil {
		age = now.Sub(t).Hours() / 24 / 365
	}
	var lo, hi int
	switch {
	case age < 1:
		lo, hi = 4499, 6999
	case age < 3:
		lo, hi = 1999, 3999
	case age < 6:
		lo, hi = 899, 2499
	default:
		lo, hi = 399, 1499
	}
	return lo + r.IntN(hi-lo+1)
}

// storesFor turns platform families into the platforms keys are sold for.
// PC games are always on Steam and sometimes also on GOG or Epic.
func storesFor(families []string, r *rand.Rand) []string {
	var out []string
	for _, f := range families {
		switch f {
		case "pc":
			out = append(out, "steam")
			if r.Float64() < 0.3 {
				out = append(out, "gog")
			}
			if r.Float64() < 0.25 {
				out = append(out, "epic")
			}
		case "playstation", "xbox", "nintendo":
			out = append(out, f)
		}
	}
	return out
}

func pickRegion(r *rand.Rand) region {
	x := r.Float64()
	for _, reg := range regions {
		if x < reg.weight {
			return reg
		}
		x -= reg.weight
	}
	return regions[0]
}

var dealDiscounts = []int{10, 15, 20, 25, 30, 35, 40, 50, 60}

// generateDeals puts discounts on in-stock offers of popular games: one deal
// per game, a few ending within hours (flash deals), plus some already-expired
// deals so tests and the UI can prove expired deals are ignored.
func generateDeals(games []Game, offers []Offer, now time.Time, r *rand.Rand) []Deal {
	popular := make([]int, len(games))
	for i := range popular {
		popular[i] = i
	}
	sort.SliceStable(popular, func(a, b int) bool { return games[popular[a]].RatingCount > games[popular[b]].RatingCount })
	if len(popular) > 60 {
		popular = popular[:60]
	}

	byProduct := map[int64][]Offer{}
	for _, o := range offers {
		if o.Keys > 0 {
			byProduct[o.ProductID] = append(byProduct[o.ProductID], o)
		}
	}

	var deals []Deal
	for _, gi := range r.Perm(len(popular)) {
		candidates := byProduct[int64(popular[gi]+1)]
		if len(candidates) == 0 {
			continue
		}
		o := candidates[r.IntN(len(candidates))]
		d := Deal{OfferID: o.ID, DiscountPercent: dealDiscounts[r.IntN(len(dealDiscounts))]}
		switch {
		case len(deals) < 3: // expired
			d.StartsAt = now.Add(-5 * 24 * time.Hour)
			d.EndsAt = now.Add(-24 * time.Hour)
			d.Label = "Deal of the day"
		case len(deals) < 9: // flash deals, ending in a few hours
			d.StartsAt = now.Add(-time.Duration(r.IntN(6)+1) * time.Hour)
			d.EndsAt = now.Add(time.Duration(r.IntN(10)+2) * time.Hour)
			d.Label = "Flash deal"
		default:
			d.StartsAt = now.Add(-time.Duration(r.IntN(48)+1) * time.Hour)
			d.EndsAt = now.Add(time.Duration(r.IntN(96)+24) * time.Hour)
			d.Label = "Weekly deal"
		}
		deals = append(deals, d)
		if len(deals) == 27 {
			break
		}
	}
	return deals
}

func generateBanners(games []Game) []Banner {
	idx := make([]int, len(games))
	for i := range idx {
		idx[i] = i
	}
	sort.SliceStable(idx, func(a, b int) bool { return games[idx[a]].RatingCount > games[idx[b]].RatingCount })

	var banners []Banner
	for _, i := range idx {
		g := games[i]
		if len(g.ArtworkImageIDs) == 0 {
			continue
		}
		subtitle := "Instant digital delivery"
		if len(g.Genres) > 0 {
			subtitle = g.Genres[0] + " · Instant digital delivery"
		}
		banners = append(banners, Banner{
			Title: g.Name, Subtitle: subtitle,
			ImageURL: ImageURL("1080p", g.ArtworkImageIDs[0]),
			LinkURL:  "/product/" + g.Slug, CTALabel: "Shop now",
			Position: len(banners) + 1,
		})
		if len(banners) == 5 {
			break
		}
	}
	return banners
}

// HomepageBlocks is the default homepage layout stored in the content service.
func HomepageBlocks() []Block {
	return []Block{
		{1, "banner_carousel", "", `{}`},
		{2, "deals", "Deals ending soon", `{"limit": 8}`},
		{3, "best_sellers", "Best sellers", `{"limit": 12}`},
		{4, "product_rail", "New releases", `{"sort": "release_desc", "limit": 12}`},
		{5, "product_rail", "Top rated", `{"sort": "rating_desc", "limit": 12}`},
		{6, "product_rail", "Games under €10", `{"sort": "price_asc", "max_price_cents": 1000, "limit": 12}`},
	}
}
