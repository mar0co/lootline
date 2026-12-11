package api

import (
	"bytes"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"lootline/internal/platform/dbtest"
	"lootline/internal/platform/keycrypt"
)

// shopFixture is the catalog fixture plus accounts, orders and real
// (encrypted) keys:
//
//	offer 1  Witcher 3, steam, €20, 50% deal => €10   keys W3-STEAM-1, W3-STEAM-2
//	offer 2  Witcher 3, playstation, €15             key  W3-PSN-1
//	offer 3  Elden Ring, steam, €12                  key  ER-1  (the "last key")
//	offer 4  Sold Out Game                           no keys
type shopFixture struct {
	catalogFixture
	pool *pgxpool.Pool
}

func newShopFixture(t *testing.T) shopFixture {
	t.Helper()
	f := newCatalogFixture(t, witcherDeal, 200)
	pool := f.server.db
	// CASCADE also empties product_keys (it references order_items): refill below.
	dbtest.Exec(t, pool, `TRUNCATE users, sessions, orders, order_items, payments, product_keys RESTART IDENTITY CASCADE`)

	box, err := keycrypt.New(base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{7}, 32)))
	if err != nil {
		t.Fatal(err)
	}
	for _, k := range []struct {
		offer int
		code  string
	}{{1, "W3-STEAM-1"}, {1, "W3-STEAM-2"}, {2, "W3-PSN-1"}, {3, "ER-1"}} {
		dbtest.Exec(t, pool, `INSERT INTO product_keys (offer_id, code_ciphertext) VALUES ($1, $2)`, k.offer, box.Seal([]byte(k.code)))
	}

	f.server.keys = box
	f.server.payments = simulatedProvider{}
	f.server.reservationTTL = 15 * time.Minute
	f.server.initLimits()
	return shopFixture{catalogFixture: f, pool: pool}
}

// user creates an account and a logged-in session directly in the database
// (fast: no password hashing), returning the session cookie.
func (f shopFixture) user(t *testing.T, email string) *http.Cookie {
	t.Helper()
	var id int64
	if err := f.pool.QueryRow(t.Context(), `INSERT INTO users (email, password_hash) VALUES ($1, 'x') RETURNING id`, email).Scan(&id); err != nil {
		t.Fatal(err)
	}
	token := rand.Text()
	dbtest.Exec(t, f.pool, `INSERT INTO sessions (token_hash, user_id, expires_at) VALUES ($1, $2, now() + interval '1 day')`, hashToken(token), id)
	return &http.Cookie{Name: sessionCookie, Value: token}
}

// do sends a JSON request through the full router (middleware included).
func (f shopFixture) do(t *testing.T, method, path string, body any, cookie *http.Cookie) *httptest.ResponseRecorder {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			t.Fatal(err)
		}
	}
	req := httptest.NewRequest(method, path, &buf)
	req.Header.Set("Content-Type", "application/json")
	if cookie != nil {
		req.AddCookie(cookie)
	}
	rec := httptest.NewRecorder()
	f.server.routes().ServeHTTP(rec, req)
	return rec
}

func (f shopFixture) count(t *testing.T, sql string, args ...any) int {
	t.Helper()
	var n int
	if err := f.pool.QueryRow(t.Context(), sql, args...).Scan(&n); err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
	return n
}

func decode[T any](t *testing.T, rec *httptest.ResponseRecorder) T {
	t.Helper()
	var v T
	if err := json.Unmarshal(rec.Body.Bytes(), &v); err != nil {
		t.Fatalf("decode %q: %v", rec.Body.String(), err)
	}
	return v
}

type conflictBody struct {
	Error struct{ Code string } `json:"error"`
	Quote Quote                 `json:"quote"`
}

func errorCode(t *testing.T, rec *httptest.ResponseRecorder) string {
	return decode[conflictBody](t, rec).Error.Code
}

