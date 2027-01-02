// Package purchases is the purchase list of roadmap step 2.
//
// A list belongs to one site and is built from that site's stock alerts: for
// each product with an active alert it suggests what is needed to reach the
// product's target stock. Whoever buys edits it (quantities, suppliers,
// products added or removed), exports it to Excel, CSV or a PDF ticket, and
// marks it received when the goods arrive. Receiving records one "in"
// movement per item in a single transaction, so the stock goes up exactly
// once.
//
// It is a list for whoever buys, not a purchase order: no approvals, prices
// or invoices. Only admins use it.
package purchases

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/kev289/trazo/api/internal/realtime"
)

// List statuses (the same as the CHECK on purchase_lists).
const (
	StatusOpen      = "open"
	StatusReceived  = "received"
	StatusCancelled = "cancelled"
)

const (
	maxQuantity       = 1_000_000
	maxSupplierLength = 120
	listLimit         = 100
)

var (
	ErrNotFound        = errors.New("the purchase list does not exist")
	ErrItemNotFound    = errors.New("the item is not on this purchase list")
	ErrProductNotFound = errors.New("the product does not exist")
	ErrSiteNotFound    = errors.New("the site does not exist")
	ErrSiteInactive    = errors.New("the site is deactivated")
	// ErrClosed: the list was already received or cancelled, so it no longer changes.
	ErrClosed = errors.New("the purchase list is already closed")
	// ErrDuplicateItem: the product is already on the list.
	ErrDuplicateItem = errors.New("the product is already on the list")
)

// OpenListError says the site already has an open list, and which one, so
// the screen can take the person there instead of making a second one.
type OpenListError struct {
	ListID uuid.UUID
}

func (e *OpenListError) Error() string {
	return fmt.Sprintf("the site already has an open purchase list (%s)", e.ListID)
}

// ValidationError gathers every invalid field with a problem code that the
// frontend translates.
type ValidationError struct {
	Fields map[string]string
}

func (e *ValidationError) Error() string {
	return fmt.Sprintf("invalid input: %v", e.Fields)
}

// Summary is one list as GET /purchase-lists shows it.
type Summary struct {
	ID            uuid.UUID  `json:"id"`
	SiteID        uuid.UUID  `json:"site_id"`
	SiteName      string     `json:"site_name"`
	Status        string     `json:"status"`
	CreatedAt     time.Time  `json:"created_at"`
	CreatedByName string     `json:"created_by_name"`
	ClosedAt      *time.Time `json:"closed_at"`
	ItemCount     int        `json:"item_count"`
}

// List is a list with its items (GET /purchase-lists/{id}).
type List struct {
	ID            uuid.UUID  `json:"id"`
	SiteID        uuid.UUID  `json:"site_id"`
	SiteName      string     `json:"site_name"`
	Status        string     `json:"status"`
	CreatedAt     time.Time  `json:"created_at"`
	CreatedByName string     `json:"created_by_name"`
	ClosedAt      *time.Time `json:"closed_at"`
	ClosedByName  *string    `json:"closed_by_name"`
	Items         []Item     `json:"items"`
}

// Item is one product on a list. Stock, MinStock and TargetStock are the
// product's numbers at the list's site right now, so the person can check
// the suggestion against them.
type Item struct {
	ID               uuid.UUID  `json:"id"`
	ProductID        uuid.UUID  `json:"product_id"`
	SKU              string     `json:"sku"`
	ProductName      string     `json:"product_name"`
	Unit             string     `json:"unit"`
	Supplier         *string    `json:"supplier"`
	Quantity         float64    `json:"quantity"`
	ReceivedQuantity *float64   `json:"received_quantity"`
	MovementID       *uuid.UUID `json:"movement_id"`
	Stock            float64    `json:"stock"`
	MinStock         float64    `json:"min_stock"`
	TargetStock      float64    `json:"target_stock"`
}

// CreateInput is the body of POST /purchase-lists.
type CreateInput struct {
	SiteID uuid.UUID `json:"site_id"`
}

// ItemInput is the body of POST /purchase-lists/{id}/items. Without a
// supplier, the product's supplier is used.
type ItemInput struct {
	ProductID uuid.UUID `json:"product_id"`
	Quantity  float64   `json:"quantity"`
	Supplier  *string   `json:"supplier"`
}

