package api

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"lootline/internal/platform/httpx"
)

// The buying flow, and the rules that keep it honest:
//
//   - Prices are never taken from the browser. The cart holds offer ids and
//     quantities; the server quotes them (base price from our database, deals
//     from the deals service) every time.
//   - The browser sends back the prices it showed the buyer. If the server's
//     price differs (a deal ended, the deals service is down), the order is
//     refused with the new quote, so nobody pays a price they haven't seen.
//   - Placing an order locks each unit price and reserves real keys for
//     reservationTTL, in one transaction. Reserving uses
//     SELECT ... FOR UPDATE SKIP LOCKED, so two buyers can never get the same key.
//   - Payment charges the locked total. A declined or failed payment changes
//     nothing: the order stays pending and can be retried until it expires.
//   - After expiry the keys count as available again (see keyIsAvailable), so
//     an abandoned checkout never takes stock off the shelf for long.

// keyIsAvailable is the single definition of "this key can be sold": free, or
// reserved by an order whose time ran out. Used by stock counts and reservations.
const keyIsAvailable = `(k.status = 'available' OR (k.status = 'reserved' AND k.reserved_until < now()))`

const (
	maxCartLines = 20
	maxQuantity  = 10

	// Keys are free in this demo, so without these one visitor could hold or
	// "buy" the whole stock.
	maxPendingOrders = 3
	maxKeysPerDay    = 20
)

type CartItem struct {
	OfferID        int64 `json:"offer_id"`
	Quantity       int   `json:"quantity"`
	UnitPriceCents int   `json:"unit_price_cents,omitempty"` // orders only: the price the buyer was shown
}

type QuoteLine struct {
	OfferID            int64      `json:"offer_id"`
	Status             string     `json:"status"` // ok | insufficient_stock | sold_out | unavailable
	Quantity           int        `json:"quantity"`
	Available          int        `json:"available"`
	ProductSlug        string     `json:"product_slug"`
	ProductName        string     `json:"product_name"`
	CoverURL           string     `json:"cover_url"`
	SellerName         string     `json:"seller_name"`
	Platform           string     `json:"platform"`
	Region             string     `json:"region"`
	UnitPriceCents     int        `json:"unit_price_cents"`
	OriginalPriceCents int        `json:"original_price_cents"`
	DiscountPercent    int        `json:"discount_percent"`
	DealLabel          string     `json:"deal_label,omitempty"`
	DealEndsAt         *time.Time `json:"deal_ends_at,omitempty"`
	dealID             int64
}

type Quote struct {
	Lines          []QuoteLine `json:"lines"`
	TotalCents     int         `json:"total_cents"`
	DealsAvailable bool        `json:"deals_available"`
	Purchasable    bool        `json:"purchasable"` // every line in stock
}

// normalizeCart validates the items and merges repeated offers into one line.
func normalizeCart(items []CartItem) ([]CartItem, error) {
	if len(items) == 0 || len(items) > maxCartLines {
		return nil, errors.New("the cart must have 1 to 20 items")
	}
	out := make([]CartItem, 0, len(items))
	index := map[int64]int{}
	for _, it := range items {
		if it.OfferID <= 0 || it.Quantity < 1 || it.Quantity > maxQuantity || it.UnitPriceCents < 0 {
			return nil, errors.New("each item needs a valid offer_id and a quantity of 1 to 10")
		}
		if i, dup := index[it.OfferID]; dup {
			out[i].Quantity = min(maxQuantity, out[i].Quantity+it.Quantity)
			continue
		}
		index[it.OfferID] = len(out)
		out = append(out, it)
	}
	return out, nil
}

