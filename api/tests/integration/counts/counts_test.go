package counts_test

import (
	"context"
	"net/http"
	"testing"

	"github.com/kev289/trazo/api/tests/integration/testutil"
)

func TestFullCountRecordsTheDifferences(t *testing.T) {
	e := newTestEnv(t)
	c := e.open(t, map[string]any{"kind": "full", "note": "Conteo de enero"})
	if n := len(lines(c)); n != 3 {
		t.Fatalf("a full count covers the 3 products of the site, got %d", n)
	}
	// Ordered by location: B0102, C0706, C0801.
	if lines(c)[0]["sku"] != "GUA-L" || lineOf(t, c, e.screws)["expected_quantity"] != 10.0 {
		t.Fatalf("unexpected lines: %v", c["lines"])
	}

	c = e.count(t, "operator", c, e.screws, 8)
	c = e.count(t, "operator", c, e.nuts, 5)
	screws := lineOf(t, c, e.screws)
	if screws["difference"] != -2.0 || screws["counted_by_name"] != "Oscar" || screws["system_quantity"] != 10.0 {
		t.Fatalf("unexpected line: %v", screws)
	}
	totals := c["totals"].(map[string]any)
	if totals["lines"] != 3.0 || totals["counted"] != 2.0 || totals["with_differences"] != 1.0 {
		t.Fatalf("unexpected totals: %v", totals)
	}

	status, c := e.request(t, "admin", "POST", "/counts/"+c["id"].(string)+"/confirm", map[string]any{})
	testutil.ExpectStatus(t, status, http.StatusOK, c)
	if c["status"] != "confirmed" || c["closed_by_name"] != "Ana" {
		t.Fatalf("unexpected count: %v", c)
	}
	if e.stock(t, e.screws) != 8 || e.stock(t, e.nuts) != 5 || e.stock(t, e.gloves) != 4 {
		t.Fatalf("stocks: %v %v %v", e.stock(t, e.screws), e.stock(t, e.nuts), e.stock(t, e.gloves))
	}
	if lineOf(t, c, e.screws)["movement_id"] == nil || lineOf(t, c, e.nuts)["movement_id"] != nil {
		t.Fatalf("only the line with a difference gets a movement: %v", c["lines"])
	}
	var note string
	if err := e.pool.QueryRow(context.Background(),
		`SELECT note FROM movements WHERE org_id = $1 AND type = 'adjustment'`, e.orgID).Scan(&note); err != nil {
		t.Fatal(err)
	}
	if note != "Conteo de enero" {
		t.Fatalf("the adjustment should carry the count's note, got %q", note)
	}

	// A confirmed count does not change.
	status, body := e.request(t, "admin", "POST", "/counts/"+c["id"].(string)+"/confirm", map[string]any{})
	testutil.ExpectStatus(t, status, http.StatusConflict, body)
	testutil.ExpectCode(t, body, "count_closed")
}

func TestMovementsWhileCountingAreKept(t *testing.T) {
	e := newTestEnv(t)
	c := e.open(t, map[string]any{"kind": "full"})
	c = e.count(t, "admin", c, e.screws, 8) // 2 missing
	e.move(t, e.screws, "out", 3)           // taken after counting: stock 7

	status, c := e.request(t, "admin", "POST", "/counts/"+c["id"].(string)+"/confirm", map[string]any{})
	testutil.ExpectStatus(t, status, http.StatusOK, c)
	if got := e.stock(t, e.screws); got != 5 {
		t.Fatalf("expected 8 counted - 3 taken after = 5, got %v", got)
	}
}

func TestUncountedLinesCanCountAsZero(t *testing.T) {
	e := newTestEnv(t)
	c := e.open(t, map[string]any{"kind": "full"})
	c = e.count(t, "admin", c, e.screws, 10)

	status, c := e.request(t, "admin", "POST", "/counts/"+c["id"].(string)+"/confirm", map[string]any{"uncounted_as_zero": true})
	testutil.ExpectStatus(t, status, http.StatusOK, c)
	if e.stock(t, e.screws) != 10 || e.stock(t, e.nuts) != 0 || e.stock(t, e.gloves) != 0 {
		t.Fatalf("what nobody counted should be 0: %v %v", e.stock(t, e.nuts), e.stock(t, e.gloves))
	}
}

func TestCycleCountsCoverPartOfTheSite(t *testing.T) {
	e := newTestEnv(t)
	c := e.open(t, map[string]any{"kind": "cycle", "location_prefix": "c07"})
	if n := len(lines(c)); n != 1 || lines(c)[0]["sku"] != "TOR-M6" {
		t.Fatalf("the shelf C07 holds only the screws: %v", c["lines"])
	}
	status, body := e.request(t, "admin", "POST", "/counts/"+c["id"].(string)+"/cancel", nil)
	testutil.ExpectStatus(t, status, http.StatusOK, body)

	c = e.open(t, map[string]any{"kind": "cycle", "category_id": e.fasteners})
	if n := len(lines(c)); n != 2 {
		t.Fatalf("the fasteners are screws and nuts, got %d", n)
	}
	e.request(t, "admin", "POST", "/counts/"+c["id"].(string)+"/cancel", nil)

	// "_" is a LIKE wildcard: the prefix is matched literally.
	c = e.open(t, map[string]any{"kind": "cycle", "location_prefix": "C_7"})
	if n := len(lines(c)); n != 0 {
		t.Fatalf("no location starts with C_7, got %d", n)
	}
}

