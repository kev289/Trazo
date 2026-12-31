// Data access for the movements module.
//
// This is where the two promises of the module are kept:
//
//  1. Transaction: the movement row and the stock change are written together
//     (db.InTx). If the stock change fails, the movement is not saved either.
//  2. Idempotency: the movement is inserted with ON CONFLICT DO NOTHING on
//     (org_id, idempotency_key). If the key was already used, nothing is
//     written and the movement that was already there is returned, so a
//     retry never subtracts twice.
package movements

import (
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/kev289/trazo/api/internal/platform/db"
	"github.com/kev289/trazo/api/internal/platform/db/sqlcdb"
	"github.com/kev289/trazo/api/internal/sites"
)

// Repo saves and reads movements. It receives the pool (and not only the
// queries) because it opens transactions.
type Repo struct {
	pool *pgxpool.Pool
	q    *sqlcdb.Queries
}

func NewRepo(pool *pgxpool.Pool) *Repo {
	return &Repo{pool: pool, q: sqlcdb.New(pool)}
}

// Record writes one movement and updates the stock, in one transaction.
func (r *Repo) Record(ctx context.Context, orgID uuid.UUID, m newMovement) (Result, error) {
	var res Result
	err := db.InTx(ctx, r.pool, func(tx pgx.Tx) error {
		q := r.q.WithTx(tx)

		// Lock the site first (FOR SHARE) so nobody deactivates it while this
		// movement is being written. An inactive site only matters for a new
		// movement: a retry of one recorded before the site was closed still
		// gets its original answer.
		inactive, err := lockSites(ctx, q, orgID, m.SiteID)
		if err != nil {
			return err
		}

		row, err := q.InsertMovement(ctx, sqlcdb.InsertMovementParams{
			OrgID:          orgID,
			ProductID:      m.ProductID,
			SiteID:         m.SiteID,
			UserID:         m.UserID,
			Type:           m.Type,
			Quantity:       m.Quantity,
			Note:           m.Note,
			IdempotencyKey: m.IdempotencyKey,
		})
		if errors.Is(err, pgx.ErrNoRows) {
			// ON CONFLICT DO NOTHING returned nothing: the key already exists.
			// The stock is NOT touched; we answer with what was recorded the
			// first time.
			res, err = r.replay(ctx, q, orgID, m)
			return err
		}
		if err != nil {
			return translateError(err)
		}
		if inactive {
			return ErrSiteInactive
		}

		stock, err := applyStockChange(ctx, q, orgID, m.ProductID, m.SiteID, m.Quantity)
		if err != nil {
			return err
		}

		res = Result{Movement: toMovement(row), Stock: stock}
		return nil
	})
	if err != nil {
		return Result{}, r.withAvailable(ctx, orgID, m.ProductID, m.SiteID, err)
	}
	return res, nil
}

// lockSites locks the sites of a movement with FOR SHARE until the
// transaction ends (see sites.CheckActive) and says whether any of them is
// inactive. They are locked in a fixed order (lowest id first), like the stock
// rows of a transfer. A site that does not exist is ErrSiteNotFound.
func lockSites(ctx context.Context, q *sqlcdb.Queries, orgID uuid.UUID, ids ...uuid.UUID) (inactive bool, err error) {
	ordered := slices.Clone(ids)
	slices.SortFunc(ordered, func(a, b uuid.UUID) int { return strings.Compare(a.String(), b.String()) })
	for _, id := range slices.Compact(ordered) {
		switch err := sites.CheckActive(ctx, q, orgID, id); {
		case errors.Is(err, sites.ErrInactive):
			inactive = true
		case errors.Is(err, sites.ErrNotFound):
			return false, ErrSiteNotFound
		case err != nil:
			return false, err
		}
	}
	return inactive, nil
}

// applyStockChange adds delta to the stock of the product at the site and
// returns the new quantity. It must run inside the movement's transaction.
func applyStockChange(ctx context.Context, q *sqlcdb.Queries, orgID, productID, siteID uuid.UUID, delta float64) (float64, error) {
	err := q.EnsureStockLevel(ctx, sqlcdb.EnsureStockLevelParams{OrgID: orgID, ProductID: productID, SiteID: siteID})
	if err != nil {
		return 0, translateError(err)
	}
	stock, err := q.ApplyStockChange(ctx, sqlcdb.ApplyStockChangeParams{
		OrgID:     orgID,
		ProductID: productID,
		SiteID:    siteID,
		Delta:     delta,
	})
	if err != nil {
		return 0, translateError(err)
	}
	return stock, nil
}

