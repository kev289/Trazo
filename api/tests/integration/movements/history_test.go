package movements_test

import (
	"fmt"
	"net/http"
	"net/url"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestHistoryFilters(t *testing.T) {
	e := newTestEnv(t)
	e.request(t, "admin", "POST", "/movements", e.movement("in", 10, e.siteA))
	e.request(t, "admin", "POST", "/movements", e.movement("in", 7, e.siteB))
	e.request(t, "admin", "POST", "/transfers", map[string]any{
		"product_id": e.product, "from_site_id": e.siteA, "to_site_id": e.siteB,
		"quantity": 2, "idempotency_key": uuid.NewString(),
	})

	list := func(as string, query url.Values) []any {
		t.Helper()
		status, body := e.request(t, as, "GET", "/movements?"+query.Encode(), nil)
		if status != http.StatusOK {
			t.Fatalf("GET /movements?%s: %d %v", query.Encode(), status, body)
		}
		return body["movements"].([]any)
	}

	if all := list("admin", url.Values{"product_id": {e.product.String()}}); len(all) != 4 {
		t.Fatalf("expected 4 rows for the product, got %d", len(all))
	}

	// The operator only sees site A: the in of 10 and the transfer out.
	rows := list("operator", nil)
	if len(rows) != 2 {
		t.Fatalf("the operator must see 2 rows, got %d", len(rows))
	}
	newest := rows[0].(map[string]any)
	if newest["type"] != "transfer" || newest["counterpart_site_name"] != "Site B" || newest["product_sku"] != "TOR-M6-20" {
		t.Fatalf("the newest row should be the transfer to Site B: %v", newest)
	}

	// A date range that ends before everything was recorded brings nothing.
	past := time.Now().Add(-time.Hour).Format(time.RFC3339)
	if rows := list("admin", url.Values{"to": {past}}); len(rows) != 0 {
		t.Fatalf("expected no rows before %s, got %d", past, len(rows))
	}

	// Pagination with has_more.
	status, body := e.request(t, "admin", "GET", "/movements?limit=3", nil)
	if status != http.StatusOK || body["has_more"] != true || len(body["movements"].([]any)) != 3 {
		t.Fatalf("expected 3 rows and has_more, got %v", body)
	}

	status, body = e.request(t, "admin", "GET", fmt.Sprintf("/movements?site_id=%s&from=yesterday", e.siteA), nil)
	if status != http.StatusBadRequest || body["details"].(map[string]any)["from"] != "invalid_date" {
		t.Fatalf("expected invalid_date, got %d %v", status, body)
	}
}
