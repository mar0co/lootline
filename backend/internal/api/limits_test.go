package api

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"lootline/internal/platform/dbtest"
)

// These tests come from a security review: each one reproduces a way that one
// visitor could crash, freeze or empty the shop, and checks that it no longer works.

// login tries to log in from the given IP address and returns the status code.
func (f shopFixture) login(t *testing.T, ip, email, password string) int {
	t.Helper()
	body, _ := json.Marshal(credentials{Email: email, Password: password})
	req := httptest.NewRequest("POST", "/api/auth/login", bytes.NewReader(body))
	req.Header.Set("X-Real-IP", ip)
	rec := httptest.NewRecorder()
	f.server.routes().ServeHTTP(rec, req)
	return rec.Code
}

// addKeys puts n more keys of an offer on sale.
func (f shopFixture) addKeys(t *testing.T, offer, n int) {
	t.Helper()
	code := f.server.keys.Seal([]byte("EXTRA-KEY"))
	dbtest.Exec(t, f.pool, `INSERT INTO product_keys (offer_id, code_ciphertext) SELECT $1, $2 FROM generate_series(1, $3)`, offer, code, n)
}

// ---- crashing: memory ----

func TestHugeLoginEmailsAreNotKeptInMemory(t *testing.T) {
	f := newShopFixture(t)
	for i := range 20 {
		if code := f.login(t, "203.0.113.1", fmt.Sprint(i, strings.Repeat("a", 10_000)), "guess"); code != 401 {
			t.Fatalf("got %d, want an ordinary 401", code)
		}
	}
	if n := len(f.server.loginLimit.hits) + len(f.server.loginEmailLimit.hits); n != 0 {
		t.Fatalf("%d huge emails kept in memory", n)
	}
	if code := f.login(t, "203.0.113.1", strings.Repeat("a", 200_000), "guess"); code != 400 {
		t.Fatalf("an oversized request must be refused, got %d", code)
	}
}

func TestLimiterForgetsOldVisitors(t *testing.T) {
	l := newLimiter(5, time.Minute)
	now := time.Unix(0, 0)
	l.now = func() time.Time { return now }
	for i := range maxKeys {
		l.allow(fmt.Sprint("old", i))
	}
	now = now.Add(2 * time.Minute)
	l.allow("new")
	if len(l.hits) != 1 {
		t.Fatalf("%d visitors remembered, want only the new one", len(l.hits))
	}
}

// ---- freezing: database connections ----

func TestSameOrderSentManyTimesAtOnce(t *testing.T) {
	f := newShopFixture(t)
	buyer, req := f.user(t, "ana@example.com"), order(item(1, 1, 1000))
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second) // it used to hang forever
	defer cancel()

	var wg sync.WaitGroup
	for range 30 {
		wg.Go(func() {
			body, _ := json.Marshal(req)
			r := httptest.NewRequest("POST", "/api/orders", bytes.NewReader(body)).WithContext(ctx)
			r.AddCookie(buyer)
			rec := httptest.NewRecorder()
			f.server.routes().ServeHTTP(rec, r)
			if rec.Code != 200 && rec.Code != 201 {
				t.Errorf("got %d %s", rec.Code, rec.Body)
			}
		})
	}
	wg.Wait()
	if n := f.count(t, `SELECT count(*) FROM orders`); n != 1 {
		t.Fatalf("%d orders, want 1", n)
	}
}