// ItemUpdate is the body of PUT /purchase-lists/{id}/items/{item_id}. It
// replaces both fields: a null supplier means "no supplier".
type ItemUpdate struct {
	Quantity float64 `json:"quantity"`
	Supplier *string `json:"supplier"`
}

// ReceiveInput is the body of POST /purchase-lists/{id}/receive. An item that
// is left out arrived as listed; a quantity of 0 means it did not arrive.
type ReceiveInput struct {
	Items []ReceivedItem `json:"items"`
}

type ReceivedItem struct {
	ItemID   uuid.UUID `json:"item_id"`
	Quantity float64   `json:"quantity"`
}

// Filter narrows GET /purchase-lists.
type Filter struct {
	SiteID *uuid.UUID
	Status string
}

// suggestion is a product with an active alert, as the database gives it.
type suggestion struct {
	ProductID uuid.UUID
	Supplier  *string
	Stock     float64
	Target    float64
}

// newItem is an item ready to insert.
type newItem struct {
	ProductID uuid.UUID
	Supplier  *string
	Quantity  float64
}

// receipt is the quantity that arrived of one item.
type receipt struct {
	ItemID    uuid.UUID
	ProductID uuid.UUID
	Quantity  float64
}

// store is what the service needs from the repo (an interface so the rules
// can be tested without a database).
type store interface {
	Create(ctx context.Context, orgID, siteID, userID uuid.UUID, items func([]suggestion) []newItem) (uuid.UUID, error)
	Get(ctx context.Context, orgID, id uuid.UUID) (List, error)
	List(ctx context.Context, orgID uuid.UUID, f Filter, limit int) ([]Summary, error)
	AddItem(ctx context.Context, orgID, listID uuid.UUID, item ItemInput) error
	UpdateItem(ctx context.Context, orgID, listID, itemID uuid.UUID, in ItemUpdate) error
	DeleteItem(ctx context.Context, orgID, listID, itemID uuid.UUID) error
	Receive(ctx context.Context, orgID, listID, userID uuid.UUID, pick func(items []receipt) ([]receipt, error)) (receiveResult, error)
	Cancel(ctx context.Context, orgID, listID, userID uuid.UUID) error
}

// Service holds the rules of purchase lists.
type Service struct {
	store  store
	events realtime.Broadcaster // nil: no events
}

func NewService(repo *Repo) *Service {
	return &Service{store: repo}
}

// PublishTo makes receiving a list announce the new stock to the open screens.
func (s *Service) PublishTo(b realtime.Broadcaster) {
	s.events = b
}

// Create makes the open list of a site from its active alerts.
func (s *Service) Create(ctx context.Context, orgID, userID uuid.UUID, in CreateInput) (List, error) {
	if in.SiteID == uuid.Nil {
		return List{}, &ValidationError{Fields: map[string]string{"site_id": "required"}}
	}
	id, err := s.store.Create(ctx, orgID, in.SiteID, userID, suggestItems)
	if err != nil {
		return List{}, err
	}
	return s.store.Get(ctx, orgID, id)
}

// suggestItems turns the alerts into items: the target minus the stock,
// rounded up to two decimals. A product already at its target is skipped.
func suggestItems(found []suggestion) []newItem {
	items := make([]newItem, 0, len(found))
	for _, f := range found {
		need := SuggestedQuantity(f.Stock, f.Target)
		if need <= 0 {
			continue
		}
		items = append(items, newItem{ProductID: f.ProductID, Supplier: f.Supplier, Quantity: need})
	}
	return items
}

// SuggestedQuantity is how much to buy to go from stock to target, rounded up
// to two decimals (0.1 + 0.2 must not become 0.30000000000000004).
func SuggestedQuantity(stock, target float64) float64 {
	need := target - stock
	if need <= 0 {
		return 0
	}
	return math.Ceil(math.Round(need*1e6)/1e4) / 100
}

func (s *Service) Get(ctx context.Context, orgID, id uuid.UUID) (List, error) {
	return s.store.Get(ctx, orgID, id)
}

