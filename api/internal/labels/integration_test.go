package labels

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/kev289/trazo/api/internal/auth"
	"github.com/kev289/trazo/api/internal/platform/db"
	"github.com/kev289/trazo/api/internal/platform/db/sqlcdb"
)

// Integration test: the query of labels.sql against a real Postgres. Without
// TRAZO_TEST_DATABASE_URL it is skipped, like the other modules'.
//
//	export TRAZO_TEST_DATABASE_URL="postgres://trazo:trazo@localhost:5432/trazo?sslmode=disable"
//	go test ./internal/labels/

type dbEnv struct {
	pool              *pgxpool.Pool
	repo              *Repo
	org, other        uuid.UUID
	siteA, siteB      uuid.UUID
	category          uuid.UUID
	screw, nut, glove uuid.UUID
	foreignProduct    uuid.UUID
}

func newDBEnv(t *testing.T) *dbEnv {
	t.Helper()
	url := os.Getenv("TRAZO_TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TRAZO_TEST_DATABASE_URL is not set; skipping the integration test")
	}
	pool, err := db.Connect(context.Background(), url)
	if err != nil {
		t.Fatal(err)
	}
	e := &dbEnv{
		pool: pool, repo: NewRepo(sqlcdb.New(pool)),
		org: uuid.New(), other: uuid.New(), siteA: uuid.New(), siteB: uuid.New(), category: uuid.New(),
		screw: uuid.New(), nut: uuid.New(), glove: uuid.New(), foreignProduct: uuid.New(),
	}
	e.exec(t, `INSERT INTO organizations (id, name) VALUES ($1, 'Test org'), ($2, 'Other org')`, e.org, e.other)
	e.exec(t, `INSERT INTO sites (id, org_id, name) VALUES ($1, $3, 'Site A'), ($2, $3, 'Site B')`, e.siteA, e.siteB, e.org)
	e.exec(t, `INSERT INTO categories (id, org_id, name) VALUES ($1, $2, 'Fasteners')`, e.category, e.org)
	e.exec(t, `INSERT INTO products (id, org_id, category_id, sku, name, unit) VALUES
		($1, $4, $5, 'TOR-M6', 'Screw M6', 'unit'),
		($2, $4, $5, 'NUT-M6', 'Nut M6', 'unit'),
		($3, $4, NULL, 'GLV-L', 'Glove L', 'pair')`, e.screw, e.nut, e.glove, e.org, e.category)
	e.exec(t, `INSERT INTO products (id, org_id, sku, name, unit) VALUES ($1, $2, 'TOR-M6', 'Their screw', 'unit')`, e.foreignProduct, e.other)
	// The screw is at both sites, the glove only at B. The nut is nowhere yet.
	e.exec(t, `INSERT INTO stock_levels (org_id, product_id, site_id, quantity, location) VALUES
		($1, $2, $3, 10, 'C0706'), ($1, $2, $4, 1, NULL), ($1, $5, $4, 3, 'EPP-01')`, e.org, e.screw, e.siteA, e.siteB, e.glove)

	t.Cleanup(func() {
		for _, org := range []uuid.UUID{e.org, e.other} {
			e.exec(t, `DELETE FROM stock_levels WHERE org_id = $1`, org)
			e.exec(t, `DELETE FROM products WHERE org_id = $1`, org)
			e.exec(t, `DELETE FROM categories WHERE org_id = $1`, org)
			e.exec(t, `DELETE FROM sites WHERE org_id = $1`, org)
			e.exec(t, `DELETE FROM organizations WHERE id = $1`, org)
		}
		pool.Close()
	})
	return e
}

func (e *dbEnv) exec(t *testing.T, sql string, args ...any) {
	t.Helper()
	if _, err := e.pool.Exec(context.Background(), sql, args...); err != nil {
		t.Fatalf("running %q: %v", sql, err)
	}
}

func skus(items []Item) []string {
	out := make([]string, len(items))
	for i, it := range items {
		out[i] = it.SKU
	}
	return out
}

func TestRepoSelections(t *testing.T) {
	e := newDBEnv(t)
	ctx := context.Background()

	t.Run("chosen products, in alphabetical order", func(t *testing.T) {
		got, err := e.repo.Products(ctx, e.org, Selection{ProductIDs: []uuid.UUID{e.screw, e.glove}}, 10)
		if err != nil {
			t.Fatal(err)
		}
		if s := skus(got); len(s) != 2 || s[0] != "GLV-L" || s[1] != "TOR-M6" {
			t.Fatalf("got %v", s)
		}
		if got[0].Location != nil {
			t.Fatal("without a site there is no location")
		}
	})

	t.Run("a category", func(t *testing.T) {
		got, _ := e.repo.Products(ctx, e.org, Selection{CategoryID: &e.category}, 10)
		if s := skus(got); len(s) != 2 || s[0] != "NUT-M6" || s[1] != "TOR-M6" {
			t.Fatalf("got %v", s)
		}
	})

	t.Run("a site brings only its products, with their location", func(t *testing.T) {
		got, _ := e.repo.Products(ctx, e.org, Selection{SiteID: &e.siteA}, 10)
		if len(got) != 1 || got[0].SKU != "TOR-M6" || got[0].Location == nil || *got[0].Location != "C0706" {
			t.Fatalf("got %+v", got)
		}
	})

	t.Run("category and site together", func(t *testing.T) {
		got, _ := e.repo.Products(ctx, e.org, Selection{CategoryID: &e.category, SiteID: &e.siteB}, 10)
		if s := skus(got); len(s) != 1 || s[0] != "TOR-M6" {
			t.Fatalf("got %v", s)
		}
	})

	t.Run("another organization's product is never returned", func(t *testing.T) {
		got, _ := e.repo.Products(ctx, e.org, Selection{ProductIDs: []uuid.UUID{e.foreignProduct}}, 10)
		if len(got) != 0 {
			t.Fatalf("got %v", skus(got))
		}
	})

	t.Run("limit", func(t *testing.T) {
		got, _ := e.repo.Products(ctx, e.org, Selection{CategoryID: &e.category}, 1)
		if len(got) != 1 {
			t.Fatalf("got %d", len(got))
		}
	})
}

func TestLabelsEndToEnd(t *testing.T) {
	e := newDBEnv(t)
	mux := http.NewServeMux()
	NewHandler(NewService(e.repo, "https://app.trazo.test")).Register(mux)

	get := func(org uuid.UUID, query string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, "/labels?"+query, nil)
		req = req.WithContext(auth.WithSession(req.Context(), auth.Session{OrgID: org}))
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		return rec
	}

	if rec := get(e.org, "site_id="+e.siteB.String()); rec.Code != http.StatusOK || rec.Header().Get("X-Label-Count") != "2" {
		t.Fatalf("site B: status %d, %s labels", rec.Code, rec.Header().Get("X-Label-Count"))
	}
	// The other organization asks for our product: as if it did not exist.
	if rec := get(e.other, "products="+e.screw.String()); rec.Code != http.StatusNotFound {
		t.Fatalf("other organization: status %d", rec.Code)
	}
	// Our site seen from the other organization: nothing to print.
	if rec := get(e.other, "site_id="+e.siteA.String()); rec.Code != http.StatusNotFound {
		t.Fatalf("other organization's site: status %d", rec.Code)
	}
}
