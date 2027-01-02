// Package ratelimit counts hits per key (an IP, an email, a user) in fixed
// windows stored in Postgres, so every copy of the API shares the counters
// and a restart does not reset them.
//
//	lim := ratelimit.New(pool)
//	res, err := lim.Hit(ctx, ratelimit.Rule{Bucket: "login_ip", Max: 50, Window: 15 * time.Minute}, ip)
//	if !res.Allowed { ... res.RetryAfter ... }
package ratelimit

import (
	"context"
	"errors"
	"log"
	"math"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/kev289/trazo/api/internal/platform/db/sqlcdb"
)

// Rule is one limit: at most Max hits per Window for each key of the bucket.
type Rule struct {
	Bucket string
	Max    int
	Window time.Duration
}

// Result says whether the hit is allowed and, if not, how long to wait.
type Result struct {
	Allowed    bool
	Hits       int
	RetryAfter time.Duration
}

// Limiter counts hits in Postgres.
type Limiter struct {
	q *sqlcdb.Queries
}

func New(pool *pgxpool.Pool) *Limiter {
	return &Limiter{q: sqlcdb.New(pool)}
}

// Hit counts one hit of key and says whether it is still inside the limit.
func (l *Limiter) Hit(ctx context.Context, rule Rule, key string) (Result, error) {
	row, err := l.q.HitRateLimit(ctx, sqlcdb.HitRateLimitParams{Bucket: rule.Bucket, Key: key, WindowSeconds: rule.Window.Seconds()})
	if err != nil {
		return Result{Allowed: true}, err
	}
	return result(rule, int(row.Hits), row.SecondsLeft), nil
}

// Blocked says whether key already used up the rule, without counting a hit.
func (l *Limiter) Blocked(ctx context.Context, rule Rule, key string) (Result, error) {
	row, err := l.q.PeekRateLimit(ctx, sqlcdb.PeekRateLimitParams{Bucket: rule.Bucket, Key: key, WindowSeconds: rule.Window.Seconds()})
	if errors.Is(err, pgx.ErrNoRows) {
		return Result{Allowed: true}, nil
	}
	if err != nil {
		return Result{Allowed: true}, err
	}
	// Blocked means the limit is already used up: one more would go over.
	r := result(rule, int(row.Hits)+1, row.SecondsLeft)
	r.Hits = int(row.Hits)
	return r, nil
}

// Reset forgets key's hits (a successful login clears its failures).
func (l *Limiter) Reset(ctx context.Context, rule Rule, key string) error {
	return l.q.ResetRateLimit(ctx, sqlcdb.ResetRateLimitParams{Bucket: rule.Bucket, Key: key})
}

// RunSweeper deletes old windows every interval until ctx ends, so the table
// does not grow with every IP that ever called the API.
func (l *Limiter) RunSweeper(ctx context.Context, every time.Duration) {
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			if err := l.q.SweepRateLimits(ctx); err != nil && ctx.Err() == nil {
				log.Printf("ratelimit: sweeping: %v", err)
			}
		}
	}
}

func result(rule Rule, hits int, secondsLeft float64) Result {
	r := Result{Allowed: hits <= rule.Max, Hits: hits}
	if !r.Allowed {
		r.RetryAfter = time.Duration(math.Max(secondsLeft, 1) * float64(time.Second))
	}
	return r
}