func TestScanningAddsWhatWasNotOnTheCount(t *testing.T) {
	e := newTestEnv(t)
	c := e.open(t, map[string]any{"kind": "cycle", "location_prefix": "C07"})
	status, c := e.request(t, "operator", "POST", "/counts/"+c["id"].(string)+"/lines", map[string]any{"code": "7700000000028", "counted": 6})
	testutil.ExpectStatus(t, status, http.StatusOK, c)
	gloves := lineOf(t, c, e.gloves)
	if gloves["counted_quantity"] != 6.0 || gloves["difference"] != 2.0 {
		t.Fatalf("the scanned gloves should be added and counted: %v", gloves)
	}
	// Scanning a product already on the count changes its number.
	status, c = e.request(t, "operator", "POST", "/counts/"+c["id"].(string)+"/lines", map[string]any{"code": "TOR-M6", "counted": 9})
	testutil.ExpectStatus(t, status, http.StatusOK, c)
	if n := len(lines(c)); n != 2 || lineOf(t, c, e.screws)["counted_quantity"] != 9.0 {
		t.Fatalf("unexpected lines: %v", c["lines"])
	}
	status, body := e.request(t, "operator", "POST", "/counts/"+c["id"].(string)+"/lines", map[string]any{"code": "NOPE", "counted": 1})
	testutil.ExpectStatus(t, status, http.StatusNotFound, body)
	testutil.ExpectCode(t, body, "product_not_found")
}

func TestOneOpenCountPerSite(t *testing.T) {
	e := newTestEnv(t)
	first := e.open(t, map[string]any{"kind": "full"})
	status, body := e.request(t, "admin", "POST", "/counts", map[string]any{"site_id": e.siteA, "kind": "full"})
	testutil.ExpectStatus(t, status, http.StatusConflict, body)
	testutil.ExpectCode(t, body, "count_open")
	if body["details"].(map[string]any)["count_id"] != first["id"] {
		t.Fatalf("the conflict should name the open count: %v", body)
	}
}

func TestWhoMayDoWhat(t *testing.T) {
	e := newTestEnv(t)
	status, body := e.request(t, "operator", "POST", "/counts", map[string]any{"site_id": e.siteA, "kind": "full"})
	testutil.ExpectStatus(t, status, http.StatusForbidden, body)

	c := e.open(t, map[string]any{"kind": "full"})
	id := c["id"].(string)
	// The operator of another site does not see it, and cannot count it.
	status, body = e.request(t, "other", "GET", "/counts/"+id, nil)
	testutil.ExpectStatus(t, status, http.StatusNotFound, body)
	line := lineOf(t, c, e.screws)["id"].(string)
	status, body = e.request(t, "other", "PUT", "/counts/"+id+"/lines/"+line, map[string]any{"counted": 1})
	testutil.ExpectStatus(t, status, http.StatusNotFound, body)
	status, body = e.request(t, "other", "GET", "/counts", nil)
	testutil.ExpectStatus(t, status, http.StatusOK, body)
	if list := body["counts"].([]any); len(list) != 0 {
		t.Fatalf("an operator only lists their site: %v", list)
	}
	// The site's operator counts but does not confirm.
	status, body = e.request(t, "operator", "POST", "/counts/"+id+"/confirm", map[string]any{})
	testutil.ExpectStatus(t, status, http.StatusForbidden, body)
}

func TestInvalidCounts(t *testing.T) {
	e := newTestEnv(t)
	for _, body := range []map[string]any{
		{"site_id": e.siteA, "kind": "cycle"},
		{"site_id": e.siteA, "kind": "full", "location_prefix": "C07"},
		{"site_id": e.siteA, "kind": "weekly"},
	} {
		status, res := e.request(t, "admin", "POST", "/counts", body)
		testutil.ExpectStatus(t, status, http.StatusBadRequest, res)
	}
	c := e.open(t, map[string]any{"kind": "full"})
	line := lineOf(t, c, e.screws)["id"].(string)
	status, res := e.request(t, "admin", "PUT", "/counts/"+c["id"].(string)+"/lines/"+line, map[string]any{"counted": -1})
	testutil.ExpectStatus(t, status, http.StatusBadRequest, res)

	// Clearing a line takes it back to not counted.
	c = e.count(t, "admin", c, e.screws, 3)
	c = e.count(t, "admin", c, e.screws, nil)
	if l := lineOf(t, c, e.screws); l["counted_quantity"] != nil || l["difference"] != nil {
		t.Fatalf("the line should be cleared: %v", l)
	}
}

func TestConfirmRefusesAStockBelowZero(t *testing.T) {
	e := newTestEnv(t)
	c := e.open(t, map[string]any{"kind": "full"})
	c = e.count(t, "admin", c, e.screws, 2) // 8 missing
	e.move(t, e.screws, "out", 5)           // 5 left: 5 - 8 would be -3

	status, body := e.request(t, "admin", "POST", "/counts/"+c["id"].(string)+"/confirm", map[string]any{})
	testutil.ExpectStatus(t, status, http.StatusConflict, body)
	testutil.ExpectCode(t, body, "count_stock_changed")
	if e.stock(t, e.screws) != 5 {
		t.Fatalf("nothing should change, got %v", e.stock(t, e.screws))
	}
}
