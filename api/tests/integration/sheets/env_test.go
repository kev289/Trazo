// Integration tests of the Excel and CSV import and export against a real
// Postgres: the preview, the check, the import with its opening stock as
// movements, and the exports.
//
//	export TRAZO_TEST_DATABASE_URL="postgres://trazo:trazo@localhost:5432/trazo?sslmode=disable"
//	go test ./tests/integration/sheets/
package sheets_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/kev289/trazo/api/internal/auth"
	"github.com/kev289/trazo/api/internal/sheets"
	"github.com/kev289/trazo/api/tests/integration/testutil"
)

type testEnv struct {
	srv   *httptest.Server
	pool  *pgxpool.Pool
	orgID uuid.UUID
	north uuid.UUID
	south uuid.UUID
}

func newTestEnv(t *testing.T) *testEnv {
	t.Helper()
	pool := testutil.Connect(t)
	e := &testEnv{pool: pool, orgID: uuid.New(), north: uuid.New(), south: uuid.New()}
	testutil.DeleteOrgsOnCleanup(t, pool, e.orgID)
	adminID, operatorID := uuid.New(), uuid.New()
	testutil.Exec(t, pool, `INSERT INTO organizations (id, name) VALUES ($1, 'Test org')`, e.orgID)
	testutil.Exec(t, pool, `INSERT INTO sites (id, org_id, name) VALUES ($1, $3, 'Bodega Norte'), ($2, $3, 'Bodega Sur')`, e.north, e.south, e.orgID)
	testutil.Exec(t, pool, `INSERT INTO users (id, org_id, name, role, email, password_hash) VALUES ($1, $2, 'Ana', 'admin', $3, 'x')`,
		adminID, e.orgID, testutil.NewEmail())
	testutil.Exec(t, pool, `INSERT INTO users (id, org_id, site_id, name, role) VALUES ($1, $2, $3, 'Oscar', 'operator')`,
		operatorID, e.orgID, e.north)
	testutil.Exec(t, pool, `INSERT INTO products (org_id, sku, name, unit) VALUES ($1, 'OLD-1', 'Producto viejo', 'und')`, e.orgID)

	mux := http.NewServeMux()
	sheets.NewHandler(sheets.NewService(sheets.NewRepo(pool))).Register(mux)
	e.srv = testutil.ServeAs(t, mux, map[string]auth.Session{
		"admin":    {UserID: adminID, OrgID: e.orgID, Role: auth.RoleAdmin},
		"operator": {UserID: operatorID, OrgID: e.orgID, Role: auth.RoleOperator, SiteID: &e.north},
	})
	return e
}

// upload posts a file with its form fields as the given user.
func (e *testEnv) upload(t *testing.T, as, path, name string, data []byte, fields map[string]string) (int, map[string]any) {
	t.Helper()
	var body bytes.Buffer
	w := multipart.NewWriter(&body)
	part, err := w.CreateFormFile("file", name)
	if err != nil {
		t.Fatal(err)
	}
	part.Write(data)
	for k, v := range fields {
		w.WriteField(k, v)
	}
	w.Close()
	req, _ := http.NewRequest("POST", e.srv.URL+path, &body)
	req.Header.Set("Content-Type", w.FormDataContentType())
	req.Header.Set(testutil.HeaderTestAs, as)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	out := map[string]any{}
	json.NewDecoder(res.Body).Decode(&out)
	return res.StatusCode, out
}

func (e *testEnv) download(t *testing.T, path string) (int, []byte) {
	t.Helper()
	req, _ := http.NewRequest("GET", e.srv.URL+path, nil)
	req.Header.Set(testutil.HeaderTestAs, "admin")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	return res.StatusCode, b
}

func options(t *testing.T, o map[string]any) string {
	t.Helper()
	b, err := json.Marshal(o)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func (e *testEnv) count(t *testing.T, sql string, args ...any) int {
	t.Helper()
	var n int
	if err := e.pool.QueryRow(context.Background(), sql, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}