// buildQuote prices the cart right now: base prices and stock from our
// database, discounts from the deals set.
func (s *Server) buildQuote(ctx context.Context, items []CartItem, deals DealSet, dealsOK bool) (Quote, error) {
	ids := make([]int64, len(items))
	for i, it := range items {
		ids[i] = it.OfferID
	}
	rows, err := s.db.Query(ctx, `
		SELECT o.id, p.slug, p.name, COALESCE(p.cover_url, ''), s.name, o.platform, o.region, o.price_cents,
		       (SELECT count(*) FROM product_keys k WHERE k.offer_id = o.id AND `+keyIsAvailable+`)
		FROM offers o
		JOIN products p ON p.id = o.product_id
		JOIN sellers s ON s.id = o.seller_id
		WHERE o.id = ANY($1)`, ids)
	if err != nil {
		return Quote{}, err
	}
	found := map[int64]QuoteLine{}
	for rows.Next() {
		var l QuoteLine
		var base int
		if err := rows.Scan(&l.OfferID, &l.ProductSlug, &l.ProductName, &l.CoverURL, &l.SellerName,
			&l.Platform, &l.Region, &base, &l.Available); err != nil {
			return Quote{}, err
		}
		l.OriginalPriceCents, l.UnitPriceCents = base, base
		if d, ok := deals[l.OfferID]; ok {
			l.DiscountPercent = d.DiscountPercent
			l.UnitPriceCents = DiscountedCents(base, d.DiscountPercent)
			l.DealLabel, l.dealID = d.Label, d.ID
			ends := d.EndsAt
			l.DealEndsAt = &ends
		}
		found[l.OfferID] = l
	}
	if err := rows.Err(); err != nil {
		return Quote{}, err
	}

	q := Quote{Lines: make([]QuoteLine, 0, len(items)), DealsAvailable: dealsOK, Purchasable: true}
	for _, it := range items {
		l, ok := found[it.OfferID]
		l.OfferID, l.Quantity = it.OfferID, it.Quantity
		switch {
		case !ok:
			l.Status = "unavailable" // offer no longer exists
		case l.Available == 0:
			l.Status = "sold_out"
		case l.Available < it.Quantity:
			l.Status = "insufficient_stock"
		default:
			l.Status = "ok"
		}
		if l.Status != "ok" {
			q.Purchasable = false
		}
		q.TotalCents += l.UnitPriceCents * l.Quantity
		q.Lines = append(q.Lines, l)
	}
	return q, nil
}

func (s *Server) handleQuote(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Items []CartItem `json:"items"`
	}
	if err := httpx.DecodeJSON(w, r, &body); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	items, err := normalizeCart(body.Items)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "bad_cart", err.Error())
		return
	}
	deals, dealsOK := s.activeDeals(r.Context())
	q, err := s.buildQuote(r.Context(), items, deals, dealsOK)
	if err != nil {
		s.serverError(w, "quote", err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, q)
}

// conflict is a 409 that carries the fresh quote, so the cart can show the
// buyer exactly what changed.
func writeConflict(w http.ResponseWriter, code, message string, q Quote) {
	httpx.WriteJSON(w, http.StatusConflict, map[string]any{
		"error": map[string]string{"code": code, "message": message},
		"quote": q,
	})
}

var (
	errOutOfStock = errors.New("out of stock")
	errDailyLimit = errors.New("daily limit")
)