func (s *Service) List(ctx context.Context, orgID uuid.UUID, f Filter) ([]Summary, error) {
	switch f.Status {
	case "", StatusOpen, StatusReceived, StatusCancelled:
	default:
		return nil, &ValidationError{Fields: map[string]string{"status": "invalid_status"}}
	}
	return s.store.List(ctx, orgID, f, listLimit)
}

func (s *Service) AddItem(ctx context.Context, orgID, listID uuid.UUID, in ItemInput) (List, error) {
	fields := map[string]string{}
	if in.ProductID == uuid.Nil {
		fields["product_id"] = "required"
	}
	checkQuantity(fields, in.Quantity)
	in.Supplier = cleanSupplier(fields, in.Supplier)
	if len(fields) > 0 {
		return List{}, &ValidationError{Fields: fields}
	}
	if err := s.store.AddItem(ctx, orgID, listID, in); err != nil {
		return List{}, err
	}
	return s.store.Get(ctx, orgID, listID)
}

func (s *Service) UpdateItem(ctx context.Context, orgID, listID, itemID uuid.UUID, in ItemUpdate) (List, error) {
	fields := map[string]string{}
	checkQuantity(fields, in.Quantity)
	in.Supplier = cleanSupplier(fields, in.Supplier)
	if len(fields) > 0 {
		return List{}, &ValidationError{Fields: fields}
	}
	if err := s.store.UpdateItem(ctx, orgID, listID, itemID, in); err != nil {
		return List{}, err
	}
	return s.store.Get(ctx, orgID, listID)
}

func (s *Service) DeleteItem(ctx context.Context, orgID, listID, itemID uuid.UUID) (List, error) {
	if err := s.store.DeleteItem(ctx, orgID, listID, itemID); err != nil {
		return List{}, err
	}
	return s.store.Get(ctx, orgID, listID)
}

// Receive closes the list and records what arrived as "in" movements.
func (s *Service) Receive(ctx context.Context, orgID, userID, listID uuid.UUID, in ReceiveInput) (List, error) {
	given := map[uuid.UUID]float64{}
	fields := map[string]string{}
	for i, r := range in.Items {
		key := fmt.Sprintf("items.%d", i)
		switch {
		case r.ItemID == uuid.Nil:
			fields[key+".item_id"] = "required"
		case r.Quantity < 0:
			fields[key+".quantity"] = "negative"
		case r.Quantity > maxQuantity:
			fields[key+".quantity"] = "too_large"
		}
		if _, dup := given[r.ItemID]; dup && r.ItemID != uuid.Nil {
			fields[key+".item_id"] = "duplicate"
		}
		given[r.ItemID] = r.Quantity
	}
	if len(fields) > 0 {
		return List{}, &ValidationError{Fields: fields}
	}

	pick := func(items []receipt) ([]receipt, error) {
		known := map[uuid.UUID]bool{}
		out := make([]receipt, 0, len(items))
		for _, it := range items {
			known[it.ItemID] = true
			if q, ok := given[it.ItemID]; ok {
				it.Quantity = q
			}
			out = append(out, it)
		}
		for id := range given {
			if !known[id] {
				return nil, ErrItemNotFound
			}
		}
		return out, nil
	}

	res, err := s.store.Receive(ctx, orgID, listID, userID, pick)
	if err != nil {
		return List{}, err
	}
	res.publish(ctx, s.events, orgID)
	return s.store.Get(ctx, orgID, listID)
}

func (s *Service) Cancel(ctx context.Context, orgID, userID, listID uuid.UUID) (List, error) {
	if err := s.store.Cancel(ctx, orgID, listID, userID); err != nil {
		return List{}, err
	}
	return s.store.Get(ctx, orgID, listID)
}

func checkQuantity(fields map[string]string, q float64) {
	switch {
	case q <= 0:
		fields["quantity"] = "must_be_positive"
	case q > maxQuantity:
		fields["quantity"] = "too_large"
	}
}

// cleanSupplier trims the supplier, turns "" into nil and checks its length.
func cleanSupplier(fields map[string]string, s *string) *string {
	if s == nil {
		return nil
	}
	t := strings.TrimSpace(*s)
	if t == "" {
		return nil
	}
	if len([]rune(t)) > maxSupplierLength {
		fields["supplier"] = "too_long"
	}
	return &t
}
