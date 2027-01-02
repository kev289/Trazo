// Data access of the purchase lists module.
package purchases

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

// Create makes the list and its suggested items in one transaction. The site
// is locked (FOR SHARE) so it cannot be deactivated halfway, and the partial
// unique index purchase_lists_one_open refuses a second open list.
func (r *Repo) Create(ctx context.Context, orgID, siteID, userID uuid.UUID, items func([]suggestion) []newItem) (uuid.UUID, error) {
	var id uuid.UUID
	err := db.InTx(ctx, r.pool, func(tx pgx.Tx) error {
		q := r.q.WithTx(tx)
		switch err := sites.CheckActive(ctx, q, orgID, siteID); {
		case errors.Is(err, sites.ErrNotFound):
			return ErrSiteNotFound
		case errors.Is(err, sites.ErrInactive):
			return ErrSiteInactive
		case err != nil:
			return err
		}

		list, err := q.CreatePurchaseList(ctx, sqlcdb.CreatePurchaseListParams{OrgID: orgID, SiteID: siteID, CreatedBy: userID})
		if err != nil {
			return r.openListError(ctx, orgID, siteID, err)
		}
		id = list.ID

		rows, err := q.PurchaseSuggestions(ctx, sqlcdb.PurchaseSuggestionsParams{OrgID: orgID, SiteID: siteID})
		if err != nil {
			return err
		}
		found := make([]suggestion, 0, len(rows))
		for _, row := range rows {
			found = append(found, suggestion{ProductID: row.ProductID, Supplier: row.Supplier, Stock: row.Quantity, Target: row.Target})
		}
		for _, it := range items(found) {
			if _, err := q.InsertPurchaseItem(ctx, sqlcdb.InsertPurchaseItemParams{
				OrgID: orgID, ListID: id, ProductID: it.ProductID, Supplier: it.Supplier, Quantity: it.Quantity,
			}); err != nil {
				return err
			}
		}
		return nil
	})
	return id, err
}

// openListError turns the unique violation of a second open list into
// *OpenListError with the id of the list that is already open.
func (r *Repo) openListError(ctx context.Context, orgID, siteID uuid.UUID, err error) error {
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != "23505" || pgErr.ConstraintName != "purchase_lists_one_open" {
		return err
	}
	// The transaction is aborted, so the open list is read with the pool.
	open, readErr := r.q.OpenPurchaseListOfSite(ctx, sqlcdb.OpenPurchaseListOfSiteParams{OrgID: orgID, SiteID: siteID})
	if readErr != nil {
		return err
	}
	return &OpenListError{ListID: open}
}

func (r *Repo) Get(ctx context.Context, orgID, id uuid.UUID) (List, error) {
	row, err := r.q.GetPurchaseList(ctx, sqlcdb.GetPurchaseListParams{OrgID: orgID, ID: id})
	if errors.Is(err, pgx.ErrNoRows) {
		return List{}, ErrNotFound
	}
	if err != nil {
		return List{}, err
	}
	rows, err := r.q.ListPurchaseItems(ctx, sqlcdb.ListPurchaseItemsParams{OrgID: orgID, ListID: id})
	if err != nil {
		return List{}, err
	}
	l := List{
		ID: row.ID, SiteID: row.SiteID, SiteName: row.SiteName, Status: row.Status,
		CreatedAt: row.CreatedAt, CreatedByName: row.CreatedByName,
		ClosedAt: row.ClosedAt, ClosedByName: row.ClosedByName,
		Items: make([]Item, 0, len(rows)),
	}
	for _, it := range rows {
		l.Items = append(l.Items, Item{
			ID: it.ID, ProductID: it.ProductID, SKU: it.Sku, ProductName: it.ProductName, Unit: it.Unit,
			Supplier: it.Supplier, Quantity: it.Quantity, ReceivedQuantity: it.ReceivedQuantity,
			MovementID: it.MovementID, Stock: it.Stock, MinStock: it.MinStock, TargetStock: it.TargetStock,
		})
	}
	return l, nil
}

func (r *Repo) List(ctx context.Context, orgID uuid.UUID, f Filter, limit int) ([]Summary, error) {
	var status *string
	if f.Status != "" {
		status = &f.Status
	}
	rows, err := r.q.ListPurchaseLists(ctx, sqlcdb.ListPurchaseListsParams{
		OrgID: orgID, SiteID: f.SiteID, Status: status, RowLimit: int32(limit),
	})
	if err != nil {
		return nil, err
	}
	out := make([]Summary, 0, len(rows))
	for _, row := range rows {
		out = append(out, Summary{
			ID: row.ID, SiteID: row.SiteID, SiteName: row.SiteName, Status: row.Status,
			CreatedAt: row.CreatedAt, CreatedByName: row.CreatedByName, ClosedAt: row.ClosedAt,
			ItemCount: int(row.ItemCount),
		})
	}
	return out, nil
}

// lockOpen locks the list and checks that it can still change.
func lockOpen(ctx context.Context, q *sqlcdb.Queries, orgID, listID uuid.UUID) (uuid.UUID, error) {
	row, err := q.LockPurchaseList(ctx, sqlcdb.LockPurchaseListParams{OrgID: orgID, ID: listID})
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

func (r *Repo) AddItem(ctx context.Context, orgID, listID uuid.UUID, in ItemInput) error {
	return db.InTx(ctx, r.pool, func(tx pgx.Tx) error {
		q := r.q.WithTx(tx)
		if _, err := lockOpen(ctx, q, orgID, listID); err != nil {
			return err
		}
		supplier := in.Supplier
		if supplier == nil {
			s, err := q.ProductSupplier(ctx, sqlcdb.ProductSupplierParams{OrgID: orgID, ID: in.ProductID})
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrProductNotFound
			}
			if err != nil {
				return err
			}
			supplier = s
		}
		_, err := q.InsertPurchaseItem(ctx, sqlcdb.InsertPurchaseItemParams{
			OrgID: orgID, ListID: listID, ProductID: in.ProductID, Supplier: supplier, Quantity: in.Quantity,
		})
		return translateItemError(err)
	})
}

