// Integration tests for products: the routes end to end against a real
// Postgres. Each test creates its own organization with a random id and
// deletes it at the end, so it does not collide with other data.
package products_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/kev289/trazo/api/internal/auth"
	"github.com/kev289/trazo/api/internal/platform/db/sqlcdb"
	"github.com/kev289/trazo/api/internal/products"
	"github.com/kev289/trazo/api/tests/integration/testutil"
)

type testEnv struct {
	srv    *httptest.Server
	pool   *pgxpool.Pool
	orgID  uuid.UUID
	catID  uuid.UUID // "Fasteners" category with a schema
	siteID uuid.UUID
}

func newTestEnv(t *testing.T) *testEnv {
	t.Helper()
	pool := testutil.Connect(t)

	e := &testEnv{pool: pool, orgID: uuid.New(), catID: uuid.New(), siteID: uuid.New()}
	testutil.DeleteOrgsOnCleanup(t, pool, e.orgID)
	exec(t, pool, `INSERT INTO organizations (id, name) VALUES ($1, 'Test org')`, e.orgID)
	exec(t, pool, `INSERT INTO sites (id, org_id, name) VALUES ($1, $2, 'Central warehouse')`, e.siteID, e.orgID)
	exec(t, pool, `INSERT INTO categories (id, org_id, name, attribute_schema) VALUES ($1, $2, 'Fasteners', $3)`,
		e.catID, e.orgID, `[
			{"key": "diameter_mm", "label": "Diameter", "type": "number", "required": true},
			{"key": "thread", "label": "Thread", "type": "option", "options": ["standard", "reverse"]}
		]`)

	mux := http.NewServeMux()
	products.NewHandler(products.NewService(products.NewRepo(sqlcdb.New(pool)))).Register(mux)
	e.srv = httptest.NewServer(orgFromHeader(mux))
	t.Cleanup(e.srv.Close)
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
	testutil.Exec(t, pool, sql, args...)
}

// request sends a request to the test API as this organization and returns
// the status code and the body already decoded into a map.
func (e *testEnv) request(t *testing.T, method, path string, body any) (int, map[string]any) {
	t.Helper()
	return testutil.Request(t, e.srv.URL, method, path, body, "X-Org-ID", e.orgID.String())
}
