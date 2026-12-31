package products_test

import (
	"net/http"
	"net/url"
	"testing"

	"github.com/google/uuid"
	"github.com/kev289/trazo/api/tests/integration/testutil"
)

func TestProductsEndToEnd(t *testing.T) {
	e := newTestEnv(t)

	screw := map[string]any{
		"category_id": e.catID,
		"sku":         "SCR-M6-20",
		"name":        "Hex screw M6 x 20",
		"unit":        "unit",
		"attributes":  map[string]any{"diameter_mm": 6, "thread": "standard"},
		"min_stock":   50,
		"barcode":     "7700000000017",
	}

	// Create
	status, created := e.request(t, "POST", "/products", screw)
	testutil.ExpectStatus(t, status, http.StatusCreated, created)
	id := created["id"].(string)

	// Create another one without a category, for the search
	status, body := e.request(t, "POST", "/products", map[string]any{
		"sku": "WIR-2020", "name": "Steel wire rope 2020", "unit": "meter",
	})
	testutil.ExpectStatus(t, status, http.StatusCreated, body)

	// Detail (with stock levels)
	exec(t, e.pool, `INSERT INTO stock_levels (org_id, product_id, site_id, quantity, location) VALUES ($1, $2, $3, 120, 'C0706')`,
		e.orgID, id, e.siteID)
	status, detail := e.request(t, "GET", "/products/"+id, nil)
	testutil.ExpectStatus(t, status, http.StatusOK, detail)
	if levels := detail["stock_levels"].([]any); len(levels) != 1 {
		t.Fatalf("expected 1 stock level, got %v", levels)
	}

	// By code (SKU and barcode)
	for _, code := range []string{"SCR-M6-20", "7700000000017"} {
		status, body = e.request(t, "GET", "/products/code/"+code, nil)
		testutil.ExpectStatus(t, status, http.StatusOK, body)
		if body["id"] != id {
			t.Fatalf("code %s returned another product: %v", code, body)
		}
	}

	// List
	status, list := e.request(t, "GET", "/products?limit=10", nil)
	testutil.ExpectStatus(t, status, http.StatusOK, list)
	if n := len(list["products"].([]any)); n != 2 {
		t.Fatalf("expected 2 products, got %d", n)
	}

	// Search with typos
	searches := map[string]string{
		"scew m6":  "SCR-M6-20", // missing an r
		"wire rop": "WIR-2020",  // missing the final e
		"2020":     "WIR-2020",  // part of the reference
	}
	for q, wantSKU := range searches {
		status, list = e.request(t, "GET", "/products?q="+url.QueryEscape(q), nil)
		testutil.ExpectStatus(t, status, http.StatusOK, list)
		found := list["products"].([]any)
		if len(found) == 0 || found[0].(map[string]any)["sku"] != wantSKU {
			t.Errorf("search %q: expected %s first, got %v", q, wantSKU, found)
		}
	}

	// Update
	screw["name"] = "Galvanized hex screw M6 x 20"
	screw["attributes"] = map[string]any{"diameter_mm": 6, "thread": "reverse"}
	status, body = e.request(t, "PUT", "/products/"+id, screw)
	testutil.ExpectStatus(t, status, http.StatusOK, body)
	if body["name"] != screw["name"] {
		t.Fatalf("the name was not updated: %v", body)
	}
}

func TestProductsErrors(t *testing.T) {
	e := newTestEnv(t)

	base := map[string]any{"sku": "PAP-LETTER", "name": "Letter paper ream", "unit": "ream"}
	status, body := e.request(t, "POST", "/products", base)
	testutil.ExpectStatus(t, status, http.StatusCreated, body)

	cases := []struct {
		name   string
		method string
		path   string
		body   any
		status int
		code   string
	}{
		{"duplicate SKU", "POST", "/products", base, http.StatusConflict, "duplicate_sku"},
		{"missing fields", "POST", "/products", map[string]any{"sku": " "}, http.StatusBadRequest, "invalid_input"},
		{"unknown field", "POST", "/products", map[string]any{"nme": "x"}, http.StatusBadRequest, "invalid_json"},
		{"attributes against the schema", "POST", "/products", map[string]any{
			"category_id": e.catID, "sku": "SCR-X", "name": "Screw", "unit": "unit",
			"attributes": map[string]any{"thread": "left"},
		}, http.StatusBadRequest, "invalid_input"},
		{"category that does not exist", "POST", "/products", map[string]any{
			"category_id": uuid.New(), "sku": "SCR-Y", "name": "Screw", "unit": "unit",
		}, http.StatusBadRequest, "invalid_input"},
		{"does not exist", "GET", "/products/" + uuid.NewString(), nil, http.StatusNotFound, "not_found"},
		{"id that is not a uuid", "GET", "/products/abc", nil, http.StatusNotFound, "not_found"},
		{"code that does not exist", "GET", "/products/code/NOTHING", nil, http.StatusNotFound, "not_found"},
		{"update one that does not exist", "PUT", "/products/" + uuid.NewString(), base, http.StatusNotFound, "not_found"},
		{"invalid page", "GET", "/products?page=0", nil, http.StatusBadRequest, "invalid_page"},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			status, body := e.request(t, c.method, c.path, c.body)
			testutil.ExpectStatus(t, status, c.status, body)
			if body["code"] != c.code {
				t.Errorf("code %v, expected %q", body["code"], c.code)
			}
		})
	}

	// Another organization does not see this one's products.
	t.Run("isolation by organization", func(t *testing.T) {
		req, _ := http.NewRequest("GET", e.srv.URL+"/products/code/PAP-LETTER", nil)
		req.Header.Set("X-Org-ID", uuid.NewString())
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		if res.StatusCode != http.StatusNotFound {
			t.Fatalf("another organization saw the product: status %d", res.StatusCode)
		}
	})

	t.Run("without X-Org-ID", func(t *testing.T) {
		res, err := http.Get(e.srv.URL + "/products")
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		if res.StatusCode != http.StatusBadRequest {
			t.Fatalf("status %d, expected 400", res.StatusCode)
		}
	})
}
