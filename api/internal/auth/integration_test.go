package auth_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/kev289/trazo/api/internal/auth"
	"github.com/kev289/trazo/api/internal/platform/db"
	"github.com/kev289/trazo/api/internal/platform/db/sqlcdb"
	"github.com/kev289/trazo/api/internal/products"
	"github.com/kev289/trazo/api/internal/users"
)

// Integration tests for auth and users against a real Postgres (with the
// migrations applied). They are skipped if there is no database:
//
//	export TRAZO_TEST_DATABASE_URL="postgres://trazo:trazo@localhost:5432/trazo?sslmode=disable"
//	go test ./...
//
// The server is built just like in cmd/server/main.go, with dev mode OFF, so
// it also tests that the X-Org-ID header opens nothing in production.

const password = "safe-password-123"

type testServer struct {
	srv  *httptest.Server
	pool *pgxpool.Pool
}

func newTestServer(t *testing.T) *testServer {
	t.Helper()
	dbURL := os.Getenv("TRAZO_TEST_DATABASE_URL")
	if dbURL == "" {
		t.Skip("TRAZO_TEST_DATABASE_URL is not set; skipping the integration test")
	}
	pool, err := db.Connect(context.Background(), dbURL)
	if err != nil {
		t.Fatal(err)
	}

	mux := http.NewServeMux()
	protected := http.NewServeMux()
	svc := auth.NewService(auth.NewRepo(pool))
	// Cookie without Secure because httptest uses http and not https.
	auth.NewHandler(svc, false).Register(mux, protected)
	users.NewHandler(users.NewService(users.NewRepo(pool))).Register(protected)
	products.NewHandler(products.NewService(products.NewRepo(sqlcdb.New(pool)))).Register(protected)
	mux.Handle("/", auth.NewMiddleware(svc, false).Require(protected))

	s := &testServer{srv: httptest.NewServer(mux), pool: pool}
	t.Cleanup(func() {
		s.srv.Close()
		pool.Close()
	})
	return s
}

// client is a "browser": it keeps the cookies between requests (cookiejar).
type client struct {
	t    *testing.T
	base string
	http *http.Client
}

func (s *testServer) newClient(t *testing.T) *client {
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	return &client{t: t, base: s.srv.URL, http: &http.Client{Jar: jar}}
}

// request sends the request and returns the status and the JSON body.
func (c *client) request(method, path string, body any, headers ...string) (int, map[string]any) {
	c.t.Helper()
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			c.t.Fatal(err)
		}
	}
	req, err := http.NewRequest(method, c.base+path, &buf)
	if err != nil {
		c.t.Fatal(err)
	}
	for i := 0; i+1 < len(headers); i += 2 {
		req.Header.Set(headers[i], headers[i+1])
	}
	res, err := c.http.Do(req)
	if err != nil {
		c.t.Fatal(err)
	}
	defer res.Body.Close()
	var out map[string]any
	_ = json.NewDecoder(res.Body).Decode(&out) // 204 has no body
	return res.StatusCode, out
}

func expect(t *testing.T, got, want int, body map[string]any) {
	t.Helper()
	if got != want {
		t.Fatalf("status %d, expected %d. Body: %v", got, want, body)
	}
}

// newEmail makes up a different email in each test so they do not collide.
func newEmail() string {
	return "test-" + uuid.NewString()[:8] + "@example.test"
}

// company signs up a new company and returns the client already signed in, the
// organization id and its site id. It deletes the company when the test ends.
func (s *testServer) company(t *testing.T, name string) (*client, string, string) {
	t.Helper()
	c := s.newClient(t)
	status, body := c.request("POST", "/auth/signup", map[string]any{
		"company":  name,
		"site":     "Central warehouse",
		"name":     "Admin of " + name,
		"email":    newEmail(),
		"password": password,
	})
	expect(t, status, http.StatusCreated, body)
	orgID := body["organization"].(map[string]any)["id"].(string)

	var siteID string
	if err := s.pool.QueryRow(context.Background(), `SELECT id FROM sites WHERE org_id = $1`, orgID).Scan(&siteID); err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		ctx := context.Background()
		for _, sql := range []string{
			`DELETE FROM sessions WHERE org_id = $1`,
			`DELETE FROM products WHERE org_id = $1`,
			`DELETE FROM users WHERE org_id = $1`,
			`DELETE FROM sites WHERE org_id = $1`,
			`DELETE FROM organizations WHERE id = $1`,
		} {
			if _, err := s.pool.Exec(ctx, sql, orgID); err != nil {
				t.Errorf("cleaning up %q: %v", sql, err)
			}
		}
	})
	return c, orgID, siteID
}