func (r *Repo) UpdateItem(ctx context.Context, orgID, listID, itemID uuid.UUID, in ItemUpdate) error {
	return db.InTx(ctx, r.pool, func(tx pgx.Tx) error {
		q := r.q.WithTx(tx)
		if _, err := lockOpen(ctx, q, orgID, listID); err != nil {
			return err
		}
		_, err := q.UpdatePurchaseItem(ctx, sqlcdb.UpdatePurchaseItemParams{
			OrgID: orgID, ListID: listID, ID: itemID, Quantity: in.Quantity, Supplier: in.Supplier,
		})
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrItemNotFound
		}
		return err
	})
}

func (r *Repo) DeleteItem(ctx context.Context, orgID, listID, itemID uuid.UUID) error {
	return db.InTx(ctx, r.pool, func(tx pgx.Tx) error {
		q := r.q.WithTx(tx)
		if _, err := lockOpen(ctx, q, orgID, listID); err != nil {
			return err
		}
		_, err := q.DeletePurchaseItem(ctx, sqlcdb.DeletePurchaseItemParams{OrgID: orgID, ListID: listID, ID: itemID})
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrItemNotFound
		}
		return err
	})
}

// receiveResult keeps the movements a receipt wrote, to announce them after
// the commit.
type receiveResult struct {
	movements []movements.Result
}

func (r receiveResult) publish(ctx context.Context, b realtime.Broadcaster, orgID uuid.UUID) {
	movements.PublishRecorded(ctx, b, orgID, r.movements)
}

// Receive locks the list, records one "in" movement per item that arrived
// and closes the list, all in one transaction. The list's lock makes a
// second receipt wait, and then it finds the list closed (ErrClosed): the
// stock never goes up twice.
func (r *Repo) Receive(ctx context.Context, orgID, listID, userID uuid.UUID, pick func([]receipt) ([]receipt, error)) (receiveResult, error) {
	var res receiveResult
	err := db.InTx(ctx, r.pool, func(tx pgx.Tx) error {
		q := r.q.WithTx(tx)
		siteID, err := lockOpen(ctx, q, orgID, listID)
		if err != nil {
			return err
		}
		rows, err := q.PurchaseItemsToReceive(ctx, sqlcdb.PurchaseItemsToReceiveParams{OrgID: orgID, ListID: listID})
		if err != nil {
			return err
		}
		items := make([]receipt, 0, len(rows))
		for _, row := range rows {
			items = append(items, receipt{ItemID: row.ID, ProductID: row.ProductID, Quantity: row.Quantity})
		}
		items, err = pick(items)
		if err != nil {
			return err
		}

		var toRecord []movements.Row
		var recorded []receipt
		for _, it := range items {
			if it.Quantity <= 0 {
				continue
			}
			toRecord = append(toRecord, movements.Row{
				ProductID: it.ProductID,
				SiteID:    siteID,
				UserID:    userID,
				Type:      movements.TypeIn,
				Quantity:  it.Quantity,
				// One key per item: even a bug that reached here twice could
				// not add the same item twice.
				IdempotencyKey: "purchase-item-" + it.ItemID.String(),
			})
			recorded = append(recorded, it)
		}
		if len(toRecord) > 0 {
			res.movements, err = movements.RecordInTx(ctx, tx, orgID, toRecord)
			switch {
			case errors.Is(err, movements.ErrSiteInactive):
				return ErrSiteInactive
			case errors.Is(err, movements.ErrSiteNotFound):
				return ErrSiteNotFound
			case err != nil:
				return err
			}
		}

		byItem := map[uuid.UUID]uuid.UUID{}
		for i, it := range recorded {
			byItem[it.ItemID] = res.movements[i].Movement.ID
		}
		for _, it := range items {
			var movementID *uuid.UUID
			if id, ok := byItem[it.ItemID]; ok {
				movementID = &id
			}
			if err := q.SetPurchaseItemReceived(ctx, sqlcdb.SetPurchaseItemReceivedParams{
				OrgID: orgID, ID: it.ItemID, ReceivedQuantity: &it.Quantity, MovementID: movementID,
			}); err != nil {
				return err
			}
		}
		return q.ClosePurchaseList(ctx, sqlcdb.ClosePurchaseListParams{
			OrgID: orgID, ID: listID, Status: StatusReceived, ClosedBy: &userID,
		})
	})
	return res, err
}

func (r *Repo) Cancel(ctx context.Context, orgID, listID, userID uuid.UUID) error {
	return db.InTx(ctx, r.pool, func(tx pgx.Tx) error {
		q := r.q.WithTx(tx)
		if _, err := lockOpen(ctx, q, orgID, listID); err != nil {
			return err
		}
		return q.ClosePurchaseList(ctx, sqlcdb.ClosePurchaseListParams{
			OrgID: orgID, ID: listID, Status: StatusCancelled, ClosedBy: &userID,
		})
	})
}

func translateItemError(err error) error {
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) {
		return err
	}
	switch {
	case pgErr.Code == "23505" && pgErr.ConstraintName == "purchase_list_items_list_id_product_id_key":
		return ErrDuplicateItem
	case pgErr.Code == "23503" && pgErr.ConstraintName == "purchase_list_items_org_id_product_id_fkey":
		return ErrProductNotFound
	}
	return err
}
