package api

import (
	"context"
	"errors"
	"time"
)

// PaymentProvider is the seam where a real payment service (Stripe, Adyen...)
// would plug in. Checkout only depends on this interface, so tests can swap
// in a provider that fails or hangs, and the simulated one is ~20 lines.
type PaymentProvider interface {
	Charge(ctx context.Context, req ChargeRequest) (ChargeResult, error)
}

type ChargeRequest struct {
	OrderID     int64 // a real provider would get this as its idempotency key
	AmountCents int
	Simulate    string // demo only: "approve" (default), "decline" or "error"
}

type ChargeResult struct {
	Approved bool
	Reason   string // why it was declined, e.g. "card_declined"
}

var errProviderUnavailable = errors.New("payment provider unavailable")

// simulatedProvider stands in for a card processor. The buyer picks the
// outcome on the payment page, so every path can be tried in the demo.
type simulatedProvider struct {
	delay time.Duration // feels like a real network call
}

func (p simulatedProvider) Charge(ctx context.Context, req ChargeRequest) (ChargeResult, error) {
	select {
	case <-time.After(p.delay):
	case <-ctx.Done():
		return ChargeResult{}, ctx.Err()
	}
	switch req.Simulate {
	case "decline":
		return ChargeResult{Approved: false, Reason: "card_declined"}, nil
	case "error":
		return ChargeResult{}, errProviderUnavailable
	default:
		return ChargeResult{Approved: true}, nil
	}
}
