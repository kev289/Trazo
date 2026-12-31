package alerts_test

import (
	"context"
	"net/http"
	"sync"
	"testing"

	"github.com/google/uuid"
)

// TestNoDuplicateAlertsUnderParallelMovements: 20 in stock and 18 people take
// 1 at the same moment, each one followed by a check, while other checks of
// the same product run on the side. The stock crosses the minimum once, so
// there must be exactly one alert, never two, and it must hold the final stock.
func TestNoDuplicateAlertsUnderParallelMovements(t *testing.T) {
	e := newTestEnv(t)
	e.move(t, "in", 20, e.siteA)

	var wg sync.WaitGroup
	for range 18 {
		wg.Go(func() {
			status, _ := e.request(t, "operator", "POST", "/movements", map[string]any{
				"product_id": e.product, "type": "out", "quantity": 1, "idempotency_key": uuid.NewString(),
			})
			if status != http.StatusCreated {
				t.Errorf("unexpected status %d", status)
				return
			}
			e.check(t, e.siteA)
		})
	}
	for range 10 {
		wg.Go(func() {
			for range 5 {
				e.check(t, e.siteA)
			}
		})
	}
	wg.Wait()

	a := e.expectActive(t, e.siteA)
	if n := e.countAll(t, e.siteA); n != 1 {
		t.Fatalf("expected a single alert, got %d", n)
	}
	if stock := e.stock(t, e.siteA); stock != 2 || a.quantity != stock {
		t.Fatalf("expected stock 2 and the alert to say so, got stock %v and alert %v", stock, a.quantity)
	}
}

// TestParallelChecksEndInStep: ins and outs of 1 around the minimum at the
// same time, each followed by a check. Whatever order they run in, the last
// check sees the last movement, so at the end nothing is out of step: the
// sweep finds nothing to fix and there is at most one active alert.
func TestParallelChecksEndInStep(t *testing.T) {
	e := newTestEnv(t)
	// Minimum 20 with 20 in stock: the 20 outs and 20 ins keep the stock
	// between 0 and 40, crossing the minimum back and forth.
	e.exec(t, `UPDATE products SET min_stock = 20 WHERE id = $1`, e.product)
	e.move(t, "in", 20, e.siteA)

	var wg sync.WaitGroup
	for i := range 40 {
		typ := "out"
		if i%2 == 1 {
			typ = "in"
		}
		wg.Go(func() {
			status, _ := e.request(t, "admin", "POST", "/movements", map[string]any{
				"product_id": e.product, "site_id": e.siteA, "type": typ, "quantity": 1, "idempotency_key": uuid.NewString(),
			})
			if status != http.StatusCreated {
				t.Errorf("unexpected status %d", status)
				return
			}
			e.check(t, e.siteA)
		})
	}
	wg.Wait()

	if n, err := e.worker.Sweep(context.Background(), &e.orgID); err != nil || n != 0 {
		t.Fatalf("the checks should leave nothing for the sweep, got %d (%v)", n, err)
	}
	if got := e.active(t, e.siteA); len(got) > 1 {
		t.Fatalf("at most one active alert, got %d", len(got))
	}
}
