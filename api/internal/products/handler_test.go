package products

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/kev289/trazo/api/internal/auth"
	"github.com/kev289/trazo/api/internal/platform/db"
	"github.com/kev289/trazo/api/internal/platform/db/sqlcdb"
)

// Integration tests: they test the routes end to end against a real Postgres
// (with the migrations already applied). Without a database they are skipped.
//
//	export TRAZO_TEST_DATABASE_URL="postgres://trazo:trazo@localhost:5432/trazo?sslmode=disable"
//	go test ./...
//
// Each test creates its own organization with a random id and deletes it at
// the end, so it does not collide with other data in the database.

type testEnv struct {
	srv    *httptest.Server
	pool   *pgxpool.Pool
	orgID  uuid.UUID
	catID  uuid.UUID // "Fasteners" category with a schema
	siteID uuid.UUID
}

func newTestEnv(t *testing.T) *testEnv {
	t.Helper()
	dbURL := os.Getenv("TRAZO_TEST_DATABASE_URL")
	if dbURL == "" {
		t.Skip("TRAZO_TEST_DATABASE_URL is not set; skipping the integration test")
	}

	ctx := context.Background()
	pool, err := db.Connect(ctx, dbURL)
	if err != nil {
		t.Fatal(err)
	}

	e := &testEnv{pool: pool, orgID: uuid.New(), catID: uuid.New(), siteID: uuid.New()}
	exec(t, pool, `INSERT INTO organizations (id, name) VALUES ($1, 'Test org')`, e.orgID)
	exec(t, pool, `INSERT INTO sites (id, org_id, name) VALUES ($1, $2, 'Central warehouse')`, e.siteID, e.orgID)
	exec(t, pool, `INSERT INTO categories (id, org_id, name, attribute_schema) VALUES ($1, $2, 'Fasteners', $3)`,
		e.catID, e.orgID, `[
			{"key": "diameter_mm", "label": "Diameter", "type": "number", "required": true},
			{"key": "thread", "label": "Thread", "type": "option", "options": ["standard", "reverse"]}
		]`)

	mux := http.NewServeMux()
	NewHandler(NewService(NewRepo(sqlcdb.New(pool)))).Register(mux)
	e.srv = httptest.NewServer(orgFromHeader(mux))

	// t.Cleanup runs at the end of the test, pass or fail. Rows are deleted in
	// reverse order because nothing is deleted in cascade.
	t.Cleanup(func() {
		e.srv.Close()
		exec(t, pool, `DELETE FROM stock_levels WHERE org_id = $1`, e.orgID)
		exec(t, pool, `DELETE FROM products WHERE org_id = $1`, e.orgID)
		exec(t, pool, `DELETE FROM categories WHERE org_id = $1`, e.orgID)
		exec(t, pool, `DELETE FROM sites WHERE org_id = $1`, e.orgID)
		exec(t, pool, `DELETE FROM organizations WHERE id = $1`, e.orgID)
		pool.Close()
	})
	return e
}

// orgFromHeader does in tests what the auth middleware does in dev mode: it
// takes X-Org-ID and puts that organization in the context. That way these
// tests exercise products without signing up a company and logging in.
func orgFromHeader(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if id, err := uuid.Parse(r.Header.Get("X-Org-ID")); err == nil {
			r = r.WithContext(auth.WithSession(r.Context(), auth.Session{OrgID: id}))
		}
		next.ServeHTTP(w, r)
	})
}

func exec(t *testing.T, pool *pgxpool.Pool, sql string, args ...any) {
	t.Helper()
	if _, err := pool.Exec(context.Background(), sql, args...); err != nil {
		t.Fatalf("running %q: %v", sql, err)
	}
}

// request sends a request to the test API and returns the status code and the
// body already decoded into a map.
func (e *testEnv) request(t *testing.T, method, path string, body any) (int, map[string]any) {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			t.Fatal(err)
		}
	}
	req, err := http.NewRequest(method, e.srv.URL+path, &buf)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("X-Org-ID", e.orgID.String())
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()

	var out map[string]any
	if err := json.NewDecoder(res.Body).Decode(&out); err != nil {
		t.Fatalf("%s %s: the response is not JSON: %v", method, path, err)
	}
	return res.StatusCode, out
}

func expectStatus(t *testing.T, got, want int, body map[string]any) {
	t.Helper()
	if got != want {
		t.Fatalf("status %d, expected %d; body: %v", got, want, body)
	}
}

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
	expectStatus(t, status, http.StatusCreated, created)
	id := created["id"].(string)

	// Create another one without a category, for the search
	status, body := e.request(t, "POST", "/products", map[string]any{
		"sku": "WIR-2020", "name": "Steel wire rope 2020", "unit": "meter",
	})
	expectStatus(t, status, http.StatusCreated, body)

	// Detail (with stock levels)
	exec(t, e.pool, `INSERT INTO stock_levels (org_id, product_id, site_id, quantity, location) VALUES ($1, $2, $3, 120, 'C0706')`,
		e.orgID, id, e.siteID)
	status, detail := e.request(t, "GET", "/products/"+id, nil)
	expectStatus(t, status, http.StatusOK, detail)
	if levels := detail["stock_levels"].([]any); len(levels) != 1 {
		t.Fatalf("expected 1 stock level, got %v", levels)
	}

	// By code (SKU and barcode)
	for _, code := range []string{"SCR-M6-20", "7700000000017"} {
		status, body = e.request(t, "GET", "/products/code/"+code, nil)
		expectStatus(t, status, http.StatusOK, body)
		if body["id"] != id {
			t.Fatalf("code %s returned another product: %v", code, body)
		}
	}

	// List
	status, list := e.request(t, "GET", "/products?limit=10", nil)
	expectStatus(t, status, http.StatusOK, list)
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
		expectStatus(t, status, http.StatusOK, list)
		found := list["products"].([]any)
		if len(found) == 0 || found[0].(map[string]any)["sku"] != wantSKU {
			t.Errorf("search %q: expected %s first, got %v", q, wantSKU, found)
		}
	}

	// Update
	screw["name"] = "Galvanized hex screw M6 x 20"
	screw["attributes"] = map[string]any{"diameter_mm": 6, "thread": "reverse"}
	status, body = e.request(t, "PUT", "/products/"+id, screw)
	expectStatus(t, status, http.StatusOK, body)
	if body["name"] != screw["name"] {
		t.Fatalf("the name was not updated: %v", body)
	}
}

func TestProductsErrors(t *testing.T) {
	e := newTestEnv(t)

	base := map[string]any{"sku": "PAP-LETTER", "name": "Letter paper ream", "unit": "ream"}
	status, body := e.request(t, "POST", "/products", base)
	expectStatus(t, status, http.StatusCreated, body)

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
			expectStatus(t, status, c.status, body)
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
