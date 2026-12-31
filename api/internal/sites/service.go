// Business rules of the sites module.
//
// A site is a physical place of the organization where stock is kept. Everyone
// can list the active sites (the movements screen needs them); only an admin
// adds, renames, deactivates and reactivates them.
//
// Sites are deactivated, never deleted: their movements must keep pointing to
// them. An inactive site takes no new movements and no new users. To keep
// that promise, a site can only be deactivated when:
//   - it is not the organization's last active site,
//   - no active user is assigned to it (they would be left at a dead site),
//   - it has no stock left (it would be stuck there; transfer it first).
package sites

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
)

const maxNameLength = 80

var (
	ErrNotFound      = errors.New("site not found")
	ErrDuplicateName = errors.New("a site with that name already exists")
	ErrLastActive    = errors.New("the organization must keep at least one active site")
	// ErrInactive is returned by other modules (movements, users) when they
	// try to use a deactivated site.
	ErrInactive = errors.New("the site is deactivated")
)

// HasUsersError: active users are still assigned to the site.
type HasUsersError struct{ Users int64 }

func (e *HasUsersError) Error() string {
	return fmt.Sprintf("%d active user(s) are assigned to the site; move or deactivate them first", e.Users)
}

// HasStockError: there is still stock at the site.
type HasStockError struct{ Quantity float64 }

func (e *HasStockError) Error() string {
	return fmt.Sprintf("the site still has %v units in stock; transfer or adjust them first", e.Quantity)
}

// ValidationError gathers every invalid field, with a problem code each.
type ValidationError struct {
	Fields map[string]string
}

func (e *ValidationError) Error() string {
	return fmt.Sprintf("invalid input: %v", e.Fields)
}

// Site is a physical place of the organization where stock is kept.
type Site struct {
	ID        uuid.UUID `json:"id"`
	Name      string    `json:"name"`
	Active    bool      `json:"active"`
	CreatedAt time.Time `json:"created_at"`
}

// SiteInput is what POST /sites and PUT /sites/{id} receive.
type SiteInput struct {
	Name string `json:"name"`
}

// store is what the service needs from the database; an interface so the
// tests can use a fake one.
type store interface {
	List(ctx context.Context, orgID uuid.UUID, includeInactive bool) ([]Site, error)
	Create(ctx context.Context, orgID uuid.UUID, name string) (Site, error)
	Rename(ctx context.Context, orgID, id uuid.UUID, name string) (Site, error)
	Deactivate(ctx context.Context, orgID, id uuid.UUID) (Site, error)
	Activate(ctx context.Context, orgID, id uuid.UUID) (Site, error)
}

type Service struct {
	repo store
}

func NewService(repo store) *Service {
	return &Service{repo: repo}
}

// List returns the sites of the organization. Operators see them all too:
// they need the destination of a transfer, and a site's name is not private
// inside the organization. Inactive sites only come back when asked for
// (Settings), so no form offers them.
func (s *Service) List(ctx context.Context, orgID uuid.UUID, includeInactive bool) ([]Site, error) {
	return s.repo.List(ctx, orgID, includeInactive)
}

func (s *Service) Create(ctx context.Context, orgID uuid.UUID, in SiteInput) (Site, error) {
	name, err := validateName(in.Name)
	if err != nil {
		return Site{}, err
	}
	return s.repo.Create(ctx, orgID, name)
}

func (s *Service) Rename(ctx context.Context, orgID, id uuid.UUID, in SiteInput) (Site, error) {
	name, err := validateName(in.Name)
	if err != nil {
		return Site{}, err
	}
	return s.repo.Rename(ctx, orgID, id, name)
}

// Deactivate checks the three conditions (see the package comment) and marks
// the site inactive, all inside one transaction in the repo.
func (s *Service) Deactivate(ctx context.Context, orgID, id uuid.UUID) (Site, error) {
	return s.repo.Deactivate(ctx, orgID, id)
}

func (s *Service) Activate(ctx context.Context, orgID, id uuid.UUID) (Site, error) {
	return s.repo.Activate(ctx, orgID, id)
}

func validateName(name string) (string, error) {
	name = strings.TrimSpace(name)
	switch {
	case name == "":
		return "", &ValidationError{Fields: map[string]string{"name": "required"}}
	case len([]rune(name)) > maxNameLength:
		return "", &ValidationError{Fields: map[string]string{"name": "too_long"}}
	}
	return name, nil
}