type orderReq struct {
	Items          []CartItem `json:"items"`
	IdempotencyKey string     `json:"idempotency_key"`
}

var idemCounter atomic.Int64 // atomic: some tests order from many goroutines at once

func order(items ...CartItem) orderReq {
	return orderReq{Items: items, IdempotencyKey: fmt.Sprintf("checkout-%d-%d", time.Now().UnixNano(), idemCounter.Add(1))}
}

func item(offer int64, qty, price int) CartItem {
	return CartItem{OfferID: offer, Quantity: qty, UnitPriceCents: price}
}

func pay(simulate string) map[string]string { return map[string]string{"simulate": simulate} }

// ---- quotes ----

func TestQuoteUsesServerPricesAndLiveDeals(t *testing.T) {
	f := newShopFixture(t)
	body := map[string]any{"items": []CartItem{{OfferID: 1, Quantity: 1}, {OfferID: 3, Quantity: 1}, {OfferID: 4, Quantity: 1}}}

	rec := f.do(t, "POST", "/api/cart/quote", body, nil) // guests can get quotes
	q := decode[Quote](t, rec)
	if rec.Code != 200 || q.Lines[0].UnitPriceCents != 1000 || q.Lines[0].DealLabel != "Flash deal" || q.Lines[1].UnitPriceCents != 1200 {
		t.Fatalf("quote %d: %+v", rec.Code, q)
	}
	if q.Lines[2].Status != "sold_out" || q.Purchasable {
		t.Fatalf("a sold-out line must make the cart unpurchasable: %+v", q)
	}

	f.fakeDeals.set("", 500) // deals service down: base prices, flagged
	q = decode[Quote](t, f.do(t, "POST", "/api/cart/quote", body, nil))
	if q.DealsAvailable || q.Lines[0].UnitPriceCents != 2000 || q.Lines[0].DiscountPercent != 0 {
		t.Fatalf("with deals down we must fall back to base prices: %+v", q)
	}
}

func TestQuoteRejectsBadCarts(t *testing.T) {
	f := newShopFixture(t)
	for _, items := range [][]CartItem{nil, {{OfferID: 1, Quantity: 0}}, {{OfferID: 1, Quantity: 11}}, {{OfferID: -1, Quantity: 1}}} {
		if rec := f.do(t, "POST", "/api/cart/quote", map[string]any{"items": items}, nil); rec.Code != 400 {
			t.Errorf("%+v: got %d, want 400", items, rec.Code)
		}
	}
}

// ---- price changes ----

func TestOrderIsRefusedWhenADealEndedSinceTheBuyerSawThePrice(t *testing.T) {
	f := newShopFixture(t)
	buyer := f.user(t, "ana@example.com")

	f.fakeDeals.set(`{"deals":[]}`, 200) // the 50% deal ends while the cart is open
	rec := f.do(t, "POST", "/api/orders", order(item(1, 1, 1000)), buyer)
	body := decode[conflictBody](t, rec)
	if rec.Code != 409 || body.Error.Code != "price_changed" || body.Quote.Lines[0].UnitPriceCents != 2000 {
		t.Fatalf("got %d %s", rec.Code, rec.Body)
	}
	if n := f.count(t, `SELECT count(*) FROM orders`); n != 0 {
		t.Fatalf("no order may be created at an unseen price, found %d", n)
	}
	if n := f.count(t, `SELECT count(*) FROM product_keys WHERE status <> 'available'`); n != 0 {
		t.Fatalf("no keys may be reserved, found %d", n)
	}

	// The buyer confirms the new price: now it goes through, at €20.
	rec = f.do(t, "POST", "/api/orders", order(item(1, 1, 2000)), buyer)
	if o := decode[Order](t, rec); rec.Code != 201 || o.TotalCents != 2000 || o.Status != "pending" {
		t.Fatalf("got %d %s", rec.Code, rec.Body)
	}
}

