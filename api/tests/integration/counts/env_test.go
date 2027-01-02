// Integration tests of the physical counts against a real Postgres: what a
// count covers, counting by line and by code, confirming the differences as
// adjustments, the movements made while counting, and who may do what.
//
//	export TRAZO_TEST_DATABASE_URL="postgres://trazo:trazo@localhost:5432/trazo?sslmode=disable"
//	go test ./tests/integration/counts/
package counts_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/kev289/trazo/api/internal/auth"
	"github.com/kev289/trazo/api/internal/counts"
	"github.com/kev289/trazo/api/internal/movements"
	"github.com/kev289/trazo/api/tests/integration/testutil"
)

type testEnv struct {
	srv                  *httptest.Server
	pool                 *pgxpool.Pool
	orgID                uuid.UUID
	siteA, siteB         uuid.UUID
	screws, nuts, gloves uuid.UUID
	fasteners            uuid.UUID // the category of screws and nuts
}

// At site A: screws 10 at C0706, nuts 5 at C0801 (both fasteners), gloves 4 at B0102.
func newTestEnv(t *testing.T) *testEnv {
	t.Helper()
	pool := testutil.Connect(t)
	e := &testEnv{pool: pool, orgID: uuid.New(), siteA: uuid.New(), siteB: uuid.New(),
		screws: uuid.New(), nuts: uuid.New(), gloves: uuid.New(), fasteners: uuid.New()}
	testutil.DeleteOrgsOnCleanup(t, pool, e.orgID)
	adminID, operatorID, otherOp := uuid.New(), uuid.New(), uuid.New()
	e.exec(t, `INSERT INTO organizations (id, name) VALUES ($1, 'Test org')`, e.orgID)
	e.exec(t, `INSERT INTO sites (id, org_id, name) VALUES ($1, $3, 'Bodega Norte'), ($2, $3, 'Bodega Sur')`, e.siteA, e.siteB, e.orgID)
	e.exec(t, `INSERT INTO users (id, org_id, name, role, email, password_hash) VALUES ($1, $2, 'Ana', 'admin', $3, 'x')`, adminID, e.orgID, testutil.NewEmail())
	e.exec(t, `INSERT INTO users (id, org_id, site_id, name, role) VALUES ($1, $2, $3, 'Oscar', 'operator'), ($4, $2, $5, 'Sara', 'operator')`,
		operatorID, e.orgID, e.siteA, otherOp, e.siteB)
	e.exec(t, `INSERT INTO categories (id, org_id, name) VALUES ($1, $2, 'Tornillería')`, e.fasteners, e.orgID)
	e.exec(t, `INSERT INTO products (id, org_id, category_id, sku, name, unit, barcode) VALUES
		($1, $4, $5, 'TOR-M6', 'Tornillo M6', 'und', '7700000000011'),
		($2, $4, $5, 'TUE-M6', 'Tuerca M6', 'und', NULL),
		($3, $4, NULL, 'GUA-L', 'Guantes L', 'par', '7700000000028')`, e.screws, e.nuts, e.gloves, e.orgID, e.fasteners)

	mux := http.NewServeMux()
	movements.NewHandler(movements.NewService(movements.NewRepo(pool))).Register(mux)
	counts.NewHandler(counts.NewService(counts.NewRepo(pool))).Register(mux)
	e.srv = testutil.ServeAs(t, mux, map[string]auth.Session{
		"admin":    {UserID: adminID, OrgID: e.orgID, Role: auth.RoleAdmin},
		"operator": {UserID: operatorID, OrgID: e.orgID, Role: auth.RoleOperator, SiteID: &e.siteA},
		"other":    {UserID: otherOp, OrgID: e.orgID, Role: auth.RoleOperator, SiteID: &e.siteB},
	})

	e.move(t, e.screws, "in", 10)
	e.move(t, e.nuts, "in", 5)
	e.move(t, e.gloves, "in", 4)
	e.exec(t, `UPDATE stock_levels SET location = 'C0706' WHERE product_id = $1`, e.screws)
	e.exec(t, `UPDATE stock_levels SET location = 'C0801' WHERE product_id = $1`, e.nuts)
	e.exec(t, `UPDATE stock_levels SET location = 'B0102' WHERE product_id = $1`, e.gloves)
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

func (e *testEnv) move(t *testing.T, product uuid.UUID, typ string, quantity float64) {
	t.Helper()
	status, body := e.request(t, "admin", "POST", "/movements", map[string]any{
		"product_id": product, "site_id": e.siteA, "type": typ, "quantity": quantity, "idempotency_key": uuid.NewString(),
	})
	testutil.ExpectStatus(t, status, http.StatusCreated, body)
}

func (e *testEnv) open(t *testing.T, body map[string]any) map[string]any {
	t.Helper()
	body["site_id"] = e.siteA
	status, res := e.request(t, "admin", "POST", "/counts", body)
	testutil.ExpectStatus(t, status, http.StatusCreated, res)
	return res
}

func (e *testEnv) stock(t *testing.T, product uuid.UUID) float64 {
	t.Helper()
	var q float64
	if err := e.pool.QueryRow(context.Background(),
		`SELECT coalesce((SELECT quantity FROM stock_levels WHERE product_id = $1 AND site_id = $2), 0)`, product, e.siteA).Scan(&q); err != nil {
		t.Fatal(err)
	}
	return q
}

func lines(c map[string]any) []map[string]any {
	raw, _ := c["lines"].([]any)
	out := make([]map[string]any, 0, len(raw))
	for _, l := range raw {
		out = append(out, l.(map[string]any))
	}
	return out
}

func lineOf(t *testing.T, c map[string]any, product uuid.UUID) map[string]any {
	t.Helper()
	for _, l := range lines(c) {
		if l["product_id"] == product.String() {
			return l
		}
	}
	t.Fatalf("product %s is not on the count: %v", product, c["lines"])
	return nil
}

// count sets what was counted of a product's line.
func (e *testEnv) count(t *testing.T, as string, c map[string]any, product uuid.UUID, counted any) map[string]any {
	t.Helper()
	line := lineOf(t, c, product)
	status, res := e.request(t, as, "PUT", "/counts/"+c["id"].(string)+"/lines/"+line["id"].(string), map[string]any{"counted": counted})
	testutil.ExpectStatus(t, status, http.StatusOK, res)
	return res
}
