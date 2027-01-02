package counts

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/kev289/trazo/api/internal/movements"
	"github.com/kev289/trazo/api/internal/platform/db"
	"github.com/kev289/trazo/api/internal/platform/db/sqlcdb"
	"github.com/kev289/trazo/api/internal/realtime"
	"github.com/kev289/trazo/api/internal/sites"
)

type Repo struct {
	pool *pgxpool.Pool
	q    *sqlcdb.Queries
}

func NewRepo(pool *pgxpool.Pool) *Repo {
	return &Repo{pool: pool, q: sqlcdb.New(pool)}
}

// Create opens the count and adds a line per product in scope, with the
// stock at this moment, in one transaction.
func (r *Repo) Create(ctx context.Context, orgID, userID uuid.UUID, in CreateInput) (uuid.UUID, error) {
	var id uuid.UUID
	err := db.InTx(ctx, r.pool, func(tx pgx.Tx) error {
		q := r.q.WithTx(tx)
		switch err := sites.CheckActive(ctx, q, orgID, in.SiteID); {
		case errors.Is(err, sites.ErrNotFound):
			return ErrSiteNotFound
		case errors.Is(err, sites.ErrInactive):
			return ErrSiteInactive
		case err != nil:
			return err
		}
		var err error
		id, err = q.CreateCount(ctx, sqlcdb.CreateCountParams{
			OrgID: orgID, SiteID: in.SiteID, Kind: in.Kind, CategoryID: in.CategoryID,
			LocationPrefix: in.LocationPrefix, Note: in.Note, CreatedBy: userID,
		})
		if err != nil {
			return r.createError(ctx, orgID, in.SiteID, err)
		}
		_, err = q.InsertCountLines(ctx, sqlcdb.InsertCountLinesParams{
			OrgID: orgID, CountID: id, SiteID: in.SiteID, CategoryID: in.CategoryID, LocationPrefix: in.LocationPrefix,
		})
		return err
	})
	return id, err
}

func (r *Repo) createError(ctx context.Context, orgID, siteID uuid.UUID, err error) error {
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) {
		return err
	}
	switch {
	case pgErr.Code == "23505" && pgErr.ConstraintName == "counts_one_open":
		open, readErr := r.q.OpenCountOfSite(ctx, sqlcdb.OpenCountOfSiteParams{OrgID: orgID, SiteID: siteID})
		if readErr != nil {
			return err
		}
		return &OpenCountError{CountID: open}
	case pgErr.Code == "23503" && pgErr.ConstraintName == "counts_org_id_category_id_fkey":
		return ErrCategoryNotFound
	}
	return err
}

func (r *Repo) Get(ctx context.Context, orgID, id uuid.UUID) (Count, error) {
	row, err := r.q.GetCount(ctx, sqlcdb.GetCountParams{OrgID: orgID, ID: id})
	if errors.Is(err, pgx.ErrNoRows) {
		return Count{}, ErrNotFound
	}
	if err != nil {
		return Count{}, err
	}
	lines, err := r.q.ListCountLines(ctx, sqlcdb.ListCountLinesParams{OrgID: orgID, CountID: id})
	if err != nil {
		return Count{}, err
	}
	c := Count{
		ID: row.ID, SiteID: row.SiteID, SiteName: row.SiteName, Kind: row.Kind, Status: row.Status,
		CategoryID: row.CategoryID, CategoryName: row.CategoryName, LocationPrefix: row.LocationPrefix,
		Note: row.Note, CreatedAt: row.CreatedAt, CreatedByName: row.CreatedByName,
		ClosedAt: row.ClosedAt, ClosedByName: row.ClosedByName, Lines: make([]Line, 0, len(lines)),
	}
	for _, l := range lines {
		line := Line{
			ID: l.ID, ProductID: l.ProductID, SKU: l.Sku, ProductName: l.ProductName, Unit: l.Unit,
			Location: l.Location, ExpectedQuantity: l.ExpectedQuantity, CountedQuantity: l.CountedQuantity,
			SystemQuantity: l.SystemQuantity, CurrentQuantity: l.CurrentQuantity, CountedAt: l.CountedAt,
			CountedByName: l.CountedByName, MovementID: l.MovementID,
		}
		c.Totals.Lines++
		if l.CountedQuantity != nil && l.SystemQuantity != nil {
			d := difference(*l.CountedQuantity, *l.SystemQuantity)
			line.Difference = &d
			c.Totals.Counted++
			if d != 0 {
				c.Totals.WithDifferences++
			}
		}
		c.Lines = append(c.Lines, line)
	}
	return c, nil
}

