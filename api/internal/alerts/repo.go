// Data access for the alerts module.
package alerts

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/kev289/trazo/api/internal/platform/db"
	"github.com/kev289/trazo/api/internal/platform/db/sqlcdb"
)

// Repo receives the pool because each check is a transaction.
type Repo struct {
	pool *pgxpool.Pool
	q    *sqlcdb.Queries
}

func NewRepo(pool *pgxpool.Pool) *Repo {
	return &Repo{pool: pool, q: sqlcdb.New(pool)}
}

// Evaluate checks one product at one site and opens, refreshes or resolves
// its alert. It returns the change, or nil when nothing changed.
//
// It locks the stock row first (LockStockForAlert, FOR NO KEY UPDATE), so two
// checks of the same product + site run one after the other and the second
// one reads the stock the first one could not see yet. See db/queries/alerts.sql.
func (r *Repo) Evaluate(ctx context.Context, orgID, productID, siteID uuid.UUID) (*Event, error) {
	var event *Event
	err := db.InTx(ctx, r.pool, func(tx pgx.Tx) error {
		q := r.q.WithTx(tx)
		stock, err := q.LockStockForAlert(ctx, sqlcdb.LockStockForAlertParams{OrgID: orgID, ProductID: productID, SiteID: siteID})
		if errors.Is(err, pgx.ErrNoRows) {
			// The product never reached that site: nothing to watch.
			return nil
		}
		if err != nil {
			return err
		}

		active, err := q.GetActiveAlert(ctx, sqlcdb.GetActiveAlertParams{OrgID: orgID, ProductID: productID, SiteID: siteID})
		found := err == nil
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return err
		}

		var row sqlcdb.StockAlert
		var typ EventType
		switch decide(stock.Below, stock.Quantity, stock.MinQuantity, current{exists: found, quantity: active.Quantity, minStock: active.MinQuantity}) {
		case actionOpen:
			typ = EventOpened
			row, err = q.OpenAlert(ctx, sqlcdb.OpenAlertParams{
				OrgID: orgID, ProductID: productID, SiteID: siteID,
				Quantity: stock.Quantity, MinQuantity: stock.MinQuantity,
			})
		case actionRefresh:
			typ = EventUpdated
			row, err = q.RefreshAlert(ctx, sqlcdb.RefreshAlertParams{
				ID: active.ID, Quantity: stock.Quantity, MinQuantity: stock.MinQuantity,
			})
		case actionResolve:
			typ = EventResolved
			row, err = q.ResolveAlert(ctx, sqlcdb.ResolveAlertParams{
				ID: active.ID, Quantity: stock.Quantity, MinQuantity: stock.MinQuantity,
			})
		default:
			return nil
		}
		if err != nil {
			return err
		}
		event = &Event{Type: typ, Alert: toStockAlert(row)}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return event, nil
}

// Expand turns a scope with a nil product or site into the exact product +
// site pairs it covers. An exact scope comes back as it is.
func (r *Repo) Expand(ctx context.Context, s Scope) ([]Scope, error) {
	if s.exact() {
		return []Scope{s}, nil
	}
	rows, err := r.q.StockRowsInScope(ctx, sqlcdb.StockRowsInScopeParams{OrgID: s.OrgID, ProductID: s.ProductID, SiteID: s.SiteID})
	if err != nil {
		return nil, err
	}
	out := make([]Scope, 0, len(rows))
	for _, row := range rows {
		out = append(out, Scope{OrgID: s.OrgID, ProductID: &row.ProductID, SiteID: &row.SiteID})
	}
	return out, nil
}

// SweepCandidates returns up to limit product + site pairs whose alert does
// not match their stock. orgID nil = every organization.
func (r *Repo) SweepCandidates(ctx context.Context, orgID *uuid.UUID, limit int32) ([]Scope, error) {
	rows, err := r.q.SweepCandidates(ctx, sqlcdb.SweepCandidatesParams{OrgID: orgID, RowLimit: limit})
	if err != nil {
		return nil, err
	}
	out := make([]Scope, 0, len(rows))
	for _, row := range rows {
		out = append(out, Scope{OrgID: row.OrgID, ProductID: &row.ProductID, SiteID: &row.SiteID})
	}
	return out, nil
}

// List returns the active alerts of an organization (siteID nil = every site)
// and how many there are.
func (r *Repo) List(ctx context.Context, orgID uuid.UUID, siteID *uuid.UUID, limit int32) (List, error) {
	rows, err := r.q.ListActiveAlerts(ctx, sqlcdb.ListActiveAlertsParams{OrgID: orgID, SiteID: siteID, RowLimit: limit})
	if err != nil {
		return List{}, err
	}
	counts, err := r.q.CountActiveAlerts(ctx, sqlcdb.CountActiveAlertsParams{OrgID: orgID, SiteID: siteID})
	if err != nil {
		return List{}, err
	}
	list := List{Alerts: make([]Alert, 0, len(rows)), Active: counts.Active, Unacknowledged: counts.Unacknowledged}
	for _, row := range rows {
		list.Alerts = append(list.Alerts, Alert(row))
	}
	return list, nil
}

// Get reads one alert of the organization.
func (r *Repo) Get(ctx context.Context, orgID, id uuid.UUID) (StockAlert, error) {
	row, err := r.q.GetAlert(ctx, sqlcdb.GetAlertParams{OrgID: orgID, ID: id})
	if errors.Is(err, pgx.ErrNoRows) {
		return StockAlert{}, ErrNotFound
	}
	if err != nil {
		return StockAlert{}, err
	}
	return toStockAlert(row), nil
}

// Acknowledge marks an active alert as seen by userID. A resolved alert is
// ErrResolved.
func (r *Repo) Acknowledge(ctx context.Context, orgID, id, userID uuid.UUID) (StockAlert, error) {
	row, err := r.q.AcknowledgeAlert(ctx, sqlcdb.AcknowledgeAlertParams{OrgID: orgID, ID: id, UserID: &userID})
	if errors.Is(err, pgx.ErrNoRows) {
		// It existed a moment ago (the service read it), so it was resolved in between.
		return StockAlert{}, ErrResolved
	}
	if err != nil {
		return StockAlert{}, err
	}
	return toStockAlert(row), nil
}

func toStockAlert(row sqlcdb.StockAlert) StockAlert {
	return StockAlert{
		ID:             row.ID,
		OrgID:          row.OrgID,
		ProductID:      row.ProductID,
		SiteID:         row.SiteID,
		Quantity:       row.Quantity,
		MinStock:       row.MinQuantity,
		OpenedAt:       row.OpenedAt,
		AcknowledgedAt: row.AcknowledgedAt,
		ResolvedAt:     row.ResolvedAt,
	}
}