// Several copies of the API would not share the in-memory lock, so the
// database code must not freeze without it either.
func TestSameOrderAtOnceWithoutTheInMemoryLock(t *testing.T) {
	f := newShopFixture(t)
	f.user(t, "ana@example.com")
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	q, err := f.server.buildQuote(ctx, []CartItem{item(1, 1, 1000)}, nil, true)
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for range 30 {
		wg.Go(func() {
			if _, err := f.server.placeOrder(ctx, 1, "the-same-key", q); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
}

func TestSlowPaymentsDoNotHoldUpOtherVisitors(t *testing.T) {
	f := newShopFixture(t)
	f.addKeys(t, 1, 20)
	f.server.payments = simulatedProvider{delay: 250 * time.Millisecond}
	type checkout struct {
		buyer *http.Cookie
		path  string
	}
	var ready []checkout
	for i := range 12 { // more payments at once than there are database connections
		buyer := f.user(t, fmt.Sprintf("buyer%d@example.com", i))
		o := decode[Order](t, f.do(t, "POST", "/api/orders", order(item(1, 1, 1000)), buyer))
		ready = append(ready, checkout{buyer, fmt.Sprintf("/api/orders/%d/pay", o.ID)})
	}
	var wg sync.WaitGroup
	for _, c := range ready {
		wg.Go(func() {
			if rec := f.do(t, "POST", c.path, pay("decline"), c.buyer); rec.Code != 402 {
				t.Errorf("pay: %d %s", rec.Code, rec.Body)
			}
		})
	}
	time.Sleep(100 * time.Millisecond) // the payments are under way
	if used := f.pool.Stat().AcquiredConns(); int(used) > cap(f.server.paySlots) {
		t.Errorf("payments hold %d database connections, want at most %d", used, cap(f.server.paySlots))
	}
	if code := f.get(t, "/api/products", nil); code != 200 {
		t.Errorf("another visitor got %d", code)
	}
	wg.Wait()
}

func TestOneAccountWaitsItsTurn(t *testing.T) {
	var l userLocks
	unlock, err := l.lock(t.Context(), 7)
	if err != nil {
		t.Fatal(err)
	}
	if other, err := l.lock(t.Context(), 8); err != nil {
		t.Fatal("a different account must not wait")
	} else {
		other()
	}
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Millisecond)
	defer cancel()
	if _, err := l.lock(ctx, 7); err == nil {
		t.Fatal("the same account got in twice")
	}
	unlock()
	if again, err := l.lock(t.Context(), 7); err != nil {
		t.Fatal("the lock was not released")
	} else {
		again()
	}
	if len(l.m) != 0 {
		t.Fatalf("%d locks left in memory", len(l.m))
	}
}

func TestRequestsHaveATimeLimit(t *testing.T) {
	rec := httptest.NewRecorder()
	withTimeout(10*time.Millisecond, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
			w.WriteHeader(503)
		case <-time.After(5 * time.Second):
			t.Error("still running")
		}
	})).ServeHTTP(rec, httptest.NewRequest("GET", "/", nil))
	if rec.Code != 503 {
		t.Fatalf("got %d", rec.Code)
	}
}

// ---- emptying the shop ----

func TestOldestUnpaidOrderMakesRoomForANewOne(t *testing.T) {
	f := newShopFixture(t)
	f.addKeys(t, 1, 10)
	buyer := f.user(t, "ana@example.com")
	for range maxPendingOrders + 2 {
		if rec := f.do(t, "POST", "/api/orders", order(item(1, 1, 1000)), buyer); rec.Code != 201 {
			t.Fatalf("order: %d %s", rec.Code, rec.Body)
		}
	}
	if n := f.count(t, `SELECT count(*) FROM product_keys WHERE status = 'reserved'`); n != maxPendingOrders {
		t.Fatalf("%d keys held, want %d", n, maxPendingOrders)
	}
	// The two oldest gave up their keys; the newest three can still be paid.
	for id := 1; id <= maxPendingOrders+2; id++ {
		want := 200
		if id <= 2 {
			want = 410
		}
		if rec := f.do(t, "POST", fmt.Sprintf("/api/orders/%d/pay", id), pay("approve"), buyer); rec.Code != want {
			t.Errorf("paying order %d: got %d, want %d", id, rec.Code, want)
		}
	}
}