// replay answers a retry: it reads the movement that already has the key and
// checks it is the same movement. If the client sends the same key with
// different data, that is a bug in the client and it gets a conflict.
func (r *Repo) replay(ctx context.Context, q *sqlcdb.Queries, orgID uuid.UUID, m newMovement) (Result, error) {
	prev, err := q.GetMovementByKey(ctx, sqlcdb.GetMovementByKeyParams{OrgID: orgID, IdempotencyKey: m.IdempotencyKey})
	if err != nil {
		return Result{}, err
	}
	if prev.ProductID != m.ProductID || prev.SiteID != m.SiteID || prev.Type != m.Type || prev.Quantity != m.Quantity {
		return Result{}, ErrIdempotencyConflict
	}
	stock, err := q.GetStockQuantity(ctx, sqlcdb.GetStockQuantityParams{OrgID: orgID, ProductID: m.ProductID, SiteID: m.SiteID})
	if err != nil {
		return Result{}, err
	}
	return Result{Movement: toMovement(prev), Stock: stock, Replayed: true}, nil
}

// Transfer writes the two rows of a transfer (out at the origin, in at the
// destination) and moves the stock, all in one transaction. Stock is never
// "lost" between sites: either both sides happen or neither does.
func (r *Repo) Transfer(ctx context.Context, orgID uuid.UUID, t newTransfer) (TransferResult, error) {
	// The two rows need their own keys (the key is unique per organization),
	// both derived from the client's key.
	outKey := t.IdempotencyKey + ":out"
	inKey := t.IdempotencyKey + ":in"
	transferID := uuid.New()

	var res TransferResult
	err := db.InTx(ctx, r.pool, func(tx pgx.Tx) error {
		q := r.q.WithTx(tx)

		inactive, err := lockSites(ctx, q, orgID, t.FromSiteID, t.ToSiteID)
		if err != nil {
			return err
		}

		outRow, err := q.InsertMovement(ctx, sqlcdb.InsertMovementParams{
			OrgID:          orgID,
			ProductID:      t.ProductID,
			SiteID:         t.FromSiteID,
			UserID:         t.UserID,
			Type:           TypeTransfer,
			Quantity:       -t.Quantity,
			Note:           t.Note,
			TransferID:     &transferID,
			IdempotencyKey: outKey,
		})
		if errors.Is(err, pgx.ErrNoRows) {
			res, err = r.replayTransfer(ctx, q, orgID, t, outKey, inKey)
			return err
		}
		if err != nil {
			return translateError(err)
		}
		if inactive {
			return ErrSiteInactive
		}

		inRow, err := q.InsertMovement(ctx, sqlcdb.InsertMovementParams{
			OrgID:          orgID,
			ProductID:      t.ProductID,
			SiteID:         t.ToSiteID,
			UserID:         t.UserID,
			Type:           TypeTransfer,
			Quantity:       t.Quantity,
			Note:           t.Note,
			TransferID:     &transferID,
			IdempotencyKey: inKey,
		})
		if errors.Is(err, pgx.ErrNoRows) {
			// The out key was free but the in key was taken. Client keys
			// cannot contain ":", so only a bug could cause this.
			return ErrIdempotencyConflict
		}
		if err != nil {
			return translateError(err)
		}

		// Both stock rows are locked in the same order (lowest site id first)
		// in every transfer. Without that, a transfer A→B and another B→A of
		// the same product at the same moment could each lock one row and
		// wait for the other forever (a deadlock).
		changes := []struct {
			site  uuid.UUID
			delta float64
			stock *float64
		}{
			{t.FromSiteID, -t.Quantity, &res.FromStock},
			{t.ToSiteID, t.Quantity, &res.ToStock},
		}
		if changes[1].site.String() < changes[0].site.String() {
			changes[0], changes[1] = changes[1], changes[0]
		}
		for _, c := range changes {
			stock, err := applyStockChange(ctx, q, orgID, t.ProductID, c.site, c.delta)
			if err != nil {
				return err
			}
			*c.stock = stock
		}

		res.TransferID = transferID
		res.Out = toMovement(outRow)
		res.In = toMovement(inRow)
		return nil
	})
	if err != nil {
		// Only the origin can run out of stock.
		return TransferResult{}, r.withAvailable(ctx, orgID, t.ProductID, t.FromSiteID, err)
	}
	return res, nil
}

