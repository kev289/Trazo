// Data access for the sites module.
package sites

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/kev289/trazo/api/internal/platform/db"
	"github.com/kev289/trazo/api/internal/platform/db/sqlcdb"
)

// Repo receives the pool because deactivating a site is a transaction.
type Repo struct {
	pool *pgxpool.Pool
	q    *sqlcdb.Queries
}

func NewRepo(pool *pgxpool.Pool) *Repo {
	return &Repo{pool: pool, q: sqlcdb.New(pool)}
}

func (r *Repo) List(ctx context.Context, orgID uuid.UUID, includeInactive bool) ([]Site, error) {
	rows, err := r.q.ListSites(ctx, sqlcdb.ListSitesParams{OrgID: orgID, IncludeInactive: includeInactive})
	if err != nil {
		return nil, err
	}
	sites := make([]Site, 0, len(rows))
	for _, row := range rows {
		sites = append(sites, Site(row))
	}
	return sites, nil
}

func (r *Repo) Create(ctx context.Context, orgID uuid.UUID, name string) (Site, error) {
	row, err := r.q.AddSite(ctx, sqlcdb.AddSiteParams{OrgID: orgID, Name: name})
	if err != nil {
		return Site{}, translateError(err)
	}
	return Site(row), nil
}

func (r *Repo) Rename(ctx context.Context, orgID, id uuid.UUID, name string) (Site, error) {
	row, err := r.q.RenameSite(ctx, sqlcdb.RenameSiteParams{OrgID: orgID, ID: id, Name: name})
	if err != nil {
		return Site{}, translateError(err)
	}
	return Site(row), nil
}

// Deactivate locks the site and checks, inside the same transaction, that it
// can be closed. The lock (FOR NO KEY UPDATE) makes any movement or new user
// at this site wait until we finish, and we wait for the ones already in
// progress (they hold FOR SHARE, see LockSite), so nothing slips in between
// the checks and the update.
func (r *Repo) Deactivate(ctx context.Context, orgID, id uuid.UUID) (Site, error) {
	var site Site
	err := db.InTx(ctx, r.pool, func(tx pgx.Tx) error {
		q := r.q.WithTx(tx)

		row, err := q.LockSiteForChange(ctx, sqlcdb.LockSiteForChangeParams{OrgID: orgID, ID: id})
		if err != nil {
			return translateError(err)
		}
		if !row.Active {
			site = Site(row) // already inactive: nothing to do
			return nil
		}

		others, err := q.CountOtherActiveSites(ctx, sqlcdb.CountOtherActiveSitesParams{OrgID: orgID, ID: id})
		if err != nil {
			return err
		}
		if others == 0 {
			return ErrLastActive
		}

		users, err := q.CountActiveUsersAtSite(ctx, sqlcdb.CountActiveUsersAtSiteParams{OrgID: orgID, SiteID: &id})
		if err != nil {
			return err
		}
		if users > 0 {
			return &HasUsersError{Users: users}
		}

		stock, err := q.SiteStockTotal(ctx, sqlcdb.SiteStockTotalParams{OrgID: orgID, SiteID: id})
		if err != nil {
			return err
		}
		if stock > 0 {
			return &HasStockError{Quantity: stock}
		}

		updated, err := q.SetSiteActive(ctx, sqlcdb.SetSiteActiveParams{OrgID: orgID, ID: id, Active: false})
		if err != nil {
			return err
		}
		site = Site(updated)
		return nil
	})
	return site, err
}

func (r *Repo) Activate(ctx context.Context, orgID, id uuid.UUID) (Site, error) {
	row, err := r.q.SetSiteActive(ctx, sqlcdb.SetSiteActiveParams{OrgID: orgID, ID: id, Active: true})
	if err != nil {
		return Site{}, translateError(err)
	}
	return Site(row), nil
}

// CheckActive is for the modules that write something tied to a site
// (movements, users). It runs inside their transaction and locks the site
// with FOR SHARE until that transaction ends, so the site cannot be
// deactivated halfway. It returns ErrNotFound or ErrInactive.
func CheckActive(ctx context.Context, q *sqlcdb.Queries, orgID, siteID uuid.UUID) error {
	active, err := q.LockSite(ctx, sqlcdb.LockSiteParams{OrgID: orgID, ID: siteID})
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	if !active {
		return ErrInactive
	}
	return nil
}

func translateError(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" && pgErr.ConstraintName == "sites_org_id_name_key" {
		return ErrDuplicateName
	}
	return err
}
