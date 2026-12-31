package products_test

import (
	"net/http"
	"net/url"
	"testing"

	"github.com/google/uuid"

	"github.com/kev289/trazo/api/tests/integration/testutil"
)

// The list filters (site, category, stock state) and the stock columns that
// the products screen shows.
func TestListFiltersAndStock(t *testing.T) {
	e := newTestEnv(t)
	north := uuid.New()
	closed := uuid.New()
	exec(t, e.pool, `INSERT INTO sites (id, org_id, name) VALUES ($1, $2, 'North plant')`, north, e.orgID)
	exec(t, e.pool, `INSERT INTO sites (id, org_id, name, active) VALUES ($1, $2, 'Closed site', false)`, closed, e.orgID)

	create := func(sku string, minStock float64, category *uuid.UUID) uuid.UUID {
		t.Helper()
		body := map[string]any{"sku": sku, "name": "Item " + sku, "unit": "unit", "min_stock": minStock}
		if category != nil {
			body["category_id"] = category.String()
			body["attributes"] = map[string]any{"diameter_mm": 6}
		}
		status, p := e.request(t, "POST", "/products", body)
		testutil.ExpectStatus(t, status, http.StatusCreated, p)
		return uuid.MustParse(p["id"].(string))
	}
	stock := func(product, site uuid.UUID, quantity float64, min *float64) {
		t.Helper()
		exec(t, e.pool, `INSERT INTO stock_levels (org_id, product_id, site_id, quantity, min_quantity) VALUES ($1, $2, $3, $4, $5)`,
			e.orgID, product, site, quantity, min)
	}

	// TRZ-001: plenty at the warehouse, nothing at North. Fine overall, out at North.
	a := create("TRZ-001", 5, &e.catID)
	stock(a, e.siteID, 40, nil)
	// TRZ-002: at its minimum (5) at the warehouse: low.
	b := create("TRZ-002", 5, nil)
	stock(b, e.siteID, 5, nil)
	stock(b, north, 20, nil)
	// TRZ-003: never stocked: out everywhere.
	create("TRZ-003", 0, &e.catID)
	// TRZ-004: its only stock is at an inactive site, which does not count.
	d := create("TRZ-004", 0, nil)
	stock(d, closed, 9, nil)
	// TRZ-005: North has its own minimum (30) and is below it.
	f := create("TRZ-005", 1, nil)
	stock(f, north, 25, ptr(30))

	type row struct {
		state string
		stock float64
		sites int
	}
	list := func(query url.Values) map[string]row {
		t.Helper()
		query.Set("limit", "50")
		status, body := e.request(t, "GET", "/products?"+query.Encode(), nil)
		testutil.ExpectStatus(t, status, http.StatusOK, body)
		out := map[string]row{}
		for _, item := range body["products"].([]any) {
			p := item.(map[string]any)
			out[p["sku"].(string)] = row{
				state: p["stock_state"].(string),
				stock: p["stock"].(float64),
				sites: len(p["stock_by_site"].([]any)),
			}
		}
		return out
	}

	all := list(url.Values{})
	want := map[string]row{
		"TRZ-001": {"ok", 40, 1},
		"TRZ-002": {"low", 25, 2},
		"TRZ-003": {"out", 0, 0},
		"TRZ-004": {"out", 0, 0},
		"TRZ-005": {"low", 25, 1},
	}
	for sku, w := range want {
		if all[sku] != w {
			t.Errorf("all sites, %s = %+v, want %+v", sku, all[sku], w)
		}
	}

	atNorth := list(url.Values{"site_id": {north.String()}})
	if atNorth["TRZ-001"].state != "out" || atNorth["TRZ-002"].state != "ok" || atNorth["TRZ-002"].stock != 20 {
		t.Errorf("at North = %+v", atNorth)
	}

	expectSKUs := func(name string, got map[string]row, want ...string) {
		t.Helper()
		if len(got) != len(want) {
			t.Errorf("%s: got %v, want %v", name, got, want)
			return
		}
		for _, sku := range want {
			if _, ok := got[sku]; !ok {
				t.Errorf("%s: missing %s in %v", name, sku, got)
			}
		}
	}
	expectSKUs("low", list(url.Values{"stock": {"low"}}), "TRZ-002", "TRZ-005")
	expectSKUs("out", list(url.Values{"stock": {"out"}}), "TRZ-003", "TRZ-004")
	expectSKUs("out at North", list(url.Values{"stock": {"out"}, "site_id": {north.String()}}), "TRZ-001", "TRZ-003", "TRZ-004")
	expectSKUs("category", list(url.Values{"category_id": {e.catID.String()}}), "TRZ-001", "TRZ-003")
	expectSKUs("category + out", list(url.Values{"category_id": {e.catID.String()}, "stock": {"out"}}), "TRZ-003")
	// The search takes the same filters.
	expectSKUs("search + low", list(url.Values{"q": {"TRZ"}, "stock": {"low"}}), "TRZ-002", "TRZ-005")

	// Bad input says what is wrong instead of showing everything.
	status, body := e.request(t, "GET", "/products?stock=empty", nil)
	testutil.ExpectStatus(t, status, http.StatusBadRequest, body)
	status, body = e.request(t, "GET", "/products?site_id=nope&category_id=nope", nil)
	testutil.ExpectStatus(t, status, http.StatusBadRequest, body)
	if d := body["details"].(map[string]any); d["site_id"] != "unknown" || d["category_id"] != "unknown" {
		t.Errorf("details = %v", d)
	}
	status, body = e.request(t, "GET", "/products?site_id="+uuid.NewString(), nil)
	testutil.ExpectStatus(t, status, http.StatusNotFound, body)
}

func ptr(f float64) *float64 { return &f }
