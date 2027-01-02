package invoices

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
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

// Create keeps the invoice and its lines, each matched to a product when one
// fits, with the invoice's quantity as the quantity to enter.
func (r *Repo) Create(ctx context.Context, orgID, userID, siteID uuid.UUID, fileName string, data []byte, p Parsed) (uuid.UUID, error) {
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
		var issue pgtype.Date
		if p.IssueDate != nil {
			issue = pgtype.Date{Time: *p.IssueDate, Valid: true}
		}
		currency := p.Currency
		if currency == "" {
			currency = "COP"
		}
		var err error
		id, err = q.InsertInvoice(ctx, sqlcdb.InsertInvoiceParams{
			OrgID: orgID, SiteID: siteID, Number: p.Number, Cufe: p.CUFE, IssueDate: issue, Currency: currency,
			SupplierNit: p.SupplierNIT, SupplierName: p.SupplierName, BuyerNit: optional(p.BuyerNIT),
			Subtotal: p.Subtotal, TaxTotal: p.TaxTotal, Total: p.Total,
			FileName: fileName, FileContent: data, CreatedBy: userID,
		})
		if err != nil {
			return r.duplicate(ctx, orgID, p.CUFE, err)
		}
		for _, l := range p.Lines {
			seller, standard := optional(l.SellerCode), optional(l.StandardCode)
			var productID *uuid.UUID
			match, err := q.MatchInvoiceLine(ctx, sqlcdb.MatchInvoiceLineParams{
				OrgID: orgID, StandardCode: standard, SellerCode: seller, SupplierNit: p.SupplierNIT,
			})
			switch {
			case err == nil:
				productID = &match
			case !errors.Is(err, pgx.ErrNoRows):
				return err
			}
			quantity := l.Quantity
			if err := q.InsertInvoiceLine(ctx, sqlcdb.InsertInvoiceLineParams{
				OrgID: orgID, InvoiceID: id, LineNumber: int32(l.Number), Description: l.Description,
				SellerCode: seller, StandardCode: standard, Quantity: l.Quantity, UnitCode: optional(l.UnitCode),
				UnitPrice: l.UnitPrice, LineTotal: l.LineTotal, TaxAmount: l.TaxAmount, TaxPercent: l.TaxPercent,
				ProductID: productID, EntryQuantity: &quantity,
			}); err != nil {
				var pgErr *pgconn.PgError
				if errors.As(err, &pgErr) && pgErr.Code == "23505" {
					return fmt.Errorf("%w: repeated line number %d", ErrUnreadable, l.Number)
				}
				return err
			}
		}
		return nil
	})
	return id, err
}

func (r *Repo) duplicate(ctx context.Context, orgID uuid.UUID, cufe string, err error) error {
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != "23505" || pgErr.ConstraintName != "purchase_invoices_one_per_cufe" {
		return err
	}
	prev, readErr := r.q.InvoiceByCUFE(ctx, sqlcdb.InvoiceByCUFEParams{OrgID: orgID, Cufe: cufe})
	if readErr != nil {
		return err
	}
	return &DuplicateError{InvoiceID: prev}
}

func (r *Repo) Get(ctx context.Context, orgID, id uuid.UUID) (Invoice, error) {
	row, err := r.q.GetInvoice(ctx, sqlcdb.GetInvoiceParams{OrgID: orgID, ID: id})
	if errors.Is(err, pgx.ErrNoRows) {
		return Invoice{}, ErrNotFound
	}
	if err != nil {
		return Invoice{}, err
	}
	lines, err := r.q.ListInvoiceLines(ctx, sqlcdb.ListInvoiceLinesParams{OrgID: orgID, InvoiceID: id})
	if err != nil {
		return Invoice{}, err
	}
	inv := Invoice{
		ID: row.ID, SiteID: row.SiteID, SiteName: row.SiteName, Number: row.Number, CUFE: row.Cufe,
		IssueDate: date(row.IssueDate), Currency: row.Currency, SupplierNIT: row.SupplierNit, SupplierName: row.SupplierName,
		BuyerNIT: row.BuyerNit, Subtotal: row.Subtotal, TaxTotal: row.TaxTotal, Total: row.Total, FileName: row.FileName,
		Status: row.Status, CreatedAt: row.CreatedAt, CreatedByName: row.CreatedByName,
		ReceivedAt: row.ReceivedAt, ReceivedByName: row.ReceivedByName, Lines: make([]Line, 0, len(lines)),
	}
	for _, l := range lines {
		inv.Lines = append(inv.Lines, Line{
			ID: l.ID, Number: int(l.LineNumber), Description: l.Description, SellerCode: l.SellerCode,
			StandardCode: l.StandardCode, Quantity: l.Quantity, UnitCode: l.UnitCode, UnitPrice: l.UnitPrice,
			LineTotal: l.LineTotal, TaxAmount: l.TaxAmount, TaxPercent: l.TaxPercent, ProductID: l.ProductID,
			ProductSKU: l.ProductSku, ProductName: l.ProductName, ProductUnit: l.ProductUnit,
			EntryQuantity: l.EntryQuantity, UnitCost: perUnit(l.LineTotal, l.EntryQuantity),
			UnitTax: perUnit(l.TaxAmount, l.EntryQuantity), MovementID: l.MovementID,
		})
	}
	return inv, nil
}

