package movements_test

import (
	"net/http"
	"testing"
)

func TestInAndOutUpdateTheStock(t *testing.T) {
	e := newTestEnv(t)

	status, body := e.request(t, "operator", "POST", "/movements", e.movement("in", 10, e.siteA))
	if status != http.StatusCreated || body["stock"] != 10.0 {
		t.Fatalf("in: expected 201 with stock 10, got %d %v", status, body)
	}

	status, body = e.request(t, "operator", "POST", "/movements", e.movement("out", 3.5, e.siteA))
	if status != http.StatusCreated || body["stock"] != 6.5 {
		t.Fatalf("out: expected 201 with stock 6.5, got %d %v", status, body)
	}
	if q := body["movement"].(map[string]any)["quantity"]; q != -3.5 {
		t.Fatalf("an out is stored negative, got %v", q)
	}
	if got := e.stock(t, e.siteA); got != 6.5 {
		t.Fatalf("stock in the table: %v", got)
	}
}

func TestOutWithoutEnoughStockChangesNothing(t *testing.T) {
	e := newTestEnv(t)
	e.request(t, "admin", "POST", "/movements", e.movement("in", 2, e.siteA))

	status, body := e.request(t, "admin", "POST", "/movements", e.movement("out", 5, e.siteA))
	if status != http.StatusConflict || body["code"] != "insufficient_stock" {
		t.Fatalf("expected 409 insufficient_stock, got %d %v", status, body)
	}
	if available := body["details"].(map[string]any)["available"]; available != "2" {
		t.Fatalf("expected available 2, got %v", available)
	}
	// The transaction was rolled back: neither the movement nor the stock changed.
	if n := e.countMovements(t); n != 1 {
		t.Fatalf("expected only the in, got %d movements", n)
	}
	if got := e.stock(t, e.siteA); got != 2 {
		t.Fatalf("stock must stay 2, got %v", got)
	}

	// An out at a site where the product never arrived: also insufficient.
	status, _ = e.request(t, "admin", "POST", "/movements", e.movement("out", 1, e.siteB))
	if status != http.StatusConflict {
		t.Fatalf("expected 409 at a site without stock, got %d", status)
	}
}
