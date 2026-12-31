package movements_test

import (
	"net/http"
	"sync"
	"testing"
)

func TestRetryWithTheSameKeyCountsOnce(t *testing.T) {
	e := newTestEnv(t)
	m := e.movement("in", 4, e.siteA)

	status, first := e.request(t, "operator", "POST", "/movements", m)
	if status != http.StatusCreated {
		t.Fatalf("expected 201, got %d %v", status, first)
	}
	status, second := e.request(t, "operator", "POST", "/movements", m)
	if status != http.StatusOK || second["replayed"] != true {
		t.Fatalf("a retry must answer 200 with replayed, got %d %v", status, second)
	}
	firstID := first["movement"].(map[string]any)["id"]
	if second["movement"].(map[string]any)["id"] != firstID {
		t.Fatal("the retry must return the original movement")
	}
	if got := e.stock(t, e.siteA); got != 4 {
		t.Fatalf("the stock must count the movement once, got %v", got)
	}
}

func TestSameKeyForADifferentMovementIsAConflict(t *testing.T) {
	e := newTestEnv(t)
	m := e.movement("in", 4, e.siteA)
	e.request(t, "admin", "POST", "/movements", m)

	m["quantity"] = 40.0
	status, body := e.request(t, "admin", "POST", "/movements", m)
	if status != http.StatusConflict || body["code"] != "idempotency_key_reused" {
		t.Fatalf("expected 409 idempotency_key_reused, got %d %v", status, body)
	}
	if got := e.stock(t, e.siteA); got != 4 {
		t.Fatalf("stock must stay 4, got %v", got)
	}
}

// TestConcurrentRetries sends the same movement 20 times at once, as a client
// on a bad network that retries quickly. Exactly one must be recorded.
func TestConcurrentRetries(t *testing.T) {
	e := newTestEnv(t)
	m := e.movement("in", 5, e.siteA)

	var wg sync.WaitGroup
	statuses := make([]int, 20)
	for i := range statuses {
		wg.Add(1)
		go func() {
			defer wg.Done()
			statuses[i], _ = e.request(t, "operator", "POST", "/movements", m)
		}()
	}
	wg.Wait()

	created := 0
	for _, s := range statuses {
		switch s {
		case http.StatusCreated:
			created++
		case http.StatusOK:
		default:
			t.Fatalf("unexpected status %d", s)
		}
	}
	if created != 1 {
		t.Fatalf("exactly one request must create the movement, %d did", created)
	}
	if n := e.countMovements(t); n != 1 {
		t.Fatalf("expected 1 movement, got %d", n)
	}
	if got := e.stock(t, e.siteA); got != 5 {
		t.Fatalf("expected stock 5, got %v", got)
	}
}
