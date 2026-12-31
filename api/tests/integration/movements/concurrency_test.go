package movements_test

import (
	"net/http"
	"sync"
	"testing"

	"github.com/google/uuid"
)

// TestConcurrentOutsNeverGoNegative: 10 in stock and 15 people take 1 at the
// same moment. Exactly 10 succeed and the stock ends at 0, never -5.
func TestConcurrentOutsNeverGoNegative(t *testing.T) {
	e := newTestEnv(t)
	e.request(t, "admin", "POST", "/movements", e.movement("in", 10, e.siteA))

	var wg sync.WaitGroup
	statuses := make([]int, 15)
	for i := range statuses {
		wg.Add(1)
		go func() {
			defer wg.Done()
			statuses[i], _ = e.request(t, "operator", "POST", "/movements", e.movement("out", 1, e.siteA))
		}()
	}
	wg.Wait()

	ok, refused := 0, 0
	for _, s := range statuses {
		switch s {
		case http.StatusCreated:
			ok++
		case http.StatusConflict:
			refused++
		default:
			t.Fatalf("unexpected status %d", s)
		}
	}
	if ok != 10 || refused != 5 {
		t.Fatalf("expected 10 accepted and 5 refused, got %d and %d", ok, refused)
	}
	if got := e.stock(t, e.siteA); got != 0 {
		t.Fatalf("expected stock 0, got %v", got)
	}
	if sum := e.movementSum(t, e.siteA); sum != 0 {
		t.Fatalf("the movements must add up to the stock, got %v", sum)
	}
}

// TestOppositeTransfersAtTheSameTime: transfers A→B and B→A of the same
// product at the same moment. Without locking the rows in a fixed order they
// could deadlock. Every one must succeed and the total must stay the same.
func TestOppositeTransfersAtTheSameTime(t *testing.T) {
	e := newTestEnv(t)
	e.request(t, "admin", "POST", "/movements", e.movement("in", 100, e.siteA))
	e.request(t, "admin", "POST", "/movements", e.movement("in", 100, e.siteB))

	var wg sync.WaitGroup
	statuses := make([]int, 30)
	for i := range statuses {
		from, to := e.siteA, e.siteB
		if i%2 == 1 {
			from, to = to, from
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			statuses[i], _ = e.request(t, "admin", "POST", "/transfers", map[string]any{
				"product_id":      e.product,
				"from_site_id":    from,
				"to_site_id":      to,
				"quantity":        1,
				"idempotency_key": uuid.NewString(),
			})
		}()
	}
	wg.Wait()

	for i, s := range statuses {
		if s != http.StatusCreated {
			t.Fatalf("transfer %d: expected 201, got %d", i, s)
		}
	}
	if total := e.stock(t, e.siteA) + e.stock(t, e.siteB); total != 200 {
		t.Fatalf("transfers must not create or lose stock, total %v", total)
	}
}
