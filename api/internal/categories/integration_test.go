package categories

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/kev289/trazo/api/internal/auth"
	"github.com/kev289/trazo/api/internal/platform/db"
)

// Integration tests against a real Postgres (migrations applied). Without
// TRAZO_TEST_DATABASE_URL they are skipped. Each test makes its own
// organization and deletes it at the end.

type testEnv struct {
	srv      *httptest.Server
	pool     *pgxpool.Pool
	orgID    uuid.UUID
	admin    auth.Session
	operator auth.Session
}

func newTestEnv(t *testing.T) *testEnv {
	t.Helper()
	dbURL := os.Getenv("TRAZO_TEST_DATABASE_URL")
	if dbURL == "" {
		t.Skip("TRAZO_TEST_DATABASE_URL is not set; skipping the integration test")
	}
	pool, err := db.Connect(context.Background(), dbURL)
	if err != nil {
		t.Fatal(err)
	}
	e := &testEnv{pool: pool, orgID: uuid.New()}
	siteID := uuid.New()
	e.exec(t, `INSERT INTO organizations (id, name) VALUES ($1, 'Test org')`, e.orgID)
	e.exec(t, `INSERT INTO sites (id, org_id, name) VALUES ($1, $2, 'Main')`, siteID, e.orgID)
	e.admin = auth.Session{UserID: uuid.New(), OrgID: e.orgID, Role: auth.RoleAdmin}
	e.operator = auth.Session{UserID: uuid.New(), OrgID: e.orgID, Role: auth.RoleOperator, SiteID: &siteID}

	mux := http.NewServeMux()
	NewHandler(NewService(NewRepo(pool))).Register(mux)
	e.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Plays the role of the auth middleware: X-Test-As says who is asking.
		switch r.Header.Get("X-Test-As") {
		case "admin":
			r = r.WithContext(auth.WithSession(r.Context(), e.admin))
		case "operator":
			r = r.WithContext(auth.WithSession(r.Context(), e.operator))
		}
		mux.ServeHTTP(w, r)
	}))

	t.Cleanup(func() {
		e.srv.Close()
		e.exec(t, `DELETE FROM products WHERE org_id = $1`, e.orgID)
		e.exec(t, `DELETE FROM categories WHERE org_id = $1`, e.orgID)
		e.exec(t, `DELETE FROM sites WHERE org_id = $1`, e.orgID)
		e.exec(t, `DELETE FROM organizations WHERE id = $1`, e.orgID)
		pool.Close()
	})
	return e
}

func (e *testEnv) exec(t *testing.T, sql string, args ...any) {
	t.Helper()
	if _, err := e.pool.Exec(context.Background(), sql, args...); err != nil {
		t.Fatalf("running %q: %v", sql, err)
	}
}

func (e *testEnv) request(t *testing.T, as, method, path string, body any) (int, map[string]any) {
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
	req.Header.Set("X-Test-As", as)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	out := map[string]any{}
	if res.StatusCode != http.StatusNoContent {
		if err := json.NewDecoder(res.Body).Decode(&out); err != nil {
			t.Fatalf("%s %s: the response is not JSON: %v", method, path, err)
		}
	}
	return res.StatusCode, out
}

func expectStatus(t *testing.T, got, want int, body map[string]any) {
	t.Helper()
	if got != want {
		t.Fatalf("status %d, expected %d; body: %v", got, want, body)
	}
}

var fasteners = map[string]any{
	"name": "Fasteners",
	"attribute_schema": []map[string]any{
		{"key": "diameter_mm", "label": "Diameter", "type": "number", "unit": "mm", "required": true},
		{"key": "length_mm", "label": "Length", "type": "number", "unit": "mm"},
		{"key": "head", "label": "Head", "type": "option", "options": []string{"hex", "allen"}},
	},
}

func TestCategoriesCRUD(t *testing.T) {
	e := newTestEnv(t)

	// Create (admin)
	status, created := e.request(t, "admin", "POST", "/categories", fasteners)
	expectStatus(t, status, http.StatusCreated, created)
	id := created["id"].(string)
	if n := len(created["attribute_schema"].([]any)); n != 3 {
		t.Fatalf("expected 3 fields, got %v", created)
	}

	// Same name again: 409
	status, body := e.request(t, "admin", "POST", "/categories", fasteners)
	expectStatus(t, status, http.StatusConflict, body)
	if body["code"] != "duplicate_category" {
		t.Fatalf("expected duplicate_category, got %v", body)
	}

	// An invalid template: 400 with the exact row
	status, body = e.request(t, "admin", "POST", "/categories", map[string]any{
		"name":             "Broken",
		"attribute_schema": []map[string]any{{"key": "Head", "label": "Head", "type": "option"}},
	})
	expectStatus(t, status, http.StatusBadRequest, body)
	details := body["details"].(map[string]any)
	if details["attribute_schema.0.key"] != "invalid_attribute_key" || details["attribute_schema.0.options"] != "options_required" {
		t.Fatalf("unexpected details: %v", details)
	}

	// The operator can read but not write
	status, list := e.request(t, "operator", "GET", "/categories", nil)
	expectStatus(t, status, http.StatusOK, list)
	if n := len(list["categories"].([]any)); n != 1 {
		t.Fatalf("expected 1 category, got %v", list)
	}
	status, body = e.request(t, "operator", "POST", "/categories", map[string]any{"name": "Mine"})
	expectStatus(t, status, http.StatusForbidden, body)

	// A category without a template is fine
	status, stationery := e.request(t, "admin", "POST", "/categories", map[string]any{"name": "Stationery"})
	expectStatus(t, status, http.StatusCreated, stationery)
	if s := stationery["attribute_schema"].([]any); len(s) != 0 {
		t.Fatalf("expected an empty template, got %v", s)
	}

	// Natural order in the list: "Bin 2" before "Bin 10"
	for _, name := range []string{"Bin 10", "Bin 2"} {
		status, body = e.request(t, "admin", "POST", "/categories", map[string]any{"name": name})
		expectStatus(t, status, http.StatusCreated, body)
	}
	_, list = e.request(t, "admin", "GET", "/categories", nil)
	var names []string
	for _, c := range list["categories"].([]any) {
		names = append(names, c.(map[string]any)["name"].(string))
	}
	if names[0] != "Bin 2" || names[1] != "Bin 10" {
		t.Fatalf("expected natural order, got %v", names)
	}

	// Get
	status, body = e.request(t, "operator", "GET", "/categories/"+id, nil)
	expectStatus(t, status, http.StatusOK, body)

	// Delete one without products
	status, body = e.request(t, "admin", "DELETE", "/categories/"+stationery["id"].(string), nil)
	expectStatus(t, status, http.StatusNoContent, body)
	status, body = e.request(t, "admin", "GET", "/categories/"+stationery["id"].(string), nil)
	expectStatus(t, status, http.StatusNotFound, body)
}

