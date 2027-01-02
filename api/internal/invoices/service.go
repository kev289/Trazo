package invoices

import (
	"context"
	"errors"
	"fmt"
	"math"
	"time"

	"github.com/google/uuid"

	"github.com/kev289/trazo/api/internal/realtime"
)

const (
	StatusDraft    = "draft"
	StatusReceived = "received"
	listLimit      = 100
	maxQuantity    = 1_000_000
)

var (
	ErrNotFound        = errors.New("the invoice does not exist")
	ErrLineNotFound    = errors.New("the line is not on this invoice")
	ErrProductNotFound = errors.New("the product does not exist")
	ErrSiteNotFound    = errors.New("the site does not exist")
	ErrSiteInactive    = errors.New("the site is deactivated")
	ErrReceived        = errors.New("the invoice was already received")
	ErrNothingToEnter  = errors.New("no line has a product and a quantity to enter")
)

// DuplicateError says the invoice (its CUFE) was already uploaded, and where.
type DuplicateError struct {
	InvoiceID uuid.UUID
}

func (e *DuplicateError) Error() string {
	return fmt.Sprintf("the invoice was already uploaded (%s)", e.InvoiceID)
}

type ValidationError struct {
	Fields map[string]string
}

func (e *ValidationError) Error() string {
	return fmt.Sprintf("invalid input: %v", e.Fields)
}

// Summary is one invoice as GET /invoices lists it.
type Summary struct {
	ID           uuid.UUID  `json:"id"`
	SiteID       uuid.UUID  `json:"site_id"`
	SiteName     string     `json:"site_name"`
	Number       string     `json:"number"`
	SupplierNIT  string     `json:"supplier_nit"`
	SupplierName string     `json:"supplier_name"`
	IssueDate    *time.Time `json:"issue_date"`
	Total        float64    `json:"total"`
	Currency     string     `json:"currency"`
	Status       string     `json:"status"`
	CreatedAt    time.Time  `json:"created_at"`
	LineCount    int        `json:"line_count"`
	MatchedCount int        `json:"matched_count"`
}

// Invoice is an invoice with its lines (GET /invoices/{id}).
type Invoice struct {
	ID             uuid.UUID  `json:"id"`
	SiteID         uuid.UUID  `json:"site_id"`
	SiteName       string     `json:"site_name"`
	Number         string     `json:"number"`
	CUFE           string     `json:"cufe"`
	IssueDate      *time.Time `json:"issue_date"`
	Currency       string     `json:"currency"`
	SupplierNIT    string     `json:"supplier_nit"`
	SupplierName   string     `json:"supplier_name"`
	BuyerNIT       *string    `json:"buyer_nit"`
	Subtotal       float64    `json:"subtotal"`
	TaxTotal       float64    `json:"tax_total"`
	Total          float64    `json:"total"`
	FileName       string     `json:"file_name"`
	Status         string     `json:"status"`
	CreatedAt      time.Time  `json:"created_at"`
	CreatedByName  string     `json:"created_by_name"`
	ReceivedAt     *time.Time `json:"received_at"`
	ReceivedByName *string    `json:"received_by_name"`
	Lines          []Line     `json:"lines"`
}

// Line is one line of the invoice. UnitCost and UnitTax are per unit of the
// product that entered (the line's total and VAT over entry_quantity), which
// is the cost of each piece when a box of 100 is one invoice unit.
type Line struct {
	ID            uuid.UUID  `json:"id"`
	Number        int        `json:"line_number"`
	Description   string     `json:"description"`
	SellerCode    *string    `json:"seller_code"`
	StandardCode  *string    `json:"standard_code"`
	Quantity      float64    `json:"quantity"`
	UnitCode      *string    `json:"unit_code"`
	UnitPrice     float64    `json:"unit_price"`
	LineTotal     float64    `json:"line_total"`
	TaxAmount     float64    `json:"tax_amount"`
	TaxPercent    float64    `json:"tax_percent"`
	ProductID     *uuid.UUID `json:"product_id"`
	ProductSKU    *string    `json:"product_sku"`
	ProductName   *string    `json:"product_name"`
	ProductUnit   *string    `json:"product_unit"`
	EntryQuantity *float64   `json:"entry_quantity"`
	UnitCost      *float64   `json:"unit_cost"`
	UnitTax       *float64   `json:"unit_tax"`
	MovementID    *uuid.UUID `json:"movement_id"`
}

// LineInput is the body of PUT /invoices/{id}/lines/{line_id}: which product
// the line is (null = none, such as freight) and how many of its units entered.
type LineInput struct {
	ProductID     *uuid.UUID `json:"product_id"`
	EntryQuantity *float64   `json:"entry_quantity"`
}

type Service struct {
	repo   *Repo
	events realtime.Broadcaster
}

func NewService(repo *Repo) *Service {
	return &Service{repo: repo}
}

func (s *Service) PublishTo(b realtime.Broadcaster) {
	s.events = b
}

// Upload reads the file, matches its lines to products and keeps it as a draft.
func (s *Service) Upload(ctx context.Context, orgID, userID, siteID uuid.UUID, name string, data []byte) (Invoice, error) {
	if siteID == uuid.Nil {
		return Invoice{}, &ValidationError{Fields: map[string]string{"site_id": "required"}}
	}
	p, err := Parse(name, data)
	if err != nil {
		return Invoice{}, err
	}
	id, err := s.repo.Create(ctx, orgID, userID, siteID, name, data, p)
	if err != nil {
		return Invoice{}, err
	}
	return s.repo.Get(ctx, orgID, id)
}

func (s *Service) Get(ctx context.Context, orgID, id uuid.UUID) (Invoice, error) {
	return s.repo.Get(ctx, orgID, id)
}

func (s *Service) List(ctx context.Context, orgID uuid.UUID) ([]Summary, error) {
	return s.repo.List(ctx, orgID, listLimit)
}

func (s *Service) SetLine(ctx context.Context, orgID, invoiceID, lineID uuid.UUID, in LineInput) (Invoice, error) {
	if in.EntryQuantity != nil {
		switch q := *in.EntryQuantity; {
		case q < 0:
			return Invoice{}, &ValidationError{Fields: map[string]string{"entry_quantity": "negative"}}
		case q > maxQuantity:
			return Invoice{}, &ValidationError{Fields: map[string]string{"entry_quantity": "too_large"}}
		}
	}
	if err := s.repo.SetLine(ctx, orgID, invoiceID, lineID, in); err != nil {
		return Invoice{}, err
	}
	return s.repo.Get(ctx, orgID, invoiceID)
}

func (s *Service) Receive(ctx context.Context, orgID, userID, invoiceID uuid.UUID) (Invoice, error) {
	recorded, err := s.repo.Receive(ctx, orgID, userID, invoiceID)
	if err != nil {
		return Invoice{}, err
	}
	publish(ctx, s.events, orgID, recorded)
	return s.repo.Get(ctx, orgID, invoiceID)
}

func (s *Service) Delete(ctx context.Context, orgID, invoiceID uuid.UUID) error {
	return s.repo.Delete(ctx, orgID, invoiceID)
}

func (s *Service) File(ctx context.Context, orgID, invoiceID uuid.UUID) (string, []byte, error) {
	return s.repo.File(ctx, orgID, invoiceID)
}

// perUnit divides a line's amount over the units that entered, rounded to
// 4 decimals.
func perUnit(amount float64, units *float64) *float64 {
	if units == nil || *units <= 0 {
		return nil
	}
	v := math.Round(amount / *units * 1e4) / 1e4
	return &v
}
