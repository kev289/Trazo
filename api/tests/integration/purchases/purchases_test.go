package purchases_test

import (
	"bytes"
	"context"
	"net/http"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"

	"github.com/kev289/trazo/api/tests/integration/testutil"
)

func TestListIsBuiltFromTheActiveAlerts(t *testing.T) {
	e := newTestEnv(t)
	list := e.create(t)

	if list["status"] != "open" || list["site_name"] != "Bodega Norte" || list["created_by_name"] != "Ana" {
		t.Fatalf("unexpected list: %v", list)
	}
	if n := len(items(list)); n != 2 {
		t.Fatalf("expected the 2 low products, got %d: %v", n, list["items"])
	}
	screws := itemOf(t, list, e.screws)
	if screws["quantity"] != 18.0 || screws["supplier"] != "Ferretería Norte" || screws["target_stock"] != 20.0 {
		t.Fatalf("screws should suggest 20 - 2 = 18 from their supplier: %v", screws)
	}
	// No target: twice the minimum (8) minus the 1 there is.
	cable := itemOf(t, list, e.cable)
	if cable["quantity"] != 7.0 || cable["supplier"] != nil {
		t.Fatalf("cable should suggest 2 × 4 - 1 = 7 with no supplier: %v", cable)
	}
	// Grouped by supplier, no supplier last.
	if items(list)[0]["product_id"] != e.screws.String() {
		t.Fatalf("the item with a supplier should come first: %v", list["items"])
	}
}

func TestOneOpenListPerSite(t *testing.T) {
	e := newTestEnv(t)
	first := e.create(t)

	status, body := e.request(t, "admin", "POST", "/purchase-lists", map[string]any{"site_id": e.site})
	testutil.ExpectStatus(t, status, http.StatusConflict, body)
	testutil.ExpectCode(t, body, "purchase_list_open")
	if details, _ := body["details"].(map[string]any); details["list_id"] != first["id"] {
		t.Fatalf("the conflict should name the open list: %v", body)
	}

	// Another site can have its own, even with nothing low (an empty list).
	status, body = e.request(t, "admin", "POST", "/purchase-lists", map[string]any{"site_id": e.other})
	testutil.ExpectStatus(t, status, http.StatusCreated, body)
	if len(items(body)) != 0 {
		t.Fatalf("a site with no alerts starts with an empty list: %v", body)
	}
}

func TestEditingTheList(t *testing.T) {
	e := newTestEnv(t)
	list := e.create(t)
	id := list["id"].(string)
	screws := itemOf(t, list, e.screws)["id"].(string)
	cable := itemOf(t, list, e.cable)["id"].(string)

	status, body := e.request(t, "admin", "PUT", "/purchase-lists/"+id+"/items/"+screws,
		map[string]any{"quantity": 25, "supplier": "Tornillos del Valle"})
	testutil.ExpectStatus(t, status, http.StatusOK, body)
	if it := itemOf(t, body, e.screws); it["quantity"] != 25.0 || it["supplier"] != "Tornillos del Valle" {
		t.Fatalf("the edit did not stick: %v", it)
	}

	// Adding a product that is not low: its supplier comes from the product.
	status, body = e.request(t, "admin", "POST", "/purchase-lists/"+id+"/items", map[string]any{"product_id": e.gloves, "quantity": 6})
	testutil.ExpectStatus(t, status, http.StatusCreated, body)
	if it := itemOf(t, body, e.gloves); it["supplier"] != "Dotaciones SAS" || it["quantity"] != 6.0 {
		t.Fatalf("unexpected added item: %v", it)
	}

	status, body = e.request(t, "admin", "POST", "/purchase-lists/"+id+"/items", map[string]any{"product_id": e.gloves, "quantity": 1})
	testutil.ExpectStatus(t, status, http.StatusConflict, body)
	testutil.ExpectCode(t, body, "purchase_item_duplicate")

	status, body = e.request(t, "admin", "POST", "/purchase-lists/"+id+"/items", map[string]any{"product_id": uuid.New(), "quantity": 1})
	testutil.ExpectStatus(t, status, http.StatusBadRequest, body)
	testutil.ExpectCode(t, body, "product_not_found")

	status, body = e.request(t, "admin", "DELETE", "/purchase-lists/"+id+"/items/"+cable, nil)
	testutil.ExpectStatus(t, status, http.StatusOK, body)
	if n := len(items(body)); n != 2 {
		t.Fatalf("expected 2 items after removing the cable, got %d", n)
	}

	status, body = e.request(t, "admin", "PUT", "/purchase-lists/"+id+"/items/"+screws, map[string]any{"quantity": 0})
	testutil.ExpectStatus(t, status, http.StatusBadRequest, body)
	testutil.ExpectCode(t, body, "invalid_input")
}

