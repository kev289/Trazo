// Data access for the sites module.
package sites

import (
	"context"

	"github.com/google/uuid"

	"github.com/kev289/trazo/api/internal/platform/db/sqlcdb"
)

type Repo struct {
	q *sqlcdb.Queries
}

func NewRepo(q *sqlcdb.Queries) *Repo {
	return &Repo{q: q}
}

func (r *Repo) List(ctx context.Context, orgID uuid.UUID) ([]Site, error) {
	rows, err := r.q.ListSites(ctx, orgID)
	if err != nil {
		return nil, err
	}
	sites := make([]Site, 0, len(rows))
	for _, row := range rows {
		sites = append(sites, Site{ID: row.ID, Name: row.Name, CreatedAt: row.CreatedAt})
	}
	return sites, nil
}
