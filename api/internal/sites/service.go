// Business rules of the sites module.
//
// For now it only lists sites: the movements screen needs them to pick where
// a movement happens and where a transfer goes. Creating and renaming sites
// comes in its own step.
package sites

import (
	"context"
	"time"

	"github.com/google/uuid"
)

// Site is a physical place of the organization where stock is kept.
type Site struct {
	ID        uuid.UUID `json:"id"`
	Name      string    `json:"name"`
	CreatedAt time.Time `json:"created_at"`
}

type Service struct {
	repo *Repo
}

func NewService(repo *Repo) *Service {
	return &Service{repo: repo}
}

// List returns every site of the organization. Operators see them all too:
// they need the destination of a transfer, and a site's name is not private
// inside the organization.
func (s *Service) List(ctx context.Context, orgID uuid.UUID) ([]Site, error) {
	return s.repo.List(ctx, orgID)
}