func TestSignupLoginLogout(t *testing.T) {
	s := newTestServer(t)
	admin, orgID, _ := s.company(t, "Test Hardware Store")

	t.Run("sign-up leaves the session started", func(t *testing.T) {
		status, body := admin.request("GET", "/me", nil)
		expect(t, status, http.StatusOK, body)
		u := body["user"].(map[string]any)
		if u["role"] != "admin" || body["organization"].(map[string]any)["id"] != orgID {
			t.Fatalf("unexpected profile: %v", body)
		}
		if body["site"] != nil {
			t.Fatalf("the sign-up admin sees every site, site should be null: %v", body["site"])
		}
	})

	t.Run("the password is stored as a bcrypt hash", func(t *testing.T) {
		var hash string
		err := s.pool.QueryRow(context.Background(),
			`SELECT password_hash FROM users WHERE org_id = $1`, orgID).Scan(&hash)
		if err != nil {
			t.Fatal(err)
		}
		if hash == password || len(hash) < 50 || hash[:4] != "$2a$" {
			t.Fatalf("does not look like a bcrypt hash: %q", hash)
		}
	})

	t.Run("logout ends the session", func(t *testing.T) {
		status, body := admin.request("POST", "/auth/logout", nil)
		expect(t, status, http.StatusNoContent, body)
		status, body = admin.request("GET", "/me", nil)
		expect(t, status, http.StatusUnauthorized, body)
	})

	t.Run("sign-up with invalid input", func(t *testing.T) {
		status, body := s.newClient(t).request("POST", "/auth/signup", map[string]any{
			"company": " ", "name": "Ana", "email": "not-an-email", "password": "short",
		})
		expect(t, status, http.StatusBadRequest, body)
		details := body["details"].(map[string]any)
		for _, field := range []string{"company", "email", "password"} {
			if details[field] == nil {
				t.Errorf("missing the error for %q: %v", field, details)
			}
		}
	})
}

func TestLogin(t *testing.T) {
	s := newTestServer(t)
	c := s.newClient(t)
	email := newEmail()
	status, body := c.request("POST", "/auth/signup", map[string]any{
		"company": "Test Barbershop", "name": "Owner", "email": email, "password": password,
	})
	expect(t, status, http.StatusCreated, body)
	orgID := body["organization"].(map[string]any)["id"].(string)
	t.Cleanup(func() {
		for _, sql := range []string{
			`DELETE FROM sessions WHERE org_id = $1`, `DELETE FROM users WHERE org_id = $1`,
			`DELETE FROM sites WHERE org_id = $1`, `DELETE FROM organizations WHERE id = $1`,
		} {
			s.pool.Exec(context.Background(), sql, orgID)
		}
	})

	t.Run("an email with uppercase and spaces still gets in", func(t *testing.T) {
		status, body := s.newClient(t).request("POST", "/auth/login", map[string]any{
			"email": "  " + bytesUpper(email) + " ", "password": password,
		})
		expect(t, status, http.StatusOK, body)
	})

	t.Run("unknown email and wrong password give the same error", func(t *testing.T) {
		s1, b1 := s.newClient(t).request("POST", "/auth/login", map[string]any{"email": newEmail(), "password": password})
		s2, b2 := s.newClient(t).request("POST", "/auth/login", map[string]any{"email": email, "password": "another-bad-password"})
		expect(t, s1, http.StatusUnauthorized, b1)
		expect(t, s2, http.StatusUnauthorized, b2)
		if b1["message"] != b2["message"] || b1["code"] != b2["code"] {
			t.Fatalf("the messages reveal whether the email exists: %v vs %v", b1, b2)
		}
	})

	t.Run("duplicate email at sign-up", func(t *testing.T) {
		status, body := s.newClient(t).request("POST", "/auth/signup", map[string]any{
			"company": "Other", "name": "X", "email": email, "password": password,
		})
		expect(t, status, http.StatusConflict, body)
		var n int
		s.pool.QueryRow(context.Background(), `SELECT count(*) FROM organizations WHERE name = 'Other' AND NOT EXISTS (SELECT 1 FROM users u WHERE u.org_id = organizations.id)`).Scan(&n)
		if n != 0 {
			t.Fatal("the transaction was not rolled back: an organization without users was left")
		}
	})

	t.Run("blocked after 5 failed attempts", func(t *testing.T) {
		// There was already 1 failure above (wrong password). 4 more make 5.
		for i := 0; i < 4; i++ {
			status, body := s.newClient(t).request("POST", "/auth/login", map[string]any{"email": email, "password": "bad-bad-bad"})
			expect(t, status, http.StatusUnauthorized, body)
		}
		// Now not even with the right password.
		status, body := s.newClient(t).request("POST", "/auth/login", map[string]any{"email": email, "password": password})
		expect(t, status, http.StatusTooManyRequests, body)
	})
}

