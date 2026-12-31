// Integration tests for movements and transfers against a real Postgres.
// This is where the transaction and the idempotency are really tested,
// including requests that arrive at the same time.
//
//	export TRAZO_TEST_DATABASE_URL="postgres://trazo:trazo@localhost:5432/trazo?sslmode=disable"
//	go test ./tests/integration/movements/
//
// Each test creates its own organization and deletes it at the end.
package movements_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/kev289/trazo/api/internal/auth"
	"github.com/kev289/trazo/api/internal/movements"
	"github.com/kev289/trazo/api/tests/integration/testutil"
)

type testEnv struct {
	srv     *httptest.Server
	pool    *pgxpool.Pool
	orgID   uuid.UUID
	siteA   uuid.UUID // the operator's site
	siteB   uuid.UUID
	product uuid.UUID
}

func newTestEnv(t *testing.T) *testEnv {
	t.Helper()
	pool := testutil.Connect(t)

	e := &testEnv{pool: pool, orgID: uuid.New(), siteA: uuid.New(), siteB: uuid.New(), product: uuid.New()}
	testutil.DeleteOrgsOnCleanup(t, pool, e.orgID)
	adminID, operatorID := uuid.New(), uuid.New()
	e.exec(t, `INSERT INTO organizations (id, name) VALUES ($1, 'Test org')`, e.orgID)
	e.exec(t, `INSERT INTO sites (id, org_id, name) VALUES ($1, $3, 'Site A'), ($2, $3, 'Site B')`, e.siteA, e.siteB, e.orgID)
	e.exec(t, `INSERT INTO users (id, org_id, name, role, email, password_hash) VALUES ($1, $2, 'Ana', 'admin', $3, 'x')`,
		adminID, e.orgID, adminID.String()+"@test.trazo")
	e.exec(t, `INSERT INTO users (id, org_id, site_id, name, role) VALUES ($1, $2, $3, 'Oscar', 'operator')`,
		operatorID, e.orgID, e.siteA)
	e.exec(t, `INSERT INTO products (id, org_id, sku, name, unit) VALUES ($1, $2, 'TOR-M6-20', 'Screw M6 x 20', 'unit')`,
		e.product, e.orgID)

	mux := http.NewServeMux()
	movements.NewHandler(movements.NewService(movements.NewRepo(pool))).Register(mux)
	e.srv = testutil.ServeAs(t, mux, map[string]auth.Session{
		"admin":    {UserID: adminID, OrgID: e.orgID, Role: auth.RoleAdmin},
		"operator": {UserID: operatorID, OrgID: e.orgID, Role: auth.RoleOperator, SiteID: &e.siteA},
	})
	return e
}

func (e *testEnv) exec(t *testing.T, sql string, args ...any) {
	t.Helper()
	testutil.Exec(t, e.pool, sql, args...)
}

// request sends a request as the given user ("admin", "operator" or "" for
// none). It is safe to call from several goroutines at once.
func (e *testEnv) request(t *testing.T, as, method, path string, body any) (int, map[string]any) {
	t.Helper()
	return testutil.RequestAs(t, e.srv.URL, as, method, path, body)
}

// stock reads the stock straight from the table.
func (e *testEnv) stock(t *testing.T, site uuid.UUID) float64 {
	t.Helper()
	var q float64
	err := e.pool.QueryRow(context.Background(),
		`SELECT coalesce((SELECT quantity FROM stock_levels WHERE product_id = $1 AND site_id = $2), 0)`,
		e.product, site).Scan(&q)
	if err != nil {
		t.Fatal(err)
	}
	return q
}

func (e *testEnv) countMovements(t *testing.T) int {
	t.Helper()
	var n int
	if err := e.pool.QueryRow(context.Background(), `SELECT count(*) FROM movements WHERE org_id = $1`, e.orgID).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// movementSum is the sum of every movement of a site: it must always equal the stock.
func (e *testEnv) movementSum(t *testing.T, site uuid.UUID) float64 {
	t.Helper()
	var q float64
	err := e.pool.QueryRow(context.Background(),
		`SELECT coalesce(sum(quantity), 0) FROM movements WHERE product_id = $1 AND site_id = $2`, e.product, site).Scan(&q)
	if err != nil {
		t.Fatal(err)
	}
	return q
}

func (e *testEnv) movement(typ string, quantity float64, site uuid.UUID) map[string]any {
	return map[string]any{
		"product_id":      e.product,
		"site_id":         site,
		"type":            typ,
		"quantity":        quantity,
		"idempotency_key": uuid.NewString(),
	}
}
