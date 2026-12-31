package movements_test

import (
	"net/http"
	"testing"

	"github.com/google/uuid"
)

func TestTransfer(t *testing.T) {
	e := newTestEnv(t)
	e.request(t, "admin", "POST", "/movements", e.movement("in", 10, e.siteA))

	transfer := map[string]any{
		"product_id":      e.product,
		"to_site_id":      e.siteB,
		"quantity":        4,
		"note":            "for the night shift",
		"idempotency_key": uuid.NewString(),
	}
	// The operator sends from their own site (from_site_id is left out).
	status, body := e.request(t, "operator", "POST", "/transfers", transfer)
	if status != http.StatusCreated || body["from_stock"] != 6.0 || body["to_stock"] != 4.0 {
		t.Fatalf("expected 201 with 6 and 4, got %d %v", status, body)
	}
	out := body["out"].(map[string]any)
	in := body["in"].(map[string]any)
	if out["transfer_id"] != in["transfer_id"] || out["transfer_id"] != body["transfer_id"] {
		t.Fatal("both rows must share the transfer id")
	}
	if out["quantity"] != -4.0 || in["quantity"] != 4.0 || out["type"] != "transfer" {
		t.Fatalf("unexpected rows: %v / %v", out, in)
	}

	// Retry: nothing moves twice.
	status, body = e.request(t, "operator", "POST", "/transfers", transfer)
	if status != http.StatusOK || body["replayed"] != true {
		t.Fatalf("expected a replay, got %d %v", status, body)
	}
	if e.stock(t, e.siteA) != 6 || e.stock(t, e.siteB) != 4 {
		t.Fatal("a replayed transfer must not move stock again")
	}
}

func TestTransferWithoutEnoughStockMovesNothing(t *testing.T) {
	e := newTestEnv(t)
	e.request(t, "admin", "POST", "/movements", e.movement("in", 3, e.siteA))

	status, body := e.request(t, "admin", "POST", "/transfers", map[string]any{
		"product_id":      e.product,
		"from_site_id":    e.siteA,
		"to_site_id":      e.siteB,
		"quantity":        5,
		"idempotency_key": uuid.NewString(),
	})
	if status != http.StatusConflict || body["code"] != "insufficient_stock" {
		t.Fatalf("expected 409, got %d %v", status, body)
	}
	// Neither half was saved: no "in" at B without its "out" at A.
	if n := e.countMovements(t); n != 1 {
		t.Fatalf("expected only the first in, got %d movements", n)
	}
	if e.stock(t, e.siteA) != 3 || e.stock(t, e.siteB) != 0 {
		t.Fatal("the stock of both sites must stay as it was")
	}
}