func TestReceivingRecordsTheEntriesOnce(t *testing.T) {
	e := newTestEnv(t)
	list := e.create(t)
	id := list["id"].(string)
	cable := itemOf(t, list, e.cable)["id"].(string)

	// The screws arrived as listed (left out), the cable only 3 of 7.
	status, body := e.request(t, "admin", "POST", "/purchase-lists/"+id+"/receive",
		map[string]any{"items": []map[string]any{{"item_id": cable, "quantity": 3}}})
	testutil.ExpectStatus(t, status, http.StatusOK, body)
	if body["status"] != "received" || body["closed_by_name"] != "Ana" {
		t.Fatalf("the list should be received by Ana: %v", body)
	}
	if got := e.stock(t, e.screws); got != 20 {
		t.Fatalf("screws: expected 2 + 18 = 20, got %v", got)
	}
	if got := e.stock(t, e.cable); got != 4 {
		t.Fatalf("cable: expected 1 + 3 = 4, got %v", got)
	}
	it := itemOf(t, body, e.cable)
	if it["received_quantity"] != 3.0 || it["movement_id"] == nil {
		t.Fatalf("the item should keep what arrived and its movement: %v", it)
	}

	// The entries are ordinary "in" movements in the history.
	var n int
	if err := e.pool.QueryRow(context.Background(),
		`SELECT count(*) FROM movements WHERE org_id = $1 AND type = 'in' AND idempotency_key LIKE 'purchase-item-%'`, e.orgID).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 2 {
		t.Fatalf("expected 2 entries, got %d", n)
	}

	// A closed list does not change and is not received again.
	status, body = e.request(t, "admin", "POST", "/purchase-lists/"+id+"/receive", map[string]any{})
	testutil.ExpectStatus(t, status, http.StatusConflict, body)
	testutil.ExpectCode(t, body, "purchase_list_closed")
	status, body = e.request(t, "admin", "DELETE", "/purchase-lists/"+id+"/items/"+cable, nil)
	testutil.ExpectStatus(t, status, http.StatusConflict, body)
	if got := e.stock(t, e.screws); got != 20 {
		t.Fatalf("a second receipt must not add stock, got %v", got)
	}

	// The site can start a new list now.
	e.create(t)
}

func TestItemThatDidNotArriveRecordsNothing(t *testing.T) {
	e := newTestEnv(t)
	list := e.create(t)
	screws := itemOf(t, list, e.screws)["id"].(string)
	cable := itemOf(t, list, e.cable)["id"].(string)

	status, body := e.request(t, "admin", "POST", "/purchase-lists/"+list["id"].(string)+"/receive",
		map[string]any{"items": []map[string]any{{"item_id": screws, "quantity": 0}, {"item_id": cable, "quantity": 0}}})
	testutil.ExpectStatus(t, status, http.StatusOK, body)
	if got := e.stock(t, e.screws); got != 2 {
		t.Fatalf("nothing arrived, stock should stay at 2, got %v", got)
	}
	if it := itemOf(t, body, e.screws); it["received_quantity"] != 0.0 || it["movement_id"] != nil {
		t.Fatalf("unexpected item: %v", it)
	}
}

func TestParallelReceiptsAddTheStockOnce(t *testing.T) {
	e := newTestEnv(t)
	id := e.create(t)["id"].(string)

	const tries = 8
	var wg sync.WaitGroup
	statuses := make([]int, tries)
	for i := range tries {
		wg.Go(func() {
			statuses[i], _ = e.request(t, "admin", "POST", "/purchase-lists/"+id+"/receive", map[string]any{})
		})
	}
	wg.Wait()

	ok := 0
	for _, s := range statuses {
		switch s {
		case http.StatusOK:
			ok++
		case http.StatusConflict:
		default:
			t.Fatalf("unexpected status %d", s)
		}
	}
	if ok != 1 {
		t.Fatalf("exactly one receipt should win, got %d", ok)
	}
	if got := e.stock(t, e.screws); got != 20 {
		t.Fatalf("expected 20 after one receipt, got %v", got)
	}
}