func (s *Server) handleCreateOrder(w http.ResponseWriter, r *http.Request, u User) {
	var body struct {
		Items          []CartItem `json:"items"`
		IdempotencyKey string     `json:"idempotency_key"`
	}
	if err := httpx.DecodeJSON(w, r, &body); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	items, err := normalizeCart(body.Items)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "bad_cart", err.Error())
		return
	}
	if n := len(body.IdempotencyKey); n < 8 || n > 100 {
		httpx.WriteError(w, http.StatusBadRequest, "bad_request", "idempotency_key must be 8 to 100 characters")
		return
	}
	ctx := r.Context()
	if !s.orderLimit.allow(strconv.FormatInt(u.ID, 10)) {
		httpx.WriteError(w, http.StatusTooManyRequests, "rate_limited", "Too many orders in a short time. Wait a few minutes and try again.")
		return
	}
	unlock, err := s.checkout.lock(ctx, u.ID)
	if err != nil {
		s.serverError(w, "create order: wait", err)
		return
	}
	defer unlock()

	// Same checkout attempt sent twice (double click, network retry): same order.
	if id, ok, err := s.orderByIdempotencyKey(ctx, u.ID, body.IdempotencyKey); err != nil {
		s.serverError(w, "create order: lookup", err)
		return
	} else if ok {
		s.writeOrder(r.Context(), w, http.StatusOK, u.ID, id)
		return
	}

	deals, dealsOK := s.activeDeals(ctx)
	q, err := s.buildQuote(ctx, items, deals, dealsOK)
	if err != nil {
		s.serverError(w, "create order: quote", err)
		return
	}
	if !q.Purchasable {
		writeConflict(w, "out_of_stock", "Some items are no longer available in that quantity.", q)
		return
	}
	for i, l := range q.Lines {
		if items[i].UnitPriceCents != l.UnitPriceCents {
			writeConflict(w, "price_changed", "Prices have changed since you last saw them. Please review your cart.", q)
			return
		}
	}

	id, err := s.placeOrder(ctx, u.ID, body.IdempotencyKey, q)
	if errors.Is(err, errOutOfStock) {
		// Someone bought the last keys between our quote and our reservation.
		if fresh, qerr := s.buildQuote(ctx, items, deals, dealsOK); qerr == nil {
			q = fresh
		}
		writeConflict(w, "out_of_stock", "Some items sold out while you were checking out.", q)
		return
	}
	if errors.Is(err, errDailyLimit) {
		httpx.WriteError(w, http.StatusTooManyRequests, "daily_limit",
			fmt.Sprintf("This demo shop sells up to %d keys per account per day.", maxKeysPerDay))
		return
	}
	if err != nil {
		s.serverError(w, "create order", err)
		return
	}
	s.writeOrder(r.Context(), w, http.StatusCreated, u.ID, id)
}

func (s *Server) orderByIdempotencyKey(ctx context.Context, userID int64, key string) (int64, bool, error) {
	var id int64
	err := s.db.QueryRow(ctx, `SELECT id FROM orders WHERE user_id = $1 AND idempotency_key = $2`, userID, key).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, false, nil
	}
	return id, err == nil, err
}

// placeOrder writes the order with its locked prices and reserves the keys,
// all in one transaction: either everything is reserved or nothing is.
func (s *Server) placeOrder(ctx context.Context, userID int64, idemKey string, q Quote) (int64, error) {
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback(ctx) // no-op after Commit

	if err := makeRoom(ctx, tx, userID, q); err != nil {
		return 0, err
	}

	var orderID int64
	var expiresAt time.Time
	err = tx.QueryRow(ctx, `
		INSERT INTO orders (user_id, total_cents, idempotency_key, expires_at)
		VALUES ($1, $2, $3, now() + make_interval(secs => $4))
		ON CONFLICT (user_id, idempotency_key) DO NOTHING
		RETURNING id, expires_at`, userID, q.TotalCents, idemKey, s.reservationTTL.Seconds()).Scan(&orderID, &expiresAt)
	if errors.Is(err, pgx.ErrNoRows) {
		// A concurrent request with the same key got there first: use its order.
		// Give our connection back before asking for another one, or enough of
		// these at once would each hold one while waiting for one more, forever.
		if err := tx.Rollback(ctx); err != nil {
			return 0, err
		}
		id, _, err := s.orderByIdempotencyKey(ctx, userID, idemKey)
		return id, err
	}
	if err != nil {
		return 0, err
	}

	for _, l := range q.Lines {
		var itemID int64
		var dealID *int64
		var dealLabel *string
		if l.dealID != 0 {
			dealID, dealLabel = &l.dealID, &l.DealLabel
		}
		if err := tx.QueryRow(ctx, `
			INSERT INTO order_items (order_id, offer_id, product_slug, product_name, cover_url, seller_name,
			                         platform, region, quantity, unit_price_cents, original_price_cents,
			                         discount_percent, deal_id, deal_label)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14) RETURNING id`,
			orderID, l.OfferID, l.ProductSlug, l.ProductName, l.CoverURL, l.SellerName, l.Platform, l.Region,
			l.Quantity, l.UnitPriceCents, l.OriginalPriceCents, l.DiscountPercent, dealID, dealLabel,
		).Scan(&itemID); err != nil {
			return 0, err
		}

		// Pick keys nobody else is holding and claim them. FOR UPDATE locks the
		// chosen rows until we commit; SKIP LOCKED makes a concurrent buyer
		// pass over them instead of waiting, so the two can never pick the
		// same key, and nobody queues behind a slow checkout.
		tag, err := tx.Exec(ctx, `
			UPDATE product_keys SET status = 'reserved', reserved_until = $3, order_item_id = $4
			WHERE id IN (
				SELECT k.id FROM product_keys k
				WHERE k.offer_id = $1 AND `+keyIsAvailable+`
				ORDER BY k.id
				LIMIT $2
				FOR UPDATE SKIP LOCKED)`, l.OfferID, l.Quantity, expiresAt, itemID)
		if err != nil {
			return 0, err
		}
		if tag.RowsAffected() < int64(l.Quantity) {
			return 0, errOutOfStock // rollback releases anything reserved so far
		}
	}
	return orderID, tx.Commit(ctx)
}

