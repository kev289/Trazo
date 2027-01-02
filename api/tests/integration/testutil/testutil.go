// Package testutil holds the setup shared by the integration tests in
// api/tests/integration: the database connection, the clean-up of the test
// organizations, a test server that plays the role of the auth middleware and
// a JSON request helper.
//
// The integration tests run against a real Postgres with the migrations
// applied. Without TRAZO_TEST_DATABASE_URL they are skipped:
//
//	export TRAZO_TEST_DATABASE_URL="postgres://trazo:trazo@localhost:5432/trazo?sslmode=disable"
//	go test ./tests/integration/...
package testutil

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

// EnvDatabaseURL is the variable that points the integration tests at a database.
const EnvDatabaseURL = "TRAZO_TEST_DATABASE_URL"

// Connect opens a pool to the test database, or skips the test when
// TRAZO_TEST_DATABASE_URL is not set. The pool is closed when the test ends,
// after every clean-up registered later (t.Cleanup runs last-in, first-out).
func Connect(t *testing.T) *pgxpool.Pool {
	t.Helper()
	dbURL := os.Getenv(EnvDatabaseURL)
	if dbURL == "" {
		t.Skip(EnvDatabaseURL + " is not set; skipping the integration test")
	}
	pool, err := db.Connect(context.Background(), dbURL)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return pool
}

// Exec runs a statement and fails the test if it errors.
func Exec(t *testing.T, pool *pgxpool.Pool, sql string, args ...any) {
	t.Helper()
	if _, err := pool.Exec(context.Background(), sql, args...); err != nil {
		t.Fatalf("running %q: %v", sql, err)
	}
}

// orgTables lists the tables that hold an organization's rows, children
// first, because nothing is deleted in cascade.
var orgTables = []string{"sessions", "stock_alerts", "purchase_list_items", "purchase_lists", "count_lines", "counts", "purchase_invoice_lines", "purchase_invoices", "movements", "stock_levels", "products", "categories", "auth_events", "invitations", "console_events", "users", "sites"}

// DeleteOrgsOnCleanup deletes every row of the given organizations when the
// test ends, pass or fail. Each test makes its own organizations with random
// ids, so it never touches other data in the database.
func DeleteOrgsOnCleanup(t *testing.T, pool *pgxpool.Pool, orgIDs ...any) {
	t.Helper()
	t.Cleanup(func() {
		ctx := context.Background()
		for _, org := range orgIDs {
			for _, table := range orgTables {
				if _, err := pool.Exec(ctx, `DELETE FROM `+table+` WHERE org_id = $1`, org); err != nil {
					t.Errorf("cleaning up %s: %v", table, err)
				}
			}
			if _, err := pool.Exec(ctx, `DELETE FROM organizations WHERE id = $1`, org); err != nil {
				t.Errorf("cleaning up organizations: %v", err)
			}
		}
	})
}

// HeaderTestAs is the header that tells ServeAs which test user makes the request.
const HeaderTestAs = "X-Test-As"

// ServeAs starts a test server in front of handler that plays the role of the
// auth middleware: the X-Test-As header names one of the sessions ("admin",
// "operator", ...) and that session goes in the request context. Without the
// header the request has no session. The server is closed when the test ends.
func ServeAs(t *testing.T, handler http.Handler, sessions map[string]auth.Session) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if s, ok := sessions[r.Header.Get(HeaderTestAs)]; ok {
			r = r.WithContext(auth.WithSession(r.Context(), s))
		}
		handler.ServeHTTP(w, r)
	}))
	t.Cleanup(srv.Close)
	return srv
}

// Request sends a JSON request and returns the status and the decoded body
// (empty for 204 No Content). headers come in pairs: name, value.
//
// It is safe to call from several goroutines at once: it reports problems with
// t.Errorf, not t.Fatal, and then returns status 0.
func Request(t *testing.T, baseURL, method, path string, body any, headers ...string) (int, map[string]any) {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			t.Error(err)
			return 0, nil
		}
	}
	req, err := http.NewRequest(method, baseURL+path, &buf)
	if err != nil {
		t.Error(err)
		return 0, nil
	}
	for i := 0; i+1 < len(headers); i += 2 {
		req.Header.Set(headers[i], headers[i+1])
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Error(err)
		return 0, nil
	}
	defer res.Body.Close()
	out := map[string]any{}
	if res.StatusCode != http.StatusNoContent {
		if err := json.NewDecoder(res.Body).Decode(&out); err != nil {
			t.Errorf("%s %s: the response is not JSON: %v", method, path, err)
		}
	}
	return res.StatusCode, out
}

// RequestAs is Request made by one of the ServeAs sessions.
func RequestAs(t *testing.T, baseURL, as, method, path string, body any) (int, map[string]any) {
	t.Helper()
	return Request(t, baseURL, method, path, body, HeaderTestAs, as)
}

// ExpectStatus fails the test when the status is not the expected one.
func ExpectStatus(t *testing.T, got, want int, body map[string]any) {
	t.Helper()
	if got != want {
		t.Fatalf("status %d, expected %d; body: %v", got, want, body)
	}
}

// ExpectCode fails the test when the error code in the body is not the expected one.
func ExpectCode(t *testing.T, body map[string]any, code string) {
	t.Helper()
	if body["code"] != code {
		t.Fatalf("expected code %q, got %v", code, body)
	}
}

// NewEmail makes up a different email for each call, so tests do not collide.
func NewEmail() string {
	return "test-" + uuid.NewString()[:8] + "@example.test"
}