func TestCancelledListRecordsNothing(t *testing.T) {
	e := newTestEnv(t)
	id := e.create(t)["id"].(string)

	status, body := e.request(t, "admin", "POST", "/purchase-lists/"+id+"/cancel", nil)
	testutil.ExpectStatus(t, status, http.StatusOK, body)
	if body["status"] != "cancelled" {
		t.Fatalf("unexpected list: %v", body)
	}
	status, body = e.request(t, "admin", "POST", "/purchase-lists/"+id+"/receive", map[string]any{})
	testutil.ExpectStatus(t, status, http.StatusConflict, body)
	if got := e.stock(t, e.screws); got != 2 {
		t.Fatalf("a cancelled list changes no stock, got %v", got)
	}

	status, body = e.request(t, "admin", "GET", "/purchase-lists?status=cancelled", nil)
	testutil.ExpectStatus(t, status, http.StatusOK, body)
	if lists, _ := body["lists"].([]any); len(lists) != 1 {
		t.Fatalf("expected 1 cancelled list, got %v", body)
	}
}

func TestExports(t *testing.T) {
	e := newTestEnv(t)
	id := e.create(t)["id"].(string)

	status, ctype, body := e.download(t, "/purchase-lists/"+id+"/export?format=csv&lang=es&tz=America/Bogota")
	if status != http.StatusOK || !strings.HasPrefix(ctype, "text/csv") || !strings.Contains(string(body), "Tornillo M6 x 20") {
		t.Fatalf("csv: %d %s %q", status, ctype, body)
	}
	status, ctype, body = e.download(t, "/purchase-lists/"+id+"/export?format=xlsx")
	if status != http.StatusOK || !strings.Contains(ctype, "spreadsheetml") || !bytes.HasPrefix(body, []byte("PK")) {
		t.Fatalf("xlsx: %d %s", status, ctype)
	}
	status, ctype, body = e.download(t, "/purchase-lists/"+id+"/export?format=pdf&supplier=Ferretería%20Norte")
	if status != http.StatusOK || ctype != "application/pdf" || !bytes.HasPrefix(body, []byte("%PDF-")) {
		t.Fatalf("pdf: %d %s", status, ctype)
	}
	status, _, _ = e.download(t, "/purchase-lists/"+id+"/export?format=doc")
	if status != http.StatusBadRequest {
		t.Fatalf("an unknown format should be 400, got %d", status)
	}
	status, _, _ = e.download(t, "/purchase-lists/"+id+"/export?format=csv&tz=Mars/Base")
	if status != http.StatusBadRequest {
		t.Fatalf("an unknown time zone should be 400, got %d", status)
	}
}

func TestOnlyAdminsUsePurchaseLists(t *testing.T) {
	e := newTestEnv(t)
	status, body := e.request(t, "operator", "POST", "/purchase-lists", map[string]any{"site_id": e.site})
	testutil.ExpectStatus(t, status, http.StatusForbidden, body)
	status, body = e.request(t, "operator", "GET", "/purchase-lists", nil)
	testutil.ExpectStatus(t, status, http.StatusForbidden, body)
}

func TestOtherOrganizationsListsAreNotFound(t *testing.T) {
	e := newTestEnv(t)
	status, body := e.request(t, "admin", "GET", "/purchase-lists/"+uuid.NewString(), nil)
	testutil.ExpectStatus(t, status, http.StatusNotFound, body)
	testutil.ExpectCode(t, body, "purchase_list_not_found")
}

func TestTargetStockIsValidatedOnProducts(t *testing.T) {
	e := newTestEnv(t)
	status, body := e.request(t, "admin", "POST", "/products", map[string]any{
		"sku": "LIJ-80", "name": "Lija 80", "unit": "hoja", "min_stock": 10, "target_stock": 4,
	})
	testutil.ExpectStatus(t, status, http.StatusBadRequest, body)
	if details, _ := body["details"].(map[string]any); details["target_stock"] != "below_min" {
		t.Fatalf("expected target_stock below_min, got %v", body)
	}
	status, body = e.request(t, "admin", "POST", "/products", map[string]any{
		"sku": "LIJ-80", "name": "Lija 80", "unit": "hoja", "min_stock": 10, "target_stock": 40,
	})
	testutil.ExpectStatus(t, status, http.StatusCreated, body)
	if body["target_stock"] != 40.0 {
		t.Fatalf("the target should come back: %v", body)
	}
}
