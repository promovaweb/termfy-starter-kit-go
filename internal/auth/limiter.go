// In-memory fixed-window rate limiter. It protects the login, setup and
// token endpoints against guessing. Keys combine the endpoint and the
// client address; state lives in the process.
package auth

import (
	"sync"
	"time"
)

// RateLimiter allows Limit attempts per window.
type RateLimiter struct {
	mu     sync.Mutex
	hits   map[string]rateEntry
	Limit  int
	Window time.Duration
}

type rateEntry struct {
	count   int
	resetAt time.Time
}

// NewRateLimiter builds a limiter with limit attempts per window.
func NewRateLimiter(limit int, window time.Duration) *RateLimiter {
	return &RateLimiter{hits: map[string]rateEntry{}, Limit: limit, Window: window}
}

// MaxRateLimiterEntries bounds the number of keys held in memory at once.
var MaxRateLimiterEntries = 10000

// Hit counts one attempt and returns the seconds to wait when the key is
// over the limit, else 0. A nil now uses the current time.
func (l *RateLimiter) Hit(key string, now ...time.Time) int {
	at := time.Now()
	if len(now) > 0 {
		at = now[0]
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.hits == nil {
		l.hits = map[string]rateEntry{}
	}
	if len(l.hits) >= MaxRateLimiterEntries {
		l.pruneLocked(at)
	}
	entry, ok := l.hits[key]
	if !ok || !entry.resetAt.After(at) {
		if !ok && len(l.hits) >= MaxRateLimiterEntries {
			l.evictOldestLocked()
		}
		l.hits[key] = rateEntry{count: 1, resetAt: at.Add(l.Window)}
		return 0
	}
	entry.count++
	l.hits[key] = entry
	if entry.count > l.Limit {
		secs := int(entry.resetAt.Sub(at).Seconds())
		if entry.resetAt.Sub(at)%time.Second != 0 {
			secs++
		}
		if secs < 0 {
			secs = 0
		}
		return secs
	}
	return 0
}

// Reset forgets the attempts of a key, after a successful login.
func (l *RateLimiter) Reset(key string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.hits, key)
}

func (l *RateLimiter) pruneLocked(now time.Time) {
	for k, e := range l.hits {
		if !e.resetAt.After(now) {
			delete(l.hits, k)
		}
	}
}

func (l *RateLimiter) evictOldestLocked() {
	var oldestKey string
	var oldestTime time.Time
	first := true
	for k, e := range l.hits {
		if first || e.resetAt.Before(oldestTime) {
			oldestKey = k
			oldestTime = e.resetAt
			first = false
		}
	}
	if !first {
		delete(l.hits, oldestKey)
	}
}