func TestTemplateChangesMustFitTheProducts(t *testing.T) {
	e := newTestEnv(t)
	_, created := e.request(t, "admin", "POST", "/categories", fasteners)
	id := created["id"].(string)

	// Two products that use the category; the second one has no length.
	e.exec(t, `INSERT INTO products (org_id, category_id, sku, name, unit, attributes) VALUES
		($1, $2, 'S-1', 'Screw M6 x 20', 'unit', '{"diameter_mm": 6, "length_mm": 20, "head": "hex"}'),
		($1, $2, 'S-2', 'Screw M8', 'unit', '{"diameter_mm": 8}')`, e.orgID, id)

	// The list counts them
	_, body := e.request(t, "admin", "GET", "/categories/"+id, nil)
	if body["product_count"] != float64(2) {
		t.Fatalf("expected product_count 2, got %v", body)
	}

	// Making the length required breaks S-2: 409 with what fails
	breaking := map[string]any{
		"name": "Fasteners",
		"attribute_schema": []map[string]any{
			{"key": "diameter_mm", "label": "Diameter", "type": "number", "unit": "mm", "required": true},
			{"key": "length_mm", "label": "Length", "type": "number", "unit": "mm", "required": true},
			{"key": "head", "label": "Head", "type": "option", "options": []string{"hex", "allen"}},
		},
	}
	status, body := e.request(t, "admin", "PUT", "/categories/"+id, breaking)
	expectStatus(t, status, http.StatusConflict, body)
	details := body["details"].(map[string]any)
	if body["code"] != "schema_breaks_products" || details["products"] != "1" || details["attributes.length_mm"] != "required" {
		t.Fatalf("unexpected conflict: %v", body)
	}

	// Removing the "hex" option breaks S-1
	noHex := map[string]any{
		"name": "Fasteners",
		"attribute_schema": []map[string]any{
			{"key": "diameter_mm", "label": "Diameter", "type": "number", "required": true},
			{"key": "length_mm", "label": "Length", "type": "number"},
			{"key": "head", "label": "Head", "type": "option", "options": []string{"allen"}},
		},
	}
	status, body = e.request(t, "admin", "PUT", "/categories/"+id, noHex)
	expectStatus(t, status, http.StatusConflict, body)
	if body["details"].(map[string]any)["attributes.head"] != "invalid_option" {
		t.Fatalf("unexpected conflict: %v", body)
	}

	// A change that fits (new optional field, new option, new label): 200
	fits := map[string]any{
		"name": "Screws and bolts",
		"attribute_schema": []map[string]any{
			{"key": "diameter_mm", "label": "Thread diameter", "type": "number", "unit": "mm", "required": true},
			{"key": "length_mm", "label": "Length", "type": "number", "unit": "mm"},
			{"key": "head", "label": "Head", "type": "option", "options": []string{"hex", "allen", "phillips"}},
			{"key": "standard", "label": "Standard", "type": "text"},
		},
	}
	status, body = e.request(t, "admin", "PUT", "/categories/"+id, fits)
	expectStatus(t, status, http.StatusOK, body)
	if body["name"] != "Screws and bolts" || len(body["attribute_schema"].([]any)) != 4 {
		t.Fatalf("unexpected update: %v", body)
	}

	// A category in use cannot be deleted
	status, body = e.request(t, "admin", "DELETE", "/categories/"+id, nil)
	expectStatus(t, status, http.StatusConflict, body)
	if body["code"] != "category_in_use" {
		t.Fatalf("expected category_in_use, got %v", body)
	}
}

func TestCategoriesOfAnotherOrganizationAreInvisible(t *testing.T) {
	a := newTestEnv(t)
	b := newTestEnv(t)
	_, created := a.request(t, "admin", "POST", "/categories", fasteners)
	id := created["id"].(string)

	for _, method := range []string{"GET", "PUT", "DELETE"} {
		status, body := b.request(t, "admin", method, "/categories/"+id, fasteners)
		expectStatus(t, status, http.StatusNotFound, body)
	}
}
