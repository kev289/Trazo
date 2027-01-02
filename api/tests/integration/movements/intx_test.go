package movements_test

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/kev289/trazo/api/internal/movements"
	"github.com/kev289/trazo/api/internal/platform/db"
)

// RecordInTx is how other modules (purchase lists, counts) write movements
// inside their own transaction.

func (e *testEnv) adminID(t *testing.T) uuid.UUID {
	t.Helper()
	var id uuid.UUID
	if err := e.pool.QueryRow(context.Background(), `SELECT id FROM users WHERE org_id = $1 AND role = 'admin'`, e.orgID).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

func TestRecordInTxWritesAllOrNothing(t *testing.T) {
	e := newTestEnv(t)
	user := e.adminID(t)
	ctx := context.Background()

	err := db.InTx(ctx, e.pool, func(tx pgx.Tx) error {
		_, err := movements.RecordInTx(ctx, tx, e.orgID, []movements.Row{
			{ProductID: e.product, SiteID: e.siteA, UserID: user, Type: movements.TypeIn, Quantity: 5, IdempotencyKey: "intx-" + uuid.NewString()},
			{ProductID: e.product, SiteID: e.siteB, UserID: user, Type: movements.TypeIn, Quantity: 2, IdempotencyKey: "intx-" + uuid.NewString()},
		})
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	if e.stock(t, e.siteA) != 5 || e.stock(t, e.siteB) != 2 {
		t.Fatalf("expected 5 and 2, got %v and %v", e.stock(t, e.siteA), e.stock(t, e.siteB))
	}

	// The second row takes more than there is: the first one is rolled back too.
	err = db.InTx(ctx, e.pool, func(tx pgx.Tx) error {
		_, err := movements.RecordInTx(ctx, tx, e.orgID, []movements.Row{
			{ProductID: e.product, SiteID: e.siteA, UserID: user, Type: movements.TypeAdjustment, Quantity: -1, IdempotencyKey: "intx-" + uuid.NewString()},
			{ProductID: e.product, SiteID: e.siteB, UserID: user, Type: movements.TypeAdjustment, Quantity: -3, IdempotencyKey: "intx-" + uuid.NewString()},
		})
		return err
	})
	var insufficient *movements.InsufficientStockError
	if !errors.As(err, &insufficient) {
		t.Fatalf("expected not enough stock, got %v", err)
	}
	if e.stock(t, e.siteA) != 5 || e.stock(t, e.siteB) != 2 {
		t.Fatalf("nothing should have changed, got %v and %v", e.stock(t, e.siteA), e.stock(t, e.siteB))
	}
}

func TestRecordInTxRefusesBadRowsAndInactiveSites(t *testing.T) {
	e := newTestEnv(t)
	user := e.adminID(t)
	ctx := context.Background()
	record := func(row movements.Row) error {
		return db.InTx(ctx, e.pool, func(tx pgx.Tx) error {
			_, err := movements.RecordInTx(ctx, tx, e.orgID, []movements.Row{row})
			return err
		})
	}

	// An "in" with a negative quantity is a bug in the caller.
	err := record(movements.Row{ProductID: e.product, SiteID: e.siteA, UserID: user, Type: movements.TypeIn, Quantity: -1, IdempotencyKey: "intx-bad"})
	if !errors.Is(err, movements.ErrInvalidRow) {
		t.Fatalf("expected ErrInvalidRow, got %v", err)
	}

	e.exec(t, `UPDATE sites SET active = false WHERE id = $1`, e.siteB)
	err = record(movements.Row{ProductID: e.product, SiteID: e.siteB, UserID: user, Type: movements.TypeIn, Quantity: 1, IdempotencyKey: "intx-" + uuid.NewString()})
	if !errors.Is(err, movements.ErrSiteInactive) {
		t.Fatalf("expected ErrSiteInactive, got %v", err)
	}
}
