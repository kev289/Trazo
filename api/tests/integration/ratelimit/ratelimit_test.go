// Integration tests of the shared rate limiter against a real Postgres.
//
//	export TRAZO_TEST_DATABASE_URL="postgres://trazo:trazo@localhost:5432/trazo?sslmode=disable"
//	go test ./tests/integration/ratelimit/
package ratelimit_test

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/kev289/trazo/api/internal/platform/ratelimit"
	"github.com/kev289/trazo/api/tests/integration/testutil"
)

func TestFixedWindow(t *testing.T) {
	pool := testutil.Connect(t)
	lim := ratelimit.New(pool)
	ctx := context.Background()
	rule := ratelimit.Rule{Bucket: "test", Max: 2, Window: time.Minute}
	key := uuid.NewString()
	t.Cleanup(func() { lim.Reset(ctx, rule, key) })

	for i := 1; i <= 2; i++ {
		if res, err := lim.Hit(ctx, rule, key); err != nil || !res.Allowed || res.Hits != i {
			t.Fatalf("hit %d: %+v %v", i, res, err)
		}
	}
	if res, _ := lim.Blocked(ctx, rule, key); res.Allowed {
		t.Fatal("2 of 2 used: blocked")
	}
	res, _ := lim.Hit(ctx, rule, key)
	if res.Allowed || res.RetryAfter <= 0 || res.RetryAfter > time.Minute {
		t.Fatalf("the 3rd is over the limit: %+v", res)
	}
	if res, _ := lim.Blocked(ctx, ratelimit.Rule{Bucket: "test", Max: 2, Window: time.Minute}, uuid.NewString()); !res.Allowed {
		t.Fatal("another key has its own counter")
	}

	// When the window is over, the next hit starts from 1.
	testutil.Exec(t, pool, `UPDATE rate_limits SET window_start = now() - interval '2 minutes' WHERE bucket = 'test' AND key = $1`, key)
	if res, _ := lim.Hit(ctx, rule, key); !res.Allowed || res.Hits != 1 {
		t.Fatalf("a new window: %+v", res)
	}
	lim.Reset(ctx, rule, key)
	if res, _ := lim.Blocked(ctx, rule, key); !res.Allowed || res.Hits != 0 {
		t.Fatalf("after a reset: %+v", res)
	}
}

// Many requests at once never count more than they are: the upsert is one
// statement, so two copies of the API cannot both read 0 and both write 1.
func TestConcurrentHits(t *testing.T) {
	pool := testutil.Connect(t)
	lim := ratelimit.New(pool)
	ctx := context.Background()
	rule := ratelimit.Rule{Bucket: "test", Max: 1000, Window: time.Minute}
	key := uuid.NewString()
	t.Cleanup(func() { lim.Reset(ctx, rule, key) })
	var wg sync.WaitGroup
	for range 40 {
		wg.Go(func() {
			if _, err := lim.Hit(ctx, rule, key); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	if res, _ := lim.Hit(ctx, rule, key); res.Hits != 41 {
		t.Fatalf("40 hits and this one make 41, got %d", res.Hits)
	}
}