func bytesUpper(s string) string { return string(bytes.ToUpper([]byte(s))) }

func TestProtectedRoutes(t *testing.T) {
	s := newTestServer(t)
	_, orgID, _ := s.company(t, "Test Workshop")
	anonymous := s.newClient(t)

	t.Run("no session gives 401", func(t *testing.T) {
		for _, path := range []string{"/me", "/products", "/users", "/route-that-does-not-exist"} {
			status, body := anonymous.request("GET", path, nil)
			expect(t, status, http.StatusUnauthorized, body)
		}
	})

	t.Run("X-Org-ID does nothing with dev mode off", func(t *testing.T) {
		status, body := anonymous.request("GET", "/products", nil, "X-Org-ID", orgID)
		expect(t, status, http.StatusUnauthorized, body)
	})

	t.Run("a made-up cookie gives 401", func(t *testing.T) {
		req, _ := http.NewRequest("GET", s.srv.URL+"/me", nil)
		req.AddCookie(&http.Cookie{Name: "trazo_session", Value: "made-up-token"})
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		expect(t, res.StatusCode, http.StatusUnauthorized, nil)
	})

	t.Run("logout is public", func(t *testing.T) {
		status, body := anonymous.request("POST", "/auth/logout", nil)
		expect(t, status, http.StatusNoContent, body)
	})
}

