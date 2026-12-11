package api

import (
	"fmt"
	"net/http"
	"sync"
	"testing"
)

// 40 buyers fight over 11 keys, all at once: ordering, failing to pay, paying,
// paying again. Whatever order things happen in, nothing may be sold twice,
// lost, charged twice or charged wrongly.
func TestNoKeyOrMoneyIsLostInARush(t *testing.T) {
	f := newShopFixture(t)
	f.addKeys(t, 1, 8) // offer 1 now has 10 keys, sold two at a time; offer 3 has 1
	buyers := make([]*http.Cookie, 40)
	for i := range buyers {
		buyers[i] = f.user(t, fmt.Sprintf("buyer%d@example.com", i))
	}

	var wg sync.WaitGroup
	for i, buyer := range buyers {
		wg.Go(func() {
			cart := item(1, 2, 1000)
			if i%2 == 1 {
				cart = item(3, 1, 1200)
			}
			rec := f.do(t, "POST", "/api/orders", order(cart), buyer)
			if rec.Code == 409 {
				return // sold out: what most of them should see
			}
			if rec.Code != 201 {
				t.Errorf("order: %d %s", rec.Code, rec.Body)
				return
			}
			path := fmt.Sprintf("/api/orders/%d/pay", decode[Order](t, rec).ID)
			for _, attempt := range []struct {
				outcome string
				want    int
			}{{"decline", 402}, {"approve", 200}, {"approve", 200}} {
				if rec := f.do(t, "POST", path, pay(attempt.outcome), buyer); rec.Code != attempt.want {
					t.Errorf("pay %s: %d %s", attempt.outcome, rec.Code, rec.Body)
				}
			}
		})
	}
	wg.Wait()

	for _, check := range []struct {
		what string
		want int
		sql  string
	}{
		{"paid orders", 6, `SELECT count(*) FROM orders WHERE status = 'paid'`},
		{"keys sold of the two offers", 11, `SELECT count(*) FROM product_keys WHERE status = 'sold' AND offer_id IN (1, 3)`},
		{"keys stuck as reserved", 0, `SELECT count(*) FROM product_keys WHERE status = 'reserved'`},
		{"order lines without exactly the keys bought", 0, `SELECT count(*) FROM order_items i WHERE i.quantity <>
			(SELECT count(*) FROM product_keys k WHERE k.order_item_id = i.id AND k.offer_id = i.offer_id AND k.status = 'sold')`},
		{"orders not charged exactly once, for their total", 0, `SELECT count(*) FROM orders o WHERE 1 <>
			(SELECT count(*) FROM payments p WHERE p.order_id = o.id AND p.status = 'approved' AND p.amount_cents = o.total_cents)`},
		{"totals that differ from their items", 0, `SELECT count(*) FROM orders o WHERE o.total_cents <>
			(SELECT sum(i.unit_price_cents * i.quantity) FROM order_items i WHERE i.order_id = o.id)`},
	} {
		if got := f.count(t, check.sql); got != check.want {
			t.Errorf("%s: %d, want %d", check.what, got, check.want)
		}
	}
}

// The same checkout attempt sent again with another cart gets the first order
// back. It must never change what was ordered.
func TestResendingACheckoutCannotSwapTheCart(t *testing.T) {
	f := newShopFixture(t)
	buyer := f.user(t, "ana@example.com")
	req := order(item(1, 1, 1000))
	first := decode[Order](t, f.do(t, "POST", "/api/orders", req, buyer))

	req.Items = []CartItem{item(3, 1, 1200)}
	rec := f.do(t, "POST", "/api/orders", req, buyer)
	again := decode[Order](t, rec)
	if rec.Code != 200 || again.ID != first.ID || again.TotalCents != first.TotalCents || again.Items[0].OfferID != 1 {
		t.Fatalf("got %d %+v, want the first order %+v", rec.Code, again, first)
	}
	if n := f.count(t, `SELECT count(*) FROM orders`); n != 1 {
		t.Fatalf("%d orders, want 1", n)
	}
}