func (r *Repo) List(ctx context.Context, orgID uuid.UUID, f Filter, limit int) ([]Summary, error) {
	var status *string
	if f.Status != "" {
		status = &f.Status
	}
	rows, err := r.q.ListCounts(ctx, sqlcdb.ListCountsParams{OrgID: orgID, SiteID: f.SiteID, Status: status, RowLimit: int32(limit)})
	if err != nil {
		return nil, err
	}
	out := make([]Summary, 0, len(rows))
	for _, row := range rows {
		out = append(out, Summary{
			ID: row.ID, SiteID: row.SiteID, SiteName: row.SiteName, Kind: row.Kind, Status: row.Status,
			CategoryName: row.CategoryName, LocationPrefix: row.LocationPrefix, CreatedAt: row.CreatedAt,
			CreatedByName: row.CreatedByName, ClosedAt: row.ClosedAt,
			LineCount: int(row.LineCount), CountedCount: int(row.CountedCount),
		})
	}
	return out, nil
}

// lockForCounting takes the shared lock of an open count and checks that the
// actor may count at its site.
func lockForCounting(ctx context.Context, q *sqlcdb.Queries, orgID uuid.UUID, actor Actor, countID uuid.UUID) (uuid.UUID, error) {
	row, err := q.LockCountShare(ctx, sqlcdb.LockCountShareParams{OrgID: orgID, ID: countID})
	if errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, ErrNotFound
	}
	if err != nil {
		return uuid.Nil, err
	}
	if !actor.canUseSite(row.SiteID) {
		return uuid.Nil, ErrNotFound
	}
	if row.Status != StatusOpen {
		return uuid.Nil, ErrClosed
	}
	return row.SiteID, nil
}

func (r *Repo) SetLine(ctx context.Context, orgID uuid.UUID, actor Actor, countID, lineID uuid.UUID, counted *float64) error {
	return db.InTx(ctx, r.pool, func(tx pgx.Tx) error {
		q := r.q.WithTx(tx)
		siteID, err := lockForCounting(ctx, q, orgID, actor, countID)
		if err != nil {
			return err
		}
		_, err = q.SetLineCounted(ctx, sqlcdb.SetLineCountedParams{
			CountedQuantity: counted, SiteID: siteID, UserID: actor.UserID, OrgID: orgID, CountID: countID, ID: lineID,
		})
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrLineNotFound
		}
		return err
	})
}

func (r *Repo) Scan(ctx context.Context, orgID uuid.UUID, actor Actor, countID uuid.UUID, in ScanInput) error {
	return db.InTx(ctx, r.pool, func(tx pgx.Tx) error {
		q := r.q.WithTx(tx)
		siteID, err := lockForCounting(ctx, q, orgID, actor, countID)
		if err != nil {
			return err
		}
		var productID uuid.UUID
		if in.ProductID != nil {
			productID = *in.ProductID
		} else {
			productID, err = q.CountProductByCode(ctx, sqlcdb.CountProductByCodeParams{OrgID: orgID, Code: in.Code})
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrProductNotFound
			}
			if err != nil {
				return err
			}
		}
		lineID, err := q.AddCountLine(ctx, sqlcdb.AddCountLineParams{OrgID: orgID, CountID: countID, SiteID: siteID, ProductID: productID})
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrProductNotFound
		}
		if err != nil {
			return err
		}
		counted := in.Counted
		_, err = q.SetLineCounted(ctx, sqlcdb.SetLineCountedParams{
			CountedQuantity: &counted, SiteID: siteID, UserID: actor.UserID, OrgID: orgID, CountID: countID, ID: lineID,
		})
		return err
	})
}