func TestDailyKeyLimitPerAccount(t *testing.T) {
	f := newShopFixture(t)
	f.addKeys(t, 1, 50)
	buyer := f.user(t, "ana@example.com")
	for range maxKeysPerDay / 10 {
		o := decode[Order](t, f.do(t, "POST", "/api/orders", order(item(1, 10, 1000)), buyer))
		if rec := f.do(t, "POST", fmt.Sprintf("/api/orders/%d/pay", o.ID), pay("approve"), buyer); rec.Code != 200 {
			t.Fatalf("pay: %d %s", rec.Code, rec.Body)
		}
	}
	rec := f.do(t, "POST", "/api/orders", order(item(1, 1, 1000)), buyer)
	if rec.Code != 429 || errorCode(t, rec) != "daily_limit" {
		t.Fatalf("got %d %s", rec.Code, rec.Body)
	}
	if rec := f.do(t, "POST", "/api/orders", order(item(1, 1, 1000)), f.user(t, "bob@example.com")); rec.Code != 201 {
		t.Fatalf("someone else can still buy: got %d", rec.Code)
	}
	dbtest.Exec(t, f.pool, `UPDATE orders SET created_at = now() - interval '25 hours'`)
	if rec := f.do(t, "POST", "/api/orders", order(item(1, 1, 1000)), buyer); rec.Code != 201 {
		t.Fatalf("the limit ends after a day: got %d", rec.Code)
	}
}

// ---- login limits ----

func TestFailingLoginsDoNotLockTheOwnerOut(t *testing.T) {
	f := newShopFixture(t)
	f.do(t, "POST", "/api/auth/register", credentials{"ana@example.com", "correct horse"}, nil)
	for range 60 {
		f.login(t, "203.0.113.66", "ana@example.com", "guess")
	}
	if code := f.login(t, "203.0.113.66", "ana@example.com", "correct horse"); code != 429 {
		t.Fatalf("the attacker should be blocked, got %d", code)
	}
	if code := f.login(t, "198.51.100.5", "ana@example.com", "correct horse"); code != 200 {
		t.Fatalf("the owner is locked out: got %d", code)
	}
}

func TestGuessingFromManyAddressesIsStillLimited(t *testing.T) {
	f := newShopFixture(t)
	blocked := false
	for i := range 101 {
		blocked = f.login(t, fmt.Sprintf("203.0.113.%d", i), "ana@example.com", "guess") == 429
	}
	if !blocked {
		t.Fatal("100 addresses guessing one password were never blocked")
	}
}

func TestVisitorAddress(t *testing.T) {
	for header, want := range map[string]string{
		"203.0.113.7":            "203.0.113.7",
		"::ffff:203.0.113.7":     "203.0.113.7",
		"2001:db8:1:2:3:4:5:6":   "2001:db8:1:2::/64",
		"2001:db8:1:2:ffff::1":   "2001:db8:1:2::/64", // same home, another address
		"2001:db8:1:3::1":        "2001:db8:1:3::/64",
		"fe80::1%eth0":           "fe80::/64",
		"not an address, at all": "not an address, at all",
	} {
		req := httptest.NewRequest("GET", "/", nil)
		req.Header.Set("X-Real-IP", header)
		if got := clientIP(req); got != want {
			t.Errorf("%s: got %s, want %s", header, got, want)
		}
	}
}

func TestLoginClearsExpiredSessions(t *testing.T) {
	f := newShopFixture(t)
	f.user(t, "old@example.com")
	dbtest.Exec(t, f.pool, `UPDATE sessions SET expires_at = now() - interval '1 minute'`)
	f.do(t, "POST", "/api/auth/register", credentials{"ana@example.com", "correct horse"}, nil)
	if n := f.count(t, `SELECT count(*) FROM sessions`); n != 1 {
		t.Fatalf("%d sessions stored, want only the new one", n)
	}
}

// ---- odd input ----

func TestUnstorableTextIsABadRequest(t *testing.T) {
	f := newShopFixture(t)
	for _, path := range []string{"/api/products?q=%00", "/api/products?q=%ff", "/api/products?platform=%00", "/api/products/%00"} {
		if code := f.get(t, path, nil); code != 400 {
			t.Errorf("%s: got %d, want 400", path, code)
		}
	}
	if code := f.login(t, "203.0.113.1", "a\x00b@example.com", "guess"); code != 400 {
		t.Errorf("login: got %d, want 400", code)
	}
	if rec := f.do(t, "POST", "/api/orders", orderReq{[]CartItem{item(1, 1, 1000)}, "key-\x00-key"}, f.user(t, "ana@example.com")); rec.Code != 400 {
		t.Errorf("order: got %d, want 400", rec.Code)
	}
}
