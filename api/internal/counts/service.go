// Package counts is the physical count of roadmap step 2.
//
// A count compares what is on the shelf with what Trazo says at one site. A
// full count covers every product of the site; a cycle count covers one
// category, one shelf (the start of the location, "C07") or both. An admin
// opens it; admins and the operators of that site type what they count, by
// line or by scanning codes; an admin confirms it, and every difference
// becomes an adjustment movement, so the history explains the new stock.
//
// What is recorded is counted - stock when that line was counted, not
// counted - stock now: a product taken out after it was counted is not
// counted twice.
package counts

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/kev289/trazo/api/internal/auth"
	"github.com/kev289/trazo/api/internal/realtime"
)

const (
	KindFull  = "full"
	KindCycle = "cycle"

	StatusOpen      = "open"
	StatusConfirmed = "confirmed"
	StatusCancelled = "cancelled"

	maxQuantity     = 1_000_000
	maxPrefixLength = 40
	maxNoteLength   = 500
	listLimit       = 100
)

var (
	ErrNotFound         = errors.New("the count does not exist")
	ErrLineNotFound     = errors.New("the line is not on this count")
	ErrProductNotFound  = errors.New("the product does not exist")
	ErrSiteNotFound     = errors.New("the site does not exist")
	ErrSiteInactive     = errors.New("the site is deactivated")
	ErrCategoryNotFound = errors.New("the category does not exist")
	ErrClosed           = errors.New("the count is already confirmed or cancelled")
	ErrSiteNotAllowed   = errors.New("you can only count at your own site")
	// ErrStockChanged: confirming would leave a stock below zero, because
	// more went out after the line was counted than was counted. Counting
	// that line again fixes it.
	ErrStockChanged = errors.New("the stock changed too much after counting; count the line again")
)

// OpenCountError says the site already has an open count, and which one.
type OpenCountError struct {
	CountID uuid.UUID
}

func (e *OpenCountError) Error() string {
	return fmt.Sprintf("the site already has an open count (%s)", e.CountID)
}

type ValidationError struct {
	Fields map[string]string
}

func (e *ValidationError) Error() string {
	return fmt.Sprintf("invalid input: %v", e.Fields)
}

// Actor is who asks: the role and, for an operator, their site.
type Actor struct {
	UserID uuid.UUID
	Role   string
	SiteID *uuid.UUID
}

func (a Actor) canUseSite(site uuid.UUID) bool {
	return a.Role == auth.RoleAdmin || (a.SiteID != nil && *a.SiteID == site)
}

// Summary is one count as GET /counts shows it.
type Summary struct {
	ID             uuid.UUID  `json:"id"`
	SiteID         uuid.UUID  `json:"site_id"`
	SiteName       string     `json:"site_name"`
	Kind           string     `json:"kind"`
	Status         string     `json:"status"`
	CategoryName   *string    `json:"category_name"`
	LocationPrefix *string    `json:"location_prefix"`
	CreatedAt      time.Time  `json:"created_at"`
	CreatedByName  string     `json:"created_by_name"`
	ClosedAt       *time.Time `json:"closed_at"`
	LineCount      int        `json:"line_count"`
	CountedCount   int        `json:"counted_count"`
}

// Count is a count with its lines (GET /counts/{id}).
type Count struct {
	ID             uuid.UUID  `json:"id"`
	SiteID         uuid.UUID  `json:"site_id"`
	SiteName       string     `json:"site_name"`
	Kind           string     `json:"kind"`
	Status         string     `json:"status"`
	CategoryID     *uuid.UUID `json:"category_id"`
	CategoryName   *string    `json:"category_name"`
	LocationPrefix *string    `json:"location_prefix"`
	Note           *string    `json:"note"`
	CreatedAt      time.Time  `json:"created_at"`
	CreatedByName  string     `json:"created_by_name"`
	ClosedAt       *time.Time `json:"closed_at"`
	ClosedByName   *string    `json:"closed_by_name"`
	Lines          []Line     `json:"lines"`
	Totals         Totals     `json:"totals"`
}

// Line is one product of a count. Difference is counted - system (null until
// it is counted): positive means more on the shelf than in Trazo.
type Line struct {
	ID               uuid.UUID  `json:"id"`
	ProductID        uuid.UUID  `json:"product_id"`
	SKU              string     `json:"sku"`
	ProductName      string     `json:"product_name"`
	Unit             string     `json:"unit"`
	Location         *string    `json:"location"`
	ExpectedQuantity float64    `json:"expected_quantity"`
	CountedQuantity  *float64   `json:"counted_quantity"`
	SystemQuantity   *float64   `json:"system_quantity"`
	Difference       *float64   `json:"difference"`
	CurrentQuantity  float64    `json:"current_quantity"`
	CountedAt        *time.Time `json:"counted_at"`
	CountedByName    *string    `json:"counted_by_name"`
	MovementID       *uuid.UUID `json:"movement_id"`
}

// Totals sum up the lines for the screen's header.
type Totals struct {
	Lines           int `json:"lines"`
	Counted         int `json:"counted"`
	WithDifferences int `json:"with_differences"`
}

// CreateInput is the body of POST /counts.
type CreateInput struct {
	SiteID         uuid.UUID  `json:"site_id"`
	Kind           string     `json:"kind"`
	CategoryID     *uuid.UUID `json:"category_id"`
	LocationPrefix *string    `json:"location_prefix"`
	Note           *string    `json:"note"`
}

// LineInput is the body of PUT /counts/{id}/lines/{line_id}. null clears the line.
type LineInput struct {
	Counted *float64 `json:"counted"`
}

