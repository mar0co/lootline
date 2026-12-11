package api

import (
	"sync"
	"time"
)

// limiter allows at most `max` events per key within a sliding `window`.
// In memory, so it resets on restart and is per API instance: fine for one
// container. With several instances this would move to Postgres or Redis.
type limiter struct {
	mu     sync.Mutex
	max    int
	window time.Duration
	now    func() time.Time
	hits   map[string][]time.Time
}

// maxKeys bounds a limiter's memory when a flood of different visitors arrives.
const maxKeys = 50_000

func newLimiter(max int, window time.Duration) *limiter {
	return &limiter{max: max, window: window, now: time.Now, hits: map[string][]time.Time{}}
}

// allow records an attempt for key and reports whether it is within the limit.
func (l *limiter) allow(key string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	recent := l.hits[key][:0]
	for _, t := range l.hits[key] {
		if now.Sub(t) < l.window {
			recent = append(recent, t)
		}
	}
	if len(recent) >= l.max {
		l.hits[key] = recent
		return false
	}
	l.hits[key] = append(recent, now)
	if len(l.hits) > maxKeys {
		l.sweep(now)
	}
	return true
}

// sweep forgets keys with no recent attempts, or everything if that is not enough.
func (l *limiter) sweep(now time.Time) {
	for key, times := range l.hits {
		if now.Sub(times[len(times)-1]) >= l.window {
			delete(l.hits, key)
		}
	}
	if len(l.hits) > maxKeys {
		clear(l.hits)
	}
}

func (l *limiter) reset(key string) {
	l.mu.Lock()
	delete(l.hits, key)
	l.mu.Unlock()
}
