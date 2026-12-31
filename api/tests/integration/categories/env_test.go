// Integration tests for categories and their attribute templates against a
// real Postgres. Each test makes its own organization and deletes it at the end.
package categories_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/kev289/trazo/api/internal/auth"
	"github.com/kev289/trazo/api/internal/categories"
	"github.com/kev289/trazo/api/tests/integration/testutil"
)

type testEnv struct {
	srv   *httptest.Server
	pool  *pgxpool.Pool
	orgID uuid.UUID
}

func newTestEnv(t *testing.T) *testEnv {
	t.Helper()
	pool := testutil.Connect(t)
	e := &testEnv{pool: pool, orgID: uuid.New()}
	testutil.DeleteOrgsOnCleanup(t, pool, e.orgID)
	siteID := uuid.New()
	e.exec(t, `INSERT INTO organizations (id, name) VALUES ($1, 'Test org')`, e.orgID)
	e.exec(t, `INSERT INTO sites (id, org_id, name) VALUES ($1, $2, 'Main')`, siteID, e.orgID)

	mux := http.NewServeMux()
	categories.NewHandler(categories.NewService(categories.NewRepo(pool))).Register(mux)
	e.srv = testutil.ServeAs(t, mux, map[string]auth.Session{
		"admin":    {UserID: uuid.New(), OrgID: e.orgID, Role: auth.RoleAdmin},
		"operator": {UserID: uuid.New(), OrgID: e.orgID, Role: auth.RoleOperator, SiteID: &siteID},
	})
	return e
}

func (e *testEnv) exec(t *testing.T, sql string, args ...any) {
	t.Helper()
	testutil.Exec(t, e.pool, sql, args...)
}

func (e *testEnv) request(t *testing.T, as, method, path string, body any) (int, map[string]any) {
	t.Helper()
	return testutil.RequestAs(t, e.srv.URL, as, method, path, body)
}

var fasteners = map[string]any{
	"name": "Fasteners",
	"attribute_schema": []map[string]any{
		{"key": "diameter_mm", "label": "Diameter", "type": "number", "unit": "mm", "required": true},
		{"key": "length_mm", "label": "Length", "type": "number", "unit": "mm"},
		{"key": "head", "label": "Head", "type": "option", "options": []string{"hex", "allen"}},
	},
}