func (r *Repo) replayTransfer(ctx context.Context, q *sqlcdb.Queries, orgID uuid.UUID, t newTransfer, outKey, inKey string) (TransferResult, error) {
	outRow, err := q.GetMovementByKey(ctx, sqlcdb.GetMovementByKeyParams{OrgID: orgID, IdempotencyKey: outKey})
	if err != nil {
		return TransferResult{}, err
	}
	inRow, err := q.GetMovementByKey(ctx, sqlcdb.GetMovementByKeyParams{OrgID: orgID, IdempotencyKey: inKey})
	if err != nil {
		return TransferResult{}, err
	}
	if outRow.ProductID != t.ProductID || outRow.SiteID != t.FromSiteID || inRow.SiteID != t.ToSiteID || inRow.Quantity != t.Quantity {
		return TransferResult{}, ErrIdempotencyConflict
	}
	fromStock, err := q.GetStockQuantity(ctx, sqlcdb.GetStockQuantityParams{OrgID: orgID, ProductID: t.ProductID, SiteID: t.FromSiteID})
	if err != nil {
		return TransferResult{}, err
	}
	toStock, err := q.GetStockQuantity(ctx, sqlcdb.GetStockQuantityParams{OrgID: orgID, ProductID: t.ProductID, SiteID: t.ToSiteID})
	if err != nil {
		return TransferResult{}, err
	}
	return TransferResult{
		TransferID: *outRow.TransferID,
		Out:        toMovement(outRow),
		In:         toMovement(inRow),
		FromStock:  fromStock,
		ToStock:    toStock,
		Replayed:   true,
	}, nil
}

// List reads up to limit rows of the history, skipping the first offset.
func (r *Repo) List(ctx context.Context, orgID uuid.UUID, f Filter, offset, limit int) ([]HistoryItem, error) {
	rows, err := r.q.ListMovements(ctx, sqlcdb.ListMovementsParams{
		OrgID:       orgID,
		ProductID:   f.ProductID,
		SiteID:      f.SiteID,
		CreatedFrom: f.From,
		CreatedTo:   f.To,
		RowLimit:    int32(limit),
		RowOffset:   int32(offset),
	})
	if err != nil {
		return nil, err
	}
	items := make([]HistoryItem, 0, len(rows))
	for _, row := range rows {
		items = append(items, HistoryItem{
			Movement: Movement{
				ID:         row.ID,
				ProductID:  row.ProductID,
				SiteID:     row.SiteID,
				UserID:     row.UserID,
				Type:       row.Type,
				Quantity:   row.Quantity,
				Note:       row.Note,
				TransferID: row.TransferID,
				CreatedAt:  row.CreatedAt,
			},
			ProductSKU:          row.ProductSku,
			ProductName:         row.ProductName,
			ProductUnit:         row.ProductUnit,
			SiteName:            row.SiteName,
			UserName:            row.UserName,
			CounterpartSiteName: row.CounterpartSiteName,
		})
	}
	return items, nil
}

// withAvailable fills in how much stock there is when the error is
// "not enough stock". It reads it after the transaction was rolled back, so
// it is the real current value.
func (r *Repo) withAvailable(ctx context.Context, orgID, productID, siteID uuid.UUID, err error) error {
	var insufficient *InsufficientStockError
	if !errors.As(err, &insufficient) {
		return err
	}
	available, readErr := r.q.GetStockQuantity(ctx, sqlcdb.GetStockQuantityParams{OrgID: orgID, ProductID: productID, SiteID: siteID})
	if readErr == nil {
		insufficient.Available = available
	}
	return insufficient
}

// Postgres error codes we care about.
const (
	codeForeignKeyViolation = "23503"
	codeCheckViolation      = "23514"
)

// translateError turns Postgres errors into the module's errors. The
// constraint names come from the migrations (Postgres made up the foreign key
// names from the columns: movements_org_id_product_id_fkey...).
func translateError(err error) error {
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) {
		return err
	}
	switch pgErr.Code {
	case codeCheckViolation:
		if pgErr.ConstraintName == "stock_levels_quantity_not_negative" {
			return &InsufficientStockError{}
		}
	case codeForeignKeyViolation:
		// The composite keys (org_id, id) also reject a product or site of
		// another organization, which to the caller is the same as "does not exist".
		switch pgErr.ConstraintName {
		case "movements_org_id_product_id_fkey", "stock_levels_org_id_product_id_fkey":
			return ErrProductNotFound
		case "movements_org_id_site_id_fkey", "stock_levels_org_id_site_id_fkey":
			return ErrSiteNotFound
		}
	}
	return err
}

func toMovement(row sqlcdb.Movement) Movement {
	return Movement{
		ID:         row.ID,
		ProductID:  row.ProductID,
		SiteID:     row.SiteID,
		UserID:     row.UserID,
		Type:       row.Type,
		Quantity:   row.Quantity,
		Note:       row.Note,
		TransferID: row.TransferID,
		CreatedAt:  row.CreatedAt,
	}
}
