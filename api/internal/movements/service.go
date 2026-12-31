// Business rules of the movements module.
//
// A movement is anything that changes the stock of a product at a site:
//
//	in          something arrives (a purchase, a return)      quantity > 0
//	out         something is used or leaves                   quantity < 0
//	adjustment  a correction after a count (admin only)       quantity != 0
//	transfer    leaves one site and enters another            two rows, see Transfer
//
// Movements are the source of truth: stock_levels is only a running total that
// the repo updates in the same transaction that inserts the movement. No other
// endpoint edits the stock.
//
// Like the other modules, the service knows nothing about HTTP or SQL. It
// validates, applies the permission rules and asks the repo to write.
package movements

import (
	"context"
	"errors"
	"fmt"
	"math"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/kev289/trazo/api/internal/auth"
	"github.com/kev289/trazo/api/internal/realtime"
)

// Movement types (the same as the CHECK on the movements table).
const (
	TypeIn         = "in"
	TypeOut        = "out"
	TypeAdjustment = "adjustment"
	TypeTransfer   = "transfer"
)

const (
	maxNoteLength = 500
	// maxQuantity stops typos like "7701234567890" (a scanner that typed the
	// barcode into the quantity field, for example).
	maxQuantity = 1_000_000
)

// idempotencyKeyPattern: what a client may send as its key. The client usually
// sends a UUID. The colon is left out on purpose, because a transfer stores
// its two rows as "<key>:out" and "<key>:in", and that way a client key can
// never collide with one of those.
var idempotencyKeyPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{8,100}$`)

// Errors the service can return. The handler turns them into HTTP codes.
var (
	ErrProductNotFound = errors.New("the product does not exist")
	ErrSiteNotFound    = errors.New("the site does not exist")
	// ErrSiteInactive: the site was deactivated and takes no new movements.
	ErrSiteInactive = errors.New("the site is deactivated and takes no new movements")
	// ErrSiteNotAllowed: an operator tried to work with a site that is not theirs.
	ErrSiteNotAllowed = errors.New("you can only record or see movements of your own site")
	// ErrAdminOnly: an operator tried an adjustment.
	ErrAdminOnly = errors.New("only an admin can record adjustments")
	// ErrIdempotencyConflict: the key was already used for a different movement.
	// That is a bug in the client (it reused a key), not a retry.
	ErrIdempotencyConflict = errors.New("that idempotency key was already used for a different movement")
)

// InsufficientStockError says there is not enough stock for a stock out.
// It carries how much there is, so the screen can show it.
type InsufficientStockError struct {
	Available float64
}

func (e *InsufficientStockError) Error() string {
	return fmt.Sprintf("not enough stock: %v available", e.Available)
}

// ValidationError gathers every invalid field, with a problem code per field
// ("required", "must_be_positive"...) that the frontend translates.
type ValidationError struct {
	Fields map[string]string
}

func (e *ValidationError) Error() string {
	return fmt.Sprintf("invalid input: %v", e.Fields)
}

// Actor is who records the movement. The handler builds it from the session;
// the service uses it for the permission rules.
type Actor struct {
	UserID uuid.UUID
	Role   string
	SiteID *uuid.UUID // nil = admin of every site
}

func (a Actor) isOperator() bool { return a.Role == auth.RoleOperator }

// Movement is one row of the history as the API returns it.
// Quantity carries its sign: positive came in, negative went out.
type Movement struct {
	ID         uuid.UUID  `json:"id"`
	ProductID  uuid.UUID  `json:"product_id"`
	SiteID     uuid.UUID  `json:"site_id"`
	UserID     uuid.UUID  `json:"user_id"`
	Type       string     `json:"type"`
	Quantity   float64    `json:"quantity"`
	Note       *string    `json:"note"`
	TransferID *uuid.UUID `json:"transfer_id"`
	CreatedAt  time.Time  `json:"created_at"`
}

// MovementInput is the body of POST /movements.
//
// For "in" and "out" the quantity is how many, always positive: the type
// already says the direction and the service puts the sign. That way a kiosk
// only needs the operator to type "2". An adjustment carries its own sign
// (-3 if 3 were missing at the count, +1 if one more turned up).
type MovementInput struct {
	ProductID      uuid.UUID  `json:"product_id"`
	SiteID         *uuid.UUID `json:"site_id"` // optional: defaults to the user's site
	Type           string     `json:"type"`
	Quantity       float64    `json:"quantity"`
	Note           *string    `json:"note"`
	IdempotencyKey string     `json:"idempotency_key"`
}

// TransferInput is the body of POST /transfers.
type TransferInput struct {
	ProductID      uuid.UUID  `json:"product_id"`
	FromSiteID     *uuid.UUID `json:"from_site_id"` // optional: defaults to the user's site
	ToSiteID       uuid.UUID  `json:"to_site_id"`
	Quantity       float64    `json:"quantity"` // how many, always positive
	Note           *string    `json:"note"`
	IdempotencyKey string     `json:"idempotency_key"`
}

// Result is what recording a movement returns.
type Result struct {
	Movement Movement `json:"movement"`
	// Stock is how much there is at that site after the movement.
	Stock float64 `json:"stock"`
	// Replayed is true when the key had already been used for this same
	// movement: nothing new was recorded, the original is returned.
	Replayed bool `json:"replayed"`
}

// TransferResult is what recording a transfer returns.
type TransferResult struct {
	TransferID uuid.UUID `json:"transfer_id"`
	Out        Movement  `json:"out"`
	In         Movement  `json:"in"`
	FromStock  float64   `json:"from_stock"`
	ToStock    float64   `json:"to_stock"`
	Replayed   bool      `json:"replayed"`
}

// HistoryItem is one row of GET /movements, with the names the screen needs
// so it does not have to ask for every product and site.
type HistoryItem struct {
	Movement
	ProductSKU  string `json:"product_sku"`
	ProductName string `json:"product_name"`
	ProductUnit string `json:"product_unit"`
	SiteName    string `json:"site_name"`
	UserName    string `json:"user_name"`
	// CounterpartSiteName is, for a transfer, the other site: where it went
	// (on the negative row) or where it came from (on the positive one).
	CounterpartSiteName *string `json:"counterpart_site_name"`
}

// Filter narrows the history. Every field is optional.
type Filter struct {
	ProductID *uuid.UUID
	SiteID    *uuid.UUID
	From      *time.Time // inclusive
	To        *time.Time // exclusive
	Page      int        // starts at 1
	Limit     int
}

// History is one page of the history.
type History struct {
	Movements []HistoryItem `json:"movements"`
	Page      int           `json:"page"`
	Limit     int           `json:"limit"`
	HasMore   bool          `json:"has_more"`
}

// store is what the service needs from the repo. It is an interface so the
// validation and permission rules can be tested without a database (see
// service_test.go); in production it is *Repo.
type store interface {
	Record(ctx context.Context, orgID uuid.UUID, row newMovement) (Result, error)
	Transfer(ctx context.Context, orgID uuid.UUID, t newTransfer) (TransferResult, error)
	List(ctx context.Context, orgID uuid.UUID, f Filter, offset, limit int) ([]HistoryItem, error)
}

// newMovement is a movement already validated, with the quantity signed.
type newMovement struct {
	ProductID      uuid.UUID
	SiteID         uuid.UUID
	UserID         uuid.UUID
	Type           string
	Quantity       float64
	Note           *string
	IdempotencyKey string
}

// newTransfer is a transfer already validated. Quantity is positive.
type newTransfer struct {
	ProductID      uuid.UUID
	FromSiteID     uuid.UUID
	ToSiteID       uuid.UUID
	UserID         uuid.UUID
	Quantity       float64
	Note           *string
	IdempotencyKey string
}

// Service holds the business rules of movements.
type Service struct {
	store  store
	events realtime.Broadcaster // nil: no events (see PublishTo in events.go)
}

func NewService(repo *Repo) *Service {
	return &Service{store: repo}
}

// Record validates and records an in, out or adjustment.
func (s *Service) Record(ctx context.Context, orgID uuid.UUID, actor Actor, in MovementInput) (Result, error) {
	fields := map[string]string{}

	if in.ProductID == uuid.Nil {
		fields["product_id"] = "required"
	}

	site := in.SiteID
	if site == nil {
		site = actor.SiteID
	}
	if site == nil {
		fields["site_id"] = "required"
	}

	in.Type = strings.TrimSpace(in.Type)
	switch in.Type {
	case TypeIn, TypeOut:
		checkPositive(fields, in.Quantity)
	case TypeAdjustment:
		switch {
		case in.Quantity == 0:
			fields["quantity"] = "must_not_be_zero"
		case math.Abs(in.Quantity) > maxQuantity:
			fields["quantity"] = "too_large"
		}
	case TypeTransfer:
		// A transfer has two sites, so it has its own endpoint.
		fields["type"] = "use_transfers"
	case "":
		fields["type"] = "required"
	default:
		fields["type"] = "invalid_type"
	}

	in.Note = cleanNote(fields, in.Note)
	// An adjustment changes the stock without anything physically moving, so
	// it has to say why ("count of Dec 31", "broken box").
	if in.Type == TypeAdjustment && in.Note == nil {
		fields["note"] = "required"
	}
	checkKey(fields, in.IdempotencyKey)

	if len(fields) > 0 {
		return Result{}, &ValidationError{Fields: fields}
	}

	// Permissions, once the input is known to be well formed.
	if in.Type == TypeAdjustment && actor.Role != auth.RoleAdmin {
		return Result{}, ErrAdminOnly
	}
	if actor.isOperator() && !sameSite(site, actor.SiteID) {
		return Result{}, ErrSiteNotAllowed
	}

	quantity := in.Quantity
	if in.Type == TypeOut {
		quantity = -quantity // the database stores stock outs as negative
	}

	res, err := s.store.Record(ctx, orgID, newMovement{
		ProductID:      in.ProductID,
		SiteID:         *site,
		UserID:         actor.UserID,
		Type:           in.Type,
		Quantity:       quantity,
		Note:           in.Note,
		IdempotencyKey: in.IdempotencyKey,
	})
	if err == nil && !res.Replayed {
		// The store has committed by now: the screens that refetch on this
		// event will find the new stock.
		s.publish(ctx, orgID, StockChanged{
			ProductID: res.Movement.ProductID,
			Type:      res.Movement.Type,
			Levels:    []SiteStock{{SiteID: res.Movement.SiteID, Quantity: res.Stock}},
		})
	}
	return res, err
}

// Transfer validates and records a transfer between two sites: an out at the
// origin and an in at the destination, in one transaction.
func (s *Service) Transfer(ctx context.Context, orgID uuid.UUID, actor Actor, in TransferInput) (TransferResult, error) {
	fields := map[string]string{}

	if in.ProductID == uuid.Nil {
		fields["product_id"] = "required"
	}

	from := in.FromSiteID
	if from == nil {
		from = actor.SiteID
	}
	if from == nil {
		fields["from_site_id"] = "required"
	}
	if in.ToSiteID == uuid.Nil {
		fields["to_site_id"] = "required"
	} else if from != nil && *from == in.ToSiteID {
		fields["to_site_id"] = "same_site"
	}

	checkPositive(fields, in.Quantity)
	in.Note = cleanNote(fields, in.Note)
	checkKey(fields, in.IdempotencyKey)

	if len(fields) > 0 {
		return TransferResult{}, &ValidationError{Fields: fields}
	}

	// An operator sends stock out of their own site. Receiving is not
	// something they record: the transfer already adds it at the destination.
	if actor.isOperator() && !sameSite(from, actor.SiteID) {
		return TransferResult{}, ErrSiteNotAllowed
	}

	res, err := s.store.Transfer(ctx, orgID, newTransfer{
		ProductID:      in.ProductID,
		FromSiteID:     *from,
		ToSiteID:       in.ToSiteID,
		UserID:         actor.UserID,
		Quantity:       in.Quantity,
		Note:           in.Note,
		IdempotencyKey: in.IdempotencyKey,
	})
	if err == nil && !res.Replayed {
		// One event for both sites, so a screen refetches the product once.
		s.publish(ctx, orgID, StockChanged{
			ProductID: in.ProductID,
			Type:      TypeTransfer,
			Levels: []SiteStock{
				{SiteID: *from, Quantity: res.FromStock},
				{SiteID: in.ToSiteID, Quantity: res.ToStock},
			},
		})
	}
	return res, err
}

// List returns one page of the history. An operator only sees their own site.
func (s *Service) List(ctx context.Context, orgID uuid.UUID, actor Actor, f Filter) (History, error) {
	if f.From != nil && f.To != nil && !f.To.After(*f.From) {
		return History{}, &ValidationError{Fields: map[string]string{"to": "before_from"}}
	}

	if actor.isOperator() {
		if f.SiteID == nil {
			f.SiteID = actor.SiteID
		} else if !sameSite(f.SiteID, actor.SiteID) {
			return History{}, ErrSiteNotAllowed
		}
	}

	// Ask for one more row than the page holds: if it comes, there is a next
	// page. Cheaper than a COUNT(*) over the whole history.
	offset := (f.Page - 1) * f.Limit
	items, err := s.store.List(ctx, orgID, f, offset, f.Limit+1)
	if err != nil {
		return History{}, err
	}

	h := History{Movements: items, Page: f.Page, Limit: f.Limit}
	if len(items) > f.Limit {
		h.Movements = items[:f.Limit]
		h.HasMore = true
	}
	return h, nil
}

func checkPositive(fields map[string]string, q float64) {
	switch {
	case q <= 0:
		fields["quantity"] = "must_be_positive"
	case q > maxQuantity:
		fields["quantity"] = "too_large"
	}
}

func checkKey(fields map[string]string, key string) {
	switch {
	case key == "":
		fields["idempotency_key"] = "required"
	case !idempotencyKeyPattern.MatchString(key):
		fields["idempotency_key"] = "invalid_key"
	}
}

// cleanNote trims the note, turns "" into nil and checks its length.
func cleanNote(fields map[string]string, note *string) *string {
	if note == nil {
		return nil
	}
	t := strings.TrimSpace(*note)
	if t == "" {
		return nil
	}
	if len([]rune(t)) > maxNoteLength {
		fields["note"] = "too_long"
	}
	return &t
}

func sameSite(a, b *uuid.UUID) bool {
	return a != nil && b != nil && *a == *b
}