func TestDealsServiceDownAtCheckoutMeansNoUncheckedDiscount(t *testing.T) {
	f := newShopFixture(t)
	buyer := f.user(t, "ana@example.com")

	f.fakeDeals.set("", 503)
	rec := f.do(t, "POST", "/api/orders", order(item(1, 1, 1000)), buyer)
	body := decode[conflictBody](t, rec)
	if rec.Code != 409 || body.Error.Code != "price_changed" || body.Quote.DealsAvailable || body.Quote.Lines[0].UnitPriceCents != 2000 {
		t.Fatalf("got %d %s", rec.Code, rec.Body)
	}
}

func TestLockedPriceSurvivesTheDealEndingDuringPayment(t *testing.T) {
	f := newShopFixture(t)
	buyer := f.user(t, "ana@example.com")

	o := decode[Order](t, f.do(t, "POST", "/api/orders", order(item(1, 1, 1000)), buyer))
	f.fakeDeals.set(`{"deals":[]}`, 200) // deal ends after the order was placed

	rec := f.do(t, "POST", fmt.Sprintf("/api/orders/%d/pay", o.ID), pay("approve"), buyer)
	paid := decode[Order](t, rec)
	if rec.Code != 200 || paid.Status != "paid" || paid.TotalCents != 1000 {
		t.Fatalf("got %d %s", rec.Code, rec.Body)
	}
	if it := paid.Items[0]; it.UnitPriceCents != 1000 || it.OriginalPriceCents != 2000 || it.DealLabel == nil || *it.DealLabel != "Flash deal" {
		t.Fatalf("the order must remember the price and deal it was placed with: %+v", it)
	}
	if n := f.count(t, `SELECT amount_cents FROM payments WHERE order_id = $1 AND status = 'approved'`, o.ID); n != 1000 {
		t.Fatalf("charged %d cents, want the locked 1000", n)
	}
}

// ---- stock and concurrency ----

func TestOnlyOneOf50BuyersGetsTheLastKey(t *testing.T) {
	f := newShopFixture(t)
	const buyers = 50
	cookies := make([]*http.Cookie, buyers)
	for i := range cookies {
		cookies[i] = f.user(t, fmt.Sprintf("buyer%d@example.com", i))
	}

	codes := make(chan int, buyers)
	start := make(chan struct{})
	for i := range buyers {
		go func() {
			<-start // all goroutines fire at once
			rec := f.do(t, "POST", "/api/orders", order(item(3, 1, 1200)), cookies[i])
			if rec.Code == 409 && errorCode(t, rec) != "out_of_stock" {
				t.Errorf("unexpected conflict: %s", rec.Body)
			}
			codes <- rec.Code
		}()
	}
	close(start)

	got := map[int]int{}
	for range buyers {
		got[<-codes]++
	}
	if got[201] != 1 || got[409] != buyers-1 {
		t.Fatalf("want exactly one 201 and %d 409s, got %v", buyers-1, got)
	}
	if n := f.count(t, `SELECT count(*) FROM orders`); n != 1 {
		t.Fatalf("losing buyers must not leave orders behind, found %d", n)
	}
	if n := f.count(t, `SELECT count(*) FROM product_keys WHERE offer_id = 3 AND status = 'reserved'`); n != 1 {
		t.Fatalf("the key must be reserved exactly once, got %d", n)
	}
}

func TestOrderingMoreThanInStockIsRefused(t *testing.T) {
	f := newShopFixture(t)
	buyer := f.user(t, "ana@example.com")
	rec := f.do(t, "POST", "/api/orders", order(item(2, 2, 1500)), buyer)
	body := decode[conflictBody](t, rec)
	if rec.Code != 409 || body.Error.Code != "out_of_stock" || body.Quote.Lines[0].Status != "insufficient_stock" || body.Quote.Lines[0].Available != 1 {
		t.Fatalf("got %d %s", rec.Code, rec.Body)
	}
}