func (r *Repo) List(ctx context.Context, orgID uuid.UUID, limit int) ([]Summary, error) {
	rows, err := r.q.ListInvoices(ctx, sqlcdb.ListInvoicesParams{OrgID: orgID, RowLimit: int32(limit)})
	if err != nil {
		return nil, err
	}
	out := make([]Summary, 0, len(rows))
	for _, row := range rows {
		out = append(out, Summary{
			ID: row.ID, SiteID: row.SiteID, SiteName: row.SiteName, Number: row.Number, SupplierNIT: row.SupplierNit,
			SupplierName: row.SupplierName, IssueDate: date(row.IssueDate), Total: row.Total, Currency: row.Currency,
			Status: row.Status, CreatedAt: row.CreatedAt, LineCount: int(row.LineCount), MatchedCount: int(row.MatchedCount),
		})
	}
	return out, nil
}

func lockDraft(ctx context.Context, q *sqlcdb.Queries, orgID, id uuid.UUID) (sqlcdb.LockInvoiceRow, error) {
	row, err := q.LockInvoice(ctx, sqlcdb.LockInvoiceParams{OrgID: orgID, ID: id})
	if errors.Is(err, pgx.ErrNoRows) {
		return row, ErrNotFound
	}
	if err != nil {
		return row, err
	}
	if row.Status != StatusDraft {
		return row, ErrReceived
	}
	return row, nil
}

func (r *Repo) SetLine(ctx context.Context, orgID, invoiceID, lineID uuid.UUID, in LineInput) error {
	return db.InTx(ctx, r.pool, func(tx pgx.Tx) error {
		q := r.q.WithTx(tx)
		if _, err := lockDraft(ctx, q, orgID, invoiceID); err != nil {
			return err
		}
		if in.ProductID != nil {
			ok, err := q.ProductExists(ctx, sqlcdb.ProductExistsParams{OrgID: orgID, ID: *in.ProductID})
			if err != nil {
				return err
			}
			if !ok {
				return ErrProductNotFound
			}
		}
		_, err := q.SetInvoiceLine(ctx, sqlcdb.SetInvoiceLineParams{
			ProductID: in.ProductID, EntryQuantity: in.EntryQuantity, OrgID: orgID, InvoiceID: invoiceID, ID: lineID,
		})
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrLineNotFound
		}
		return err
	})
}

// Receive records one "in" movement per line with a product and a quantity,
// links each to its line and marks the invoice received, in one transaction.
func (r *Repo) Receive(ctx context.Context, orgID, userID, invoiceID uuid.UUID) ([]movements.Result, error) {
	var recorded []movements.Result
	err := db.InTx(ctx, r.pool, func(tx pgx.Tx) error {
		q := r.q.WithTx(tx)
		inv, err := lockDraft(ctx, q, orgID, invoiceID)
		if err != nil {
			return err
		}
		lines, err := q.InvoiceLinesToReceive(ctx, sqlcdb.InvoiceLinesToReceiveParams{OrgID: orgID, InvoiceID: invoiceID})
		if err != nil {
			return err
		}
		if len(lines) == 0 {
			return ErrNothingToEnter
		}
		// The note says which invoice it came from, in the history.
		note := fmt.Sprintf("%s · %s", inv.Number, inv.SupplierName)
		rows := make([]movements.Row, 0, len(lines))
		for _, l := range lines {
			rows = append(rows, movements.Row{
				ProductID: *l.ProductID, SiteID: inv.SiteID, UserID: userID, Type: movements.TypeIn,
				Quantity: *l.EntryQuantity, Note: &note, IdempotencyKey: "invoice-line-" + l.ID.String(),
			})
		}
		recorded, err = movements.RecordInTx(ctx, tx, orgID, rows)
		switch {
		case errors.Is(err, movements.ErrSiteInactive):
			return ErrSiteInactive
		case err != nil:
			return err
		}
		for i, l := range lines {
			id := recorded[i].Movement.ID
			if err := q.SetInvoiceLineMovement(ctx, sqlcdb.SetInvoiceLineMovementParams{MovementID: &id, OrgID: orgID, ID: l.ID}); err != nil {
				return err
			}
		}
		return q.MarkInvoiceReceived(ctx, sqlcdb.MarkInvoiceReceivedParams{ReceivedBy: &userID, OrgID: orgID, ID: invoiceID})
	})
	return recorded, err
}

func (r *Repo) Delete(ctx context.Context, orgID, invoiceID uuid.UUID) error {
	return db.InTx(ctx, r.pool, func(tx pgx.Tx) error {
		q := r.q.WithTx(tx)
		if _, err := lockDraft(ctx, q, orgID, invoiceID); err != nil {
			return err
		}
		if err := q.DeleteInvoiceLines(ctx, sqlcdb.DeleteInvoiceLinesParams{OrgID: orgID, InvoiceID: invoiceID}); err != nil {
			return err
		}
		return q.DeleteInvoice(ctx, sqlcdb.DeleteInvoiceParams{OrgID: orgID, ID: invoiceID})
	})
}

func (r *Repo) File(ctx context.Context, orgID, invoiceID uuid.UUID) (string, []byte, error) {
	row, err := r.q.InvoiceFile(ctx, sqlcdb.InvoiceFileParams{OrgID: orgID, ID: invoiceID})
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil, ErrNotFound
	}
	return row.FileName, row.FileContent, err
}

func publish(ctx context.Context, b realtime.Broadcaster, orgID uuid.UUID, r []movements.Result) {
	movements.PublishRecorded(ctx, b, orgID, r)
}

func optional(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func date(d pgtype.Date) *time.Time {
	if !d.Valid {
		return nil
	}
	t := d.Time
	return &t
}