// ScanInput is the body of POST /counts/{id}/lines: the product by its code
// (what a scanner types) or its id, and what was counted. A product that is
// not on the count is added.
type ScanInput struct {
	Code      string     `json:"code"`
	ProductID *uuid.UUID `json:"product_id"`
	Counted   float64    `json:"counted"`
}

// ConfirmInput is the body of POST /counts/{id}/confirm.
type ConfirmInput struct {
	// UncountedAsZero: a line nobody counted means there is none (the usual
	// reading of a full count). Without it those lines change nothing.
	UncountedAsZero bool `json:"uncounted_as_zero"`
}

type Filter struct {
	SiteID *uuid.UUID
	Status string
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

func (s *Service) Create(ctx context.Context, orgID uuid.UUID, actor Actor, in CreateInput) (Count, error) {
	fields := map[string]string{}
	if in.SiteID == uuid.Nil {
		fields["site_id"] = "required"
	}
	in.LocationPrefix = clean(fields, "location_prefix", in.LocationPrefix, maxPrefixLength)
	in.Note = clean(fields, "note", in.Note, maxNoteLength)
	switch in.Kind {
	case KindFull:
		if in.CategoryID != nil || in.LocationPrefix != nil {
			fields["kind"] = "full_has_no_scope"
		}
	case KindCycle:
		if in.CategoryID == nil && in.LocationPrefix == nil {
			fields["kind"] = "cycle_needs_scope"
		}
	case "":
		fields["kind"] = "required"
	default:
		fields["kind"] = "invalid_kind"
	}
	if len(fields) > 0 {
		return Count{}, &ValidationError{Fields: fields}
	}
	id, err := s.repo.Create(ctx, orgID, actor.UserID, in)
	if err != nil {
		return Count{}, err
	}
	return s.repo.Get(ctx, orgID, id)
}

func (s *Service) Get(ctx context.Context, orgID uuid.UUID, actor Actor, id uuid.UUID) (Count, error) {
	c, err := s.repo.Get(ctx, orgID, id)
	if err != nil {
		return Count{}, err
	}
	if !actor.canUseSite(c.SiteID) {
		// Another site's count does not exist for an operator.
		return Count{}, ErrNotFound
	}
	return c, nil
}

func (s *Service) List(ctx context.Context, orgID uuid.UUID, actor Actor, f Filter) ([]Summary, error) {
	switch f.Status {
	case "", StatusOpen, StatusConfirmed, StatusCancelled:
	default:
		return nil, &ValidationError{Fields: map[string]string{"status": "invalid_status"}}
	}
	if actor.Role != auth.RoleAdmin {
		if f.SiteID != nil && !actor.canUseSite(*f.SiteID) {
			return nil, ErrSiteNotAllowed
		}
		f.SiteID = actor.SiteID
	}
	return s.repo.List(ctx, orgID, f, listLimit)
}

func (s *Service) SetLine(ctx context.Context, orgID uuid.UUID, actor Actor, countID, lineID uuid.UUID, in LineInput) (Count, error) {
	if in.Counted != nil {
		if fields := checkCounted(*in.Counted); fields != nil {
			return Count{}, &ValidationError{Fields: fields}
		}
	}
	if err := s.repo.SetLine(ctx, orgID, actor, countID, lineID, in.Counted); err != nil {
		return Count{}, err
	}
	return s.repo.Get(ctx, orgID, countID)
}

func (s *Service) Scan(ctx context.Context, orgID uuid.UUID, actor Actor, countID uuid.UUID, in ScanInput) (Count, error) {
	in.Code = strings.TrimSpace(in.Code)
	fields := checkCounted(in.Counted)
	if fields == nil {
		fields = map[string]string{}
	}
	if in.Code == "" && in.ProductID == nil {
		fields["code"] = "required"
	}
	if len(fields) > 0 {
		return Count{}, &ValidationError{Fields: fields}
	}
	if err := s.repo.Scan(ctx, orgID, actor, countID, in); err != nil {
		return Count{}, err
	}
	return s.repo.Get(ctx, orgID, countID)
}

func (s *Service) Confirm(ctx context.Context, orgID, userID, countID uuid.UUID, in ConfirmInput) (Count, error) {
	recorded, err := s.repo.Confirm(ctx, orgID, userID, countID, in.UncountedAsZero)
	if err != nil {
		return Count{}, err
	}
	publishRecorded(ctx, s.events, orgID, recorded)
	return s.repo.Get(ctx, orgID, countID)
}

func (s *Service) Cancel(ctx context.Context, orgID, userID, countID uuid.UUID) (Count, error) {
	if err := s.repo.Cancel(ctx, orgID, userID, countID); err != nil {
		return Count{}, err
	}
	return s.repo.Get(ctx, orgID, countID)
}

func checkCounted(q float64) map[string]string {
	switch {
	case q < 0:
		return map[string]string{"counted": "negative"}
	case q > maxQuantity:
		return map[string]string{"counted": "too_large"}
	}
	return nil
}

func clean(fields map[string]string, name string, s *string, max int) *string {
	if s == nil {
		return nil
	}
	t := strings.TrimSpace(*s)
	if t == "" {
		return nil
	}
	if len([]rune(t)) > max {
		fields[name] = "too_long"
	}
	return &t
}

// difference is counted - system, rounded to remove float noise
// (0.1 + 0.2 must not leave a 0.0000000004 adjustment).
func difference(counted, system float64) float64 {
	return math.Round((counted-system)*1e6) / 1e6
}
