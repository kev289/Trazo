package auth

import (
	"sync"
	"time"
)

// limiter counts failed logins per email and blocks the email for a while
// when there are too many. That way nobody can try thousands of passwords in a
// row against the same account.
//
// It lives in memory: if the server restarts, the counters go back to zero,
// and if one day there are several copies of the server, each one counts on
// its own.
// TODO(auth): once there is more than one server, move the counters to
// Postgres or Redis, and add a per-IP limit.
type limiter struct {
	mu       sync.Mutex // protects failures: many requests arrive at once
	failures map[string]*failureRecord
	max      int           // failures allowed inside the window
	window   time.Duration // how long the block lasts
	now      func() time.Time
	sweeps   int
}

type failureRecord struct {
	count int
	since time.Time // when the window started counting
}

func newLimiter(max int, window time.Duration) *limiter {
	return &limiter{
		failures: map[string]*failureRecord{},
		max:      max,
		window:   window,
		now:      time.Now,
	}
}

// blocked says whether the email already used up its attempts and how long is
// left until it is released.
func (l *limiter) blocked(key string) (bool, time.Duration) {
	l.mu.Lock()
	defer l.mu.Unlock() // defer: the lock is released no matter what

	r, ok := l.failures[key]
	if !ok {
		return false, 0
	}
	end := r.since.Add(l.window)
	if l.now().After(end) {
		delete(l.failures, key) // the window is over: start from zero
		return false, 0
	}
	return r.count >= l.max, end.Sub(l.now())
}

// fail adds a failed attempt.
func (l *limiter) fail(key string) {
	l.mu.Lock()
	defer l.mu.Unlock()

	r, ok := l.failures[key]
	if !ok || l.now().After(r.since.Add(l.window)) {
		r = &failureRecord{since: l.now()}
		l.failures[key] = r
	}
	r.count++

	// Every 1000 failures, sweep the expired entries so the map does not grow
	// forever if someone tries many different emails.
	l.sweeps++
	if l.sweeps >= 1000 {
		l.sweeps = 0
		for k, v := range l.failures {
			if l.now().After(v.since.Add(l.window)) {
				delete(l.failures, k)
			}
		}
	}
}

// succeed clears the counter: the login worked, so earlier failures do not count.
func (l *limiter) succeed(key string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.failures, key)
}
