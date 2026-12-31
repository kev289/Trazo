package labels

import (
	"context"

	"github.com/google/uuid"

	"github.com/kev289/trazo/api/internal/platform/db/sqlcdb"
)

// Repo reads the products to print with the query in db/queries/labels.sql.
type Repo struct {
	q *sqlcdb.Queries
}

func NewRepo(q *sqlcdb.Queries) *Repo {
	return &Repo{q: q}
}

func (r *Repo) Products(ctx context.Context, orgID uuid.UUID, sel Selection, limit int) ([]Item, error) {
	ids := sel.ProductIDs
	if ids == nil {
		ids = []uuid.UUID{} // an empty array, not NULL: cardinality(NULL) is NULL, not 0
	}
	rows, err := r.q.LabelProducts(ctx, sqlcdb.LabelProductsParams{
		OrgID:      orgID,
		ProductIds: ids,
		CategoryID: sel.CategoryID,
		SiteID:     sel.SiteID,
		RowLimit:   int32(limit),
	})
	if err != nil {
		return nil, err
	}
	items := make([]Item, len(rows))
	for i, row := range rows {
		items[i] = Item{ID: row.ID, SKU: row.Sku, Name: row.Name, Location: row.Location}
	}
	return items, nil
}