// makeRoom applies the per-account limits before a new order: it lets the
// oldest unpaid orders expire, so at most maxPendingOrders hold keys, and
// refuses if the account would go over its keys for the day.
func makeRoom(ctx context.Context, tx pgx.Tx, userID int64, q Quote) error {
	// Lock the account, so two orders at once cannot both pass the checks.
	if _, err := tx.Exec(ctx, `SELECT 1 FROM users WHERE id = $1 FOR NO KEY UPDATE`, userID); err != nil {
		return err
	}
	rows, err := tx.Query(ctx, `
		SELECT id FROM orders WHERE user_id = $1 AND status = 'pending'
		ORDER BY id DESC OFFSET $2 FOR UPDATE`, userID, maxPendingOrders-1)
	if err != nil {
		return err
	}
	old, err := pgx.CollectRows(rows, pgx.RowTo[int64])
	if err != nil {
		return err
	}
	for _, id := range old {
		if err := expireOrder(ctx, tx, id); err != nil {
			return err
		}
	}

	var today int
	err = tx.QueryRow(ctx, `
		SELECT COALESCE(sum(i.quantity), 0) FROM orders o JOIN order_items i ON i.order_id = o.id
		WHERE o.user_id = $1 AND o.created_at > now() - interval '1 day'
		  AND (o.status = 'paid' OR (o.status = 'pending' AND o.expires_at > now()))`, userID).Scan(&today)
	if err != nil {
		return err
	}
	for _, l := range q.Lines {
		today += l.Quantity
	}
	if today > maxKeysPerDay {
		return errDailyLimit
	}
	return nil
}