func TestSameCheckoutSubmittedTwiceCreatesOneOrder(t *testing.T) {
	f := newShopFixture(t)
	buyer := f.user(t, "ana@example.com")
	req := order(item(1, 2, 1000))

	first := f.do(t, "POST", "/api/orders", req, buyer)
	second := f.do(t, "POST", "/api/orders", req, buyer)
	a, b := decode[Order](t, first), decode[Order](t, second)
	if first.Code != 201 || second.Code != 200 || a.ID != b.ID {
		t.Fatalf("got %d/%d, orders %d/%d", first.Code, second.Code, a.ID, b.ID)
	}
	if n := f.count(t, `SELECT count(*) FROM product_keys WHERE status = 'reserved'`); n != 2 {
		t.Fatalf("reserved %d keys, want 2", n)
	}
}

// ---- payment ----

func TestFailedPaymentsKeepTheOrderRetryable(t *testing.T) {
	f := newShopFixture(t)
	buyer := f.user(t, "ana@example.com")
	o := decode[Order](t, f.do(t, "POST", "/api/orders", order(item(1, 2, 1000)), buyer))
	payURL := fmt.Sprintf("/api/orders/%d/pay", o.ID)

	if rec := f.do(t, "POST", payURL, pay("decline"), buyer); rec.Code != 402 || errorCode(t, rec) != "payment_declined" {
		t.Fatalf("decline: %d %s", rec.Code, rec.Body)
	}
	if rec := f.do(t, "POST", payURL, pay("error"), buyer); rec.Code != 502 || errorCode(t, rec) != "payment_error" {
		t.Fatalf("provider error: %d %s", rec.Code, rec.Body)
	}
	// Nothing was sold and the keys are still held for this buyer.
	if n := f.count(t, `SELECT count(*) FROM product_keys WHERE status = 'reserved'`); n != 2 {
		t.Fatalf("keys must stay reserved after a failed payment, got %d", n)
	}
	if got := decode[Order](t, f.do(t, "GET", fmt.Sprintf("/api/orders/%d", o.ID), nil, buyer)); got.Status != "pending" || len(got.Items[0].Keys) != 0 {
		t.Fatalf("unpaid order must stay pending and show no keys: %+v", got)
	}

	rec := f.do(t, "POST", payURL, pay("approve"), buyer)
	paid := decode[Order](t, rec)
	if rec.Code != 200 || paid.Status != "paid" || fmt.Sprint(paid.Items[0].Keys) != "[W3-STEAM-1 W3-STEAM-2]" {
		t.Fatalf("got %d %s", rec.Code, rec.Body)
	}
	if n := f.count(t, `SELECT count(*) FROM product_keys WHERE status = 'sold' AND sold_at IS NOT NULL`); n != 2 {
		t.Fatalf("want 2 sold keys with sold_at, got %d", n)
	}
	if n := f.count(t, `SELECT count(*) FROM payments WHERE order_id = $1`, o.ID); n != 3 {
		t.Fatalf("every attempt is recorded: want 3 payments, got %d", n)
	}
}

func TestPayingTwiceAtOnceChargesOnce(t *testing.T) {
	f := newShopFixture(t)
	buyer := f.user(t, "ana@example.com")
	o := decode[Order](t, f.do(t, "POST", "/api/orders", order(item(1, 1, 1000)), buyer))

	const clicks = 10
	codes := make(chan int, clicks)
	for range clicks {
		go func() { codes <- f.do(t, "POST", fmt.Sprintf("/api/orders/%d/pay", o.ID), pay("approve"), buyer).Code }()
	}
	for range clicks {
		if c := <-codes; c != 200 {
			t.Errorf("every click should see the paid order, got %d", c)
		}
	}
	if n := f.count(t, `SELECT count(*) FROM payments WHERE status = 'approved'`); n != 1 {
		t.Fatalf("charged %d times, want once", n)
	}
}