func TestUserManagement(t *testing.T) {
	s := newTestServer(t)
	adminA, orgA, siteA := s.company(t, "Company A")
	adminB, _, siteB := s.company(t, "Company B")
	operatorEmail := newEmail()

	var operatorID string
	t.Run("the admin creates an operator with a site", func(t *testing.T) {
		status, body := adminA.request("POST", "/users", map[string]any{
			"name": "Operator A", "email": operatorEmail, "password": password,
			"role": "operator", "site_id": siteA, "badge": "B-001",
		})
		expect(t, status, http.StatusCreated, body)
		if _, present := body["password_hash"]; present {
			t.Fatal("the response must not carry the hash")
		}
		operatorID = body["id"].(string)
	})

	t.Run("validations", func(t *testing.T) {
		cases := []struct {
			name   string
			body   map[string]any
			status int
			code   string
		}{
			{"operator without a site", map[string]any{"name": "X", "role": "operator", "badge": "B-9"}, 400, "invalid_input"},
			{"made-up role", map[string]any{"name": "X", "role": "boss", "email": newEmail(), "password": password}, 400, "invalid_input"},
			{"admin without email", map[string]any{"name": "X", "role": "admin", "badge": "B-8"}, 400, "invalid_input"},
			{"email without password", map[string]any{"name": "X", "role": "admin", "email": newEmail()}, 400, "invalid_input"},
			{"duplicate badge", map[string]any{"name": "X", "role": "operator", "site_id": siteA, "badge": "B-001"}, 409, "duplicate_badge"},
			{"duplicate email", map[string]any{"name": "X", "role": "operator", "site_id": siteA, "email": operatorEmail, "password": password}, 409, "email_in_use"},
			// The site exists, but it belongs to company B: the composite
			// foreign key (org_id, site_id) rejects it.
			{"site of another company", map[string]any{"name": "X", "role": "operator", "site_id": siteB, "badge": "B-7"}, 400, "site_not_found"},
		}
		for _, c := range cases {
			t.Run(c.name, func(t *testing.T) {
				status, body := adminA.request("POST", "/users", c.body)
				expect(t, status, c.status, body)
				if body["code"] != c.code {
					t.Errorf("code %v, expected %q", body["code"], c.code)
				}
			})
		}
	})

	operator := s.newClient(t)
	t.Run("the operator signs in and sees their site", func(t *testing.T) {
		status, body := operator.request("POST", "/auth/login", map[string]any{"email": operatorEmail, "password": password})
		expect(t, status, http.StatusOK, body)
		if body["site"].(map[string]any)["id"] != siteA {
			t.Fatalf("unexpected site: %v", body["site"])
		}
	})

	t.Run("the operator does not manage users (403)", func(t *testing.T) {
		status, body := operator.request("GET", "/users", nil)
		expect(t, status, http.StatusForbidden, body)
	})

	t.Run("company B neither sees nor touches company A's users", func(t *testing.T) {
		status, body := adminB.request("GET", "/users", nil)
		expect(t, status, http.StatusOK, body)
		list := body["users"].([]any)
		if len(list) != 1 {
			t.Fatalf("B should only see its admin, it sees %d users", len(list))
		}
		status, body = adminB.request("POST", "/users/"+operatorID+"/deactivate", nil)
		expect(t, status, http.StatusNotFound, body)
	})

	t.Run("company B does not see company A's products", func(t *testing.T) {
		status, body := adminA.request("POST", "/products", map[string]any{"sku": "PAP-01", "name": "Letter ream", "unit": "unit"})
		expect(t, status, http.StatusCreated, body)
		productID := body["id"].(string)

		status, body = adminB.request("GET", "/products/"+productID, nil)
		expect(t, status, http.StatusNotFound, body)
		status, body = adminB.request("GET", "/products", nil)
		expect(t, status, http.StatusOK, body)
		if n := len(body["products"].([]any)); n != 0 {
			t.Fatalf("B sees %d products of A", n)
		}
		// Not even sending company A's header: with a session, the session rules.
		status, body = adminB.request("GET", "/products/"+productID, nil, "X-Org-ID", orgA)
		expect(t, status, http.StatusNotFound, body)
	})

	t.Run("the admin lists their company's users", func(t *testing.T) {
		status, body := adminA.request("GET", "/users", nil)
		expect(t, status, http.StatusOK, body)
		if n := len(body["users"].([]any)); n != 2 {
			t.Fatalf("expected 2 users (admin and operator), there are %d", n)
		}
	})

	t.Run("the admin does not deactivate themselves", func(t *testing.T) {
		_, me := adminA.request("GET", "/me", nil)
		myID := me["user"].(map[string]any)["id"].(string)
		status, body := adminA.request("POST", "/users/"+myID+"/deactivate", nil)
		expect(t, status, http.StatusBadRequest, body)
	})

	t.Run("deactivating locks the operator out at once", func(t *testing.T) {
		status, body := adminA.request("POST", "/users/"+operatorID+"/deactivate", nil)
		expect(t, status, http.StatusOK, body)
		if body["active"] != false {
			t.Fatalf("still active: %v", body)
		}
		// Their open session no longer works...
		status, body = operator.request("GET", "/me", nil)
		expect(t, status, http.StatusUnauthorized, body)
		// ...and they cannot sign in again (with the usual message).
		status, body = s.newClient(t).request("POST", "/auth/login", map[string]any{"email": operatorEmail, "password": password})
		expect(t, status, http.StatusUnauthorized, body)
		if body["code"] != "invalid_credentials" {
			t.Fatalf("code %v", body["code"])
		}
	})
}