func (s *Server) handlePay(w http.ResponseWriter, r *http.Request, u User) {
	orderID, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		httpx.WriteError(w, http.StatusNotFound, "not_found", "order not found")
		return
	}
	var body struct {
		Simulate string `json:"simulate"`
	}
	if err := httpx.DecodeJSON(w, r, &body); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	switch body.Simulate {
	case "", "approve", "decline", "error":
	default:
		httpx.WriteError(w, http.StatusBadRequest, "bad_request", "simulate must be approve, decline or error")
		return
	}

	if !s.payLimit.allow(strconv.FormatInt(u.ID, 10)) {
		httpx.WriteError(w, http.StatusTooManyRequests, "rate_limited", "Too many payment attempts. Wait a few minutes and try again.")
		return
	}
	// pay holds a database connection while the provider answers. Wait for our
	// turn here, without one, so slow payments never use them all up.
	ctx := r.Context()
	unlock, err := s.checkout.lock(ctx, u.ID)
	if err != nil {
		s.serverError(w, "pay: wait", err)
		return
	}
	defer unlock()
	select {
	case s.paySlots <- struct{}{}:
		defer func() { <-s.paySlots }()
	case <-ctx.Done():
		s.serverError(w, "pay: wait for a slot", ctx.Err())
		return
	}
	status, msg, err := s.pay(ctx, u.ID, orderID, body.Simulate)
	if err != nil {
		s.serverError(w, "pay", err)
		return
	}
	switch status {
	case http.StatusOK:
		s.writeOrder(r.Context(), w, http.StatusOK, u.ID, orderID)
	case http.StatusNotFound:
		httpx.WriteError(w, status, "not_found", "order not found")
	case http.StatusGone:
		httpx.WriteError(w, status, "order_expired", msg)
	case http.StatusPaymentRequired:
		httpx.WriteError(w, status, "payment_declined", msg)
	case http.StatusBadGateway:
		httpx.WriteError(w, status, "payment_error", msg)
	}
}

