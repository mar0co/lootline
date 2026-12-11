package api

import (
	"context"
	"net/http"
	"sync"
	"time"
)

// The API has only a few database connections, shared by every visitor. So
// anything that can be slow must wait for its turn BEFORE taking a connection:
// waiting while holding one lets a single visitor freeze the site for everyone.

// requestTimeout is the longest any request may take, waiting included.
const requestTimeout = 15 * time.Second

// withTimeout cancels a request's database queries and waits when its time is up.
func withTimeout(d time.Duration, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), d)
		defer cancel()
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// userLocks lets each account do one order or payment at a time. Others of the
// same account wait here, without a database connection. (The row locks and
// unique indexes in Postgres are what guarantee correctness; this is only
// about not letting one account hog the connections.)
type userLocks struct {
	mu sync.Mutex
	m  map[int64]*userLock
}

type userLock struct {
	turn  chan struct{} // holds one value while someone has the lock
	users int           // holding or waiting; the entry is deleted at zero
}

// lock waits for the account's turn, or until ctx ends.
func (l *userLocks) lock(ctx context.Context, userID int64) (unlock func(), err error) {
	l.mu.Lock()
	if l.m == nil {
		l.m = map[int64]*userLock{}
	}
	u := l.m[userID]
	if u == nil {
		u = &userLock{turn: make(chan struct{}, 1)}
		l.m[userID] = u
	}
	u.users++
	l.mu.Unlock()

	leave := func() {
		l.mu.Lock()
		defer l.mu.Unlock()
		if u.users--; u.users == 0 {
			delete(l.m, userID)
		}
	}
	select {
	case u.turn <- struct{}{}:
		return func() { <-u.turn; leave() }, nil
	case <-ctx.Done():
		leave()
		return nil, ctx.Err()
	}
}
