// Business rules of user management: only the admin creates, lists and
// deactivates, and always inside their own organization.
package users

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/kev289/trazo/api/internal/auth"
)

var (
	ErrNotFound       = errors.New("user not found")
	ErrDeactivateSelf = errors.New("you cannot deactivate your own user")
)

// ValidationError gathers every invalid field, as problem codes (same as in
// products) that the frontend translates.
type ValidationError struct {
	Fields map[string]string
}

func (e *ValidationError) Error() string {
	return fmt.Sprintf("invalid input: %v", e.Fields)
}

// User is how a user looks in the API. It has neither the password nor its
// hash: those never leave the database.
//
// The fields are in the same order and have the same types as the rows sqlc
// generates; that is why the repo can convert with User(row).
type User struct {
	ID        uuid.UUID  `json:"id"`
	OrgID     uuid.UUID  `json:"org_id"`
	SiteID    *uuid.UUID `json:"site_id"`
	Name      string     `json:"name"`
	Badge     *string    `json:"badge"`
	Role      string     `json:"role"`
	Email     *string    `json:"email"`
	Active    bool       `json:"active"`
	CreatedAt time.Time  `json:"created_at"`
}

// UserInput is the body of POST /users.
type UserInput struct {
	Name     string     `json:"name"`
	Email    *string    `json:"email"`    // optional for operators who only use a badge
	Password *string    `json:"password"` // required if there is an email
	Role     string     `json:"role"`
	SiteID   *uuid.UUID `json:"site_id"` // required for operators
	Badge    *string    `json:"badge"`
}

type Service struct {
	repo *Repo
}

func NewService(repo *Repo) *Service {
	return &Service{repo: repo}
}

func (s *Service) Create(ctx context.Context, orgID uuid.UUID, in UserInput) (User, error) {
	n, err := validate(in)
	if err != nil {
		return User{}, err
	}
	return s.repo.Create(ctx, orgID, n)
}

func (s *Service) List(ctx context.Context, orgID uuid.UUID) ([]User, error) {
	return s.repo.List(ctx, orgID)
}

// Deactivate does not let the admin deactivate themselves: if they are the only
// admin, the company would be left with nobody who can manage it.
func (s *Service) Deactivate(ctx context.Context, orgID, actor, id uuid.UUID) (User, error) {
	if actor == id {
		return User{}, ErrDeactivateSelf
	}
	return s.repo.Deactivate(ctx, orgID, id)
}

func validate(in UserInput) (newUser, error) {
	fields := map[string]string{}
	n := newUser{
		Name:   strings.TrimSpace(in.Name),
		Role:   in.Role,
		SiteID: in.SiteID,
		Badge:  cleanOptional(in.Badge),
	}

	if n.Name == "" {
		fields["name"] = "required"
	}
	switch n.Role {
	case auth.RoleAdmin:
	case auth.RoleOperator:
		if n.SiteID == nil {
			fields["site_id"] = "site_required" // an operator must have a site
		}
	default:
		fields["role"] = "invalid_role" // must be admin or operator
	}

	if email := cleanOptional(in.Email); email != nil {
		e, err := auth.NormalizeEmail(*email)
		if err != nil {
			fields["email"] = "invalid_email"
		}
		n.Email = &e
		if in.Password == nil {
			fields["password"] = "required" // required if the user has an email
		} else if problem := auth.ValidatePassword(*in.Password); problem != "" {
			fields["password"] = problem
		}
	} else {
		if in.Password != nil {
			fields["password"] = "password_without_email"
		}
		if n.Role == auth.RoleAdmin {
			fields["email"] = "required" // an admin must have an email
		}
		if n.Badge == nil {
			fields["badge"] = "required" // without an email, the user needs a badge to sign in
		}
	}

	if len(fields) > 0 {
		return newUser{}, &ValidationError{Fields: fields}
	}

	if n.Email != nil {
		hash, err := auth.HashPassword(*in.Password)
		if err != nil {
			return newUser{}, err
		}
		n.PasswordHash = &hash
	}
	return n, nil
}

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
