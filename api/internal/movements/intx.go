// Movements that other modules record inside their own transaction.
//
// A purchase list that is received, a count that is confirmed or an import
// writes many movements that must all happen or none. Those modules open the
// transaction, do their own writes and call RecordInTx for the movements, so
// the stock still only changes together with its movement row.
package movements

import (
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/kev289/trazo/api/internal/platform/db/sqlcdb"
	"github.com/kev289/trazo/api/internal/realtime"
)

// Row is a movement another module has already validated. Quantity carries
// its sign (positive comes in). Type is TypeIn, TypeOut or TypeAdjustment;
// transfers keep their own endpoint.
type Row struct {
	ProductID      uuid.UUID
	SiteID         uuid.UUID
	UserID         uuid.UUID
	Type           string
	Quantity       float64
	Note           *string
	IdempotencyKey string
}

// ErrInvalidRow is a Row that breaks the rules of a movement. It is a bug in
// the caller, not something a person can fix.
var ErrInvalidRow = errors.New("invalid movement row")

// RecordInTx writes the rows and changes the stock inside tx. It returns one
// Result per row, in the order given. The sites are locked first (inactive
// is ErrSiteInactive) and the stock rows are changed in a fixed order
// (product id, then site id), so two such transactions never deadlock.
//
// A key that was already used is ErrIdempotencyConflict: the caller locks
// what it records (a list, a count) so a second try never reaches here.
// Not enough stock is an *InsufficientStockError.
func RecordInTx(ctx context.Context, tx pgx.Tx, orgID uuid.UUID, rows []Row) ([]Result, error) {
	q := sqlcdb.New(tx)
	for _, r := range rows {
		if !validRow(r) {
			return nil, ErrInvalidRow
		}
	}

	siteIDs := make([]uuid.UUID, 0, len(rows))
	for _, r := range rows {
		siteIDs = append(siteIDs, r.SiteID)
	}
	if inactive, err := lockSites(ctx, q, orgID, siteIDs...); err != nil {
		return nil, err
	} else if inactive {
		return nil, ErrSiteInactive
	}

	order := make([]int, len(rows))
	for i := range order {
		order[i] = i
	}
	slices.SortStableFunc(order, func(a, b int) int {
		if c := strings.Compare(rows[a].ProductID.String(), rows[b].ProductID.String()); c != 0 {
			return c
		}
		return strings.Compare(rows[a].SiteID.String(), rows[b].SiteID.String())
	})

	results := make([]Result, len(rows))
	for _, i := range order {
		r := rows[i]
		row, err := q.InsertMovement(ctx, sqlcdb.InsertMovementParams{
			OrgID:          orgID,
			ProductID:      r.ProductID,
			SiteID:         r.SiteID,
			UserID:         r.UserID,
			Type:           r.Type,
			Quantity:       r.Quantity,
			Note:           r.Note,
			IdempotencyKey: r.IdempotencyKey,
		})
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrIdempotencyConflict
		}
		if err != nil {
			return nil, translateError(err)
		}
		stock, err := applyStockChange(ctx, q, orgID, r.ProductID, r.SiteID, r.Quantity)
		if err != nil {
			// Not enough stock aborts the transaction, so nothing more can
			// be read here: the caller reads the stock after the rollback.
			return nil, err
		}
		results[i] = Result{Movement: toMovement(row), Stock: stock}
	}
	return results, nil
}

func validRow(r Row) bool {
	if r.ProductID == uuid.Nil || r.SiteID == uuid.Nil || r.UserID == uuid.Nil {
		return false
	}
	if r.IdempotencyKey == "" || len(r.IdempotencyKey) > 200 {
		return false
	}
	switch r.Type {
	case TypeIn:
		return r.Quantity > 0
	case TypeOut:
		return r.Quantity < 0
	case TypeAdjustment:
		return r.Quantity != 0
	}
	return false
}

// PublishRecorded tells the open screens about movements that RecordInTx
// wrote, once the caller's transaction has committed. One "stock.changed"
// per product, with every site that changed. b may be nil (no events).
func PublishRecorded(ctx context.Context, b realtime.Broadcaster, orgID uuid.UUID, results []Result) {
	if b == nil {
		return
	}
	s := &Service{events: b}
	byProduct := map[uuid.UUID]*StockChanged{}
	var order []uuid.UUID
	for _, r := range results {
		ev, ok := byProduct[r.Movement.ProductID]
		if !ok {
			ev = &StockChanged{ProductID: r.Movement.ProductID, Type: r.Movement.Type}
			byProduct[r.Movement.ProductID] = ev
			order = append(order, r.Movement.ProductID)
		}
		ev.Levels = append(ev.Levels, SiteStock{SiteID: r.Movement.SiteID, Quantity: r.Stock})
	}
	for _, id := range order {
		s.publish(ctx, orgID, *byProduct[id])
	}
}
