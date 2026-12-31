// Business rules of the alerts module: who sees which alerts and who can
// acknowledge them.
package alerts

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"

	"github.com/kev289/trazo/api/internal/auth"
)

// maxListed caps GET /alerts. The counts are always the real totals.
const maxListed = 200

var (
	ErrNotFound = errors.New("alert not found")
	ErrResolved = errors.New("the alert is already resolved")
)

// Alert is an active alert as GET /alerts returns it. The field names follow
// the row sqlc generates (ListActiveAlertsRow), so the repo can convert it
// directly.
type Alert struct {
	ID                 uuid.UUID  `json:"id"`
	ProductID          uuid.UUID  `json:"product_id"`
	Sku                string     `json:"sku"`
	ProductName        string     `json:"product_name"`
	Unit               string     `json:"unit"`
	SiteID             uuid.UUID  `json:"site_id"`
	SiteName           string     `json:"site_name"`
	Quantity           float64    `json:"quantity"`
	MinQuantity        float64    `json:"min_stock"`
	OpenedAt           time.Time  `json:"opened_at"`
	UpdatedAt          time.Time  `json:"updated_at"`
	AcknowledgedAt     *time.Time `json:"acknowledged_at"`
	AcknowledgedByName *string    `json:"acknowledged_by_name"`
}

// List is the body of GET /alerts.
type List struct {
	Alerts         []Alert `json:"alerts"`
	Active         int64   `json:"active"`         // every active alert the person can see
	Unacknowledged int64   `json:"unacknowledged"` // the ones nobody has acknowledged yet
}

// Viewer is who asks: an operator only sees their own site.
type Viewer struct {
	UserID uuid.UUID
	Role   string
	SiteID *uuid.UUID
}

func (v Viewer) operator() bool { return v.Role == auth.RoleOperator }

type Service struct {
	repo *Repo
}

func NewService(repo *Repo) *Service {
	return &Service{repo: repo}
}

// List returns the active alerts the viewer can see. An admin can narrow them
// to one site; an operator always gets their own site, whatever they ask for.
func (s *Service) List(ctx context.Context, orgID uuid.UUID, v Viewer, siteID *uuid.UUID) (List, error) {
	if v.operator() {
		siteID = v.SiteID
	}
	return s.repo.List(ctx, orgID, siteID, maxListed)
}

// Acknowledge marks an alert as seen. An operator can only acknowledge the
// alerts of their own site; any other one is "not found" to them, the same as
// an alert of another organization.
func (s *Service) Acknowledge(ctx context.Context, orgID uuid.UUID, v Viewer, id uuid.UUID) (StockAlert, error) {
	a, err := s.repo.Get(ctx, orgID, id)
	if err != nil {
		return StockAlert{}, err
	}
	if v.operator() && (v.SiteID == nil || *v.SiteID != a.SiteID) {
		return StockAlert{}, ErrNotFound
	}
	if a.ResolvedAt != nil {
		return StockAlert{}, ErrResolved
	}
	return s.repo.Acknowledge(ctx, orgID, id, v.UserID)
}
