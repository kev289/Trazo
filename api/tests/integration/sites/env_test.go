// Integration tests for sites against a real Postgres. They wire sites,
// movements and users together, because deactivating a site is a promise the
// other two modules have to keep.
package sites_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/kev289/trazo/api/internal/auth"
	"github.com/kev289/trazo/api/internal/movements"
	"github.com/kev289/trazo/api/internal/sites"
	"github.com/kev289/trazo/api/internal/users"
	"github.com/kev289/trazo/api/tests/integration/testutil"
)

type testEnv struct {
	srv     *httptest.Server
	pool    *pgxpool.Pool
	orgID   uuid.UUID
	main    uuid.UUID // site of the operator
	product uuid.UUID
}

func newTestEnv(t *testing.T) *testEnv {
	t.Helper()
	pool := testutil.Connect(t)
	e := &testEnv{pool: pool, orgID: uuid.New(), main: uuid.New(), product: uuid.New()}
	testutil.DeleteOrgsOnCleanup(t, pool, e.orgID)
	adminID, operatorID := uuid.New(), uuid.New()
	e.exec(t, `INSERT INTO organizations (id, name) VALUES ($1, 'Test org')`, e.orgID)
	e.exec(t, `INSERT INTO sites (id, org_id, name) VALUES ($1, $2, 'Main warehouse')`, e.main, e.orgID)
	e.exec(t, `INSERT INTO users (id, org_id, name, role, email, password_hash) VALUES ($1, $2, 'Ana', 'admin', $3, 'x')`,
		adminID, e.orgID, adminID.String()+"@test.trazo")
	e.exec(t, `INSERT INTO users (id, org_id, site_id, name, role, badge) VALUES ($1, $2, $3, 'Oscar', 'operator', $4)`,
		operatorID, e.orgID, e.main, operatorID.String())
	e.exec(t, `INSERT INTO products (id, org_id, sku, name, unit) VALUES ($1, $2, 'P-1', 'Paper ream', 'unit')`, e.product, e.orgID)

	mux := http.NewServeMux()
	sites.NewHandler(sites.NewService(sites.NewRepo(pool))).Register(mux)
	movements.NewHandler(movements.NewService(movements.NewRepo(pool))).Register(mux)
	users.NewHandler(users.NewService(users.NewRepo(pool))).Register(mux)
	e.srv = testutil.ServeAs(t, mux, map[string]auth.Session{
		"admin":    {UserID: adminID, OrgID: e.orgID, Role: auth.RoleAdmin},
		"operator": {UserID: operatorID, OrgID: e.orgID, Role: auth.RoleOperator, SiteID: &e.main},
	})
	return e
}

func (e *testEnv) exec(t *testing.T, sql string, args ...any) {
	t.Helper()
	testutil.Exec(t, e.pool, sql, args...)
}

// request is safe from several goroutines (t.Errorf, not t.Fatal).
func (e *testEnv) request(t *testing.T, as, method, path string, body any) (int, map[string]any) {
	t.Helper()
	return testutil.RequestAs(t, e.srv.URL, as, method, path, body)
}

func (e *testEnv) movement(t *testing.T, site string, typ string, qty float64) (int, map[string]any) {
	t.Helper()
	return e.request(t, "admin", "POST", "/movements", map[string]any{
		"product_id": e.product, "site_id": site, "type": typ, "quantity": qty, "idempotency_key": uuid.NewString(),
	})
}

func siteNames(list map[string]any) []string {
	var names []string
	for _, s := range list["sites"].([]any) {
		names = append(names, s.(map[string]any)["name"].(string))
	}
	return names
}
