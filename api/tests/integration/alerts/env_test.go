// Integration tests for the minimum stock alerts against a real Postgres:
// the check of a product at a site, the sweep, the LISTEN of the triggers,
// the routes (GET /alerts, acknowledge, the minimum per site) and what
// happens with many movements at once.
//
//	export TRAZO_TEST_DATABASE_URL="postgres://trazo:trazo@localhost:5432/trazo?sslmode=disable"
//	go test ./tests/integration/alerts/
//
// The worker here never runs its global loop (Run sweeps every organization
// in the database, and other test packages share it): the tests call Check
// and Sweep for their own organization instead. Each test creates its own
// organization and deletes it at the end.
package alerts_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/kev289/trazo/api/internal/alerts"
	"github.com/kev289/trazo/api/internal/auth"
	"github.com/kev289/trazo/api/internal/movements"
	"github.com/kev289/trazo/api/internal/platform/db/sqlcdb"
	"github.com/kev289/trazo/api/internal/products"
	"github.com/kev289/trazo/api/tests/integration/testutil"
)

// The product's default minimum in every test.
const productMin = 5

type testEnv struct {
	srv     *httptest.Server
	pool    *pgxpool.Pool
	worker  *alerts.Worker
	orgID   uuid.UUID
	siteA   uuid.UUID // the operator's site
	siteB   uuid.UUID
	product uuid.UUID

	mu     sync.Mutex
	events []alerts.Event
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
	e.exec(t, `INSERT INTO products (id, org_id, sku, name, unit, min_stock) VALUES ($1, $2, 'TOR-M6-20', 'Screw M6 x 20', 'unit', $3)`,
		e.product, e.orgID, productMin)

	repo := alerts.NewRepo(pool)
	e.worker = alerts.NewWorker(repo, alerts.NotifierFunc(func(_ context.Context, ev alerts.Event) {
		e.mu.Lock()
		defer e.mu.Unlock()
		e.events = append(e.events, ev)
	}), alerts.Config{SweepEvery: -1})

	mux := http.NewServeMux()
	movements.NewHandler(movements.NewService(movements.NewRepo(pool))).Register(mux)
	products.NewHandler(products.NewService(products.NewRepo(sqlcdb.New(pool)))).Register(mux)
	alerts.NewHandler(alerts.NewService(repo)).Register(mux)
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

func (e *testEnv) request(t *testing.T, as, method, path string, body any) (int, map[string]any) {
	t.Helper()
	return testutil.RequestAs(t, e.srv.URL, as, method, path, body)
}

// move records a movement as the admin and fails the test if it is refused.
func (e *testEnv) move(t *testing.T, typ string, quantity float64, site uuid.UUID) {
	t.Helper()
	status, body := e.request(t, "admin", "POST", "/movements", map[string]any{
		"product_id":      e.product,
		"site_id":         site,
		"type":            typ,
		"quantity":        quantity,
		"idempotency_key": uuid.NewString(),
	})
	testutil.ExpectStatus(t, status, http.StatusCreated, body)
}

// check runs the worker's check of the product at a site, as a notification would.
func (e *testEnv) check(t *testing.T, site uuid.UUID) {
	t.Helper()
	if err := e.worker.Check(context.Background(), alerts.Scope{OrgID: e.orgID, ProductID: &e.product, SiteID: &site}); err != nil {
		t.Fatal(err)
	}
}

// alertRow is an alert read straight from the table.
type alertRow struct {
	id       uuid.UUID
	quantity float64
	min      float64
}

// active returns the active alerts of the product at a site (0 or 1 rows,
// unless the unique index is broken).
func (e *testEnv) active(t *testing.T, site uuid.UUID) []alertRow {
	t.Helper()
	rows, err := e.pool.Query(context.Background(),
		`SELECT id, quantity, min_quantity FROM stock_alerts WHERE product_id = $1 AND site_id = $2 AND resolved_at IS NULL`,
		e.product, site)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []alertRow
	for rows.Next() {
		var a alertRow
		if err := rows.Scan(&a.id, &a.quantity, &a.min); err != nil {
			t.Fatal(err)
		}
		out = append(out, a)
	}
	return out
}

// countAll counts every alert of the product at a site, resolved included.
func (e *testEnv) countAll(t *testing.T, site uuid.UUID) int {
	t.Helper()
	var n int
	err := e.pool.QueryRow(context.Background(),
		`SELECT count(*) FROM stock_alerts WHERE product_id = $1 AND site_id = $2`, e.product, site).Scan(&n)
	if err != nil {
		t.Fatal(err)
	}
	return n
}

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

func (e *testEnv) eventTypes() []alerts.EventType {
	e.mu.Lock()
	defer e.mu.Unlock()
	out := make([]alerts.EventType, 0, len(e.events))
	for _, ev := range e.events {
		out = append(out, ev.Type)
	}
	return out
}

// expectActive fails unless the product has exactly one active alert at the
// site, and returns it.
func (e *testEnv) expectActive(t *testing.T, site uuid.UUID) alertRow {
	t.Helper()
	got := e.active(t, site)
	if len(got) != 1 {
		t.Fatalf("expected 1 active alert, got %d", len(got))
	}
	return got[0]
}

func (e *testEnv) expectNoActive(t *testing.T, site uuid.UUID) {
	t.Helper()
	if got := e.active(t, site); len(got) != 0 {
		t.Fatalf("expected no active alert, got %v", got)
	}
}