// Confirm locks the count, turns every difference into an adjustment and
// closes it, in one transaction.
func (r *Repo) Confirm(ctx context.Context, orgID, userID, countID uuid.UUID, uncountedAsZero bool) ([]movements.Result, error) {
	var recorded []movements.Result
	err := db.InTx(ctx, r.pool, func(tx pgx.Tx) error {
		q := r.q.WithTx(tx)
		siteID, err := lockExclusive(ctx, q, orgID, countID)
		if err != nil {
			return err
		}
		if uncountedAsZero {
			if err := q.CountUncountedAsZero(ctx, sqlcdb.CountUncountedAsZeroParams{SiteID: siteID, UserID: &userID, OrgID: orgID, CountID: countID}); err != nil {
				return err
			}
		}
		count, err := q.GetCount(ctx, sqlcdb.GetCountParams{OrgID: orgID, ID: countID})
		if err != nil {
			return err
		}
		lines, err := q.CountLinesToConfirm(ctx, sqlcdb.CountLinesToConfirmParams{OrgID: orgID, CountID: countID})
		if err != nil {
			return err
		}
		var rows []movements.Row
		var lineIDs []uuid.UUID
		for _, l := range lines {
			if l.CountedQuantity == nil || l.SystemQuantity == nil {
				continue
			}
			d := difference(*l.CountedQuantity, *l.SystemQuantity)
			if d == 0 {
				continue
			}
			rows = append(rows, movements.Row{
				ProductID: l.ProductID, SiteID: siteID, UserID: userID, Type: movements.TypeAdjustment,
				Quantity: d, Note: count.Note, IdempotencyKey: "count-line-" + l.ID.String(),
			})
			lineIDs = append(lineIDs, l.ID)
		}
		if len(rows) > 0 {
			recorded, err = movements.RecordInTx(ctx, tx, orgID, rows)
			var insufficient *movements.InsufficientStockError
			switch {
			case errors.As(err, &insufficient):
				return ErrStockChanged
			case errors.Is(err, movements.ErrSiteInactive):
				return ErrSiteInactive
			case err != nil:
				return err
			}
			for i, id := range lineIDs {
				movementID := recorded[i].Movement.ID
				if err := q.SetCountLineMovement(ctx, sqlcdb.SetCountLineMovementParams{MovementID: &movementID, OrgID: orgID, ID: id}); err != nil {
					return err
				}
			}
		}
		return q.CloseCount(ctx, sqlcdb.CloseCountParams{Status: StatusConfirmed, ClosedBy: &userID, OrgID: orgID, ID: countID})
	})
	return recorded, err
}

func (r *Repo) Cancel(ctx context.Context, orgID, userID, countID uuid.UUID) error {
	return db.InTx(ctx, r.pool, func(tx pgx.Tx) error {
		q := r.q.WithTx(tx)
		if _, err := lockExclusive(ctx, q, orgID, countID); err != nil {
			return err
		}
		return q.CloseCount(ctx, sqlcdb.CloseCountParams{Status: StatusCancelled, ClosedBy: &userID, OrgID: orgID, ID: countID})
	})
}

func lockExclusive(ctx context.Context, q *sqlcdb.Queries, orgID, countID uuid.UUID) (uuid.UUID, error) {
	row, err := q.LockCount(ctx, sqlcdb.LockCountParams{OrgID: orgID, ID: countID})
	if errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, ErrNotFound
	}
	if err != nil {
		return uuid.Nil, err
	}
	if row.Status != StatusOpen {
		return uuid.Nil, ErrClosed
	}
	return row.SiteID, nil
}

func publishRecorded(ctx context.Context, b realtime.Broadcaster, orgID uuid.UUID, r []movements.Result) {
	movements.PublishRecorded(ctx, b, orgID, r)
}
