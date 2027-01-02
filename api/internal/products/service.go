// Business rules of the products module.
//
// The service knows nothing about HTTP or SQL: it receives Go data, validates
// it and asks the repo to save or read it. That is why it can be tested
// without starting a server.
package products

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/kev289/trazo/api/internal/categories"
)

// Errors the service can return. The handler turns them into HTTP codes with
// errors.Is (see handler.go).
var (
	ErrNotFound         = errors.New("product not found")
	ErrDuplicateSKU     = errors.New("a product with that SKU already exists")
	ErrDuplicateBarcode = errors.New("a product with that barcode already exists")
	ErrCategoryNotFound = errors.New("the category does not exist")
	ErrSiteNotFound     = errors.New("the site does not exist")
	ErrSiteInactive     = errors.New("the site is inactive")
)

// ValidationError gathers every invalid field at once, so the caller can fix
// them all instead of one at a time.
//
// The values are problem codes, not sentences ("required", "negative"...).
// The API serves people in several languages, so the frontend turns each code
// into a message in the user's language (see web/src/i18n).
type ValidationError struct {
	Fields map[string]string // field -> problem code
}

func (e *ValidationError) Error() string {
	return fmt.Sprintf("invalid input: %v", e.Fields)
}

// Product is how a product looks outside the database. It is different from
// the struct sqlc generates on purpose: that way we can change the database
// without changing what the API returns, and the other way around.
type Product struct {
	ID         uuid.UUID       `json:"id"`
	CategoryID *uuid.UUID      `json:"category_id"`
	SKU        string          `json:"sku"`
	Name       string          `json:"name"`
	Unit       string          `json:"unit"`
	Attributes json.RawMessage `json:"attributes"`
	MinStock   float64         `json:"min_stock"`
	// TargetStock is how much a site should have after a purchase (the
	// purchase list suggests the difference). null = twice the minimum.
	TargetStock *float64  `json:"target_stock"`
	Supplier    *string   `json:"supplier"`
	Barcode     *string   `json:"barcode"`
	CreatedAt   time.Time `json:"created_at"`
}

// StockLevel is how much of a product there is at a site.
//
// SiteMinStock is the minimum set for this site (null = none). MinStock is
// the one that applies: the site's, or else the product's min_stock. The
// alerts worker uses the same rule (see internal/alerts).
type StockLevel struct {
	SiteID       uuid.UUID `json:"site_id"`
	SiteName     string    `json:"site_name"`
	Quantity     float64   `json:"quantity"`
	Location     *string   `json:"location"`
	UpdatedAt    time.Time `json:"updated_at"`
	SiteMinStock *float64  `json:"site_min_stock"`
	MinStock     float64   `json:"min_stock"`
}

// Stock states a list item can have (see ListProducts in db/queries/products.sql).
const (
	StockOut = "out" // nothing left in scope
	StockLow = "low" // at or below the minimum at some site in scope
	StockOK  = "ok"
)

// ListFilter narrows GET /products. Every field is optional.
type ListFilter struct {
	Q          string
	CategoryID *uuid.UUID
	SiteID     *uuid.UUID // count the stock at this site only; nil = every active site
	StockState string     // StockOut, StockLow, StockOK or "" for any
}

// SiteStock is how much of a product there is at one active site.
type SiteStock struct {
	SiteID   uuid.UUID `json:"site_id"`
	SiteName string    `json:"site_name"`
	Quantity float64   `json:"quantity"`
}

// ListItem is a product as the list shows it: the product plus its stock in
// the filter's scope, its state and its stock at each active site.
type ListItem struct {
	Product
	Stock       float64     `json:"stock"`
	StockState  string      `json:"stock_state"`
	StockBySite []SiteStock `json:"stock_by_site"`
}

// SiteMinStockInput is the body of PUT /products/{id}/sites/{site_id}/min-stock.
// null goes back to the product's minimum.
type SiteMinStockInput struct {
	MinStock *float64 `json:"min_stock"`
}

// Detail is a product with its stock per site (GET /products/{id}).
type Detail struct {
	Product
	StockLevels []StockLevel `json:"stock_levels"`
}

// ProductInput holds the fields sent when creating or updating.
// Pointers (*string) tell "not sent" (nil) apart from "empty".
type ProductInput struct {
	CategoryID *uuid.UUID      `json:"category_id"`
	SKU        string          `json:"sku"`
	Name       string          `json:"name"`
	Unit       string          `json:"unit"`
	Attributes json.RawMessage `json:"attributes"`
	MinStock   float64         `json:"min_stock"`
	// null (or left out) = twice the minimum; see Product.TargetStock.
	TargetStock *float64 `json:"target_stock"`
	Supplier    *string  `json:"supplier"`
	Barcode     *string  `json:"barcode"`
}

// Page says which part of a list is requested.
type Page struct {
	Number int // starts at 1
	Limit  int // how many per page
}

// Service holds the business rules of products.
type Service struct {
	repo *Repo
}

func NewService(repo *Repo) *Service {
	return &Service{repo: repo}
}

// Create validates the input and saves a new product.
func (s *Service) Create(ctx context.Context, orgID uuid.UUID, in ProductInput) (Product, error) {
	in, err := s.validate(ctx, orgID, in)
	if err != nil {
		return Product{}, err
	}
	return s.repo.Create(ctx, orgID, in)
}

