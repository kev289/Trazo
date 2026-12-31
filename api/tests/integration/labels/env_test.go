// Integration tests for labels: the query of labels.sql and the GET /labels
// route against a real Postgres.
package labels_test

import (
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/kev289/trazo/api/internal/labels"
	"github.com/kev289/trazo/api/internal/platform/db/sqlcdb"
	"github.com/kev289/trazo/api/tests/integration/testutil"
)

type dbEnv struct {
	pool              *pgxpool.Pool
	repo              *labels.Repo
	org, other        uuid.UUID
	siteA, siteB      uuid.UUID
	category          uuid.UUID
	screw, nut, glove uuid.UUID
	foreignProduct    uuid.UUID
}

func newDBEnv(t *testing.T) *dbEnv {
	t.Helper()
	pool := testutil.Connect(t)
	e := &dbEnv{
		pool: pool, repo: labels.NewRepo(sqlcdb.New(pool)),
		org: uuid.New(), other: uuid.New(), siteA: uuid.New(), siteB: uuid.New(), category: uuid.New(),
		screw: uuid.New(), nut: uuid.New(), glove: uuid.New(), foreignProduct: uuid.New(),
	}
	testutil.DeleteOrgsOnCleanup(t, pool, e.org, e.other)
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
	return e
}

func (e *dbEnv) exec(t *testing.T, sql string, args ...any) {
	t.Helper()
	testutil.Exec(t, e.pool, sql, args...)
}

func skus(items []labels.Item) []string {
	out := make([]string, len(items))
	for i, it := range items {
		out[i] = it.SKU
	}
	return out
}