func TestExpiredReservationGoesBackOnSale(t *testing.T) {
	f := newShopFixture(t)
	slow, quick := f.user(t, "slow@example.com"), f.user(t, "quick@example.com")

	abandoned := decode[Order](t, f.do(t, "POST", "/api/orders", order(item(3, 1, 1200)), slow))
	// Fast-forward: the slow buyer's 15 minutes are up.
	dbtest.Exec(t, f.pool, `UPDATE orders SET expires_at = now() - interval '1 minute'`)
	dbtest.Exec(t, f.pool, `UPDATE product_keys SET reserved_until = now() - interval '1 minute' WHERE status = 'reserved'`)

	// The last key counts as in stock again, and another buyer can take it.
	if p := decode[ProductDetail](t, f.do(t, "GET", "/api/products/elden-ring", nil, nil)); p.Offers[0].Stock != 1 {
		t.Fatalf("expired reservation should be back in stock: %+v", p.Offers)
	}
	taken := decode[Order](t, f.do(t, "POST", "/api/orders", order(item(3, 1, 1200)), quick))
	if taken.Status != "pending" {
		t.Fatalf("second buyer should get the key: %+v", taken)
	}

	// The slow buyer comes back and tries to pay: too late, and no charge.
	rec := f.do(t, "POST", fmt.Sprintf("/api/orders/%d/pay", abandoned.ID), pay("approve"), slow)
	if rec.Code != 410 || errorCode(t, rec) != "order_expired" {
		t.Fatalf("got %d %s", rec.Code, rec.Body)
	}
	if n := f.count(t, `SELECT count(*) FROM payments WHERE order_id = $1`, abandoned.ID); n != 0 {
		t.Fatalf("an expired order must not be charged")
	}

	rec = f.do(t, "POST", fmt.Sprintf("/api/orders/%d/pay", taken.ID), pay("approve"), quick)
	if got := decode[Order](t, rec); rec.Code != 200 || got.Items[0].Keys[0] != "ER-1" {
		t.Fatalf("got %d %s", rec.Code, rec.Body)
	}
	list := decode[struct{ Orders []Order }](t, f.do(t, "GET", "/api/orders", nil, slow))
	if list.Orders[0].Status != "expired" {
		t.Fatalf("the abandoned order should show as expired: %+v", list.Orders[0])
	}
}

// ---- access ----

func TestOrdersArePrivate(t *testing.T) {
	f := newShopFixture(t)
	owner, other := f.user(t, "owner@example.com"), f.user(t, "other@example.com")
	o := decode[Order](t, f.do(t, "POST", "/api/orders", order(item(3, 1, 1200)), owner))
	f.do(t, "POST", fmt.Sprintf("/api/orders/%d/pay", o.ID), pay("approve"), owner)

	if rec := f.do(t, "GET", fmt.Sprintf("/api/orders/%d", o.ID), nil, other); rec.Code != 404 {
		t.Fatalf("another user's order must look missing, got %d", rec.Code)
	}
	if rec := f.do(t, "POST", fmt.Sprintf("/api/orders/%d/pay", o.ID), pay("approve"), other); rec.Code != 404 {
		t.Fatalf("got %d", rec.Code)
	}
	if list := decode[struct{ Orders []Order }](t, f.do(t, "GET", "/api/orders", nil, other)); len(list.Orders) != 0 {
		t.Fatalf("other user sees orders: %+v", list.Orders)
	}
	for _, path := range []string{"/api/orders", fmt.Sprintf("/api/orders/%d", o.ID)} {
		if rec := f.do(t, "GET", path, nil, nil); rec.Code != 401 {
			t.Errorf("%s without login: got %d, want 401", path, rec.Code)
		}
	}
	if rec := f.do(t, "POST", "/api/orders", order(item(1, 1, 1000)), nil); rec.Code != 401 {
		t.Errorf("ordering without login: got %d, want 401", rec.Code)
	}
}