// pay runs the whole payment in one transaction that holds a lock on the order
// row. A second "Pay" click (or a second tab) waits for the first to finish,
// then sees the order is already paid: it can never be charged twice. The
// partial unique index payments_one_approved backs this up in the database.
//
// Trade-off: the lock is held during the provider call. With a simulated
// provider that is milliseconds; with a real one we would mark the order
// "processing", commit, call the provider with the order id as its idempotency
// key, and finish in a second transaction (or a webhook).
func (s *Server) pay(ctx context.Context, userID, orderID int64, simulate string) (int, string, error) {
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return 0, "", err
	}
	defer tx.Rollback(ctx)

	var status string
	var total int
	var expired bool
	err = tx.QueryRow(ctx, `
		SELECT status, total_cents, expires_at < now() FROM orders
		WHERE id = $1 AND user_id = $2 FOR UPDATE`, orderID, userID).Scan(&status, &total, &expired)
	if errors.Is(err, pgx.ErrNoRows) {
		return http.StatusNotFound, "", nil // someone else's order looks exactly like a missing one
	}
	if err != nil {
		return 0, "", err
	}
	if status == "paid" {
		return http.StatusOK, "", nil // already paid: nothing to do, show the keys
	}

	// Lock this order's reserved keys and check they are all still ours.
	var reserved, wanted int
	err = tx.QueryRow(ctx, `
		SELECT
		  (SELECT count(*) FROM (
		      SELECT k.id FROM product_keys k JOIN order_items i ON i.id = k.order_item_id
		      WHERE i.order_id = $1 AND k.status = 'reserved' AND k.reserved_until >= now()
		      FOR UPDATE OF k) held),
		  (SELECT COALESCE(sum(quantity), 0) FROM order_items WHERE order_id = $1)`, orderID).Scan(&reserved, &wanted)
	if err != nil {
		return 0, "", err
	}
	if status == "expired" || expired || reserved != wanted {
		if err := expireOrder(ctx, tx, orderID); err != nil {
			return 0, "", err
		}
		return http.StatusGone, "This order expired before it was paid, and its keys went back on sale. Your cart is still there.", tx.Commit(ctx)
	}

	chargeCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	res, chargeErr := s.payments.Charge(chargeCtx, ChargeRequest{OrderID: orderID, AmountCents: total, Simulate: simulate})

	switch {
	case chargeErr != nil:
		s.log.Warn("payment provider error", "order", orderID, "err", chargeErr)
		if _, err := tx.Exec(ctx, `INSERT INTO payments (order_id, status, amount_cents, reason) VALUES ($1, 'error', $2, $3)`,
			orderID, total, chargeErr.Error()); err != nil {
			return 0, "", err
		}
		return http.StatusBadGateway, "We couldn't reach the payment provider. You have not been charged; please try again.", tx.Commit(ctx)

	case !res.Approved:
		if _, err := tx.Exec(ctx, `INSERT INTO payments (order_id, status, amount_cents, reason) VALUES ($1, 'declined', $2, $3)`,
			orderID, total, res.Reason); err != nil {
			return 0, "", err
		}
		return http.StatusPaymentRequired, "Your payment was declined and you have not been charged. Your keys are still reserved, so you can try again.", tx.Commit(ctx)
	}

	if _, err := tx.Exec(ctx, `
		UPDATE product_keys SET status = 'sold', sold_at = now(), reserved_until = NULL
		WHERE status = 'reserved' AND order_item_id IN (SELECT id FROM order_items WHERE order_id = $1)`, orderID); err != nil {
		return 0, "", err
	}
	if _, err := tx.Exec(ctx, `UPDATE orders SET status = 'paid', paid_at = now() WHERE id = $1`, orderID); err != nil {
		return 0, "", err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO payments (order_id, status, amount_cents) VALUES ($1, 'approved', $2)`, orderID, total); err != nil {
		return 0, "", err
	}
	if err := tx.Commit(ctx); err != nil {
		// With a real provider: the money was taken but the order not saved. Log
		// loudly so it can be refunded or reconciled.
		s.log.Error("payment approved but order not saved", "order", orderID, "amount_cents", total, "err", err)
		return 0, "", err
	}
	return http.StatusOK, "", nil
}

// expireOrder marks an order expired and puts its reserved keys back on sale.
func expireOrder(ctx context.Context, tx pgx.Tx, orderID int64) error {
	if _, err := tx.Exec(ctx, `
		UPDATE product_keys SET status = 'available', reserved_until = NULL, order_item_id = NULL
		WHERE status = 'reserved' AND order_item_id IN (SELECT id FROM order_items WHERE order_id = $1)`, orderID); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, `UPDATE orders SET status = 'expired' WHERE id = $1 AND status = 'pending'`, orderID)
	return err
}

// ---- reading orders ----

type OrderItem struct {
	ID                 int64    `json:"id"`
	OfferID            int64    `json:"offer_id"`
	ProductSlug        string   `json:"product_slug"`
	ProductName        string   `json:"product_name"`
	CoverURL           string   `json:"cover_url"`
	SellerName         string   `json:"seller_name"`
	Platform           string   `json:"platform"`
	Region             string   `json:"region"`
	Quantity           int      `json:"quantity"`
	UnitPriceCents     int      `json:"unit_price_cents"`
	OriginalPriceCents int      `json:"original_price_cents"`
	DiscountPercent    int      `json:"discount_percent"`
	DealLabel          *string  `json:"deal_label,omitempty"`
	Keys               []string `json:"keys,omitempty"` // only once paid
}

type Order struct {
	ID         int64       `json:"id"`
	Status     string      `json:"status"` // pending | paid | expired
	TotalCents int         `json:"total_cents"`
	CreatedAt  time.Time   `json:"created_at"`
	ExpiresAt  time.Time   `json:"expires_at"`
	PaidAt     *time.Time  `json:"paid_at,omitempty"`
	Items      []OrderItem `json:"items"`
}

// A pending order past its deadline is reported as expired even before
// anything has marked it so.
const orderColumns = `id, CASE WHEN status = 'pending' AND expires_at < now() THEN 'expired' ELSE status END,
	total_cents, created_at, expires_at, paid_at`

func (s *Server) loadOrders(ctx context.Context, userID int64, orderID int64, withKeys bool) ([]Order, error) {
	rows, err := s.db.Query(ctx, `SELECT `+orderColumns+` FROM orders
		WHERE user_id = $1 AND ($2 = 0 OR id = $2) ORDER BY created_at DESC, id DESC LIMIT 100`, userID, orderID)
	if err != nil {
		return nil, err
	}
	orders, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (Order, error) {
		var o Order
		return o, row.Scan(&o.ID, &o.Status, &o.TotalCents, &o.CreatedAt, &o.ExpiresAt, &o.PaidAt)
	})
	if err != nil || len(orders) == 0 {
		return orders, err
	}

	ids := make([]int64, len(orders))
	byID := map[int64]*Order{}
	for i := range orders {
		ids[i] = orders[i].ID
		byID[orders[i].ID] = &orders[i]
	}
	rows, err = s.db.Query(ctx, `
		SELECT order_id, id, offer_id, product_slug, product_name, cover_url, seller_name, platform, region,
		       quantity, unit_price_cents, original_price_cents, discount_percent, deal_label
		FROM order_items WHERE order_id = ANY($1) ORDER BY id`, ids)
	if err != nil {
		return nil, err
	}
	itemOrder := map[int64]int64{}
	for rows.Next() {
		var orderID int64
		var it OrderItem
		if err := rows.Scan(&orderID, &it.ID, &it.OfferID, &it.ProductSlug, &it.ProductName, &it.CoverURL, &it.SellerName,
			&it.Platform, &it.Region, &it.Quantity, &it.UnitPriceCents, &it.OriginalPriceCents, &it.DiscountPercent, &it.DealLabel); err != nil {
			return nil, err
		}
		itemOrder[it.ID] = orderID
		byID[orderID].Items = append(byID[orderID].Items, it)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if withKeys {
		if err := s.attachKeys(ctx, byID, itemOrder); err != nil {
			return nil, err
		}
	}
	return orders, nil
}

// attachKeys decrypts the sold keys of paid orders. Keys are only ever
// decrypted here, for their owner, after payment.
func (s *Server) attachKeys(ctx context.Context, byID map[int64]*Order, itemOrder map[int64]int64) error {
	var itemIDs []int64
	for itemID, orderID := range itemOrder {
		if byID[orderID].Status == "paid" {
			itemIDs = append(itemIDs, itemID)
		}
	}
	if len(itemIDs) == 0 {
		return nil
	}
	rows, err := s.db.Query(ctx, `
		SELECT order_item_id, code_ciphertext FROM product_keys
		WHERE order_item_id = ANY($1) AND status = 'sold' ORDER BY id`, itemIDs)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var itemID int64
		var sealed []byte
		if err := rows.Scan(&itemID, &sealed); err != nil {
			return err
		}
		code, err := s.keys.Open(sealed)
		if err != nil {
			return err
		}
		o := byID[itemOrder[itemID]]
		for i := range o.Items {
			if o.Items[i].ID == itemID {
				o.Items[i].Keys = append(o.Items[i].Keys, string(code))
			}
		}
	}
	return rows.Err()
}

func (s *Server) writeOrder(ctx context.Context, w http.ResponseWriter, status int, userID, orderID int64) {
	orders, err := s.loadOrders(ctx, userID, orderID, true)
	if err != nil {
		s.serverError(w, "load order", err)
		return
	}
	if len(orders) == 0 {
		httpx.WriteError(w, http.StatusNotFound, "not_found", "order not found")
		return
	}
	httpx.WriteJSON(w, status, orders[0])
}

func (s *Server) handleGetOrder(w http.ResponseWriter, r *http.Request, u User) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		httpx.WriteError(w, http.StatusNotFound, "not_found", "order not found")
		return
	}
	s.writeOrder(r.Context(), w, http.StatusOK, u.ID, id)
}

func (s *Server) handleListOrders(w http.ResponseWriter, r *http.Request, u User) {
	orders, err := s.loadOrders(r.Context(), u.ID, 0, false)
	if err != nil {
		s.serverError(w, "list orders", err)
		return
	}
	if orders == nil {
		orders = []Order{}
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"orders": orders})
}

// isUniqueViolation reports a Postgres unique-constraint error.
func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}