// Update replaces every field of a product (PUT).
func (s *Service) Update(ctx context.Context, orgID, id uuid.UUID, in ProductInput) (Product, error) {
	in, err := s.validate(ctx, orgID, in)
	if err != nil {
		return Product{}, err
	}
	return s.repo.Update(ctx, orgID, id, in)
}

// Detail returns the product with its stock per site.
func (s *Service) Detail(ctx context.Context, orgID, id uuid.UUID) (Detail, error) {
	p, err := s.repo.Get(ctx, orgID, id)
	if err != nil {
		return Detail{}, err
	}
	levels, err := s.repo.StockLevels(ctx, orgID, id)
	if err != nil {
		return Detail{}, err
	}
	return Detail{Product: p, StockLevels: levels}, nil
}

// SetSiteMinStock sets or clears the minimum of a product at one site and
// returns the product's detail with it.
func (s *Service) SetSiteMinStock(ctx context.Context, orgID, productID, siteID uuid.UUID, in SiteMinStockInput) (Detail, error) {
	if in.MinStock != nil && *in.MinStock < 0 {
		return Detail{}, &ValidationError{Fields: map[string]string{"min_stock": "negative"}}
	}
	if err := s.repo.SetSiteMinStock(ctx, orgID, productID, siteID, in.MinStock); err != nil {
		return Detail{}, err
	}
	return s.Detail(ctx, orgID, productID)
}

// ByCode looks up an exact SKU or barcode (kiosk scanner).
func (s *Service) ByCode(ctx context.Context, orgID uuid.UUID, code string) (Product, error) {
	return s.repo.GetByCode(ctx, orgID, strings.TrimSpace(code))
}

// List returns one page of products. If f.Q has text, it searches; otherwise
// it lists everything in natural order. Both take the same filters.
func (s *Service) List(ctx context.Context, orgID uuid.UUID, f ListFilter, p Page) ([]ListItem, error) {
	limit := int32(p.Limit)
	offset := int32((p.Number - 1) * p.Limit)

	switch f.StockState {
	case "", StockOut, StockLow, StockOK:
	default:
		return nil, &ValidationError{Fields: map[string]string{"stock": "invalid_option"}}
	}
	if f.SiteID != nil {
		// An unknown site would only show every product at 0 ("out"), which
		// looks like a real answer. Better to say the site does not exist.
		if err := s.repo.CheckSite(ctx, orgID, *f.SiteID); err != nil {
			return nil, err
		}
	}

	var (
		items []ListItem
		err   error
	)
	if f.Q = strings.TrimSpace(f.Q); f.Q != "" {
		items, err = s.repo.Search(ctx, orgID, f, limit, offset)
	} else {
		items, err = s.repo.List(ctx, orgID, f, limit, offset)
	}
	if err != nil {
		return nil, err
	}
	return items, s.repo.FillStockBySite(ctx, orgID, items)
}

// validate cleans the input (trims spaces) and checks the rules. It returns
// the clean input or a *ValidationError with every problem.
func (s *Service) validate(ctx context.Context, orgID uuid.UUID, in ProductInput) (ProductInput, error) {
	fields := map[string]string{}

	in.SKU = strings.TrimSpace(in.SKU)
	in.Name = strings.TrimSpace(in.Name)
	in.Unit = strings.TrimSpace(in.Unit)
	in.Supplier = cleanOptional(in.Supplier)
	in.Barcode = cleanOptional(in.Barcode)

	if in.SKU == "" {
		fields["sku"] = "required"
	}
	if in.Name == "" {
		fields["name"] = "required"
	}
	if in.Unit == "" {
		fields["unit"] = "required"
	}
	if in.MinStock < 0 {
		fields["min_stock"] = "negative"
	}
	// A target below the minimum would suggest buying too little to clear
	// the alert.
	if in.TargetStock != nil {
		switch {
		case *in.TargetStock < 0:
			fields["target_stock"] = "negative"
		case *in.TargetStock < in.MinStock:
			fields["target_stock"] = "below_min"
		}
	}

	// Attributes: if missing, an empty object. If present, they must be an object.
	if len(in.Attributes) == 0 || string(in.Attributes) == "null" {
		in.Attributes = json.RawMessage(`{}`)
	}
	var attributes map[string]any
	if err := json.Unmarshal(in.Attributes, &attributes); err != nil {
		fields["attributes"] = "must_be_object" // for example {"diameter_mm": 6}
	}

	// A product without a category cannot carry attributes: there is no
	// template that says which ones are valid.
	if in.CategoryID == nil && len(attributes) > 0 {
		fields["attributes"] = "attributes_without_category"
	}

	// If the product has a category, its attributes are checked against that
	// category's template (the rules live in the categories module).
	if in.CategoryID != nil && attributes != nil {
		schema, err := s.repo.CategorySchema(ctx, orgID, *in.CategoryID)
		switch {
		case errors.Is(err, ErrCategoryNotFound):
			fields["category_id"] = "category_not_found"
		case err != nil:
			return in, err // database error: not the caller's fault
		default:
			for field, problem := range categories.ValidateAttributes(schema, attributes) {
				fields["attributes."+field] = problem
			}
		}
	}

	if len(fields) > 0 {
		return in, &ValidationError{Fields: fields}
	}
	return in, nil
}

// cleanOptional trims spaces and turns "" into nil (null in the database).
func cleanOptional(s *string) *string {
	if s == nil {
		return nil
	}
	t := strings.TrimSpace(*s)
	if t == "" {
		return nil
	}
	return &t
}
